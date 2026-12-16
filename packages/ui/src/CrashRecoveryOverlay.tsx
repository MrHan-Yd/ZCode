import { useCallback, useEffect, useState } from "react";
import { RefreshCw, TriangleAlert } from "lucide-react";
import { DesktopCommandIds, type RendererCrashInfo } from "@zcode/shared";
import { Button } from "@/components/ui/button.js";
import { usePlatform } from "@/hooks/usePlatform.js";
import { useZCodeIntl } from "@/i18n/IntlProvider.js";
import { logger } from "@/logger.js";

function crashReasonKey(info: RendererCrashInfo): string {
  switch (info.reason) {
    case "oom":
      return "crashRecovery.cause.oom";
    case "killed":
      return "crashRecovery.cause.killed";
    case "launch-failed":
      return "crashRecovery.cause.launchFailed";
    case "integrity-failure":
      return "crashRecovery.cause.integrity";
    case "abnormal-exit":
      return "crashRecovery.cause.abnormalExit";
    case "crashed":
      return "crashRecovery.cause.crashed";
    default:
      return "crashRecovery.cause.unknown";
  }
}

/**
 * 崩溃后恢复提示：main 在 renderer 异常退出后重载窗口，并由 IPC 提供瞬态崩溃原因。
 * 组件不承载业务状态，只提供「重启 ZCode」与关闭入口。
 */
export function CrashRecoveryOverlay() {
  const platform = usePlatform();
  const { intl } = useZCodeIntl();
  const [crash, setCrash] = useState<RendererCrashInfo | null>(null);
  const [restarting, setRestarting] = useState(false);

  useEffect(() => {
    let active = true;
    const getInfo = platform.getRecoverableRendererCrash;
    if (!getInfo) return;
    void getInfo()
      .then((info) => {
        if (active && info) setCrash(info);
      })
      .catch((error) => {
        logger.warn("[CrashRecoveryOverlay] 读取崩溃信息失败", { error });
      });
    return () => {
      active = false;
    };
  }, [platform]);

  const handleRestart = useCallback(async () => {
    if (restarting) return;
    setRestarting(true);
    try {
      if (platform.restartAppAfterCrash) {
        await platform.restartAppAfterCrash();
      } else {
        await platform.executeDesktopCommand(DesktopCommandIds.RestartAfterCrash);
      }
    } catch (error) {
      logger.error("[CrashRecoveryOverlay] 重启应用失败", { error });
      setRestarting(false);
    }
  }, [platform, restarting]);

  const handleDismiss = useCallback(() => {
    setCrash(null);
    void platform.dismissRecoverableRendererCrash?.().catch((error) => {
      logger.warn("[CrashRecoveryOverlay] 清除崩溃信息失败", { error });
    });
  }, [platform]);

  if (!crash) return null;

  return (
    <div
      role="alertdialog"
      aria-modal="true"
      aria-labelledby="crash-recovery-title"
      className="fixed inset-0 z-[10000] flex items-center justify-center bg-background/85 p-4 backdrop-blur-sm"
    >
      <div className="flex w-full max-w-md flex-col gap-4 rounded-xl border border-border bg-card p-5 shadow-xl">
        <div className="flex items-start gap-3">
          <TriangleAlert className="mt-0.5 size-5 shrink-0 text-warning" />
          <div className="min-w-0 flex-1">
            <h2 id="crash-recovery-title" className="text-ui-lg font-medium text-foreground">
              {intl.formatMessage({ id: "crashRecovery.title" })}
            </h2>
            <p className="mt-1 text-ui-base text-foreground-subtle">
              {intl.formatMessage({ id: "crashRecovery.description" })}
            </p>
          </div>
        </div>
        <div className="rounded-lg bg-surface px-3 py-2 text-ui-base text-foreground-subtle">
          <div>{intl.formatMessage({ id: crashReasonKey(crash) })}</div>
          {crash.exitCode !== undefined ? (
            <div className="mt-1 font-mono text-ui-xs text-foreground-subtlest">
              {intl.formatMessage(
                { id: "crashRecovery.exitCode" },
                { code: String(crash.exitCode), reason: crash.reason },
              )}
            </div>
          ) : (
            <div className="mt-1 font-mono text-ui-xs text-foreground-subtlest">{crash.reason}</div>
          )}
        </div>
        <div className="flex flex-wrap items-center justify-end gap-2">
          <Button type="button" variant="ghost" onClick={handleDismiss} disabled={restarting}>
            {intl.formatMessage({ id: "crashRecovery.dismiss" })}
          </Button>
          <Button type="button" onClick={() => void handleRestart()} disabled={restarting}>
            <RefreshCw className={restarting ? "size-4 animate-spin" : "size-4"} />
            {intl.formatMessage({
              id: restarting ? "crashRecovery.restarting" : "crashRecovery.restart",
            })}
          </Button>
        </div>
      </div>
    </div>
  );
}
