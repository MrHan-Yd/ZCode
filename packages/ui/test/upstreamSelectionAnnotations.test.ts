import assert from "node:assert/strict";
import test from "node:test";
import {
  appendConversationSelectionReference,
  buildPromptWithConversationSelections,
  createConversationSelectionReference,
  parsePromptConversationSelections,
  retainSelectionCommentsWithLiveSource,
  type ConversationSelectionReference,
  type MessageSelectionReference,
} from "../src/lib/conversationSelectionReference.js";

function messageReference(
  rowId: number,
  overrides: Partial<Omit<MessageSelectionReference, "id">> = {},
): ConversationSelectionReference {
  return createConversationSelectionReference({
    contentType: "assistant" as const,
    sourceSessionId: "session-1",
    sourceRowId: rowId,
    text: `selection ${rowId}`,
    ...overrides,
  });
}

test("对话批注不再限制 8 条，并按追加顺序保留", () => {
  let refs: readonly ConversationSelectionReference[] = [];
  for (let index = 0; index < 9; index += 1) {
    const result = appendConversationSelectionReference(refs, messageReference(index + 1));
    assert.equal(result.ok, true);
    if (result.ok) refs = result.references;
  }
  assert.equal(refs.length, 9);
});

test("批注评论与来源随 userselect 块发送并可从历史恢复", () => {
  const reference = messageReference(7, {
    text: "被选中的回答",
    comment: "  这里的结论需要再确认  ",
    agent: "Explore",
    anchor: { regionIndex: 0, start: 2, end: 9, rangeText: "被选中的回答" },
  });
  const prompt = buildPromptWithConversationSelections("请检查", [reference]);
  assert.match(prompt, /# userselect:\n```userselect\n/);
  const payload = JSON.parse(prompt.slice(prompt.indexOf("```userselect\n") + 14).replace(/\n```$/, "")) as unknown;
  assert.deepEqual(payload, [
    {
      text: "被选中的回答",
      agent: "Explore",
      comment: "  这里的结论需要再确认  ",
    },
  ]);
  const parsed = parsePromptConversationSelections(prompt);
  assert.equal(parsed.visibleContent, "请检查");
  assert.deepEqual(parsed.references, [
    {
      text: "被选中的回答",
      agent: "Explore",
      comment: "  这里的结论需要再确认  ",
    },
  ]);
});

test("同段再次批注会更新评论而不是被去重吞掉", () => {
  const first = messageReference(3, { text: "同一段", comment: "第一条评论" });
  const second = messageReference(3, { text: "同一段", comment: "第二条评论" });
  const added = appendConversationSelectionReference([first], second);
  assert.equal(added.ok, true);
  assert.equal(added.ok && added.duplicate, true);
  assert.equal(added.ok && added.references[0]?.comment, "第二条评论");
});

test("rewind 删除来源行后只清理带评论的批注", () => {
  const commented = messageReference(12, { text: "回答", comment: "批注" });
  const plain = messageReference(13, { text: "另一段" });
  const retained = retainSelectionCommentsWithLiveSource(
    [commented, plain],
    "session-1",
    { window: [{ rowId: 2 }], firstRowId: 2 },
  );
  assert.deepEqual(retained, [plain]);
});
