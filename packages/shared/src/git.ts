import type { ModelSelection } from "./model-selection.js";
import type { Locale } from "./protocol.js";
import type { GitCommitGraphFilters } from "./git-graph-filters.js";

export type GitHeadRefType = "branch" | "detached";

export type GitChangeKind = "modified" | "added" | "deleted" | "renamed";

export type GitChangeSourceId = "unstaged" | "staged" | "branch" | "last-turn";

export type GitRepositoryChangeSourceId = Extract<
  GitChangeSourceId,
  "unstaged" | "staged" | "branch"
>;

export type GitChangeSectionId =
  | "staged"
  | "unstaged"
  | "untracked"
  | "conflicted"
  | "branch"
  | "last-turn";

export type GitDiffAvailability = "patch" | "binary" | "truncated" | "unavailable";

export type GitBranchMutationAction = "switch" | "create-and-switch";

export type GitBranchMutationIssueCode =
  | "invalid-branch-name"
  | "branch-already-exists"
  | "target-branch-not-found"
  | "tracked-changes-would-be-overwritten"
  | "untracked-changes-would-be-overwritten"
  | "conflicts-present"
  | "operation-in-progress"
  | "branch-in-other-worktree"
  | "unknown";

export interface GitRepositorySummary {
  workspacePath: string;
  repoRoot: string;
  workspaceInRepoPath: string;
  /** Git 元数据 watcher 边界；workspace 内容 watcher 由 UI 按 workspace Host 平台决定。 */
  autoRefreshWatchPaths: GitRepositoryAutoRefreshWatchPath[];
  branchName: string | null;
  trackingBranchName: string | null;
  headRefType: GitHeadRefType;
  ahead: number;
  behind: number;
  isDirty: boolean;
  isGitAvailable: boolean;
  isRepository: boolean;
}

export interface GitRepositoryAutoRefreshWatchPath {
  path: string;
  recursive: boolean;
}

export interface GitFileChange {
  path: string;
  repoRelativePath: string;
  workspaceRelativePath: string;
  x?: string;
  y?: string;
  kind: GitChangeKind;
  section: GitChangeSectionId;
  added: number;
  removed: number;
  isStaged: boolean;
  isUntracked: boolean;
  isConflicted: boolean;
}

export interface GitDiffRequest {
  path: string;
  staged?: boolean;
  sourceId?: GitChangeSourceId;
}

export interface GitDiffResult {
  path: string;
  availability: GitDiffAvailability;
  patch: string | null;
  beforeContent: string | null;
  afterContent: string | null;
  summary?: string | null;
}

export interface GitIdentity {
  userName: string | null;
  userEmail: string | null;
  nameSource: string | null;
  emailSource: string | null;
  scopeLabel?: string | null;
}

export interface GitRepositoryRequest {
  workspacePath: string;
}

export type GitCommitGraphRefKind = "branch" | "remote" | "tag" | "head";

export interface GitCommitGraphRef {
  name: string;
  kind: GitCommitGraphRefKind;
}

export interface GitCommitGraphCommit {
  hash: string;
  parents: string[];
  refs: GitCommitGraphRef[];
  subject: string;
  authorName: string | null;
  authorEmail?: string | null;
  authoredAtMs: number | null;
}

export interface GitCommitGraphRequest extends GitRepositoryRequest {
  workspaceIdentity?: string;
  maxCount?: number;
  skip?: number;
  filters?: GitCommitGraphFilters;
  cursor?: string;
}

export interface GitCommitGraphResult {
  commits: GitCommitGraphCommit[];
  hasMore: boolean;
  cursor?: string;
}

export interface GitRefreshRequest extends GitRepositoryRequest {
  includeIdentity?: boolean;
  includeBranchComparison?: boolean;
}

export type GitWorkspaceRepositoryKind = "not-repository" | "main-tree" | "linked-worktree";

export interface GitWorkspaceRepositoryInfo {
  workspacePath: string;
  kind: GitWorkspaceRepositoryKind;
  isGitAvailable: boolean;
}

export interface GitSwitchBranchRequest extends GitRepositoryRequest {
  targetBranchName: string;
}

export interface GitCreateBranchRequest extends GitRepositoryRequest {
  branchName: string;
  startPoint?: string;
}

export interface GitChangesRequest extends GitRepositoryRequest {
  sourceId: Extract<GitRepositoryChangeSourceId, "unstaged" | "staged">;
}

