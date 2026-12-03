import JSZip from "jszip";
import { LIMITS } from "./contract.js";
import { sanitizeHref, sanitizeDom } from "./safety.js";

const REL_NS = "http://schemas.openxmlformats.org/package/2006/relationships";
const XML = /(?:\.xml|\.rels)$/iu;
const BLOCKED_REL = /\/(?:aFChunk|oleObject|package|vbaProject|attachedTemplate)$/iu;

export function decodeInput(value: string): ArrayBuffer {
  if (typeof value !== "string" || !value) throw new Error("Word 文件为空或 base64 无效");
  if (value.length > Math.ceil(LIMITS.fileBytes / 3) * 4)
    throw new Error("Word 文件超过 25 MiB 上限");
  if (value.length % 4 !== 0 || !/^[A-Za-z0-9+/]*={0,2}$/u.test(value))
    throw new Error("Word base64 无效");
  let decoded: string;
  try {
    decoded = atob(value);
  } catch {
    throw new Error("Word base64 无效");
  }
  if (decoded.length === 0 || decoded.length > LIMITS.fileBytes)
    throw new Error("Word 文件为空或超过上限");
  return Uint8Array.from(decoded, (character) => character.charCodeAt(0)).buffer;
}

/** ZIP central directory 在解压前检查，避免先 inflate 才发现压缩炸弹。 */
export function inspectZip(bytes: Uint8Array): string[] {
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  let eocd = -1;
  for (let i = bytes.length - 22; i >= Math.max(0, bytes.length - 65_557); i -= 1) {
    if (
      view.getUint32(i, true) === 0x06054b50 &&
      i + 22 + view.getUint16(i + 20, true) === bytes.length
    ) {
      eocd = i;
      break;
    }
  }
  if (eocd < 0) throw new Error("Word ZIP 目录损坏");
  const count = view.getUint16(eocd + 10, true);
  const centralSize = view.getUint32(eocd + 12, true);
  let offset = view.getUint32(eocd + 16, true);
  if (
    view.getUint16(eocd + 4, true) ||
    view.getUint16(eocd + 6, true) ||
    count !== view.getUint16(eocd + 8, true) ||
    count === 0xffff ||
    count > LIMITS.archiveEntries ||
    offset + centralSize !== eocd
  )
    throw new Error("Word ZIP 分卷/ZIP64/部件数量无效或超过上限");
  const names = new Set<string>();
  let expanded = 0;
  for (let i = 0; i < count; i += 1) {
    if (offset + 46 > eocd || view.getUint32(offset, true) !== 0x02014b50)
      throw new Error("Word ZIP 部件目录损坏");
    const flags = view.getUint16(offset + 8, true);
    const compression = view.getUint16(offset + 10, true);
    const size = view.getUint32(offset + 24, true);
    const nameLength = view.getUint16(offset + 28, true);
    const local = view.getUint32(offset + 42, true);
    const end =
      offset +
      46 +
      nameLength +
      view.getUint16(offset + 30, true) +
      view.getUint16(offset + 32, true);
    if (
      end > eocd ||
      local + 30 > offset ||
      view.getUint32(local, true) !== 0x04034b50 ||
      flags & 1 ||
      ![0, 8].includes(compression)
    )
      throw new Error("Word ZIP 加密或部件无效");
    expanded += size;
    if (size > LIMITS.partBytes || expanded > LIMITS.expandedBytes)
      throw new Error("Word 解压部件超过上限");
    const name = new TextDecoder("utf-8", { fatal: true }).decode(
      bytes.subarray(offset + 46, offset + 46 + nameLength),
    );
    if (
      !name ||
      name.includes("\\") ||
      name.startsWith("/") ||
      name.split("/").some((part) => part === ".." || part === ".") ||
      names.has(name)
    )
      throw new Error("Word ZIP 路径或重复部件无效");
    names.add(name);
    offset = end;
  }
  if (offset !== eocd || !names.has("[Content_Types].xml")) throw new Error("Word ZIP 目录无效");
  return [...names];
}

function readXml(text: string, name: string): XMLDocument {
  if (/<!DOCTYPE|<!ENTITY/iu.test(text)) throw new Error("Word XML 不允许 DTD/实体");
  const xml = new DOMParser().parseFromString(text, "application/xml");
  if (xml.querySelector("parsererror")) throw new Error(`Word XML 部件损坏: ${name}`);
  return xml;
}

function resolvePart(relationshipPart: string, target: string): string | null {
  if (!target || target.includes("\\") || /[?#]/u.test(target)) return null;
  const folder = relationshipPart === "_rels/.rels" ? [] : relationshipPart.split("/").slice(0, -2);
  const parts = target.startsWith("/") ? [] : folder;
  for (const part of target.split("/")) {
    if (!part || part === ".") continue;
    if (part === "..") {
      if (parts.length === 0) return null;
      parts.pop();
    } else parts.push(part);
  }
  return parts.join("/");
}

function cleanRelationships(xml: XMLDocument, name: string, files: Set<string>): void {
  const relationships = Array.from(xml.getElementsByTagNameNS(REL_NS, "Relationship"));
  for (const rel of relationships) {
    const type = rel.getAttribute("Type") ?? "";
    const target = rel.getAttribute("Target") ?? "";
    if (/\/hyperlink$/iu.test(type)) {
      const safe = sanitizeHref(target);
      if (safe === null) rel.remove();
      else rel.setAttribute("Target", safe);
    } else {
      const part = resolvePart(name, target);
      if (
        BLOCKED_REL.test(type) ||
        rel.getAttribute("TargetMode")?.toLowerCase() === "external" ||
        !part ||
        !files.has(part)
      )
        rel.remove();
    }
  }
}

/** 安全清洗只在本内容上下文处理授权字节；不读取 path，不调用网络。 */
export async function prepareDocx(buffer: ArrayBuffer, signal: AbortSignal): Promise<ArrayBuffer> {
  const names = inspectZip(new Uint8Array(buffer));
  const archive = await JSZip.loadAsync(buffer, { checkCRC32: true });
  const files = new Set(names);
  let expanded = 0;
  for (const name of names) {
    signal.throwIfAborted();
    if (name.endsWith("/")) continue;
    const item = archive.file(name);
    if (!item) throw new Error("Word ZIP 部件缺失");
    const bytes = await item.async("uint8array");
    expanded += bytes.length;
    if (bytes.length > LIMITS.partBytes || expanded > LIMITS.expandedBytes)
      throw new Error("Word 解压数据超过上限");
    if (/vbaProject|^word\/embeddings\//iu.test(name)) {
      archive.remove(name);
      continue;
    }
    if (!XML.test(name) && !/\.svg$/iu.test(name)) continue;
    const xml = readXml(new TextDecoder().decode(bytes), name);
    if (/\.rels$/iu.test(name)) cleanRelationships(xml, name, files);
    else if (/\.svg$/iu.test(name)) sanitizeDom(xml);
    else {
      Array.from(xml.getElementsByTagNameNS("*", "altChunk")).forEach((node) => node.remove());
      for (const node of xml.getElementsByTagNameNS("*", "hyperlink")) {
        const attributes = Array.from(node.attributes);
        for (const attr of attributes) {
          if (attr.localName === "anchor" && sanitizeHref(`#${attr.value}`) === null)
            node.removeAttributeNode(attr);
        }
      }
    }
    archive.file(name, new XMLSerializer().serializeToString(xml));
  }
  signal.throwIfAborted();
  return archive.generateAsync({ type: "arraybuffer", compression: "DEFLATE" });
}
