import assert from "node:assert/strict";
import test from "node:test";
import {
  createModelRepetitionLoopError,
  createRepetitionLoopDetector,
  isModelRepetitionLoopError,
  MODEL_REPETITION_LOOP_ERROR_CODE,
} from "../src/runtime/helpers/repetition-loop.js";
import {
  createModelStepRepetitionGuard,
  recordRepetitionLoopFailure,
} from "../src/runtime/methods/turn-repetition-guard.js";
import type { RegularTurnLoopState } from "../src/runtime/methods/turn-loop-state.js";

function state(aborted = false): RegularTurnLoopState {
  const controller = new AbortController();
  if (aborted) controller.abort();
  return {
    turnAbortSignal: controller.signal,
    events: [],
    repetitionLoopResendCount: 0,
  } as unknown as RegularTurnLoopState;
}

function runtimeStub() {
  const events: unknown[] = [];
  return {
    events,
    config: { modelAnomalyGuard: { repetitionLoopMaxResends: 2 } },
    logger: { warn: () => {}, info: () => {}, error: () => {} },
    createEvent: (_type: unknown, payload: unknown) => ({ type: "model_anomaly_warning", payload }),
    appendEvent: async (event: unknown) => {
      events.push(event);
    },
  };
}

test("重复工具调用达到阈值时抛可重试的重复循环错误", () => {
  const detector = createRepetitionLoopDetector();
  for (let index = 0; index < 4; index += 1) {
    assert.equal(detector.observeToolCall("read", '{"path":"a"}'), undefined);
  }
  const detection = detector.observeToolCall("read", '{"path":"a"}');
  assert.equal(detection?.kind, "duplicate_tool_calls");
  assert.equal(detection?.toolName, "read");
  const error = createModelRepetitionLoopError(detection!);
  assert.equal(error.code, MODEL_REPETITION_LOOP_ERROR_CODE);
  assert.equal(error.retryable, true);
  assert.equal(isModelRepetitionLoopError(error), true);
});

test("压缩尾部重复也能被检测并带压缩比", () => {
  const detector = createRepetitionLoopDetector();
  const repeated = "abcdefabcdef".repeat(400);
  const detection = detector.observeDelta("text", "text", repeated);
  assert.equal(detection?.kind, "compressible_tail");
  assert.ok((detection?.compressionRatio ?? 1) < 0.08);
});

test("流式守卫在回调中同步抛错，便于 runtime 立即中止上游请求", () => {
  const runtime = runtimeStub();
  const guard = createModelStepRepetitionGuard(runtime as never, state());
  assert.throws(() => {
    for (let index = 0; index < 5; index += 1) {
      guard.onToolCall({ id: `t${index}`, name: "read", input: { path: "a" } } as never);
    }
  }, (error) => isModelRepetitionLoopError(error));
});

test("重发预算用完后退化为空守卫；失败记录占用预算并发出告警事件", async () => {
  const runtime = runtimeStub();
  const loopState = state();
  let error: unknown;
  try {
    const guard = createModelStepRepetitionGuard(runtime as never, loopState);
    for (let index = 0; index < 5; index += 1) {
      guard.onToolCall({ id: `t${index}`, name: "read", input: { path: "a" } } as never);
    }
  } catch (caught) {
    error = caught;
  }
  assert.ok(error);
  assert.equal(await recordRepetitionLoopFailure(runtime as never, loopState, error, {} as never), true);
  assert.equal(loopState.repetitionLoopResendCount, 1);
  assert.equal(runtime.events.length, 1);
  // 已取消的 turn 不再累计重发预算。
  assert.equal(
    await recordRepetitionLoopFailure(runtimeStub() as never, state(true), error, {} as never),
    false,
  );
});
