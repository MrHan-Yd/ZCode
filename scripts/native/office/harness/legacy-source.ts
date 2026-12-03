import { parseDocx, packageToArrayBuffer } from "@extend-ai/react-docx";
import { prepareDocx } from "./archive.js";
import { protectLegacyUnicode } from "./legacy-unicode.js";

const WORD = "http://schemas.openxmlformats.org/wordprocessingml/2006/main";
function hardBreak(node: Node): boolean {
  return (
    node instanceof Element &&
    node.namespaceURI === WORD &&
    node.localName === "br" &&
    node.getAttributeNS(WORD, "type") === "page"
  );
}

/** 仅拆明确 hard break；克隆祖先的 paragraph/run properties，不估计分页。 */
function splitAtBreak(node: Node): Node[][] {
  if (hardBreak(node)) return [[], []];
  if (!(node instanceof Element)) return [[node.cloneNode(true)]];
  const properties = [...node.childNodes].filter(
    (child) =>
      child instanceof Element &&
      child.namespaceURI === WORD &&
      ["pPr", "rPr"].includes(child.localName),
  );
  const groups: Node[][] = [[]];
  for (const child of [...node.childNodes].filter((item) => !properties.includes(item))) {
    const parts = splitAtBreak(child);
    parts.forEach((part, index) => {
      if (index > 0) groups.push([]);
      groups.at(-1)!.push(...part);
    });
  }
  return groups.map((group) => {
    const clone = node.cloneNode(false) as Element;
    clone.append(...properties.map((property) => property.cloneNode(true)), ...group);
    return [clone];
  });
}

export function repairHardBreaks(source: string): string {
  const xml = new DOMParser().parseFromString(source, "application/xml");
  if (xml.querySelector("parsererror")) throw new Error("DOC source XML 损坏");
  // HTMLCollection 是 live：替换段落时先快照，避免跳过相邻硬分页。
  const paragraphs = Array.from(xml.getElementsByTagNameNS(WORD, "p"));
  for (const paragraph of paragraphs) {
    if (![...paragraph.getElementsByTagNameNS(WORD, "br")].some(hardBreak)) continue;
    const parts = splitAtBreak(paragraph).map((group) => group[0] as Element);
    parts.forEach((part, index) => {
      let properties = [...part.children].find(
        (child) => child.namespaceURI === WORD && child.localName === "pPr",
      );
      if (index > 0) {
        if (!properties) {
          properties = xml.createElementNS(WORD, "w:pPr");
          part.prepend(properties);
        }
        const before = xml.createElementNS(WORD, "w:pageBreakBefore");
        before.setAttributeNS(WORD, "w:val", "1");
        properties.prepend(before);
      }
      if (index < parts.length - 1)
        [...(properties?.getElementsByTagNameNS(WORD, "sectPr") ?? [])].forEach((section) =>
          section.remove(),
        );
      paragraph.parentNode!.insertBefore(part, paragraph);
    });
    paragraph.remove();
  }
  return new XMLSerializer().serializeToString(xml);
}

export async function prepareLegacy(
  buffer: ArrayBuffer,
  signal: AbortSignal,
): Promise<ArrayBuffer> {
  const bytes = new Uint8Array(buffer);
  const protection =
    bytes[0] === 0xd0 && bytes[1] === 0xcf
      ? protectLegacyUnicode(buffer)
      : { buffer, restore: (source: string) => source };
  const pkg = await parseDocx(protection.buffer);
  signal.throwIfAborted();
  for (const [name, part] of pkg.parts) {
    if (!/\.xml$/iu.test(name)) continue;
    // 安装版本把段内 page break 当作 soft break；在公开 source OOXML 修正后
    // 重新经 useDocxModel + 完整 Viewer 排版，不能让简易快照漏页。
    const source = protection.restore(part.content);
    part.content =
      source.includes("<w:br") && /w:type=["']page["']/u.test(source)
        ? repairHardBreaks(source)
        : source;
  }
  const prepared = await packageToArrayBuffer(pkg);
  signal.throwIfAborted();
  return prepareDocx(prepared, signal);
}
