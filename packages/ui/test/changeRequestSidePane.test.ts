import assert from "node:assert/strict";
import test from "node:test";
import {
  activateChangeRequestSidePane,
  closeChangeRequestSidePane,
  getActiveSidePaneTab,
  getVisibleSidePaneTabs,
  toggleChangeRequestSidePane,
  type WorkspaceSidePaneState,
} from "../src/lib/workspaceSidePane.js";

test("change-request tab：实验开关关闭时不参与可见性计算", () => {
  const opened = activateChangeRequestSidePane(null);
  assert.equal(opened.tabs.length, 1);
  assert.equal(getVisibleSidePaneTabs(opened, "__draft__").length, 0);
});

test("change-request tab：打开后成为活动 tab，再次 toggle 关闭", () => {
  const opened = activateChangeRequestSidePane(null);
  const tab = getActiveSidePaneTab(opened);
  assert.equal(tab?.type, "change-request");
  assert.equal(tab?.id, "change-request");
  assert.equal(opened.tabs.length, 1);

  const closed = toggleChangeRequestSidePane(opened);
  assert.equal(closed, null);
});

test("change-request tab：从其它 tab 切换时保留原 tab", () => {
  const state: WorkspaceSidePaneState = {
    tabs: [{ id: "git", type: "git", openedAt: 1 }],
    activeTabId: "git",
  };
  const next = toggleChangeRequestSidePane(state);
  assert.equal(next?.tabs.length, 2);
  assert.equal(getActiveSidePaneTab(next)?.type, "change-request");

  const closed = closeChangeRequestSidePane(next);
  assert.equal(closed?.tabs.length, 1);
  assert.equal(getActiveSidePaneTab(closed)?.type, "git");
});
