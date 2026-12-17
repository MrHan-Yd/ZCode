import type {
  ConversationRow,
  SessionPhase,
  V4ConversationTurnDirectoryEntry,
} from "@zcode/shared/zcode-protocol-v4";

const MAX_CHARS = 220;
const MAX_PARAGRAPHS = 2;

function normalizeParagraphs(text: string): string[] {
  return text
    .trim()
    .split(/\n\s*\n/u)
    .map((paragraph) => paragraph.replace(/\s+/gu, " ").trim())
    .filter(Boolean)
    .slice(0, MAX_PARAGRAPHS);
}

function previewText(texts: readonly string[]): string {
  const paragraphs = normalizeParagraphs(texts.join("\n\n"));
  if (paragraphs.length === 0) return "";
  const text = paragraphs.join("\n");
  if (text.length <= MAX_CHARS) return text;
  return `${text.slice(0, MAX_CHARS - 3).trimEnd()}...`;
}

function isTurnRunning(rows: readonly ConversationRow[], sessionPhase?: SessionPhase): boolean {
  const header = rows.find((row) => row.kind === "turnHeader");
  if (header && header.kind === "turnHeader") {
    if (header.executionKind === "controlOnly") return false;
    return header.state === "running";
  }
  if (
    sessionPhase === "completedSuccess" ||
    sessionPhase === "completedInterrupted" ||
    sessionPhase === "error"
  ) {
    return false;
  }
  return rows.some(
    (row) =>
      (row.kind === "assistantText" && row.state === "streaming") ||
      (row.kind === "toolCall" &&
        (row.status === "running" || row.status === "inputStreaming")),
  );
}

/** 从当前有效分支的完整行派生轻量问题目录；不含正文行，不改变会话事实。 */
export function buildConversationTurnDirectoryEntries(
  rows: readonly ConversationRow[],
  sessionPhase?: SessionPhase,
): V4ConversationTurnDirectoryEntry[] {
  const turnOrder: string[] = [];
  const rowsByTurn = new Map<string, ConversationRow[]>();
  for (const row of rows) {
    let group = rowsByTurn.get(row.turnId);
    if (!group) {
      group = [];
      rowsByTurn.set(row.turnId, group);
      turnOrder.push(row.turnId);
    }
    group.push(row);
  }
  const entries: V4ConversationTurnDirectoryEntry[] = [];
  for (const turnId of turnOrder) {
    const turnRows = rowsByTurn.get(turnId) ?? [];
    const header = turnRows.find((row) => row.kind === "turnHeader");
    // 中枢直接启动的工作流轮次无真实用户气泡，与客户端 buildConversationTurnNavigatorUnitItems 一致跳过。
    if (header && header.kind === "turnHeader" && header.origin === "workflowLaunch") continue;
    const userInputs = turnRows.filter(
      (row) => row.kind === "userInput" && row.origin === "realUser",
    );
    if (userInputs.length === 0) continue;
    const running = isTurnRunning(turnRows, sessionPhase);
    const assistantTexts = turnRows
      .filter((row) => row.kind === "assistantText")
      .map((row) => (row.kind === "assistantText" ? row.text : ""));
    const assistantPreview = assistantTexts.length > 0 ? previewText(assistantTexts) : null;
    const assistantPreviewKind =
      assistantTexts.length > 0 ? "text" : running ? "running" : "empty";
    userInputs.forEach((row, queryIndex) => {
      if (row.kind !== "userInput") return;
      entries.push({
        key: `${turnId}:query:${row.entityId ?? row.rowId}`,
        turnId,
        rowId: row.rowId,
        userPreview: previewText([row.text]),
        assistantPreview,
        assistantPreviewKind,
        isRunning: running && queryIndex === userInputs.length - 1,
      });
    });
  }
  return entries;
}
