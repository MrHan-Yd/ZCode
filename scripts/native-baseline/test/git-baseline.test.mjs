import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { mkdir, mkdtemp, rm, stat, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { promisify } from "node:util";
import { checkGitBaseline } from "../adapters/git-baseline.mjs";

const execute = promisify(execFile);
const GIT_OPTIONS = { windowsHide: true, maxBuffer: 8 * 1024 * 1024 };

const CLASSIC_FILES = {
  "package.json": '{\n  "name": "fixture",\n  "version": "4.1.3"\n}\n',
  "packages/ui/src/App.tsx": "export const app = 1;\n",
  "apps/zcode-cli/index.ts": "export const cli = 1;\n",
  "pnpm-lock.yaml": "lockfileVersion: '9.0'\n",
  "tsconfig.base.json": '{\n  "compilerOptions": {}\n}\n',
  "scripts/dev-desktop-env.mjs": "export const dev = 1;\n",
  ".github/workflows/release-desktop.yml": "name: release\n",
  ".github/workflows/ci.yml": "name: ci\n",
  "config/default.json": '{\n  "enabled": true\n}\n',
  "mise.toml": '[tools]\nnode = "24.14.0"\n',
  "architecture-policy.yaml": "modules: []\n",
};

const NATIVE_START_DOCS = {
  "apps/zcode-native/README.md": "# native\n",
  "specs/native-desktop/README.md": "# specs\n",
  "specs/native-desktop/interaction-parity.md": "# parity\n",
  "specs/native-desktop/performance-baseline.md": "# performance\n",
  "specs/native-desktop/reconstruction-tasks.md": "# tasks\n",
};

async function git(cwd, args) {
  const { stdout } = await execute("git", args, { cwd, ...GIT_OPTIONS });
  return stdout.trim();
}

async function gitRaw(cwd, args) {
  const { stdout } = await execute("git", args, { cwd, ...GIT_OPTIONS });
  return stdout;
}

async function write(root, relative, content) {
  const target = join(root, relative);
  await mkdir(dirname(target), { recursive: true });
  await writeFile(target, content, "utf8");
}

async function writeMany(root, files) {
  for (const [relative, content] of Object.entries(files)) await write(root, relative, content);
}

async function configure(root) {
  for (const [key, value] of [
    ["user.name", "Native Baseline Test"],
    ["user.email", "baseline@example.invalid"],
    ["commit.gpgsign", "false"],
    ["tag.gpgsign", "false"],
    ["core.autocrlf", "false"],
  ]) {
    await git(root, ["config", key, value]);
  }
}

async function commit(root, message) {
  await git(root, ["add", "-A"]);
  await git(root, ["commit", "-m", message]);
  return git(root, ["rev-parse", "HEAD"]);
}

async function makeFixture({
  nativeStartDrift = false,
  nativeStartNativeSource = false,
  failSetup = false,
  onTemp,
} = {}) {
  const temp = await mkdtemp(join(tmpdir(), "zcode-git-baseline-"));
  let completed = false;
  try {
    onTemp?.(temp);
    const classicDir = join(temp, "classic");
    await mkdir(classicDir, { recursive: true });
    await git(classicDir, ["init", "-b", "main"]);
    await configure(classicDir);

    await write(classicDir, "README.md", "fixture\n");
    if (failSetup) throw new Error("injected fixture setup failure");
    const prepCommit = await commit(classicDir, "prep");
    await writeMany(classicDir, CLASSIC_FILES);
    const classicCommit = await commit(classicDir, "classic");

    await git(classicDir, ["checkout", "-b", "native/mygo"]);
    await writeMany(classicDir, NATIVE_START_DOCS);
    if (nativeStartDrift) await write(classicDir, "pnpm-lock.yaml", "drifted lock\n");
    if (nativeStartNativeSource) {
      await write(classicDir, "apps/zcode-native/main.go", "package main\n");
      await write(classicDir, "apps/zcode-native/go.mod", "module fixture\n");
    }
    const nativeStartCommit = await commit(classicDir, "native start");
    await git(classicDir, ["checkout", "main"]);

    const currentDir = join(temp, "current");
    await git(classicDir, ["worktree", "add", currentDir, "native/mygo"]);

    completed = true;
    return {
      temp,
      classicDir,
      currentDir,
      prepCommit,
      classicCommit,
      nativeStartCommit,
      extraWorktrees: [],
      baseline: {
        version: "4.1.3",
        classicCommit,
        nativeStartCommit,
        branch: "native/mygo",
      },
    };
  } finally {
    // fixture setup 中途失败时 withFixture 还拿不到路径；这里必须在 makeFixture 内清理。
    if (!completed) {
      await rm(temp, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 }).catch(
        () => {},
      );
    }
  }
}

