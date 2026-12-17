import assert from "node:assert/strict";
import test from "node:test";
import {
  MAX_TOOL_LAYOUT_OPEN_STATES,
  rememberToolLayoutOpenState,
  toolLayoutOpenState,
} from "../src/ToolCallBlocks/toolLayoutOpenState.js";

test("工具展开状态缓存有上限并保留最近写入的 toolId", () => {
  toolLayoutOpenState.clear();
  for (let index = 0; index < MAX_TOOL_LAYOUT_OPEN_STATES + 10; index += 1) {
    rememberToolLayoutOpenState(`tool-${index}`, index % 2 === 0);
  }
  assert.equal(toolLayoutOpenState.size, MAX_TOOL_LAYOUT_OPEN_STATES);
  assert.equal(toolLayoutOpenState.has("tool-0"), false);
  assert.equal(
    toolLayoutOpenState.get(`tool-${MAX_TOOL_LAYOUT_OPEN_STATES + 9}`),
    (MAX_TOOL_LAYOUT_OPEN_STATES + 9) % 2 === 0,
  );
  toolLayoutOpenState.clear();
});
