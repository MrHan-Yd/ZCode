import assert from "node:assert/strict";
import { mkdir, mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import {
  createGitWorktreeRepo,
  mapWorktreeCreateError,
  parseWorktreeListPorcelain,
  sanitizeWorktreeSlug,
} from "../src/git/worktrees/gitWorktreeRepo.js";
import type {
  GitCommandExecutionOptions,
  GitCommandExecutionResult,
  GitCommandProvider,
} from "../src/git/providers/gitCommandProvider.js";

function result(command: GitCommandExecutionOptions, stdout = "", stderr = "", exitCode = 0) {
  return {
    binaryPath: "git",
    cwd: command.cwd,
    args: command.args,
    stdout,
    stderr,
    exitCode,
    signal: null,
    durationMs: 1,
    timedOut: false,
    outputTruncated: false,
  } satisfies GitCommandExecutionResult;
}

test("解析 git worktree list --porcelain 的分支、分离 HEAD、锁定与可清理条目", () => {
  const entries = parseWorktreeListPorcelain(
    [
      "worktree /repo/main",
      "HEAD 1111111111111111111111111111111111111111",
      "branch refs/heads/main",
      "",
      "worktree /repo/linked",
      "HEAD 2222222222222222222222222222222222222222",
      "branch refs/heads/feature/demo",
      "",
      "worktree /repo/detached",
      "HEAD 3333333333333333333333333333333333333333",
      "detached",
      "locked reason",
      "",
      "worktree /repo/gone",
      "HEAD 4444444444444444444444444444444444444444",
      "branch refs/heads/old",
      "prunable gitdir file points to non-existent location",
    ].join("\n"),
  );
  assert.equal(entries.length, 4);
  assert.equal(entries[1]?.branchName, "feature/demo");
  assert.equal(entries[2]?.isDetached, true);
  assert.equal(entries[2]?.isLocked, true);
  assert.equal(entries[3]?.isPrunable, true);
});

test("slug 清理限制目录名并避免空值", () => {
  assert.equal(sanitizeWorktreeSlug("feature/foo bar"), "feature-foo-bar");
  assert.equal(sanitizeWorktreeSlug("   "), "worktree");
  assert.equal(sanitizeWorktreeSlug("../a:b*c?"), "a-b-c");
});

test("创建错误映射：分支冲突/非法分支名/git-failed", () => {
  const base = { cwd: "/repo", args: ["worktree", "add"] } as GitCommandExecutionOptions;
  assert.equal(
    mapWorktreeCreateError(result(base, "", "fatal: a branch named 'x' already exists", 128)).code,
    "branch-already-exists",
  );
  assert.equal(
    mapWorktreeCreateError(result(base, "", "fatal: 'bad name' is not a valid branch name", 128))
      .code,
    "invalid-branch-name",
  );
  assert.equal(
    mapWorktreeCreateError(result(base, "", "fatal: something else", 128)).code,
    "git-failed",
  );
});

test("列表创建删除走同一 command provider，并保持主 worktree 保护与脏目录门禁", async () => {
  const repoDir = await mkdtemp(join(tmpdir(), "zcode-worktree-test-"));
  const missingDir = join(repoDir, "missing");
  const commands: GitCommandExecutionOptions[] = [];
  const provider: GitCommandProvider = {
    resolveGitBinary: async () => "git",
    async run(command) {
      commands.push(command);
      if (command.args[0] === "rev-parse") return result(command, `${repoDir}\n`);
      if (command.args[0] === "worktree" && command.args[1] === "list") {
        return result(
          command,
          [
            `worktree ${repoDir}`,
            "HEAD 1111111111111111111111111111111111111111",
            "branch refs/heads/main",
            "",
            `worktree ${missingDir}`,
            "HEAD 2222222222222222222222222222222222222222",
            "branch refs/heads/missing-branch",
            "prunable gitdir file points to non-existent location",
          ].join("\n"),
        );
      }
      if (command.args[0] === "worktree" && command.args[1] === "prune") {
        return result(command);
      }
      if (command.args[0] === "check-ref-format") return result(command);
      if (command.args[0] === "show-ref") return result(command, "", "", 1);
      if (command.args[0] === "worktree" && command.args[1] === "add") {
        return result(command);
      }
      if (command.args[0] === "worktree" && command.args[1] === "remove") {
        return result(command);
      }
      if (command.args[0] === "status") return result(command);
      return result(command, "", "", 1);
    },
  };
  try {
    const repo = createGitWorktreeRepo({ commandProvider: provider });
    const listed = await repo.listWorktrees({ workspacePath: repoDir });
    assert.equal(listed.ok, true);
    assert.equal(listed.worktrees[0]?.isMain, true);
    assert.equal(listed.worktrees[1]?.isMissing, true);
    assert.equal(listed.worktrees[1]?.isPrunable, true);

    const created = await repo.createWorktree({
      workspacePath: repoDir,
      branchName: "feature/demo",
      name: "demo",
    });
    assert.equal(created.ok, true);
    const addCommand = commands.find(
      (command) => command.args[0] === "worktree" && command.args[1] === "add",
    );
    assert.ok(addCommand);
    assert.deepEqual(addCommand?.args.slice(0, 6), [
      "worktree",
      "add",
      "-b",
      "feature/demo",
      "--",
      join(repoDir, "..", `${repoDir.split(/[\\/]/).at(-1)}-wt-demo`),
    ]);

    const removeMain = await repo.removeWorktree({ workspacePath: repoDir, worktreePath: repoDir });
    assert.equal(removeMain.ok, false);
    assert.equal(removeMain.error?.code, "main-worktree");

    const removeMissing = await repo.removeWorktree({
      workspacePath: repoDir,
      worktreePath: missingDir,
    });
    assert.equal(removeMissing.ok, true);
    assert.ok(commands.some((command) => command.args[0] === "worktree" && command.args[1] === "prune"));

    const prune = await repo.pruneWorktrees({ workspacePath: repoDir });
    assert.equal(prune.ok, true);
  } finally {
    await rm(repoDir, { recursive: true, force: true });
  }
});

test("删除有未提交改动的 worktree 需要显式 force", async () => {
  const repoDir = await mkdtemp(join(tmpdir(), "zcode-worktree-dirty-"));
  const linkedDir = join(repoDir, "linked");
  await mkdir(linkedDir, { recursive: true });
  const provider: GitCommandProvider = {
    resolveGitBinary: async () => "git",
    async run(command) {
      if (command.args[0] === "rev-parse") return result(command, `${repoDir}\n`);
      if (command.args[0] === "worktree" && command.args[1] === "list") {
        return result(
          command,
          [
            `worktree ${repoDir}`,
            "HEAD 1111111111111111111111111111111111111111",
            "branch refs/heads/main",
            "",
            `worktree ${linkedDir}`,
            "HEAD 2222222222222222222222222222222222222222",
            "branch refs/heads/feature",
          ].join("\n"),
        );
      }
      if (command.args[0] === "status") {
        return result(command, command.cwd === linkedDir ? " M file.txt\n" : "");
      }
      if (command.args[0] === "worktree" && (command.args[1] === "remove" || command.args[1] === "prune")) {
        return result(command);
      }
      return result(command, "", "", 1);
    },
  };
  try {
    const repo = createGitWorktreeRepo({ commandProvider: provider });
    const blocked = await repo.removeWorktree({ workspacePath: repoDir, worktreePath: linkedDir });
    assert.equal(blocked.ok, false);
    assert.equal(blocked.error?.code, "worktree-dirty");
    const forced = await repo.removeWorktree({
      workspacePath: repoDir,
      worktreePath: linkedDir,
      force: true,
    });
    assert.equal(forced.ok, true);
  } finally {
    await rm(repoDir, { recursive: true, force: true });
  }
});

test("在 linked worktree 中列举时仅主目录标 isMain，且拒绝 '-' 开头选项注入", async () => {
  const repoDir = await mkdtemp(join(tmpdir(), "zcode-worktree-linked-"));
  const linkedDir = join(repoDir, "linked");
  await mkdir(linkedDir, { recursive: true });
  const provider: GitCommandProvider = {
    resolveGitBinary: async () => "git",
    async run(command) {
      // 在 linked worktree 上调用 rev-parse 会返回 linkedDir 本身。
      if (command.args[0] === "rev-parse") return result(command, `${linkedDir}\n`);
      if (command.args[0] === "worktree" && command.args[1] === "list") {
        return result(
          command,
          [
            `worktree ${repoDir}`,
            "HEAD 1111111111111111111111111111111111111111",
            "branch refs/heads/main",
            "",
            `worktree ${linkedDir}`,
            "HEAD 2222222222222222222222222222222222222222",
            "branch refs/heads/feature",
          ].join("\n"),
        );
      }
      if (command.args[0] === "status") return result(command, "");
      if (command.args[0] === "check-ref-format") return result(command, "");
      if (command.args[0] === "show-ref") return result(command, "", "", 1);
      return result(command);
    },
  };
  try {
    const repo = createGitWorktreeRepo({ commandProvider: provider });
    const listed = await repo.listWorktrees({ workspacePath: linkedDir });
    assert.equal(listed.ok, true);
    assert.equal(listed.worktrees[0]?.isMain, true);
    assert.equal(listed.worktrees[1]?.isMain, false);

    const badBranch = await repo.createWorktree({
      workspacePath: linkedDir,
      branchName: "--orphan",
    });
    assert.equal(badBranch.ok, false);
    assert.equal(badBranch.error?.code, "invalid-branch-name");

    const badStartPoint = await repo.createWorktree({
      workspacePath: linkedDir,
      branchName: "feature/safe",
      startPoint: "--force",
    });
    assert.equal(badStartPoint.ok, false);
  } finally {
    await rm(repoDir, { recursive: true, force: true });
  }
});
