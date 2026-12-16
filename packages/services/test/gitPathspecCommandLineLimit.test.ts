import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { mkdir, mkdtemp, readFile, rm, stat, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { getGitCommandEnv } from "../src/git/config.js";
import {
  createGitCommandProvider,
  type GitCommandExecutionOptions,
  type GitCommandExecutionResult,
  type GitCommandProvider,
} from "../src/git/providers/gitCommandProvider.js";
import { createGitCliRepo } from "../src/git/repo/gitCliRepo.js";
import {
  estimateGitArgvLength,
  GIT_ARGV_PATH_BUDGET_CHARS,
  runGitCommandWithPathspecs,
  shouldUseGitPathspecFile,
  splitGitPathBatches,
} from "../src/git/repo/gitPathspec.js";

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
  const dir = await mkdtemp(join(tmpdir(), "zcode-git-bulk-paths-"));
  await git(dir, ["init", "-q"]);
  await git(dir, ["config", "user.name", "ZCode Test"]);
  await git(dir, ["config", "user.email", "zcode-test@example.invalid"]);
  await writeFile(join(dir, "base.txt"), "base\n", "utf-8");
  await git(dir, ["add", "base.txt"]);
  await git(dir, ["commit", "-qm", "base"]);
  return dir;
}

function emptyResult(command: GitCommandExecutionOptions): GitCommandExecutionResult {
  return {
    binaryPath: "git",
    cwd: command.cwd,
    args: command.args,
    stdout: "",
    stderr: "",
    exitCode: 0,
    signal: null,
    durationMs: 1,
    timedOut: false,
    outputTruncated: false,
  };
}

function createWindowsLimitedProvider(): {
  provider: GitCommandProvider;
  commands: GitCommandExecutionOptions[];
} {
  const realProvider = createGitCommandProvider();
  const commands: GitCommandExecutionOptions[] = [];
  const provider: GitCommandProvider = {
    resolveGitBinary: () => realProvider.resolveGitBinary(),
    async run(options) {
      commands.push(options);
      // 模拟 Windows CreateProcess 的 32,767 字符上限；给可执行文件与转义留出余量，
      // 超过 30,000 就抛出和 Node on Windows 相同的 spawn ENAMETOOLONG。
      const commandLineLength = options.args.reduce((total, arg) => total + arg.length + 3, 64);
      if (commandLineLength > 30_000) {
        throw Object.assign(new Error("spawn ENAMETOOLONG"), { code: "ENAMETOOLONG" });
      }
      return await realProvider.run(options);
    },
  };
  return { provider, commands };
}

test("估算命令行长度并按预算拆分路径批次", () => {
  const baseArgs = ["check-ignore", "--"];
  assert.equal(shouldUseGitPathspecFile(baseArgs, ["a.txt"]), false);

  const longPaths = Array.from(
    { length: 300 },
    (_, index) => `dir/file-${String(index).padStart(3, "0")}-${"x".repeat(60)}.txt`,
  );
  assert.equal(shouldUseGitPathspecFile(baseArgs, longPaths), true);
  assert.ok(estimateGitArgvLength([...baseArgs, ...longPaths]) > GIT_ARGV_PATH_BUDGET_CHARS);

  const batches = splitGitPathBatches(baseArgs, longPaths, { maxPathsPerBatch: 70 });
  assert.ok(batches.length > 1);
  assert.deepEqual(
    batches.flat(),
    longPaths,
  );
  for (const batch of batches) {
    assert.ok(batch.length <= 70);
    assert.ok(estimateGitArgvLength([...baseArgs, ...batch]) <= GIT_ARGV_PATH_BUDGET_CHARS);
  }
});

