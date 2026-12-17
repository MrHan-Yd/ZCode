import type { MessageWithParts } from "./session-store.port.js";

export const SESSION_TAIL_PREVIEW_MAX_TEXT_CHARS = 2_000;

export interface SessionTailPreviewMessage {
  id: string;
  role: "user" | "assistant";
  createdAt: number;
  text: string;
  toolCallCount: number;
}

export interface SessionTailPreviewResult {
  hasMore: boolean;
  messages: SessionTailPreviewMessage[];
}

/** 只读预览原始行：worker 用 SQL 提取，只携带预览需要的字段。 */
export interface SessionTailPreviewRawMessage {
  id: string;
  createdAt: number;
  role: string | null;
  synthetic?: boolean | number | null;
  source?: string | null;
}

export interface SessionTailPreviewRawPart {
  messageID: string;
  type: string | null;
  text?: string | null;
  ignored?: boolean | number | null;
  synthetic?: boolean | number | null;
}

export interface SessionTailPreviewFromRawInput {
  hasMore: boolean;
  messages: readonly SessionTailPreviewRawMessage[];
  parts: readonly SessionTailPreviewRawPart[];
  maxTextChars?: number;
}

function isTruthyFlag(value: boolean | number | null | undefined): boolean {
  return value === true || value === 1;
}

/**
 * 尾部预览的统一过滤/截断规则：旧 `tailMessages` 路径与轻量 worker 路径共用，
 * 避免正文、合成消息、共享上下文和工具计数的口径漂移。
 */
export function buildSessionTailPreviewFromRaw(
  input: SessionTailPreviewFromRawInput,
): SessionTailPreviewResult {
  const maxTextChars = input.maxTextChars ?? SESSION_TAIL_PREVIEW_MAX_TEXT_CHARS;
  const partsByMessage = new Map<string, SessionTailPreviewRawPart[]>();
  for (const part of input.parts) {
    const list = partsByMessage.get(part.messageID) ?? [];
    list.push(part);
    partsByMessage.set(part.messageID, list);
  }
  const messages: SessionTailPreviewMessage[] = [];
  for (const message of input.messages) {
    if (message.role !== "user" && message.role !== "assistant") continue;
    if (
      message.role === "user" &&
      (isTruthyFlag(message.synthetic) ||
        message.source === "shared_context")
    ) {
      continue;
    }
    let text = "";
    let toolCallCount = 0;
    for (const part of partsByMessage.get(message.id) ?? []) {
      if (part.type === "tool") {
        toolCallCount += 1;
        continue;
      }
      if (
        part.type !== "text" ||
        isTruthyFlag(part.ignored) ||
        isTruthyFlag(part.synthetic)
      ) {
        continue;
      }
      const trimmed = (part.text ?? "").trim();
      if (!trimmed) continue;
      text = text ? `${text}\n\n${trimmed}` : trimmed;
    }
    if (!text && toolCallCount === 0) continue;
    messages.push({
      id: String(message.id),
      role: message.role,
      createdAt: message.createdAt,
      text: text.length > maxTextChars ? `${text.slice(0, maxTextChars)}…` : text,
      toolCallCount,
    });
  }
  return { hasMore: input.hasMore, messages };
}

export function buildSessionTailPreviewFromMessages(input: {
  messages: readonly MessageWithParts[];
  hasMore: boolean;
  maxTextChars?: number;
}): SessionTailPreviewResult {
  const rawMessages: SessionTailPreviewRawMessage[] = [];
  const rawParts: SessionTailPreviewRawPart[] = [];
  for (const message of input.messages) {
    rawMessages.push({
      id: String(message.info.id),
      createdAt: message.info.time.created,
      role: message.info.role,
      synthetic: "synthetic" in message.info ? message.info.synthetic : undefined,
      source: "source" in message.info ? message.info.source : undefined,
    });
    for (const part of message.parts) {
      rawParts.push({
        messageID: String(message.info.id),
        type: part.type,
        ...(part.type === "text" ? { text: part.text } : {}),
        ...("ignored" in part ? { ignored: part.ignored } : {}),
        ...("synthetic" in part ? { synthetic: part.synthetic } : {}),
      });
    }
  }
  return buildSessionTailPreviewFromRaw({
    hasMore: input.hasMore,
    messages: rawMessages,
    parts: rawParts,
    ...(input.maxTextChars !== undefined ? { maxTextChars: input.maxTextChars } : {}),
  });
}
