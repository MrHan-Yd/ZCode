import { defaultOptions, renderAsync, type HElement, type Options } from "docx-preview";
import { LIMITS } from "./contract.js";
import { resourcesReady, waitForDom } from "./layout.js";
import { sanitizeElement } from "./safety.js";

/** 精确保持当前 previewPaneOfficeDocxContent.tsx 的 0.4.0 options。 */
export const DOCX_OPTIONS = Object.freeze({
  breakPages: true,
  debug: false,
  experimental: true,
  ignoreFonts: false,
  ignoreHeight: false,
  // 0.4.0 的 false 会合并同页尺寸不同边距的 section，必须保持 true。
  ignoreLastRenderedPageBreak: true,
  ignoreWidth: false,
  inWrapper: true,
  renderAltChunks: false,
  renderChanges: false,
  renderComments: false,
  renderEndnotes: true,
  renderFooters: true,
  renderFootnotes: true,
  renderHeaders: true,
  useBase64URL: true,
} satisfies Partial<Options>);

export async function mountDocx(
  buffer: ArrayBuffer,
  root: HTMLElement,
  signal: AbortSignal,
): Promise<void> {
  const styles = document.createElement("div");
  const body = document.createElement("div");
  root.append(styles, body);
  const tabs: HTMLElement[] = [];
  const className = "office-docx";
  const h = (input: HElement | Node | string): Node => {
    const node = defaultOptions.h(input);
    if (node instanceof Element) {
      sanitizeElement(node);
      // renderTab 在 h 返回后才设置 class；先收集 span，提交后按固定 class 识别。
      if (node instanceof HTMLElement && node.localName === "span") tabs.push(node);
    }
    return node;
  };
  await renderAsync(buffer, body, styles, { ...DOCX_OPTIONS, className, h });
  signal.throwIfAborted();
  const wrapper = body.querySelector<HTMLElement>(`.${className}-wrapper`);
  if (!wrapper) throw new Error("DOCX 未生成页面包装层");
  wrapper.style.background = "transparent";
  wrapper.style.padding = "0";
  wrapper.style.width = "max-content";
  const pages = [...wrapper.children].filter(
    (element): element is HTMLElement =>
      element instanceof HTMLElement && element.localName === "section",
  );
  if (pages.length === 0 || pages.length > LIMITS.pages)
    throw new Error("Word 页数无效或超过 2048 页上限");
  pages.forEach((page, index) => {
    page.dataset.docxPageWrapper = "true";
    page.dataset.docxPageIndex = String(index);
    page.dataset.docxPageSurface = "true";
    page.style.boxShadow = "none";
  });
  const tabStops = tabs.filter((tab) => tab.classList.contains(`${className}-tab-stop`));
  tabStops.forEach((tab) => {
    tab.dataset.officeTab = "true";
  });
  await resourcesReady(root, signal);
  if (tabStops.length > 0) {
    // 0.4.0 的实验 tab 在 renderAsync 之后由库自身刷新；等待实际 style/DOM
    // 提交而非 sleep(500)。不改全局 timer，也不能把刷新前的 em space 当 tab 几何。
    await waitForDom(
      root,
      () =>
        tabStops.every(
          (tab) => tab.textContent === "\u00a0" || tab.style.wordSpacing !== "" || !tab.isConnected,
        ),
      signal,
    );
    await resourcesReady(root, signal);
  }
}
