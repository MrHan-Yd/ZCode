import assert from "node:assert/strict";
import test from "node:test";
import { readUnparsedToolInput, type Logger } from "@zcode/contracts";
import { normalizeModelToolInput } from "../src/model/tool-input-normalization.js";

function captureLogger(): { logger: Logger; events: Array<Record<string, unknown>> } {
  const events: Array<Record<string, unknown>> = [];
  const logger: Logger = {
    child: () => logger,
    debug: () => {},
    info: () => {},
    warn: (_message: string, context?: Record<string, unknown>) => {
      if (context) events.push(context);
    },
    error: () => {},
  };
  return { logger, events };
}

test("非法 JSON 工具入参带进程内标记且序列化仍为 {}", () => {
  const { logger, events } = captureLogger();
  const raw = '{"path":';
  const result = normalizeModelToolInput(raw, {
    logger,
    source: "streamText",
    toolName: "Read",
  });
  assert.deepEqual(readUnparsedToolInput(result), { preview: raw, length: raw.length });
  assert.equal(JSON.stringify(result), "{}");
  assert.equal(events.at(-1)?.recovery, "unparsed_marker");
});

test("空白入参按未给参数处理，不产生解析错误标记", () => {
  const result = normalizeModelToolInput("   \n\t ", {
    source: "generateText",
    toolName: "Read",
  });
  assert.deepEqual(result, {});
  assert.equal(readUnparsedToolInput(result), undefined);
});

test("合法 JSON 原样解析，null 仍降级为空对象", () => {
  assert.deepEqual(
    normalizeModelToolInput('{"path":"a.ts"}', { source: "streamText", toolName: "Read" }),
    { path: "a.ts" },
  );
  const nullResult = normalizeModelToolInput("null", {
    source: "streamText",
    toolName: "Read",
  });
  assert.deepEqual(nullResult, {});
  assert.equal(readUnparsedToolInput(nullResult), undefined);
});
