import assert from "node:assert/strict";
import test from "node:test";
import type {
  ConversationRow,
  ConversationSnapshot,
  ConversationTopicFrame,
  V4ConversationSubscribeResult,
  V4ConversationTurnDirectoryEntry,
} from "@zcode/shared/zcode-protocol-v4";
import {
  ConversationProjectionStore,
  MAX_PROJECTION_WINDOW_ROWS,
  trimBoundedConversationWindow,
} from "../src/v4/conversationProjectionStore.js";
import { resolveConversationTurnNavigatorActiveUnitIndex } from "../src/v4/conversationTurnNavigatorHelpers.js";
import type { ConversationTransport } from "../src/v4/transport.js";

function row(rowId: number, text = `q${rowId}`): ConversationRow {
  return {
    rowId,
    kind: "userInput",
    origin: "realUser",
    turnId: `turn-${rowId}`,
    text,
  } as unknown as ConversationRow;
}

function snapshot(rows: ConversationRow[], firstRowId = 1, totalCount = 10): ConversationSnapshot {
  return {
    sessionId: "session-1",
    logEpoch: "epoch-1",
    seq: 1,
    revision: 1,
    meta: { title: "test", titleSource: "custom" },
    rows: {
      window: rows,
      totalCount,
      firstRowId,
    },
    queue: { items: [], autoDrain: true },
    pendingCommands: [],
    pendingInteractions: [],
    subagents: { revision: 0, childSessionIds: [], running: [], endedTotal: 0 },
    model: null,
  } as unknown as ConversationSnapshot;
}

function entry(rowId: number): V4ConversationTurnDirectoryEntry {
  return {
    key: `turn-${rowId}:query:${rowId}`,
    turnId: `turn-${rowId}`,
    rowId,
    userPreview: `q${rowId}`,
    assistantPreview: null,
    assistantPreviewKind: "empty",
    isRunning: false,
  };
}

function createTransport(overrides: {
  turnDirectory?: ConversationTransport["turnDirectory"];
  rowsAround?: ConversationTransport["rowsAround"];
  rowsRange?: ConversationTransport["rowsRange"];
} = {}) {
  const subscribeCalls: unknown[] = [];
  const directoryCalls: unknown[] = [];
  const aroundCalls: unknown[] = [];
  const transport = {
    subscribe: async (params: unknown) => {
      subscribeCalls.push(params);
      return {
        ack: { subscriptionId: "sub-1", mode: "snapshot", logEpoch: "epoch-1" },
      } as V4ConversationSubscribeResult;
    },
    activate: () => {},
    resync: async () => ({
      ack: { subscriptionId: "sub-1", mode: "snapshot", logEpoch: "epoch-1" },
    }),
    unsubscribe: async () => {},
    onAssemblyFault: () => () => {},
    onRuntimeRestart: () => () => {},
    rowsRange:
      overrides.rowsRange ??
      (async () => ({
        rows: [],
        totalCount: 0,
        hasMore: false,
        atSeq: 1,
        atRevision: 1,
        atLogEpoch: "epoch-1",
      })),
    turnDirectory: overrides.turnDirectory
      ? async (params: unknown) => {
          directoryCalls.push(params);
          return overrides.turnDirectory?.(params as never);
        }
      : undefined,
    rowsAround: overrides.rowsAround
      ? async (params: unknown) => {
          aroundCalls.push(params);
          return overrides.rowsAround?.(params as never);
        }
      : undefined,
  } as unknown as ConversationTransport;
  return { transport, subscribeCalls, directoryCalls, aroundCalls };
}

function frameOf(deliverySnapshot: ConversationSnapshot): ConversationTopicFrame {
  return {
    topic: "conversation/session-1",
    subscriptionId: "sub-1",
    fromSeq: 0,
    toSeq: deliverySnapshot.seq,
    payload: { kind: "snapshot", snapshot: deliverySnapshot },
  } as unknown as ConversationTopicFrame;
}

