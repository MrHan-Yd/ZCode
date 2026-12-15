/* eslint-disable max-lines */
import { mkdtemp, readFile, rm, stat } from "node:fs/promises";
import { tmpdir } from "node:os";
import { isAbsolute, join, resolve, sep } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import type {
  GitBranchMutationAction,
  GitBranchMutationIssue,
  GitBranchMutationResult,
  GitCommitGraphRequest,
  GitCommitGraphFilterOptions,
  GitCommitGraphFilterOptionsRequest,
  GitDiffQuery,
  GitDiffResult,
  GitIdentity,
  GitLocalBranch,
  GitLocalBranchListResult,
  GitPullResult,
  GitWorkspaceRepositoryInfo,
  GitPushResult,
} from "@zcode/shared";
import { createServiceLogger } from "#src/logger/serviceLogger.js";
import {
  DEFAULT_GIT_COMMAND_TIMEOUT_MS,
  DEFAULT_GIT_COMMIT_TIMEOUT_MS,
  DEFAULT_GIT_DIFF_BYTES,
  DEFAULT_GIT_DIFF_TIMEOUT_MS,
  DEFAULT_GIT_OUTPUT_BYTES,
  DEFAULT_GIT_PULL_OUTPUT_BYTES,
  DEFAULT_GIT_PULL_TIMEOUT_MS,
  DEFAULT_GIT_PUSH_OUTPUT_BYTES,
  DEFAULT_GIT_PUSH_TIMEOUT_MS,
  getGitNullDevicePath,
  isPathInWorkspaceScope,
  normalizeGitPath,
  normalizeWorkspaceInRepoPath,
} from "../config.js";
import {
  aggregateGitPullDiffTotals,
  classifyGitPullFailure,
  createGitPullError,
  formatGitPullErrorMessage,
  isGitPullUpdated,
  GIT_PULL_ISSUE_MESSAGES,
  type GitPullDiffTotals,
} from "./gitPullHelpers.js";
import {
  createGitCommandProvider,
  type GitCommandExecutionResult,
  type GitCommandProvider,
} from "../providers/gitCommandProvider.js";
import {
  ensureGitGraphCommandBudget,
  validateGitGraphQuery,
  validateGitGraphOptionsRequest,
} from "./gitCommitGraphLimits.js";
import { queryGitCommitGraph, queryGitCommitGraphFilterOptions } from "./gitCommitGraphQuery.js";
import { runGitCommandWithPathspecs, splitGitPathBatches } from "./gitPathspec.js";
import {
  buildUntrackedTextDiffResult,
  buildUntrackedStats,
  dropIncompleteNumstatRecord,
  ensureGitCommandSucceeded,
  ensureRepositoryAvailable,
  fileExists,
  inferKindFromNumstat,
  isMissingWorkingDirectoryResult,
  isNotRepositoryResult,
  normalizeInputPath,
  parseGitBranchMutationIssues,
  parseGitConfigValue,
  parseNumstat,
  parseStatusPorcelain,
  toInvalidBranchNameIssue,
  toDiffResult,
} from "./gitCliHelpers.js";
import {
  createEmptySummary,
  type GitBranchComparisonChange,
  type GitBranchComparisonSnapshot,
  type GitCliRepo,
  type GitCommitGraphSnapshot,
  type GitLineStat,
  type GitResolvedRepository,
  type GitStatusEntry,
  type GitStatusSnapshot,
} from "./gitCliTypes.js";

export type {
  GitBranchComparisonChange,
  GitBranchComparisonSnapshot,
  GitCliRepo,
  GitLineStat,
  GitResolvedRepository,
  GitStatusEntry,
  GitStatusSnapshot,
} from "./gitCliTypes.js";

function toUnavailableDiff(path: string, summary: string): GitDiffResult {
  return {
    path,
    availability: "unavailable",
    patch: null,
    beforeContent: null,
    afterContent: null,
    summary,
  };
}

interface GitDiffContents {
  beforeContent: string;
  afterContent: string;
}

function toCompleteDiffContents(
  beforeContent: string | null,
  afterContent: string | null,
): GitDiffContents | null {
  // 完整 diff 的任一侧读取失败后若被补成空字符串，UI 会把“不可读”误判成
  // “文件为空”，进而把整个文件渲染成新增或删除。完整内容对必须一起成功或一起降级。
  if (beforeContent === null || afterContent === null) {
    return null;
  }

  return { beforeContent, afterContent };
}

const CONFLICTED_STATS_BATCH_SIZE = 50;

function toLiteralPathspec(repoRelativePath: string): string {
  return `:(top,literal)${repoRelativePath}`;
}

/** 分支对比的 Git pathspec：仓库根目录不限定，子目录 workspace 只看该目录。 */
function toWorkspacePathspec(workspaceInRepoPath: string): string[] {
  return workspaceInRepoPath === "." ? [] : [toLiteralPathspec(workspaceInRepoPath)];
}

async function resolveBranchComparisonBase(
  commandProvider: GitCommandProvider,
  repoRoot: string,
  trackingBranchName: string,
): Promise<string> {
  const result = await commandProvider.run({
    cwd: repoRoot,
    args: ["merge-base", trackingBranchName, "HEAD"],
    timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
    maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
  });
  if (result.timedOut || result.outputTruncated || result.exitCode !== 0) {
    ensureGitCommandSucceeded("git merge-base upstream HEAD", result);
  }
  const base = result.stdout.trim();
  if (!base) {
    throw new Error(
      `Branch ${trackingBranchName} has no common history with HEAD (git merge-base returned empty).`,
    );
  }
  return base;
}

async function readConflictedStats(
  commandProvider: GitCommandProvider,
  repoRoot: string,
  entries: readonly GitStatusEntry[],
): Promise<Map<string, GitLineStat>> {
  const conflictedPaths = entries.filter((entry) => entry.isConflicted).map((entry) => entry.path);
  if (conflictedPaths.length === 0) {
    return new Map();
  }

  // 只统计冲突路径：整仓 numstat 在工作区改动很大时会超过输出上限，冲突文件又退回 0/0。
  // 同时按 Windows 命令行长度上限分批，避免长路径冲突文件触发 spawn ENAMETOOLONG。
  const stats = new Map<string, GitLineStat>();
  for (const batch of splitGitPathBatches(
    ["diff", "HEAD", "--numstat", "-z", "--"],
    conflictedPaths.map(toLiteralPathspec),
    { maxPathsPerBatch: CONFLICTED_STATS_BATCH_SIZE },
  )) {
    const result = await commandProvider.run({
      cwd: repoRoot,
      args: ["diff", "HEAD", "--numstat", "-z", "--", ...batch],
      timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
      maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
    });
    if (result.timedOut || result.outputTruncated || result.exitCode !== 0) {
      // 行数只是辅助信息；读取失败时这一批保持 0/0，不能让整个 status 快照失败。
      log.warn(
        undefined,
        `conflicted numstat unavailable; keep zero stats repoRoot=${repoRoot} exitCode=${result.exitCode} truncated=${result.outputTruncated} timedOut=${result.timedOut}`,
      );
      continue;
    }
    for (const [path, stat] of parseNumstat(result.stdout)) stats.set(path, stat);
  }
  return stats;
}

const GIT_OPERATION_MARKERS = [
  "MERGE_HEAD",
  "CHERRY_PICK_HEAD",
  "REVERT_HEAD",
  "REBASE_HEAD",
  "rebase-merge",
  "rebase-apply",
  "BISECT_LOG",
] as const;

const log = createServiceLogger("git-repo");

// 临时 index 目录清理是 best-effort：只对「文件仍被占用」这类瞬时错误做短暂重试。
// 清理失败绝不能向上抛，否则会覆盖提交本身的结果或错误
// （事故里 finally 的 EBUSY 覆盖了真实提交结果，见 specs/git-commit-timeout-recovery.md）。
const TEMP_INDEX_CLEANUP_RETRY_DELAYS_MS = [50, 100, 200, 400, 800, 1600] as const;

function getErrorCode(error: unknown): string | undefined {
  return typeof error === "object" && error !== null
    ? (error as NodeJS.ErrnoException).code
    : undefined;
}

function isRetryableTempIndexCleanupError(error: unknown): boolean {
  const code = getErrorCode(error);
  return code === "EBUSY" || code === "EPERM" || code === "EACCES" || code === "ENOTEMPTY";
}

