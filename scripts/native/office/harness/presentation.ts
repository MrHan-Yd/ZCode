import {
  RECOMMENDED_ZIP_LIMITS,
  buildPresentation,
  buildTextIndex,
  materializeSlideNodes,
  parseZipLazyMedia,
  renderSlide,
} from "@aiden0z/pptx-renderer/browser";
import type { SlideHandle } from "@aiden0z/pptx-renderer";
import { sanitizeDom, sanitizeHref } from "./safety.js";
import { PAGE_SURFACE_MARKER, PPTX_LIMITS, buildPageElements, decodeInput, nodeLinks } from "./presentation-model.js";
import type {
  PptxChar,
  PptxLink,
  PptxModelContent,
  PptxPage,
  PptxPageRenderContent,
  PresentationLike,
  TextIndexEntryLike,
} from "./presentation-model.js";
export type {
  PptxBounds,
  PptxChar,
  PptxElement,
  PptxLink,
  PptxModelContent,
  PptxPage,
  PptxPageRenderContent,
} from "./presentation-model.js";

function measureChars(surface: HTMLElement): PptxChar[] {
  const surfaceRect = surface.getBoundingClientRect();
  if (surfaceRect.width <= 0 || surfaceRect.height <= 0) throw new Error("PPTX 页面尺寸无效");
  const chars: PptxChar[] = [];
  const walker = document.createTreeWalker(surface, NodeFilter.SHOW_TEXT);
  const range = document.createRange();
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    if (!(node instanceof Text) || !node.parentElement) continue;
    const style = getComputedStyle(node.parentElement);
    if (style.display === "none" || style.visibility !== "visible") continue;
    let offset = 0;
    for (const character of node.data) {
      const rune = character.codePointAt(0)!;
      offset += character.length;
      range.setStart(node, offset - character.length);
      range.setEnd(node, offset);
      const rect = [...range.getClientRects()].find(
        (item) =>
          item.width > 0 &&
          item.bottom > surfaceRect.top &&
          item.top < surfaceRect.bottom &&
          item.right >= surfaceRect.left &&
          item.left <= surfaceRect.right,
      );
      if (!rect) continue;
      const left = Math.max(0, Math.min(surfaceRect.width, rect.left - surfaceRect.left));
      const top = Math.max(0, Math.min(surfaceRect.height, rect.top - surfaceRect.top));
      const right = Math.max(left, Math.min(surfaceRect.width, rect.right - surfaceRect.left));
      const bottom = Math.max(top, Math.min(surfaceRect.height, rect.bottom - surfaceRect.top));
      if (chars.length >= PPTX_LIMITS.pageChars) throw new Error("PPTX 单页字符超过上限");
      chars.push({ rune, left, top, right, bottom });
    }
  }
  return chars;
}

function measureDomLinks(surface: HTMLElement): PptxLink[] {
  const surfaceRect = surface.getBoundingClientRect();
  const links: PptxLink[] = [];
  for (const element of surface.querySelectorAll<HTMLAnchorElement>("a[href]")) {
    const href = sanitizeHref(element.getAttribute("href"));
    if (!href) continue;
    const range = document.createRange();
    range.selectNodeContents(element);
    for (const rect of range.getClientRects()) {
      if (
        rect.width <= 0 ||
        rect.bottom <= surfaceRect.top ||
        rect.top >= surfaceRect.bottom ||
        rect.right < surfaceRect.left ||
        rect.left > surfaceRect.right
      )
        continue;
      const left = Math.max(0, rect.left - surfaceRect.left);
      const top = Math.max(0, rect.top - surfaceRect.top);
      const right = Math.min(surfaceRect.width, rect.right - surfaceRect.left);
      const bottom = Math.min(surfaceRect.height, rect.bottom - surfaceRect.top);
      if (right <= left || bottom <= top) continue;
      if (links.length >= PPTX_LIMITS.pageLinks) throw new Error("PPTX 单页链接超过上限");
      links.push({ left, top, right, bottom, href });
    }
  }
  return links;
}

function raceAbort<T>(promise: Promise<T>, signal: AbortSignal): Promise<T> {
  signal.throwIfAborted();
  return new Promise((resolve, reject) => {
    const abort = () => reject(signal.reason);
    signal.addEventListener("abort", abort, { once: true });
    promise.then(resolve, reject).finally(() => signal.removeEventListener("abort", abort));
  });
}

async function frame(signal: AbortSignal): Promise<void> {
  signal.throwIfAborted();
  await new Promise<void>((resolve) => requestAnimationFrame(() => resolve()));
}