test("loadTurnDirectory 分页归并目录，loadRowsAround 保留全局 firstRowId 并脱离尾窗", async () => {
  const { transport, subscribeCalls, directoryCalls, aroundCalls } = createTransport({
    turnDirectory: async (params: { afterRowId?: number }) => {
      if (params.afterRowId === undefined) {
        return {
          entries: [entry(1), entry(2)],
          totalCount: 3,
          nextCursor: "2",
          atSeq: 1,
          atRevision: 1,
          atLogEpoch: "epoch-1",
        };
      }
      return {
        entries: [entry(3)],
        totalCount: 3,
        nextCursor: null,
        atSeq: 1,
        atRevision: 1,
        atLogEpoch: "epoch-1",
      };
    },
    rowsAround: async () => ({
      rows: [row(4), row(5)],
      totalCount: 10,
      hasOlder: true,
      hasNewer: true,
      atSeq: 1,
      atRevision: 1,
      atLogEpoch: "epoch-1",
    }),
  });
  const store = new ConversationProjectionStore("conversation/session-1", transport);
  try {
    await store.connect();
    store.handleFrame(frameOf(snapshot([row(9), row(10)], 1, 10)), { deliveryKind: "initial" });
    assert.equal(await store.loadTurnDirectory(), "hydrated");
    assert.equal(directoryCalls.length, 2);
    assert.deepEqual(
      store.getState().turnDirectoryEntries?.map((item) => item.rowId),
      [1, 2, 3],
    );

    assert.equal(await store.loadRowsAround(4), true);
    assert.equal(aroundCalls.length, 1);
    assert.deepEqual(
      store.getState().snapshot?.rows.window.map((item) => item.rowId),
      [4, 5],
    );
    // firstRowId 必须保持全局首行 ID，保证 hasOlderRows() 仍可继续向上翻页。
    assert.equal(store.getState().snapshot?.rows.firstRowId, 1);
    assert.equal(store.getState().windowDetachedFromTail, true);
    // 窗口切换不应清空轻量目录缓存。
    assert.equal(store.getState().turnDirectoryEntries?.length, 3);

    // 脱离尾窗期间到达的新增行只递增 totalCount，不拼接到历史中段造成断层。
    store.handleFrame(
      {
        topic: "conversation/session-1",
        subscriptionId: "sub-1",
        fromSeq: 1,
        toSeq: 2,
        payload: {
          kind: "deltas",
          deltas: [{ op: "row.appended", row: row(11) }],
        },
      } as unknown as ConversationTopicFrame,
      { deliveryKind: "online" },
    );
    assert.deepEqual(
      store.getState().snapshot?.rows.window.map((item) => item.rowId),
      [4, 5],
    );
    assert.equal(store.getState().snapshot?.rows.totalCount, 11);

    // 回到尾窗会触发重新拉取权威 snapshot。
    store.returnToTail();
    await Promise.resolve();
    assert.equal(subscribeCalls.length, 2);
  } finally {
    await store.close();
  }
});

test("旧端无目录/范围能力时明确回退且不抛错", async () => {
  const { transport } = createTransport();
  const store = new ConversationProjectionStore("conversation/session-1", transport);
  try {
    await store.connect();
    store.handleFrame(frameOf(snapshot([row(1)])), { deliveryKind: "initial" });
    assert.equal(await store.loadTurnDirectory(), "unsupported");
    assert.equal(await store.loadRowsAround(1), false);
    assert.equal(store.getState().snapshot?.rows.window.map((item) => item.rowId).join(","), "1");
  } finally {
    await store.close();
  }
});

test("snapshot 整体替换会丢弃旧目录缓存并恢复尾窗附着状态", async () => {
  const { transport } = createTransport({
    turnDirectory: async () => ({
      entries: [entry(1)],
      totalCount: 1,
      nextCursor: null,
      atSeq: 1,
      atRevision: 1,
      atLogEpoch: "epoch-1",
    }),
    rowsAround: async () => ({
      rows: [row(1)],
      totalCount: 5,
      hasOlder: false,
      hasNewer: true,
      atSeq: 1,
      atRevision: 1,
      atLogEpoch: "epoch-1",
    }),
  });
  const store = new ConversationProjectionStore("conversation/session-1", transport);
  try {
    await store.connect();
    store.handleFrame(frameOf(snapshot([row(5)], 1, 5)), { deliveryKind: "initial" });
    assert.equal(await store.loadTurnDirectory(), "hydrated");
    assert.equal(await store.loadRowsAround(1), true);
    assert.equal(store.getState().windowDetachedFromTail, true);

    store.handleFrame(frameOf({ ...snapshot([row(5)], 1, 5), seq: 2 }), {
      deliveryKind: "recovery",
    });
    assert.equal(store.getState().turnDirectoryEntries, null);
    assert.equal(store.getState().windowDetachedFromTail, false);
  } finally {
    await store.close();
  }
});

test("trimBoundedConversationWindow 按行数和估算字节预算裁剪尾部", () => {
  const manyRows = Array.from({ length: MAX_PROJECTION_WINDOW_ROWS + 50 }, (_, index) =>
    row(index + 1),
  );
  const byCount = trimBoundedConversationWindow(manyRows, { minKeepFromHead: 10 });
  assert.equal(byCount.trimmedTail, true);
  assert.equal(byCount.rows.length, MAX_PROJECTION_WINDOW_ROWS);

  const largeRows = Array.from({ length: 12 }, (_, index) =>
    row(index + 1, "x".repeat(250_000)),
  );
  const byBytes = trimBoundedConversationWindow(largeRows, {
    minKeepFromHead: 2,
    maxEstimatedBytes: 1_500_000,
  });
  assert.equal(byBytes.trimmedTail, true);
  assert.ok(byBytes.rows.length >= 2 && byBytes.rows.length < largeRows.length);
});

test("resolveConversationTurnNavigatorActiveUnitIndex 忽略未加载条目（unitIndex=-1）", () => {
  const active = resolveConversationTurnNavigatorActiveUnitIndex({
    items: [
      {
        key: "turn-1:query:1",
        turnId: "turn-1",
        unitIndex: -1,
        rowId: 1,
        userPreview: "old",
        assistantPreview: "old",
        assistantPreviewKind: "text",
        isRunning: false,
      },
      {
        key: "turn-2:query:10",
        turnId: "turn-2",
        unitIndex: 2,
        rowId: 10,
        userPreview: "loaded",
        assistantPreview: "loaded",
        assistantPreviewKind: "text",
        isRunning: false,
      },
    ],
    virtualItems: [{ index: 0, start: 0, size: 100 }],
    scrollOffsetPx: 0,
    viewportHeightPx: 400,
  });
  assert.equal(active, 2);
});
