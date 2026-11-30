import { useEffect, useState } from "react";
import { GitBranch } from "lucide-react";
import { TID_V4_COMPOSER_WORKTREE_TOGGLE } from "@zcode/shared";
import { Button } from "@/components/ui/button.js";
import { ControlHintTooltip } from "@/ControlHintTooltip.js";
import { useZCodeIntl } from "@/i18n/IntlProvider.js";
import { useGitWorktree } from "@/hooks/useGitWorktree.js";
import { logger } from "@/logger.js";

export interface V4ComposerWorktreeControlProps {
  workspacePath: string;
  workspaceIdentity?: string | null;
  remoteSessionId?: string | null;
  enabled: boolean;
  disabled?: boolean;
  onEnabledChange(enabled: boolean): void;
}

/**
 * 草稿态 Worktree 开关。
 *
 * 可见性由 Host 的真实 worktree 列表决定：非 Git 工作区 `worktree list` 为空，不渲染入口。
 * 这里只做入口与提示，不创建 worktree；创建在发送首条消息前由 SessionPane 触发。
 */
export function V4ComposerWorktreeControl({
  workspacePath,
  workspaceIdentity,
  remoteSessionId,
  enabled,
  disabled,
  onEnabledChange,
}: V4ComposerWorktreeControlProps) {
  const { intl } = useZCodeIntl();
  const worktree = useGitWorktree({ workspacePath, workspaceIdentity, remoteSessionId });
  const [available, setAvailable] = useState(false);
  const [pathPreview, setPathPreview] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    void (async () => {
      try {
        const list = await worktree.list();
        if (cancelled) return;
        if (list.length === 0) {
          setAvailable(false);
          return;
        }
        setAvailable(true);
        const suggestion = await worktree.suggest();
        if (!cancelled) setPathPreview(suggestion.path);
      } catch (error) {
        if (cancelled) return;
        logger.warn("[worktree] 读取 worktree 能力失败", {
          error: error instanceof Error ? error.message : String(error),
        });
        setAvailable(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [worktree]);

  if (!available) {
    return null;
  }

  const label = intl.formatMessage({
    id: enabled ? "chat.composer.worktreeOn" : "chat.composer.worktree",
  });
  const hint = enabled
    ? intl.formatMessage({ id: "chat.composer.worktreeHintOn" }, { path: pathPreview ?? "" })
    : intl.formatMessage({ id: "chat.composer.worktreeHint" });

  return (
    <ControlHintTooltip title={hint}>
      <Button
        type="button"
        variant={enabled ? "secondary" : "ghost"}
        size="sm"
        aria-pressed={enabled}
        disabled={disabled}
        data-testid={TID_V4_COMPOSER_WORKTREE_TOGGLE}
        onClick={() => onEnabledChange(!enabled)}
      >
        <GitBranch className="size-4" />
        <span>{label}</span>
      </Button>
    </ControlHintTooltip>
  );
}
