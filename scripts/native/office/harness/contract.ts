import type { OfficeCharacter, OfficeLink, OfficeModel, OfficePage } from "../contract.js";
import type { PptxModelContent, PptxPageRenderContent } from "./presentation.js";

export type WordKind = "docx" | "doc";
export type CharBox = OfficeCharacter;
export type WordLink = OfficeLink;
export type WordAnchor = OfficePage["anchors"][number];
export type WordPage = OfficePage;
export type WordModel = Extract<OfficeModel, { kind: WordKind }>;
/**
 * ND26 内容上下文合同；不依赖 UI 包、Host 文件系统或原生工作台状态。
 * browser.ts 是唯一文档所有者，path 仅为显示名，绝不作为文件读取入口。
 * bytes → 清洗 → 完整分页 → fonts/images/layout 屏障 → DOM Range → 发布
 * close/reopen → abort + 移除旧根 → 旧异步结果不得发布；close 幂等。
 * 所有矩形为页面左上原点的 CSS px；rune 是 Unicode scalar，非 UTF-16 单元。
 * 超限/损坏/资源失败明确拒绝，不截断、估高或降级为纯文本。
 */
export interface OfficeContentApi {
  openWord(dataBase64: string, kind: WordKind, path: string): Promise<WordModel>;
  getPageElement(index: number): HTMLElement;
  openPptx(dataBase64: string, path: string): Promise<PptxModelContent>;
  renderPptxPage(index: number, scale: number, measure: boolean): Promise<PptxPageRenderContent>;
  clearPptxRenderSurface(): void;
  exportPptxPdf(): Promise<void>;
  clearPptxPdfExport(): void;
  close(): Promise<void>;
}
export const LIMITS = Object.freeze({
  fileBytes: 25 * 1024 * 1024,
  pages: 2048,
  pageChars: 200_000,
  documentChars: 2_000_000,
  pageLinks: 2048,
  pageAnchors: 200_000,
  archiveEntries: 16_384,
  partBytes: 32 * 1024 * 1024,
  expandedBytes: 128 * 1024 * 1024,
});
export const PAGE_WRAPPER = '[data-docx-page-wrapper="true"][data-docx-page-index]';
export const PAGE_SURFACE = '[data-docx-page-surface="true"]';

declare global {
  interface Window {
    __office: OfficeContentApi;
  }
}
