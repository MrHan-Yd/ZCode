import type { GitWorktreeInfo } from "@zcode/shared";
import type { WorkspaceTabState } from "@/store/tabStore.js";
import { getPathLeaf } from "@/lib/path.js";
import { getWorkspaceKey } from "@/lib/workspaceKey.js";
import { sanitizeWorktreeSlug } from "./worktreeSlug.js";

export interface WorktreeProject {
  key: string;
  workspacePath: string;
  workspaceIdentity?: string;
  label: string;
  remote: boolean;
  remoteSessionId?: string;
}

export type WorktreeProjectTab = Pick<
  WorkspaceTabState,
  "workspacePath" | "workspaceIdentity" | "label"
> &
  Pick<Partial<WorkspaceTabState>, "remoteTarget" | "remoteSessionId">;

/**
 * 项目来源 = 当前打开的工作区标签 ∪ 任务索引里已知的工作区。
 * 远端项目只有在解析到在线 session 时才可管理，由调用方根据 serviceLookup 标记不可用原因。
 */
export function buildWorktreeProjects(
  workspaceTabs: readonly WorktreeProjectTab[],
  knownScopes: readonly { workspacePath: string; workspaceIdentity?: string }[] = [],
): WorktreeProject[] {
  const byKey = new Map<string, WorktreeProject>();
  const add = (project: WorktreeProject) => {
    if (!project.workspacePath?.trim() || byKey.has(project.key)) return;
    byKey.set(project.key, project);
  };
  for (const tab of workspaceTabs) {
    add({
      key: getWorkspaceKey(tab.workspacePath, tab.workspaceIdentity),
      workspacePath: tab.workspacePath,
      ...(tab.workspaceIdentity ? { workspaceIdentity: tab.workspaceIdentity } : {}),
      label: tab.label || getPathLeaf(tab.workspacePath),
      remote: Boolean(tab.workspaceIdentity || tab.remoteTarget || tab.remoteSessionId),
      ...(tab.remoteSessionId ? { remoteSessionId: tab.remoteSessionId } : {}),
    });
  }
  for (const scope of knownScopes) {
    add({
      key: getWorkspaceKey(scope.workspacePath, scope.workspaceIdentity),
      workspacePath: scope.workspacePath,
      ...(scope.workspaceIdentity ? { workspaceIdentity: scope.workspaceIdentity } : {}),
      label: getPathLeaf(scope.workspacePath),
      remote: Boolean(scope.workspaceIdentity?.trim()),
    });
  }
  return [...byKey.values()];
}

/** 只有项目主 worktree 之外的链接 worktree 才可作为新的工作目录/可删除项。 */
export function selectLinkedWorktrees(worktrees: readonly GitWorktreeInfo[]): GitWorktreeInfo[] {
  return worktrees
    .filter((worktree) => !worktree.isMain)
    .sort((left, right) => {
      if (left.isDirty !== right.isDirty) return left.isDirty ? -1 : 1;
      return left.path.localeCompare(right.path);
    });
}

/** 生成不冲突的默认分支名，避免用户必须手填。 */
export function suggestWorktreeBranchName(
  input: string,
  existingBranchNames: readonly (string | null | undefined)[],
  prefix = "worktree",
): string {
  const slug = sanitizeWorktreeSlug(input);
  const existing = new Set(
    existingBranchNames.filter((name): name is string => Boolean(name)).map((name) => name),
  );
  const base = `${prefix}/${slug}`;
  if (!existing.has(base)) return base;
  for (let index = 2; index < 1000; index += 1) {
    const candidate = `${base}-${index}`;
    if (!existing.has(candidate)) return candidate;
  }
  return `${base}-${Date.now()}`;
}

export type WorktreeErrorKey =
  | "settings.worktrees.error.branchAlreadyExists"
  | "settings.worktrees.error.invalidBranchName"
  | "settings.worktrees.error.notRepository"
  | "settings.worktrees.error.worktreeDirty"
  | "settings.worktrees.error.worktreeNotFound"
  | "settings.worktrees.error.mainWorktree"
  | "settings.worktrees.error.gitUnavailable"
  | "settings.worktrees.error.unsupported"
  | "settings.worktrees.error.remoteUnavailable"
  | "settings.worktrees.error.gitFailed";

export function resolveWorktreeErrorKey(
  error: { code?: string; message?: string } | null | undefined,
): WorktreeErrorKey {
  switch (error?.code) {
    case "branch-already-exists":
      return "settings.worktrees.error.branchAlreadyExists";
    case "invalid-branch-name":
      return "settings.worktrees.error.invalidBranchName";
    case "not-repository":
      return "settings.worktrees.error.notRepository";
    case "worktree-dirty":
      return "settings.worktrees.error.worktreeDirty";
    case "worktree-not-found":
      return "settings.worktrees.error.worktreeNotFound";
    case "main-worktree":
      return "settings.worktrees.error.mainWorktree";
    case "git-unavailable":
      return "settings.worktrees.error.gitUnavailable";
    default:
      break;
  }
  const message = error?.message ?? "";
  if (
    /(method not found|not supported|unsupported|unknown method|does not exist|no such method)/iu.test(
      message,
    )
  ) {
    return "settings.worktrees.error.unsupported";
  }
  return "settings.worktrees.error.gitFailed";
}

export function isRemoteWorktreeUnsupported(error: unknown): boolean {
  if (!error || typeof error !== "object") return false;
  const code = (error as { code?: unknown }).code;
  if (typeof code === "string" && /method.*not.*found|unsupported/iu.test(code)) return true;
  const message = error instanceof Error ? error.message : String(error);
  return /(method not found|not supported|unsupported|unknown method|no such method)/iu.test(
    message,
  );
}