async function withFixture(optionsOrRun, maybeRun) {
  const options = typeof optionsOrRun === "function" ? {} : optionsOrRun;
  const run = typeof optionsOrRun === "function" ? optionsOrRun : maybeRun;
  const fixture = await makeFixture(options);
  try {
    return await run(fixture);
  } finally {
    for (const worktree of [fixture.currentDir, ...fixture.extraWorktrees]) {
      try {
        await git(fixture.classicDir, ["worktree", "remove", "--force", worktree]);
      } catch {
        // 临时目录稍后整体删除；这里只尽力移除 worktree 元数据。
      }
    }
    await rm(fixture.temp, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 });
  }
}

function check(fixture, overrides = {}) {
  return checkGitBaseline(fixture.currentDir, { ...fixture.baseline, ...overrides });
}

test(
  "accepts a clean baseline and allows this round's docs and verification files",
  { timeout: 60000 },
  () =>
    withFixture(async (fixture) => {
      await write(fixture.currentDir, "specs/native-desktop/nd00/coverage.json", "{}\n");
      await write(fixture.currentDir, "specs/native-desktop/nd00/validation.md", "# validation\n");
      await write(fixture.currentDir, "scripts/native-baseline/verify.mjs", "export {};\n");
      await write(fixture.currentDir, "architecture-policy.yaml", "modules: []\nchanged: true\n");

      assert.deepEqual(await check(fixture), []);
    }),
);

test(
  "rejects drift in root toolchain, workflows, config and existing scripts",
  { timeout: 60000 },
  () =>
    withFixture(async (fixture) => {
      const paths = [
        "pnpm-lock.yaml",
        "tsconfig.base.json",
        ".github/workflows/ci.yml",
        "config/default.json",
        "scripts/dev-desktop-env.mjs",
      ];
      for (const relative of paths) await write(fixture.currentDir, relative, "drift\n");

      const text = (await check(fixture)).join("\n");
      assert.match(text, /product source drift requires review/);
      for (const relative of paths) assert.match(text, new RegExp(relative.replaceAll(".", "\\.")));
    }),
);

test(
  "rejects untracked product files but permits allowed untracked docs and scripts",
  { timeout: 60000 },
  () =>
    withFixture(async (fixture) => {
      await write(fixture.currentDir, "scripts/native-baseline/allowed.mjs", "export {};\n");
      await write(fixture.currentDir, "specs/native-desktop/nd00/allowed.md", "# allowed\n");
      assert.deepEqual(await check(fixture), []);

      await write(fixture.currentDir, "packages/ui/src/untracked.ts", "export const x = 1;\n");
      const text = (await check(fixture)).join("\n");
      assert.match(text, /packages\/ui\/src\/untracked\.ts/);
    }),
);

test(
  "allows the formal native module and qualification after ND02",
  { timeout: 60000 },
  () =>
    withFixture(async (fixture) => {
      await write(fixture.currentDir, "apps/zcode-native/README.md", "# updated native\n");
      await write(fixture.currentDir, "apps/zcode-native/qualification/go.mod", "module fixture\n");
      await write(
        fixture.currentDir,
        "apps/zcode-native/qualification/ui_test.go",
        "package qualification\n",
      );
      await write(fixture.currentDir, "apps/zcode-native/go.mod", "module fixture\n");
      await write(fixture.currentDir, "apps/zcode-native/main.go", "package main\n");
      await write(fixture.currentDir, "apps/zcode-native/internal/app/app.go", "package app\n");
      await write(fixture.currentDir, "scripts/native/go-native.sh", "#!/usr/bin/env bash\n");
      await write(fixture.currentDir, "scripts/native/fmt-check.sh", "#!/usr/bin/env bash\n");
      await write(fixture.currentDir, "scripts/architecture/native-checks.mjs", "export {};\n");
      await write(
        fixture.currentDir,
        "package.json",
        '{\n  "name": "fixture",\n  "version": "4.1.3",\n  "scripts": { "native:test": "go test" }\n}\n',
      );
      await write(fixture.currentDir, "scripts/nd01/manual-evidence.ps1", "Write-Output 1\n");
      assert.deepEqual(await check(fixture), []);

      await write(fixture.currentDir, "packages/ui/src/untracked.ts", "export const x = 1;\n");
      const text = (await check(fixture)).join("\n");
      assert.match(text, /packages\/ui\/src\/untracked\.ts/);
    }),
);

