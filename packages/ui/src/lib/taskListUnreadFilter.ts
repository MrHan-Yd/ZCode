import type { ZCodeGroupedTaskView } from "@zcode/services";
import type { ZCodeTaskMeta } from "@zcode/shared";
import { buildTaskEntityKey } from "@/lib/taskQueryCache.js";

/** 仅看未读只从现有 task meta.unreadAt 派生，不新增服务端字段或独立索引。 */
export function isTaskUnread(task: Pick<ZCodeTaskMeta, "unreadAt"> | null | undefined): boolean {
  return typeof task?.unreadAt === "number" && task.unreadAt > 0;
}

export function filterUnreadTasks<T extends Pick<ZCodeTaskMeta, "unreadAt">>(
  tasks: readonly T[],
): T[] {
  return tasks.filter((task) => isTaskUnread(task));
}

/** grouped 视图按未读过滤：隐藏非未读任务，并收起过滤后为空的普通分组。 */
export function filterGroupedViewToUnread(view: ZCodeGroupedTaskView): ZCodeGroupedTaskView {
  let changed = false;
  const nodes: ZCodeGroupedTaskView["nodes"] = [];
  for (const node of view.nodes) {
    if (node.type === "task") {
      if (isTaskUnread(node.task)) nodes.push(node);
      else changed = true;
      continue;
    }
    const tasks = node.tasks.filter(isTaskUnread);
    if (tasks.length !== node.tasks.length) changed = true;
    if (tasks.length === 0) continue;
    if (tasks.length === node.tasks.length) nodes.push(node);
    else nodes.push({ ...node, tasks });
  }
  return changed ? { nodes } : view;
}

/** 未读过滤下隐藏的任务键集合，供 grouped 现有 filterGroupedViewByTaskKeys 复用。 */
export function collectReadGroupedTaskKeys(view: ZCodeGroupedTaskView): Set<string> {
  const keys = new Set<string>();
  for (const node of view.nodes) {
    if (node.type === "task") {
      if (!isTaskUnread(node.task)) keys.add(buildTaskEntityKey(node.task));
      continue;
    }
    for (const task of node.tasks) {
      if (!isTaskUnread(task)) keys.add(buildTaskEntityKey(task));
    }
  }
  return keys;
}