async function removeTempIndexDir(dir: string): Promise<void> {
  for (let attempt = 0; ; attempt += 1) {
    try {
      await rm(dir, { recursive: true, force: true });
      return;
    } catch (error) {
      const retryDelay = TEMP_INDEX_CLEANUP_RETRY_DELAYS_MS[attempt];
      if (!isRetryableTempIndexCleanupError(error) || retryDelay === undefined) {
        // 清理失败只影响临时目录是否残留，不改变本次提交的结果或错误。
        log.warn(
          undefined,
          `git temp index cleanup failed dir=${dir} code=${getErrorCode(error) ?? "unknown"}`,
        );
        return;
      }

      await sleep(retryDelay);
    }
  }
}

function normalizeWatchPath(path: string): string {
  const trimmed = path.trim();
  if (trimmed === "/" || /^[A-Za-z]:[\\/]?$/.test(trimmed)) {
    return trimmed;
  }

  return trimmed.replace(/[\\/]+$/, "");
}

function addAutoRefreshWatchPath(
  paths: GitResolvedRepository["autoRefreshWatchPaths"],
  path: string,
  recursive: boolean,
): void {
  const normalizedPath = normalizeWatchPath(path);
  if (!normalizedPath || paths.some((entry) => entry.path === normalizedPath)) {
    return;
  }

  paths.push({
    path: normalizedPath,
    recursive,
  });
}

function buildAutoRefreshWatchPaths(params: {
  workspacePath: string;
  absoluteGitDir: string;
  gitCommonDir: string;
}): GitResolvedRepository["autoRefreshWatchPaths"] {
  const paths: GitResolvedRepository["autoRefreshWatchPaths"] = [];
  // Linux 上对 workspacePath 做 recursive fs.watch 会为整棵 workspace
  // 分配 watcher；慢挂载或大型生成目录会阻塞 workspace Host。workspace 内容 watcher
  // 由 UI 按 workspace Host 平台决定，这里只输出 Git 元数据边界。

  // Git 元数据可能在 linked worktree 或 separate git-dir 中位于 repoRoot 之外。
  // UI 只知道工作区路径，不能猜 `.git` 布局；这里用 Git 自身解析出的目录作为刷新边界。
  addAutoRefreshWatchPath(paths, params.absoluteGitDir, true);
  const resolvedCommonDir = params.gitCommonDir
    ? isAbsolute(params.gitCommonDir)
      ? params.gitCommonDir
      : // `git rev-parse --git-common-dir` 的相对结果以命令 cwd 为基准，
        // 子目录 workspace 若误用 repoRoot 会把 `/root` + `../.git` 解析成 `/.git`。
        resolve(params.workspacePath, params.gitCommonDir)
    : params.absoluteGitDir;
  addAutoRefreshWatchPath(paths, resolvedCommonDir, true);

  return paths;
}

function isPreviewableText(content: string): boolean {
  return !content.includes("\0");
}

async function readWorkingTreePreviewContent(absolutePath: string): Promise<string | null> {
  try {
    const fileStat = await stat(absolutePath);
    if (!fileStat.isFile() || fileStat.size > DEFAULT_GIT_DIFF_BYTES) {
      return null;
    }

    const content = await readFile(absolutePath, "utf-8");
    return isPreviewableText(content) ? content : null;
  } catch {
    // 文件删除和原子保存窗口都会让 stat/readFile 失败；这里不能猜成合法空文件。
    return null;
  }
}

async function readGitBlobPreviewContent({
  commandProvider,
  repoRoot,
  ref,
  repoRelativePath,
}: {
  commandProvider: GitCommandProvider;
  repoRoot: string;
  ref: string;
  repoRelativePath: string;
}): Promise<string | null> {
  const result = await commandProvider.run({
    cwd: repoRoot,
    args: ["show", `${ref}:${repoRelativePath}`],
    timeoutMs: DEFAULT_GIT_DIFF_TIMEOUT_MS,
    maxOutputBytes: DEFAULT_GIT_DIFF_BYTES,
  });

  if (
    result.timedOut ||
    result.outputTruncated ||
    result.exitCode !== 0 ||
    !isPreviewableText(result.stdout)
  ) {
    return null;
  }

  return result.stdout;
}

async function readBranchDiffContents({
  commandProvider,
  repoRoot,
  repoRelativePath,
  trackingBranchName,
}: {
  commandProvider: GitCommandProvider;
  repoRoot: string;
  repoRelativePath: string;
  trackingBranchName: string;
}): Promise<GitDiffContents | null> {
  const mergeBaseResult = await commandProvider.run({
    cwd: repoRoot,
    args: ["merge-base", trackingBranchName, "HEAD"],
    timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
    maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
  });
  const mergeBase = mergeBaseResult.exitCode === 0 ? mergeBaseResult.stdout.trim() : "";
  const beforeContent = await readGitBlobPreviewContent({
    commandProvider,
    repoRoot,
    ref: mergeBase || trackingBranchName,
    repoRelativePath,
  });
  const afterContent = await readGitBlobPreviewContent({
    commandProvider,
    repoRoot,
    ref: "HEAD",
    repoRelativePath,
  });

  return toCompleteDiffContents(beforeContent, afterContent);
}

async function readStagedDiffContents({
  commandProvider,
  repoRoot,
  repoRelativePath,
}: {
  commandProvider: GitCommandProvider;
  repoRoot: string;
  repoRelativePath: string;
}): Promise<GitDiffContents | null> {
  const beforeContent = await readGitBlobPreviewContent({
    commandProvider,
    repoRoot,
    ref: "HEAD",
    repoRelativePath,
  });
  const afterContent = await readGitBlobPreviewContent({
    commandProvider,
    repoRoot,
    ref: "",
    repoRelativePath,
  });

  return toCompleteDiffContents(beforeContent, afterContent);
}

async function readUnstagedDiffContents({
  absolutePath,
  commandProvider,
  repoRoot,
  repoRelativePath,
}: {
  absolutePath: string;
  commandProvider: GitCommandProvider;
  repoRoot: string;
  repoRelativePath: string;
}): Promise<GitDiffContents | null> {
  const beforeContent = await readGitBlobPreviewContent({
    commandProvider,
    repoRoot,
    ref: "",
    repoRelativePath,
  });
  const afterContent = await readWorkingTreePreviewContent(absolutePath);

  return toCompleteDiffContents(beforeContent, afterContent);
}

function withDiffContents(diff: GitDiffResult, contents: GitDiffContents | null): GitDiffResult {
  if (diff.availability !== "patch") {
    return diff;
  }

  if (!contents) {
    // Git patch 已经成功生成时，全文预览失败只应关闭 MultiFileDiff，不能把正确 patch 一并丢弃。
    return diff;
  }

  return {
    ...diff,
    beforeContent: contents.beforeContent,
    afterContent: contents.afterContent,
  };
}

function toBranchMutationFailure(params: {
  action: GitBranchMutationAction;
  branchName: string | null;
  created?: boolean;
  summary: GitStatusSnapshot["summary"];
  issues: GitBranchMutationIssue[];
}): GitBranchMutationResult {
  return {
    ok: false,
    action: params.action,
    branchName: params.branchName,
    didChange: false,
    created: params.created ?? false,
    summary: params.summary,
    issues: params.issues,
  };
}

function toBranchMutationSuccess(params: {
  action: GitBranchMutationAction;
  branchName: string;
  didChange: boolean;
  created: boolean;
  summary: GitStatusSnapshot["summary"];
}): GitBranchMutationResult {
  return {
    ok: true,
    action: params.action,
    branchName: params.branchName,
    didChange: params.didChange,
    created: params.created,
    summary: params.summary,
    issues: [],
  };
}

function parseBranchRefRecords(stdout: string, currentBranchName: string | null): GitLocalBranch[] {
  return stdout
    .replace(/\r\n/g, "\n")
    .split("\n")
    .filter((line) => line.length > 0)
    .map((line): GitLocalBranch | null => {
      const [name, upstreamName, commitHash, commitTimestamp] = line.split("\0");
      if (!name) {
        return null;
      }

      const timestampSeconds = commitTimestamp ? Number.parseInt(commitTimestamp, 10) : Number.NaN;
      return {
        name,
        isCurrent: name === currentBranchName,
        upstreamName: upstreamName || null,
        commitHash: commitHash || null,
        commitTimestampMs: Number.isNaN(timestampSeconds) ? null : timestampSeconds * 1000,
      };
    })
    .filter((branch): branch is GitLocalBranch => Boolean(branch))
    .sort((left, right) => {
      if (left.isCurrent !== right.isCurrent) {
        return left.isCurrent ? -1 : 1;
      }

      const leftTimestamp = left.commitTimestampMs ?? Number.NEGATIVE_INFINITY;
      const rightTimestamp = right.commitTimestampMs ?? Number.NEGATIVE_INFINITY;
      if (leftTimestamp !== rightTimestamp) {
        return rightTimestamp - leftTimestamp;
      }

      return left.name.localeCompare(right.name);
    });
}