export interface GitIgnoredPathsRequest extends GitRepositoryRequest {
  paths: string[];
}

export interface GitDiffQuery extends GitRepositoryRequest, GitDiffRequest {}

export interface GitBranchComparison {
  baseRef: string | null;
  headRef: string | null;
  comparisonLabel: string | null;
  changes: GitFileChange[];
}

export interface GitLocalBranch {
  name: string;
  isCurrent: boolean;
  upstreamName: string | null;
  commitHash: string | null;
  commitTimestampMs: number | null;
}

export interface GitLocalBranchListResult {
  headRefType: GitHeadRefType;
  currentBranchName: string | null;
  branches: GitLocalBranch[];
}

export interface GitBranchMutationIssue {
  code: GitBranchMutationIssueCode;
  message: string;
  paths?: string[];
  detail?: string | null;
}

export interface GitBranchMutationResult {
  ok: boolean;
  action: GitBranchMutationAction;
  branchName: string | null;
  didChange: boolean;
  created: boolean;
  summary: GitRepositorySummary;
  issues: GitBranchMutationIssue[];
}

export interface GitPathMutationRequest extends GitRepositoryRequest {
  paths: string[];
}

export interface GitDiscardPathsRequest extends GitPathMutationRequest {
  staged?: boolean;
}

export interface GitCommitRequest extends GitRepositoryRequest {
  message: string;
  paths?: string[];
  stagedOnly?: boolean;
}

export interface GitCommitResult {
  commitHash: string;
  summary: GitRepositorySummary;
}

export interface GitGenerateCommitMessageRequest extends GitRepositoryRequest {
  workspaceIdentity?: string;
  locale?: Locale;
  includeUnstaged?: boolean;
  currentSessionFilePaths?: string[];
  /**
   * 本次不参与提交的路径，与提交时传给 `GitCommitRequest.paths` 的勾选子集互补。
   * 消息描述的 diff 范围必须与实际提交范围一致，否则会把并未提交的改动写进消息。
   */
  excludePaths?: string[];
  /**
   * 只提交索引内容的路径（本次提交中这些路径不做 `git add`）。生成消息时只用它们
   * 已暂存的那份 diff，不再叠加未暂存的余量——否则消息会描述并未提交的改动。
   */
  stagedPaths?: string[];
  conversationContext?: GitCommitMessageConversationContext;
  /**
   * 调用方当前会话正在使用的模型。缺省时服务退回 Host 的 preferredSelection，
   * 供没有 UI 会话上下文的调用方沿用旧行为。
   */
  selection?: ModelSelection;
}

export interface GitCommitMessageConversationContext {
  sessionId?: string;
  omittedMessageCount?: number;
  messages: GitCommitMessageConversationMessage[];
}

export interface GitCommitMessageConversationMessage {
  role: "user" | "assistant";
  content: string;
}

export interface GitGenerateCommitMessageResult {
  message: string;
  providerId: string;
  model: string;
}

export interface GitPushRequest extends GitRepositoryRequest {}

export interface GitPushResult {
  branchName: string | null;
  trackingBranchName: string | null;
  remoteName: string | null;
  setUpstream: boolean;
  summary: GitRepositorySummary;
}

export interface GitPullRequest extends GitRepositoryRequest {}

/**
 * 拉取的失败分类。UI 按 code 选本地化文案；未识别的失败回落到 `unknown` 并展示原始 Git 输出。
 * 这些 code 作为 Error 的 `code` 字段跨 RPC 透传（channelServer 的 passthroughKeys 已包含 `code`）。
 */
export type GitPullIssueCode =
  | "detached-head"
  | "no-remote"
  | "no-upstream"
  | "upstream-branch-missing"
  | "dirty-working-tree"
  | "merge-conflict"
  | "diverged"
  | "authentication-failed"
  | "network-error"
  | "timeout"
  | "operation-in-progress"
  | "unknown";

export const GIT_PULL_ISSUE_CODES: readonly GitPullIssueCode[] = [
  "detached-head",
  "no-remote",
  "no-upstream",
  "upstream-branch-missing",
  "dirty-working-tree",
  "merge-conflict",
  "diverged",
  "authentication-failed",
  "network-error",
  "timeout",
  "operation-in-progress",
  "unknown",
];

