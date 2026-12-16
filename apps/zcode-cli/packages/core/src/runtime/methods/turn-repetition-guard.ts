import { SessionEventType, traceContextToLogContext } from "../deps.js";
import type { ModelToolCall, TraceContext } from "../deps.js";
import {
  createModelRepetitionLoopError,
  createRepetitionLoopDetector,
  isModelRepetitionLoopError,
  toolCallInputSignature,
  type RepetitionLoopDetection,
} from "../helpers/repetition-loop.js";
import type { AgentRuntimeInternal } from "../internal.js";
import type { RegularTurnLoopState } from "./turn-loop-state.js";

const DEFAULT_REPETITION_LOOP_MAX_RESENDS = 2;
const REASONING_STREAM_KEY = "reasoning";
const TEXT_STREAM_KEY = "text";

export interface ModelStepRepetitionGuard {
  onReasoningDelta(text: string): void;
  onTextDelta(text: string): void;
  onToolInputDelta(toolCallId: string, delta: string): void;
  onToolCall(toolCall: ModelToolCall): void;
}

const INACTIVE_GUARD: ModelStepRepetitionGuard = {
  onReasoningDelta: () => undefined,
  onTextDelta: () => undefined,
  onToolInputDelta: () => undefined,
  onToolCall: () => undefined,
};

export function createModelStepRepetitionGuard(
  runtime: AgentRuntimeInternal,
  state: RegularTurnLoopState,
): ModelStepRepetitionGuard {
  const maxResends =
    runtime.config.modelAnomalyGuard?.repetitionLoopMaxResends ??
    DEFAULT_REPETITION_LOOP_MAX_RESENDS;
  if (maxResends <= 0 || (state.repetitionLoopResendCount ?? 0) >= maxResends) {
    return INACTIVE_GUARD;
  }
  const detector = createRepetitionLoopDetector();
  const raise = (detection: RepetitionLoopDetection | undefined): void => {
    if (detection) throw createModelRepetitionLoopError(detection);
  };
  return {
    onReasoningDelta: (text) =>
      raise(detector.observeDelta("reasoning", REASONING_STREAM_KEY, text)),
    onTextDelta: (text) => raise(detector.observeDelta("text", TEXT_STREAM_KEY, text)),
    onToolInputDelta: (toolCallId, delta) =>
      raise(detector.observeDelta("tool_input", toolCallId, delta)),
    onToolCall: (toolCall) =>
      raise(detector.observeToolCall(toolCall.name, toolCallInputSignature(toolCall.input))),
  };
}

export async function recordRepetitionLoopFailure(
  runtime: AgentRuntimeInternal,
  state: RegularTurnLoopState,
  error: unknown,
  traceContext: TraceContext,
): Promise<boolean> {
  if (!isModelRepetitionLoopError(error) || state.turnAbortSignal.aborted) return false;
  const { detection } = error;
  state.repetitionLoopResendCount = (state.repetitionLoopResendCount ?? 0) + 1;
  runtime.logger?.warn("Model output degenerated into a repetition loop; re-issuing the request", {
    ...traceContextToLogContext(traceContext),
    event: "model.anomaly.repetition_loop",
    module: "core.runtime",
    compressionRatio: detection.compressionRatio,
    detectionKind: detection.kind,
    generatedChars: detection.generatedChars,
    resendNumber: state.repetitionLoopResendCount,
    stream: detection.stream,
    toolName: detection.toolName,
    unitPreview: detection.unitPreview,
  });
  const warningEvent = runtime.createEvent(
    SessionEventType.ModelAnomalyWarning,
    {
      category: "repetition_loop",
      severity: "warning",
      observedCount: state.repetitionLoopResendCount,
      ...(detection.toolName ? { toolName: detection.toolName } : {}),
      warningInjected: false,
    },
    traceContext,
  );
  await runtime.appendEvent(warningEvent, traceContext);
  state.events.push(warningEvent);
  return true;
}

export function completeRepetitionGuardStep(state: RegularTurnLoopState): void {
  state.repetitionLoopResendCount = 0;
}
