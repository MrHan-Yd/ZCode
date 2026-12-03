import { strToU8, zipSync } from "fflate";

const NS = "http://schemas.openxmlformats.org/spreadsheetml/2006/main";
const REL = "http://schemas.openxmlformats.org/officeDocument/2006/relationships";
const PACKAGE_REL = "http://schemas.openxmlformats.org/package/2006/relationships";

/** Formal, generated fixtures only: no downloaded or user-owned Office documents. */
export function excelFixture({
  macro = false,
  formula = "SUM(A1:B1)",
  cache = "99",
  extra = {},
} = {}) {
  const files = {
    "[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="${macro ? "application/vnd.ms-excel.sheet.macroEnabled.main+xml" : "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"}"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>${[1, 2, 3, 4, 5].map((i) => `<Override PartName="/xl/worksheets/sheet${i}.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`).join("")}</Types>`,
    "_rels/.rels": `<Relationships xmlns="${PACKAGE_REL}"><Relationship Id="rId1" Type="${REL}/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
    "xl/workbook.xml": `<workbook xmlns="${NS}" xmlns:r="${REL}"><sheets><sheet name="Styled" sheetId="1" r:id="rId1"/><sheet name="Hidden" state="hidden" sheetId="2" r:id="rId2"/><sheet name="Secret" state="veryHidden" sheetId="3" r:id="rId3"/><sheet name="中文二表" sheetId="4" r:id="rId4"/><sheet name="Empty" sheetId="5" r:id="rId5"/></sheets></workbook>`,
    "xl/_rels/workbook.xml.rels": `<Relationships xmlns="${PACKAGE_REL}">${[1, 2, 3, 4, 5].map((i) => `<Relationship Id="rId${i}" Type="${REL}/worksheet" Target="worksheets/sheet${i}.xml"/>`).join("")}<Relationship Id="styles" Type="${REL}/styles" Target="styles.xml"/><Relationship Id="theme" Type="${REL}/theme" Target="theme/theme1.xml"/></Relationships>`,
    "xl/theme/theme1.xml": `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:themeElements><a:clrScheme name="Fixture"><a:dk1><a:srgbClr val="000000"/></a:dk1><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1><a:dk2><a:srgbClr val="222222"/></a:dk2><a:lt2><a:srgbClr val="EEEEEE"/></a:lt2><a:accent1><a:srgbClr val="336699"/></a:accent1></a:clrScheme></a:themeElements></a:theme>`,
    "xl/styles.xml": `<styleSheet xmlns="${NS}"><fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><i/><sz val="14"/><color rgb="FFFF0000"/><name val="Arial"/></font></fonts><fills count="3"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill><fill><patternFill patternType="solid"><fgColor rgb="FFFFFF00"/></patternFill></fill></fills><borders count="2"><border/><border><left style="thin"><color rgb="FF0000FF"/></left><bottom style="double"><color rgb="FF008000"/></bottom></border></borders><cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs><cellXfs count="4"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/><xf numFmtId="2" fontId="1" fillId="2" borderId="1" xfId="0" applyAlignment="1"><alignment horizontal="center" vertical="top" wrapText="1"/></xf><xf numFmtId="14" fontId="0" fillId="0" borderId="0"/><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellXfs></styleSheet>`,
    "xl/worksheets/sheet1.xml": `<worksheet xmlns="${NS}" xmlns:r="${REL}"><dimension ref="A1:D3"/><sheetViews><sheetView workbookViewId="0"><pane xSplit="1" ySplit="1" topLeftCell="B2" state="frozen"/></sheetView></sheetViews><sheetFormatPr defaultRowHeight="18" defaultColWidth="9"/><cols><col min="1" max="1" width="20" customWidth="1"/><col min="2" max="2" width="10" hidden="1"/></cols><sheetData><row r="1" ht="28" customHeight="1"><c r="A1" s="1"><v>1.5</v></c><c r="B1"><v>2</v></c><c r="C1" s="1"><f>${formula}</f><v>${cache}</v></c><c r="D1" s="2"><v>45000</v></c></row><row r="2"><c r="A2" t="inlineStr"><is><t>Merged 中文</t></is></c></row><row r="3"><c r="A3" t="inlineStr"><is><t>Safe</t></is></c><c r="B3" t="inlineStr"><is><t>Unsafe</t></is></c><c r="C3" t="inlineStr"><is><t>Control</t></is></c><c r="D3" t="inlineStr"><is><t>Internal</t></is></c></row></sheetData><mergeCells count="1"><mergeCell ref="A2:B2"/></mergeCells><hyperlinks><hyperlink ref="A3" r:id="safe"/><hyperlink ref="B3" r:id="unsafe"/><hyperlink ref="C3" r:id="control"/><hyperlink ref="D3" location="中文二表!A1"/></hyperlinks></worksheet>`,
    "xl/worksheets/_rels/sheet1.xml.rels": `<Relationships xmlns="${PACKAGE_REL}"><Relationship Id="safe" Type="${REL}/hyperlink" Target="https://example.com/docs" TargetMode="External"/><Relationship Id="unsafe" Type="${REL}/hyperlink" Target="javascript:alert(1)" TargetMode="External"/><Relationship Id="control" Type="${REL}/hyperlink" Target="java&#xA;script:alert(1)" TargetMode="External"/></Relationships>`,
    "xl/worksheets/sheet2.xml": `<worksheet xmlns="${NS}"><sheetData><row r="1"><c r="A1"><v>7</v></c></row></sheetData></worksheet>`,
    "xl/worksheets/sheet3.xml": `<worksheet xmlns="${NS}"><sheetData><row r="1"><c r="A1"><v>8</v></c></row></sheetData></worksheet>`,
    "xl/worksheets/sheet4.xml": `<worksheet xmlns="${NS}"><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>第二个可见工作表</t></is></c></row></sheetData></worksheet>`,
    "xl/worksheets/sheet5.xml": `<worksheet xmlns="${NS}"><sheetData/></worksheet>`,
    ...(macro
      ? { "xl/vbaProject.bin": new Uint8Array([0xd0, 0xcf, 0x11, 0xe0, 0x4e, 0x44, 0x32, 0x36]) }
      : {}),
    ...extra,
  };
  return zipSync(
    Object.fromEntries(
      Object.entries(files).map(([name, value]) => [
        name,
        typeof value === "string" ? strToU8(value) : value,
      ]),
    ),
    { level: 6 },
  );
}

/** Alter a declared size without inflating an enormous fixture. */
export function patchZipSize(bytes, entryName, size) {
  const result = bytes.slice();
  const view = new DataView(result.buffer);
  const decoder = new TextDecoder();
  for (let offset = 0; offset + 46 <= result.length; offset += 1) {
    if (view.getUint32(offset, true) !== 0x02014b50) continue;
    const length = view.getUint16(offset + 28, true);
    if (decoder.decode(result.subarray(offset + 46, offset + 46 + length)) !== entryName) continue;
    view.setUint32(offset + 24, size, true);
    return result;
  }
  throw new Error(`Fixture entry not found: ${entryName}`);
}

/** Minimal authored BIFF8/CFB fixture. The Workbook stream uses regular FAT sectors. */
export function legacyXlsFixture() {
  const record = (id, payload = Buffer.alloc(0)) => {
    const header = Buffer.alloc(4);
    header.writeUInt16LE(id);
    header.writeUInt16LE(payload.length, 2);
    return Buffer.concat([header, payload]);
  };
  const bof = (type) => {
    const body = Buffer.alloc(16);
    body.writeUInt16LE(0x0600);
    body.writeUInt16LE(type, 2);
    body.writeUInt16LE(0x0dbb, 4);
    body.writeUInt16LE(0x07cc, 6);
    return record(0x0809, body);
  };
  const name = Buffer.from("Legacy 中文", "utf16le");
  const bound = Buffer.alloc(8 + name.length);
  bound[6] = name.length / 2;
  bound[7] = 1;
  name.copy(bound, 8);
  const sstText = Buffer.from("旧格式中文", "utf16le");
  const sst = Buffer.alloc(11 + sstText.length);
  sst.writeUInt32LE(1);
  sst.writeUInt32LE(1, 4);
  sst.writeUInt16LE(sstText.length / 2, 8);
  sst[10] = 1;
  sstText.copy(sst, 11);
  const globals = [
    bof(5),
    record(0x0042, Buffer.from([0xb0, 0x04])),
    record(0x00e0, Buffer.alloc(20)),
    record(0x0085, bound),
    record(0x00fc, sst),
    record(0x000a),
  ];
  bound.writeUInt32LE(globals.reduce((sum, item) => sum + item.length, 0));
  globals[3] = record(0x0085, bound);
  const dimension = Buffer.alloc(14);
  dimension.writeUInt32LE(2, 4);
  dimension.writeUInt16LE(2, 10);
  const number = Buffer.alloc(14);
  number.writeDoubleLE(42, 6);
  const label = Buffer.alloc(10);
  label.writeUInt16LE(1);
  const col = Buffer.alloc(12);
  col.writeUInt16LE(1, 2);
  col.writeUInt16LE(20 * 256, 4);
  const stream = Buffer.alloc(4096);
  Buffer.concat([
    ...globals,
    bof(0x10),
    record(0x0200, dimension),
    record(0x007d, col),
    record(0x0203, number),
    record(0x00fd, label),
    record(0x000a),
  ]).copy(stream);
  const file = Buffer.alloc(512 + 10 * 512);
  Buffer.from([0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1]).copy(file);
  file.writeUInt16LE(0x003e, 24);
  file.writeUInt16LE(3, 26);
  file.writeUInt16LE(0xfffe, 28);
  file.writeUInt16LE(9, 30);
  file.writeUInt16LE(6, 32);
  file.writeUInt32LE(1, 44);
  file.writeUInt32LE(4096, 56);
  file.writeUInt32LE(0xfffffffe, 60);
  file.writeUInt32LE(0xfffffffe, 68);
  for (let i = 0; i < 109; i += 1) file.writeUInt32LE(i === 0 ? 9 : 0xffffffff, 76 + i * 4);
  const directory = (offset, text, type, firstSector, size, child = 0xffffffff) => {
    const textBytes = Buffer.from(`${text}\0`, "utf16le");
    textBytes.copy(file, offset);
    file.writeUInt16LE(textBytes.length, offset + 64);
    file[offset + 66] = type;
    file[offset + 67] = 1;
    file.writeUInt32LE(0xffffffff, offset + 68);
    file.writeUInt32LE(0xffffffff, offset + 72);
    file.writeUInt32LE(child, offset + 76);
    file.writeUInt32LE(firstSector, offset + 116);
    file.writeUInt32LE(size, offset + 120);
  };
  directory(512, "Root Entry", 5, 0xfffffffe, 0, 1);
  directory(640, "Workbook", 2, 1, 4096);
  stream.copy(file, 1024);
  for (let i = 0; i < 128; i += 1) {
    const value =
      i === 9 ? 0xfffffffd : i === 0 || i === 8 ? 0xfffffffe : i >= 1 && i < 8 ? i + 1 : 0xffffffff;
    file.writeUInt32LE(value, 512 + 9 * 512 + i * 4);
  }
  return new Uint8Array(file.buffer, file.byteOffset, file.byteLength);
}
