import assert from "node:assert/strict";
import test from "node:test";
import type { LogContext, Logger, ModelInputMessage, ModelToolContract } from "@zcode/contracts";
import { toWellFormedModelRequest } from "../src/model/runner.js";
import type { AiSdkModelTextRequest } from "../src/model/runner-runtime.js";

const SANITIZED_EVENT = "model.request.lone_surrogate_sanitized";
const LONE_HIGH = "🚀".slice(0, 1);
const REPLACEMENT = "\uFFFD";

class Payload {
  text = `payload ${LONE_HIGH}`;
}

function createRequest(
  fields: Pick<AiSdkModelTextRequest, "messages"> & Partial<AiSdkModelTextRequest>,
): AiSdkModelTextRequest {
  return {
    abortSignal: new AbortController().signal,
    metadata: { querySource: "main_turn" },
    ...fields,
  };
}

function jsTool(): ModelToolContract {
  return {
    name: "js",
    description: "run",
    inputSchema: { type: "object", properties: { code: { type: "string" } } },
  };
}

function captureLogger(): { logger: Logger; warnings: Array<{ event?: unknown }> } {
  const warnings: Array<{ event?: unknown }> = [];
  const logger: Logger = {
    child: () => logger,
    debug: () => {},
    info: () => {},
    warn: (_message: string, context?: LogContext) => {
      warnings.push(context ?? {});
    },
    error: () => {},
  };
  return { logger, warnings };
}

test("合法请求原样返回同一个对象，不记日志", () => {
  const { logger, warnings } = captureLogger();
  const request = createRequest({
    messages: [{ role: "user", content: "deploy 🚀" }],
    tools: [jsTool()],
  });
  assert.equal(toWellFormedModelRequest(request, logger), request);
  assert.deepEqual(warnings, []);
});

test("只复制改动路径并替换孤立代理项，不改调用方对象", () => {
  const cleanBlock = { type: "text" as const, text: "clean" };
  const dirty: ModelInputMessage = {
    role: "tool",
    toolCallId: "call_1",
    toolName: "js",
    content: [cleanBlock, { type: "text", text: `bad ${LONE_HIGH}` }],
  };
  const request = createRequest({ messages: [dirty] });
  const result = toWellFormedModelRequest(request);
  assert.notEqual(result, request);
  assert.notEqual(result.messages[0], dirty);
  const content = result.messages[0]!.content as Array<{ type: string; text: string }>;
  assert.equal(content[0], cleanBlock);
  assert.equal(content[1]!.text, `bad ${REPLACEMENT}`);
  assert.equal((dirty.content as Array<{ text: string }>)[1]!.text, `bad ${LONE_HIGH}`);
  assert.equal(Object.hasOwn(result, "tools"), false);
});

test("二进制与类实例原样保留，即使实例字段里有孤立代理项", () => {
  const bytes = new Uint8Array([1, 2, 3]);
  const payload = new Payload();
  const request = createRequest({
    messages: [
      {
        role: "assistant",
        content: "",
        toolCalls: [
          {
            id: "call_1",
            name: "js",
            input: { bytes, payload, note: `x ${LONE_HIGH}` },
          },
        ],
      },
    ],
  });
  const input = toWellFormedModelRequest(request).messages[0]!.toolCalls![0]!.input as Record<
    string,
    unknown
  >;
  assert.equal(input.bytes, bytes);
  assert.equal(input.payload, payload);
  assert.equal(payload.text, `payload ${LONE_HIGH}`);
  assert.equal(input.note, `x ${REPLACEMENT}`);
});

test("工具只检查 name/description/inputSchema，其余字段原样保留", () => {
  const outputSchema = { type: "string", description: `output ${LONE_HIGH}` };
  const onlyUnsent: ModelToolContract = { ...jsTool(), outputSchema };
  const request = createRequest({
    messages: [{ role: "user", content: "hi" }],
    tools: [onlyUnsent],
  });
  const result = toWellFormedModelRequest(request);
  assert.equal(result, request);
  assert.equal(result.tools, request.tools);
});

test("深层嵌套不栈溢出，循环引用不死循环", () => {
  let nested: Record<string, unknown> = { leaf: `deep ${LONE_HIGH}` };
  for (let level = 0; level < 5_000; level += 1) nested = { child: nested };
  const cyclic: Record<string, unknown> = { note: `loop ${LONE_HIGH}` };
  cyclic.self = cyclic;
  const cyclicRequest = createRequest({
    messages: [
      {
        role: "assistant",
        content: "",
        toolCalls: [{ id: "call_1", name: "js", input: cyclic }],
      },
    ],
  });
  const cyclicInput = toWellFormedModelRequest(cyclicRequest).messages[0]!.toolCalls![0]!
    .input as Record<string, unknown>;
  assert.equal(cyclicInput.note, `loop ${REPLACEMENT}`);
  assert.equal(cyclicInput.self, cyclic);

  const nestedRequest = createRequest({
    messages: [
      {
        role: "assistant",
        content: "",
        toolCalls: [{ id: "call_1", name: "js", input: nested }],
      },
    ],
  });
  let current = toWellFormedModelRequest(nestedRequest).messages[0]!.toolCalls![0]!.input as Record<
    string,
    unknown
  >;
  while (current.child) current = current.child as Record<string, unknown>;
  assert.equal(current.leaf, `deep ${REPLACEMENT}`);
});

test("数组副本保留空位，替换时只计数改动字符串", () => {
  const { logger, warnings } = captureLogger();
  const sparse = [`a ${LONE_HIGH}`, , ,];
  const request = createRequest({
    messages: [
      {
        role: "assistant",
        content: "",
        toolCalls: [{ id: "call_1", name: "js", input: sparse }],
      },
      { role: "user", content: "clean" },
    ],
  });
  const result = toWellFormedModelRequest(request, logger);
  const input = result.messages[0]!.toolCalls![0]!.input as unknown[];
  assert.equal(result.messages[1], request.messages[1]);
  assert.notEqual(input, sparse);
  assert.equal(input.length, 3);
  assert.equal(input[0], `a ${REPLACEMENT}`);
  assert.equal(1 in input, false);
  assert.deepEqual(warnings, [
    { event: SANITIZED_EVENT, querySource: "main_turn", replacedStrings: 1 },
  ]);
});
