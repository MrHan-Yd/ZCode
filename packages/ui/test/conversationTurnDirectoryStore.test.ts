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
  alignOlderRowsToTurnBoundary,
  shouldAutoLoadIncompleteLeadingTurn,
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

function turnRow(
  rowId: number,
  turnIndex: number,
  kind: "turnHeader" | "userInput" | "assistantText",
): ConversationRow {
  return {
    rowId,
    kind,
    turnId: `turn-${turnIndex}`,
    ...(kind === "turnHeader"
      ? { origin: "userInput", state: "completedSuccess" }
      : kind === "userInput"
        ? { origin: "realUser", text: `q${rowId}` }
        : { state: "complete", text: `a${rowId}` }),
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

test("alignOlderRowsToTurnBoundary 丢弃页首残缺 turn，无 turnHeader 时原样保留", () => {
  const page = [
    turnRow(3, 0, "assistantText"),
    turnRow(4, 1, "turnHeader"),
    turnRow(5, 1, "userInput"),
    turnRow(6, 1, "assistantText"),
  ];
  assert.deepEqual(
    alignOlderRowsToTurnBoundary(page).map((item) => item.rowId),
    [4, 5, 6],
  );
  const alreadyAligned = page.slice(1);
  assert.equal(alignOlderRowsToTurnBoundary(alreadyAligned), alreadyAligned);
  // 页内没有 turnHeader（单个超长 turn 跨页）时不能裁空，保留原行等待后续补拉拿到 header。
  const headerless = [turnRow(8, 2, "userInput"), turnRow(9, 2, "assistantText")];
  assert.equal(alignOlderRowsToTurnBoundary(headerless), headerless);
});

test("loadOlder 对齐完整 turn 边界，尾窗残缺首轮补齐后不级联裁掉最新行", async () => {
  const allRows = [
    turnRow(1, 0, "turnHeader"),
    turnRow(2, 0, "userInput"),
    turnRow(3, 0, "assistantText"),
    turnRow(4, 1, "turnHeader"),
    turnRow(5, 1, "userInput"),
    turnRow(6, 1, "assistantText"),
    turnRow(7, 2, "turnHeader"),
    turnRow(8, 2, "userInput"),
    turnRow(9, 2, "assistantText"),
  ];
  let rangeCall = 0;
  const { transport } = createTransport({
    rowsRange: async () => {
      rangeCall += 1;
      const rows =
        rangeCall === 1
          ? // 模拟 rowsRange 按行数切页：页首 rowId=3 是 turn-0 的残行，页内包含 turn-1/turn-2 的 header。
            allRows.slice(2, 7)
          : allRows.slice(0, 3);
      return {
        rows,
        hasMore: rangeCall === 1,
        atSeq: 1,
        atRevision: 1,
        atLogEpoch: "epoch-1",
      };
    },
  });
  const store = new ConversationProjectionStore("conversation/session-1", transport);
  try {
    await store.connect();
    // 尾窗只含 turn-2 的 user/assistant，首轮缺 turnHeader。
    store.handleFrame(frameOf(snapshot(allRows.slice(7), 1, allRows.length)), {
      deliveryKind: "initial",
    });
    await store.loadOlder();
    const first = store.getState().snapshot?.rows.window ?? [];
    assert.deepEqual(
      first.map((item) => item.rowId),
      [4, 5, 6, 7, 8, 9],
    );
    // 新窗口首行必须是完整 turn 的 header，自动补拉才不会继续向下级联。
    assert.equal(first[0]?.kind, "turnHeader");
    assert.equal(first[0]?.turnId, "turn-1");
    assert.equal(shouldAutoLoadIncompleteLeadingTurn(store.getState().snapshot, false), false);
    // 最新行保留在窗口尾部。
    assert.equal(first.at(-1)?.rowId, 9);
    assert.equal(store.getState().windowDetachedFromTail, false);

    await store.loadOlder();
    const second = store.getState().snapshot?.rows.window ?? [];
    assert.deepEqual(
      second.map((item) => item.rowId),
      [1, 2, 3, 4, 5, 6, 7, 8, 9],
    );
    assert.equal(second[0]?.kind, "turnHeader");
    assert.equal(store.getState().windowDetachedFromTail, false);
  } finally {
    await store.close();
  }
});

test("loadOlder 在长会话接近窗口预算时对齐页首，不触发尾裁丢掉最新行", async () => {
  const allRows: ConversationRow[] = [];
  let rowId = 1;
  for (let turn = 0; turn < 300; turn += 1) {
    allRows.push(
      turnRow(rowId++, turn, "turnHeader"),
      turnRow(rowId++, turn, "userInput"),
      turnRow(rowId++, turn, "assistantText"),
    );
  }
  let rangeCall = 0;
  const { transport } = createTransport({
    rowsRange: async () => {
      rangeCall += 1;
      // 尾窗为 rowId 842..900，首行落在 turn-280 中间；第一页 782..841 的页首
      // rowId=782 是残缺 turn-260 行，页内最早 turnHeader 是 rowId=784。
      return {
        rows: allRows.slice(781, 841),
        hasMore: false,
        atSeq: 1,
        atRevision: 1,
        atLogEpoch: "epoch-1",
      };
    },
  });
  const store = new ConversationProjectionStore("conversation/session-1", transport);
  try {
    await store.connect();
    store.handleFrame(frameOf(snapshot(allRows.slice(841), 1, allRows.length)), {
      deliveryKind: "initial",
    });
    assert.equal(shouldAutoLoadIncompleteLeadingTurn(store.getState().snapshot, false), true);
    await store.loadOlder();
    const window = store.getState().snapshot?.rows.window ?? [];
    assert.equal(rangeCall, 1);
    assert.equal(window[0]?.kind, "turnHeader");
    assert.equal(window[0]?.rowId, 784);
    assert.equal(window.at(-1)?.rowId, 900);
    assert.equal(shouldAutoLoadIncompleteLeadingTurn(store.getState().snapshot, false), false);
    // 对齐后窗口仅约 117 行，远低于 600 行预算，最新行不会被裁掉。
    assert.ok(window.length < MAX_PROJECTION_WINDOW_ROWS);
    assert.equal(store.getState().windowDetachedFromTail, false);
  } finally {
    await store.close();
  }
});

test("loadOlder 遇到跨页超长单轮时保留页并继续向前补到该轮 turnHeader", async () => {
  const allRows: ConversationRow[] = [turnRow(1, 0, "turnHeader")];
  for (let rowId = 2; rowId <= 101; rowId += 1) {
    allRows.push(turnRow(rowId, 0, rowId % 2 === 0 ? "userInput" : "assistantText"));
  }
  const { transport } = createTransport({
    rowsRange: async (params: { beforeRowId?: number }) => ({
      rows: params.beforeRowId === 81 ? allRows.slice(60, 80) : allRows.slice(0, 60),
      hasMore: params.beforeRowId === 81,
      atSeq: 1,
      atRevision: 1,
      atLogEpoch: "epoch-1",
    }),
  });
  const store = new ConversationProjectionStore("conversation/session-1", transport);
  try {
    await store.connect();
    // 尾窗 81..101 全部属于 turn-0，且不含 rowId=1 的 turnHeader。
    store.handleFrame(frameOf(snapshot(allRows.slice(80), 1, allRows.length)), {
      deliveryKind: "initial",
    });
    await store.loadOlder();
    const partial = store.getState().snapshot?.rows.window ?? [];
    assert.deepEqual(
      partial.map((item) => item.rowId),
      Array.from({ length: 41 }, (_, index) => index + 61),
    );
    // 这一页没有 turnHeader，不能裁空，仍保持待补拉以继续向前拿 header。
    assert.equal(shouldAutoLoadIncompleteLeadingTurn(store.getState().snapshot, false), true);
    assert.equal(store.getState().windowDetachedFromTail, false);

    await store.loadOlder();
    const complete = store.getState().snapshot?.rows.window ?? [];
    assert.equal(complete[0]?.kind, "turnHeader");
    assert.equal(complete[0]?.rowId, 1);
    assert.equal(complete.at(-1)?.rowId, 101);
    assert.equal(complete.length, 101);
    assert.equal(shouldAutoLoadIncompleteLeadingTurn(store.getState().snapshot, false), false);
    assert.equal(store.getState().windowDetachedFromTail, false);
  } finally {
    await store.close();
  }
});

test("首轮补齐跨多页停在完整 turn 边界并保留运行中尾行", async () => {
  const allRows: ConversationRow[] = [turnRow(1, 0, "turnHeader"), turnRow(2, 0, "userInput")];
  for (let rowId = 3; rowId <= 150; rowId += 1) {
    allRows.push(turnRow(rowId, 0, "assistantText"));
  }
  const { transport } = createTransport({
    rowsRange: async (params) => {
      const index = allRows.findIndex((item) => item.rowId === params.beforeRowId);
      const start = Math.max(0, index - params.limit);
      return {
        rows: allRows.slice(start, Math.max(0, index)),
        hasMore: start > 0,
        atSeq: 1,
        atRevision: 1,
        atLogEpoch: "epoch-1",
      };
    },
  });
  const store = new ConversationProjectionStore("conversation/session-1", transport);
  try {
    await store.connect();
    // 运行中的单轮有 150 行；尾窗 91..150 落在轮中且不含 turnHeader，需要连续补拉两页。
    store.handleFrame(frameOf(snapshot(allRows.slice(90), 1, allRows.length)), {
      deliveryKind: "initial",
    });
    for (let attempt = 0; attempt < 4; attempt += 1) {
      if (!shouldAutoLoadIncompleteLeadingTurn(store.getState().snapshot, false)) break;
      await store.loadOlder(undefined, { preserveTailOnOverflow: true });
    }
    const window = store.getState().snapshot?.rows.window ?? [];
    assert.equal(window[0]?.kind, "turnHeader");
    assert.equal(window[0]?.rowId, 1);
    assert.equal(window.at(-1)?.rowId, 150);
    assert.equal(window.length, 150);
    assert.equal(shouldAutoLoadIncompleteLeadingTurn(store.getState().snapshot, false), false);
    assert.equal(store.getState().windowDetachedFromTail, false);

    // 附着尾窗时实时追加仍必须进入窗口，不能被历史补齐打断。
    store.handleFrame(
      {
        topic: "conversation/session-1",
        subscriptionId: "sub-1",
        fromSeq: 1,
        toSeq: 2,
        payload: {
          kind: "deltas",
          deltas: [{ op: "row.appended", row: turnRow(151, 0, "assistantText") }],
        },
      } as unknown as ConversationTopicFrame,
      { deliveryKind: "online" },
    );
    assert.equal(store.getState().snapshot?.rows.window.at(-1)?.rowId, 151);
  } finally {
    await store.close();
  }
});

test("首轮补齐超过行预算时保留尾窗，不裁掉最新行或脱离尾窗", async () => {
  const allRows: ConversationRow[] = [turnRow(1, 0, "turnHeader"), turnRow(2, 0, "userInput")];
  for (let rowId = 3; rowId <= 701; rowId += 1) {
    allRows.push(turnRow(rowId, 0, "assistantText"));
  }
  const { transport } = createTransport({
    rowsRange: async (params) => {
      const index = allRows.findIndex((item) => item.rowId === params.beforeRowId);
      const start = Math.max(0, index - params.limit);
      return {
        rows: allRows.slice(start, Math.max(0, index)),
        hasMore: start > 0,
        atSeq: 1,
        atRevision: 1,
        atLogEpoch: "epoch-1",
      };
    },
  });
  const store = new ConversationProjectionStore("conversation/session-1", transport);
  try {
    await store.connect();
    // 单轮 701 行超过 600 行窗口预算：无论补拉多少页都不能把运行中尾部裁掉。
    store.handleFrame(frameOf(snapshot(allRows.slice(-60), 1, allRows.length)), {
      deliveryKind: "initial",
    });
    for (let attempt = 0; attempt < 20; attempt += 1) {
      if (!shouldAutoLoadIncompleteLeadingTurn(store.getState().snapshot, false)) break;
      const before = store.getState().snapshot?.rows.window ?? [];
      const beforeFirst = before[0]?.rowId;
      await store.loadOlder(undefined, { preserveTailOnOverflow: true });
      const after = store.getState().snapshot?.rows.window ?? [];
      if (after[0]?.rowId === beforeFirst) break;
    }
    const window = store.getState().snapshot?.rows.window ?? [];
    // 前 9 页在预算内正常前插（最终停在 102..701），第 10 页会超预算被拒绝；
    // 保留的窗口必须是原尾窗，而不是裁剪旧头后的结果。
    assert.equal(window[0]?.rowId, 102);
    assert.equal(window.length, MAX_PROJECTION_WINDOW_ROWS);
    assert.equal(window.at(-1)?.rowId, 701);
    assert.equal(store.getState().windowDetachedFromTail, false);
  } finally {
    await store.close();
  }
});

test("首轮补齐超过字节预算时同样保留尾窗与实时追加", async () => {
  const bigText = "x".repeat(40_000);
  const allRows: ConversationRow[] = [turnRow(1, 0, "turnHeader"), turnRow(2, 0, "userInput")];
  for (let rowId = 3; rowId <= 120; rowId += 1) {
    allRows.push({
      ...turnRow(rowId, 0, "assistantText"),
      text: bigText,
    } as ConversationRow);
  }
  const { transport } = createTransport({
    rowsRange: async (params) => {
      const index = allRows.findIndex((item) => item.rowId === params.beforeRowId);
      const start = Math.max(0, index - params.limit);
      return {
        rows: allRows.slice(start, Math.max(0, index)),
        hasMore: start > 0,
        atSeq: 1,
        atRevision: 1,
        atLogEpoch: "epoch-1",
      };
    },
  });
  const store = new ConversationProjectionStore("conversation/session-1", transport);
  try {
    await store.connect();
    // 尾窗 61..120 约 4.8MB，补一页合并后远超 4MB 估算预算。
    store.handleFrame(frameOf(snapshot(allRows.slice(-60), 1, allRows.length)), {
      deliveryKind: "initial",
    });
    await store.loadOlder(undefined, { preserveTailOnOverflow: true });
    const window = store.getState().snapshot?.rows.window ?? [];
    assert.deepEqual(
      window.map((item) => item.rowId),
      Array.from({ length: 60 }, (_, index) => index + 61),
    );
    assert.equal(store.getState().windowDetachedFromTail, false);

    store.handleFrame(
      {
        topic: "conversation/session-1",
        subscriptionId: "sub-1",
        fromSeq: 1,
        toSeq: 2,
        payload: {
          kind: "deltas",
          deltas: [{ op: "row.appended", row: turnRow(121, 0, "assistantText") }],
        },
      } as unknown as ConversationTopicFrame,
      { deliveryKind: "online" },
    );
    assert.equal(store.getState().snapshot?.rows.window.at(-1)?.rowId, 121);
  } finally {
    await store.close();
  }
});

test("手动向上翻页超出预算时仍裁尾并脱离尾窗", async () => {
  const allRows: ConversationRow[] = [turnRow(1, 0, "turnHeader"), turnRow(2, 0, "userInput")];
  for (let rowId = 3; rowId <= 701; rowId += 1) {
    allRows.push(turnRow(rowId, 0, "assistantText"));
  }
  const { transport } = createTransport({
    rowsRange: async (params) => {
      const index = allRows.findIndex((item) => item.rowId === params.beforeRowId);
      const start = Math.max(0, index - params.limit);
      return {
        rows: allRows.slice(start, Math.max(0, index)),
        hasMore: start > 0,
        atSeq: 1,
        atRevision: 1,
        atLogEpoch: "epoch-1",
      };
    },
  });
  const store = new ConversationProjectionStore("conversation/session-1", transport);
  try {
    await store.connect();
    store.handleFrame(frameOf(snapshot(allRows.slice(-60), 1, allRows.length)), {
      deliveryKind: "initial",
    });
    for (let attempt = 0; attempt < 12; attempt += 1) {
      await store.loadOlder();
      if (store.getState().windowDetachedFromTail) break;
    }
    const window = store.getState().snapshot?.rows.window ?? [];
    assert.equal(store.getState().windowDetachedFromTail, true);
    assert.ok(window.length <= MAX_PROJECTION_WINDOW_ROWS);
    assert.ok((window.at(-1)?.rowId ?? 0) < 701);
  } finally {
    await store.close();
  }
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
