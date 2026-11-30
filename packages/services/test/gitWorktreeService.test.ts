import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test, { type TestContext } from "node:test";
import { createGitCommandProvider } from "../src/git/providers/gitCommandProvider.js";
import { createGitWorktreeRepo } from "../src/git/repo/gitWorktreeRepo.js";
import { createGitWorktreeService } from "../src/git/gitWorktreeService.js";

function hasGit(): boolean {
  try {
    execFileSync("git", ["--version"], { stdio: "ignore" });
    return true;
  } catch {
    return false;
  }
}

function git(cwd: string, args: string[]): string {
  return execFileSync("git", args, { cwd, encoding: "utf8" });
}

async function createFixtureRepo(t: TestContext): Promise<{ repo: string; root: string }> {
  const root = await mkdtemp(join(tmpdir(), "zcode-worktree-"));
  const repo = join(root, "repo with space");
  t.after(async () => {
    await rm(root, { recursive: true, force: true });
  });
  await mkdir(repo, { recursive: true });
  git(repo, ["init"]);
  git(repo, ["config", "user.email", "test@example.com"]);
  git(repo, ["config", "user.name", "ZCode Test"]);
  await writeFile(join(repo, "a.txt"), "hello\n", "utf8");
  git(repo, ["add", "."]);
  git(repo, ["commit", "-m", "init"]);
  return { repo, root };
}

test(
  "worktree service：创建、列出、移除（含空格路径）",
  { skip: !hasGit() },
  async (t) => {
    const { repo, root } = await createFixtureRepo(t);
    const service = createGitWorktreeService({
      repo: createGitWorktreeRepo({ commandProvider: createGitCommandProvider() }),
      worktreeRoot: () => join(root, "worktrees"),
    });

    const suggestion = await service.suggest({ workspacePath: repo });
    assert.equal(suggestion.branchName.startsWith("zcode/"), true);

    const created = await service.create({
      workspacePath: repo,
      path: suggestion.path,
      branchName: suggestion.branchName,
    });
    assert.equal(created.ok, true, created.ok ? "" : created.message);
    if (!created.ok) return;
    assert.equal(created.path, suggestion.path);
    assert.equal(created.branchName, suggestion.branchName);

    const worktrees = await service.list({ workspacePath: repo });
    assert.equal(worktrees.length, 2);
    assert.equal(worktrees.some((entry) => entry.branch === suggestion.branchName), true);

    // 同一路径重复创建必须稳定失败，不覆盖已有目录。
    const duplicated = await service.create({
      workspacePath: repo,
      path: suggestion.path,
      branchName: `${suggestion.branchName}-2`,
    });
    assert.equal(duplicated.ok, false);
    if (!duplicated.ok) assert.equal(duplicated.code, "path-already-exists");

    const removed = await service.remove({ workspacePath: repo, path: suggestion.path });
    assert.equal(removed.ok, true);
    const after = await service.list({ workspacePath: repo });
    assert.equal(after.length, 1);
    assert.equal(after[0]?.isMain, true);
  },
);

test(
  "worktree service：非 Git 工作区返回 not-repository",
  { skip: !hasGit() },
  async (t) => {
    const root = await mkdtemp(join(tmpdir(), "zcode-worktree-nogit-"));
    t.after(async () => {
      await rm(root, { recursive: true, force: true });
    });
    const service = createGitWorktreeService({
      repo: createGitWorktreeRepo({ commandProvider: createGitCommandProvider() }),
      worktreeRoot: () => join(root, "worktrees"),
    });
    const result = await service.create({ workspacePath: root });
    assert.equal(result.ok, false);
    if (!result.ok) assert.equal(result.code, "not-repository");
  },
);