async function slideReady(root: HTMLElement, signal: AbortSignal): Promise<void> {
  await raceAbort(document.fonts.ready, signal);
  const images = [...root.querySelectorAll<HTMLImageElement>("img")];
  await Promise.all(
    images.map(async (image) => {
      if (!image.hasAttribute("src")) return;
      if (!image.complete)
        await new Promise<void>((resolve, reject) => {
          image.addEventListener("load", () => resolve(), { once: true });
          image.addEventListener("error", () => reject(new Error("PPTX 内嵌图片加载失败")), {
            once: true,
          });
        });
      if (image.naturalWidth === 0) throw new Error("PPTX 内嵌图片加载失败");
      await raceAbort(image.decode(), signal);
    }),
  );
  await frame(signal);
  await frame(signal);
}

interface Lease {
  root: HTMLElement;
  abort: AbortController;
  presentation: PresentationLike;
  model: PptxModelContent;
  pageCount: number;
}

let active: Lease | undefined;
let renderSurface: HTMLElement | undefined;
let renderHandle: SlideHandle | undefined;
let pdfHandles: SlideHandle[] = [];

function clearRenderSurface(): void {
  renderHandle?.dispose();
  renderHandle = undefined;
  renderSurface?.remove();
  renderSurface = undefined;
}

function clearPdfExport(): void {
  document.getElementById("office-pptx-print-style")?.remove();
  document.querySelector("[data-office-pptx-print-host]")?.remove();
  for (const handle of pdfHandles) handle.dispose();
  pdfHandles = [];
}

function release(): void {
  const previous = active;
  active = undefined;
  clearPdfExport();
  clearRenderSurface();
  if (!previous) return;
  previous.abort.abort(new DOMException("PPTX 文档已关闭或替换", "AbortError"));
  previous.root.remove();
}

async function openPptx(dataBase64: string, path: string): Promise<PptxModelContent> {
  release();
  if (typeof path !== "string") throw new Error("PPTX 显示路径无效");
  const buffer = decodeInput(dataBase64);
  const root = document.createElement("main");
  root.className = "office-content";
  root.dataset.officeKind = "pptx";
  document.body.append(root);
  const abort = new AbortController();
  const lease = { root, abort, presentation: undefined as unknown as PresentationLike, model: undefined as unknown as PptxModelContent, pageCount: 0 };
  active = lease as Lease;
  try {
    const files = await raceAbort(parseZipLazyMedia(buffer, RECOMMENDED_ZIP_LIMITS), abort.signal);
    abort.signal.throwIfAborted();
    const presentation = buildPresentation(files, { lazySlides: true }) as unknown as PresentationLike;
    if (presentation.slides.length === 0 || presentation.slides.length > PPTX_LIMITS.pages)
      throw new Error("PPTX 页数无效或超过 2048 页上限");
    if (
      !Number.isFinite(presentation.width) ||
      !Number.isFinite(presentation.height) ||
      presentation.width <= 0 ||
      presentation.height <= 0
    )
      throw new Error("PPTX 幻灯片尺寸无效");
    const pages: PptxPage[] = [];
    let totalElements = 0;
    for (const slide of presentation.slides) {
      abort.signal.throwIfAborted();
      materializeSlideNodes(presentation as never, slide as never);
    }
    // 只为组内文字建立一次索引，避免每页重复解析整份演示文稿。
    const groupTextIndex = buildTextIndex(presentation as never, {
      includeGroups: true,
      includeShapes: true,
      includeTables: false,
    }) as unknown as TextIndexEntryLike[];
    for (let index = 0; index < presentation.slides.length; index += 1) {
      abort.signal.throwIfAborted();
      const slide = presentation.slides[index]!;
      const elements = buildPageElements(
        index,
        slide.slidePath,
        slide.nodes,
        groupTextIndex.filter((entry) => entry.slideIndex === index),
      );
      if (elements.length > PPTX_LIMITS.pageElements)
        throw new Error("PPTX 单页元素超过上限");
      totalElements += elements.length;
      if (totalElements > PPTX_LIMITS.documentElements)
        throw new Error("PPTX 全文元素超过上限");
      pages.push({
        index,
        slidePart: slide.slidePath,
        ...(slide.hidden ? { hidden: true } : {}),
        elements,
      });
    }
    if (active !== (lease as Lease)) throw new DOMException("PPTX 结果已过期", "AbortError");
    const model: PptxModelContent = {
      kind: "pptx",
      width: presentation.width,
      height: presentation.height,
      pages,
    };
    lease.presentation = presentation;
    lease.model = model;
    lease.pageCount = pages.length;
    return model;
  } catch (error) {
    if (active === (lease as Lease)) release();
    throw error;
  }
}