test("超限路径写入 NUL 分隔临时文件，命令失败后也会清理", async () => {
  const paths = Array.from(
    { length: 250 },
    (_, index) => `dir/${String(index).padStart(4, "0")}-${"y".repeat(80)}.txt`,
  );
  let pathspecFile = "";
  let pathspecContent = "";
  let shouldFail = false;
  const provider: GitCommandProvider = {
    resolveGitBinary: async () => "git",
    async run(command) {
      const arg = command.args.find((value) => value.startsWith("--pathspec-from-file="));
      assert.ok(arg);
      assert.ok(command.args.includes("--pathspec-file-nul"));
      pathspecFile = arg.slice("--pathspec-from-file=".length);
      pathspecContent = await readFile(pathspecFile, "utf8");
      if (shouldFail) {
        throw new Error("boom");
      }
      return emptyResult(command);
    },
  };

  await runGitCommandWithPathspecs(provider, {
    cwd: process.cwd(),
    baseArgs: ["add"],
    paths,
  });
  assert.deepEqual(
    pathspecContent.split("\0").filter(Boolean),
    paths,
  );
  await assert.rejects(stat(pathspecFile));

  shouldFail = true;
  await assert.rejects(
    runGitCommandWithPathspecs(provider, {
      cwd: process.cwd(),
      baseArgs: ["add"],
      paths,
    }),
    /boom/,
  );
  await assert.rejects(stat(pathspecFile));
});

test("大量路径的 stage、commit、unstage 与 stagedOnly 提交不再触发命令行超限", async () => {
  const dir = await createRepository();
  try {
    await writeFile(join(dir, "keep-staged.txt"), "staged\n", "utf-8");
    await git(dir, ["add", "keep-staged.txt"]);

    // 单条路径约 139 字符，230 个文件合计超过 Windows 32,767 字符上限。
    const relativePaths = Array.from(
      { length: 230 },
      (_, index) => `many/file-${String(index).padStart(4, "0")}-${"x".repeat(120)}.txt`,
    );
    await mkdir(join(dir, "many"), { recursive: true });
    await Promise.all(
      relativePaths.map((path, index) =>
        writeFile(join(dir, path), `content-${index}\n`, "utf-8"),
      ),
    );
    const absolutePaths = relativePaths.map((path) => join(dir, path));

    const { provider, commands } = createWindowsLimitedProvider();
    const repo = createGitCliRepo({ commandProvider: provider });

    await repo.stage(dir, absolutePaths);
    assert.ok(
      commands.some(
        (command) =>
          command.args[0] === "add" &&
          command.args.some((arg) => arg.startsWith("--pathspec-from-file=")),
      ),
    );

    await repo.commit(dir, "test: large path list", absolutePaths);
    const committedPaths = (await git(dir, ["show", "--pretty=", "--name-only", "HEAD"]))
      .split(/\r?\n/)
      .filter(Boolean)
      .sort();
    assert.deepEqual(committedPaths, relativePaths.slice().sort());
    assert.equal(
      (await git(dir, ["status", "--porcelain"])).trim(),
      "A  keep-staged.txt",
    );
    assert.ok(
      commands.some(
        (command) =>
          command.args[0] === "commit" &&
          command.args.some((arg) => arg.startsWith("--pathspec-from-file=")),
      ),
    );

    await Promise.all(
      relativePaths.map((path, index) =>
        writeFile(join(dir, path), `updated-${index}\n`, "utf-8"),
      ),
    );
    await repo.stage(dir, absolutePaths);
    await repo.unstage(dir, absolutePaths);
    assert.equal(
      (await git(dir, ["diff", "--cached", "--name-only"])).trim(),
      "keep-staged.txt",
    );

    await repo.stage(dir, absolutePaths);
    await repo.commit(dir, "test: staged only large path list", absolutePaths, {
      stagedOnly: true,
    });
    const stagedOnlyStatus = (await git(dir, ["status", "--porcelain"])).trim();
    assert.equal(stagedOnlyStatus, "A  keep-staged.txt");
    const subject = (await git(dir, ["log", "-1", "--format=%s"])).trim();
    assert.equal(subject, "test: staged only large path list");

    // stagedOnly 分支的 status / ls-files / update-index 超限路径必须分批，
    // reset 同步真实 index 使用 pathspec 文件。
    assert.ok(
      commands.filter(
        (command) => command.args[0] === "status" && command.args.includes("--porcelain=v2"),
      ).length > 1,
    );
    assert.ok(
      commands.filter(
        (command) => command.args[0] === "ls-files" && command.args.includes("--stage"),
      ).length > 1,
    );
    assert.ok(
      commands.some(
        (command) =>
          command.args[0] === "reset" &&
          command.args.some((arg) => arg.startsWith("--pathspec-from-file=")),
      ),
    );
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
});
