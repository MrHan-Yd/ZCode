import { Readable } from "node:stream";
import { createInflateRaw, crc32 } from "node:zlib";
import { excelXmlMetadata } from "./excel-xml.mjs";

export const EXCEL_LIMITS = Object.freeze({
  fileBytes: 25 * 1024 * 1024,
  worksheetBytes: 200 * 1024 * 1024,
  stringsBytes: 50 * 1024 * 1024,
  totalBytes: 256 * 1024 * 1024,
  cells: 1_000_000,
  rows: 1_048_576,
  columns: 16_384,
  arrayRows: 100_000,
  arrayColumns: 4096,
  sheets: 1024,
  entries: 16_384,
});

const OLE = [0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1];
const invalid = (message) => new Error(`Excel ZIP 损坏或不支持：${message}`);
const overLimit = (message) => new Error(`Excel 资源超过上限：${message}`);

export function assertExcelInput(data) {
  if (!(data instanceof Uint8Array) || data.byteLength === 0) throw invalid("文件为空或字节无效");
  if (data.byteLength > EXCEL_LIMITS.fileBytes) throw overLimit("原始文件 25 MiB");
}

function centralDirectory(bytes) {
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  let eocd = -1;
  for (let i = bytes.length - 22; i >= Math.max(0, bytes.length - 65557); i -= 1) {
    if (
      view.getUint32(i, true) === 0x06054b50 &&
      i + 22 + view.getUint16(i + 20, true) === bytes.length
    ) {
      eocd = i;
      break;
    }
  }
  if (eocd < 0) throw invalid("缺少中央目录");
  const count = view.getUint16(eocd + 10, true);
  const size = view.getUint32(eocd + 12, true);
  let offset = view.getUint32(eocd + 16, true);
  const end = offset + size;
  if (
    view.getUint16(eocd + 4, true) ||
    view.getUint16(eocd + 6, true) ||
    count !== view.getUint16(eocd + 8, true) ||
    end !== eocd
  )
    throw invalid("多卷/ZIP64/目录边界");
  if (count === 0 || count > EXCEL_LIMITS.entries) throw overLimit("ZIP 部件数量");
  const decoder = new TextDecoder("utf-8", { fatal: true });
  const names = new Set();
  const entries = [];
  let total = 0;
  for (let i = 0; i < count; i += 1) {
    if (offset + 46 > end || view.getUint32(offset, true) !== 0x02014b50)
      throw invalid("中央目录记录");
    const flags = view.getUint16(offset + 8, true);
    const method = view.getUint16(offset + 10, true);
    const compressed = view.getUint32(offset + 20, true);
    const uncompressed = view.getUint32(offset + 24, true);
    const nameLength = view.getUint16(offset + 28, true);
    const nameStart = offset + 46;
    const next =
      nameStart +
      nameLength +
      view.getUint16(offset + 30, true) +
      view.getUint16(offset + 32, true);
    if (
      next > end ||
      !nameLength ||
      flags & 1 ||
      (method !== 0 && method !== 8) ||
      compressed === 0xffffffff ||
      uncompressed === 0xffffffff
    )
      throw invalid("加密/压缩/ZIP64/记录长度");
    const name = decoder.decode(bytes.subarray(nameStart, nameStart + nameLength));
    if (
      name.startsWith("/") ||
      name.includes("\\") ||
      name.includes("\0") ||
      name.split("/").includes("..") ||
      names.has(name)
    )
      throw invalid("ZIP 部件路径或重复名称");
    names.add(name);
    const limit = /^xl\/worksheets\/[^/]+\.xml$/i.test(name)
      ? EXCEL_LIMITS.worksheetBytes
      : /^xl\/sharedStrings\.xml$/i.test(name)
        ? EXCEL_LIMITS.stringsBytes
        : EXCEL_LIMITS.totalBytes;
    if (uncompressed > limit) throw overLimit(`${name} 解压大小`);
    total += uncompressed;
    if (total > EXCEL_LIMITS.totalBytes) throw overLimit("解压总量 256 MiB");
    const local = view.getUint32(offset + 42, true);
    if (local + 30 > end || view.getUint32(local, true) !== 0x04034b50)
      throw invalid("本地部件记录");
    const localNameLength = view.getUint16(local + 26, true);
    const dataStart = local + 30 + localNameLength + view.getUint16(local + 28, true);
    if (
      view.getUint16(local + 8, true) !== method ||
      view.getUint16(local + 6, true) !== flags ||
      dataStart + compressed > view.getUint32(eocd + 16, true)
    )
      throw invalid("本地记录或压缩大小");
    if (decoder.decode(bytes.subarray(local + 30, local + 30 + localNameLength)) !== name)
      throw invalid("本地/中央目录名称不一致");
    entries.push({
      name,
      method,
      compressed,
      uncompressed,
      dataStart,
      crc: view.getUint32(offset + 16, true),
    });
    offset = next;
  }
  if (offset !== end) throw invalid("中央目录长度");
  return entries;
}

async function inflateEntry(bytes, entry, consumer) {
  const compressed = bytes.subarray(entry.dataStart, entry.dataStart + entry.compressed);
  const source = Readable.from([compressed]);
  const stream = entry.method === 8 ? source.pipe(createInflateRaw()) : source;
  let size = 0;
  let crc = 0;
  try {
    for await (const chunk of stream) {
      size += chunk.length;
      // 中央目录可伪造为小尺寸；逐块验证实际产出，避免先完整解压再发现 ZIP bomb。
      if (size > entry.uncompressed) throw invalid("实际解压大小超出声明");
      crc = crc32(chunk, crc);
      consumer?.write(chunk);
    }
    if (size !== entry.uncompressed || crc !== entry.crc) throw invalid("解压大小或 CRC 校验失败");
    consumer?.end();
  } catch (error) {
    throw invalid(`解压/解析失败 (${error.message})`);
  } finally {
    stream.destroy();
    source.destroy();
  }
}

/** Preflight and actual streamed inflation are completed before allocating the WASM workbook. */
export async function inspectExcelArchive(data) {
  assertExcelInput(data);
  if (OLE.every((byte, index) => data[index] === byte)) return null;
  if (data[0] !== 0x50 || data[1] !== 0x4b) throw invalid("不是 OOXML ZIP 或 legacy XLS OLE");
  const entries = centralDirectory(data);
  const metadata = excelXmlMetadata(EXCEL_LIMITS);
  for (const entry of entries) await inflateEntry(data, entry, metadata.consumer(entry.name));
  return metadata.result();
}
