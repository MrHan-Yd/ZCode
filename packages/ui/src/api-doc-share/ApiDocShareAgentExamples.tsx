import { useMemo, useState } from "react";
import { Check, Copy } from "lucide-react";
import { useZCodeIntl } from "@/i18n/IntlProvider.js";
import { cn } from "@/components/lib/utils.js";
import { toast } from "@/components/ui/toast.js";
import { buildAgentConnectExamples, copyTextToClipboard } from "./apiDocShareHelpers.js";

interface ApiDocShareAgentExamplesProps {
  url: string;
  projectLabel: string;
  tokenEnabled: boolean;
}

/** 常见 Agent 连接示例面板（由父级互斥折叠按钮控制展开），切换客户端并一键复制。 */
export function ApiDocShareAgentExamples({
  url,
  projectLabel,
  tokenEnabled,
}: ApiDocShareAgentExamplesProps) {
  const { intl } = useZCodeIntl();
  const t = (id: string) => intl.formatMessage({ id });
  const examples = useMemo(
    () => buildAgentConnectExamples({ url, projectLabel, tokenEnabled }),
    [projectLabel, tokenEnabled, url],
  );
  const [activeId, setActiveId] = useState(examples[0]!.id);
  const [copied, setCopied] = useState(false);

  const active = examples.find((item) => item.id === activeId) ?? examples[0]!;

  const handleCopy = async () => {
    const ok = await copyTextToClipboard(active.code);
    if (!ok) {
      toast(t("settings.apiDocShare.copy.failed"));
      return;
    }
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <div className="space-y-2 rounded-lg border border-border bg-background-alt/30 p-2.5 motion-safe:animate-in motion-safe:fade-in-0 motion-safe:duration-150">
      <div className="flex flex-wrap gap-1">
        {examples.map((item) => (
          <button
            key={item.id}
            type="button"
            onClick={() => setActiveId(item.id)}
            className={cn(
              "rounded-md px-2 py-0.5 text-ui-xs transition-colors duration-200",
              item.id === active.id
                ? "bg-accent font-medium text-accent-foreground shadow-xs"
                : "text-foreground-subtle hover:bg-muted hover:text-foreground",
            )}
          >
            {item.title}
          </button>
        ))}
      </div>
      {/* key 随标签变化触发重挂载播放淡入下滑过渡；代码框固定 h-36 避免切标签时面板高度跳变。 */}
      <div
        key={active.id}
        className="space-y-2 motion-safe:animate-in motion-safe:fade-in-0 motion-safe:slide-in-from-top-1 motion-safe:duration-200"
      >
        <p className="text-ui-xs text-foreground-subtle">{t(active.hintKey)}</p>
        <div className="relative">
          <pre className="h-36 overflow-auto whitespace-pre-wrap break-all rounded bg-muted p-2 pr-10 font-mono text-ui-xs text-foreground">
            {active.code}
          </pre>
          <button
            type="button"
            onClick={() => void handleCopy()}
            title={t("settings.apiDocShare.copy.config")}
            aria-label={t("settings.apiDocShare.copy.config")}
            data-testid="agent-example-copy-button"
            className={cn(
              "absolute right-1.5 top-1.5 flex size-6 items-center justify-center rounded-md border shadow-xs transition-colors",
              copied
                ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400"
                : "border-border bg-background/90 text-foreground-subtle hover:bg-background hover:text-foreground",
            )}
          >
            {copied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
          </button>
        </div>
      </div>
      <p className="text-ui-xs text-foreground-subtle">
        {tokenEnabled
          ? t("workspace.apiDocShare.examples.tokenNote")
          : t("workspace.apiDocShare.examples.tip")}
      </p>
    </div>
  );
}
