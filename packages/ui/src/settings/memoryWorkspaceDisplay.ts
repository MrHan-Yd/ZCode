import type { ProjectMemoryWorkspaceSummary } from "@zcode/services";
import { normalizeProjectMemoryMatchKey } from "@zcode/shared";

/**
 * 4.2.1 修复：设置页曾用仅保留 ASCII 的规则归一化项目名，中文项目名全部落到通用 `project`，
 * 并且歧义 slug 虽从显示名表移除，排序表仍会把它匹配到第一个项目，于是记忆目录被错误归属。
 * 这里统一使用共享的 Unicode slug 规则，并让歧义/空 key 同时退出显示名与排序匹配。
 */
export interface WorkspaceMemoryDisplayMetadata {
  displayNameBySlug: ReadonlyMap<string, string>;
  orderBySlug: ReadonlyMap<string, number>;
  ambiguousSlugs: ReadonlySet<string>;
}

export function buildWorkspaceMemoryDisplayMetadata(
  names: readonly string[],
): WorkspaceMemoryDisplayMetadata {
  const displayNameBySlug = new Map<string, string>();
  const orderBySlug = new Map<string, number>();
  const ambiguousSlugs = new Set<string>();

  for (const [index, candidate] of names.entries()) {
    const displayName = candidate.trim();
    const slug = normalizeProjectMemoryMatchKey(displayName);
    if (!displayName || !slug || ambiguousSlugs.has(slug)) continue;
    const existing = displayNameBySlug.get(slug);
    if (existing && existing !== displayName) {
      displayNameBySlug.delete(slug);
      orderBySlug.delete(slug);
      ambiguousSlugs.add(slug);
      continue;
    }
    if (!displayNameBySlug.has(slug)) displayNameBySlug.set(slug, displayName);
    if (!orderBySlug.has(slug)) orderBySlug.set(slug, index);
  }

  return { displayNameBySlug, orderBySlug, ambiguousSlugs };
}

export function resolveMemoryDisplayWorkspaces(
  workspaces: readonly ProjectMemoryWorkspaceSummary[],
  workspaceDisplayNames: readonly string[],
): ProjectMemoryWorkspaceSummary[] {
  const metadata = buildWorkspaceMemoryDisplayMetadata(workspaceDisplayNames);
  return workspaces
    .map((workspace, catalogIndex) => {
      const key = normalizeProjectMemoryMatchKey(workspace.label);
      const matched = key !== null && !metadata.ambiguousSlugs.has(key);
      return {
        catalogIndex,
        order: matched ? (metadata.orderBySlug.get(key) ?? Number.POSITIVE_INFINITY) : Number.POSITIVE_INFINITY,
        workspace: {
          ...workspace,
          label: matched ? (metadata.displayNameBySlug.get(key) ?? workspace.label) : workspace.label,
        },
      };
    })
    .sort((left, right) => left.order - right.order || left.catalogIndex - right.catalogIndex)
    .map(({ workspace }) => workspace);
}
