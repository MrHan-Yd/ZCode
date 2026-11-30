import { createHash, randomBytes } from "node:crypto";
import { homedir } from "node:os";
import { isAbsolute, join, normalize, resolve } from "node:path";
import type {
  GitRepositoryRequest,
  GitWorktreeCreateRequest,
  GitWorktreeCreateResult,
  GitWorktreeFailureCode,
  GitWorktreeInfo,
  GitWorktreeMutationResult,
  GitWorktreeRemoveRequest,
  GitWorktreeSuggestion,
} from "@zcode/shared";
import type { IGitWorktreeService } from "./gitWorktree.js";
import type { GitWorktreeRepo } from "./repo/gitWorktreeRepo.js";

export interface GitWorktreeServiceOptions {
  repo: GitWorktreeRepo;
  /** 覆盖默认 worktree 根目录（测试用）。 */
  worktreeRoot?: () => string;
  /** 注入当前时间（测试用）。 */
  now?: () => Date;
  /** git 二进制是否可用；缺省视为可用。 */
  isGitAvailable?: () => Promise<boolean>;
}

function pad(value: number, length = 2): string {
  return String(value).padStart(length, "0");
}

function formatStamp(date: Date): string {
  return (
    `${date.getFullYear()}${pad(date.getMonth() + 1)}${pad(date.getDate())}` +
    `-${pad(date.getHours())}${pad(date.getMinutes())}${pad(date.getSeconds())}`
  );
}

function repoHash(repoRoot: string): string {
  return createHash("sha1").update(normalize(repoRoot)).digest("hex").slice(0, 12);
}

function shortRandom(): string {
  return randomBytes(2).toString("hex");
}

function samePath(left: string, right: string): boolean {
  const a = normalize(resolve(left));
  const b = normalize(resolve(right));
  return process.platform === "win32" ? a.toLowerCase() === b.toLowerCase() : a === b;
}

function classifyAddFailure(message: string): GitWorktreeFailureCode {
  const lower = message.toLowerCase();
  if (lower.includes("already checked out") || lower.includes("already registered")) {
    return "path-already-exists";
  }
  if (lower.includes("already exists")) {
    return "branch-already-exists";
  }
  return "command-failed";
}

export function createGitWorktreeService(options: GitWorktreeServiceOptions): IGitWorktreeService {
  const { repo } = options;
  const now = options.now ?? (() => new Date());
  const worktreeRoot =
    options.worktreeRoot ?? (() => join(homedir(), ".zcode", "worktrees"));

  function failure(code: GitWorktreeFailureCode, message: string): GitWorktreeMutationResult {
    return { ok: false, code, message };
  }

  async function buildSuggestion(workspacePath: string): Promise<GitWorktreeSuggestion> {
    const repoRoot = await repo.resolveRepositoryRoot(workspacePath);
    const anchor = repoRoot ?? workspacePath;
    const stamp = formatStamp(now());
    const suffix = shortRandom();
    return {
      path: join(worktreeRoot(), repoHash(anchor), `${stamp}-${suffix}`),
      branchName: `zcode/${stamp}-${suffix}`,
    };
  }

  return {
    async suggest(params: GitRepositoryRequest): Promise<GitWorktreeSuggestion> {
      return await buildSuggestion(params.workspacePath);
    },

    async list(params: GitRepositoryRequest): Promise<GitWorktreeInfo[]> {
      return await repo.list(params.workspacePath);
    },

    async create(params: GitWorktreeCreateRequest): Promise<GitWorktreeCreateResult> {
      if (options.isGitAvailable && !(await options.isGitAvailable())) {
        return { ok: false, code: "git-unavailable", message: "Git is not available on this host." };
      }
      const repoRoot = await repo.resolveRepositoryRoot(params.workspacePath);
      if (!repoRoot) {
        return { ok: false, code: "not-repository", message: "Workspace is not a Git repository." };
      }

      const suggestion = await buildSuggestion(params.workspacePath);
      const path = params.path?.trim() || suggestion.path;
      const branchName = params.branchName?.trim() || suggestion.branchName;

      if (!isAbsolute(path)) {
        return { ok: false, code: "invalid-path", message: "Worktree path must be absolute." };
      }
      if (await repo.pathExists(path)) {
        return {
          ok: false,
          code: "path-already-exists",
          message: "Worktree path already exists.",
        };
      }
      if (await repo.branchExists(repoRoot, branchName)) {
        return {
          ok: false,
          code: "branch-already-exists",
          message: `Branch already exists: ${branchName}`,
        };
      }

      await repo.ensureParentDirectory(path);
      const added = await repo.add({
        repoRoot,
        path,
        branchName,
        startPoint: params.startPoint?.trim() || undefined,
      });
      if (!added.ok) {
        return { ok: false, code: classifyAddFailure(added.message), message: added.message };
      }

      const worktrees = await repo.list(repoRoot);
      const created = worktrees.find((entry) => samePath(entry.path, path));
      return {
        ok: true,
        path,
        branchName,
        worktree:
          created ?? {
            path,
            head: null,
            branch: branchName,
            isDetached: false,
            isMain: false,
            isPrunable: false,
          },
      };
    },

    async remove(params: GitWorktreeRemoveRequest): Promise<GitWorktreeMutationResult> {
      const repoRoot = await repo.resolveRepositoryRoot(params.workspacePath);
      if (!repoRoot) {
        return failure("not-repository", "Workspace is not a Git repository.");
      }
      const worktrees = await repo.list(repoRoot);
      if (!worktrees.some((entry) => samePath(entry.path, params.path))) {
        return failure("invalid-path", "Path is not a registered worktree of this repository.");
      }
      const removed = await repo.remove({
        repoRoot,
        path: params.path,
        force: params.force === true,
      });
      return removed.ok ? { ok: true } : failure("command-failed", removed.message);
    },

    async prune(params: GitRepositoryRequest): Promise<GitWorktreeMutationResult> {
      const repoRoot = await repo.resolveRepositoryRoot(params.workspacePath);
      if (!repoRoot) {
        return failure("not-repository", "Workspace is not a Git repository.");
      }
      const pruned = await repo.prune(repoRoot);
      return pruned.ok ? { ok: true } : failure("command-failed", pruned.message);
    },
  };
}
