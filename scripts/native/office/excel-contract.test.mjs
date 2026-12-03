// @ts-check
import assert from "node:assert/strict";
import { test } from "node:test";
import { openExcel } from "./excel.mjs";
import { excelFixture } from "./excel-fixtures.mjs";

/** @typedef {import('./contract.js').OfficeSheet} OfficeSheet */
/** @typedef {import('./contract.js').OfficeCellStyle} OfficeCellStyle */
/** @typedef {import('./excel.mjs').ExcelDocument} ExcelDocument */

/** Compile-time and runtime consumer of the shared Go/Node Office wire contract. */
test("public Excel document returns only the strict OfficeSheet wire fields", async () => {
  /** @type {(data: Uint8Array, sourcePath: string) => Promise<ExcelDocument>} */
  const open = openExcel;
  const document = await open(excelFixture(), "contract.xlsx");
  /** @type {(index: number, signal?: AbortSignal) => Promise<OfficeSheet>} */
  const readSheet = document.readSheet;
  try {
    /** @type {OfficeSheet} */
    const sheet = await readSheet(0, new AbortController().signal);
    /** @type {OfficeCellStyle} */
    const style = sheet.cells[0].style;
    assert.equal(document.model.kind, "excel");
    assert.equal(typeof sheet.index, "number");
    assert.equal(typeof sheet.name, "string");
    assert.equal(sheet.columnWidths.length, sheet.columns);
    assert.equal(sheet.rowHeights.length, sheet.rows);
    assert.ok(["left", "center", "right"].includes(style.alignment));
    assert.ok(["top", "middle", "bottom"].includes(style.verticalAlignment));
    assert.match(style.foreground, /^#[A-F\d]{6}(?:[A-F\d]{2})?$/i);
    assert.match(style.background, /^#[A-F\d]{6}(?:[A-F\d]{2})?$/i);
    assert.ok(
      sheet.cells.every((cell) => Number.isInteger(cell.row) && Number.isInteger(cell.column)),
    );
    assert.ok(sheet.merges.every((merge) => merge.rowSpan > 0 && merge.columnSpan > 0));
    assert.equal(JSON.stringify(sheet).includes("__wbg_ptr"), false);
    assert.equal("workbook" in document, false);
  } finally {
    document.close();
  }
});
