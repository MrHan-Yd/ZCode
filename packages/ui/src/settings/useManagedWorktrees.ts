import { useCallback, useEffect, useMemo, useState } from "react";
import type { IServiceAccessor } from "@zcode/services";
import type { GitWorktreeInfo } from "@zcode/shared";
import { useBaseWorkspaceServices } from "@/hooks/useWorkspaceServices.js";
import { logger } from "@/logger.js";
import {
  buildWorkspaceServiceLookup,
  type WorkspaceServiceResolverState,
} from "@/lib/workspaceServiceResolver.js";
import { useRemoteWorkspaceSessionStore } from "@/store/remoteWorkspaceSessionStore.js";
import type { WorkspaceTabState } from "@/store/tabStore.js";
import {
  buildWorktreeProjects,
  isRemoteWorktreeUnsupported,
  resolveWorktreeErrorKey,
  type WorktreeErrorKey,
  type WorktreeProject,
} from "@/managed-worktrees/worktreeManagement.js";

export interface WorktreeProjectState {
  project: WorktreeProject;
  worktrees: GitWorktreeInfo[];
  loading: boolean;
  busy: boolean;
  /** 非空时该项目的 worktree 能力不可用：错误码映射到本地化文案。 */
  errorKey: WorktreeErrorKey | null;
  errorDetail: string | null;
  /** 旧 Host / 断连远端等不支持时给出明确原因。 */
  unsupported: boolean;
}

function unsupportedState(
  project: WorktreeProject,
  errorKey: WorktreeErrorKey,
  errorDetail: string | null = null,
): WorktreeProjectState {
  return {
    project,
    worktrees: [],
    loading: false,
    busy: false,
    errorKey,
    errorDetail,
    unsupported: true,
  };
}

