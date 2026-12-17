// Git worktree 管理（列表 / 创建 / 删除 / 清理残留）。
// 复用 GitCommandProvider，继承其环境隔离（清除 GIT_DIR/GIT_WORK_TREE 等）与超时/输出上限控制；
// 不缓存任何状态，每次操作都以 `git worktree list --porcelain` 为唯一事实来源。
import { access, mkdir, stat } from "node:fs/promises";
import { basename, dirname, join, resolve } from "node:path";
import { randomBytes } from "node:crypto";
import type {
  GitWorktreeCreateRequest,
  GitWorktreeCreateResult,
  GitWorktreeError,
  GitWorktreeErrorCode,
  GitWorktreeInfo,
  GitWorktreeListResult,
  GitWorktreePruneRequest,
  GitWorktreeRemoveRequest,
  GitWorktreeRemoveResult,
} from "@zcode/shared";
import {
  DEFAULT_GIT_COMMAND_TIMEOUT_MS,
  DEFAULT_GIT_OUTPUT_BYTES,
} from "../config.js";
import {
  type GitCommandExecutionResult,
  type GitCommandProvider,
} from "../providers/gitCommandProvider.js";

const WORKTREE_ADD_TIMEOUT_MS = 10 * 60_000;
const WORKTREE_REMOVE_TIMEOUT_MS = 5 * 60_000;
const MAX_TARGET_PATH_ATTEMPTS = 100;

export interface GitWorktreeRepo {
  listWorktrees(params: { workspacePath: string }): Promise<GitWorktreeListResult>;
  createWorktree(params: GitWorktreeCreateRequest): Promise<GitWorktreeCreateResult>;
  removeWorktree(params: GitWorktreeRemoveRequest): Promise<GitWorktreeRemoveResult>;
  pruneWorktrees(params: GitWorktreePruneRequest): Promise<{ ok: boolean; error?: GitWorktreeError }>;
}

interface PorcelainWorktree {
  path: string;
  head: string | null;
  branchName: string | null;
  isDetached: boolean;
  isLocked: boolean;
  isPrunable: boolean;
}

export function worktreeError(code: GitWorktreeErrorCode, detail?: string): GitWorktreeError {
  const messages: Record<GitWorktreeErrorCode, string> = {
    "not-repository": "The workspace is not a Git repository.",
    "invalid-branch-name": "Branch name is invalid.",
    "branch-already-exists": "Branch already exists.",
    "target-exists": "Worktree target directory already exists.",
    "worktree-not-found": "Worktree was not found in this repository.",
    "main-worktree": "The main worktree cannot be removed.",
    "worktree-dirty": "The worktree has uncommitted changes.",
    "git-unavailable": "Git is not available.",
    "git-failed": "Git could not complete the worktree operation.",
  };
  return { code, message: messages[code], ...(detail?.trim() ? { detail: detail.trim() } : {}) };
}

