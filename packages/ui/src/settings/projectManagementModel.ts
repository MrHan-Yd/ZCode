import type { AppSettings } from "@zcode/shared";
import type { WorkspaceTabState } from "@/store/tabStore.js";
import { getPathLeaf } from "@/lib/path.js";
import { getWorkspaceKey } from "@/lib/workspaceKey.js";

export interface ManagedProjectEntry {
  key: string;
  workspacePath: string;
  workspaceIdentity?: string;
  label: string;
  remote: boolean;
  openTabIds: string[];
  isRecent: boolean;
}

export type ManagedProjectTab = Pick<
  WorkspaceTabState,
  "id" | "workspacePath" | "workspaceIdentity" | "label"
> &
  Pick<Partial<WorkspaceTabState>, "remoteTarget" | "remoteSessionId">;

/**
 * 批量项目管理只读取既有所有者：当前打开的工作区标签 ∪ 最近项目。
 * 不新增项目存储；key 沿用 workspaceIdentity 优先、回退 workspacePath 的规则。
 */
export function buildManagedProjectEntries(
  workspaceTabs: readonly ManagedProjectTab[],
  recentProjects: readonly string[] = [],
): ManagedProjectEntry[] {
  const byKey = new Map<string, ManagedProjectEntry>();
  for (const tab of workspaceTabs) {
    if (!tab.workspacePath?.trim()) continue;
    const key = getWorkspaceKey(tab.workspacePath, tab.workspaceIdentity);
    const existing = byKey.get(key);
    if (existing) {
      if (!existing.openTabIds.includes(tab.id)) existing.openTabIds.push(tab.id);
      continue;
    }
    byKey.set(key, {
      key,
      workspacePath: tab.workspacePath,
      ...(tab.workspaceIdentity ? { workspaceIdentity: tab.workspaceIdentity } : {}),
      label: tab.label || getPathLeaf(tab.workspacePath),
      remote: Boolean(tab.workspaceIdentity || tab.remoteTarget || tab.remoteSessionId),
      openTabIds: [tab.id],
      isRecent: false,
    });
  }
  for (const path of recentProjects) {
    if (!path?.trim()) continue;
    const key = getWorkspaceKey(path);
    const existing = byKey.get(key);
    if (existing) {
      existing.isRecent = true;
      continue;
    }
    byKey.set(key, {
      key,
      workspacePath: path,
      label: getPathLeaf(path),
      remote: false,
      openTabIds: [],
      isRecent: true,
    });
  }
  return [...byKey.values()].sort((left, right) => {
    if (left.openTabIds.length !== right.openTabIds.length) {
      return right.openTabIds.length - left.openTabIds.length;
    }
    return left.label.localeCompare(right.label);
  });
}

/** 移除项目后同步清理本地最近项目与上次会话记录；不触碰任务索引数据。 */
export function buildSettingsAfterProjectRemoval(
  settings: Pick<AppSettings, "recentProjects" | "lastWorkspaceSession"> | null | undefined,
  removedEntries: readonly Pick<ManagedProjectEntry, "workspacePath" | "workspaceIdentity">[],
): Pick<AppSettings, "recentProjects" | "lastWorkspaceSession"> | null {
  if (!settings) return null;
  const removedKeys = new Set(
    removedEntries.map((entry) => getWorkspaceKey(entry.workspacePath, entry.workspaceIdentity)),
  );
  const recentProjects = (settings.recentProjects ?? []).filter(
    (path) => !removedKeys.has(getWorkspaceKey(path)),
  );
  const lastWorkspaceSession = (settings.lastWorkspaceSession ?? []).filter((entry) => {
    // 远程会话必须按 workspaceIdentity 隔离，不能在删除同路径本地项目时误删远程记录。
    const entryKey =
      entry.kind === "remote"
        ? getWorkspaceKey(entry.workspacePath, entry.workspaceIdentity)
        : getWorkspaceKey(entry.workspacePath);
    return !removedKeys.has(entryKey);
  });
  return { recentProjects, lastWorkspaceSession };
}
