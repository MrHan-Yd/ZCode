import assert from "node:assert/strict";
import test from "node:test";

import { assertProtocolSize, clampFrameSize, encodeFrame, encodeResponse, MAX_FRAME_BYTES, MAX_FRAME_PIXELS, MAX_FRAME_SIDE } from "./protocol.mjs";

test("协议限额按 JSON 实际字节计数", () => {
  assert.ok(assertProtocolSize({ a: "x" }) > 0);
  assert.throws(() => assertProtocolSize({ a: "x".repeat(64) }, 20), /超过上限/);
  assert.throws(() => assertProtocolSize({ a: 1, b: { c: 2 } }, 4), /超过上限/);
});

test("协议拒绝循环引用与过深嵌套", () => {
  const cyclic = {};
  cyclic.self = cyclic;
  assert.throws(() => assertProtocolSize(cyclic), /循环/);
  let deep = {};
  let cursor = deep;
  for (let i = 0; i < 140; i += 1) {
    cursor.next = {};
    cursor = cursor.next;
  }
  assert.throws(() => assertProtocolSize(deep), /嵌套/);
});

test("响应以换行结束且保留 id", () => {
  const line = encodeResponse({ id: "browser-1", result: { ok: true } });
  assert.equal(line.at(-1), "\n");
  assert.equal(JSON.parse(line).id, "browser-1");
});

test("帧超过上限时整帧丢弃", () => {
  assert.ok(encodeFrame({ event: "frame", data: "A".repeat(32) }));
  assert.equal(encodeFrame({ event: "frame", data: "A".repeat(MAX_FRAME_BYTES) }), null);
});

test("帧尺寸受单边与像素上限约束", () => {
  assert.deepEqual(clampFrameSize(800, 600), { width: 800, height: 600 });
  const huge = clampFrameSize(9000, 5000);
  assert.ok(huge.width <= MAX_FRAME_SIDE && huge.height <= MAX_FRAME_SIDE);
  assert.ok(huge.width * huge.height <= MAX_FRAME_PIXELS);
});
