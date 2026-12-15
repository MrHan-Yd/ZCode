import { useEffect, useState } from "react";
import type { GitRepositorySummary } from "@zcode/shared";
import { GitActionMenu } from "@/GitActionMenu.js";
import { useWorkspaceServices } from "@/hooks/useWorkspaceServices.js";
import { formatWorkspaceContextPath } from "@/WorkspaceHeaderSections/workspaceContextPathFormat.js";

export function WorkspaceContextPath({
  workspacePath,
  workspaceIdentity,
  remoteSessionId,
  gitSummary,
  onRefreshGit,
}: {
  workspacePath: string;
  workspaceIdentity?: string;
  remoteSessionId?: string;
  /** workspace/file tree 上下文快捷提交入口；复用顶部 Git 面板同一份 summary 与刷新动作。 */
  gitSummary?: GitRepositorySummary;
  onRefreshGit?: () => void;
}) {
  const { systemService } = useWorkspaceServices(workspacePath, remoteSessionId, workspaceIdentity);
  const [home, setHome] = useState<{ service: typeof systemService; path: string } | null>(null);
  useEffect(() => {
    let disposed = false;
    // 路径缩写必须使用当前 workspace 的主机信息，不能把本机 home 套到远程路径上。
    void systemService.info().then(
      (info) => {
        if (!disposed) setHome({ service: systemService, path: info.homedir });
      },
      () => {},
    );
    return () => {
      disposed = true;
    };
  }, [systemService]);
  return (
    <span
      data-workspace-context-path=""
      className="min-w-0 break-words text-ui-sm font-normal text-foreground-subtle [overflow-wrap:anywhere]"
    >
      <span className="inline">
        {formatWorkspaceContextPath(
          workspacePath,
          home?.service === systemService ? home.path : undefined,
        )}
      </span>
      {gitSummary?.isRepository && onRefreshGit ? (
        <span className="mt-1 block">
          <GitActionMenu
            workspacePath={gitSummary.repoRoot || workspacePath}
            workspaceIdentity={workspaceIdentity}
            gitSummary={gitSummary}
            onRefreshGit={onRefreshGit}
          />
        </span>
      ) : null}
    </span>
  );
}
