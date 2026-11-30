import { access, mkdir } from "node:fs/promises";
import { dirname, normalize } from "node:path";
import type { GitWorktreeInfo } from "@zcode/shared";
import type { GitCommandProvider, GitCommandExecutionResult } from "../providers/gitCommandProvider.js";

const WORKTREE_COMMAND_TIMEOUT_MS = 60_000;

export interface GitWorktreeAddParams {
  repoRoot: string;
  path: string;
  branchName: string;
  startPoint?: string;
}

export interface GitWorktreeCommandFailure {
  message: string;
  timedOut: boolean;
}

export type GitWorktreeCommandOutcome = { ok: true } | ({ ok: false } & GitWorktreeCommandFailure);

export interface GitWorktreeRepo {
  resolveRepositoryRoot(workspacePath: string): Promise<string | null>;
  list(workspacePath: string): Promise<GitWorktreeInfo[]>;
  branchExists(repoRoot: string, branchName: string): Promise<boolean>;
  pathExists(absPath: string): Promise<boolean>;
  ensureParentDirectory(absPath: string): Promise<void>;
  add(params: GitWorktreeAddParams): Promise<GitWorktreeCommandOutcome>;
  remove(params: { repoRoot: string; path: string; force?: boolean }): Promise<GitWorktreeCommandOutcome>;
  prune(repoRoot: string): Promise<GitWorktreeCommandOutcome>;
}

function normalizePath(value: string): string {
  return normalize(value);
}

function toFailure(result: GitCommandExecutionResult): GitWorktreeCommandFailure {
  if (result.timedOut) {
    return { message: "git worktree command timed out", timedOut: true };
  }
  return {
    message:
      result.stderr.trim() || result.stdout.trim() || `git exited with code ${result.exitCode ?? "null"}`,
    timedOut: false,
  };
}

function ensureSuccess(result: GitCommandExecutionResult): GitWorktreeCommandOutcome {
  if (result.exitCode === 0 && !result.timedOut) {
    return { ok: true };
  }
  return { ok: false, ...toFailure(result) };
}

/**
 * 解析 `git worktree list --porcelain`。
 *
 * 记录之间用空行分隔；字段可顺序不定，`bare`/`detached`/`prunable` 是标记行。
 * 第一条记录是主工作树。
 */
export function parseWorktreePorcelain(stdout: string): GitWorktreeInfo[] {
  const blocks = stdout.replace(/\r\n/g, "\n").split(/\n\n+/u);
  const worktrees: GitWorktreeInfo[] = [];
  for (const block of blocks) {
    const lines = block.split("\n").map((line) => line.trim());
    if (lines.length === 0 || (lines.length === 1 && lines[0] === "")) {
      continue;
    }
    let path: string | null = null;
    let head: string | null = null;
    let branch: string | null = null;
    let isDetached = false;
    let isPrunable = false;
    let isBare = false;
    for (const line of lines) {
      if (line.startsWith("worktree ")) {
        path = normalizePath(line.slice("worktree ".length));
      } else if (line.startsWith("HEAD ")) {
        head = line.slice("HEAD ".length).trim() || null;
      } else if (line.startsWith("branch ")) {
        const ref = line.slice("branch ".length).trim();
        branch = ref.startsWith("refs/heads/") ? ref.slice("refs/heads/".length) : ref;
      } else if (line === "detached") {
        isDetached = true;
      } else if (line === "bare") {
        isBare = true;
      } else if (line === "prunable" || line.startsWith("prunable ")) {
        isPrunable = true;
      }
    }
    if (!path || isBare) {
      continue;
    }
    worktrees.push({
      path,
      head,
      branch,
      isDetached,
      isMain: worktrees.length === 0,
      isPrunable,
    });
  }
  return worktrees;
}

export function createGitWorktreeRepo(options: {
  commandProvider: GitCommandProvider;
}): GitWorktreeRepo {
  const { commandProvider } = options;

  async function run(workspacePath: string, args: string[], timeoutMs = WORKTREE_COMMAND_TIMEOUT_MS) {
    return await commandProvider.run({
      cwd: workspacePath,
      args,
      timeoutMs,
    });
  }

  return {
    async resolveRepositoryRoot(workspacePath: string): Promise<string | null> {
      const result = await run(workspacePath, ["rev-parse", "--show-toplevel"]);
      if (result.exitCode !== 0 || result.timedOut) {
        return null;
      }
      const firstLine = result.stdout.replace(/\r\n/g, "\n").split("\n")[0]?.trim();
      return firstLine ? normalizePath(firstLine) : null;
    },

    async list(workspacePath: string): Promise<GitWorktreeInfo[]> {
      const result = await run(workspacePath, ["worktree", "list", "--porcelain"]);
      if (result.exitCode !== 0 || result.timedOut) {
        return [];
      }
      return parseWorktreePorcelain(result.stdout);
    },

    async branchExists(repoRoot: string, branchName: string): Promise<boolean> {
      const result = await run(repoRoot, [
        "show-ref",
        "--verify",
        "--quiet",
        `refs/heads/${branchName}`,
      ]);
      return result.exitCode === 0 && !result.timedOut;
    },

    async pathExists(absPath: string): Promise<boolean> {
      try {
        await access(absPath);
        return true;
      } catch {
        return false;
      }
    },

    async ensureParentDirectory(absPath: string): Promise<void> {
      await mkdir(dirname(absPath), { recursive: true });
    },

    async add(params: GitWorktreeAddParams): Promise<GitWorktreeCommandOutcome> {
      const args = ["worktree", "add", "-b", params.branchName, params.path];
      if (params.startPoint) {
        args.push(params.startPoint);
      }
      return ensureSuccess(await run(params.repoRoot, args));
    },

    async remove(params: {
      repoRoot: string;
      path: string;
      force?: boolean;
    }): Promise<GitWorktreeCommandOutcome> {
      const args = ["worktree", "remove"];
      if (params.force) {
        args.push("--force");
      }
      args.push(params.path);
      return ensureSuccess(await run(params.repoRoot, args));
    },

    async prune(repoRoot: string): Promise<GitWorktreeCommandOutcome> {
      return ensureSuccess(await run(repoRoot, ["worktree", "prune"]));
    },
  };
}
