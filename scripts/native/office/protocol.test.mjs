import assert from "node:assert/strict";
import test from "node:test";
import { assertProtocolSize, decodeOfficeBase64, encodeOfficeResponse } from "./protocol.mjs";
import { createOfficeHost } from "./main.mjs";
import { excelFixture } from "./excel-fixtures.mjs";


test("base64 uses bounded linear validation for normal multi-megabyte Office files", () => {
  const bytes = Buffer.alloc(5 * 1024 * 1024, 0x50);
  assert.deepEqual(decodeOfficeBase64(bytes.toString("base64")), bytes);
  for (const text of ["", "a", "AAA=AAAA", "====", "AA?=", "AA==\n"]) assert.throws(() => decodeOfficeBase64(text), /base64|上限/);
});

test("response sizing accounts for escaped strings and rejects before oversized serialization", () => {
  const response = { id: "request-1", result: { text: "中文😀\t\n\"\\\u0000", absent: undefined } };
  assert.ok(assertProtocolSize(response) >= Buffer.byteLength(JSON.stringify(response)));
  assert.equal(JSON.parse(encodeOfficeResponse(response)).result.text, response.result.text);
  assert.throws(() => assertProtocolSize({ result: [{ font: "x".repeat(1000) }, { font: "x".repeat(1000) }] }, 1500), /超过上限/);
  const cyclic = {}; cyclic.next = cyclic;
  assert.throws(() => assertProtocolSize(cyclic), /循环/);
});

test("Office host rejects a cancelled read without closing the admitted document", async () => {
  const host = createOfficeHost();
  try {
    const opened = await host.dispatch({ id: "open-1", method: "open", source: { kind: "excel", path: "fixture.xlsx", data: Buffer.from(excelFixture()).toString("base64") } });
    const reading = host.dispatch({ id: "read-1", method: "readSheet", documentId: opened.documentId, index: 0 });
    const rejected = assert.rejects(reading, /取消/);
    await host.dispatch({ id: "cancel-1", method: "cancel", targetId: "read-1" });
    await rejected;
    const sheet = await host.dispatch({ id: "read-2", method: "readSheet", documentId: opened.documentId, index: 0 });
    assert.equal(sheet.cells.find((cell) => cell.row === 0 && cell.column === 2).text, "99.00");
    await host.dispatch({ id: "close-1", method: "close", documentId: opened.documentId });
    await assert.rejects(host.dispatch({ id: "read-3", method: "readSheet", documentId: opened.documentId, index: 0 }), /租约不存在/);
  } finally { await host.close(); }
});
