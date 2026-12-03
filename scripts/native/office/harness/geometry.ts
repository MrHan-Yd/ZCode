import { LIMITS, type CharBox, type WordPage } from "./contract.js";
import { sanitizeHref } from "./safety.js";

const BLOCKS =
  'p,[data-docx-paragraph-host="true"],[data-docx-section-paragraph-host="true"],[data-docx-table-cell-paragraph-host="true"]';
const TABS = '[data-office-tab="true"],[data-docx-tab-char="true"]';
const IGNORED =
  "script,style,iframe,object,form,[data-docx-page-border-overlay],[data-docx-initial-layout-overlay]";
export type Rect = Pick<DOMRect, "left" | "top" | "right" | "bottom">;

export function relativeRect(rect: Rect, page: DOMRect): Omit<CharBox, "rune"> {
  const left = Math.max(0, Math.min(page.width, rect.left - page.left));
  const top = Math.max(0, Math.min(page.height, rect.top - page.top));
  return {
    left,
    top,
    right: Math.max(left, Math.min(page.width, rect.right - page.left)),
    bottom: Math.max(top, Math.min(page.height, rect.bottom - page.top)),
  };
}

function intersects(rect: Rect, page: DOMRect, allowCaret = false): boolean {
  return (
    rect.bottom > page.top &&
    rect.top < page.bottom &&
    rect.right >= page.left &&
    rect.left <= page.right &&
    (allowCaret || rect.right > rect.left)
  );
}

function visible(element: Element): boolean {
  const style = getComputedStyle(element);
  return !element.closest(IGNORED) && style.display !== "none" && style.visibility === "visible";
}

function rangeRect(range: Range, page: DOMRect, allowCaret = false): DOMRect | undefined {
  return [...range.getClientRects()].find((rect) => intersects(rect, page, allowCaret));
}

/** 一个 scalar 可占两个 UTF-16 code units；Range 必须覆盖整个 emoji/中文字形。 */
function textCharacters(node: Text, page: DOMRect, emit: (character: CharBox) => void): void {
  if (!node.parentElement || !visible(node.parentElement)) return;
  const tab = node.parentElement.closest(TABS);
  if (tab) return;
  const range = document.createRange();
  let offset = 0;
  for (const character of node.data) {
    const rune = character.codePointAt(0)!;
    if (rune >= 0xd800 && rune <= 0xdfff) throw new Error("Word 包含无效 Unicode 字符");
    range.setStart(node, offset);
    offset += character.length;
    range.setEnd(node, offset);
    const rect = rangeRect(range, page, /\s/u.test(character));
    if (rect) emit({ rune, ...relativeRect(rect, page) });
  }
}

function caretAtEnd(element: Element, page: DOMRect): Omit<CharBox, "rune"> {
  const range = document.createRange();
  range.selectNodeContents(element);
  range.collapse(false);
  let rect = rangeRect(range, page, true);
  if (!rect) {
    range.selectNodeContents(element);
    const rects = [...range.getClientRects()].filter((item) => intersects(item, page, true));
    rect = rects[rects.length - 1];
  }
  const bounds = rect ?? element.getBoundingClientRect();
  return relativeRect(
    { left: bounds.right, right: bounds.right, top: bounds.top, bottom: bounds.bottom },
    page,
  );
}

function paragraphBreak(element: Element): boolean {
  return element.matches(BLOCKS) && !element.querySelector(BLOCKS);
}

function cellBreak(element: Element): boolean {
  return element.matches("td,th") && element.parentElement?.matches("tr") === true;
}

function endOfRow(element: Element): boolean {
  return !element.nextElementSibling?.matches("td,th");
}

function continuation(element: Element, pages: HTMLElement[], index: number): boolean {
  if (!element.hasAttribute("data-docx-paragraph-node-index")) return false;
  const nodeIndex = element.getAttribute("data-docx-paragraph-node-index");
  const selector = `[data-docx-paragraph-host="true"][data-docx-paragraph-node-index="${nodeIndex}"]`;
  return [...(pages[index + 1]?.querySelectorAll<HTMLElement>(selector) ?? [])].some(
    (next) => Number(next.dataset.docxParagraphStartLine) > 0,
  );
}