/**
 * 拉取结果。`updated` 表示本次 pull 是否改变了当前分支的 HEAD；
 * 为 false 时即「已是最新」，不是错误。
 * 拉取量取不到时置 null，UI 只展示取到的部分。
 */
export interface GitPullResult {
  branchName: string | null;
  trackingBranchName: string | null;
  remoteName: string | null;
  updated: boolean;
  commitCount: number | null;
  fileCount: number | null;
  added: number | null;
  removed: number | null;
  summary: GitRepositorySummary;
}

export function isGitPullIssueCode(value: unknown): value is GitPullIssueCode {
  return typeof value === "string" && GIT_PULL_ISSUE_CODES.includes(value as GitPullIssueCode);
}

export interface GitRefreshResult {
  summary: GitRepositorySummary;
  identity: GitIdentity | null;
  unstagedChanges: GitFileChange[];
  stagedChanges: GitFileChange[];
  branchComparison: GitBranchComparison | null;
}

export type GitCheckpointScope = "workspace";

export type GitCheckpointConflictReason =
  | "content-mismatch"
  | "missing-in-worktree"
  | "unexpected-file-in-worktree"
  | "type-mismatch";

export interface GitCheckpointMeta {
  checkpointId: string;
  workspacePath: string;
  repoRoot: string;
  workspaceInRepoPath: string;
  createdAt: number;
  refName: string;
  commitOid: string;
  scope: GitCheckpointScope;
}

export interface GitCheckpointRequest extends GitRepositoryRequest {
  checkpointId: string;
}

export interface GitCheckpointDiffQuery extends GitRepositoryRequest {
  fromCheckpointId: string;
  toCheckpointId: string;
}

export interface GitCheckpointFileDiff {
  path: string;
  repoRelativePath: string;
  workspaceRelativePath: string;
  originalPath?: string | null;
  kind: GitChangeKind;
  added: number;
  removed: number;
}

export interface GitCheckpointDiff {
  fromCheckpointId: string;
  toCheckpointId: string;
  files: GitCheckpointFileDiff[];
}

export interface GitCheckpointRestoreQuery extends GitCheckpointDiffQuery {
  force?: boolean;
}

export interface GitCheckpointConflict {
  path: string;
  repoRelativePath: string;
  workspaceRelativePath: string;
  reason: GitCheckpointConflictReason;
}

export interface GitCheckpointRestoreResult {
  success: boolean;
  conflicts?: GitCheckpointConflict[];
  restoredPaths?: string[];
}

export type GitWorktreeErrorCode =
  | "not-repository"
  | "invalid-branch-name"
  | "branch-already-exists"
  | "target-exists"
  | "worktree-not-found"
  | "main-worktree"
  | "worktree-dirty"
  | "git-unavailable"
  | "git-failed";

export interface GitWorktreeError {
  code: GitWorktreeErrorCode;
  message: string;
  detail?: string;
}

export interface GitWorktreeInfo {
  /** worktree 绝对路径，用作新任务的 working directory / workspacePath。 */
  path: string;
  head: string | null;
  branchName: string | null;
  isMain: boolean;
  isDetached: boolean;
  isDirty: boolean;
  isLocked: boolean;
  isPrunable: boolean;
  /** 目录已被手动删除或无法访问；可从列表清理残留。 */
  isMissing: boolean;
}

export interface GitWorktreeListResult {
  ok: boolean;
  worktrees: GitWorktreeInfo[];
  error?: GitWorktreeError;
}

export interface GitWorktreeCreateRequest extends GitRepositoryRequest {
  /** 新 worktree 的本地分支名；缺省时按 name 生成唯一分支。 */
  branchName?: string;
  /** 起始提交/分支；缺省从当前 HEAD 检出。 */
  startPoint?: string;
  /** 用于目录名与默认分支名的可读名称。 */
  name?: string;
}

export interface GitWorktreeCreateResult {
  ok: boolean;
  worktree?: GitWorktreeInfo;
  error?: GitWorktreeError;
}

export interface GitWorktreeRemoveRequest extends GitRepositoryRequest {
  worktreePath: string;
  /** 确认丢弃未提交改动时传入 true。 */
  force?: boolean;
}

export interface GitWorktreeRemoveResult {
  ok: boolean;
  error?: GitWorktreeError;
}

export interface GitWorktreePruneRequest extends GitRepositoryRequest {}