export function useManagedWorktrees(workspaceTabs: WorkspaceTabState[]) {
  const baseServices = useBaseWorkspaceServices();
  const sessionsById = useRemoteWorkspaceSessionStore((state) => state.sessionsById);
  const sessionIdByWorkspaceIdentity = useRemoteWorkspaceSessionStore(
    (state) => state.sessionIdByWorkspaceIdentity,
  );
  const sessionIdByWorkspacePath = useRemoteWorkspaceSessionStore(
    (state) => state.sessionIdByWorkspacePath,
  );
  const [knownScopes, setKnownScopes] = useState<
    Array<{ workspacePath: string; workspaceIdentity?: string }>
  >([]);
  const [states, setStates] = useState<WorktreeProjectState[]>([]);
  const [refreshVersion, setRefreshVersion] = useState(0);

  useEffect(() => {
    let active = true;
    void baseServices.zcodeTaskService
      .listKnownWorkspaceScopes()
      .then((scopes) => {
        if (active) setKnownScopes(scopes);
      })
      .catch((error) => {
        logger.warn("[useManagedWorktrees] 枚举已知工作区失败", { error });
      });
    return () => {
      active = false;
    };
  }, [baseServices]);

  const projects = useMemo(
    () =>
      buildWorktreeProjects(
        workspaceTabs.map((tab) => ({
          workspacePath: tab.workspacePath,
          workspaceIdentity: tab.workspaceIdentity,
          label: tab.label,
          remoteTarget: tab.remoteTarget,
          remoteSessionId: tab.remoteSessionId,
        })),
        knownScopes,
      ),
    [knownScopes, workspaceTabs],
  );

  const resolverState = useMemo<WorkspaceServiceResolverState<IServiceAccessor>>(
    () => ({ sessionsById, sessionIdByWorkspaceIdentity, sessionIdByWorkspacePath }),
    [sessionIdByWorkspaceIdentity, sessionIdByWorkspacePath, sessionsById],
  );
  const serviceLookup = useMemo(
    () => buildWorkspaceServiceLookup(projects, baseServices, resolverState),
    [baseServices, projects, resolverState],
  );

  const loadProject = useCallback(
    async (project: WorktreeProject): Promise<WorktreeProjectState> => {
      const resolved = serviceLookup.get(project.key);
      if (!resolved) {
        return unsupportedState(
          project,
          project.remote
            ? "settings.worktrees.error.remoteUnavailable"
            : "settings.worktrees.error.gitFailed",
          project.remote ? null : "Workspace services are unavailable.",
        );
      }
      const gitService = resolved.services.gitService;
      if (!gitService || typeof gitService.listWorktrees !== "function") {
        return unsupportedState(
          project,
          project.remote
            ? "settings.worktrees.error.unsupported"
            : "settings.worktrees.error.gitUnavailable",
        );
      }
      try {
        const result = await gitService.listWorktrees({
          workspacePath: project.workspacePath,
        });
        if (!result.ok) {
          return {
            project,
            worktrees: [],
            loading: false,
            busy: false,
            errorKey: resolveWorktreeErrorKey(result.error),
            errorDetail: result.error?.detail ?? result.error?.message ?? null,
            unsupported: false,
          };
        }
        return {
          project,
          worktrees: result.worktrees,
          loading: false,
          busy: false,
          errorKey: null,
          errorDetail: null,
          unsupported: false,
        };
      } catch (error) {
        logger.warn("[useManagedWorktrees] 读取 worktree 列表失败", {
          workspacePath: project.workspacePath,
          error,
        });
        if (project.remote && isRemoteWorktreeUnsupported(error)) {
          return unsupportedState(project, "settings.worktrees.error.unsupported");
        }
        return {
          project,
          worktrees: [],
          loading: false,
          busy: false,
          errorKey: resolveWorktreeErrorKey(
            error instanceof Error ? { message: error.message } : null,
          ),
          errorDetail: error instanceof Error ? error.message : String(error),
          unsupported: false,
        };
      }
    },
    [serviceLookup],
  );

  useEffect(() => {
    let active = true;
    // 先用现有状态占位显示 loading，再按项目并发读取；不保留已移除项目的陈旧状态。
    setStates((current) => {
      const byKey = new Map(current.map((state) => [state.project.key, state]));
      return projects.map((project) => {
        const existing = byKey.get(project.key);
        return existing
          ? { ...existing, project, loading: true }
          : {
              project,
              worktrees: [],
              loading: true,
              busy: false,
              errorKey: null,
              errorDetail: null,
              unsupported: false,
            };
      });
    });
    void Promise.all(projects.map((project) => loadProject(project))).then((next) => {
      if (active) setStates(next);
    });
    return () => {
      active = false;
    };
  }, [loadProject, projects, refreshVersion]);

  const updateProjectState = useCallback(
    (projectKey: string, updater: (state: WorktreeProjectState) => WorktreeProjectState) => {
      setStates((current) =>
        current.map((state) => (state.project.key === projectKey ? updater(state) : state)),
      );
    },
    [],
  );

  const refreshProject = useCallback(
    async (projectKey: string) => {
      const project = projects.find((candidate) => candidate.key === projectKey);
      if (!project) return;
      updateProjectState(projectKey, (state) => ({
        ...state,
        loading: true,
        busy: true,
        errorKey: null,
        errorDetail: null,
      }));
      const next = await loadProject(project);
      updateProjectState(projectKey, (state) => ({
        ...state,
        ...next,
        project,
        busy: false,
        loading: false,
      }));
    },
    [loadProject, projects, updateProjectState],
  );

  const runAction = useCallback(
    async (
      projectKey: string,
      action: (
        gitService: IServiceAccessor["gitService"],
        project: WorktreeProject,
      ) => Promise<{ ok: boolean; errorKey: WorktreeErrorKey | null; detail?: string | null }>,
    ): Promise<{ ok: boolean; errorKey: WorktreeErrorKey | null; detail: string | null }> => {
      const project = projects.find((candidate) => candidate.key === projectKey);
      const resolved = project ? serviceLookup.get(project.key) : undefined;
      if (!project || !resolved?.services.gitService) {
        return {
          ok: false,
          errorKey: project?.remote
            ? "settings.worktrees.error.unsupported"
            : "settings.worktrees.error.gitUnavailable",
          detail: null,
        };
      }
      updateProjectState(projectKey, (state) => ({ ...state, busy: true }));
      try {
        const result = await action(resolved.services.gitService, project);
        if (result.ok) {
          await refreshProject(projectKey);
          return { ok: true, errorKey: null, detail: null };
        }
        const errorKey =
          project.remote && isRemoteWorktreeUnsupported(result.errorKey)
            ? "settings.worktrees.error.unsupported"
            : result.errorKey;
        updateProjectState(projectKey, (state) => ({ ...state, busy: false }));
        return { ok: false, errorKey, detail: result.detail ?? null };
      } catch (error) {
        updateProjectState(projectKey, (state) => ({ ...state, busy: false }));
        return {
          ok: false,
          errorKey:
            project.remote && isRemoteWorktreeUnsupported(error)
              ? "settings.worktrees.error.unsupported"
              : resolveWorktreeErrorKey(error instanceof Error ? { message: error.message } : null),
          detail: error instanceof Error ? error.message : String(error),
        };
      }
    },
    [projects, refreshProject, serviceLookup, updateProjectState],
  );

  const createWorktree = useCallback(
    async (projectKey: string, params: { branchName?: string; name?: string; startPoint?: string }) =>
      await runAction(projectKey, async (gitService, project) => {
        if (typeof gitService.createWorktree !== "function") {
          return {
            ok: false,
            errorKey: project.remote
              ? ("settings.worktrees.error.unsupported" as const)
              : ("settings.worktrees.error.gitUnavailable" as const),
            detail: null,
          };
        }
        const result = await gitService.createWorktree({
          workspacePath: project.workspacePath,
          ...(params.branchName?.trim() ? { branchName: params.branchName.trim() } : {}),
          ...(params.name?.trim() ? { name: params.name.trim() } : {}),
          ...(params.startPoint?.trim() ? { startPoint: params.startPoint.trim() } : {}),
        });
        return {
          ok: result.ok,
          errorKey: result.ok ? null : resolveWorktreeErrorKey(result.error),
          detail: result.error?.detail ?? result.error?.message ?? null,
        };
      }),
    [runAction],
  );

  const removeWorktree = useCallback(
    async (projectKey: string, worktreePath: string, force = false) =>
      await runAction(projectKey, async (gitService, project) => {
        if (typeof gitService.removeWorktree !== "function") {
          return {
            ok: false,
            errorKey: project.remote
              ? ("settings.worktrees.error.unsupported" as const)
              : ("settings.worktrees.error.gitUnavailable" as const),
            detail: null,
          };
        }
        const result = await gitService.removeWorktree({
          workspacePath: project.workspacePath,
          worktreePath,
          ...(force ? { force: true } : {}),
        });
        return {
          ok: result.ok,
          errorKey: result.ok ? null : resolveWorktreeErrorKey(result.error),
          detail: result.error?.detail ?? result.error?.message ?? null,
        };
      }),
    [runAction],
  );

  const pruneWorktrees = useCallback(
    async (projectKey: string) =>
      await runAction(projectKey, async (gitService, project) => {
        if (typeof gitService.pruneWorktrees !== "function") {
          return {
            ok: false,
            errorKey: project.remote
              ? ("settings.worktrees.error.unsupported" as const)
              : ("settings.worktrees.error.gitUnavailable" as const),
            detail: null,
          };
        }
        const result = await gitService.pruneWorktrees({
          workspacePath: project.workspacePath,
        });
        return {
          ok: result.ok,
          errorKey: result.ok ? null : resolveWorktreeErrorKey(result.error),
          detail: result.error?.detail ?? null,
        };
      }),
    [runAction],
  );

  const refresh = useCallback(() => setRefreshVersion((version) => version + 1), []);

  return {
    projects,
    states,
    refresh,
    refreshProject,
    createWorktree,
    removeWorktree,
    pruneWorktrees,
  };
}
