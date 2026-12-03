import path from "node:path";
import sax from "sax";
import { xmlStylePart } from "./excel-styles.mjs";

export function excelAddress(value, limits) {
  const match = /^\$?([A-Z]{1,3})\$?([1-9]\d*)$/i.exec(value ?? "");
  if (!match) throw new Error("Excel 单元格地址无效");
  let column = 0;
  for (const letter of match[1].toUpperCase()) column = column * 26 + letter.charCodeAt(0) - 64;
  const row = Number(match[2]) - 1;
  if (row >= limits.rows || column > limits.columns) throw new Error("Excel 单元格地址超过上限");
  return { row, column: column - 1 };
}

function xmlRange(value, limits) {
  const parts = (value ?? "").split(":");
  const start = excelAddress(parts[0], limits);
  const end = excelAddress(parts[1] ?? parts[0], limits);
  if (parts.length > 2 || end.row < start.row || end.column < start.column)
    throw new Error("Excel 范围无效");
  return { ...start, rowSpan: end.row - start.row + 1, columnSpan: end.column - start.column + 1 };
}

function boundedNumber(value, max, fallback = 0) {
  if (value === undefined) return fallback;
  const number = Number(value);
  if (!Number.isFinite(number) || number < 0 || number > max)
    throw new Error("Excel XML 数值无效或超过上限");
  return number;
}

function packageTarget(parent, target) {
  // relationship 不能借控制字符或反斜杠逃逸包内路径；逐字符检查避免安全正则歧义。
  if (
    !target ||
    [...target].some((character) => character === "\\" || character.codePointAt(0) <= 0x1f) ||
    /^[a-z][a-z\d+.-]*:/i.test(target)
  )
    return null;
  const result = path.posix.normalize(
    target.startsWith("/") ? target.slice(1) : path.posix.join(parent, target),
  );
  return result.startsWith("../") ? null : result;
}

function newLayout() {
  return {
    cells: new Map(),
    columnWidths: new Map(),
    rowHeights: new Map(),
    hiddenColumns: new Set(),
    hiddenRows: new Set(),
    rowStyles: new Map(),
    columnStyles: new Map(),
    merges: [],
    hyperlinks: [],
    frozenRows: 0,
    frozenColumns: 0,
  };
}

