import { GitPullRequest } from "lucide-react";
import { TID_CHANGE_REQUEST_ENTRY } from "@zcode/shared";
import { Button } from "@/components/ui/button.js";
import { ControlHintTooltip } from "@/ControlHintTooltip.js";
import { useZCodeIntl } from "@/i18n/IntlProvider.js";

/**
 * 会话标题栏的「变更请求」入口。
 *
 * 只表达打开/收起意图；面板数据由 ChangeRequestPane 从 workspace Host 查询。
 * 可见性由宿主的 Git 仓库事实决定（非 Git 会话不渲染）。
 */
export function WorkspaceChangeRequestEntry({
  open,
  onToggle,
}: {
  open: boolean;
  onToggle: () => void;
}) {
  const { intl } = useZCodeIntl();
  const label = intl.formatMessage({ id: "changeRequest.title" });
  return (
    <ControlHintTooltip title={label} side="bottom">
      <Button
        type="button"
        variant="ghost"
        size="icon-md"
        data-testid={TID_CHANGE_REQUEST_ENTRY}
        aria-label={label}
        aria-expanded={open}
        className="relative [app-region:no-drag]"
        onClick={onToggle}
      >
        <GitPullRequest className="size-4" />
      </Button>
    </ControlHintTooltip>
  );
}
