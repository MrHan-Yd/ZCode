import assert from "node:assert/strict";
import test from "node:test";
import {
  buildWorktreeProjects,
  resolveWorktreeErrorKey,
  selectLinkedWorktrees,
  suggestWorktreeBranchName,
} from "../src/managed-worktrees/worktreeManagement.js";
import {
  buildManagedProjectEntries,
  buildSettingsAfterProjectRemoval,
} from "../src/settings/projectManagementModel.js";

test("worktree 项目来源去重并保留 remote 标识", () => {
  const projects = buildWorktreeProjects(
    [
      {
        workspacePath: "D:/app",
        label: "app",
        workspaceIdentity: undefined,
      },
      {
        workspacePath: "/remote/app",
        workspaceIdentity: "ssh://host/remote/app",
        label: "remote-app",
        remoteTarget: { kind: "ssh" } as never,
      },
    ],
    [{ workspacePath: "D:/app" }, { workspacePath: "D:/closed" }],
  );
  assert.deepEqual(
    projects.map((project) => project.key),
    ["D:/app", "ssh://host/remote/app", "D:/closed"],
  );
  assert.equal(projects[0]?.remote, false);
  assert.equal(projects[1]?.remote, true);
});

test("只列出链接 worktree；脏 worktree 排在前面，主 worktree 不参与", () => {
  const linked = selectLinkedWorktrees([
    {
      path: "/repo",
      head: "1",
      branchName: "main",
      isMain: true,
      isDetached: false,
      isDirty: true,
      isLocked: false,
      isPrunable: false,
      isMissing: false,
    },
    {
      path: "/repo-clean",
      head: "2",
      branchName: "b",
      isMain: false,
      isDetached: false,
      isDirty: false,
      isLocked: false,
      isPrunable: false,
      isMissing: false,
    },
    {
      path: "/repo-dirty",
      head: "3",
      branchName: "a",
      isMain: false,
      isDetached: false,
      isDirty: true,
      isLocked: false,
      isPrunable: false,
      isMissing: false,
    },
  ]);
  assert.deepEqual(
    linked.map((worktree) => worktree.path),
    ["/repo-dirty", "/repo-clean"],
  );
});

test("默认分支名避开已有分支并保持 slug 安全", () => {
  assert.equal(suggestWorktreeBranchName("my feature/repo", []), "worktree/my-feature-repo");
  assert.equal(
    suggestWorktreeBranchName("feature", ["worktree/feature", "worktree/feature-2"]),
    "worktree/feature-3",
  );
});

test("结构化 worktree 错误映射到本地化键", () => {
  assert.equal(
    resolveWorktreeErrorKey({ code: "branch-already-exists" }),
    "settings.worktrees.error.branchAlreadyExists",
  );
  assert.equal(
    resolveWorktreeErrorKey({ code: "worktree-dirty" }),
    "settings.worktrees.error.worktreeDirty",
  );
  assert.equal(resolveWorktreeErrorKey({ code: "not-repository" }), "settings.worktrees.error.notRepository");
  assert.equal(
    resolveWorktreeErrorKey({ message: "method not found" }),
    "settings.worktrees.error.unsupported",
  );
  assert.equal(resolveWorktreeErrorKey({ code: "git-failed" }), "settings.worktrees.error.gitFailed");
});

test("批量项目管理行按项目 key 合并打开标签与最近项目", () => {
  const entries = buildManagedProjectEntries(
    [
      { id: "t1", workspacePath: "D:/a", label: "a" },
      { id: "t2", workspacePath: "D:/a", label: "a" },
      {
        id: "t3",
        workspacePath: "/remote/a",
        workspaceIdentity: "ssh://h/remote/a",
        label: "remote-a",
        remoteTarget: { kind: "ssh" } as never,
      },
    ],
    ["D:/a", "D:/recent"],
  );
  assert.equal(entries.length, 3);
  const a = entries.find((entry) => entry.key === "D:/a");
  assert.deepEqual(a?.openTabIds, ["t1", "t2"]);
  assert.equal(a?.isRecent, true);
  const recent = entries.find((entry) => entry.key === "D:/recent");
  assert.equal(recent?.openTabIds.length, 0);
  assert.equal(entries.find((entry) => entry.key === "ssh://h/remote/a")?.remote, true);
});

test("移除项目同步清理 recentProjects 与上次会话记录", () => {
  const next = buildSettingsAfterProjectRemoval(
    {
      recentProjects: ["D:/a", "D:/keep"],
      lastWorkspaceSession: [
        { kind: "local", workspacePath: "D:/a" },
        { kind: "local", workspacePath: "D:/keep" },
        {
          kind: "remote",
          workspacePath: "/remote/a",
          workspaceIdentity: "ssh://h/remote/a",
          target: { kind: "ssh", host: "h", username: "u", port: 22 } as never,
          lastOpenedAt: 1,
          lastConnectionStatus: "connected",
        },
      ],
    },
    [
      { workspacePath: "D:/a" },
      { workspacePath: "/remote/a", workspaceIdentity: "ssh://h/remote/a" },
    ],
  );
  assert.deepEqual(next?.recentProjects, ["D:/keep"]);
  assert.deepEqual(
    next?.lastWorkspaceSession?.map((entry) => entry.workspacePath),
    ["D:/keep"],
  );
});

test("删除本地项目不会误删同路径远程会话记录（Workspace Identity 隔离）", () => {
  const next = buildSettingsAfterProjectRemoval(
    {
      recentProjects: ["/workspace/app"],
      lastWorkspaceSession: [
        { kind: "local", workspacePath: "/workspace/app" },
        {
          kind: "remote",
          workspacePath: "/workspace/app",
          workspaceIdentity: "ssh://host-a/workspace/app",
          target: { kind: "ssh", host: "host-a", username: "u", port: 22 } as never,
          lastOpenedAt: 1,
          lastConnectionStatus: "connected",
        },
      ],
    },
    [{ workspacePath: "/workspace/app" }],
  );
  assert.deepEqual(next?.recentProjects, []);
  assert.equal(next?.lastWorkspaceSession?.length, 1);
  assert.equal(next?.lastWorkspaceSession?.[0]?.kind, "remote");
});
