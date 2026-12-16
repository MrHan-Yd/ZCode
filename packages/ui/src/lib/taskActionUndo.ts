import type { ZCodeTaskListSortBy, IZCodeTaskService } from "@zcode/services";
import type { ZCodeTaskMeta } from "@zcode/shared";
import { toast } from "@/components/ui/toast.js";
import { buildTaskWorkspaceKey } from "@/lib/taskQueryCache.js";
import { logger } from "@/logger.js";
import { useZCodeSessionStore } from "@/store/zcodeSessionStore.js";
import { applyTaskQueryCacheMutation } from "@/store/taskQueryCacheStore.js";
import { useRemotePinnedTaskStore } from "@/store/remotePinnedTaskStore.js";
import { useRemoteTimelineTaskStore } from "@/store/remoteTimelineTaskStore.js";
import { bumpTaskListMembershipVersion } from "@/v4/taskListMembershipVersion.js";

export const TASK_MEMBERSHIP_UNDO_MS = 6000;

export interface TaskMembershipState {
  pinned: boolean;
  archived: boolean;
}

export type TaskMembershipTransitionKind = "archive" | "unarchive" | "pin" | "unpin";

export interface TaskMembershipUndoTarget {
  task: ZCodeTaskMeta;
  taskService: Pick<IZCodeTaskService, "archiveTask" | "unarchiveTask" | "setTaskPinned">;
  sortBy?: ZCodeTaskListSortBy;
  formatMessage: (id: string) => string;
  onApplied?: (meta: ZCodeTaskMeta, state: TaskMembershipState) => void;
}

/** 根据前后 membership 判断这次操作是哪一种（无变化返回 null，不提供撤销）。 */
export function resolveTaskMembershipTransition(
  from: TaskMembershipState,
  to: TaskMembershipState,
): TaskMembershipTransitionKind | null {
  if (from.archived === to.archived && from.pinned === to.pinned) return null;
  if (!from.archived && to.archived) return "archive";
  if (from.archived && !to.archived) return "unarchive";
  if (!from.archived && !to.archived && from.pinned !== to.pinned) {
    return to.pinned ? "pin" : "unpin";
  }
  // 归档状态下不应切换置顶；忽略非法组合。
  return null;
}

export function taskMembershipTransitionMessageId(kind: TaskMembershipTransitionKind): string {
  switch (kind) {
    case "archive":
      return "taskList.taskArchived";
    case "unarchive":
      return "taskList.taskUnarchived";
    case "pin":
      return "taskList.taskPinned";
    case "unpin":
      return "taskList.taskUnpinned";
  }
}

export function taskMembershipTransitionFailureMessageId(
  kind: TaskMembershipTransitionKind,
): string {
  switch (kind) {
    case "archive":
      return "taskList.archiveFailed";
    case "unarchive":
      return "taskList.unarchiveFailed";
    case "pin":
    case "unpin":
      return "taskList.pinFailed";
  }
}

function taskIdentityParams(task: ZCodeTaskMeta) {
  return {
    taskId: task.taskId,
    workspacePath: task.workspacePath,
    ...(task.workspaceIdentity ? { workspaceIdentity: task.workspaceIdentity } : {}),
  };
}

/** 反向操作一律走任务服务，再按现有同步规则更新缓存与远端任务 store。 */
export async function applyTaskMembershipTransition(
  target: TaskMembershipUndoTarget,
  from: TaskMembershipState,
  to: TaskMembershipState,
): Promise<ZCodeTaskMeta> {
  const kind = resolveTaskMembershipTransition(from, to);
  if (!kind) return target.task;
  const base = taskIdentityParams(target.task);
  let meta = target.task;
  if (to.archived) {
    meta = await target.taskService.archiveTask(base);
  } else {
    if (from.archived) {
      meta = await target.taskService.unarchiveTask(base);
    }
    // archiveTask 会清掉 pinned；恢复历史置顶需要再调用一次 setTaskPinned。
    const needsPinUpdate =
      (to.pinned && (from.archived || !from.pinned)) ||
      (!to.pinned && !from.archived && from.pinned);
    if (needsPinUpdate) {
      meta = await target.taskService.setTaskPinned({ ...base, pinned: to.pinned });
    }
  }

  const task = target.task;
  const workspaceIdentity = task.workspaceIdentity;
  if (to.archived) {
    useZCodeSessionStore.getState().removeTaskState(task.workspacePath, task.taskId, workspaceIdentity);
    if (workspaceIdentity) {
      useRemotePinnedTaskStore
        .getState()
        .removeTask(task.workspacePath, task.taskId, workspaceIdentity);
      useRemoteTimelineTaskStore
        .getState()
        .removeTask(task.workspacePath, task.taskId, workspaceIdentity);
    }
  } else if (workspaceIdentity) {
    if (to.pinned) {
      useRemotePinnedTaskStore.getState().upsertTask(meta);
      useRemoteTimelineTaskStore
        .getState()
        .removeTask(task.workspacePath, task.taskId, workspaceIdentity);
    } else {
      useRemotePinnedTaskStore
        .getState()
        .removeTask(task.workspacePath, task.taskId, workspaceIdentity);
      useRemoteTimelineTaskStore.getState().upsertTask(meta, target.sortBy ?? "updated");
    }
  }

  applyTaskQueryCacheMutation({
    previousTask: task,
    nextTask: meta,
    previousState: from,
    nextState: to,
  });
  bumpTaskListMembershipVersion();
  target.onApplied?.(meta, to);
  return meta;
}

/**
 * 会话操作后的短暂 Undo/Redo 提示。每次成功反向操作后，新的提示允许 Redo/Undo 回到上一步；
 * 所有写入都走 applyTaskMembershipTransition（任务服务 + 现有 store 同步）。
 */
export function offerTaskMembershipUndo(params: {
  target: TaskMembershipUndoTarget;
  previous: TaskMembershipState;
  next: TaskMembershipState;
}): void {
  const { target, previous, next } = params;
  if (!resolveTaskMembershipTransition(previous, next)) return;
  const formatMessage = target.formatMessage;
  const workspaceKey = buildTaskWorkspaceKey(target.task.workspacePath, target.task.workspaceIdentity);
  const present = (
    before: TaskMembershipState,
    after: TaskMembershipState,
    actionLabelId: "taskList.undo" | "taskList.redo",
    currentTarget: TaskMembershipUndoTarget,
  ) => {
    const kind = resolveTaskMembershipTransition(before, after);
    if (!kind) return;
    toast(formatMessage(taskMembershipTransitionMessageId(kind)), {
      variant: "info",
      durationMs: TASK_MEMBERSHIP_UNDO_MS,
      actionLabel: formatMessage(actionLabelId),
      dedupeKey: `task-membership:${workspaceKey}:${currentTarget.task.taskId}`,
      onAction: () => {
        void applyTaskMembershipTransition(currentTarget, after, before)
          .then((meta) => {
            const nextTarget: TaskMembershipUndoTarget = { ...currentTarget, task: meta };
            present(after, before, actionLabelId === "taskList.undo" ? "taskList.redo" : "taskList.undo", nextTarget);
          })
          .catch((error: unknown) => {
            logger.warn("[task-action-undo] 反向任务操作失败", {
              taskId: currentTarget.task.taskId,
              workspacePath: currentTarget.task.workspacePath,
              error: error instanceof Error ? error.message : String(error),
            });
            toast(formatMessage(taskMembershipTransitionFailureMessageId(kind)), {
              variant: "warning",
            });
          });
      },
    });
  };
  present(previous, next, "taskList.undo", target);
}
