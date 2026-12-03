// 需要 tab 运行态（下载 registry / 高亮）的 Agent 能力；页面动作在 playwright.mjs。
import { ActionError } from "./actions.mjs";
import { handlePlaywright } from "./playwright.mjs";

const DEFAULT_TIMEOUT = 3_000;
const MAX_TIMEOUT = 30_000;

function budget(value) {
  if (!Number.isFinite(value) || value <= 0) return DEFAULT_TIMEOUT;
  return Math.min(MAX_TIMEOUT, Math.max(100, Math.round(value)));
}

async function until(predicate, timeoutMs) {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    const value = predicate();
    if (value) return value;
    if (Date.now() >= deadline) return undefined;
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
}

export async function playwrightOnTab(tab, action) {
  if (action.name === "waitForEvent") {
    if (action.event !== "download") {
      throw new ActionError("capability_unsupported", "Agent 文件选择器能力未开放", "none");
    }
    const before = new Set(tab.downloads.keys());
    const entry = await until(() => {
      for (const [id, value] of tab.downloads) {
        if (!before.has(id)) return { id, ...value };
      }
      return undefined;
    }, budget(action.timeoutMs));
    if (!entry) throw new ActionError("timeout", "等待下载超时", "none");
    return { value: { downloadId: entry.id } };
  }
  if (action.name === "downloadPath") {
    const entry = await until(() => tab.downloads.get(action.downloadId), budget(action.timeoutMs));
    if (!entry) throw new ActionError("timeout", "下载记录不存在或超时", "none");
    const finished = await until(() => (entry.state === "pending" ? undefined : entry), budget(action.timeoutMs));
    if (!finished) throw new ActionError("timeout", "下载尚未完成", "none");
    if (finished.state === "failed") throw new ActionError("execution_error", "下载失败", "none");
    return { value: { path: finished.path } };
  }
  if (action.name === "fileChooserSetFiles") {
    throw new ActionError("capability_unsupported", "Agent 文件选择器能力未开放", "none");
  }
  return handlePlaywright(tab.page, action);
}

export async function waitTimeout(tab, timeoutMs) {
  const budgetMs = Math.min(30_000, Math.max(0, Math.round(timeoutMs)));
  if (budgetMs === 0) return;
  await new Promise((resolve) => setTimeout(resolve, budgetMs));
  void tab;
}

// 元素 picker 反向打开后短暂高亮目标；只注入临时样式，不改页面语义。
export async function highlightElement(tab, selector, durationMs = 2_000) {
  if (!selector) return;
  await tab.page
    .evaluate(({ selector: value, duration }) => {
      const target = document.querySelector(value);
      if (!target) return;
      const id = "__zcode-browser-highlight";
      document.getElementById(id)?.remove();
      const rect = target.getBoundingClientRect();
      const overlay = document.createElement("div");
      overlay.id = id;
      overlay.style.cssText = `position:fixed;left:${rect.x}px;top:${rect.y}px;width:${rect.width}px;height:${rect.height}px;border:2px solid #ff2d55;box-sizing:border-box;pointer-events:none;z-index:2147483647`;
      document.documentElement.append(overlay);
      target.scrollIntoView({ block: "center", inline: "center", behavior: "smooth" });
      setTimeout(() => overlay.remove(), duration);
    }, { selector, duration: durationMs })
    .catch(() => {});
}

export function dialogOf(tab) {
  if (!tab.dialog) return { dialog: null };
  return {
    dialog: {
      type: tab.dialog.type(),
      message: tab.dialog.message(),
      defaultPrompt: tab.dialog.defaultValue() || undefined,
    },
  };
}

export async function handleDialogOnTab(tab, accept, promptText, emit) {
  const dialog = tab.dialog;
  if (!dialog) throw new ActionError("execution_error", "当前没有弹窗", "none");
  tab.dialog = null;
  if (accept) await dialog.accept(promptText ?? undefined);
  else await dialog.dismiss();
  emit?.({ event: "dialogClosed", tabId: tab.id });
}

export function downloadsOf(tab) {
  return { downloads: [...tab.downloads.values()] };
}
