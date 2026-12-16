/**
 * UTF-8 / UTF-16 文本截断安全工具。
 *
 * 4.2.1 修复：日志导出采样、文件正文读取和长文本截断如果直接按字节或 UTF-16 单元切分，
 * 会切在 UTF-8 多字节字符（中文常见 3 字节）或代理对中间，解码后立即变成 U+FFFD 乱码。
 * 这里集中提供按 UTF-8 序列边界裁剪尾/首字节、按码点截断字符串的纯函数，供桌面、服务与 CLI 复用。
 */

const MAX_UTF8_SEQUENCE_BYTES = 4;

function utf8SequenceLength(lead: number): number {
  if (lead >= 0xc2 && lead <= 0xdf) return 2;
  if (lead >= 0xe0 && lead <= 0xef) return 3;
  if (lead >= 0xf0 && lead <= 0xf4) return 4;
  return 0;
}

/**
 * 计算缓冲区尾部「尚未写完整的 UTF-8 序列」所占字节数（0–3）。
 * 用于截断读取/采样时，把切在字符中间的尾部字节移除，避免解码出 U+FFFD。
 */
export function getIncompleteUtf8TailLength(buffer: Uint8Array): number {
  const length = buffer.length;
  if (length === 0) return 0;

  let start = length - 1;
  const earliestStart = Math.max(0, length - MAX_UTF8_SEQUENCE_BYTES);
  // 跳过尾部 0–3 个续字节，定位最后一个候选首字节。
  while (start > earliestStart && (buffer[start]! & 0xc0) === 0x80) {
    start -= 1;
  }
  const lead = buffer[start];
  if (lead === undefined) return 0;
  const sequenceBytes = utf8SequenceLength(lead);
  if (sequenceBytes === 0) return 0;
  const availableBytes = length - start;
  if (availableBytes >= sequenceBytes) return 0;

  // 已有续字节必须全部合法，且满足首字节对第二字节的范围约束，避免把普通非法字节误删。
  for (let index = start + 1; index < length; index += 1) {
    if ((buffer[index]! & 0xc0) !== 0x80) return 0;
  }
  const second = buffer[start + 1];
  if (second !== undefined) {
    if (lead === 0xe0 && second < 0xa0) return 0;
    if (lead === 0xed && second >= 0xa0) return 0;
    if (lead === 0xf0 && second < 0x90) return 0;
    if (lead === 0xf4 && second >= 0x90) return 0;
  }
  return availableBytes;
}

/** 移除尾部不完整的 UTF-8 序列，返回原缓冲区的只读子视图（无拷贝）。 */
export function trimIncompleteUtf8Tail(buffer: Buffer): Buffer {
  const trimLength = getIncompleteUtf8TailLength(buffer);
  return trimLength > 0 ? buffer.subarray(0, buffer.length - trimLength) : buffer;
}

/**
 * 计算缓冲区开头落在 UTF-8 字符中间时，需要跳过的续字节个数（0–3）。
 * 用于按任意字节偏移读取文件/日志尾部时，避免把字符后半段解码成乱码。
 */
export function getLeadingUtf8ContinuationLength(buffer: Uint8Array): number {
  let count = 0;
  while (count < buffer.length && count < 3 && (buffer[count]! & 0xc0) === 0x80) {
    count += 1;
  }
  return count;
}

/** 跳过开头不完整的 UTF-8 续字节，返回从完整字符边界开始的子视图。 */
export function trimLeadingUtf8Continuation(buffer: Buffer): Buffer {
  const skipLength = getLeadingUtf8ContinuationLength(buffer);
  return skipLength > 0 ? buffer.subarray(skipLength) : buffer;
}

/**
 * 安全截断到最多 maxChars 个 UTF-16 单元，且不切在代理对中间。
 * 长度限制仍按 UTF-16 单元计（与 String.length / 存储上限一致），只回退一个高代理。
 */
export function truncateUtf16Safe(value: string, maxChars: number): string {
  if (maxChars <= 0) return "";
  if (value.length <= maxChars) return value;
  const candidate = value.slice(0, maxChars);
  const lastCode = candidate.charCodeAt(candidate.length - 1);
  // 高代理单独结尾说明切在代理对中间，回退一个单元保住完整码点。
  if (lastCode >= 0xd800 && lastCode <= 0xdbff) {
    return candidate.slice(0, -1);
  }
  return candidate;
}

/** 按 Unicode 码点（而非 UTF-16 单元）截断，避免把 emoji/生僻字切成半个代理对。 */
export function truncateCodePoints(value: string, maxCodePoints: number): string {
  if (maxCodePoints <= 0) return "";
  const codePoints = Array.from(value);
  return codePoints.length <= maxCodePoints
    ? value
    : codePoints.slice(0, maxCodePoints).join("");
}
