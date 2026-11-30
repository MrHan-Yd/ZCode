import { useCallback, useEffect, useRef, useState } from "react";
import type { GithubChangeRequestListResult } from "@zcode/shared";
import { useWorkspaceServices } from "@/hooks/useWorkspaceServices.js";
import { logger } from "@/logger.js";

export interface GithubChangeRequestScope {
  workspacePath: string;
  workspaceIdentity?: string | null;
  remoteSessionId?: string | null;
  remoteTarget?: unknown;
}

export type GithubChangeRequestState =
  | { status: "loading" }
  | { status: "ready"; result: GithubChangeRequestListResult }
  | { status: "error"; message: string };

export interface GithubChangeRequestView {
  state: GithubChangeRequestState;
  refresh(): Promise<void>;
}

/**
 * 变更请求是只读查询：每次打开/刷新都重新问 Host，UI 只保留当前视图状态。
 * 服务本身把 gh 不可用编码为 available=false，不抛错；这里只兜住 RPC/断连异常。
 */
export function useGithubChangeRequest(
  scope: GithubChangeRequestScope,
  enabled = true,
): GithubChangeRequestView {
  const services = useWorkspaceServices(
    scope.workspacePath,
    scope.remoteSessionId,
    scope.workspaceIdentity,
    scope.remoteTarget,
  );
  const service = services.githubChangeRequestService;
  const [state, setState] = useState<GithubChangeRequestState>({ status: "loading" });
  const requestSeq = useRef(0);

  const refresh = useCallback(async () => {
    const seq = ++requestSeq.current;
    setState({ status: "loading" });
    try {
      const result = await service.list({ workspacePath: scope.workspacePath });
      if (seq !== requestSeq.current) return;
      setState({ status: "ready", result });
    } catch (error) {
      if (seq !== requestSeq.current) return;
      const message = error instanceof Error ? error.message : String(error);
      logger.warn("[change-request] 读取失败", { error: message });
      setState({ status: "error", message });
    }
  }, [scope.workspacePath, service]);

  useEffect(() => {
    if (!enabled) return;
    void refresh();
    return () => {
      requestSeq.current += 1;
    };
  }, [enabled, refresh]);

  return { state, refresh };
}
