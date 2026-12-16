import assert from "node:assert/strict";
import test from "node:test";
import type { ZCodeGroupedTaskView } from "@zcode/services";
import type { ZCodeTaskMeta } from "@zcode/shared";
import { resolveSessionModelUnavailable } from "../src/v4/composer/composerSubmissionConfig.js";
import {
  resolveTaskMembershipTransition,
  taskMembershipTransitionFailureMessageId,
  taskMembershipTransitionMessageId,
} from "../src/lib/taskActionUndo.js";
import {
  filterGroupedViewToUnread,
  filterUnreadTasks,
  isTaskUnread,
} from "../src/lib/taskListUnreadFilter.js";
import {
  persistSidebarTaskPreferences,
  readSidebarTaskPreferences,
} from "../src/lib/sidebarTaskPreferences.js";
import {
  applyMacosFontSmoothing,
  MACOS_FONT_SMOOTHING_STORAGE_KEY,
  persistMacosFontSmoothingEnabled,
  readMacosFontSmoothingEnabled,
} from "../src/lib/macosFontSmoothing.js";
import type { ModelSelectionView } from "@zcode/services";

function task(taskId: string, overrides: Partial<ZCodeTaskMeta> = {}): ZCodeTaskMeta {
  return {
    taskId,
    traceId: `trace-${taskId}`,
    title: taskId,
    workspacePath: "/workspace",
    createdAt: 1,
    updatedAt: 1,
    mode: "build",
    ...overrides,
  };
}

function storage(initial: Record<string, string> = {}) {
  const values = new Map(Object.entries(initial));
  return {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => {
      values.set(key, value);
    },
  };
}

test("会话归档/置顶操作的 Undo/Redo 状态迁移与文案", () => {
  assert.equal(
    resolveTaskMembershipTransition(
      { pinned: false, archived: false },
      { pinned: false, archived: true },
    ),
    "archive",
  );
  assert.equal(
    resolveTaskMembershipTransition(
      { pinned: false, archived: true },
      { pinned: false, archived: false },
    ),
    "unarchive",
  );
  assert.equal(
    resolveTaskMembershipTransition(
      { pinned: false, archived: false },
      { pinned: true, archived: false },
    ),
    "pin",
  );
  assert.equal(
    resolveTaskMembershipTransition(
      { pinned: true, archived: false },
      { pinned: false, archived: false },
    ),
    "unpin",
  );
  assert.equal(
    resolveTaskMembershipTransition(
      { pinned: true, archived: false },
      { pinned: true, archived: false },
    ),
    null,
  );
  assert.equal(taskMembershipTransitionMessageId("archive"), "taskList.taskArchived");
  assert.equal(taskMembershipTransitionMessageId("unarchive"), "taskList.taskUnarchived");
  assert.equal(taskMembershipTransitionMessageId("pin"), "taskList.taskPinned");
  assert.equal(taskMembershipTransitionMessageId("unpin"), "taskList.taskUnpinned");
  assert.equal(taskMembershipTransitionFailureMessageId("unarchive"), "taskList.unarchiveFailed");
});

test("仅看未读从 unreadAt 派生并过滤 grouped 空分组", () => {
  const unread = task("a", { unreadAt: 10 });
  const read = task("b");
  const zero = task("c", { unreadAt: 0 });
  assert.equal(isTaskUnread(unread), true);
  assert.equal(isTaskUnread(read), false);
  assert.equal(isTaskUnread(zero), false);
  assert.deepEqual(filterUnreadTasks([unread, read, zero]), [unread]);

  const grouped = {
    nodes: [
      { type: "group", group: { id: "g1" }, tasks: [unread, read] },
      { type: "group", group: { id: "g2" }, tasks: [read] },
      { type: "task", task: unread },
      { type: "task", task: read },
    ],
  } as unknown as ZCodeGroupedTaskView;
  const filtered = filterGroupedViewToUnread(grouped);
  assert.equal(filtered.nodes.length, 2);
  assert.equal(filtered.nodes[0]?.type, "group");
  assert.equal(
    filtered.nodes[0]?.type === "group" ? filtered.nodes[0].tasks.length : 0,
    1,
  );
  assert.equal(filtered.nodes[1]?.type, "task");
});

test("侧栏偏好持久化未读筛选且兼容旧存储", () => {
  const empty = storage();
  assert.equal(readSidebarTaskPreferences(empty).unreadOnly, false);
  persistSidebarTaskPreferences(
    { organizeBy: "chronological", sortBy: "created", unreadOnly: true },
    empty,
  );
  assert.deepEqual(readSidebarTaskPreferences(empty), {
    organizeBy: "chronological",
    sortBy: "created",
    unreadOnly: true,
  });
  const legacy = storage({
    "zcode-sidebar-task-preferences": JSON.stringify({ organizeBy: "grouped", sortBy: "updated" }),
  });
  assert.equal(readSidebarTaskPreferences(legacy).unreadOnly, false);
});

test("macOS 字体平滑默认开启、持久化并可切换根节点类", () => {
  const empty = storage();
  assert.equal(readMacosFontSmoothingEnabled(empty), true);
  persistMacosFontSmoothingEnabled(false, empty);
  assert.equal(empty.getItem(MACOS_FONT_SMOOTHING_STORAGE_KEY), "false");
  assert.equal(readMacosFontSmoothingEnabled(empty), false);

  const toggled: Array<[string, boolean | undefined]> = [];
  const previousDocument = (globalThis as { document?: unknown }).document;
  (globalThis as { document?: unknown }).document = {
    documentElement: {
      classList: {
        toggle: (name: string, enabled?: boolean) => {
          toggled.push([name, enabled]);
        },
      },
    },
  };
  try {
    applyMacosFontSmoothing(false);
    applyMacosFontSmoothing(true);
  } finally {
    if (previousDocument === undefined) {
      delete (globalThis as { document?: unknown }).document;
    } else {
      (globalThis as { document?: unknown }).document = previousDocument;
    }
  }
  assert.deepEqual(toggled, [
    ["font-smoothing-enabled", false],
    ["font-smoothing-enabled", true],
  ]);
});

test("会话常驻模型不在当前 Registry 时发送前给出不可用错误横幅", () => {
  const view = {
    revision: 1,
    providers: [],
    selectionIssue: "model-not-found",
  } as unknown as ModelSelectionView;
  const state = { status: "ready" as const, view };
  const unavailable = resolveSessionModelUnavailable({
    sessionId: "session-1",
    modelSelection: {
      providerId: "zai",
      modelId: "old-model",
      options: { reasoningLevel: "high" },
    },
    modelSelectionState: state,
  });
  assert.equal(unavailable?.error.code, "ZCODE_RUNTIME_MODEL_UNAVAILABLE");
  assert.equal(unavailable?.key, "model-not-found:zai/old-model");
  assert.equal(
    resolveSessionModelUnavailable({
      sessionId: null,
      modelSelection: { providerId: "zai", modelId: "old-model" },
      modelSelectionState: state,
    }),
    null,
  );
  const reasoningIssueState = {
    status: "ready" as const,
    view: { ...view, selectionIssue: "reasoning-level-missing" } as unknown as ModelSelectionView,
  };
  assert.equal(
    resolveSessionModelUnavailable({
      sessionId: "session-1",
      modelSelection: { providerId: "zai", modelId: "old-model" },
      modelSelectionState: reasoningIssueState,
    }),
    null,
  );
});
