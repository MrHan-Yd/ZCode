export const MAX_PROTOCOL_BYTES = 160 * 1024 * 1024;
export const MAX_OFFICE_BYTES = 25 * 1024 * 1024;

export function decodeOfficeBase64(value) {
  if (typeof value !== "string" || value.length === 0 || value.length % 4 !== 0 || value.length > Math.ceil(MAX_OFFICE_BYTES / 3) * 4) {
    throw new Error("Office 字节超过上限或 base64 无效");
  }
  const padding = value.endsWith("==") ? 2 : value.endsWith("=") ? 1 : 0;
  const end = value.length - padding;
  // 重复分组正则在合法的大文件上会耗尽 V8 栈；只做线性字符与 padding 检验。
  for (let i = 0; i < end; i += 1) {
    const code = value.charCodeAt(i);
    if (!(code >= 65 && code <= 90 || code >= 97 && code <= 122 || code >= 48 && code <= 57 || code === 43 || code === 47)) {
      throw new Error("Office base64 无效");
    }
  }
  const bytes = Buffer.from(value, "base64");
  if (bytes.length === 0 || bytes.length > MAX_OFFICE_BYTES) throw new Error("Office 文件为空或超过 25 MiB 上限");
  return bytes;
}

// 在序列化前按 JSON 实际字节上界检查，避免高度重复的样式使小文件生成无界响应。
export function assertProtocolSize(value, limit = MAX_PROTOCOL_BYTES) {
  let size = 0;
  const ancestors = new Set();
  const add = (bytes) => { size += bytes; if (size > limit) throw new Error("Office 协议响应超过上限"); };
  const stringBytes = (text) => {
    add(2);
    for (let i = 0; i < text.length; i += 1) {
      const code = text.charCodeAt(i);
      if (code === 34 || code === 92 || code === 8 || code === 9 || code === 10 || code === 12 || code === 13) add(2);
      else if (code < 32) add(6);
      else if (code < 128) add(1);
      else if (code < 2048) add(2);
      else if (code >= 0xd800 && code <= 0xdbff && text.charCodeAt(i + 1) >= 0xdc00 && text.charCodeAt(i + 1) <= 0xdfff) { add(4); i += 1; }
      else if (code >= 0xd800 && code <= 0xdfff) add(6);
      else add(3);
    }
  };
  const visit = (node, depth = 0) => {
    if (depth > 128) throw new Error("Office 协议嵌套超过上限");
    if (node === null) { add(4); return; }
    if (typeof node === "string") { stringBytes(node); return; }
    if (typeof node === "number" || typeof node === "boolean") { add(String(node).length); return; }
    if (typeof node !== "object" || ancestors.has(node)) throw new Error("Office 协议值无效或循环");
    ancestors.add(node);
    add(2);
    if (Array.isArray(node)) {
      for (const item of node) { add(1); visit(item, depth + 1); }
    } else {
      for (const [key, item] of Object.entries(node)) {
        if (item === undefined) continue;
        stringBytes(key); add(2); visit(item, depth + 1);
      }
    }
    ancestors.delete(node);
  };
  visit(value);
  return size;
}

export function encodeOfficeResponse(response) {
  assertProtocolSize(response);
  return JSON.stringify(response) + "\n";
}
