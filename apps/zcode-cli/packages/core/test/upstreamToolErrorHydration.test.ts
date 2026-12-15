import assert from "node:assert/strict";
import test from "node:test";
import type {
  AssistantMessageInfo,
  MessagePart,
  MessageWithParts,
  PartId,
  ToolPart,
} from "@zcode/contracts";
import { MessageHistoryImpl } from "../src/agent/message-history.js";
import { hydrateMessageHistoryFromSession } from "../src/agent/session-history-hydrator.js";
import { completedToolPartMetadata } from "../src/runtime/methods/tool-part-metadata.js";

function assistantInfo(): AssistantMessageInfo {
  return {
    id: "msg-1" as AssistantMessageInfo["id"],
    sessionID: "session-1" as AssistantMessageInfo["sessionID"],
    role: "assistant",
    time: { created: 1, completed: 2 },
    parentID: "user-1" as AssistantMessageInfo["parentID"],
    mode: "default",
    agent: "main",
    path: { cwd: "F:/repo", root: "F:/repo" },
    cost: 0,
    tokens: { input: 1, output: 1, reasoning: 0, cache: { read: 0, write: 0 } },
  };
}

function completedToolPart(metadata: Record<string, unknown>): ToolPart {
  return {
    id: "p1" as PartId,
    sessionID: "session-1" as ToolPart["sessionID"],
    messageID: "msg-1" as ToolPart["messageID"],
    type: "tool",
    callID: "call-1",
    declarationIndex: 0,
    tool: "Bash",
    state: {
      status: "completed",
      input: { command: "false" },
      output: "command failed",
      title: "Bash",
      metadata,
      time: { start: 1, end: 2 },
    },
  };
}

async function toolResultEntry(metadata: Record<string, unknown>) {
  const history = new MessageHistoryImpl();
  history.init();
  const messages: MessageWithParts[] = [
    { info: assistantInfo(), parts: [completedToolPart(metadata)] as MessagePart[] },
  ];
  await hydrateMessageHistoryFromSession({ history, messages });
  const entry = history
    .toRuntimeEntries()
    .find((item) => item.kind !== "attachment" && item.message.role === "tool");
  assert.ok(entry && entry.kind !== "attachment");
  assert.equal(entry.message.role, "tool");
  if (entry.message.role !== "tool") throw new Error("unreachable");
  return entry.message;
}

test("completed tool metadata 记录错误结果的 providerIsError", () => {
  const result = {
    toolCallId: "call-1",
    toolName: "Bash",
    success: true,
    output: { isError: true },
    durationMs: 1,
    startedAt: new Date(0),
    completedAt: new Date(1),
  } as Parameters<typeof completedToolPartMetadata>[0];
  assert.equal(completedToolPartMetadata(result).providerIsError, true);

  const success = {
    ...result,
    output: "ok",
  } as Parameters<typeof completedToolPartMetadata>[0];
  assert.equal(completedToolPartMetadata(success).providerIsError, undefined);
});

test("冷恢复按 providerIsError 还原 tool_result is_error，旧 part 默认成功", async () => {
  const errorTool = await toolResultEntry({ schemaVersion: 1, providerIsError: true });
  assert.equal(errorTool.isError, true);

  const legacyTool = await toolResultEntry({ schemaVersion: 1 });
  assert.equal(legacyTool.isError, false);
});
