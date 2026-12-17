import { useCallback, useMemo, useState } from "react";
import type { IServiceAccessor } from "@zcode/services";
import { useSettings } from "@/hooks/useSettingService.js";
import { useBaseWorkspaceServices } from "@/hooks/useWorkspaceServices.js";
import { logger } from "@/logger.js";
import { releaseWorkspaceRuntimeAfterProjectRemoval } from "@/lib/workspaceRuntimeRelease.js";
import { invalidateTaskQueryCacheByScopes } from "@/store/taskQueryCacheStore.js";
import {
  buildWorkspaceServiceLookup,
  type WorkspaceServiceResolverState,
} from "@/lib/workspaceServiceResolver.js";
import { getWorkspaceKey } from "@/lib/workspaceKey.js";
import { useRemoteWorkspaceSessionStore } from "@/store/remoteWorkspaceSessionStore.js";
import { useTabStoreApi } from "@/store/TabStoreProvider.js";
import type { WorkspaceTabState } from "@/store/tabStore.js";
import {
  buildManagedProjectEntries,
  buildSettingsAfterProjectRemoval,
  type ManagedProjectEntry,
} from "@/settings/projectManagementModel.js";

export interface ProjectRemovalResult {
  key: string;
  label: string;
  ok: boolean;
  error: string | null;
  purgedTasks: number;
  skippedTasks: number;
}

export interface ProjectRemovalOptions {
  cleanData: boolean;
}

