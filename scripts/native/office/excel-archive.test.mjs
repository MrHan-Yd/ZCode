import assert from "node:assert/strict";
import { test } from "node:test";
import { zipSync, strToU8 } from "fflate";
import { inspectExcelArchive } from "./excel-archive.mjs";
import { excelFixture, patchZipSize } from "./excel-fixtures.mjs";

const MiB = 1024 * 1024;

test("OOXML declared worksheet/sharedStrings/total inflation sizes are checked before WASM", async () => {
  await assert.rejects(
    inspectExcelArchive(patchZipSize(excelFixture(), "xl/worksheets/sheet1.xml", 200 * MiB + 1)),
    /上限|limit/i,
  );
  const withStrings = excelFixture({
    extra: {
      "xl/sharedStrings.xml":
        '<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"/>',
    },
  });
  await assert.rejects(
    inspectExcelArchive(patchZipSize(withStrings, "xl/sharedStrings.xml", 50 * MiB + 1)),
    /上限|limit/i,
  );
  const first = patchZipSize(excelFixture(), "xl/worksheets/sheet1.xml", 150 * MiB);
  const total = patchZipSize(first, "xl/worksheets/sheet2.xml", 150 * MiB);
  await assert.rejects(inspectExcelArchive(total), /上限|limit/i);
});

test("inflation verifies real output instead of trusting a forged small central-directory size", async () => {
  const bytes = excelFixture({ extra: { "xl/media/large.bin": new Uint8Array(MiB) } });
  const forged = patchZipSize(bytes, "xl/media/large.bin", 1);
  await assert.rejects(inspectExcelArchive(forged), /损坏|解压|size|invalid/i);
});

test("truncated ZIP, duplicate/traversal names, unsupported compression and XML DTD fail closed", async () => {
  const good = excelFixture();
  await assert.rejects(
    inspectExcelArchive(good.subarray(0, good.length - 10)),
    /损坏|ZIP|invalid/i,
  );
  await assert.rejects(
    inspectExcelArchive(zipSync({ "../xl/workbook.xml": strToU8("<workbook/>") })),
    /路径|ZIP|invalid/i,
  );
  const doctype = excelFixture({
    extra: {
      "xl/workbook.xml":
        '<!DOCTYPE workbook [<!ENTITY remote SYSTEM "https://example.com/data">]><workbook>&remote;</workbook>',
    },
  });
  await assert.rejects(inspectExcelArchive(doctype), /DTD|实体|XML|invalid/i);
  const badMethod = good.slice();
  const view = new DataView(badMethod.buffer);
  for (let i = 0; i + 46 <= badMethod.length; i += 1) {
    if (view.getUint32(i, true) === 0x02014b50) {
      view.setUint16(i + 10, 99, true);
      break;
    }
  }
  await assert.rejects(inspectExcelArchive(badMethod), /压缩|ZIP|invalid/i);
});

test("bounded archive metadata preserves the XML defaults omitted by this WASM release", async () => {
  const archive = await inspectExcelArchive(excelFixture());
  const layout = archive.sheets.get("xl/worksheets/sheet1.xml");
  assert.equal(layout.defaultRowHeight, 18);
  assert.equal(layout.defaultColumnWidth, 9);
  assert.equal(layout.rowHeights.get(0), 28);
  assert.equal(layout.columnWidths.get(0), 20);
  assert.equal(layout.hiddenColumns.has(1), true);
});
