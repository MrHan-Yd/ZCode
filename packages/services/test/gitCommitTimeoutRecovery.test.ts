import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { getGitCommandEnv } from "../src/git/config.js";
import {
  createGitCommandProvider,
  type GitCommandExecutionResult,
  type GitCommandProvider,
} from "../src/git/providers/gitCommandProvider.js";
import { createGitCliRepo } from "../src/git/repo/gitCliRepo.js";

function git(cwd: string, args: string[]): Promise<string> {
  return new Promise((resolve, reject) => {
    execFile("git", args, { cwd, env: getGitCommandEnv() }, (error, stdout, stderr) => {
      if (error) {
        reject(new Error(`${error.message}\n${stderr}`));
        return;
      }
      resolve(stdout);
    });
  });
}

async function createRepository(): Promise<string> {
  const dir = await mkdtemp(join(tmpdir(), "zcode-git-commit-timeout-"));
  await git(dir, ["init", "-q"]);
  await git(dir, ["config", "user.name", "ZCode Test"]);
  await git(dir, ["config", "user.email", "zcode-test@example.invalid"]);
  await writeFile(join(dir, "a.txt"), "hello\n", "utf-8");
  await git(dir, ["add", "a.txt"]);
  return dir;
}

/**
 * 所有命令都真实执行；只在 `git commit` 上覆盖超时字段，模拟事故现场：
 * 宿主在超时点先拿到 timedOut 结果，但 git 随后仍完成了提交。
 */
function createTimedOutCommitProvider(): GitCommandProvider {
  const realProvider = createGitCommandProvider();

  return {
    resolveGitBinary: () => realProvider.resolveGitBinary(),
    async run(options) {
      const result = await realProvider.run(options);
      if (options.args[0] !== "commit") {
        return result;
      }

      const timedOutResult: GitCommandExecutionResult = {
        ...result,
        timedOut: true,
        timeoutMs: 1000,
        timeoutElapsedMs: 1000,
        forceKillAttempted: true,
        orphaned: true,
      };
      return timedOutResult;
    },
  };
}

test("普通提交：结果 timedOut 但已落库时不误报失败", async () => {
  const dir = await createRepository();
  try {
    const repo = createGitCliRepo({ commandProvider: createTimedOutCommitProvider() });
    const { commitHash } = await repo.commit(dir, "test: timeout reconciliation");

    const head = (await git(dir, ["rev-parse", "HEAD"])).trim();
    assert.equal(commitHash, head);

    const subject = (await git(dir, ["log", "-1", "--format=%s"])).trim();
    assert.equal(subject, "test: timeout reconciliation");
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
});

test("stagedOnly 提交：结果 timedOut 但已落库时不误报失败，且真实 index 已同步", async () => {
  const dir = await createRepository();
  try {
    const repo = createGitCliRepo({ commandProvider: createTimedOutCommitProvider() });
    const { commitHash } = await repo.commit(dir, "test: staged timeout", ["a.txt"], {
      stagedOnly: true,
    });

    const head = (await git(dir, ["rev-parse", "HEAD"])).trim();
    assert.equal(commitHash, head);

    // stagedOnly 成功路径仍要执行 reset --quiet HEAD -- a.txt，把已提交路径从真实 index 同步掉。
    const status = (await git(dir, ["status", "--porcelain"])).trim();
    assert.equal(status, "");
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
});
