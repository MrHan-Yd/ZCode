// 渲染进程崩溃后的恢复编排：main 只保存瞬态崩溃事实（按 webContents id），
// 重载渲染进程后由恢复界面读取并展示原因；不承载任何 task/session 业务状态。
import { app, type BrowserWindow, type WebContents } from "electron";
import type { RendererCrashInfo } from "@zcode/shared";
import { buildRendererCrashInfo, isRecoverableRendererCrash } from "@zcode/shared";

const crashInfoByWebContentsId = new Map<number, RendererCrashInfo>();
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
}

/**
 * 处理主业务窗口的 render-process-gone：记录原因并立即重载该窗口的 renderer，
 * 让新 renderer 启动后能读取崩溃信息并渲染恢复提示。返回是否进入恢复流程。
 */
export function handleRendererProcessGone(
  win: BrowserWindow,
  details: { reason?: unknown; exitCode?: unknown },
  logger: CrashRecoveryLogger,
): boolean {
  if (!isRecoverableRendererCrash(details)) return false;
  if (win.isDestroyed()) return false;
  const info = recordRendererCrash(win.webContents.id, details);
  logger.warn("[crash-recovery] renderer crashed, reloading for recovery prompt", {
    reason: info.reason,
    exitCode: info.exitCode,
    webContentsId: win.webContents.id,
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
  restartRequested = false;
}

export function isRendererCrashRecoverableForWebContents(contents: WebContents): boolean {
  return !contents.isDestroyed() && crashInfoByWebContentsId.has(contents.id);
}
