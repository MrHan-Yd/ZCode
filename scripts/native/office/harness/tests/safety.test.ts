import assert from "node:assert/strict";
import { test } from "node:test";
import { sanitizeHref } from "../safety.js";
import { decodeInput, inspectZip } from "../archive.js";
import { LIMITS } from "../contract.js";
import { docxFixture } from "./fixtures.js";

test("Office href only admits absolute web URLs and nonempty safe anchors", () => {
  for (const value of [
    "https://example.com/a?q=中文",
    "HTTP://example.com",
    "#章节_😀",
    "  #bookmark  ",
  ]) {
    assert.equal(sanitizeHref(value), value.trim());
  }
  for (const value of [
    null,
    1,
    "",
    "#",
    "#a b",
    "#a\tb",
    "#a<b",
    '#a"b',
    "#a'b",
    "#a>b",
    "#a\u0085b",
    "javascript:alert(1)",
    "java\nscript:1",
    "data:text/html,1",
    "file:///C:/a",
    "mailto:a@example.com",
    "../relative",
    "/relative",
    "//example.com",
    "https://a\u0000b",
    "https://",
    "https:relative",
  ]) {
    assert.equal(sanitizeHref(value), null, String(value));
  }
});

test("base64 validation fails before decoding empty/invalid/oversized input", () => {
  assert.deepEqual([...new Uint8Array(decodeInput("AQID"))], [1, 2, 3]);
  for (const value of ["", "!AAA", "AA", "AQID\n", "A==="]) {
    assert.throws(() => decodeInput(value), /base64|为空/u);
  }
  assert.throws(() => decodeInput("A".repeat(Math.ceil(LIMITS.fileBytes / 3) * 4 + 4)), /上限/u);
});

test("ZIP inspection bounds expansion before any inflation", () => {
  const bytes = docxFixture();
  assert.ok(inspectZip(bytes).includes("word/document.xml"));
  const broken = bytes.slice();
  const view = new DataView(broken.buffer, broken.byteOffset, broken.byteLength);
  for (let offset = 0; offset + 46 <= broken.length; offset += 1) {
    if (view.getUint32(offset, true) !== 0x02014b50) continue;
    view.setUint32(offset + 24, LIMITS.partBytes + 1, true);
    break;
  }
  assert.throws(() => inspectZip(broken), /上限/u);
  assert.throws(() => inspectZip(new Uint8Array([80, 75, 3, 4])), /ZIP/u);
});
