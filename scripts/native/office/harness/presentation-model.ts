import { sanitizeHref } from "./safety.js";

export const PPTX_LIMITS = Object.freeze({
  fileBytes: 25 * 1024 * 1024,
  pages: 2048,
  pageElements: 5000,
  documentElements: 100_000,
  pageChars: 200_000,
  documentChars: 2_000_000,
  pageLinks: 2048,
  pageSide: 8192,
  pagePixels: 24_000_000,
});

export interface PptxBounds {
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface PptxElement {
  slideIndex: number;
  slidePart: string;
  nodeId: string;
  nodePath?: string;
  nodeName: string;
  nodeType: "shape" | "picture" | "chart" | "table" | "table-cell";
  text?: string;
  bounds: PptxBounds;
  zIndex: number;
  rowIndex?: number;
  cellIndex?: number;
}

export interface PptxLink {
  left: number;
  top: number;
  right: number;
  bottom: number;
  href?: string;
  targetSlide?: number;
}

export interface PptxChar {
  rune: number;
  left: number;
  top: number;
  right: number;
  bottom: number;
}

export interface PptxPage {
  index: number;
  slidePart: string;
  hidden?: boolean;
  elements: PptxElement[];
}

export interface PptxModelContent {
  kind: "pptx";
  width: number;
  height: number;
  pages: PptxPage[];
}

export interface PptxPageRenderContent {
  index: number;
  width: number;
  height: number;
  scale: number;
  chars: PptxChar[];
  links: PptxLink[];
}

interface TextBodyLike {
  paragraphs: Array<{ runs: Array<{ text: string }> }>;
}

export interface SlideNodeLike {
  id: string;
  name: string;
  nodeType: "shape" | "picture" | "table" | "group" | "chart" | "unknown";
  position: { x: number; y: number };
  size: { w: number; h: number };
  textBody?: TextBodyLike;
  columns?: number[];
  rows?: Array<{
    height: number;
    cells: Array<{
      gridSpan: number;
      rowSpan: number;
      hMerge: boolean;
      vMerge: boolean;
      textBody?: TextBodyLike;
    }>;
  }>;
  hlinkClick?: { action?: string; rId?: string; tooltip?: string };
}

export interface PresentationLike {
  width: number;
  height: number;
  slides: Array<{
    index?: number;
    slidePath: string;
    hidden?: boolean;
    nodes: SlideNodeLike[];
    rels: Map<string, { type: string; target: string; targetMode?: string }>;
  }>;
}

export interface TextIndexEntryLike {
  slideIndex: number;
  nodeId: string;
  nodePath: string;
  textKind: "shape" | "table-cell";
  text: string;
  bounds: { x: number; y: number; w: number; h: number };
}

export const PAGE_SURFACE_MARKER = "data-office-pptx-surface";

export function decodeInput(value: string): ArrayBuffer {
  if (typeof value !== "string" || !value) throw new Error("PPTX 文件为空或 base64 无效");
  if (value.length > Math.ceil(PPTX_LIMITS.fileBytes / 3) * 4)
    throw new Error("PPTX 文件超过 25 MiB 上限");
  if (value.length % 4 !== 0 || !/^[A-Za-z0-9+/]*={0,2}$/u.test(value))
    throw new Error("PPTX base64 无效");
  let decoded: string;
  try {
    decoded = atob(value);
  } catch {
    throw new Error("PPTX base64 无效");
  }
  if (decoded.length === 0 || decoded.length > PPTX_LIMITS.fileBytes)
    throw new Error("PPTX 文件为空或超过上限");
  return Uint8Array.from(decoded, (character) => character.charCodeAt(0)).buffer;
}

function readTextBody(textBody: TextBodyLike | undefined): string {
  return (
    textBody?.paragraphs
      .map((paragraph) => paragraph.runs.map((run) => run.text).join(""))
      .join("\n")
      .trim() ?? ""
  );
}

function sum(values: readonly number[]): number {
  return values.reduce((total, value) => total + Math.max(0, value), 0);
}

function buildTableCellElements(
  node: SlideNodeLike,
  base: Omit<PptxElement, "bounds" | "nodeType">,
): PptxElement[] {
  if (!node.columns || !node.rows || node.columns.length === 0 || node.rows.length === 0) {
    return [];
  }
  const columnTotal = sum(node.columns);
  const rowTotal = sum(node.rows.map((row) => row.height));
  if (columnTotal <= 0 || rowTotal <= 0) return [];
  const columnOffsets = node.columns.map((_, index) => sum(node.columns!.slice(0, index)));
  const rowOffsets = node.rows.map((_, index) =>
    sum(node.rows!.slice(0, index).map((row) => row.height)),
  );
  return node.rows.flatMap((row, rowIndex) => {
    let columnIndex = 0;
    return row.cells.flatMap((cell, cellIndex) => {
      const gridSpan = Math.max(1, cell.gridSpan || 1);
      if (cell.hMerge || cell.vMerge) {
        // 与上游一致：纵向 merge continuation 仍推进 gridSpan，横向不推进。
        if (cell.vMerge && !cell.hMerge) columnIndex += gridSpan;
        return [];
      }
      const startColumnIndex = columnIndex;
      columnIndex += gridSpan;
      const rowSpan = Math.max(1, cell.rowSpan || 1);
      const cellWidth = sum(node.columns!.slice(startColumnIndex, startColumnIndex + gridSpan));
      const cellHeight = sum(
        node.rows!.slice(rowIndex, rowIndex + rowSpan).map((item) => item.height),
      );
      return [
        {
          ...base,
          nodeType: "table-cell" as const,
          rowIndex,
          cellIndex,
          text: readTextBody(cell.textBody),
          bounds: {
            x:
              node.position.x +
              ((columnOffsets[startColumnIndex] ?? 0) / columnTotal) * node.size.w,
            y: node.position.y + ((rowOffsets[rowIndex] ?? 0) / rowTotal) * node.size.h,
            width: (cellWidth / columnTotal) * node.size.w,
            height: (cellHeight / rowTotal) * node.size.h,
          },
        },
      ];
    });
  });
}

export function buildPageElements(
  pageIndex: number,
  slidePart: string,
  nodes: SlideNodeLike[],
  groupTextEntries: TextIndexEntryLike[],
): PptxElement[] {
  const direct = nodes.flatMap((node, zIndex) => {
    if (node.nodeType === "group" || node.nodeType === "unknown") return [];
    const nodeType = node.nodeType as Exclude<PptxElement["nodeType"], "table-cell">;
    const text = node.nodeType === "shape" ? readTextBody(node.textBody) : "";
    const base: PptxElement = {
      slideIndex: pageIndex,
      slidePart,
      nodeId: node.id,
      nodeName: node.name,
      nodeType,
      bounds: {
        x: node.position.x,
        y: node.position.y,
        width: node.size.w,
        height: node.size.h,
      },
      zIndex,
      ...(text ? { text } : {}),
    };
    return node.nodeType === "table" ? [base, ...buildTableCellElements(node, base)] : [base];
  });
  const directIds = new Set(nodes.filter((node) => node.nodeType !== "group").map((node) => node.id));
  const groupText = groupTextEntries.flatMap((entry) => {
    if (directIds.has(entry.nodeId)) return [];
    const segments = entry.nodePath.split("/");
    const nodesIndex = segments.indexOf("nodes");
    const groupId = (nodesIndex >= 0 ? segments[nodesIndex + 1] : undefined) ?? segments[0];
    const zIndex = Math.max(
      0,
      nodes.findIndex((node) => node.nodeType === "group" && node.id === groupId),
    );
    return [
      {
        slideIndex: pageIndex,
        slidePart,
        nodeId: entry.nodeId,
        nodePath: entry.nodePath,
        nodeName: "",
        nodeType: "shape" as const,
        text: entry.text,
        bounds: { x: entry.bounds.x, y: entry.bounds.y, width: entry.bounds.w, height: entry.bounds.h },
        zIndex,
      },
    ];
  });
  return [...direct, ...groupText];
}

function normalizePart(value: string): string {
  const cut = value.search(/[?#]/u);
  return (cut >= 0 ? value.slice(0, cut) : value).replace(/\\/gu, "/").replace(/^\/+/u, "");
}

function resolveTarget(base: string, target: string): string {
  if (target.startsWith("/")) return normalizePart(target);
  const folder = base.split("/").slice(0, -1);
  for (const part of target.split("/")) {
    if (!part || part === ".") continue;
    if (part === "..") folder.pop();
    else folder.push(part);
  }
  return normalizePart(folder.join("/"));
}

function jumpTarget(
  presentation: PresentationLike,
  slideIndex: number,
  node: SlideNodeLike,
): number | undefined {
  const hlink = node.hlinkClick;
  if (!hlink?.action) return undefined;
  const action = hlink.action.toLowerCase();
  const slide = presentation.slides[slideIndex];
  if (!slide) return undefined;
  if (action === "ppaction://hlinksldjump" && hlink.rId) {
    const rel = slide.rels.get(hlink.rId);
    if (!rel || rel.targetMode?.toLowerCase() === "external") return undefined;
    const resolved = resolveTarget(slide.slidePath || "ppt/slides/slide1.xml", rel.target);
    const found = presentation.slides.findIndex(
      (candidate) => normalizePart(candidate.slidePath || "") === resolved,
    );
    if (found >= 0) return found;
    const match = rel.target.match(/(?:^|[\\/])slide(\d+)\.xml$/iu);
    if (match) return Number.parseInt(match[1]!, 10) - 1;
    return undefined;
  }
  const showJump = action.match(/^ppaction:\/\/hlinkshowjump\?(.+)$/u);
  if (!showJump) return undefined;
  let jump: string | undefined;
  for (const pair of showJump[1]!.split("&")) {
    const [key, ...rest] = pair.split("=");
    if (decodeURIComponent(key!).toLowerCase() === "jump")
      jump = decodeURIComponent(rest.join("=")).toLowerCase();
  }
  const count = presentation.slides.length;
  switch (jump) {
    case "firstslide":
      return 0;
    case "lastslide":
      return count - 1;
    case "nextslide":
      return slideIndex + 1 < count ? slideIndex + 1 : undefined;
    case "previousslide":
      return slideIndex - 1 >= 0 ? slideIndex - 1 : undefined;
    default:
      return undefined;
  }
}

function nodeLink(
  presentation: PresentationLike,
  slideIndex: number,
  node: SlideNodeLike,
): PptxLink | undefined {
  const hlink = node.hlinkClick;
  if (!hlink) return undefined;
  const targetSlide = jumpTarget(presentation, slideIndex, node);
  const { x, y } = node.position;
  const bounds = { left: x, top: y, right: x + node.size.w, bottom: y + node.size.h };
  if (targetSlide !== undefined) return { ...bounds, targetSlide };
  const slide = presentation.slides[slideIndex];
  const rel = hlink.rId ? slide?.rels.get(hlink.rId) : undefined;
  if (!rel || rel.targetMode?.toLowerCase() !== "external") return undefined;
  const href = sanitizeHref(rel.target);
  return href ? { ...bounds, href } : undefined;
}

export function nodeLinks(presentation: PresentationLike, slideIndex: number): PptxLink[] {
  const slide = presentation.slides[slideIndex];
  if (!slide) return [];
  const links: PptxLink[] = [];
  for (const node of slide.nodes) {
    if (node.nodeType === "group" || node.nodeType === "unknown") continue;
    const link = nodeLink(presentation, slideIndex, node);
    if (link) links.push(link);
  }
  return links;
}

