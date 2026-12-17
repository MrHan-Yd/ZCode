import assert from "node:assert/strict";
import test from "node:test";
import {
  MAX_WORKFLOW_CARD_OPEN_STATES,
  rememberWorkflowCardOpenState,
  workflowCardOpenState,
} from "../src/ToolCallBlocks/workflowCardOpenState.js";

test("工作流卡片展开状态缓存有上限并保留最近写入的 toolId", () => {
  workflowCardOpenState.clear();
  for (let index = 0; index < MAX_WORKFLOW_CARD_OPEN_STATES + 5; index += 1) {
    rememberWorkflowCardOpenState(`tool-${index}`, index % 2 === 0);
  }
  assert.equal(workflowCardOpenState.size, MAX_WORKFLOW_CARD_OPEN_STATES);
  assert.equal(workflowCardOpenState.has("tool-0"), false);
  assert.equal(
    workflowCardOpenState.get(`tool-${MAX_WORKFLOW_CARD_OPEN_STATES + 4}`),
    (MAX_WORKFLOW_CARD_OPEN_STATES + 4) % 2 === 0,
  );
  workflowCardOpenState.clear();
});