function parseTrackingRemoteName(trackingBranchName: string | null): string | null {
  const remoteName = trackingBranchName?.split("/")[0]?.trim() ?? "";
  return remoteName.length > 0 ? remoteName : null;
}

function parseRemoteList(stdout: string): string[] {
  return stdout
    .replace(/\r\n/g, "\n")
    .split("\n")
    .map((line) => line.trim())
    .filter((line) => line.length > 0);
}

interface GitIndexEntry {
  mode: string;
  objectHash: string;
  stage: string;
  path: string;
}

function parseGitIndexEntries(stdout: string): GitIndexEntry[] {
  return stdout
    .split("\0")
    .filter((record) => record.length > 0)
    .map((record) => {
      const tabIndex = record.indexOf("\t");
      if (tabIndex < 0) {
        throw new Error("Failed to parse staged Git index entry.");
      }

      const [mode, objectHash, stage] = record.slice(0, tabIndex).trim().split(/\s+/);
      const path = normalizeGitPath(record.slice(tabIndex + 1));
      if (!mode || !objectHash || !stage || !path) {
        throw new Error("Failed to parse staged Git index entry.");
      }

      return { mode, objectHash, stage, path };
    });
}

export function createGitCliRepo(options?: { commandProvider?: GitCommandProvider }): GitCliRepo {
  const commandProvider = options?.commandProvider ?? createGitCommandProvider();
  const repositoryResolutionRequests = new Map<string, Promise<GitResolvedRepository>>();
  const workspaceRepositoryInfoRequests = new Map<string, Promise<GitWorkspaceRepositoryInfo>>();
  const statusRequests = new Map<string, Promise<GitStatusSnapshot>>();
  const collapsedUntrackedRepoRoots = new Set<string>();

  function executeGitStatus(resolution: GitResolvedRepository, untrackedMode: "all" | "normal") {
    return commandProvider.run({
      cwd: resolution.repoRoot,
      args: ["status", "--porcelain=v2", "--branch", `--untracked-files=${untrackedMode}`, "-z"],
      timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
      maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
    });
  }

  async function runGitStatus(resolution: GitResolvedRepository) {
    const useCollapsedUntracked = collapsedUntrackedRepoRoots.has(resolution.repoRoot);
    const result = await executeGitStatus(resolution, useCollapsedUntracked ? "normal" : "all");
    if (useCollapsedUntracked || !result.outputTruncated) {
      return result;
    }

    // 大仓库的逐文件未跟踪状态可能超过输出上限；直接放大上限会让后续行数统计
    // 并发读取上万个文件。首次超限后按 repoRoot 记住目录折叠模式，既保留可用的 Git
    // 摘要和变更入口，也避免每次自动刷新都重复执行一次必然失败的详细命令。
    collapsedUntrackedRepoRoots.add(resolution.repoRoot);
    log.warn(
      undefined,
      `git status detailed output exceeded limit; collapsing untracked directories repoRoot=${resolution.repoRoot}`,
    );
    return await executeGitStatus(resolution, "normal");
  }

  function reuseInFlightRequest<T>(
    requests: Map<string, Promise<T>>,
    key: string,
    factory: () => Promise<T>,
  ): Promise<T> {
    const existing = requests.get(key);
    if (existing) {
      return existing;
    }

    const request = factory();
    requests.set(key, request);
    const cleanup = () => {
      if (requests.get(key) === request) {
        requests.delete(key);
      }
    };
    void request.then(cleanup, cleanup);
    return request;
  }

  function invalidate(workspacePath: string): void {
    repositoryResolutionRequests.delete(workspacePath);
    workspaceRepositoryInfoRequests.delete(workspacePath);
    statusRequests.delete(workspacePath);
  }

  async function validateBranchName(
    resolution: GitResolvedRepository,
    branchName: string,
  ): Promise<GitBranchMutationIssue | null> {
    const result = await commandProvider.run({
      cwd: resolution.repoRoot,
      args: ["check-ref-format", "--branch", branchName],
      timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
    });
    if (result.timedOut || result.outputTruncated) {
      ensureGitCommandSucceeded("git check-ref-format --branch", result);
    }

    return result.exitCode === 0 ? null : toInvalidBranchNameIssue(result.stderr);
  }

  async function hasOperationInProgress(resolution: GitResolvedRepository): Promise<boolean> {
    // 进行中的 merge / rebase / cherry-pick 在不同 Git 版本上的报错并不完全稳定，
    // 这里先通过 git-dir 标记位做一次轻量探测，让上层能拿到更稳定的阻塞原因。
    const gitPathResult = await commandProvider.run({
      cwd: resolution.repoRoot,
      args: ["rev-parse", ...GIT_OPERATION_MARKERS.flatMap((marker) => ["--git-path", marker])],
      timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
    });
    ensureGitCommandSucceeded("git rev-parse --git-path", gitPathResult);

    const candidatePaths = gitPathResult.stdout
      .replace(/\r\n/g, "\n")
      .split("\n")
      .map((line) => line.trim())
      .filter((line) => line.length > 0)
      .map((line) => (isAbsolute(line) ? line : resolve(resolution.repoRoot, line)));

    const markerExists = await Promise.all(candidatePaths.map((path) => fileExists(path)));
    return markerExists.some(Boolean);
  }

  async function readOptionalGitConfig(
    resolution: GitResolvedRepository,
    key: string,
  ): Promise<string | null> {
    const result = await commandProvider.run({
      cwd: resolution.repoRoot,
      args: ["config", "--get", key],
      timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
    });
    if (result.timedOut || result.outputTruncated) {
      ensureGitCommandSucceeded(`git config --get ${key}`, result);
    }

    if (result.exitCode === 0) {
      const value = result.stdout.trim();
      return value.length > 0 ? value : null;
    }

    if (result.exitCode === 1) {
      return null;
    }

    ensureGitCommandSucceeded(`git config --get ${key}`, result);
    return null;
  }

  async function listRemotes(resolution: GitResolvedRepository): Promise<string[]> {
    const result = await commandProvider.run({
      cwd: resolution.repoRoot,
      args: ["remote"],
      timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
      maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
    });
    ensureGitCommandSucceeded("git remote", result);
    return parseRemoteList(result.stdout);
  }

  async function resolvePushRemote(status: GitStatusSnapshot): Promise<string> {
    const resolution = ensureRepositoryAvailable(status.resolution, "push changes");
    const branchName = status.summary.branchName?.trim() ?? "";
    if (branchName.length === 0) {
      throw new Error("Cannot resolve a Git push remote without a current branch.");
    }

    const branchRemote = await readOptionalGitConfig(resolution, `branch.${branchName}.remote`);
    if (branchRemote) {
      return branchRemote;
    }

    const pushDefaultRemote = await readOptionalGitConfig(resolution, "remote.pushDefault");
    if (pushDefaultRemote) {
      return pushDefaultRemote;
    }

    const remotes = await listRemotes(resolution);
    if (remotes.includes("origin")) {
      return "origin";
    }

    if (remotes.length === 1) {
      return remotes[0]!;
    }

    if (remotes.length === 0) {
      throw new Error("No Git remote is configured for the current repository.");
    }

    throw new Error(
      "Multiple Git remotes are configured. Configure branch.<name>.remote or remote.pushDefault first.",
    );
  }

  /**
   * 读取 HEAD 指向的提交。空仓库（unborn HEAD）上 `rev-parse HEAD` 会失败，
   * 这里把「还没有 HEAD」当成合法空值交给调用方判断，而不是抛出让用户看不懂的错误。
   */
  async function readVerifiedHeadOid(resolution: GitResolvedRepository): Promise<string | null> {
    const result = await commandProvider.run({
      cwd: resolution.repoRoot,
      args: ["rev-parse", "--verify", "--quiet", "HEAD"],
      timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
    });
    if (result.timedOut || result.outputTruncated || result.exitCode !== 0) {
      return null;
    }

    const oid = result.stdout.trim();
    return oid.length > 0 ? oid : null;
  }

  /**
   * `git commit` 超时不等于失败：命令可能在超时之后才真正落库。
   * Windows 上强杀并不一定可靠，helper / filter 进程可能拖住句柄，git 仍继续执行；
   * 此时若把超时直接报成失败，用户会重试并撞上真实仓库里残留的 `index.lock`。
   * 因此以 HEAD 是否前移作为「是否落库」的唯一事实来源：在有限窗口内轮询，
   * 一旦 HEAD 变化就视为本次提交成功；窗口结束仍无变化才抛原始超时错误。
   */
  async function ensureCommitCommandSucceeded(
    label: string,
    result: GitCommandExecutionResult,
    resolution: GitResolvedRepository,
    headBefore: string | null,
  ): Promise<void> {
    if (!result.timedOut) {
      ensureGitCommandSucceeded(label, result);
      return;
    }

    const pollWindowMs = 30_000;
    const pollIntervalMs = 1_000;
    const deadline = Date.now() + pollWindowMs;

    for (;;) {
      const headAfter = await readVerifiedHeadOid(resolution);
      // 旧 HEAD 为 null（unborn HEAD / 首次提交）时，能读到任意 oid 就说明提交已落库。
      if (headAfter !== null && headAfter !== headBefore) {
        const timeoutMs = result.timeoutMs ?? result.durationMs;
        const details = [`elapsed=${result.durationMs}ms`];
        if (result.timeoutElapsedMs !== undefined) {
          details.push(`killAt=${result.timeoutElapsedMs}ms`);
        }
        if (result.timeoutCloseDelayMs !== undefined) {
          details.push(`cleanup=${result.timeoutCloseDelayMs}ms`);
        }
        if (result.forceKillAttempted) {
          details.push("forceKill=true");
        }
        if (result.orphaned) {
          details.push("orphaned=true");
        }

        // 保留原始超时遥测，便于区分「超时后成功」与正常完成的提交。
        log.warn(
          undefined,
          `${label} timed out after ${timeoutMs}ms (${details.join(", ")}) but HEAD advanced before=${
            headBefore ?? "<none>"
          } after=${headAfter}; treating commit as succeeded`,
        );
        return;
      }

      if (Date.now() >= deadline) {
        break;
      }

      await sleep(pollIntervalMs);
    }

    ensureGitCommandSucceeded(label, result);
  }

  /** 拉取量只是展示信息：统计失败时返回 null，绝不能把已经成功的拉取报成失败。 */
  async function readPullCommitCount(
    resolution: GitResolvedRepository,
    baseOid: string,
    targetOid: string,
  ): Promise<number | null> {
    const result = await commandProvider.run({
      cwd: resolution.repoRoot,
      args: ["rev-list", "--count", `${baseOid}..${targetOid}`],
      timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
      maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
    });
    if (result.timedOut || result.outputTruncated || result.exitCode !== 0) {
      return null;
    }

    const commitCount = Number.parseInt(result.stdout.trim(), 10);
    return Number.isFinite(commitCount) ? commitCount : null;
  }

  async function readPullDiffTotals(
    resolution: GitResolvedRepository,
    baseOid: string,
    targetOid: string,
  ): Promise<GitPullDiffTotals | null> {
    const result = await commandProvider.run({
      cwd: resolution.repoRoot,
      args: ["diff", "--numstat", "-z", "--find-renames", baseOid, targetOid, "--"],
      timeoutMs: DEFAULT_GIT_DIFF_TIMEOUT_MS,
      maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
    });
    if (result.timedOut || result.outputTruncated || result.exitCode !== 0) {
      return null;
    }

    return aggregateGitPullDiffTotals(parseNumstat(result.stdout));
  }

  return {
    invalidate,

    async resolveRepository(workspacePath: string): Promise<GitResolvedRepository> {
      // 启动阶段 summary / changes / branch / identity 会并发读取同一个 workspace，
      // 这里复用进行中的仓库解析，避免一轮刷新里重复执行多次 `git rev-parse`。
      return await reuseInFlightRequest(repositoryResolutionRequests, workspacePath, async () => {
        const gitBinary = await commandProvider.resolveGitBinary();
        if (!gitBinary) {
          return {
            workspacePath,
            repoRoot: workspacePath,
            workspaceInRepoPath: ".",
            autoRefreshWatchPaths: [],
            isGitAvailable: false,
            isRepository: false,
          };
        }

        const result = await commandProvider.run({
          cwd: workspacePath,
          args: [
            "rev-parse",
            "--show-toplevel",
            "--show-prefix",
            "--absolute-git-dir",
            "--git-common-dir",
          ],
          timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
        });
        ensureGitGraphCommandBudget(result);
        if (result.exitCode !== 0) {
          // 测试/窗口切换时 workspace 目录可能在并发请求过程中被删除（例如临时目录清理）。
          // 之前这里会直接抛错，若调用方是 fire-and-forget 链路就会形成 unhandled rejection，
          // 进而把 Vitest 跑挂成超时。目录缺失不属于“Git 协议失败”，应按“当前非可用仓库”降级返回。
          if (isMissingWorkingDirectoryResult(result)) {
            return {
              workspacePath,
              repoRoot: workspacePath,
              workspaceInRepoPath: ".",
              autoRefreshWatchPaths: [],
              isGitAvailable: true,
              isRepository: false,
            };
          }

          if (isNotRepositoryResult(result)) {
            return {
              workspacePath,
              repoRoot: workspacePath,
              workspaceInRepoPath: ".",
              autoRefreshWatchPaths: [],
              isGitAvailable: true,
              isRepository: false,
            };
          }

          ensureGitCommandSucceeded("git rev-parse", result);
        }

        const lines = result.stdout.replace(/\r\n/g, "\n").split("\n");
        const repoRoot = lines[0]?.trim();
        if (!repoRoot) {
          throw new Error("Failed to resolve Git repository root");
        }

        return {
          workspacePath,
          repoRoot,
          workspaceInRepoPath: normalizeWorkspaceInRepoPath(lines[1] ?? ""),
          autoRefreshWatchPaths: buildAutoRefreshWatchPaths({
            workspacePath,
            absoluteGitDir: lines[2]?.trim() ?? "",
            gitCommonDir: lines[3]?.trim() ?? "",
          }),
          isGitAvailable: true,
          isRepository: true,
        };
      });
    },

    async getWorkspaceRepositoryInfo(workspacePath: string): Promise<GitWorkspaceRepositoryInfo> {
      return await reuseInFlightRequest(
        workspaceRepositoryInfoRequests,
        workspacePath,
        async () => {
          const resolution = await this.resolveRepository(workspacePath);
          if (!resolution.isGitAvailable || !resolution.isRepository) {
            return {
              workspacePath,
              kind: "not-repository",
              isGitAvailable: resolution.isGitAvailable,
            };
          }

          const gitEntryPath = resolve(resolution.repoRoot, ".git");
          try {
            const gitEntryStat = await stat(gitEntryPath);
            if (gitEntryStat.isDirectory()) {
              return {
                workspacePath,
                kind: "main-tree",
                isGitAvailable: true,
              };
            }

            if (gitEntryStat.isFile()) {
              const gitEntryContent = await readFile(gitEntryPath, "utf-8");
              const firstLine = gitEntryContent.replace(/\r\n/g, "\n").split("\n")[0]?.trim() ?? "";
              const gitDirPrefix = "gitdir:";
              if (firstLine.startsWith(gitDirPrefix)) {
                const rawGitDir = firstLine.slice(gitDirPrefix.length).trim();
                const resolvedGitDir = rawGitDir
                  ? isAbsolute(rawGitDir)
                    ? rawGitDir
                    : resolve(resolution.repoRoot, rawGitDir)
                  : "";
                const normalizedGitDir = resolvedGitDir ? resolvedGitDir.replace(/\\/g, "/") : "";

                // 关键业务逻辑：linked worktree 的 `.git` 文件会指向
                // `<main-tree>/.git/worktrees/<name>`；这里只要命中这个结构就判为 worktree。
                // 其它 `.git` 文件形态（如 submodule / separate-git-dir）一律按 main-tree 放行，
                // 因为迁移过滤不是强依赖，宁可少过滤也不要误杀正常记录。
                if (normalizedGitDir.includes("/.git/worktrees/")) {
                  return {
                    workspacePath,
                    kind: "linked-worktree",
                    isGitAvailable: true,
                  };
                }
              }
            }
          } catch {
            // 这里的 worktree 识别只用于迁移候选过滤，不是 Git 主功能的强一致前置。
            // 因此遇到 `.git` 缺失、权限异常或非常规布局时，选择 fail-open 当成 main-tree，
            // 避免把本来可迁移的记录误过滤掉。
          }

          return {
            workspacePath,
            kind: "main-tree",
            isGitAvailable: true,
          };
        },
      );
    },

    async getStatus(workspacePath: string): Promise<GitStatusSnapshot> {
      // staged / unstaged / summary / branch 比较都依赖同一份状态快照，
      // 并发复用可以把一次渲染里的重复 `status + diff --numstat` 合并成一轮 Git CLI 调用。
      return await reuseInFlightRequest(statusRequests, workspacePath, async () => {
        const resolution = await this.resolveRepository(workspacePath);
        if (!resolution.isGitAvailable || !resolution.isRepository) {
          return {
            resolution,
            summary: createEmptySummary(resolution),
            entries: [],
            stagedStats: new Map(),
            unstagedStats: new Map(),
            untrackedStats: new Map(),
            conflictedStats: new Map(),
          };
        }

        const [statusResult, stagedStatsResult, unstagedStatsResult] = await Promise.all([
          // 默认保留逐文件未跟踪状态；只有确认当前 repoRoot 超限后，runGitStatus 才降级为目录折叠。
          runGitStatus(resolution),
          commandProvider.run({
            cwd: resolution.repoRoot,
            args: ["diff", "--cached", "--numstat", "-z", "--find-renames", "--"],
            timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
            maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
          }),
          commandProvider.run({
            cwd: resolution.repoRoot,
            args: ["diff", "--numstat", "-z", "--find-renames", "--"],
            timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
            maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
          }),
        ]);

        ensureGitCommandSucceeded("git status", statusResult);
        ensureGitCommandSucceeded("git diff --cached --numstat", stagedStatsResult);
        ensureGitCommandSucceeded("git diff --numstat", unstagedStatsResult);

        const parsedStatus = parseStatusPorcelain(statusResult.stdout);
        const untrackedStats = await buildUntrackedStats(resolution.repoRoot, parsedStatus.entries);
        const conflictedStats = await readConflictedStats(
          commandProvider,
          resolution.repoRoot,
          parsedStatus.entries,
        );

        return {
          resolution,
          summary: {
            workspacePath: resolution.workspacePath,
            repoRoot: resolution.repoRoot,
            workspaceInRepoPath: resolution.workspaceInRepoPath,
            autoRefreshWatchPaths: resolution.autoRefreshWatchPaths,
            branchName: parsedStatus.branchName,
            trackingBranchName: parsedStatus.trackingBranchName,
            headRefType: parsedStatus.headRefType,
            ahead: parsedStatus.ahead,
            behind: parsedStatus.behind,
            isDirty: parsedStatus.entries.length > 0,
            isGitAvailable: true,
            isRepository: true,
          },
          entries: parsedStatus.entries,
          stagedStats: parseNumstat(stagedStatsResult.stdout),
          unstagedStats: parseNumstat(unstagedStatsResult.stdout),
          untrackedStats,
          conflictedStats,
        };
      });
    },

    async getIgnoredPaths(workspacePath: string, paths: string[]): Promise<string[]> {
      if (paths.length === 0) {
        return [];
      }

      const resolution = await this.resolveRepository(workspacePath);
      if (!resolution.isGitAvailable || !resolution.isRepository) {
        return [];
      }

      const inputPairs = await Promise.all(
        paths.map(async (path) => {
          try {
            return {
              absolutePath: isAbsolute(path)
                ? path
                : resolve(resolution.workspacePath, path.split("/").join(sep)),
              repoRelativePath: await normalizeInputPath(resolution, path),
            };
          } catch {
            return null;
          }
        }),
      );
      const validInputPairs = inputPairs.filter(
        (pair): pair is { absolutePath: string; repoRelativePath: string } => Boolean(pair),
      );
      if (validInputPairs.length === 0) {
        return [];
      }

      const ignoredRepoRelativePaths = new Set<string>();
      for (const batch of splitGitPathBatches(
        ["check-ignore", "--"],
        validInputPairs.map((pair) => pair.repoRelativePath),
      )) {
        const ignoredResult = await commandProvider.run({
          cwd: resolution.repoRoot,
          args: ["check-ignore", "--", ...batch],
          timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
          maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
        });

        if (ignoredResult.exitCode === 1) {
          if (ignoredResult.timedOut || ignoredResult.outputTruncated) {
            ensureGitCommandSucceeded("git check-ignore", ignoredResult);
          }
          continue;
        }

        ensureGitCommandSucceeded("git check-ignore", ignoredResult);

        // 修复：`git check-ignore -z` 只能和 `--stdin` 一起使用；这里通过 argv 传路径，
        // 所以必须解析普通换行输出，否则命令会直接失败，文件树永远拿不到 ignored 状态。
        for (const path of ignoredResult.stdout.split(/\r?\n/).filter(Boolean)) {
          ignoredRepoRelativePaths.add(path.replace(/\\/g, "/"));
        }
      }

      return validInputPairs
        .filter((pair) => ignoredRepoRelativePaths.has(pair.repoRelativePath))
        .map((pair) => pair.absolutePath);
    },

    async listLocalBranches(workspacePath: string): Promise<GitLocalBranchListResult> {
      const status = await this.getStatus(workspacePath);
      if (!status.resolution.isGitAvailable || !status.resolution.isRepository) {
        return {
          headRefType: status.summary.headRefType,
          currentBranchName: status.summary.branchName,
          branches: [],
        };
      }

      const result = await commandProvider.run({
        cwd: status.resolution.repoRoot,
        args: [
          "for-each-ref",
          "refs/heads",
          "--format=%(refname:short)%00%(upstream:short)%00%(objectname)%00%(committerdate:unix)",
        ],
        timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
        maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
      });
      ensureGitCommandSucceeded("git for-each-ref refs/heads", result);

      return {
        headRefType: status.summary.headRefType,
        currentBranchName: status.summary.branchName,
        branches: parseBranchRefRecords(
          result.stdout,
          status.summary.headRefType === "branch" ? status.summary.branchName : null,
        ),
      };
    },

    async getCommitGraph(
      workspacePath: string,
      maxCount?: number,
      skip?: number,
      queryOptions?: Pick<GitCommitGraphRequest, "workspaceIdentity" | "filters" | "cursor">,
    ): Promise<GitCommitGraphSnapshot> {
      const request = validateGitGraphQuery({ workspacePath, maxCount, skip, ...queryOptions });
      const startedAt = Date.now();
      const resolution = await this.resolveRepository(request.workspacePath);
      if (!resolution.isGitAvailable || !resolution.isRepository) {
        return { resolution, commits: [], hasMore: false };
      }
      return {
        resolution,
        ...(await queryGitCommitGraph(commandProvider, resolution.repoRoot, request, startedAt)),
      };
    },

    async getCommitGraphFilterOptions(
      params: GitCommitGraphFilterOptionsRequest,
    ): Promise<GitCommitGraphFilterOptions> {
      const request = validateGitGraphOptionsRequest(params);
      const startedAt = Date.now();
      const resolution = await this.resolveRepository(request.workspacePath);
      if (!resolution.isGitAvailable || !resolution.isRepository)
        return { branches: [], authors: [] };
      return await queryGitCommitGraphFilterOptions(
        commandProvider,
        resolution.repoRoot,
        startedAt,
      );
    },

    async switchBranch(
      workspacePath: string,
      targetBranchName: string,
    ): Promise<GitBranchMutationResult> {
      const status = await this.getStatus(workspacePath);
      const resolution = ensureRepositoryAvailable(status.resolution, "switch branches");
      const normalizedBranchName = targetBranchName.trim();
      if (normalizedBranchName.length === 0) {
        return toBranchMutationFailure({
          action: "switch",
          branchName: null,
          summary: status.summary,
          issues: [toInvalidBranchNameIssue()],
        });
      }

      if (
        status.summary.headRefType === "branch" &&
        status.summary.branchName === normalizedBranchName
      ) {
        return toBranchMutationSuccess({
          action: "switch",
          branchName: normalizedBranchName,
          didChange: false,
          created: false,
          summary: status.summary,
        });
      }

      // 这里优先返回当前仓库已知的阻塞状态，避免 UI 只能看到一条模糊的 Git 原生错误。
      if (status.entries.some((entry) => entry.isConflicted)) {
        return toBranchMutationFailure({
          action: "switch",
          branchName: normalizedBranchName,
          summary: status.summary,
          issues: [
            {
              code: "conflicts-present",
              message: "Repository still has unresolved conflicts.",
            },
          ],
        });
      }

      if (await hasOperationInProgress(resolution)) {
        return toBranchMutationFailure({
          action: "switch",
          branchName: normalizedBranchName,
          summary: status.summary,
          issues: [
            {
              code: "operation-in-progress",
              message: "Another Git operation is still in progress.",
            },
          ],
        });
      }

      const invalidBranchIssue = await validateBranchName(resolution, normalizedBranchName);
      if (invalidBranchIssue) {
        return toBranchMutationFailure({
          action: "switch",
          branchName: normalizedBranchName,
          summary: status.summary,
          issues: [invalidBranchIssue],
        });
      }

      const result = await commandProvider.run({
        cwd: resolution.repoRoot,
        args: ["switch", "--no-guess", normalizedBranchName],
        timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
        maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
      });
      if (result.exitCode !== 0) {
        return toBranchMutationFailure({
          action: "switch",
          branchName: normalizedBranchName,
          summary: status.summary,
          issues: parseGitBranchMutationIssues(result),
        });
      }

      invalidate(workspacePath);
      const nextStatus = await this.getStatus(workspacePath);
      return toBranchMutationSuccess({
        action: "switch",
        branchName: normalizedBranchName,
        didChange: true,
        created: false,
        summary: nextStatus.summary,
      });
    },

    async createBranchAndSwitch(
      workspacePath: string,
      branchName: string,
      startPoint?: string,
    ): Promise<GitBranchMutationResult> {
      const status = await this.getStatus(workspacePath);
      const resolution = ensureRepositoryAvailable(status.resolution, "create and switch branches");
      const normalizedBranchName = branchName.trim();
      if (normalizedBranchName.length === 0) {
        return toBranchMutationFailure({
          action: "create-and-switch",
          branchName: null,
          summary: status.summary,
          issues: [toInvalidBranchNameIssue()],
        });
      }

      if (status.entries.some((entry) => entry.isConflicted)) {
        return toBranchMutationFailure({
          action: "create-and-switch",
          branchName: normalizedBranchName,
          summary: status.summary,
          issues: [
            {
              code: "conflicts-present",
              message: "Repository still has unresolved conflicts.",
            },
          ],
        });
      }

      if (await hasOperationInProgress(resolution)) {
        return toBranchMutationFailure({
          action: "create-and-switch",
          branchName: normalizedBranchName,
          summary: status.summary,
          issues: [
            {
              code: "operation-in-progress",
              message: "Another Git operation is still in progress.",
            },
          ],
        });
      }

      const invalidBranchIssue = await validateBranchName(resolution, normalizedBranchName);
      if (invalidBranchIssue) {
        return toBranchMutationFailure({
          action: "create-and-switch",
          branchName: normalizedBranchName,
          summary: status.summary,
          issues: [invalidBranchIssue],
        });
      }

      const normalizedStartPoint = startPoint?.trim();
      // startPoint 可能来自外部输入；如果值本身以 `-` 开头，
      // Git 会把它继续当成 switch 的选项解析，而不是起始引用。
      // 这里显式插入 `--` 终止选项解析，确保后面的值始终按位置参数处理。
      const result = await commandProvider.run({
        cwd: resolution.repoRoot,
        args: normalizedStartPoint
          ? ["switch", "--no-guess", "-c", normalizedBranchName, "--", normalizedStartPoint]
          : ["switch", "--no-guess", "-c", normalizedBranchName],
        timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
        maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
      });
      if (result.exitCode !== 0) {
        return toBranchMutationFailure({
          action: "create-and-switch",
          branchName: normalizedBranchName,
          summary: status.summary,
          issues: parseGitBranchMutationIssues(result),
        });
      }

      invalidate(workspacePath);
      const nextStatus = await this.getStatus(workspacePath);
      return toBranchMutationSuccess({
        action: "create-and-switch",
        branchName: normalizedBranchName,
        didChange: true,
        created: true,
        summary: nextStatus.summary,
      });
    },

    async getDiff(params: GitDiffQuery): Promise<GitDiffResult> {
      const resolution = await this.resolveRepository(params.workspacePath);
      const absolutePath = isAbsolute(params.path)
        ? params.path
        : resolve(params.workspacePath, params.path.split("/").join(sep));
      if (!resolution.isGitAvailable) {
        return toUnavailableDiff(
          absolutePath,
          "Git binary is not available in the current environment.",
        );
      }

      if (!resolution.isRepository) {
        return toUnavailableDiff(absolutePath, "Workspace is not inside a Git repository.");
      }

      const repoRelativePath = await normalizeInputPath(resolution, params.path);
      if (params.sourceId === "branch") {
        const status = await this.getStatus(params.workspacePath);
        const trackingBranchName = status.summary.trackingBranchName;
        if (!trackingBranchName) {
          return toUnavailableDiff(
            absolutePath,
            "Current branch does not have an upstream branch.",
          );
        }

        const branchDiffResult = await commandProvider.run({
          cwd: resolution.repoRoot,
          args: [
            "diff",
            "--no-ext-diff",
            "--no-color",
            "--binary",
            "--find-renames",
            `${trackingBranchName}...HEAD`,
            "--",
            repoRelativePath,
          ],
          timeoutMs: DEFAULT_GIT_DIFF_TIMEOUT_MS,
          maxOutputBytes: DEFAULT_GIT_DIFF_BYTES,
        });
        const parsedBranchDiff = toDiffResult(absolutePath, branchDiffResult, {
          emptySummary: "No branch comparison diff is available for this file.",
        });
        return withDiffContents(
          parsedBranchDiff,
          await readBranchDiffContents({
            commandProvider,
            repoRoot: resolution.repoRoot,
            repoRelativePath,
            trackingBranchName,
          }),
        );
      }

      const staged = params.staged ?? params.sourceId === "staged";
      const diffResult = await commandProvider.run({
        cwd: resolution.repoRoot,
        args: staged
          ? ["diff", "--cached", "--no-ext-diff", "--no-color", "--binary", "--", repoRelativePath]
          : ["diff", "--no-ext-diff", "--no-color", "--binary", "--", repoRelativePath],
        timeoutMs: DEFAULT_GIT_DIFF_TIMEOUT_MS,
        maxOutputBytes: DEFAULT_GIT_DIFF_BYTES,
      });
      const parsedDiff = toDiffResult(absolutePath, diffResult, {
        emptySummary: "No Git diff is available for this file.",
      });
      if (parsedDiff.availability !== "unavailable" || staged) {
        const contents = staged
          ? await readStagedDiffContents({
              commandProvider,
              repoRoot: resolution.repoRoot,
              repoRelativePath,
            })
          : await readUnstagedDiffContents({
              absolutePath,
              commandProvider,
              repoRoot: resolution.repoRoot,
              repoRelativePath,
            });
        return withDiffContents(parsedDiff, contents);
      }

      // 未跟踪文件不会出现在 `git diff` 里，所以这里先生成一份稳定的单文件 patch。
      // 如果文件无法按文本预览，再退回 `--no-index`，继续兼容二进制等特殊场景。
      if (!(await fileExists(absolutePath))) {
        return parsedDiff;
      }

      const normalizedUntrackedDiff = await buildUntrackedTextDiffResult(
        absolutePath,
        repoRelativePath,
        DEFAULT_GIT_DIFF_BYTES,
      );
      if (normalizedUntrackedDiff) {
        return normalizedUntrackedDiff;
      }

      const noIndexDiffResult = await commandProvider.run({
        cwd: resolution.repoRoot,
        args: [
          "diff",
          "--no-index",
          "--no-ext-diff",
          "--no-color",
          "--binary",
          getGitNullDevicePath(),
          absolutePath,
        ],
        timeoutMs: DEFAULT_GIT_DIFF_TIMEOUT_MS,
        maxOutputBytes: DEFAULT_GIT_DIFF_BYTES,
      });
      return toDiffResult(absolutePath, noIndexDiffResult, {
        allowedExitCodes: [0, 1],
        emptySummary: "No previewable diff is available for this file.",
      });
    },

    async getBranchComparison(workspacePath: string): Promise<GitBranchComparisonSnapshot> {
      const status = await this.getStatus(workspacePath);
      if (
        !status.resolution.isGitAvailable ||
        !status.resolution.isRepository ||
        !status.summary.trackingBranchName
      ) {
        return {
          resolution: status.resolution,
          baseRef: status.summary.trackingBranchName,
          headRef: status.summary.branchName ?? "HEAD",
          comparisonLabel: null,
          changes: [],
        };
      }

      // 固定共同基点，避免一次查询中上游引用移动导致列表与补充路径使用不同版本；
      // 同时直接比较工作目录，使未提交修改也进入未推送改动统计。
      const baseRef = await resolveBranchComparisonBase(
        commandProvider,
        status.resolution.repoRoot,
        status.summary.trackingBranchName,
      );
      // workspace 是仓库子目录时把范围交给 Git，输出预算只花在当前 workspace。
      const result = await commandProvider.run({
        cwd: status.resolution.repoRoot,
        args: [
          "diff",
          "--numstat",
          "-z",
          "--find-renames",
          baseRef,
          "--",
          ...toWorkspacePathspec(status.resolution.workspaceInRepoPath),
        ],
        timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
        maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
      });
      // 分支落后上游很多时 numstat 会超过输出上限：保留已读到的完整记录并截断，
      // 不再把整个分支对比面板报成失败；超时仍按失败处理。
      const truncated = result.outputTruncated && !result.timedOut;
      if (!truncated) {
        ensureGitCommandSucceeded("git diff --numstat merge-base", result);
      }
      const stats = parseNumstat(truncated ? dropIncompleteNumstatRecord(result.stdout) : result.stdout);
      for (const [path, stat] of status.untrackedStats) {
        if (
          !stats.has(path) &&
          isPathInWorkspaceScope(path, status.resolution.workspaceInRepoPath)
        ) {
          stats.set(path, { added: stat.added, removed: stat.removed, kind: "added" });
        }
      }

      const changes = Array.from(stats.entries()).map(
        ([path, stat]): GitBranchComparisonChange => ({
          path,
          originalPath: stat.originalPath ?? null,
          kind: inferKindFromNumstat(stat),
          added: stat.added,
          removed: stat.removed,
        }),
      );

      return {
        resolution: status.resolution,
        baseRef: status.summary.trackingBranchName,
        headRef: status.summary.branchName ?? "HEAD",
        comparisonLabel: status.summary.branchName
          ? `${status.summary.branchName} -> ${status.summary.trackingBranchName}`
          : `HEAD -> ${status.summary.trackingBranchName}`,
        changes,
      };
    },

    async stage(workspacePath: string, paths: string[]): Promise<void> {
      const resolution = ensureRepositoryAvailable(
        await this.resolveRepository(workspacePath),
        "stage paths",
      );
      const repoPaths = Array.from(
        new Set(await Promise.all(paths.map((path) => normalizeInputPath(resolution, path)))),
      );
      if (repoPaths.length === 0) {
        return;
      }

      const result = await runGitCommandWithPathspecs(commandProvider, {
        cwd: resolution.repoRoot,
        baseArgs: ["add"],
        paths: repoPaths,
        timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
      });
      ensureGitCommandSucceeded("git add", result);
      invalidate(workspacePath);
    },

    async unstage(workspacePath: string, paths: string[]): Promise<void> {
      const resolution = ensureRepositoryAvailable(
        await this.resolveRepository(workspacePath),
        "unstage paths",
      );
      const repoPaths = Array.from(
        new Set(await Promise.all(paths.map((path) => normalizeInputPath(resolution, path)))),
      );
      if (repoPaths.length === 0) {
        return;
      }

      const result = await runGitCommandWithPathspecs(commandProvider, {
        cwd: resolution.repoRoot,
        baseArgs: ["restore", "--staged"],
        paths: repoPaths,
        timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
      });
      ensureGitCommandSucceeded("git restore --staged", result);
      invalidate(workspacePath);
    },

    async discard(workspacePath: string, paths: string[], staged: boolean): Promise<void> {
      const resolution = ensureRepositoryAvailable(
        await this.resolveRepository(workspacePath),
        "discard paths",
      );
      const repoPaths = Array.from(
        new Set(await Promise.all(paths.map((path) => normalizeInputPath(resolution, path)))),
      );
      if (repoPaths.length === 0) {
        return;
      }

      const result = await runGitCommandWithPathspecs(commandProvider, {
        cwd: resolution.repoRoot,
        baseArgs: staged
          ? ["restore", "--source=HEAD", "--staged", "--worktree"]
          : ["restore", "--worktree"],
        paths: repoPaths,
        timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
      });
      ensureGitCommandSucceeded("git restore", result);
      invalidate(workspacePath);
    },

    async commit(
      workspacePath: string,
      message: string,
      paths?: string[],
      options?: { stagedOnly?: boolean },
    ): Promise<{ commitHash: string }> {
      const resolution = ensureRepositoryAvailable(
        await this.resolveRepository(workspacePath),
        "commit changes",
      );
      const trimmedMessage = message.trim();
      if (trimmedMessage.length === 0) {
        throw new Error("Commit message cannot be empty");
      }
      const repoPaths =
        paths && paths.length > 0
          ? Array.from(
              new Set(await Promise.all(paths.map((path) => normalizeInputPath(resolution, path)))),
            )
          : [];

      if (options?.stagedOnly && repoPaths.length > 0) {
        const scopedEntries: GitStatusEntry[] = [];
        for (const batch of splitGitPathBatches(
          ["status", "--porcelain=v2", "-z", "--"],
          repoPaths,
        )) {
          const scopedStatusResult = await commandProvider.run({
            cwd: resolution.repoRoot,
            args: ["status", "--porcelain=v2", "-z", "--", ...batch],
            timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
            maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
          });
          ensureGitCommandSucceeded("git status selected paths", scopedStatusResult);
          scopedEntries.push(...parseStatusPorcelain(scopedStatusResult.stdout).entries);
        }

        const cleanupRepoPaths = Array.from(
          new Set([
            ...repoPaths,
            ...scopedEntries
              .filter((entry) => repoPaths.includes(entry.path))
              .map((entry) => entry.originalPath)
              .filter((path): path is string => Boolean(path)),
          ]),
        );
        const stagedEntries: GitIndexEntry[] = [];
        let stagedEntriesOutput = "";
        for (const batch of splitGitPathBatches(["ls-files", "--stage", "-z", "--"], repoPaths)) {
          const stagedEntriesResult = await commandProvider.run({
            cwd: resolution.repoRoot,
            args: ["ls-files", "--stage", "-z", "--", ...batch],
            timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
            maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
          });
          ensureGitCommandSucceeded("git ls-files selected staged entries", stagedEntriesResult);
          stagedEntriesOutput += stagedEntriesResult.stdout;
          stagedEntries.push(...parseGitIndexEntries(stagedEntriesResult.stdout));
        }
        if (stagedEntries.some((entry) => entry.stage !== "0")) {
          throw new Error("Cannot commit selected staged paths while index conflicts exist.");
        }

        const headResult = await commandProvider.run({
          cwd: resolution.repoRoot,
          args: ["rev-parse", "--verify", "HEAD"],
          timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
        });
        const parentHash = headResult.exitCode === 0 ? headResult.stdout.trim() : null;
        const tempIndexDir = await mkdtemp(join(tmpdir(), "zcode-git-index-"));
        const tempIndexPath = join(tempIndexDir, "index");
        const tempIndexEnv = { GIT_INDEX_FILE: tempIndexPath };

        try {
          const readTreeResult = await commandProvider.run({
            cwd: resolution.repoRoot,
            args: parentHash ? ["read-tree", parentHash] : ["read-tree", "--empty"],
            env: tempIndexEnv,
            timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
          });
          ensureGitCommandSucceeded("git read-tree selected commit base", readTreeResult);

          if (cleanupRepoPaths.length > 0) {
            for (const batch of splitGitPathBatches(
              ["update-index", "--force-remove", "--"],
              cleanupRepoPaths,
            )) {
              const removeResult = await commandProvider.run({
                cwd: resolution.repoRoot,
                args: ["update-index", "--force-remove", "--", ...batch],
                env: tempIndexEnv,
                timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
              });
              ensureGitCommandSucceeded("git update-index remove selected paths", removeResult);
            }
          }

          if (stagedEntries.length > 0) {
            // 一次把选中的索引条目灌入临时 index；逐条 spawn 在大量文件时会拖慢到几十秒。
            const addResult = await commandProvider.run({
              cwd: resolution.repoRoot,
              args: ["update-index", "-z", "--index-info"],
              env: tempIndexEnv,
              stdin: stagedEntriesOutput,
              timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
            });
            ensureGitCommandSucceeded("git update-index add selected paths", addResult);
          }

          const scopedCommitResult = await commandProvider.run({
            cwd: resolution.repoRoot,
            args: ["commit", "-m", trimmedMessage],
            env: tempIndexEnv,
            // 提交是显式用户动作，可能被 hook / 杀软 / 大仓库对象写入拖长；
            // 沿用通用 15s 会把仍在正常执行的提交误判为失败并留下 index.lock。
            timeoutMs: DEFAULT_GIT_COMMIT_TIMEOUT_MS,
            maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
          });
          await ensureCommitCommandSucceeded(
            "git commit selected staged paths",
            scopedCommitResult,
            resolution,
            parentHash,
          );

          const hashResult = await commandProvider.run({
            cwd: resolution.repoRoot,
            args: ["rev-parse", "HEAD"],
            timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
          });
          ensureGitCommandSucceeded("git rev-parse selected commit HEAD", hashResult);
          const commitHash = hashResult.stdout.trim();

          // 提交当前会话文件时不能把真实 index 整体替换成临时 index。
          // 这里只把已提交的路径同步到新 HEAD，保留其它已暂存文件继续等待用户手动提交。
          const resetSelectedResult = await runGitCommandWithPathspecs(commandProvider, {
            cwd: resolution.repoRoot,
            baseArgs: ["reset", "--quiet", "HEAD"],
            paths: cleanupRepoPaths,
            timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
          });
          ensureGitCommandSucceeded("git reset selected committed paths", resetSelectedResult);
          invalidate(workspacePath);
          return { commitHash };
        } finally {
          await removeTempIndexDir(tempIndexDir);
        }
      }

      const headBefore = await readVerifiedHeadOid(resolution);
      // 提交是显式用户动作，可能被 hook / 杀软 / 大仓库对象写入拖长；
      // 沿用通用 15s 会把仍在正常执行的提交误判为失败并留下 index.lock。
      const commitResult =
        repoPaths.length > 0
          ? await runGitCommandWithPathspecs(commandProvider, {
              cwd: resolution.repoRoot,
              baseArgs: ["commit", "-m", trimmedMessage],
              paths: repoPaths,
              timeoutMs: DEFAULT_GIT_COMMIT_TIMEOUT_MS,
              maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
            })
          : await commandProvider.run({
              cwd: resolution.repoRoot,
              args: ["commit", "-m", trimmedMessage],
              timeoutMs: DEFAULT_GIT_COMMIT_TIMEOUT_MS,
              maxOutputBytes: DEFAULT_GIT_OUTPUT_BYTES,
            });
      await ensureCommitCommandSucceeded("git commit", commitResult, resolution, headBefore);
      invalidate(workspacePath);

      const hashResult = await commandProvider.run({
        cwd: resolution.repoRoot,
        args: ["rev-parse", "HEAD"],
        timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
      });
      ensureGitCommandSucceeded("git rev-parse HEAD", hashResult);
      return { commitHash: hashResult.stdout.trim() };
    },

    async push(workspacePath: string): Promise<GitPushResult> {
      const status = await this.getStatus(workspacePath);
      const resolution = ensureRepositoryAvailable(status.resolution, "push changes");
      const branchName = status.summary.branchName?.trim() ?? "";
      if (status.summary.headRefType !== "branch" || branchName.length === 0) {
        throw new Error("Cannot push while HEAD is detached.");
      }

      const hasTrackingBranch = Boolean(status.summary.trackingBranchName);
      const remoteName = hasTrackingBranch
        ? parseTrackingRemoteName(status.summary.trackingBranchName)
        : await resolvePushRemote(status);
      const pushResult = await commandProvider.run({
        cwd: resolution.repoRoot,
        args: hasTrackingBranch
          ? ["push"]
          : ["push", "--set-upstream", remoteName ?? "origin", branchName],
        // 关键业务逻辑：push 是显式用户动作，而且可能被 pre-push hook 拉长。
        // 这里单独使用更长超时，避免测试/校验脚本尚未跑完就被前端误判成 push 失败。
        timeoutMs: DEFAULT_GIT_PUSH_TIMEOUT_MS,
        // 关键业务逻辑：pre-push hook 可能输出完整测试日志。
        // 这里单独放宽输出上限，避免在 push 真正完成前因为 hook 输出过多被截断。
        maxOutputBytes: DEFAULT_GIT_PUSH_OUTPUT_BYTES,
      });
      ensureGitCommandSucceeded("git push", pushResult);
      invalidate(workspacePath);

      const nextStatus = await this.getStatus(workspacePath);
      return {
        branchName,
        trackingBranchName: nextStatus.summary.trackingBranchName,
        remoteName: remoteName ?? parseTrackingRemoteName(nextStatus.summary.trackingBranchName),
        setUpstream: !hasTrackingBranch,
        summary: nextStatus.summary,
      };
    },

    async pull(workspacePath: string): Promise<GitPullResult> {
      const status = await this.getStatus(workspacePath);
      const resolution = ensureRepositoryAvailable(status.resolution, "pull changes");
      const branchName = status.summary.branchName?.trim() ?? "";
      if (status.summary.headRefType !== "branch" || branchName.length === 0) {
        throw createGitPullError("detached-head", GIT_PULL_ISSUE_MESSAGES["detached-head"]);
      }

      // 没有上游分支时无法确定拉取目标。先分清「没有 remote」和「没有 upstream」：
      // 前者要先补 remote，后者先推一次建立跟踪关系，处理动作不同。
      if (!status.summary.trackingBranchName) {
        const remotes = await listRemotes(resolution);
        if (remotes.length === 0) {
          throw createGitPullError("no-remote", GIT_PULL_ISSUE_MESSAGES["no-remote"]);
        }

        throw createGitPullError("no-upstream", GIT_PULL_ISSUE_MESSAGES["no-upstream"]);
      }

      // 是否拉到了东西，以 HEAD 是否变化为准。远程跟踪引用不可靠：
      // 若此前已经 fetch 过，引用不会移动，但 pull 仍会快进 HEAD。
      const headBefore = await readVerifiedHeadOid(resolution);
      const pullResult = await commandProvider.run({
        cwd: resolution.repoRoot,
        // `--no-edit` 只避免 merge 提交信息拉起编辑器把命令挂死；
        // 是否 merge / rebase / 仅快进仍由仓库自身的 pull.rebase / pull.ff 决定。
        args: ["pull", "--no-edit"],
        timeoutMs: DEFAULT_GIT_PULL_TIMEOUT_MS,
        maxOutputBytes: DEFAULT_GIT_PULL_OUTPUT_BYTES,
        // 本进程 stdio 没有 tty：明确关掉 Git 自带的交互式账号提示，
        // 让认证失败变成可分类的快速失败，而不是等到超时。
        env: { GIT_TERMINAL_PROMPT: "0" },
      });

      if (pullResult.timedOut) {
        invalidate(workspacePath);
        throw createGitPullError(
          "timeout",
          `${GIT_PULL_ISSUE_MESSAGES.timeout} (elapsed=${
            pullResult.timeoutMs ?? pullResult.durationMs
          }ms)`,
        );
      }

      if (pullResult.outputTruncated) {
        invalidate(workspacePath);
        throw createGitPullError("unknown", "git pull output exceeded limit");
      }

      if (pullResult.exitCode !== 0) {
        // 失败会留下冲突标记 / 未完成的 merge，必须让上层重新读取状态，
        // 否则用户看到的是过期的干净工作区。
        invalidate(workspacePath);
        const failure = classifyGitPullFailure(pullResult);
        throw createGitPullError(failure.code, formatGitPullErrorMessage(failure));
      }

      invalidate(workspacePath);
      const nextStatus = await this.getStatus(workspacePath);
      const headAfter = await readVerifiedHeadOid(resolution);
      const updated = isGitPullUpdated(headBefore, headAfter);
      // 拉取量要两侧 oid 都在才能算。任一侧读不到就当「有更新、数量未知」——
      // 给 0 会被弹窗渲染成「0 个提交」，把"不知道"说成"没有"。
      const measured =
        updated && headBefore !== null && headAfter !== null
          ? {
              commitCount: await readPullCommitCount(resolution, headBefore, headAfter),
              diffTotals: await readPullDiffTotals(resolution, headBefore, headAfter),
            }
          : null;

      return {
        branchName,
        trackingBranchName: nextStatus.summary.trackingBranchName,
        remoteName: parseTrackingRemoteName(nextStatus.summary.trackingBranchName),
        updated,
        // 未更新时统一给 0，让 UI 明确报「已是最新」；更新时取不到就置 null，不展示该项。
        commitCount: updated ? (measured?.commitCount ?? null) : 0,
        fileCount: updated ? (measured?.diffTotals?.fileCount ?? null) : 0,
        added: updated ? (measured?.diffTotals?.added ?? null) : 0,
        removed: updated ? (measured?.diffTotals?.removed ?? null) : 0,
        summary: nextStatus.summary,
      };
    },

    async getIdentity(workspacePath: string): Promise<GitIdentity> {
      const resolution = await this.resolveRepository(workspacePath);
      if (!resolution.isGitAvailable || !resolution.isRepository) {
        return {
          userName: null,
          userEmail: null,
          nameSource: null,
          emailSource: null,
          scopeLabel: null,
        };
      }

      const [nameResult, emailResult] = await Promise.all([
        commandProvider.run({
          cwd: resolution.repoRoot,
          args: ["config", "--show-scope", "--show-origin", "--get", "user.name"],
          timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
        }),
        commandProvider.run({
          cwd: resolution.repoRoot,
          args: ["config", "--show-scope", "--show-origin", "--get", "user.email"],
          timeoutMs: DEFAULT_GIT_COMMAND_TIMEOUT_MS,
        }),
      ]);

      const name = parseGitConfigValue(nameResult);
      const email = parseGitConfigValue(emailResult);
      return {
        userName: name.value,
        userEmail: email.value,
        nameSource: name.source,
        emailSource: email.source,
        scopeLabel: name.scope ?? email.scope ?? null,
      };
    },
  };
}
