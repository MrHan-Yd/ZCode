import { deflateSync } from "node:zlib";
import { stableJson } from "./model-anomaly.js";

// 单轮回复重复循环检测（model-anomaly-fallbacks §5）。阈值沿用官方实现：
// 窗口太短会把规整表格/长代码误判为重复，压缩比阈值过宽会增加误报。
const REPETITION_WINDOW_CHARS = 4_000;
const REPETITION_CHECK_STEP_CHARS = 256;
const REPETITION_COMPRESSION_RATIO = 0.08;
const REPETITION_DEFLATE_LEVEL = 6;
const DUPLICATE_TOOL_CALLS_IN_ONE_RESPONSE = 5;
const REPETITION_BUFFER_KEEP_CHARS = REPETITION_WINDOW_CHARS * 2;
const REPETITION_BUFFER_TRIM_CHARS = REPETITION_WINDOW_CHARS * 4;
const REPETITION_UNIT_PREVIEW_CHARS = 80;

export const MODEL_REPETITION_LOOP_ERROR_CODE = "model_repetition_loop";
export const MODEL_REPETITION_LOOP_ERROR_NAME = "ModelRepetitionLoopError";

export type RepetitionLoopStreamKind = "reasoning" | "text" | "tool_input";

export interface RepetitionLoopDetection {
  kind: "compressible_tail" | "duplicate_tool_calls";
  stream: RepetitionLoopStreamKind;
  compressionRatio?: number;
  generatedChars: number;
  unitPreview: string;
  toolName?: string;
}

interface StreamBuffer {
  text: string;
  nextCheckAt: number;
}

export interface RepetitionLoopDetector {
  observeDelta(
    stream: RepetitionLoopStreamKind,
    key: string,
    delta: string,
  ): RepetitionLoopDetection | undefined;
  observeToolCall(toolName: string, inputSignature: string): RepetitionLoopDetection | undefined;
}

/**
 * 按「一次模型请求」创建。每一路输出（reasoning、text、每个 tool call 参数）单独计算，
 * 只读文本增量，不依赖 provider logprobs。
 */
export function createRepetitionLoopDetector(): RepetitionLoopDetector {
  const buffers = new Map<string, StreamBuffer>();
  const toolCallCounts = new Map<string, number>();
  let generatedChars = 0;

  return {
    observeDelta(stream, key, delta) {
      if (delta.length === 0) return undefined;
      generatedChars += delta.length;
      const bufferKey = `${stream}:${key}`;
      const buffer = buffers.get(bufferKey) ?? { text: "", nextCheckAt: REPETITION_WINDOW_CHARS };
      buffer.text += delta;
      if (buffer.text.length > REPETITION_BUFFER_TRIM_CHARS) {
        const dropped = buffer.text.length - REPETITION_BUFFER_KEEP_CHARS;
        buffer.text = buffer.text.slice(dropped);
        buffer.nextCheckAt = Math.max(REPETITION_WINDOW_CHARS, buffer.nextCheckAt - dropped);
      }
      buffers.set(bufferKey, buffer);
      while (buffer.text.length >= buffer.nextCheckAt) {
        const end = buffer.nextCheckAt;
        buffer.nextCheckAt += REPETITION_CHECK_STEP_CHARS;
        const window = buffer.text.slice(end - REPETITION_WINDOW_CHARS, end);
        const ratio = compressionRatio(window);
        if (ratio < REPETITION_COMPRESSION_RATIO) {
          return {
            kind: "compressible_tail",
            stream,
            compressionRatio: Number(ratio.toFixed(4)),
            generatedChars,
            unitPreview: window.slice(-REPETITION_UNIT_PREVIEW_CHARS),
          };
        }
      }
      return undefined;
    },

    observeToolCall(toolName, inputSignature) {
      const signature = `${JSON.stringify(toolName)}:${inputSignature}`;
      const count = (toolCallCounts.get(signature) ?? 0) + 1;
      toolCallCounts.set(signature, count);
      if (count < DUPLICATE_TOOL_CALLS_IN_ONE_RESPONSE) return undefined;
      return {
        kind: "duplicate_tool_calls",
        stream: "tool_input",
        generatedChars,
        toolName,
        unitPreview: inputSignature.slice(0, REPETITION_UNIT_PREVIEW_CHARS),
      };
    },
  };
}

export interface StableToolInputSignature {
  stableJson(value: unknown): string;
}

export function toolCallInputSignature(input: unknown): string {
  return stableJson(input);
}

export interface ModelRepetitionLoopError extends Error {
  code: typeof MODEL_REPETITION_LOOP_ERROR_CODE;
  detection: RepetitionLoopDetection;
  retryable: true;
}

export function createModelRepetitionLoopError(
  detection: RepetitionLoopDetection,
): ModelRepetitionLoopError {
  const error = new Error(
    `Model output degenerated into a repetition loop in ${detection.stream}; the response is discarded and the request re-issued.`,
  ) as ModelRepetitionLoopError;
  error.name = MODEL_REPETITION_LOOP_ERROR_NAME;
  error.code = MODEL_REPETITION_LOOP_ERROR_CODE;
  error.detection = detection;
  error.retryable = true;
  return error;
}

export function isModelRepetitionLoopError(error: unknown): error is ModelRepetitionLoopError {
  return (
    error instanceof Error &&
    (error as Partial<ModelRepetitionLoopError>).code === MODEL_REPETITION_LOOP_ERROR_CODE &&
    (error as Partial<ModelRepetitionLoopError>).detection !== undefined
  );
}

function compressionRatio(window: string): number {
  const bytes = Buffer.from(window, "utf8");
  if (bytes.byteLength === 0) return 1;
  return deflateSync(bytes, { level: REPETITION_DEFLATE_LEVEL }).byteLength / bytes.byteLength;
}
