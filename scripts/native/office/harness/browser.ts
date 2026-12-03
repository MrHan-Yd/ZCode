import { decodeInput, prepareDocx } from "./archive.js";
import { type OfficeContentApi, type WordKind, type WordModel } from "./contract.js";
import { mountDocx } from "./docx.js";
import { measurePage } from "./geometry.js";
import { layoutReady, pageElements, raceAbort } from "./layout.js";
import { installSafety, sanitizeDom } from "./safety.js";
import { pptxContent } from "./presentation.js";
import "./content.css";

interface Lease {
  root: HTMLElement;
  abort: AbortController;
  dispose: () => void;
  pages?: HTMLElement[];
}
let active: Lease | undefined;

function release(): void {
  const previous = active;
  active = undefined;
  if (!previous) return;
  previous.abort.abort(new DOMException("Word 文档已关闭或替换", "AbortError"));
  try {
    previous.dispose();
  } finally {
    previous.root.remove();
  }
}

async function close(): Promise<void> {
  release();
  await pptxContent.close();
}

async function openWord(dataBase64: string, kind: WordKind, path: string): Promise<WordModel> {
  // admission 必须同步发布唯一 lease；await close 会让并发 open 同时越过
  // 空 owner，留下未关闭旧根。先同步释放，遇到首个 await 前已绑定新 owner。
  release();
  if ((kind !== "docx" && kind !== "doc") || typeof path !== "string")
    throw new Error("Word 类型或显示路径无效");
  const buffer = decodeInput(dataBase64);
  const root = document.createElement("main");
  root.className = "office-content";
  root.dataset.officeKind = kind;
  document.body.append(root);
  const abort = new AbortController();
  const stopSafety = installSafety(root);
  const lease: Lease = { root, abort, dispose: stopSafety };
  active = lease;
  try {
    const bytes = new Uint8Array(buffer);
    const prepared =
      bytes[0] === 0x50 && bytes[1] === 0x4b
        ? await raceAbort(prepareDocx(buffer, abort.signal), abort.signal)
        : buffer;
    if (kind === "docx") await raceAbort(mountDocx(prepared, root, abort.signal), abort.signal);
    else {
      // 只有 legacy DOC 挂 React；DOCX 使用 docx-preview 原生 DOM，工作台始终 MyGo。
      const [{ mountLegacy }, { prepareLegacy }] = await Promise.all([
        import("./legacy.js"),
        import("./legacy-source.js"),
      ]);
      abort.signal.throwIfAborted();
      const legacySource = await raceAbort(prepareLegacy(prepared, abort.signal), abort.signal);
      const legacy = mountLegacy(legacySource, path, root, abort.signal);
      lease.dispose = () => {
        legacy.dispose();
        stopSafety();
      };
      await raceAbort(legacy.ready, abort.signal);
    }
    sanitizeDom(root);
    await layoutReady(root, abort.signal);
    abort.signal.throwIfAborted();
    if (active !== lease) throw new DOMException("Word 结果已过期", "AbortError");
    const pages = pageElements(root);
    const budget = { chars: 0 };
    const model: WordModel = {
      kind,
      pages: pages.map((page, index) => measurePage(page, index, pages, budget)),
    };
    lease.pages = pages;
    return model;
  } catch (error) {
    if (active === lease) await close();
    throw error;
  }
}

const api: OfficeContentApi = {
  openWord,
  getPageElement(index) {
    if (!Number.isInteger(index) || index < 0 || !active?.pages?.[index]?.isConnected)
      throw new Error("Word 页面索引无效或文档未就绪");
    return active.pages[index]!;
  },
  openPptx: pptxContent.openPptx,
  renderPptxPage: pptxContent.renderPage,
  clearPptxRenderSurface: pptxContent.clearRenderSurface,
  exportPptxPdf: pptxContent.exportPdf,
  clearPptxPdfExport: pptxContent.clearPdfExport,
  close,
};
window.__office = Object.freeze(api);