/** 解析 `git worktree list --porcelain`。导出用于单测。 */
export function parseWorktreeListPorcelain(stdout: string): PorcelainWorktree[] {
  const entries: PorcelainWorktree[] = [];
  let current: Partial<PorcelainWorktree> & { path?: string } = {};
  const flush = () => {
    if (!current.path) {
      current = {};
      return;
    }
    entries.push({
      path: current.path,
      head: current.head ?? null,
      branchName: current.branchName ?? null,
      isDetached: current.isDetached === true,
      isLocked: current.isLocked === true,
      isPrunable: current.isPrunable === true,
    });
    current = {};
  };

  for (const rawLine of stdout.replace(/\r\n/g, "\n").split("\n")) {
    const line = rawLine.replace(/\r$/, "");
    if (!line.trim()) {
      flush();
      continue;
    }
    const space = line.indexOf(" ");
    const key = space < 0 ? line : line.slice(0, space);
    const value = space < 0 ? "" : line.slice(space + 1).trim();
    switch (key) {
      case "worktree":
        if (current.path) flush();
        current.path = value;
        break;
      case "HEAD":
        current.head = value || null;
        break;
      case "branch":
        // refs/heads/feature/x -> feature/x
        current.branchName = value.replace(/^refs\/heads\//, "") || null;
        break;
      case "detached":
        current.isDetached = true;
        break;
      case "locked":
        current.isLocked = true;
        break;
      case "prunable":
        current.isPrunable = true;
        break;
      default:
        break;
    }
  }
  flush();

  return entries.map((entry) => ({
    ...entry,
    path: resolve(entry.path),
  }));
}

function normalizeForCompare(path: string): string {
  const normalized = resolve(path).replace(/[\\/]+$/, "");
  return process.platform === "win32" ? normalized.toLowerCase() : normalized;
}

export function sanitizeWorktreeSlug(value: string): string {
  const slug = value
    .trim()
    .replace(/[\\/:*?"<>|\s]+/g, "-")
    .replace(/[^A-Za-z0-9._-]/g, "-")
    .replace(/-+/g, "-")
    .replace(/^[-.]+|[-.]+$/g, "")
    .slice(0, 48);
  return slug || "worktree";
}

function detailOf(result: GitCommandExecutionResult): string | undefined {
  const detail = (result.stderr || result.stdout || "").trim();
  return detail ? detail.slice(0, 2_000) : undefined;
}

export function mapWorktreeCreateError(result: GitCommandExecutionResult): GitWorktreeError {
  const detail = detailOf(result);
  const normalized = (detail ?? "").toLowerCase();
  if (normalized.includes("already exists") || normalized.includes("is already used by worktree")) {
    return worktreeError("branch-already-exists", detail);
  }
  if (normalized.includes("not a valid branch name") || normalized.includes("invalid reference")) {
    return worktreeError("invalid-branch-name", detail);
  }
  return worktreeError("git-failed", detail);
}

export function createGitWorktreeRepo(options: {
  commandProvider: GitCommandProvider;
}): GitWorktreeRepo {
  const { commandProvider } = options;

  function run(
    cwd: string,
    args: string[],
    timeoutMs = DEFAULT_GIT_COMMAND_TIMEOUT_MS,
    maxOutputBytes = DEFAULT_GIT_OUTPUT_BYTES,
  ) {
    return commandProvider.run({ cwd, args, timeoutMs, maxOutputBytes });
  }

  async function pathExists(path: string): Promise<boolean> {
    try {
      await access(path);
      return true;
    } catch {
      return false;
    }
  }

  async function resolveRepoRoot(workspacePath: string): Promise<
    | { ok: true; repoRoot: string }
    | { ok: false; error: GitWorktreeError }
  > {
    const gitBinary = await commandProvider.resolveGitBinary().catch(() => null);
    if (!gitBinary) return { ok: false, error: worktreeError("git-unavailable") };
    if (!workspacePath?.trim() || workspacePath.includes("\0")) {
      return { ok: false, error: worktreeError("not-repository") };
    }
    if (!(await pathExists(workspacePath))) {
      return { ok: false, error: worktreeError("not-repository", "Workspace directory does not exist.") };
    }
    const result = await run(workspacePath, ["rev-parse", "--show-toplevel"]);
    if (result.exitCode !== 0 || result.timedOut || result.outputTruncated) {
      const detail = detailOf(result);
      const lowered = (detail ?? "").toLowerCase();
      if (lowered.includes("not a git repository")) {
        return { ok: false, error: worktreeError("not-repository", detail) };
      }
      return { ok: false, error: worktreeError("git-failed", detail) };
    }
    const repoRoot = result.stdout.trim().split(/\r?\n/)[0]?.trim();
    if (!repoRoot) return { ok: false, error: worktreeError("git-failed", "Empty repository root.") };
    return { ok: true, repoRoot: resolve(repoRoot) };
  }

  async function readPorcelain(repoRoot: string): Promise<
    | { ok: true; entries: PorcelainWorktree[] }
    | { ok: false; error: GitWorktreeError }
  > {
    const result = await run(repoRoot, ["worktree", "list", "--porcelain"]);
    if (result.exitCode !== 0 || result.timedOut || result.outputTruncated) {
      return { ok: false, error: worktreeError("git-failed", detailOf(result)) };
    }
    return { ok: true, entries: parseWorktreeListPorcelain(result.stdout) };
  }

  async function isWorktreeDirty(path: string): Promise<boolean | null> {
    if (!(await pathExists(path))) return false;
    try {
      if (!(await stat(path)).isDirectory()) return null;
    } catch {
      return null;
    }
    const result = await run(path, ["status", "--porcelain", "--untracked-files=normal"]);
    if (result.exitCode !== 0 || result.timedOut || result.outputTruncated) return null;
    return result.stdout.trim().length > 0;
  }

  async function toInfo(
    entry: PorcelainWorktree,
    mainRoot: string,
  ): Promise<GitWorktreeInfo> {
    const exists = await pathExists(entry.path);
    const dirty = entry.isPrunable || !exists ? false : await isWorktreeDirty(entry.path);
    return {
      path: entry.path,
      head: entry.head,
      branchName: entry.branchName,
      isMain: normalizeForCompare(entry.path) === normalizeForCompare(mainRoot),
      isDetached: entry.isDetached,
      isDirty: dirty === true,
      isLocked: entry.isLocked,
      isPrunable: entry.isPrunable,
      isMissing: !exists,
    };
  }

  async function listWorktreesInternal(repoRoot: string): Promise<
    | { ok: true; worktrees: GitWorktreeInfo[] }
    | { ok: false; error: GitWorktreeError }
  > {
    const porcelain = await readPorcelain(repoRoot);
    if (!porcelain.ok) return porcelain;
    // 在 linked worktree 中执行时 rev-parse --show-toplevel 返回的是 linked 目录而非主目录；
    // git 保证 porcelain 首项是主 worktree，以它作为唯一 mainRoot，避免主/副同时标 isMain: true。
    const mainRoot = porcelain.entries[0]?.path ?? repoRoot;
    const worktrees = await Promise.all(
      porcelain.entries.map((entry) => toInfo(entry, mainRoot)),
    );
    if (worktrees[0]) worktrees[0] = { ...worktrees[0], isMain: true };
    return { ok: true, worktrees };
  }

  async function branchExists(repoRoot: string, branchName: string): Promise<boolean | null> {
    const result = await run(repoRoot, [
      "show-ref",
      "--verify",
      "--quiet",
      `refs/heads/${branchName}`,
    ]);
    if (result.exitCode === 0) return true;
    if (result.exitCode === 1) return false;
    // show-ref 在仓库尚无提交时也可能返回 1；非零/异常交给后续 add 给出准确错误。
    return null;
  }

  return {
    async listWorktrees(params) {
      const resolved = await resolveRepoRoot(params.workspacePath);
      if (!resolved.ok) return { ok: false, worktrees: [], error: resolved.error };
      const listed = await listWorktreesInternal(resolved.repoRoot);
      if (!listed.ok) return { ok: false, worktrees: [], error: listed.error };
      return { ok: true, worktrees: listed.worktrees };
    },

    async createWorktree(params) {
      const resolved = await resolveRepoRoot(params.workspacePath);
      if (!resolved.ok) return { ok: false, error: resolved.error };
      const repoRoot = resolved.repoRoot;

      const branchName =
        params.branchName?.trim() ||
        `worktree/${sanitizeWorktreeSlug(params.name ?? "")}-${randomBytes(2).toString("hex")}`;
      // 拒绝以 '-' 开头的分支名与起止点，防止被 git 解释为命令行选项。
      if (branchName.includes("\0") || branchName.includes("..") || branchName.startsWith("-")) {
        return { ok: false, error: worktreeError("invalid-branch-name") };
      }
      const checkRef = await run(repoRoot, ["check-ref-format", "--branch", branchName]);
      if (checkRef.exitCode !== 0 || checkRef.timedOut || checkRef.outputTruncated) {
        return { ok: false, error: worktreeError("invalid-branch-name", detailOf(checkRef)) };
      }
      const exists = await branchExists(repoRoot, branchName);
      if (exists === true) {
        return { ok: false, error: worktreeError("branch-already-exists", branchName) };
      }

      const startPoint = params.startPoint?.trim() || null;
      if (startPoint && (startPoint.includes("\0") || startPoint.startsWith("-"))) {
        return { ok: false, error: worktreeError("git-failed", `Invalid start point: ${startPoint}`) };
      }

      const slug = sanitizeWorktreeSlug(params.name?.trim() || branchName);
      const parentDir = dirname(repoRoot);
      const baseName = `${basename(repoRoot)}-wt-${slug}`;
      let targetPath = join(parentDir, baseName);
      let attempt = 1;
      while ((await pathExists(targetPath)) && attempt < MAX_TARGET_PATH_ATTEMPTS) {
        attempt += 1;
        targetPath = join(parentDir, `${baseName}-${attempt}`);
      }
      if (await pathExists(targetPath)) {
        return { ok: false, error: worktreeError("target-exists", targetPath) };
      }
      await mkdir(parentDir, { recursive: true });

      const args = ["worktree", "add", "-b", branchName, "--", targetPath];
      if (startPoint) args.push(startPoint);
      const addResult = await run(repoRoot, args, WORKTREE_ADD_TIMEOUT_MS);
      if (addResult.exitCode !== 0 || addResult.timedOut || addResult.outputTruncated) {
        return { ok: false, error: mapWorktreeCreateError(addResult) };
      }

      const listed = await listWorktreesInternal(repoRoot);
      if (listed.ok) {
        const found = listed.worktrees.find(
          (worktree) => normalizeForCompare(worktree.path) === normalizeForCompare(targetPath),
        );
        if (found) return { ok: true, worktree: found };
      }
      return {
        ok: true,
        worktree: {
          path: resolve(targetPath),
          head: null,
          branchName,
          isMain: false,
          isDetached: false,
          isDirty: false,
          isLocked: false,
          isPrunable: false,
          isMissing: false,
        },
      };
    },

    async removeWorktree(params) {
      const resolved = await resolveRepoRoot(params.workspacePath);
      if (!resolved.ok) return { ok: false, error: resolved.error };
      const repoRoot = resolved.repoRoot;
      if (!params.worktreePath?.trim() || params.worktreePath.includes("\0")) {
        return { ok: false, error: worktreeError("worktree-not-found") };
      }
      const targetPath = resolve(params.worktreePath);
      const porcelain = await readPorcelain(repoRoot);
      if (!porcelain.ok) return { ok: false, error: porcelain.error };
      const entry = porcelain.entries.find(
        (candidate) => normalizeForCompare(candidate.path) === normalizeForCompare(targetPath),
      );
      if (!entry) {
        return { ok: false, error: worktreeError("worktree-not-found", params.worktreePath) };
      }
      const mainRoot = porcelain.entries[0]?.path;
      const isMain = Boolean(
        mainRoot && normalizeForCompare(entry.path) === normalizeForCompare(mainRoot),
      );
      if (isMain) return { ok: false, error: worktreeError("main-worktree") };

      const missing = !(await pathExists(entry.path));
      if (!missing) {
        const dirty = await isWorktreeDirty(entry.path);
        if (dirty === null) {
          return { ok: false, error: worktreeError("git-failed", "Failed to read worktree status.") };
        }
        if (dirty && params.force !== true) {
          return { ok: false, error: worktreeError("worktree-dirty", entry.path) };
        }
        const removeArgs = ["worktree", "remove"];
        if (params.force === true) removeArgs.push("--force");
        removeArgs.push("--", entry.path);
        const removeResult = await run(repoRoot, removeArgs, WORKTREE_REMOVE_TIMEOUT_MS);
        if (removeResult.exitCode !== 0 || removeResult.timedOut || removeResult.outputTruncated) {
          return { ok: false, error: worktreeError("git-failed", detailOf(removeResult)) };
        }
      }
      // 清理缺失目录或已删除但仍登记在 .git/worktrees 的残留条目。
      await run(repoRoot, ["worktree", "prune"]).catch(() => undefined);
      return { ok: true };
    },

    async pruneWorktrees(params) {
      const resolved = await resolveRepoRoot(params.workspacePath);
      if (!resolved.ok) return { ok: false, error: resolved.error };
      const result = await run(resolved.repoRoot, ["worktree", "prune"]);
      if (result.exitCode !== 0 || result.timedOut || result.outputTruncated) {
        return { ok: false, error: worktreeError("git-failed", detailOf(result)) };
      }
      return { ok: true };
    },
  };
}