/** Stream only metadata absent or incorrectly indexed in sheets-wasm 0.1.21. No XML DOM is retained. */
export function excelXmlMetadata(limits) {
  const sheets = new Map();
  const workbookSheets = [];
  const relations = new Map();
  const sheetRelations = new Map();
  const styles = { fonts: [], fills: [], borders: [], xfs: [], indexedColors: [] };
  const theme = { colors: {}, majorFont: "", minorFont: "" };
  let cellCount = 0;
  const paletteIndex = {
    lt1: 0,
    dk1: 1,
    lt2: 2,
    dk2: 3,
    accent1: 4,
    accent2: 5,
    accent3: 6,
    accent4: 7,
    accent5: 8,
    accent6: 9,
    hlink: 10,
    folHlink: 11,
  };

  function consumer(name) {
    if (!name.endsWith(".xml") && !name.endsWith(".rels")) return undefined;
    const worksheet = /^xl\/worksheets\/[^/]+\.xml$/i.test(name);
    const layout = worksheet ? newLayout() : null;
    if (layout) sheets.set(name, layout);
    const rels =
      name === "xl/_rels/workbook.xml.rels"
        ? relations
        : /^xl\/worksheets\/_rels\/[^/]+\.xml\.rels$/i.test(name)
          ? new Map()
          : null;
    if (rels && rels !== relations)
      sheetRelations.set(name.replace("/_rels/", "/").replace(/\.rels$/, ""), rels);
    const parser = sax.parser(true, { xmlns: true, trim: false });
    const decoder = new TextDecoder("utf-8", { fatal: true });
    const stack = [];
    let currentCell;
    let capture;
    let captureDepth = 0;
    let captureNodes = 0;
    let rowIndex = 0;
    let columnIndex = 0;
    parser.ondoctype = () => {
      throw new Error("Excel XML 禁止 DTD/外部实体");
    };
    parser.onerror = (error) => {
      throw error;
    };
    parser.onopentag = (node) => {
      const tag = node.local;
      const attrs = Object.fromEntries(
        Object.entries(node.attributes).map(([key, value]) => [key, value.value]),
      );
      const parent = stack.at(-1)?.name;
      const item = { name: tag, attrs, children: [] };
      stack.push(item);
      if (stack.length > 128) throw new Error("Excel XML 嵌套超过上限");
      if (name === "xl/styles.xml") {
        const start =
          (tag === "font" && parent === "fonts") ||
          (tag === "fill" && parent === "fills") ||
          (tag === "border" && parent === "borders") ||
          (tag === "xf" && parent === "cellXfs");
        if (start) {
          capture = item;
          captureDepth = stack.length;
          captureNodes = 0;
        } else if (capture) stack.at(-2).children.push(item);
        if (capture && ++captureNodes > 2048) throw new Error("Excel 样式节点超过上限");
        if (tag === "rgbColor" && parent === "indexedColors") styles.indexedColors.push(attrs.rgb);
      }
      if (name === "xl/theme/theme1.xml") {
        const colorIndex = paletteIndex[parent];
        if (colorIndex !== undefined && (tag === "srgbClr" || tag === "sysClr"))
          theme.colors[colorIndex] = attrs.val ?? attrs.lastClr;
        if (tag === "latin" && parent === "majorFont") theme.majorFont = attrs.typeface ?? "";
        if (tag === "latin" && parent === "minorFont") theme.minorFont = attrs.typeface ?? "";
      }
      if (rels && tag === "Relationship")
        rels.set(attrs.Id, { target: attrs.Target, external: attrs.TargetMode === "External" });
      if (name === "xl/workbook.xml" && tag === "sheet") {
        if (workbookSheets.length >= limits.sheets) throw new Error("Excel 工作表数量超过上限");
        workbookSheets.push({
          name: attrs.name,
          relationshipId:
            attrs["r:id"] ??
            Object.values(node.attributes).find((attribute) => attribute.local === "id")?.value,
          visibility: attrs.state ?? "visible",
        });
      }
      if (!layout) return;
      if (tag === "sheetFormatPr") {
        layout.defaultRowHeight = boundedNumber(attrs.defaultRowHeight, 10000, 15);
        layout.defaultColumnWidth = boundedNumber(attrs.defaultColWidth, 1000, 8.43);
      }
      if (tag === "col") {
        const first = boundedNumber(attrs.min, limits.columns, 1) - 1;
        const last = boundedNumber(attrs.max, limits.columns, first + 1) - 1;
        if (first < 0 || last < first) throw new Error("Excel 列范围无效");
        for (let column = first; column <= last; column += 1) {
          if (attrs.width !== undefined)
            layout.columnWidths.set(column, boundedNumber(attrs.width, 1000));
          if (attrs.style !== undefined)
            layout.columnStyles.set(column, boundedNumber(attrs.style, 65535));
          if (attrs.hidden === "1" || attrs.hidden === "true") layout.hiddenColumns.add(column);
        }
      }
      if (tag === "row") {
        rowIndex = boundedNumber(attrs.r, limits.rows, rowIndex + 1) - 1;
        if (rowIndex < 0) throw new Error("Excel 行地址无效");
        columnIndex = 0;
        if (attrs.ht !== undefined) layout.rowHeights.set(rowIndex, boundedNumber(attrs.ht, 10000));
        if (attrs.s !== undefined) layout.rowStyles.set(rowIndex, boundedNumber(attrs.s, 65535));
        if (attrs.hidden === "1" || attrs.hidden === "true") layout.hiddenRows.add(rowIndex);
      }
      if (tag === "c") {
        const address = attrs.r
          ? excelAddress(attrs.r, limits)
          : { row: rowIndex, column: columnIndex };
        if (++cellCount > limits.cells) throw new Error("Excel 单元格数量超过上限");
        currentCell = { ...address, styleId: boundedNumber(attrs.s, 65535), type: attrs.t ?? "n" };
        const key = `${address.row},${address.column}`;
        if (layout.cells.has(key)) throw new Error("Excel 重复单元格地址");
        layout.cells.set(key, currentCell);
        columnIndex = address.column + 1;
      }
      if (tag === "pane" && (attrs.state === "frozen" || attrs.state === "frozenSplit")) {
        layout.frozenRows = boundedNumber(attrs.ySplit, limits.rows);
        layout.frozenColumns = boundedNumber(attrs.xSplit, limits.columns);
      }
      if (tag === "mergeCell") {
        if (layout.merges.length >= limits.cells) throw new Error("Excel 合并区域超过上限");
        layout.merges.push(xmlRange(attrs.ref, limits));
      }
      if (tag === "hyperlink") {
        if (layout.hyperlinks.length >= limits.cells) throw new Error("Excel 链接超过上限");
        layout.hyperlinks.push({
          ...xmlRange(attrs.ref, limits),
          location: attrs.location,
          relationshipId: attrs["r:id"],
        });
      }
    };
    parser.ontext = (text) => {
      if (currentCell && stack.at(-1)?.name === "v")
        currentCell.rawValue = (currentCell.rawValue ?? "") + text;
    };
    parser.onclosetag = () => {
      const item = stack.at(-1);
      if (capture && stack.length === captureDepth) {
        const key = { font: "fonts", fill: "fills", border: "borders", xf: "xfs" }[capture.name];
        if (styles[key].length >= 65536) throw new Error("Excel 样式数量超过上限");
        styles[key].push(xmlStylePart(capture));
        capture = undefined;
      }
      if (item.name === "c") currentCell = undefined;
      stack.pop();
    };
    return {
      write: (chunk) => parser.write(decoder.decode(chunk, { stream: true })),
      end: () => parser.write(decoder.decode()).close(),
    };
  }

  function result() {
    if (workbookSheets.length === 0) throw new Error("Excel ZIP 缺少工作表模型");
    for (const sheet of workbookSheets) {
      const relationship = relations.get(sheet.relationshipId);
      sheet.path =
        relationship && !relationship.external ? packageTarget("xl", relationship.target) : null;
      if (!sheet.path || (!sheets.has(sheet.path) && !sheet.path.startsWith("xl/chartsheets/")))
        throw new Error("Excel 工作表 relationship 无效");
    }
    for (const [name, sheet] of sheets) {
      const relationships = sheetRelations.get(name);
      for (const link of sheet.hyperlinks) {
        const relationship = relationships?.get(link.relationshipId);
        link.target = relationship?.target;
      }
    }
    return { sheets, workbookSheets, styles, theme };
  }
  return { consumer, result };
}
