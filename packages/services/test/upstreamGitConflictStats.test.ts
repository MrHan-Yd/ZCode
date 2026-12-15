import assert from "node:assert/strict";
import test from "node:test";
import { createGitService } from "../src/git/gitService.js";
import { dropIncompleteNumstatRecord } from "../src/git/repo/gitCliHelpers.js";
import type {
  GitCliRepo,
  GitStatusEntry,
  GitStatusSnapshot,
} from "../src/git/repo/gitCliRepo.js";

const REPO_ROOT = "C:/fake-repo";

function conflictEntry(path: string): GitStatusEntry {
  return {
    path,
    originalPath: null,
    kind: "modified",
    x: "U",
    y: "U",
    isUntracked: false,
    isConflicted: true,
  };
}

function createSnapshot(conflictedStats: Array<[string, { added: number; removed: number }]>): GitStatusSnapshot {
  return {
    resolution: {
      workspacePath: REPO_ROOT,
      repoRoot: REPO_ROOT,
      workspaceInRepoPath: ".",
      autoRefreshWatchPaths: [],
      isGitAvailable: true,
      isRepository: true,
    },
    summary: {
      workspacePath: REPO_ROOT,
      repoRoot: REPO_ROOT,
      workspaceInRepoPath: ".",
      autoRefreshWatchPaths: [],
      branchName: "main",
      trackingBranchName: "origin/main",
      headRefType: "branch",
      ahead: 0,
      behind: 0,
      isDirty: true,
      isGitAvailable: true,
      isRepository: true,
    },
    entries: [conflictEntry("src/conflicted.ts")],
    stagedStats: new Map(),
    unstagedStats: new Map(),
    untrackedStats: new Map(),
    conflictedStats: new Map(conflictedStats),
  };
}

test("冲突文件使用相对 HEAD 的行数统计，不再固定 0/0", async () => {
  const repo = {
    getStatus: async () => createSnapshot([["src/conflicted.ts", { added: 12, removed: 4 }]]),
    getIdentity: async () => ({ name: "tester", email: "tester@example.com" }),
  } as unknown as GitCliRepo;
  const service = createGitService({ repo });
  const changes = await service.getChanges({ workspacePath: REPO_ROOT, sourceId: "unstaged" });
  assert.equal(changes.length, 1);
  assert.equal(changes[0]?.section, "conflicted");
  assert.equal(changes[0]?.isConflicted, true);
  assert.equal(changes[0]?.added, 12);
  assert.equal(changes[0]?.removed, 4);
});

test("numstat 截断时只丢弃末尾不完整记录", () => {
  const stdout = "1\t2\tsrc/a.ts\0" + "5\t0\tsrc/b.ts\0" + "9\t";
  assert.equal(dropIncompleteNumstatRecord(stdout), "1\t2\tsrc/a.ts\0" + "5\t0\tsrc/b.ts\0");
  assert.equal(dropIncompleteNumstatRecord(""), "");
});
