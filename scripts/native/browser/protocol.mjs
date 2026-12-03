// 浏览器内容引擎协议：一行一个 JSON；stdout 只承载协议，日志走 stderr。
// 与 Office 协议同源，但增加事件帧与浏览器专用上限。

export const MAX_PROTOCOL_BYTES = 160 * 1024 * 1024;
export const MAX_FRAME_BYTES = 8 * 1024 * 1024;
export const MAX_TABS = 32;
export const MAX_FRAME_SIDE = 4096;
export const MAX_FRAME_PIXELS = 24_000_000;

// assertProtocolSize 在序列化前按 JSON 实际字节计数，避免重复字符串把响应放大到无界。
export function assertProtocolSize(value, limit = MAX_PROTOCOL_BYTES) {
  let size = 0;
  const ancestors = new Set();
  const add = (bytes) => {
    size += bytes;
    if (size > limit) throw new Error("浏览器协议响应超过上限");
  };
  const stringBytes = (text) => {
    add(2);
    for (let i = 0; i < text.length; i += 1) {
      const code = text.charCodeAt(i);
      if (code === 34 || code === 92 || code === 8 || code === 9 || code === 10 || code === 12 || code === 13) add(2);
      else if (code < 32) add(6);
      else if (code < 128) add(1);
      else if (code < 2048) add(2);
      else if (code >= 0xd800 && code <= 0xdbff && text.charCodeAt(i + 1) >= 0xdc00 && text.charCodeAt(i + 1) <= 0xdfff) {
        add(4);
        i += 1;
      } else if (code >= 0xd800 && code <= 0xdfff) add(6);
      else add(3);
    }
  };
  const visit = (node, depth = 0) => {
    if (depth > 128) throw new Error("浏览器协议嵌套超过上限");
    if (node === null) {
      add(4);
      return;
    }
    if (typeof node === "string") {
      stringBytes(node);
      return;
    }
    if (typeof node === "number" || typeof node === "boolean") {
      add(String(node).length);
      return;
    }
    if (typeof node !== "object" || ancestors.has(node)) throw new Error("浏览器协议值无效或循环");
    ancestors.add(node);
    add(2);
    if (Array.isArray(node)) {
      for (const item of node) {
        add(1);
        visit(item, depth + 1);
      }
    } else {
      for (const [key, item] of Object.entries(node)) {
        if (item === undefined) continue;
        stringBytes(key);
        add(2);
        visit(item, depth + 1);
      }
    }
    ancestors.delete(node);
  };
  visit(value);
  return size;
}

export function encodeResponse(response) {
  assertProtocolSize(response);
  return JSON.stringify(response) + "\n";
}

// 帧事件单独限额；超出时丢弃整帧，而不是让 stdout 写入半行。
export function encodeFrame(event) {
  const payload = JSON.stringify(event) + "\n";
  if (Buffer.byteLength(payload) > MAX_FRAME_BYTES) return null;
  return payload;
}

export function clampFrameSize(width, height) {
  let w = Math.max(1, Math.min(MAX_FRAME_SIDE, Math.round(width)));
  let h = Math.max(1, Math.min(MAX_FRAME_SIDE, Math.round(height)));
  while (w * h > MAX_FRAME_PIXELS) {
    w = Math.max(1, Math.floor(w * 0.9));
    h = Math.max(1, Math.floor(h * 0.9));
  }
  return { width: w, height: h };
}
