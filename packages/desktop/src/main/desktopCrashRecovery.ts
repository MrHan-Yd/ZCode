// 渲染进程崩溃后的恢复编排：main 只保存瞬态崩溃事实（按 webContents id），
// 重载渲染进程后由恢复界面读取并展示原因；不承载任何 task/session 业务状态。
import { app, dialog, type BrowserWindow, type WebContents } from "electron";
import type { RendererCrashInfo } from "@zcode/shared";
import { buildRendererCrashInfo, isRecoverableRendererCrash } from "@zcode/shared";

/** 滑动窗口内允许自动 reload 的上限，防止启动期连续崩溃进入无限拉起循环。 */
export const MAX_AUTO_RELOADS_IN_WINDOW = 2;
export const AUTO_RELOAD_WINDOW_MS = 30_000;
const NON_RELOADABLE_CRASH_REASONS = new Set(["launch-failed", "integrity-failure"]);

const crashInfoByWebContentsId = new Map<number, RendererCrashInfo>();
const reloadTimestampsByWebContentsId = new Map<number, number[]>();
let restartRequested = false;

export interface CrashRecoveryLogger {
  info: (...args: unknown[]) => void;
  warn: (...args: unknown[]) => void;
  error: (...args: unknown[]) => void;
}

export function recordRendererCrash(
  webContentsId: number,
  details: { reason?: unknown; exitCode?: unknown },
  now = Date.now(),
): RendererCrashInfo {
  const info = buildRendererCrashInfo({
    reason: details.reason,
    exitCode: details.exitCode,
    at: now,
  });
  crashInfoByWebContentsId.set(webContentsId, info);
  return info;
}

export function getRendererCrashInfo(webContentsId: number): RendererCrashInfo | null {
  return crashInfoByWebContentsId.get(webContentsId) ?? null;
}

export function dismissRendererCrashInfo(webContentsId: number): void {
  crashInfoByWebContentsId.delete(webContentsId);
}

export function forgetRendererCrashInfo(webContentsId: number): void {
  crashInfoByWebContentsId.delete(webContentsId);
  reloadTimestampsByWebContentsId.delete(webContentsId);
}

/** 判定本次崩溃是否允许自动 reload（时间窗内限流，且排除启动/完整性致命错误）。 */
export function shouldAutoReloadAfterRendererCrash(
  webContentsId: number,
  reason: string,
  now = Date.now(),
): boolean {
  if (NON_RELOADABLE_CRASH_REASONS.has(reason)) return false;
  const recent = (reloadTimestampsByWebContentsId.get(webContentsId) ?? []).filter(
    (timestamp) => now - timestamp <= AUTO_RELOAD_WINDOW_MS,
  );
  if (recent.length >= MAX_AUTO_RELOADS_IN_WINDOW) {
    reloadTimestampsByWebContentsId.set(webContentsId, recent);
    return false;
  }
  recent.push(now);
  reloadTimestampsByWebContentsId.set(webContentsId, recent);
  return true;
}

/**
 * 处理主业务窗口的 render-process-gone：记录原因并在未触发熔断时重载该窗口的 renderer，
 * 让新 renderer 启动后能读取崩溃信息并渲染恢复提示。返回是否进入自动恢复流程。
 */
export function handleRendererProcessGone(
  win: BrowserWindow,
  details: { reason?: unknown; exitCode?: unknown },
  logger: CrashRecoveryLogger,
  now = Date.now(),
): boolean {
  if (!isRecoverableRendererCrash(details)) return false;
  if (win.isDestroyed()) return false;
  const webContentsId = win.webContents.id;
  const info = recordRendererCrash(webContentsId, details, now);
  if (!shouldAutoReloadAfterRendererCrash(webContentsId, info.reason, now)) {
    logger.error("[crash-recovery] renderer crash circuit breaker tripped, halting auto-reload", {
      reason: info.reason,
      exitCode: info.exitCode,
      webContentsId,
    });
    // 连续崩溃或启动致命错误停止自动 reload，改用原生弹窗提供重启或退出，避免无限崩溃循环。
    void dialog
      ?.showMessageBox(win, {
        type: "error",
        buttons: ["Restart ZCode", "Close"],
        defaultId: 0,
        cancelId: 1,
        message: "Renderer process crashed repeatedly",
        detail: `Reason: ${info.reason} (exitCode=${info.exitCode})`,
      })
      .then((result) => {
        if (result.response === 0) restartAppAfterCrash(logger);
      })
      .catch((error: unknown) => {
        logger.error("[crash-recovery] fallback dialog failed:", error);
      });
    return false;
  }
  logger.warn("[crash-recovery] renderer crashed, reloading for recovery prompt", {
    reason: info.reason,
    exitCode: info.exitCode,
    webContentsId,
  });
  try {
    if (!win.webContents.isDestroyed()) {
      // 重新加载同一 webContents 以尽快呈现恢复提示；崩溃原因留在 main 内存等待 renderer 读取。
      win.webContents.reload();
    }
  } catch (error) {
    logger.error("[crash-recovery] renderer reload failed:", error);
  }
  return true;
}

/** 崩溃后紧急重启：跳过普通退出确认/清理等待，避免崩溃进程拖住重启入口。 */
export function restartAppAfterCrash(logger: CrashRecoveryLogger): void {
  if (restartRequested) return;
  restartRequested = true;
  try {
    logger.info("[crash-recovery] restarting application");
    app.relaunch();
    app.exit(0);
  } catch (error) {
    restartRequested = false;
    logger.error("[crash-recovery] restart failed:", error);
    throw error;
  }
}

/** 仅测试重置用（生产不调用）。 */
export function resetCrashRecoveryStateForTests(): void {
  crashInfoByWebContentsId.clear();
  reloadTimestampsByWebContentsId.clear();
  restartRequested = false;
}

export function isRendererCrashRecoverableForWebContents(contents: WebContents): boolean {
  return !contents.isDestroyed() && crashInfoByWebContentsId.has(contents.id);
}
