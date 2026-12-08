import {
  type ModelInputMessage,
  type RuntimeMessageEntry,
  createRuntimeToolResultEntry,
  isRuntimeAttachmentEntry,
} from "./message-history.js";

/**
 * 悬空 tool call 的单一闭合文案：实时请求投影、live 历史修补与冷恢复必须一致。
 * 冷恢复过去在 session-history-hydrator 内部维护同一字符串，这里提升为唯一来源。
 */
export const INTERRUPTED_TOOL_RESULT_TEXT = "[Tool execution was interrupted before resume]";

export interface DanglingToolCallRepairResult {
  entries: RuntimeMessageEntry[];
  repairedCount: number;
}

/**
 * provider 要求每个 assistant tool call 在下一个 user/system 消息之前都有 tool result。
 * 写入失败或用户停止会让历史留下悬空调用；这里按声明顺序补一条 error result。
 *
 * 规则与冷恢复（session-history-hydrator）一致：
 * - `providerExecuted` 的调用由 provider 执行，不需要本地结果；
 * - 同一请求重复调用必须幂等：已闭合的调用不会再次补；
 * - 只新增内部 tool result，不移动或改写原有 user/assistant 内容。
 */
export function repairDanglingToolCalls(
  entries: readonly RuntimeMessageEntry[],
): DanglingToolCallRepairResult {
  const repaired: RuntimeMessageEntry[] = [];
  let pending: Array<{ id: string; name: string }> = [];
  let repairedCount = 0;

  const closePending = (): void => {
    if (pending.length === 0) return;
    for (const call of pending) {
      repaired.push(
        createRuntimeToolResultEntry(call.id, call.name, INTERRUPTED_TOOL_RESULT_TEXT, true),
      );
      repairedCount += 1;
    }
    pending = [];
  };

  for (const entry of entries) {
    if (isRuntimeAttachmentEntry(entry)) {
      // attachment 在请求投影里就是 user 角色文本，同样构成回合边界。
      closePending();
      repaired.push(entry);
      continue;
    }

    const message = entry.message;
    if (message.role === "assistant") {
      // 新的 assistant 说明上一组调用再也拿不到结果，必须先补齐再继续。
      closePending();
      repaired.push(entry);
      for (const call of message.toolCalls ?? []) {
        if (call.providerExecuted) continue;
        pending.push({ id: call.id, name: call.name });
      }
      continue;
    }

    if (isToolResultMessage(message)) {
      if (message.toolCallId) {
        pending = pending.filter((call) => call.id !== message.toolCallId);
      }
      repaired.push(entry);
      continue;
    }

    // user / system 是 provider 的回合边界，悬空调用必须在此之前闭合。
    closePending();
    repaired.push(entry);
  }

  closePending();
  return { entries: repaired, repairedCount };
}

function isToolResultMessage(message: ModelInputMessage): boolean {
  if (message.role === "tool") return true;
  // 旧恢复把工具结果编码成带 toolCallId 的 user 消息；配对时同等对待。
  return (
    message.role === "user" && (message.toolCallId !== undefined || message.toolName !== undefined)
  );
}
