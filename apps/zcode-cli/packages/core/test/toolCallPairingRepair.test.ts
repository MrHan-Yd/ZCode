import assert from "node:assert/strict";
import test from "node:test";

import {
  type RuntimeMessageEntry,
  type RuntimeMessageMessageEntry,
  createRuntimeAssistantEntry,
  createRuntimeToolResultEntry,
  createRuntimeUserEntry,
} from "../src/agent/message-history.js";
import {
  INTERRUPTED_TOOL_RESULT_TEXT,
  repairDanglingToolCalls,
} from "../src/agent/tool-call-pairing.js";
import { buildProviderRequestMessages } from "../src/runtime/helpers/provider-request-messages.js";

function toolCalls(...ids: string[]) {
  return ids.map((id) => ({ id, name: "Read", input: { file_path: `${id}.ts` } }));
}

function assistant(
  calls: ReadonlyArray<{
    id: string;
    name: string;
    input: unknown;
    providerExecuted?: boolean;
  }>,
): RuntimeMessageEntry {
  return createRuntimeAssistantEntry("", calls);
}

function toolResult(id: string): RuntimeMessageEntry {
  return createRuntimeToolResultEntry(id, "Read", "ok", false);
}

function roles(entries: readonly RuntimeMessageEntry[]): string[] {
  return entries.map((entry) =>
    entry.kind === "attachment" ? `attachment:${entry.metadata.source}` : entry.message.role,
  );
}

test("在下一条 user 消息前按声明顺序补齐缺失的 tool result", () => {
  const repaired = repairDanglingToolCalls([
    assistant(toolCalls("call_a", "call_b", "call_c")),
    toolResult("call_a"),
    createRuntimeUserEntry("继续"),
  ]);

  assert.equal(repaired.repairedCount, 2);
  assert.deepEqual(roles(repaired.entries), ["assistant", "tool", "tool", "tool", "user"]);
  const toolEntries = repaired.entries.filter(
    (entry): entry is RuntimeMessageMessageEntry =>
      entry.kind !== "attachment" && entry.message.role === "tool",
  );
  assert.equal(toolEntries[1]?.message.toolCallId, "call_b");
  assert.equal(toolEntries[2]?.message.toolCallId, "call_c");
  assert.equal(toolEntries[1]?.message.content, INTERRUPTED_TOOL_RESULT_TEXT);
  assert.equal(toolEntries[1]?.message.isError, true);
});

test("历史末尾仍未闭合的 tool call 也会补齐", () => {
  const repaired = repairDanglingToolCalls([assistant(toolCalls("call_tail"))]);

  assert.equal(repaired.repairedCount, 1);
  assert.deepEqual(roles(repaired.entries), ["assistant", "tool"]);
});

test("正常配对不改动顺序也不新增消息", () => {
  const entries = [
    createRuntimeUserEntry("question"),
    assistant(toolCalls("call_ok")),
    toolResult("call_ok"),
    createRuntimeUserEntry("next"),
  ];
  const repaired = repairDanglingToolCalls(entries);

  assert.equal(repaired.repairedCount, 0);
  assert.deepEqual(repaired.entries, entries);
});

test("providerExecuted 的 tool call 不需要本地结果", () => {
  const repaired = repairDanglingToolCalls([
    assistant([{ id: "call_server", name: "web_search", input: {}, providerExecuted: true }]),
  ]);

  assert.equal(repaired.repairedCount, 0);
  assert.deepEqual(roles(repaired.entries), ["assistant"]);
});

test("同一历史重复修补是幂等的", () => {
  const first = repairDanglingToolCalls([assistant(toolCalls("call_x", "call_y"))]);
  const second = repairDanglingToolCalls(first.entries);

  assert.equal(second.repairedCount, 0);
  assert.deepEqual(second.entries, first.entries);
});

test("provider 请求投影会补上悬空调用并报告修补数量", () => {
  const projection = buildProviderRequestMessages({
    entries: [
      createRuntimeUserEntry("question"),
      assistant(toolCalls("call_missing")),
      createRuntimeUserEntry("继续"),
    ],
    useMidConversationSystem: false,
  });

  assert.deepEqual(
    projection.messages.map((message) => message.role),
    ["user", "assistant", "tool", "user"],
  );
  assert.equal(projection.messages[2]?.toolCallId, "call_missing");
  assert.equal(projection.diagnostics.repairedToolCallCount, 1);
});