/** TreeWalker 按 DOM 文档顺序遍历；换行和 tab 由真实节点/Range 边界生成。 */
export function measurePage(
  surface: HTMLElement,
  index: number,
  pages: HTMLElement[],
  budget: { chars: number },
): WordPage {
  const page = surface.getBoundingClientRect();
  if (
    !Number.isFinite(page.width) ||
    !Number.isFinite(page.height) ||
    page.width <= 0 ||
    page.height <= 0
  )
    throw new Error("Word 页面尺寸无效");
  const chars: CharBox[] = [];
  const emit = (character: CharBox) => {
    if (chars.length >= LIMITS.pageChars || budget.chars >= LIMITS.documentChars)
      throw new Error("Word 字符超过单页 200000 / 全文 2000000 上限");
    chars.push(character);
    budget.chars += 1;
  };
  const separator = (element: Element, rune: number) => {
    emit({ rune, ...caretAtEnd(element, page) });
  };
  const walker = document.createTreeWalker(
    surface,
    NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT,
    {
      acceptNode: (node) =>
        (node instanceof Element && !visible(node)) ||
        (node instanceof Text && node.parentElement?.closest(TABS))
          ? NodeFilter.FILTER_REJECT
          : NodeFilter.FILTER_ACCEPT,
    },
  );
  const stack: Element[] = [surface];
  let current: Node | null;
  const close = (element: Element) => {
    if (!visible(element)) return;
    if (cellBreak(element)) {
      // 表格各单元格在 DOM 中串行；最后一段不多加换行，格间用 tab/行末换行。
      if (chars.at(-1)?.rune === 10) {
        chars.pop();
        budget.chars -= 1;
      }
      separator(element, endOfRow(element) ? 10 : 9);
    } else if (paragraphBreak(element) && !continuation(element, pages, index))
      separator(element, 10);
  };
  const emitTab = (tab: Element) => {
    const range = document.createRange();
    range.selectNodeContents(tab);
    const rect = rangeRect(range, page, true) ?? tab.getBoundingClientRect();
    if (intersects(rect, page, true)) emit({ rune: 9, ...relativeRect(rect, page) });
  };
  while ((current = walker.nextNode())) {
    while (stack.length > 1 && !stack.at(-1)!.contains(current)) close(stack.pop()!);
    if (current instanceof Text) textCharacters(current, page, emit);
    else if (current instanceof Element) {
      // tab 节点必须在离开所属段落前输出，末尾 tab 不能移到段落换行之后。
      if (current.matches(TABS)) emitTab(current);
      if (current.localName === "br") separator(current, 10);
      stack.push(current);
    }
  }
  while (stack.length > 1) close(stack.pop()!);
  const links: WordPage["links"] = [];
  for (const element of surface.querySelectorAll("a[href],a[xlink\\:href]")) {
    const href = sanitizeHref(element.getAttribute("href") ?? element.getAttribute("xlink:href"));
    if (!href || !visible(element)) continue;
    const range = document.createRange();
    range.selectNodeContents(element);
    const rects = [...range.getClientRects()].filter((rect) => intersects(rect, page));
    const seen = new Set<string>();
    for (const rect of rects) {
      const bounds = relativeRect(rect, page);
      const key = `${bounds.left},${bounds.top},${bounds.right},${bounds.bottom}`;
      if (seen.has(key)) continue;
      seen.add(key);
      if (links.length >= LIMITS.pageLinks) throw new Error("Word 链接超过单页上限");
      links.push({ href, ...bounds });
    }
  }
  const anchors: WordPage["anchors"] = [];
  for (const element of surface.querySelectorAll<HTMLElement>("[id],[data-office-anchor]")) {
    const id = element.dataset.officeAnchor ?? element.id;
    if (!sanitizeHref(`#${id}`) || !visible(element)) continue;
    const rect = element.getBoundingClientRect();
    if (rect.top < page.top || rect.top >= page.bottom) continue;
    if (anchors.length >= LIMITS.pageAnchors) throw new Error("Word 锚点超过单页上限");
    const bounds = relativeRect(rect, page);
    anchors.push({ id, left: bounds.left, top: bounds.top });
  }
  return { index, width: page.width, height: page.height, chars, links, anchors };
}
