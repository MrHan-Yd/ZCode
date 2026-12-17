import assert from "node:assert/strict";
import test from "node:test";
import type { ConversationRow } from "@zcode/shared/zcode-protocol-v4";
import { buildConversationShareTurnDirectory } from "../src/v4/conversationTurnNavigatorHelpers.js";

test("未开启分享时不调用 render units 构建器", () => {
  let builderCalls = 0;
  const result = buildConversationShareTurnDirectory({
    active: false,
    rows: [{ rowId: 1 } as ConversationRow],
    buildRenderUnits: () => {
      builderCalls += 1;
      return [];
    },
    formatMessage: () => "label",
  });
  assert.equal(builderCalls, 0);
  assert.deepEqual(result, { renderUnits: [], items: [] });
});

test("开启分享时才构建分享目录并按既有文案生成导航条目", () => {
  let builderCalls = 0;
  const labels: string[] = [];
  const result = buildConversationShareTurnDirectory({
    active: true,
    rows: [{ rowId: 1 } as ConversationRow],
    buildRenderUnits: (rows) => {
      builderCalls += 1;
      assert.equal(rows.length, 1);
      return [];
    },
    formatMessage: (id) => {
      labels.push(id);
      return id;
    },
  });
  assert.equal(builderCalls, 1);
  assert.deepEqual(result, { renderUnits: [], items: [] });
  assert.deepEqual(labels, [
    "chat.turnNavigator.emptyAssistant",
    "chat.turnNavigator.runningAssistant",
    "chat.turnNavigator.userFallback",
  ]);
});
