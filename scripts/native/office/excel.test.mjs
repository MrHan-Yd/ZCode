import assert from "node:assert/strict";
import { after, test } from "node:test";
import { openExcel } from "./excel.mjs";
import { excelFixture, legacyXlsFixture } from "./excel-fixtures.mjs";

const originalFetch = globalThis.fetch;
globalThis.fetch = async () => {
  throw new Error("Office tests prohibit every network request");
};
after(() => {
  globalThis.fetch = originalFetch;
});

const cellAt = (sheet, row, column) =>
  sheet.cells.find((cell) => cell.row === row && cell.column === column);

test("installed WASM preserves visible Chinese sheets, styles, dimensions, merges and saved formula cache", async () => {
  const doc = await openExcel(excelFixture(), "test.xlsx");
  try {
    assert.equal(doc.model.kind, "excel");
    assert.deepEqual(
      doc.model.sheets.map(({ index, name }) => ({ index, name })),
      [
        { index: 0, name: "Styled" },
        { index: 1, name: "中文二表" },
        { index: 2, name: "Empty" },
      ],
    );
    const sheet = await doc.readSheet(0);
    assert.equal(sheet.rows, 3);
    assert.equal(sheet.columns, 4);
    assert.equal(sheet.columnWidths[0], 140);
    assert.equal(sheet.columnWidths[1], 0);
    assert.equal(sheet.columnWidths[2], 63);
    assert.ok(Math.abs(sheet.rowHeights[0] - (28 * 96) / 72) < 1e-10);
    assert.equal(sheet.rowHeights[1], 24);
    assert.equal(sheet.frozenRows, 1);
    assert.equal(sheet.frozenColumns, 1);
    assert.deepEqual(sheet.merges, [{ row: 1, column: 0, rowSpan: 1, columnSpan: 2 }]);
    const value = cellAt(sheet, 0, 0);
    assert.equal(value.text, "1.50");
    assert.equal(value.style.fontFamily, "Arial");
    assert.equal(value.style.fontSize, (14 * 96) / 72);
    assert.equal(value.style.bold, true);
    assert.equal(value.style.italic, true);
    assert.equal(value.style.foreground, "#FF0000");
    assert.equal(value.style.background, "#FFFF00");
    assert.equal(value.style.alignment, "center");
    assert.equal(value.style.verticalAlignment, "top");
    assert.equal(value.style.wrap, true);
    assert.deepEqual(value.style.borderLeft, { color: "#0000FF", width: 1, style: "solid" });
    assert.deepEqual(value.style.borderBottom, { color: "#008000", width: 3, style: "double" });
    assert.equal(cellAt(sheet, 0, 2).formula, "=SUM(A1:B1)");
    assert.equal(cellAt(sheet, 0, 2).text, "99.00", "must not recalculate to 3.50");
    assert.match(cellAt(sheet, 0, 3).text, /2023|23/);
    assert.equal(cellAt(sheet, 1, 0).text, "Merged 中文");
    assert.equal(cellAt(await doc.readSheet(1), 0, 0).text, "第二个可见工作表");
    const empty = await doc.readSheet(2);
    assert.deepEqual(empty.cells, []);
    assert.deepEqual(empty.columnWidths, []);
    assert.deepEqual(empty.rowHeights, []);
    assert.equal(JSON.parse(JSON.stringify(sheet)).cells.length, sheet.cells.length);
  } finally {
    doc.close();
  }
});

test("XLSM macros and external-data formulas have no execution or network capability", async () => {
  const doc = await openExcel(
    excelFixture({ macro: true, formula: 'WEBSERVICE("https://example.com/")', cache: "77" }),
    "test.xlsm",
  );
  try {
    const sheet = await doc.readSheet(0);
    assert.equal(cellAt(sheet, 0, 2).text, "77.00");
    assert.equal(cellAt(sheet, 0, 2).formula, '=WEBSERVICE("https://example.com/")');
  } finally {
    doc.close();
  }
});

test("only safe Web links and resolved internal visible-sheet references are exposed", async () => {
  const doc = await openExcel(excelFixture(), "test.xlsx");
  try {
    const sheet = await doc.readSheet(0);
    assert.equal(cellAt(sheet, 2, 0).href, "https://example.com/docs");
    assert.equal(cellAt(sheet, 2, 1).href, undefined);
    assert.equal(cellAt(sheet, 2, 2).href, undefined);
    assert.equal(decodeURIComponent(cellAt(sheet, 2, 3).href), "#中文二表!A1");
    await assert.rejects(doc.readSheet(3), /工作表|sheet/i);
    await assert.rejects(doc.readSheet(-1), /工作表|sheet/i);
    await assert.rejects(doc.readSheet(0.5), /工作表|sheet/i);
  } finally {
    doc.close();
  }
});

test("authored BIFF8 XLS is decoded through the same installed WASM, not OOXML or text fallback", async () => {
  const doc = await openExcel(legacyXlsFixture(), "test.xls");
  try {
    assert.equal(doc.model.sheets[0].name, "Legacy 中文");
    const sheet = await doc.readSheet(0);
    assert.equal(cellAt(sheet, 0, 0).text, "42");
    assert.equal(cellAt(sheet, 1, 0).text, "旧格式中文");
    assert.equal(sheet.columnWidths[0], 140);
  } finally {
    doc.close();
  }
});

test("close is idempotent, refuses later reads, and cannot invalidate another document", async () => {
  const first = await openExcel(excelFixture(), "first.xlsx");
  const second = await openExcel(excelFixture({ cache: "88" }), "second.xlsx");
  try {
    first.close();
    first.close();
    await assert.rejects(first.readSheet(0), /关闭|closed/i);
    assert.equal(cellAt(await second.readSheet(0), 0, 2).text, "88.00");
  } finally {
    first.close();
    second.close();
  }
});

test("invalid/empty/oversized inputs and excessive used extents fail explicitly", async () => {
  await assert.rejects(openExcel(new Uint8Array(), "empty.xlsx"), /损坏|空|invalid/i);
  await assert.rejects(openExcel(new Uint8Array([1, 2, 3]), "bad.xls"), /损坏|格式|invalid/i);
  await assert.rejects(openExcel(new Uint8Array(25 * 1024 * 1024 + 1), "big.xlsx"), /上限|limit/i);
  const extra = {
    "xl/worksheets/sheet1.xml": `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row r="100001"><c r="A100001"><v>1</v></c></row></sheetData></worksheet>`,
  };
  await assert.rejects(openExcel(excelFixture({ extra }), "extent.xlsx"), /上限|limit/i);
  const allHidden = {
    "xl/workbook.xml": `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Hidden" state="hidden" sheetId="1" r:id="rId1"/></sheets></workbook>`,
  };
  await assert.rejects(
    openExcel(excelFixture({ extra: allHidden }), "hidden.xlsx"),
    /可见|visible/i,
  );
  const valid = await openExcel(excelFixture(), "after-errors.xlsx");
  valid.close();
});
