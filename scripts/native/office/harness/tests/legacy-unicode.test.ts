import assert from "node:assert/strict";
import { test } from "node:test";
import { parseDocx } from "@extend-ai/react-docx";
import { protectLegacyUnicode } from "../legacy-unicode.js";
import { legacyDocFixture } from "./fixtures.js";

test("CFB Unicode bridge restores actual supplementary characters through installed DOC WASM", async () => {
  const original = legacyDocFixture("旧格式😀𠮷\ue000\t制表\r");
  const snapshot = original.slice();
  const protection = protectLegacyUnicode(original.buffer as ArrayBuffer);
  assert.deepEqual(original, snapshot, "must not modify authorized input");
  const parsed = await parseDocx(protection.buffer);
  const xml = protection.restore(parsed.parts.get("word/document.xml")!.content);
  assert.ok(xml.includes("旧格式😀𠮷\ue000"), xml);
  assert.ok(xml.includes("<w:tab"), xml);
  assert.ok(!xml.includes("��"), xml);
});

test("CFB Unicode bridge is byte-identical for BMP documents and rejects malformed streams", () => {
  const bmp = legacyDocFixture("中文\t制表\r");
  assert.equal(protectLegacyUnicode(bmp.buffer as ArrayBuffer).buffer, bmp.buffer);
  assert.throws(() => protectLegacyUnicode(new ArrayBuffer(512)), /CFB/u);
  const cycle = legacyDocFixture();
  new DataView(cycle.buffer).setUint32(512 + 17 * 512 + 4, 1, true);
  assert.throws(() => protectLegacyUnicode(cycle.buffer as ArrayBuffer), /CFB/u);
});
