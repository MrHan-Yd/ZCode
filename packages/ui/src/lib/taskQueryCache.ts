import type {
  ZCodeTaskListKind,
  ZCodeTaskListSortBy,
  ZCodeTaskListWorkspaceScope,
} from "@zcode/services";
import type { ZCodeTaskMeta } from "@zcode/shared";
import { resolveWorkspaceStateKey } from "@/store/zcodeSessionStoreSelectors.js";

export type TaskEntityKey = string;
export type TaskListCacheKey = string;
export type TaskListQueryKind = ZCodeTaskListKind | "workspace";

export interface TaskListCacheDescriptor {
  kind: TaskListQueryKind;
  sortBy: ZCodeTaskListSortBy;
  search: string;
  expanded: boolean;
  visibleLimit: number | null;
  workspaceKeys: string[];
}

export interface CachedTaskListResult {
  taskKeys: TaskEntityKey[];
  /** workspace 分页前的完整未读成员；其它列表查询可省略。 */
  unreadTaskKeys?: TaskEntityKey[];
  searchSnippetsByTaskKey?: Record<TaskEntityKey, string>;
  searchSnippetListsByTaskKey?: Record<TaskEntityKey, string[]>;
  total: number;
  hasMore: boolean;
  fetchedAt: number;
  /** 每次 query scope 失效都递增；旧异步结果只能提交到它启动时观察到的代次。 */
  invalidationVersion: number;
  stale: boolean;
  partial: boolean;
  loadingShardKeys: string[];
  failedShardKeys: string[];
  descriptor: TaskListCacheDescriptor;
}

export function buildTaskWorkspaceKey(workspacePath: string, workspaceIdentity?: string): string {
  return resolveWorkspaceStateKey(workspacePath, workspaceIdentity);
}

export function buildTaskEntityKey(
  task: Pick<ZCodeTaskMeta, "taskId" | "workspacePath" | "workspaceIdentity">,
): TaskEntityKey {
  return `${buildTaskWorkspaceKey(task.workspacePath, task.workspaceIdentity)}::${task.taskId}`;
}

function normalizeTaskListWorkspaceScopes(
  scopes: ZCodeTaskListWorkspaceScope[],
): ZCodeTaskListWorkspaceScope[] {
  const uniqueScopes = new Map<string, ZCodeTaskListWorkspaceScope>();

  for (const scope of scopes) {
    const workspaceKey = buildTaskWorkspaceKey(scope.workspacePath, scope.workspaceIdentity);
    if (!workspaceKey.trim()) {
      continue;
    }
    uniqueScopes.set(workspaceKey, scope);
  }

  return [...uniqueScopes.entries()]
    .sort(([left], [right]) => left.localeCompare(right))
    .map(([, scope]) => scope);
}

function normalizeTaskListSearch(search?: string): string {
  return search?.trim().toLocaleLowerCase() ?? "";
}

export function buildTaskListCacheDescriptor(params: {
  kind: TaskListQueryKind;
  workspaceScopes: ZCodeTaskListWorkspaceScope[];
  sortBy: ZCodeTaskListSortBy;
  search?: string;
  expanded: boolean;
  visibleLimit?: number | null;
}): TaskListCacheDescriptor {
  const normalizedScopes = normalizeTaskListWorkspaceScopes(params.workspaceScopes);
  const workspaceKeys = normalizedScopes.map((scope) =>
    buildTaskWorkspaceKey(scope.workspacePath, scope.workspaceIdentity),
  );

  return {
    kind: params.kind,
    sortBy: params.sortBy,
    search: normalizeTaskListSearch(params.search),
    expanded: params.expanded,
    visibleLimit: params.expanded || params.visibleLimit === undefined ? null : params.visibleLimit,
    workspaceKeys,
  };
}

export function buildTaskListCacheKeyFromDescriptor(
  descriptor: TaskListCacheDescriptor,
): TaskListCacheKey {
  const workspaceSegment = descriptor.workspaceKeys.join("|");

  return [
    descriptor.kind,
    descriptor.sortBy,
    descriptor.expanded ? "expanded" : "collapsed",
    // timeline/show more 会通过 visibleLimit 从 20 提升到 40/60。
    // 如果缓存 key 不包含 limit，展开后的查询会命中旧首屏缓存并跳过刷新，导致“显示更多”不补数据。
    `limit=${descriptor.visibleLimit ?? "all"}`,
    `search=${descriptor.search}`,
    `workspaces=${workspaceSegment}`,
  ].join("::");
}

/** 任务列表版本/查询变体会产生新 key；缓存只保留最近写入的有限条目，避免跨会话无限累积。 */
export const MAX_TASK_QUERY_CACHE_ENTRIES = 32;
/** 实体元数据缓存上限；仍被活跃查询结果或未读 overlay 引用的实体永远受保护，不会被淘汰。 */
export const MAX_TASK_META_CACHE_ENTRIES = 2_048;
/** 待确认未读 overlay 上限；防止异常断联下无限累积。 */
export const MAX_TASK_UNREAD_OVERLAY_ENTRIES = 256;

export function trimTaskQueryCacheEntries<T>(
  entries: Record<TaskListCacheKey, T>,
  touchedKeys: readonly TaskListCacheKey[],
  maxEntries: number = MAX_TASK_QUERY_CACHE_ENTRIES,
): Record<TaskListCacheKey, T> {
  const keys = Object.keys(entries);
  if (keys.length <= maxEntries) return entries;
  const keep = new Set(touchedKeys);
  const next = { ...entries };
  for (const key of keys) {
    if (Object.keys(next).length <= maxEntries) break;
    if (keep.has(key)) continue;
    delete next[key];
  }
  for (const key of keys) {
    if (Object.keys(next).length <= maxEntries) break;
    delete next[key];
  }
  return next;
}

export function trimTaskMetaCacheEntries<T>(
  entries: Record<TaskEntityKey, T>,
  protectedKeys: ReadonlySet<TaskEntityKey>,
  maxEntries: number = MAX_TASK_META_CACHE_ENTRIES,
): Record<TaskEntityKey, T> {
  const keys = Object.keys(entries);
  if (keys.length <= maxEntries) return entries;
  let remaining = keys.length;
  const next = { ...entries };
  for (const key of keys) {
    if (remaining <= maxEntries) break;
    if (protectedKeys.has(key)) continue;
    delete next[key];
    remaining -= 1;
  }
  return remaining === keys.length ? entries : next;
}

export function trimTaskUnreadOverlayEntries(
  entries: Record<TaskEntityKey, number | null>,
  touchedKey?: TaskEntityKey,
  maxEntries: number = MAX_TASK_UNREAD_OVERLAY_ENTRIES,
): Record<TaskEntityKey, number | null> {
  const keys = Object.keys(entries);
  if (keys.length <= maxEntries) return entries;
  let remaining = keys.length;
  const next = { ...entries };
  for (const key of keys) {
    if (remaining <= maxEntries) break;
    if (key === touchedKey) continue;
    delete next[key];
    remaining -= 1;
  }
  return next;
}
