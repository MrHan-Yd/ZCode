import assert from "node:assert/strict";
import { setImmediate } from "node:timers/promises";
import { test } from "node:test";
import { openExcel } from "./excel.mjs";
import { excelFixture } from "./excel-fixtures.mjs";

function multiBatchFixture() {
  const rows = Array.from(
    { length: 1024 },
    (_, row) => `<row r="${row + 1}"><c r="A${row + 1}"><v>${row + 1}</v></c></row>`,
  ).join("");
  return excelFixture({
    extra: {
      "xl/worksheets/sheet1.xml": `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>${rows}</sheetData></worksheet>`,
    },
  });
}

test("readCancelled is observed between real WASM row batches and does not close the document", async () => {
  const document = await openExcel(multiBatchFixture(), "cancel.xlsx");
  try {
    const controller = new AbortController();
    const request = document.readSheet(0, controller.signal);
    const rejection = assert.rejects(request, /取消|cancel/i);
    await setImmediate();
    controller.abort();
    await rejection;
    const successful = await document.readSheet(0);
    assert.equal(successful.rows, 1024);
    assert.equal(successful.cells.length, 1024);
    const preAborted = new AbortController();
    preAborted.abort();
    await assert.rejects(document.readSheet(0, preAborted.signal), /取消|cancel/i);
  } finally {
    document.close();
  }
});

test("close interrupts in-flight batches and releases worksheet before workbook without double-free", async () => {
  const first = await openExcel(multiBatchFixture(), "close.xlsx");
  const other = await openExcel(excelFixture({ cache: "88" }), "other.xlsx");
  try {
    const a = first.readSheet(0);
    const b = first.readSheet(0);
    const rejectA = assert.rejects(a, /关闭|closed/i);
    const rejectB = assert.rejects(b, /关闭|closed/i);
    await setImmediate();
    first.close();
    first.close();
    await Promise.all([rejectA, rejectB]);
    await assert.rejects(first.readSheet(0), /关闭|closed/i);
    const unaffected = await other.readSheet(0);
    assert.equal(unaffected.cells.find((cell) => cell.formula)?.text, "88.00");
  } finally {
    first.close();
    other.close();
  }
});
