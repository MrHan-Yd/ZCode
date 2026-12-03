import { LIMITS } from "./contract.js";

interface Chunk {
  from: number;
  file: number;
  length: number;
}
interface Stream {
  data: Uint8Array;
  chunks: Chunk[];
}
/** 仅读取 FIB/Clx 所需 CFB streams；不实现文档、样式或分页解析。 */
export function compoundStreams(input: ArrayBuffer): { word: Stream; table: Stream } {
  const bytes = new Uint8Array(input);
  const header = new DataView(input);
  const fail = () => {
    throw new Error("DOC Unicode 恢复: CFB stream 无效或超过上限");
  };
  if (
    bytes.length < 512 ||
    bytes.length > LIMITS.fileBytes ||
    header.getUint32(0, true) !== 0xe011cfd0 ||
    header.getUint32(4, true) !== 0xe11ab1a1 ||
    header.getUint16(28, true) !== 0xfffe
  )
    fail();
  const side = 2 ** header.getUint16(30, true);
  if (![512, 4096].includes(side) || header.getUint16(32, true) !== 6) fail();
  const sector = (id: number) => {
    const offset = (id + 1) * side;
    if (!Number.isInteger(id) || id < 0 || offset + side > bytes.length) fail();
    return new DataView(input, offset, side);
  };
  const fatIds: number[] = [];
  for (let i = 0; i < 109; i += 1) {
    const id = header.getUint32(76 + i * 4, true);
    if (id < 0xfffffffa) fatIds.push(id);
  }
  let difat = header.getUint32(68, true);
  const visitedDifat = new Set<number>();
  for (let i = 0; i < header.getUint32(72, true); i += 1) {
    if (visitedDifat.has(difat)) fail();
    visitedDifat.add(difat);
    const block = sector(difat);
    for (let j = 0; j < side / 4 - 1; j += 1) {
      const id = block.getUint32(j * 4, true);
      if (id < 0xfffffffa) fatIds.push(id);
    }
    difat = block.getUint32(side - 4, true);
  }
  if (fatIds.length !== header.getUint32(44, true)) fail();
  const fat = fatIds.flatMap((id) =>
    Array.from({ length: side / 4 }, (_, i) => sector(id).getUint32(i * 4, true)),
  );
  const read = (first: number, size = LIMITS.fileBytes, mini = false): Stream => {
    const chunks: Chunk[] = [];
    const visited = new Set<number>();
    let id = first,
      length = 0;
    while (id < 0xfffffffa && length < size) {
      if (visited.has(id) || visited.size > bytes.length / 64) fail();
      visited.add(id);
      const stride = mini ? 64 : side;
      const count = Math.min(stride, size - length);
      const base = mini ? root.chunks[Math.floor((id * 64) / side)] : undefined;
      const offset = mini ? (base?.file ?? -bytes.length) + ((id * 64) % side) : (id + 1) * side;
      if (offset < 0 || offset + count > bytes.length) fail();
      chunks.push({ from: length, file: offset, length: count });
      length += count;
      id = (mini ? miniFat : fat)[id] ?? 0xffffffff;
    }
    if (size !== LIMITS.fileBytes && length !== size) fail();
    const data = new Uint8Array(length);
    chunks.forEach((chunk) =>
      data.set(bytes.subarray(chunk.file, chunk.file + chunk.length), chunk.from),
    );
    return { data, chunks };
  };
  const directory = read(header.getUint32(48, true)).data;
  const entries = new Map<string, { first: number; size: number }>();
  for (let offset = 0; offset + 128 <= directory.length; offset += 128) {
    const entry = new DataView(directory.buffer, offset, 128);
    const length = entry.getUint16(64, true),
      type = entry.getUint8(66);
    if (type !== 2 && type !== 5) continue;
    if (length < 2 || length > 64 || entry.getUint32(124, true)) fail();
    const name = new TextDecoder("utf-16le").decode(
      directory.subarray(offset, offset + length - 2),
    );
    if (entries.has(name)) fail();
    entries.set(name, { first: entry.getUint32(116, true), size: entry.getUint32(120, true) });
  }
  const rootEntry = entries.get("Root Entry");
  const root = rootEntry
    ? read(rootEntry.first, rootEntry.size)
    : { data: new Uint8Array(), chunks: [] };
  const miniBytes = read(header.getUint32(60, true), header.getUint32(64, true) * side).data;
  const miniView = new DataView(miniBytes.buffer);
  const miniFat = Array.from({ length: miniBytes.length / 4 }, (_, i) =>
    miniView.getUint32(i * 4, true),
  );
  const stream = (name: string): Stream => {
    const entry = entries.get(name);
    if (!entry || entry.size > LIMITS.fileBytes) return fail();
    return read(entry.first, entry.size, entry.size < header.getUint32(56, true));
  };
  const word = stream("WordDocument");
  if (word.data.length < 154) fail();
  const table = stream(
    new DataView(word.data.buffer).getUint16(10, true) & 0x0200 ? "1Table" : "0Table",
  );
  return { word, table };
}
