import { useCallback, useEffect, useRef, useState } from "react";
import { ProjectionFreshnessGuard } from "@/api-doc-share/docShareConcurrency.js";
import type {
  ApiDocShareFileCandidate,
  ApiDocShareProjectView,
  ApiDocShareResult,
  ApiDocShareServerSettings,
  ApiDocShareStateView,
} from "@zcode/services";
import { useOptionalBaseWorkspaceServices } from "@/hooks/useWorkspaceServices.js";
import { logger } from "@/logger.js";

export interface UseApiDocShareResult {
  available: boolean;
  state: ApiDocShareStateView | null;
  loading: boolean;
  busy: boolean;
  loadError: string | null;
  refresh: (options?: { silent?: boolean }) => Promise<void>;
  updateSettings: (
    input: Partial<ApiDocShareServerSettings>,
  ) => Promise<ApiDocShareResult<ApiDocShareStateView>>;
  startServer: () => Promise<ApiDocShareResult<ApiDocShareStateView>>;
  stopServer: () => Promise<ApiDocShareResult<ApiDocShareStateView>>;
  addProject: (rootDir: string) => Promise<ApiDocShareResult<ApiDocShareProjectView>>;
  removeProject: (projectKey: string) => Promise<ApiDocShareResult<ApiDocShareStateView>>;
  setProjectDocs: (
    projectKey: string,
    selectedPaths: string[],
  ) => Promise<ApiDocShareResult<ApiDocShareStateView>>;
  setIgnoredDirs: (
    projectKey: string,
    ignoredDirs: string[],
  ) => Promise<ApiDocShareResult<ApiDocShareStateView>>;
  listProjectFiles: (
    projectKey: string,
  ) => Promise<ApiDocShareResult<{ files: ApiDocShareFileCandidate[]; truncated: boolean }>>;
}

/**
 * 接口文档局域网共享设置 hook：固定走 base/本地 Host 服务，不受当前激活远端 workspace 影响。
 * UI 只保存 getState 投影；每次写命令后用服务端返回的最新快照替换本地状态。
 */
export function useApiDocShare(): UseApiDocShareResult {
  const service = useOptionalBaseWorkspaceServices()?.apiDocShareService ?? null;
  const [state, setState] = useState<ApiDocShareStateView | null>(null);
  const [loading, setLoading] = useState(false);
  const [busyCount, setBusyCount] = useState(0);
  const [loadError, setLoadError] = useState<string | null>(null);
  const guardRef = useRef<ProjectionFreshnessGuard | null>(null);
  if (!guardRef.current) guardRef.current = new ProjectionFreshnessGuard();
  const busy = busyCount > 0;

  const refresh = useCallback(
    async (options?: { silent?: boolean }) => {
      if (!service) {
        setState(null);
        return;
      }
      const read = guardRef.current!.beginRead();
      if (!options?.silent) setLoading(true);
      try {
        const next = await service.getState();
        // 读期间若用户发起了写操作，这个快照已经过时，丢弃防止把新勾选“倒回”旧状态。
        if (!read.shouldApply()) return;
        setState(next);
        setLoadError(null);
      } catch (error) {
        const message = error instanceof Error ? error.message : String(error);
        logger.warn("[useApiDocShare] 读取共享状态失败", { error: message });
        if (!options?.silent && read.shouldApply()) setLoadError(message);
      } finally {
        if (!options?.silent) setLoading(false);
      }
    },
    [service],
  );

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const runStateAction = useCallback(
    async (
      task: (() => Promise<ApiDocShareResult<ApiDocShareStateView>>) | null,
    ): Promise<ApiDocShareResult<ApiDocShareStateView>> => {
      if (!task) {
        return { ok: false, reason: "not-found", message: "Host does not support API doc share" };
      }
      const version = guardRef.current!.beginMutation();
      setBusyCount((count) => count + 1);
      try {
        const result = await task();
        if (guardRef.current!.shouldApplyMutation(version)) {
          if (result.ok) setState(result.value);
          else if (result.state) setState(result.state);
        }
        return result;
      } catch (error) {
        const message = error instanceof Error ? error.message : String(error);
        logger.warn("[useApiDocShare] 共享操作失败", { error: message });
        return { ok: false, reason: "io-error", message };
      } finally {
        setBusyCount((count) => Math.max(0, count - 1));
      }
    },
    [],
  );

  const updateSettings = useCallback(
    (input: Partial<ApiDocShareServerSettings>) =>
      runStateAction(service ? () => service.updateServerSettings(input) : null),
    [runStateAction, service],
  );
  const startServer = useCallback(
    () => runStateAction(service ? () => service.startServer() : null),
    [runStateAction, service],
  );
  const stopServer = useCallback(
    () => runStateAction(service ? () => service.stopServer() : null),
    [runStateAction, service],
  );
  const removeProject = useCallback(
    (projectKey: string) =>
      runStateAction(service ? () => service.removeProject({ projectKey }) : null),
    [runStateAction, service],
  );
  const setProjectDocs = useCallback(
    (projectKey: string, selectedPaths: string[]) =>
      runStateAction(service ? () => service.setProjectDocs({ projectKey, selectedPaths }) : null),
    [runStateAction, service],
  );
  const setIgnoredDirs = useCallback(
    (projectKey: string, ignoredDirs: string[]) =>
      runStateAction(service ? () => service.setIgnoredDirs({ projectKey, ignoredDirs }) : null),
    [runStateAction, service],
  );

  const addProject = useCallback(
    async (rootDir: string): Promise<ApiDocShareResult<ApiDocShareProjectView>> => {
      if (!service)
        return { ok: false, reason: "not-found", message: "Host does not support API doc share" };
      const version = guardRef.current!.beginMutation();
      setBusyCount((count) => count + 1);
      try {
        const result = await service.addProject({ rootDir });
        if (result.ok) {
          const next = await service.getState();
          if (guardRef.current!.shouldApplyMutation(version)) setState(next);
        }
        return result;
      } catch (error) {
        const message = error instanceof Error ? error.message : String(error);
        logger.warn("[useApiDocShare] 添加共享项目失败", { error: message });
        return { ok: false, reason: "io-error", message };
      } finally {
        setBusyCount((count) => Math.max(0, count - 1));
      }
    },
    [service],
  );

  const listProjectFiles = useCallback(
    async (projectKey: string) => {
      if (!service) {
        return {
          ok: false as const,
          reason: "not-found" as const,
          message: "Host does not support API doc share",
        };
      }
      try {
        return await service.listProjectFiles({ projectKey });
      } catch (error) {
        return {
          ok: false as const,
          reason: "io-error" as const,
          message: error instanceof Error ? error.message : String(error),
        };
      }
    },
    [service],
  );

  return {
    available: service !== null,
    state,
    loading,
    busy,
    loadError,
    refresh,
    updateSettings,
    startServer,
    stopServer,
    addProject,
    removeProject,
    setProjectDocs,
    setIgnoredDirs,
    listProjectFiles,
  };
}
