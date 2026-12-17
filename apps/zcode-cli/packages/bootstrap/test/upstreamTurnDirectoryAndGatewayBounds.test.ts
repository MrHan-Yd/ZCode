import assert from "node:assert/strict";
import test from "node:test";
import { SessionEventType, type SessionEvent } from "@zcode/contracts";
import { buildConversationTurnDirectoryEntries } from "../src/zcode-protocol-v4/turn-directory.js";
import { ConversationTopicPublisher } from "../src/zcode-protocol-v4/conversation-topic-publisher.js";
import { ConversationV4Gateway } from "../src/zcode-protocol-v4/v4-gateway.js";

const SESSION_ID = "sess-turn-dir-bounds";
const LOG_EPOCH = "epoch-1";

function turnStarted(seq: number, turnId: string, turnNumber: number, text: string): SessionEvent {
  return {
    id: `evt-start-${seq}`,
    sessionId: SESSION_ID,
    type: SessionEventType.TurnStarted,
    sequenceNumber: seq,
    timestamp: new Date(1000 + seq),
    turnId,
    payload: {
      turnNumber,
      messageId: `msg-${seq}`,
      input: text,
    },
  } as unknown as SessionEvent;
}

function textStart(seq: number, turnId: string): SessionEvent {
  return {
    id: `evt-text-start-${seq}`,
    sessionId: SESSION_ID,
    type: SessionEventType.ModelStreaming,
    sequenceNumber: seq,
    timestamp: new Date(1000 + seq),
    turnId,
    payload: {
      kind: "text_start",
      id: `part-${turnId}`,
    },
  } as unknown as SessionEvent;
}

function textDelta(seq: number, turnId: string, text: string): SessionEvent {
  return {
    id: `evt-text-${seq}`,
    sessionId: SESSION_ID,
    type: SessionEventType.ModelStreaming,
    sequenceNumber: seq,
    timestamp: new Date(1000 + seq),
    turnId,
    payload: {
      kind: "text_delta",
      id: `part-${turnId}`,
      delta: text,
    },
  } as unknown as SessionEvent;
}

function turnComplete(seq: number, turnId: string): SessionEvent {
  return {
    id: `evt-done-${seq}`,
    sessionId: SESSION_ID,
    type: SessionEventType.TurnComplete,
    sequenceNumber: seq,
    timestamp: new Date(1000 + seq),
    turnId,
    payload: {
      resultType: "success",
      duration: 100,
    },
  } as unknown as SessionEvent;
}

test("Publisher.getTurnDirectory 与 getRowsAround 返回一致的分页目录与有界锚点窗口", () => {
  const publisher = new ConversationTopicPublisher(SESSION_ID, LOG_EPOCH);
  let seq = 1;
  for (let turn = 1; turn <= 6; turn += 1) {
    const turnId = `turn-${turn}`;
    publisher.ingest(turnStarted(seq++, turnId, turn, `第 ${turn} 轮问题`));
    publisher.ingest(textStart(seq++, turnId));
    publisher.ingest(textDelta(seq++, turnId, `第 ${turn} 轮回答`));
    publisher.ingest(turnComplete(seq++, turnId));
  }

  const fullDir = buildConversationTurnDirectoryEntries(publisher.getSnapshot().rows.window);
  assert.equal(fullDir.length, 6);
  assert.equal(fullDir[0]?.userPreview, "第 1 轮问题");
  assert.equal(fullDir[0]?.assistantPreview, "第 1 轮回答");
  assert.equal(fullDir[0]?.assistantPreviewKind, "text");

  const page1 = publisher.getTurnDirectory({ limit: 2 });
  assert.equal(page1.entries.length, 2);
  assert.equal(page1.totalCount, 6);
  assert.ok(page1.nextCursor);

  const page2 = publisher.getTurnDirectory({
    afterRowId: Number(page1.nextCursor),
    limit: 2,
  });
  assert.equal(page2.entries.length, 2);
  assert.ok(page2.nextCursor);

  const page3 = publisher.getTurnDirectory({
    afterRowId: Number(page2.nextCursor),
    limit: 5,
  });
  assert.equal(page3.entries.length, 2);
  assert.equal(page3.nextCursor, null);
  assert.deepEqual(
    [...page1.entries, ...page2.entries, ...page3.entries].map((entry) => entry.rowId),
    fullDir.map((entry) => entry.rowId),
  );

  const anchorRowId = fullDir[3]!.rowId;
  const around = publisher.getRowsAround({
    anchorRowId,
    beforeLimit: 2,
    afterLimit: 2,
  });
  assert.ok(around.rows.some((row) => row.rowId === anchorRowId));
  assert.ok(around.rows.length <= 5);
  assert.equal(around.hasOlder, true);
  assert.equal(around.hasNewer, true);
  assert.equal(around.atLogEpoch, LOG_EPOCH);
});

test("ConversationV4Gateway 去重/已提交事件集合保持有界，支持乱序排空并在 disposeSession 时清零", () => {
  const gateway = new ConversationV4Gateway({
    sessionExists: (id) => id === SESSION_ID,
    emitWireFrame: () => {},
    executeCommand: async () => undefined,
  });

  try {
    // 乱序投递：seq=2 先到，seq=1 后到；两者必须按序排空且重复 ID 被拒绝。
    const ev2 = textStart(2, "turn-1");
    const ev1 = turnStarted(1, "turn-1", 1, "hello");
    gateway.ingest(SESSION_ID, ev2);
    gateway.ingest(SESSION_ID, ev1);
    // 重复投递同一事件不产生重复行。
    gateway.ingest(SESSION_ID, ev1);
    gateway.ingest(SESSION_ID, ev2);

    // 灌入超过上限的大量 live 事件，验证 rawSeenEventIds / rawAppliedEventIds 受上限约束。
    for (let index = 3; index <= 5_200; index += 1) {
      gateway.ingest(SESSION_ID, textDelta(index, "turn-1", "a"));
    }
    const midDiag = gateway.collectMemoryDiagnostics();
    assert.equal(midDiag.rawSeqStates, 1);
    assert.ok(
      (midDiag.rawSeenEventIds ?? 0) <= 5_000,
      `rawSeenEventIds 应受上限约束，实际=${midDiag.rawSeenEventIds}`,
    );
    assert.ok(
      (midDiag.rawAppliedEventIds ?? 0) <= 4_096,
      `rawAppliedEventIds 应受上限约束，实际=${midDiag.rawAppliedEventIds}`,
    );
    assert.equal(midDiag.rawFailedEvents, 0);

    gateway.disposeSession(SESSION_ID);
    const afterDiag = gateway.collectMemoryDiagnostics();
    assert.equal(afterDiag.publishers, 0);
    assert.equal(afterDiag.rawSeqStates, 0);
    assert.equal(afterDiag.rawSeenEventIds, 0);
    assert.equal(afterDiag.rawAppliedEventIds, 0);
    assert.equal(afterDiag.rawFailedEvents, 0);
  } finally {
    gateway.dispose();
  }
});
