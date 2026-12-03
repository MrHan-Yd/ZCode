import { strToU8, zipSync } from "fflate";

export const WORD_NS = "http://schemas.openxmlformats.org/wordprocessingml/2006/main";
const REL = "http://schemas.openxmlformats.org/officeDocument/2006/relationships";
const PACKAGE_REL = "http://schemas.openxmlformats.org/package/2006/relationships";
const contentType = "application/vnd.openxmlformats-officedocument.wordprocessingml";
const png = new Uint8Array(
  Buffer.from(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a5xkAAAAASUVORK5CYII=",
    "base64",
  ),
);
export const paragraph = (text: string) =>
  `<w:p><w:r><w:t xml:space="preserve">${text}</w:t></w:r></w:p>`;
export const section = (width = 12240, margin = 720) =>
  `<w:sectPr><w:headerReference w:type="default" r:id="header"/><w:footerReference w:type="default" r:id="footer"/><w:pgSz w:w="${width}" w:h="15840"/><w:pgMar w:top="${margin}" w:right="${margin}" w:bottom="${margin}" w:left="${margin}" w:header="360" w:footer="360"/></w:sectPr>`;

export function docxFixture({
  body,
  extra = {},
}: { body?: string; extra?: Record<string, string | Uint8Array> } = {}): Uint8Array {
  const files: Record<string, string | Uint8Array> = {
    "[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="png" ContentType="image/png"/>${["document", "header1", "footer1", "footnotes", "endnotes", "styles", "settings"].map((part) => `<Override PartName="/word/${part}.xml" ContentType="${contentType}.${part === "document" ? "document.main" : part.startsWith("header") ? "header" : part.startsWith("footer") ? "footer" : part}+xml"/>`).join("")}</Types>`,
    "_rels/.rels": `<Relationships xmlns="${PACKAGE_REL}"><Relationship Id="word" Type="${REL}/officeDocument" Target="word/document.xml"/></Relationships>`,
    "word/document.xml": `<w:document xmlns:w="${WORD_NS}" xmlns:r="${REL}"><w:body>${body ?? `<w:p><w:bookmarkStart w:id="1" w:name="章节_😀"/><w:r><w:t>中文😀</w:t><w:tab/><w:t>tab</w:t><w:br/><w:t>换行</w:t></w:r><w:hyperlink r:id="safe"><w:r><w:t>Web</w:t></w:r></w:hyperlink><w:hyperlink w:anchor="章节_😀"><w:r><w:t>Anchor</w:t></w:r></w:hyperlink><w:hyperlink r:id="bad"><w:r><w:t>Unsafe</w:t></w:r></w:hyperlink><w:r><w:footnoteReference w:id="1"/><w:endnoteReference w:id="1"/></w:r></w:p><w:tbl><w:tblPr><w:tblW w:w="6000" w:type="dxa"/></w:tblPr><w:tblGrid><w:gridCol w:w="3000"/><w:gridCol w:w="3000"/></w:tblGrid><w:tr><w:tc>${paragraph("左格")}</w:tc><w:tc>${paragraph("右格")}</w:tc></w:tr></w:tbl>${section()}`}</w:body></w:document>`,
    "word/_rels/document.xml.rels": `<Relationships xmlns="${PACKAGE_REL}"><Relationship Id="safe" Type="${REL}/hyperlink" Target="https://example.com/docs" TargetMode="External"/><Relationship Id="bad" Type="${REL}/hyperlink" Target="java&#xA;script:alert(1)" TargetMode="External"/><Relationship Id="header" Type="${REL}/header" Target="header1.xml"/><Relationship Id="footer" Type="${REL}/footer" Target="footer1.xml"/><Relationship Id="footnotes" Type="${REL}/footnotes" Target="footnotes.xml"/><Relationship Id="endnotes" Type="${REL}/endnotes" Target="endnotes.xml"/><Relationship Id="styles" Type="${REL}/styles" Target="styles.xml"/><Relationship Id="settings" Type="${REL}/settings" Target="settings.xml"/><Relationship Id="image" Type="${REL}/image" Target="media/pixel.png"/><Relationship Id="external-image" Type="${REL}/image" Target="https://example.com/never.png" TargetMode="External"/></Relationships>`,
    "word/header1.xml": `<w:hdr xmlns:w="${WORD_NS}">${paragraph("页眉中文")}</w:hdr>`,
    "word/footer1.xml": `<w:ftr xmlns:w="${WORD_NS}">${paragraph("页脚")}</w:ftr>`,
    "word/footnotes.xml": `<w:footnotes xmlns:w="${WORD_NS}"><w:footnote w:id="1">${paragraph("脚注内容")}</w:footnote></w:footnotes>`,
    "word/endnotes.xml": `<w:endnotes xmlns:w="${WORD_NS}"><w:endnote w:id="1">${paragraph("尾注内容")}</w:endnote></w:endnotes>`,
    "word/styles.xml": `<w:styles xmlns:w="${WORD_NS}"><w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial" w:eastAsia="SimSun"/><w:sz w:val="24"/></w:rPr></w:rPrDefault></w:docDefaults></w:styles>`,
    "word/settings.xml": `<w:settings xmlns:w="${WORD_NS}"><w:defaultTabStop w:val="720"/></w:settings>`,
    "word/media/pixel.png": png,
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

/** Authored Word 97 FIB/Clx inside CFB; genuine binary DOC, never renamed OOXML. */
export function legacyDocFixture(text = "旧格式中文😀\t制表\r第二段\f分页后\r"): Uint8Array {
  const word = Buffer.alloc(4096);
  word.writeUInt16LE(0xa5ec);
  word.writeUInt16LE(0x00c1, 2);
  word.writeUInt16LE(0x0409, 6);
  word.writeUInt16LE(0x0204, 10); // complex + 1Table
  word.writeUInt32LE(1024, 24);
  word.writeUInt32LE(1024 + text.length * 2, 28);
  word.writeUInt16LE(14, 32);
  word.writeUInt16LE(22, 62);
  word.writeUInt32LE(text.length, 76); // FibRgLw97.ccpText
  word.writeUInt16LE(93, 152);
  const clxOffset = 154 + 33 * 8;
  word.writeUInt32LE(0, clxOffset);
  word.writeUInt32LE(21, clxOffset + 4);
  Buffer.from(text, "utf16le").copy(word, 1024);
  const table = Buffer.alloc(4096);
  table[0] = 2; // Pcdt
  table.writeUInt32LE(16, 1);
  table.writeUInt32LE(0, 5);
  table.writeUInt32LE(text.length, 9);
  table.writeUInt32LE(1024, 15); // uncompressed UTF-16 FcCompressed
  const file = Buffer.alloc(512 + 18 * 512);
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
  for (let i = 0; i < 109; i += 1) file.writeUInt32LE(i === 0 ? 17 : 0xffffffff, 76 + i * 4);
  const entry = (offset: number, name: string, first: number, size: number, type = 2) => {
    const encoded = Buffer.from(`${name}\0`, "utf16le");
    encoded.copy(file, offset);
    file.writeUInt16LE(encoded.length, offset + 64);
    file[offset + 66] = type;
    file[offset + 67] = 1;
    file.writeUInt32LE(0xffffffff, offset + 68);
    file.writeUInt32LE(type === 5 ? 0xffffffff : 2, offset + 72);
    file.writeUInt32LE(type === 5 ? 1 : 0xffffffff, offset + 76);
    file.writeUInt32LE(first, offset + 116);
    file.writeUInt32LE(size, offset + 120);
  };
  entry(512, "Root Entry", 0xfffffffe, 0, 5);
  entry(640, "WordDocument", 1, 4096);
  entry(768, "1Table", 9, 4096);
  file.writeUInt32LE(0xffffffff, 768 + 72);
  word.copy(file, 1024);
  table.copy(file, 512 + 9 * 512);
  for (let i = 0; i < 128; i += 1) {
    const value =
      i === 17
        ? 0xfffffffd
        : i === 0 || i === 8 || i === 16
          ? 0xfffffffe
          : i > 0 && i < 17
            ? i + 1
            : 0xffffffff;
    file.writeUInt32LE(value, 512 + 17 * 512 + i * 4);
  }
  return new Uint8Array(file.buffer, file.byteOffset, file.byteLength);
}