export function useProjectManagement(workspaceTabs: WorkspaceTabState[]) {
  const baseServices = useBaseWorkspaceServices();
  const { settings } = useSettings();
  const tabStoreApi = useTabStoreApi();
  const sessionsById = useRemoteWorkspaceSessionStore((state) => state.sessionsById);
  const sessionIdByWorkspaceIdentity = useRemoteWorkspaceSessionStore(
    (state) => state.sessionIdByWorkspaceIdentity,
  );
  const sessionIdByWorkspacePath = useRemoteWorkspaceSessionStore(
    (state) => state.sessionIdByWorkspacePath,
  );
  const [busy, setBusy] = useState(false);

  const entries = useMemo(
    () =>
      buildManagedProjectEntries(
        workspaceTabs.map((tab) => ({
          id: tab.id,
          workspacePath: tab.workspacePath,
          workspaceIdentity: tab.workspaceIdentity,
          label: tab.label,
          remoteTarget: tab.remoteTarget,
          remoteSessionId: tab.remoteSessionId,
        })),
        settings?.recentProjects ?? [],
      ),
    [settings?.recentProjects, workspaceTabs],
  );

  const resolverState = useMemo<WorkspaceServiceResolverState<IServiceAccessor>>(
    () => ({ sessionsById, sessionIdByWorkspaceIdentity, sessionIdByWorkspacePath }),
    [sessionIdByWorkspaceIdentity, sessionIdByWorkspacePath, sessionsById],
  );
  const targetTabs = useMemo(
    () =>
      workspaceTabs.map((tab) => ({
        workspacePath: tab.workspacePath,
        workspaceIdentity: tab.workspaceIdentity,
        remoteSessionId: tab.remoteSessionId,
        remoteTarget: tab.remoteTarget,
      })),
    [workspaceTabs],
  );
  const serviceLookup = useMemo(
    () => buildWorkspaceServiceLookup(targetTabs, baseServices, resolverState),
    [baseServices, resolverState, targetTabs],
  );

  const resolveTaskService = useCallback(
    (entry: ManagedProjectEntry) => {
      if (!entry.remote) {
        return baseServices.zcodeTaskService;
      }
      return serviceLookup.get(entry.key)?.services.zcodeTaskService ?? null;
    },
    [baseServices, serviceLookup],
  );

  const removeProjects = useCallback(
    async (
      selected: readonly ManagedProjectEntry[],
      options: ProjectRemovalOptions,
    ): Promise<ProjectRemovalResult[]> => {
      if (selected.length === 0) return [];
      setBusy(true);
      const results: ProjectRemovalResult[] = [];
      try {
        for (const entry of selected) {
          let error: string | null = null;
          let purgedTasks = 0;
          let skippedTasks = 0;
          const taskService = resolveTaskService(entry);
          try {
            // 若要求清理数据但对应远端/本地任务服务不可用，必须先失败，不能先关用户标签页。
            if (options.cleanData && !taskService) {
              error = "remote-project-unavailable";
            } else {
              // 1. 关闭当前窗口内属于该项目的全部工作区标签，并释放运行中的 host runtime。
              const tabStore = tabStoreApi.getState();
              const matchingTabs = tabStore.tabs.filter(
                (tab): tab is WorkspaceTabState =>
                  tab.kind === "workspace" &&
                  getWorkspaceKey(tab.workspacePath, tab.workspaceIdentity) === entry.key,
              );
              for (const tab of matchingTabs) {
                tabStoreApi.getState().closeTab(tab.id);
                if (taskService) {
                  releaseWorkspaceRuntimeAfterProjectRemoval({
                    tab: { workspacePath: tab.workspacePath, workspaceIdentity: tab.workspaceIdentity },
                    zcodeTaskService: taskService,
                  });
                }
              }
              invalidateTaskQueryCacheByScopes([
                {
                  workspacePath: entry.workspacePath,
                  ...(entry.workspaceIdentity
                    ? { workspaceIdentity: entry.workspaceIdentity }
                    : {}),
                },
              ]);

              // 2. 可选清理项目数据：复用任务服务先归档再物理删除会话数据与快照。
              if (options.cleanData && taskService) {
                await taskService.archiveWorkspaceTasks({
                  workspacePath: entry.workspacePath,
                  ...(entry.workspaceIdentity
                    ? { workspaceIdentity: entry.workspaceIdentity }
                    : {}),
                });
                const archived = await taskService.listArchivedTasks({
                  workspacePath: entry.workspacePath,
                  ...(entry.workspaceIdentity
                    ? { workspaceIdentity: entry.workspaceIdentity }
                    : {}),
                });
                if (archived.length > 0) {
                  if (typeof taskService.purgeArchivedTasks !== "function") {
                    error = "purge-unsupported";
                  } else {
                    const purgeResult = await taskService.purgeArchivedTasks({
                      workspacePath: entry.workspacePath,
                      ...(entry.workspaceIdentity
                        ? { workspaceIdentity: entry.workspaceIdentity }
                        : {}),
                      taskIds: archived.map((task) => task.taskId),
                    });
                    purgedTasks = purgeResult.deletedTaskIds.length;
                    skippedTasks = purgeResult.skippedTaskIds.length;
                    if (purgeResult.failedTaskIds.length > 0) {
                      error = "purge-incomplete";
                    }
                  }
                }
              }
            }
          } catch (caught) {
            error = caught instanceof Error ? caught.message : String(caught);
            logger.error("[useProjectManagement] 移除项目失败", {
              workspaceKey: entry.key,
              error: caught,
            });
          }
          results.push({
            key: entry.key,
            label: entry.label,
            ok: error === null,
            error,
            purgedTasks,
            skippedTasks,
          });
        }

        // 3. 从本地最近项目/上次会话记录中移除已选项目（只移除成功的项）。
        const removedEntries = selected.filter((entry) =>
          results.some((result) => result.key === entry.key && result.ok),
        );
        if (removedEntries.length > 0 && settings) {
          const next = buildSettingsAfterProjectRemoval(settings, removedEntries);
          if (next) {
            await baseServices.settingService
              .update({
                recentProjects: next.recentProjects,
                lastWorkspaceSession: next.lastWorkspaceSession,
              })
              .catch((caught) => {
                logger.warn("[useProjectManagement] 更新最近项目失败", { error: caught });
              });
          }
        }
      } finally {
        setBusy(false);
      }
      return results;
    },
    [baseServices, resolveTaskService, serviceLookup, settings, tabStoreApi],
  );

  return {
    entries,
    loading: false,
    busy,
    removeProjects,
  };
}
