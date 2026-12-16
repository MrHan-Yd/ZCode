import { useCallback, useEffect, useState } from "react";
import { ChevronDown, GitBranch } from "lucide-react";
import type { GitWorktreeInfo } from "@zcode/shared";
import { Button } from "@/components/ui/button.js";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu.js";
import { useZCodeIntl } from "@/i18n/IntlProvider.js";
import { useWorkspaceServices } from "@/hooks/useWorkspaceServices.js";
import { selectLinkedWorktrees } from "@/managed-worktrees/worktreeManagement.js";
import { logger } from "@/logger.js";

/**
 * 新任务/草稿 composer 的 worktree 工作目录选择器。
 * 只列出当前项目已存在的链接 worktree；选择后走既有 workspace/draft 创建路径。
 */
export function WorktreeComposerControls({
  workspacePath,
  workspaceIdentity,
  remoteSessionId,
  onSelectWorktree,
}: {
  workspacePath: string;
  workspaceIdentity?: string;
  remoteSessionId?: string;
  onSelectWorktree: (worktree: GitWorktreeInfo) => void;
}) {
  const { intl } = useZCodeIntl();
  const services = useWorkspaceServices(workspacePath, remoteSessionId, workspaceIdentity);
  const [worktrees, setWorktrees] = useState<GitWorktreeInfo[]>([]);
  const isRemote = Boolean(workspaceIdentity?.trim() || remoteSessionId?.trim());

  const refresh = useCallback(async () => {
    if (isRemote) {
      setWorktrees([]);
      return;
    }
    const gitService = services.gitService;
    if (!gitService || typeof gitService.listWorktrees !== "function") {
      setWorktrees([]);
      return;
    }
    try {
      const result = await gitService.listWorktrees({ workspacePath });
      setWorktrees(result.ok ? selectLinkedWorktrees(result.worktrees) : []);
    } catch (error) {
      logger.debug("[WorktreeComposerControls] 读取 worktree 失败", { error });
      setWorktrees([]);
    }
  }, [isRemote, services.gitService, workspacePath]);

  useEffect(() => {
    let active = true;
    if (isRemote) return;
    const gitService = services.gitService;
    if (!gitService || typeof gitService.listWorktrees !== "function") return;
    void gitService
      .listWorktrees({ workspacePath })
      .then((result) => {
        if (active) setWorktrees(result.ok ? selectLinkedWorktrees(result.worktrees) : []);
      })
      .catch((error) => {
        logger.debug("[WorktreeComposerControls] 读取 worktree 失败", { error });
        if (active) setWorktrees([]);
      });
    return () => {
      active = false;
    };
  }, [isRemote, services.gitService, workspacePath]);

  if (isRemote || worktrees.length === 0) return null;

  return (
    <DropdownMenu onOpenChange={(open) => open && void refresh()}>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="h-7 gap-1 px-1.5 text-foreground-subtle hover:text-foreground"
          aria-label={intl.formatMessage({ id: "composer.worktrees.trigger" })}
        >
          <GitBranch className="size-3.5" />
          <span className="max-w-32 truncate">
            {intl.formatMessage({ id: "composer.worktrees.trigger" })}
          </span>
          <ChevronDown className="size-3" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-64">
        <DropdownMenuLabel>
          {intl.formatMessage({ id: "composer.worktrees.trigger" })}
        </DropdownMenuLabel>
        {worktrees.map((worktree) => (
          <DropdownMenuItem
            key={worktree.path}
            disabled={worktree.isMissing}
            onSelect={() => onSelectWorktree(worktree)}
          >
            <GitBranch className="size-4 text-foreground-subtle" />
            <div className="min-w-0 flex-1">
              <div className="truncate text-ui-base">
                {worktree.branchName || worktree.path}
              </div>
              <div className="truncate font-mono text-ui-xs text-foreground-subtlest">
                {worktree.path}
              </div>
            </div>
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
