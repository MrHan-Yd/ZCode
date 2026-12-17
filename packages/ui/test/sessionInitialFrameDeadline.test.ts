import assert from "node:assert/strict";
import test, { mock } from "node:test";
import type {
  ConversationSnapshot,
  ConversationTopicFrame,
  V4ConversationResyncResult,
  V4ConversationSubscribeResult,
} from "@zcode/shared/zcode-protocol-v4";
import {
  ConversationProjectionStore,
  INITIAL_FRAME_TIMED_OUT_ERROR,
  INITIAL_FRAME_WAIT_TIMEOUT_MS,
} from "../src/v4/conversationProjectionStore.js";
import type { ConversationTransport } from "../src/v4/transport.js";

function snapshot(): ConversationSnapshot {
  return {
    sessionId: "session-1",
    logEpoch: "epoch-1",
    seq: 1,
    revision: 1,
    meta: { title: "test", titleSource: "custom" },
    rows: { window: [], totalCount: 0, firstRowId: 0 },
    queue: { items: [], autoDrain: true },
    pendingCommands: [],
    pendingInteractions: [],
    subagents: { revision: 0, childSessionIds: [], running: [], endedTotal: 0 },
    model: null,
  } as unknown as ConversationSnapshot;
}

function createTransport(options: {
  resync?: () => Promise<V4ConversationResyncResult>;
  subscribe?: () => Promise<V4ConversationSubscribeResult>;
} = {}) {
  const resyncCalls: unknown[] = [];
  const transport = {
    subscribe: options.subscribe ?? (async () => ({ ack: {
      subscriptionId: "sub-1",
      mode: "snapshot",
      logEpoch: "epoch-1",
    } }) as V4ConversationSubscribeResult),
    activate: () => {},
    resync: async (params: unknown) => {
      resyncCalls.push(params);
      if (options.resync) return options.resync();
      return {
        ack: { subscriptionId: "sub-1", mode: "snapshot", logEpoch: "epoch-1" },
      } as V4ConversationResyncResult;
    },
    unsubscribe: async () => {},
    onAssemblyFault: () => () => {},
    onRuntimeRestart: () => () => {},
  } as unknown as ConversationTransport;
  return { transport, resyncCalls };
}

function frameOf(deliverySnapshot: ConversationSnapshot): ConversationTopicFrame {
  return {
    topic: "conversation/session-1",
    subscriptionId: "sub-1",
    fromSeq: 0,
    toSeq: 1,
    payload: { kind: "snapshot", snapshot: deliverySnapshot },
  } as unknown as ConversationTopicFrame;
}

async function flushMicrotasks(): Promise<void> {
  await Promise.resolve();
  await Promise.resolve();
  await Promise.resolve();
}

for (const scenario of [
  {
    name: "ACK 后无首帧会触发一次有界恢复，恢复帧到达后进入 live",
    resync: async () =>
      ({ ack: { subscriptionId: "sub-1", mode: "snapshot", logEpoch: "epoch-1" } }) as V4ConversationResyncResult,
    expectError: false,
  },
  {
    name: "恢复请求始终不返回时，在第二个期限进入明确错误态",
    resync: () => new Promise<V4ConversationResyncResult>(() => {}),
    expectError: true,
  },
] as const) {
  test(scenario.name, async () => {
    mock.timers.enable({ apis: ["setTimeout"] });
    const { transport, resyncCalls } = createTransport({ resync: scenario.resync });
    const store = new ConversationProjectionStore("conversation/session-1", transport);
    try {
      await store.connect();
      assert.equal(store.getState().status, "live");
      mock.timers.tick(INITIAL_FRAME_WAIT_TIMEOUT_MS);
      await flushMicrotasks();
      assert.equal(resyncCalls.length, 1);
      if (scenario.expectError) {
        mock.timers.tick(INITIAL_FRAME_WAIT_TIMEOUT_MS);
        await flushMicrotasks();
        assert.equal(store.getState().status, "error");
        assert.equal(store.getState().lastError, INITIAL_FRAME_TIMED_OUT_ERROR);
        assert.equal(resyncCalls.length, 1);
      } else {
        store.handleFrame(frameOf(snapshot()), { deliveryKind: "recovery" });
        assert.equal(store.getState().status, "live");
        assert.ok(store.getState().snapshot);
        mock.timers.tick(INITIAL_FRAME_WAIT_TIMEOUT_MS * 2);
        await flushMicrotasks();
        assert.equal(store.getState().status, "live");
        assert.equal(resyncCalls.length, 1);
      }
    } finally {
      await store.close();
      mock.timers.reset();
    }
  });
}

test("首帧在期限内到达时清理计时器且不触发恢复", async () => {
  mock.timers.enable({ apis: ["setTimeout"] });
  const { transport, resyncCalls } = createTransport();
  const store = new ConversationProjectionStore("conversation/session-1", transport);
  try {
    await store.connect();
    store.handleFrame(frameOf(snapshot()), { deliveryKind: "initial" });
    assert.ok(store.getState().snapshot);
    mock.timers.tick(INITIAL_FRAME_WAIT_TIMEOUT_MS * 2);
    await flushMicrotasks();
    assert.equal(resyncCalls.length, 0);
    assert.equal(store.getState().status, "live");
  } finally {
    await store.close();
    mock.timers.reset();
  }
});

test("等待期间关闭 store 会清理首帧计时器", async () => {
  mock.timers.enable({ apis: ["setTimeout"] });
  const { transport, resyncCalls } = createTransport();
  const store = new ConversationProjectionStore("conversation/session-1", transport);
  try {
    await store.connect();
    await store.close();
    mock.timers.tick(INITIAL_FRAME_WAIT_TIMEOUT_MS * 2);
    await flushMicrotasks();
    assert.equal(resyncCalls.length, 0);
    assert.equal(store.getState().status, "closed");
  } finally {
    mock.timers.reset();
  }
});
