import { LIMITS } from "./contract.js";
import { compoundStreams } from "./legacy-compound.js";

/**
 * react-docx 0.8.1 的 DOC WASM 把 UTF-16 surrogate 分别替换为 U+FFFD。
 * 仅保护 FIB/Clx 明确声明的 Unicode piece，用未占用 BMP 私用字符等长代换；
 * WASM 的 source XML 恢复后才建模型，字体/样式/分页仍全部交给原版引擎。
 */
export function protectLegacyUnicode(input: ArrayBuffer): {
  buffer: ArrayBuffer;
  restore: (xml: string) => string;
} {
  const { word, table } = compoundStreams(input);
  const fib = new DataView(word.data.buffer),
    clx = new DataView(table.data.buffer);
  const fail = () => {
    throw new Error("DOC Unicode 恢复: FIB/Clx 无效或不支持");
  };
  if (
    fib.getUint16(0, true) !== 0xa5ec ||
    fib.getUint16(2, true) < 0x00c1 ||
    fib.getUint16(10, true) & 0x8100
  )
    fail();
  let offset = 34 + fib.getUint16(32, true) * 2;
  if (offset + 2 > word.data.length) fail();
  offset += 2 + fib.getUint16(offset, true) * 4;
  if (offset + 2 + 34 * 8 > word.data.length || fib.getUint16(offset, true) < 34) fail();
  const start = fib.getUint32(offset + 2 + 33 * 8, true);
  const length = fib.getUint32(offset + 6 + 33 * 8, true);
  if (start + length > table.data.length) fail();
  let cursor = start;
  while (cursor + 3 <= start + length && clx.getUint8(cursor) === 1)
    cursor += 3 + clx.getUint16(cursor + 1, true);
  if (cursor + 5 > start + length || clx.getUint8(cursor) !== 2) fail();
  const size = clx.getUint32(cursor + 1, true),
    count = (size - 4) / 12;
  if (
    !Number.isInteger(count) ||
    count < 1 ||
    count > LIMITS.documentChars ||
    cursor + 5 + size > start + length
  )
    fail();
  const pieces: { offset: number; units: number }[] = [];
  const used = new Set<number>();
  let total = 0;
  for (let i = 0; i < count; i += 1) {
    const begin = clx.getUint32(cursor + 5 + i * 4, true),
      end = clx.getUint32(cursor + 9 + i * 4, true);
    const fc = clx.getUint32(cursor + 5 + (count + 1) * 4 + i * 8 + 2, true);
    const position = (fc & 0x3fffffff) / (fc & 0x40000000 ? 2 : 1);
    const units = end - begin;
    total += units;
    if (
      units < 0 ||
      total > LIMITS.documentChars ||
      position + units * (fc & 0x40000000 ? 1 : 2) > word.data.length
    )
      fail();
    if (fc & 0x40000000) continue;
    pieces.push({ offset: position, units });
    for (let j = 0; j < units; j += 1) used.add(fib.getUint16(position + j * 2, true));
  }
  const replacements = new Map<number, number>();
  let marker = 0xe000;
  const protect = (unit: number): number => {
    const existing = replacements.get(unit);
    if (existing !== undefined) return existing;
    while (marker <= 0xf8ff && used.has(marker)) marker += 1;
    if (marker > 0xf8ff) return fail();
    replacements.set(unit, marker);
    used.add(marker);
    return marker++;
  };
  for (const piece of pieces) {
    for (let i = 0; i + 1 < piece.units; i += 1) {
      const position = piece.offset + i * 2;
      const high = fib.getUint16(position, true),
        low = fib.getUint16(position + 2, true);
      if (high < 0xd800 || high > 0xdbff || low < 0xdc00 || low > 0xdfff) continue;
      fib.setUint16(position, protect(high), true);
      fib.setUint16(position + 2, protect(low), true);
      i += 1;
    }
  }
  if (replacements.size === 0) return { buffer: input, restore: (xml) => xml };
  const copy = input.slice(0),
    bytes = new Uint8Array(copy);
  word.chunks.forEach((chunk) =>
    bytes.set(word.data.subarray(chunk.from, chunk.from + chunk.length), chunk.file),
  );
  const reverse = new Map(
    [...replacements].map(([unit, protectedUnit]) => [
      String.fromCharCode(protectedUnit),
      String.fromCharCode(unit),
    ]),
  );
  return {
    buffer: copy,
    restore: (xml) =>
      xml.replace(/[\ue000-\uf8ff]/gu, (character) => reverse.get(character) ?? character),
  };
}
