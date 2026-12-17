import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import {
  findGitWorkspaceEscape,
  findGitWorkspaceEscapeInCommand,
} from "../src/tool/handlers/bash-git-workspace-scope.js";

function withWorkspace(run: (workspaceRoot: string, outside: string) => void) {
  const base = mkdtempSync(join(tmpdir(), "zcode-bash-git-scope-"));
  const workspaceRoot = join(base, "project");
  const outside = join(base, "outside");
  const ws = workspaceRoot.replace(/\\/g, "/");
  const out = outside.replace(/\\/g, "/");
  mkdirSync(workspaceRoot, { recursive: true });
  mkdirSync(outside, { recursive: true });
  writeFileSync(join(workspaceRoot, "file.txt"), "ok");
  try {
    run(ws, out);
  } finally {
    rmSync(base, { recursive: true, force: true });
  }
}

test("当前仓库内的 git 命令与相对 -C 子目录放行", () => {
  withWorkspace((workspaceRoot) => {
    const context = { workspaceRoot, workingDirectory: workspaceRoot };
    assert.equal(findGitWorkspaceEscapeInCommand("git status --short", context), null);
    assert.equal(findGitWorkspaceEscapeInCommand("git log -n 3", context), null);
    assert.equal(findGitWorkspaceEscapeInCommand("git -C sub status", context), null);
    assert.equal(
      findGitWorkspaceEscapeInCommand(`GIT_DIR=${workspaceRoot}/.git git status`, context),
      null,
    );
  });
});

test("git -C / --git-dir / --work-tree / core.worktree 不能指向 workspace 外", () => {
  withWorkspace((workspaceRoot, outside) => {
    const context = { workspaceRoot, workingDirectory: workspaceRoot };
    assert.ok(findGitWorkspaceEscapeInCommand(`git -C ${outside} status`, context));
    assert.ok(findGitWorkspaceEscapeInCommand(`git -C${outside} status`, context));
    assert.ok(findGitWorkspaceEscapeInCommand(`git --git-dir=${outside}/.git status`, context));
    assert.ok(findGitWorkspaceEscapeInCommand(`git --work-tree=${outside} status`, context));
    assert.ok(
      findGitWorkspaceEscapeInCommand(
        `git -c core.worktree=${outside} status`,
        context,
      ),
    );
    assert.ok(
      findGitWorkspaceEscapeInCommand(
        `git -C ../../${outside.split(/[\\/]/).at(-1)} status`,
        { workspaceRoot, workingDirectory: join(workspaceRoot, "sub") },
      ),
    );
  });
});

test("cd 到 workspace 外后执行 git 被拒绝，cd 在内部仍允许", () => {
  withWorkspace((workspaceRoot, outside) => {
    const context = { workspaceRoot, workingDirectory: workspaceRoot };
    assert.ok(findGitWorkspaceEscapeInCommand(`cd ${outside} && git status`, context));
    assert.ok(findGitWorkspaceEscapeInCommand(`cd .. && git status`, context));
    assert.equal(
      findGitWorkspaceEscapeInCommand(`cd ${join(workspaceRoot, ".")} && git status`, context),
      null,
    );
  });
});

test("环境变量 GIT_DIR / GIT_WORK_TREE / GIT_CONFIG 注入到 workspace 外被拒绝", () => {
  withWorkspace((workspaceRoot, outside) => {
    const context = { workspaceRoot, workingDirectory: workspaceRoot };
    assert.ok(
      findGitWorkspaceEscapeInCommand(`GIT_DIR=${outside}/.git git status`, context),
    );
    assert.ok(
      findGitWorkspaceEscapeInCommand(`GIT_WORK_TREE=${outside} git status`, context),
    );
    assert.ok(
      findGitWorkspaceEscapeInCommand(`env GIT_DIR=${outside}/.git git log`, context),
    );
    assert.ok(
      findGitWorkspaceEscapeInCommand(
        `GIT_CONFIG_PARAMETERS='core.worktree=${outside}' git status`,
        context,
      ),
    );
    assert.ok(
      findGitWorkspaceEscapeInCommand(`env -C ${outside} git status`, context),
    );
  });
});

test("动态/无法静态解析的目录覆盖一律拒绝", () => {
  withWorkspace((workspaceRoot) => {
    const context = { workspaceRoot, workingDirectory: workspaceRoot };
    const commands = [
      { argv: ["git", "-C", "$DIR", "status"], commandText: "git -C $DIR status", envAssignments: [], hasAssignmentPrefix: false, hasDynamicWords: true, hasRedirects: false, name: "git", redirects: [] },
      { argv: ["git", "status"], commandText: "git status", envAssignments: [{ name: "GIT_DIR", value: undefined }], hasAssignmentPrefix: true, hasDynamicWords: true, hasRedirects: false, name: "git", redirects: [] },
    ];
    assert.ok(findGitWorkspaceEscape(commands as never, context));
  });
});

test("常见全局选项、静态 -c/-C 配合动态后续参数、子目录相对 GIT_DIR 均应放行，~ 越界应拒绝", () => {
  withWorkspace((workspaceRoot) => {
    const context = { workspaceRoot, workingDirectory: workspaceRoot };
    assert.equal(findGitWorkspaceEscapeInCommand("git --version", context), null);
    assert.equal(findGitWorkspaceEscapeInCommand("git --no-optional-locks status", context), null);
    assert.equal(
      findGitWorkspaceEscapeInCommand('git -c core.quotepath=false diff "$FILE"', context),
      null,
    );
    assert.equal(
      findGitWorkspaceEscapeInCommand('git -C sub log --grep="$TERM"', context),
      null,
    );
    // git -C 不应污染外层 shell currentDir，连续两个同级子目录调用均在 workspace 内。
    assert.equal(
      findGitWorkspaceEscapeInCommand("git -C sub status && git -C other status", context),
      null,
    );
    // 在子目录使用指向仓库根的相对 GIT_DIR 应以 workspaceRoot 为边界放行。
    assert.equal(
      findGitWorkspaceEscapeInCommand("GIT_DIR=../.git git status", {
        workspaceRoot,
        workingDirectory: join(workspaceRoot, "sub"),
      }),
      null,
    );
    // ~ 路径必须拦截，不能被 resolve 成 <workspace>/~ 绕过。
    assert.ok(findGitWorkspaceEscapeInCommand("cd ~ && git status", context));
    assert.ok(findGitWorkspaceEscapeInCommand("git -C ~ status", context));
    assert.ok(findGitWorkspaceEscapeInCommand("GIT_DIR=~/.git git status", context));
  });
});
