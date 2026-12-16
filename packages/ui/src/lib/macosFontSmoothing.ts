import type { BrowserStorageLike } from "@/lib/browserEnvironment.js";
import { getSafeLocalStorage } from "@/lib/browserEnvironment.js";

/**
 * macOS desktop 灰度字体平滑偏好。
 * 默认开启（与系统默认渲染观感一致）；仅切换根节点展示类，CSS 以 platform-mac-desktop 收口，
 * 远端设备与 Web 不受影响。
 */
export const MACOS_FONT_SMOOTHING_STORAGE_KEY = "zcode-macos-font-smoothing";

export function readMacosFontSmoothingEnabled(
  storage: BrowserStorageLike | null = getSafeLocalStorage(),
): boolean {
  try {
    return storage?.getItem(MACOS_FONT_SMOOTHING_STORAGE_KEY) !== "false";
  } catch {
    return true;
  }
}

export function persistMacosFontSmoothingEnabled(
  enabled: boolean,
  storage: BrowserStorageLike | null = getSafeLocalStorage(),
): void {
  try {
    storage?.setItem(MACOS_FONT_SMOOTHING_STORAGE_KEY, String(enabled));
  } catch {
    // 受限环境下写入失败不阻断设置切换。
  }
}

export function applyMacosFontSmoothing(enabled: boolean): void {
  if (typeof document === "undefined") return;
  document.documentElement.classList.toggle("font-smoothing-enabled", enabled);
}