async function renderPage(
  index: number,
  scale: number,
  measure: boolean,
): Promise<PptxPageRenderContent> {
  const lease = active;
  if (!lease) throw new Error("PPTX 文档未就绪");
  if (!Number.isInteger(index) || index < 0 || index >= lease.pageCount)
    throw new Error("PPTX 页面索引无效");
  if (!Number.isFinite(scale) || scale <= 0) throw new Error("PPTX 渲染倍率无效");
  const { width, height } = lease.model;
  const pixelWidth = Math.ceil(width * scale);
  const pixelHeight = Math.ceil(height * scale);
  if (
    pixelWidth <= 0 ||
    pixelHeight <= 0 ||
    pixelWidth > PPTX_LIMITS.pageSide ||
    pixelHeight > PPTX_LIMITS.pageSide ||
    pixelWidth * pixelHeight > PPTX_LIMITS.pagePixels
  )
    throw new Error("PPTX 页面位图超过上限");
  lease.abort.signal.throwIfAborted();
  clearRenderSurface();
  const wrapper = document.createElement("div");
  wrapper.setAttribute("data-office-pptx-capture", "1");
  wrapper.style.width = `${pixelWidth}px`;
  wrapper.style.height = `${pixelHeight}px`;
  wrapper.style.overflow = "hidden";
  wrapper.style.background = "#ffffff";
  const surface = document.createElement("div");
  surface.setAttribute(PAGE_SURFACE_MARKER, "true");
  surface.style.width = `${width}px`;
  surface.style.height = `${height}px`;
  surface.style.transformOrigin = "top left";
  surface.style.overflow = "hidden";
  surface.style.background = "#ffffff";
  wrapper.append(surface);
  lease.root.append(wrapper);
  renderSurface = wrapper;
  let handle: SlideHandle | undefined;
  try {
    const slide = lease.presentation.slides[index]!;
    handle = renderSlide(lease.presentation as never, slide as never) as SlideHandle;
    surface.append(handle.element);
    await raceAbort(handle.ready, lease.abort.signal);
    sanitizeDom(surface);
    await slideReady(surface, lease.abort.signal);
    if (active !== lease) throw new DOMException("PPTX 渲染结果已过期", "AbortError");
    const chars = measure ? measureChars(surface) : [];
    const links = measure ? [...nodeLinks(lease.presentation, index), ...measureDomLinks(surface)] : [];
    if (links.length > PPTX_LIMITS.pageLinks) throw new Error("PPTX 单页链接超过上限");
    if (measure && chars.length > PPTX_LIMITS.pageChars) throw new Error("PPTX 单页字符超过上限");
    surface.style.transform = `scale(${scale})`;
    // 截图发生在 evaluate 返回之后；句柄必须保留到下一次渲染/关闭再释放。
    renderHandle = handle;
    return { index, width: pixelWidth, height: pixelHeight, scale, chars, links };
  } catch (error) {
    handle?.dispose();
    wrapper.remove();
    if (renderSurface === wrapper) renderSurface = undefined;
    throw error;
  }
}

async function exportPdf(): Promise<void> {
  const lease = active;
  if (!lease) throw new Error("PPTX 文档未就绪");
  const { width, height } = lease.model;
  const styleId = "office-pptx-print-style";
  document.getElementById(styleId)?.remove();
  const style = document.createElement("style");
  style.id = styleId;
  style.textContent = `
[data-office-pptx-print-host] * { scrollbar-width: none; }
[data-office-pptx-print-host] *::-webkit-scrollbar { display: none; width: 0; height: 0; }
@media screen {
  [data-office-pptx-print-host] { position: fixed; top: 0; left: 0; transform: translateX(-200vw); pointer-events: none; }
}
@media print {
  body > :not([data-office-pptx-print-host]) { display: none !important; }
  html, body { height: auto !important; margin: 0 !important; padding: 0 !important; }
  @page { size: ${width}px ${height}px; margin: 0; }
  [data-office-pptx-print-page] { width: ${width}px; height: ${height}px; position: relative; overflow: hidden; break-after: page; }
  [data-office-pptx-print-page]:last-child { break-after: auto; }
}
`;
  const host = document.createElement("div");
  host.setAttribute("data-office-pptx-print-host", "true");
  host.setAttribute("aria-hidden", "true");
  document.head.append(style);
  document.body.append(host);
  try {
    for (let index = 0; index < lease.pageCount; index += 1) {
      if (lease.model.pages[index]?.hidden) continue;
      lease.abort.signal.throwIfAborted();
      const page = document.createElement("div");
      page.setAttribute("data-office-pptx-print-page", String(index));
      host.append(page);
      const slide = lease.presentation.slides[index]!;
      const handle = renderSlide(lease.presentation as never, slide as never) as SlideHandle;
      pdfHandles.push(handle);
      page.append(handle.element);
      await raceAbort(handle.ready, lease.abort.signal);
    }
    sanitizeDom(host);
    await slideReady(host, lease.abort.signal);
    if (active !== lease) throw new DOMException("PPTX 导出结果已过期", "AbortError");
  } catch (error) {
    clearPdfExport();
    throw error;
  }
}

export const pptxContent = {
  openPptx,
  renderPage,
  clearRenderSurface,
  exportPdf,
  clearPdfExport,
  close: async () => {
    clearPdfExport();
    release();
  },
};
