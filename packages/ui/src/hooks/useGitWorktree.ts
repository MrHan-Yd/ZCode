import { useCallback, useMemo } from "react";
import type {
  GitRepositoryRequest,
  GitWorktreeCreateRequest,
  GitWorktreeCreateResult,
  GitWorktreeInfo,
  GitWorktreeMutationResult,
  GitWorktreeRemoveRequest,
  GitWorktreeSuggestion,
} from "@zcode/shared";
import { useWorkspaceServices } from "@/hooks/useWorkspaceServices.js";

export interface GitWorktreeScope {
  workspacePath: string;
  workspaceIdentity?: string | null;
  remoteSessionId?: string | null;
  remoteTarget?: unknown;
}

export interface GitWorktreeActions {
  suggest(params?: GitRepositoryRequest): Promise<GitWorktreeSuggestion>;
  list(params?: GitRepositoryRequest): Promise<GitWorktreeInfo[]>;
  create(params?: Omit<GitWorktreeCreateRequest, "workspacePath">): Promise<GitWorktreeCreateResult>;
  remove(params: Omit<GitWorktreeRemoveRequest, "workspacePath">): Promise<GitWorktreeMutationResult>;
  prune(): Promise<GitWorktreeMutationResult>;
}

/**
 * Worktree 操作必须打到当前 workspace 的 Host：远程 workspace 的 worktree 在远端机器上。
 * UI 不缓存 worktree 事实，每次以服务返回为准。
 */
export function useGitWorktree(scope: GitWorktreeScope): GitWorktreeActions {
  const services = useWorkspaceServices(
    scope.workspacePath,
    scope.remoteSessionId,
    scope.workspaceIdentity,
    scope.remoteTarget,
  );
  const service = services.gitWorktreeService;
  const request = useMemo<GitRepositoryRequest>(
    () => ({ workspacePath: scope.workspacePath }),
    [scope.workspacePath],
  );

  return useMemo(
    () => ({
      async suggest(params = request) {
        return await service.suggest(params);
      },
      async list(params = request) {
        return await service.list(params);
      },
      async create(params = {}) {
        return await service.create({ ...request, ...params });
      },
      async remove(params) {
        return await service.remove({ ...request, ...params });
      },
      async prune() {
        return await service.prune(request);
      },
    }),
    [request, service],
  );
}

/** 供事件处理器使用的稳定回调版本（避免把 actions 对象放进依赖数组）。 */
export function useCreateGitWorktree(scope: GitWorktreeScope) {
  const { create } = useGitWorktree(scope);
  return useCallback(
    (params?: Omit<GitWorktreeCreateRequest, "workspacePath">) => create(params),
    [create],
  );
}
