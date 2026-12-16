import assert from "node:assert/strict";
import test from "node:test";
import { SessionEventType, type SessionEvent } from "@zcode/contracts";
import type { ReasoningRow } from "@zcode/shared/zcode-protocol-v4";
import { ProductProjection } from "../src/zcode-protocol-v4/product-projection.js";

const SESSION_ID = "session-reasoning-duration";
const LOG_EPOCH = "epoch-reasoning-duration";
const TURN_ID = "turn-runtime-reasoning";

function event(
  id: string,
  type: SessionEventType,
  timestampMs: number,
  sequenceNumber: number,
  payload: Record<string, unknown>,
): SessionEvent {
  return {
    id,
    sessionId: SESSION_ID,
    type,
    timestamp: new Date(timestampMs),
    sequenceNumber,
    turnId: TURN_ID,
    payload,
  } as unknown as SessionEvent;
}

test("reasoning 行收口写入权威 durationMs，重启/切换会话不再依赖前端本地计时", () => {
  const projection = new ProductProjection(SESSION_ID, LOG_EPOCH);
  let seq = 0;
  projection.applyEvent(
    event("evt-start", SessionEventType.TurnStarted, 1_000, ++seq, {
      turnNumber: 1,
      input: "思考一下",
      messageId: "msg-user-1",
    }),
  );
  projection.applyEvent(
    event("evt-r-start", SessionEventType.ModelStreaming, 2_000, ++seq, {
      kind: "reasoning_start",
      delta: "",
      done: false,
      assistantMessageId: "msg-assistant-1",
      partId: "part-reasoning-1",
    }),
  );
  projection.applyEvent(
    event("evt-r-delta", SessionEventType.ModelStreaming, 2_500, ++seq, {
      kind: "reasoning_delta",
      delta: "先分析",
      done: false,
      partId: "part-reasoning-1",
    }),
  );
  projection.applyEvent(
    event("evt-r-end", SessionEventType.ModelStreaming, 6_000, ++seq, {
      kind: "reasoning_end",
      delta: "",
      done: false,
      partId: "part-reasoning-1",
    }),
  );
  projection.applyEvent(
    event("evt-complete", SessionEventType.TurnComplete, 6_000, ++seq, {
      resultType: "success",
      duration: 5_000,
    }),
  );
  const reasoningRow = projection
    .getSnapshot()
    .rows.window.find((row): row is ReasoningRow => row.kind === "reasoning");
  assert.ok(reasoningRow);
  assert.equal(reasoningRow.state, "complete");
  assert.equal(reasoningRow.createdAt, 2_000);
  assert.equal(reasoningRow.durationMs, 4_000);
});
