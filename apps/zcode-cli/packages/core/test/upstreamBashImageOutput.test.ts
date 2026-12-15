import assert from "node:assert/strict";
import test from "node:test";
import type { ToolExecutionContext } from "../src/tool/types.js";
import { prepareBashImageOutput } from "../src/tool/handlers/bash-image-output.js";

function dataUrl(mediaType: string, bytes: Uint8Array | number[]): string {
  return `data:${mediaType};base64,${Buffer.from(bytes).toString("base64")}`;
}

function context(overrides: Partial<ToolExecutionContext> = {}): ToolExecutionContext {
  return {
    toolCallId: "call-1",
    traceId: "trace-1",
    spanId: "span-1",
    sessionId: "session-1",
    turnId: "turn-1",
    abortSignal: new AbortController().signal,
    ...overrides,
  } as unknown as ToolExecutionContext;
}

const PNG_BYTES = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a];
const WEBP_BYTES = [0x52, 0x49, 0x46, 0x46, 0x04, 0x00, 0x00, 0x00, 0x57, 0x45, 0x42, 0x50];
const TRUNCATED_WEBP_BYTES = [
  0x52, 0x49, 0x46, 0x46, 0x20, 0x00, 0x00, 0x00, 0x57, 0x45, 0x42, 0x50,
];

test("Bash 图片输出拒绝声明类型与 magic bytes 不一致的数据", async () => {
  const result = await prepareBashImageOutput(
    { inline: dataUrl("image/jpeg", PNG_BYTES) },
    context(),
  );
  assert.equal(result, undefined);
});

test("Bash 图片输出拒绝截断的 WebP", async () => {
  const result = await prepareBashImageOutput(
    { inline: dataUrl("image/webp", TRUNCATED_WEBP_BYTES) },
    context(),
  );
  assert.equal(result, undefined);
  const valid = await prepareBashImageOutput(
    { inline: dataUrl("image/webp", WEBP_BYTES) },
    context(),
  );
  assert.equal(valid?.stdout, dataUrl("image/webp", WEBP_BYTES));
});

test("Bash 图片输出在 resize 失败时回退文本而不是发送原图", async () => {
  const imageProcessorPort = {
    async resizeToFit(): Promise<never> {
      throw new Error("decode failed");
    },
  } as unknown as ToolExecutionContext["imageProcessorPort"];
  const result = await prepareBashImageOutput(
    { inline: dataUrl("image/png", PNG_BYTES) },
    context({ imageProcessorPort }),
  );
  assert.equal(result, undefined);
});

test("Bash 图片输出保留正常 PNG", async () => {
  const result = await prepareBashImageOutput(
    { inline: dataUrl("image/png", PNG_BYTES) },
    context(),
  );
  assert.equal(result?.stdout, dataUrl("image/png", PNG_BYTES));
});