test("rejects native source committed at the native start", { timeout: 60000 }, () =>
  withFixture({ nativeStartNativeSource: true }, async (fixture) => {
    await rm(join(fixture.currentDir, "apps/zcode-native/main.go"), { force: true });
    await rm(join(fixture.currentDir, "apps/zcode-native/go.mod"), { force: true });

    const text = (await check(fixture)).join("\n");
    assert.match(
      text,
      /classic to native start changed files outside the declared preparation documents: .*apps\/zcode-native\/main\.go/,
    );
    assert.match(text, /apps\/zcode-native\/go\.mod/);
  }),
);

test(
  "rejects a staged rename that moves product source into an allowed directory",
  { timeout: 60000 },
  () =>
    withFixture(async (fixture) => {
      await mkdir(join(fixture.currentDir, "scripts/native-baseline"), { recursive: true });
      await git(fixture.currentDir, [
        "mv",
        "packages/ui/src/App.tsx",
        "scripts/native-baseline/App.tsx",
      ]);

      const text = (await check(fixture)).join("\n");
      assert.match(text, /packages\/ui\/src\/App\.tsx/);
    }),
);

test("rejects a native start commit outside the current branch history", { timeout: 60000 }, () =>
  withFixture(async (fixture) => {
    const otherDir = join(fixture.temp, "other");
    fixture.extraWorktrees.push(otherDir);
    await git(fixture.classicDir, [
      "worktree",
      "add",
      "-b",
      "other",
      otherDir,
      fixture.classicCommit,
    ]);
    await write(otherDir, "other.txt", "other\n");
    const otherCommit = await commit(otherDir, "other");

    const text = (await check(fixture, { nativeStartCommit: otherCommit })).join("\n");
    assert.match(text, /native start is not in the current branch history/);
  }),
);

test(
  "rejects a native start that does not descend from the classic commit",
  { timeout: 60000 },
  () =>
    withFixture(async (fixture) => {
      const text = (await check(fixture, { nativeStartCommit: fixture.prepCommit })).join("\n");
      assert.match(text, /native start is not descended from the classic commit/);
    }),
);

test("rejects a dirty classic main worktree", { timeout: 60000 }, () =>
  withFixture(async (fixture) => {
    await write(fixture.classicDir, "dirty.txt", "dirty\n");
    const text = (await check(fixture)).join("\n");
    assert.match(text, /classic worktree contains changes/);
  }),
);

test("rejects a missing classic main worktree", { timeout: 60000 }, () =>
  withFixture(async (fixture) => {
    await git(fixture.classicDir, ["checkout", "-b", "scratch"]);
    const text = (await check(fixture)).join("\n");
    assert.match(text, /classic main worktree is missing/);
  }),
);

test("cleans the temporary repository when fixture setup fails", { timeout: 60000 }, async () => {
  let temp;
  await assert.rejects(
    makeFixture({
      failSetup: true,
      onTemp: (value) => {
        temp = value;
      },
    }),
    /injected fixture setup failure/,
  );
  assert.ok(temp);
  await assert.rejects(stat(temp), /ENOENT/);
});

test(
  "rejects incomplete baseline metadata including an empty working branch",
  { timeout: 60000 },
  () =>
    withFixture(async (fixture) => {
      assert.match((await check(fixture, { branch: "" })).join("\n"), /working branch is required/);
      assert.match(
        (await check(fixture, { branch: "   " })).join("\n"),
        /working branch is required/,
      );
      assert.match(
        (await check(fixture, { version: "" })).join("\n"),
        /product version is required/,
      );
      assert.match(
        (await check(fixture, { classicCommit: "abc" })).join("\n"),
        /full classic and native start commit IDs/,
      );
    }),
);

test(
  "rejects product changes between the classic commit and native start",
  { timeout: 60000 },
  () =>
    withFixture({ nativeStartDrift: true }, async (fixture) => {
      const original = await gitRaw(fixture.classicDir, [
        "show",
        `${fixture.classicCommit}:pnpm-lock.yaml`,
      ]);
      await writeFile(join(fixture.currentDir, "pnpm-lock.yaml"), original, "utf8");

      const text = (await check(fixture)).join("\n");
      assert.match(
        text,
        /classic to native start changed files outside the declared preparation documents: pnpm-lock\.yaml/,
      );
    }),
);
