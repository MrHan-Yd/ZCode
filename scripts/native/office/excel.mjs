import { readFile } from "node:fs/promises";
import { createRequire } from "node:module";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { setImmediate } from "node:timers/promises";
import { assertExcelInput, EXCEL_LIMITS, inspectExcelArchive } from "./excel-archive.mjs";
import { excelAddress } from "./excel-xml.mjs";
import { columnWidthPixels, excelCellStyle } from "./excel-styles.mjs";

/** @typedef {import('./contract.js').OfficeSheetInfo} OfficeSheetInfo */
/** @typedef {import('./contract.js').OfficeSheet} OfficeSheet */
/** @typedef {{model:{kind:'excel',sheets:OfficeSheetInfo[]},readSheet:(index:number,signal?:AbortSignal)=>Promise<OfficeSheet>,close:()=>void}} ExcelDocument */

const require = createRequire(import.meta.url);
let wasmPromise;

async function sheetsWasm() {
  if (!wasmPromise)
    wasmPromise = (async () => {
      const entry = require.resolve("@dukelib/sheets-wasm");
      const directory = path.dirname(entry);
      const manifest = JSON.parse(await readFile(path.join(directory, "package.json"), "utf8"));
      if (manifest.version !== "0.1.21") throw new Error("Excel WASM 固定版本 0.1.21 不可用");
      const module = await import(pathToFileURL(entry).href);
      // 默认 WASM loader 会 fetch URL；传入本地异步读取字节，禁止依赖外网/CDN 或用户路径。
      await module.default({
        module_or_path: await readFile(path.join(directory, "duke_sheets_wasm_bg.wasm")),
      });
      return module;
    })().catch((error) => {
      wasmPromise = undefined;
      throw new Error(`Excel 引擎不可用：${error.message}`);
    });
  return wasmPromise;
}

function boundedInteger(value, max, description) {
  if (!Number.isInteger(value) || value < 0 || value > max)
    throw new Error(`Excel ${description}无效或超过上限`);
  return value;
}

function worksheetExtent(worksheet, layout) {
  boundedInteger(worksheet.cellCount, EXCEL_LIMITS.cells, "单元格数量");
  const range = worksheet.usedRange();
  let minRow = 0,
    rows = 0,
    columns = 0;
  if (range !== null && range !== undefined) {
    if (!Array.isArray(range) || range.length !== 4) throw new Error("Excel used range 无效");
    minRow = boundedInteger(range[0], EXCEL_LIMITS.rows - 1, "起始行");
    boundedInteger(range[1], EXCEL_LIMITS.columns - 1, "起始列");
    rows = boundedInteger(range[2], EXCEL_LIMITS.rows - 1, "末行") + 1;
    columns = boundedInteger(range[3], EXCEL_LIMITS.columns - 1, "末列") + 1;
    if (range[2] < range[0] || range[3] < range[1]) throw new Error("Excel used range 顺序无效");
  }
  const merges =
    layout?.merges ??
    (worksheet.mergedRegions ?? []).map((merge) => ({
      row: merge.startRow,
      column: merge.startCol,
      rowSpan: merge.endRow - merge.startRow + 1,
      columnSpan: merge.endCol - merge.startCol + 1,
    }));
  if (merges.length > EXCEL_LIMITS.cells) throw new Error("Excel 合并区域超过上限");
  for (const merge of merges) {
    boundedInteger(merge.row, EXCEL_LIMITS.rows - 1, "合并行");
    boundedInteger(merge.column, EXCEL_LIMITS.columns - 1, "合并列");
    if (
      !Number.isInteger(merge.rowSpan) ||
      merge.rowSpan < 1 ||
      !Number.isInteger(merge.columnSpan) ||
      merge.columnSpan < 1
    )
      throw new Error("Excel 合并跨度无效");
    rows = Math.max(rows, merge.row + merge.rowSpan);
    columns = Math.max(columns, merge.column + merge.columnSpan);
  }
  // 返回尺寸数组前检查 used extent，不构造百万行/万列空矩阵，不静默截断文档。
  boundedInteger(rows, EXCEL_LIMITS.arrayRows, "预览行范围（100000 行）");
  boundedInteger(columns, EXCEL_LIMITS.arrayColumns, "预览列范围（4096 列）");
  return { minRow, rows, columns, merges: merges.map((merge) => ({ ...merge })) };
}

function safeHref(value, visibleNames) {
  if (typeof value !== "string") return undefined;
  for (const character of value) {
    const code = character.codePointAt(0);
    if (code <= 0x1f || (code >= 0x7f && code <= 0x9f)) return undefined;
  }
  const href = value.trim();
  if (/^https?:\/\//i.test(href)) {
    try {
      const parsed = new URL(href);
      return parsed.hostname && !parsed.username && !parsed.password ? href : undefined;
    } catch {
      return undefined;
    }
  }
  if (!href.startsWith("#")) return undefined;
  const delimiter = href.lastIndexOf("!");
  if (delimiter <= 1) return undefined;
  let name = href.slice(1, delimiter);
  if (name.startsWith("'") && name.endsWith("'")) name = name.slice(1, -1).replaceAll("''", "'");
  try {
    name = decodeURIComponent(name);
  } catch {
    return undefined;
  }
  if (!visibleNames.has(name)) return undefined;
  try {
    const address = excelAddress(href.slice(delimiter + 1), EXCEL_LIMITS);
    let column = address.column + 1,
      letters = "";
    while (column > 0) {
      letters = String.fromCharCode(65 + ((column - 1) % 26)) + letters;
      column = Math.floor((column - 1) / 26);
    }
    return `#${encodeURIComponent(name).replaceAll("'", "%27")}!${letters}${address.row + 1}`;
  } catch {
    return undefined;
  }
}

function dimension(value, fallback, multiplier = 1) {
  const resolved = value ?? fallback;
  if (!Number.isFinite(resolved) || resolved < 0 || resolved > 10000)
    throw new Error("Excel 单元格尺寸无效或超过上限");
  return resolved * multiplier;
}

async function readWorksheet(workbook, descriptor, metadata, visibleNames, checkActive) {
  checkActive();
  const worksheet = workbook.getSheet(descriptor.workbookIndex);
  try {
    const extent = worksheetExtent(worksheet, descriptor.layout);
    const { info, layout } = descriptor;
    const columnWidths = Array.from({ length: extent.columns }, (_, column) =>
      layout?.hiddenColumns.has(column) || worksheet.isColumnHidden(column)
        ? 0
        : columnWidthPixels(
            dimension(
              layout?.columnWidths.get(column) ?? worksheet.getColumnWidth(column),
              layout?.defaultColumnWidth ?? worksheet.defaultColumnWidth,
            ),
          ),
    );
    const rowHeights = Array.from({ length: extent.rows }, (_, row) =>
      layout?.hiddenRows.has(row) || worksheet.isRowHidden(row)
        ? 0
        : dimension(
            layout?.rowHeights.get(row) ?? worksheet.getRowHeight(row),
            layout?.defaultRowHeight ?? worksheet.defaultRowHeight,
            96 / 72,
          ),
    );
    const cells = [];
    let textChars = 0;
    for (let start = extent.minRow; start < extent.rows; start += 128) {
      checkActive();
      const batch = worksheet.getRowsBatch(start, Math.min(128, extent.rows - start), {
        includeStyles: true,
        includeMergeInfo: false,
        includeHyperlinks: true,
        includeFormulas: true,
        useCalculatedValues: true,
        useFormattedValues: true,
        skipEmptyValues: false,
        skipBlankValues: false,
      });
      if (!Array.isArray(batch)) throw new Error("Excel 单元格 batch 无效");
      for (const row of batch) {
        boundedInteger(row.index, extent.rows - 1, "单元格行");
        if (!Array.isArray(row.cells)) throw new Error("Excel 单元格行无效");
        for (const raw of row.cells) {
          if (cells.length >= EXCEL_LIMITS.cells) throw new Error("Excel 单元格数量超过上限");
          boundedInteger(raw.col, extent.columns - 1, "单元格列");
          const xml = layout?.cells.get(`${row.index},${raw.col}`);
          let text = typeof raw.value === "string" ? raw.value : String(raw.value ?? "");
          const formula = typeof raw.formula === "string" && raw.formula ? raw.formula : undefined;
          // 不调用 calculate：公式的显示来自保存缓存；不支持的公式也不能触发网络/宏求值。
          if (formula && xml?.rawValue !== undefined && text.startsWith("#") && xml.type !== "e")
            text = xml.rawValue;
          textChars += text.length + (formula?.length ?? 0);
          if (textChars > 8_000_000 || text.length > 32767)
            throw new Error("Excel 单元格文字超过上限");
          const styleId =
            xml?.styleId ??
            layout?.rowStyles.get(row.index) ??
            layout?.columnStyles.get(raw.col) ??
            0;
          const cell = {
            row: row.index,
            column: raw.col,
            text,
            style: excelCellStyle(raw.style, styleId, metadata, text, xml?.type === "n"),
          };
          if (formula) cell.formula = formula;
          const xmlLink = layout?.hyperlinks.find(
            (link) =>
              row.index >= link.row &&
              row.index < link.row + link.rowSpan &&
              raw.col >= link.column &&
              raw.col < link.column + link.columnSpan,
          );
          const target = xmlLink
            ? (xmlLink.target ?? (xmlLink.location ? `#${xmlLink.location}` : undefined))
            : (raw.hyperlink?.target ??
              (raw.hyperlink?.location ? `#${raw.hyperlink.location}` : undefined));
          const href = safeHref(target, visibleNames);
          if (href) cell.href = href;
          cells.push(cell);
        }
      }
      // 每 128 行让出事件循环，cancel/close 才能入场；不能用同步循环阻塞后只丢弃最终回包。
      checkActive();
      await setImmediate();
      checkActive();
    }
    checkActive();
    const panes = worksheet.freezePanes ?? {};
    return {
      ...info,
      columnWidths,
      rowHeights,
      cells,
      merges: extent.merges,
      frozenRows: Math.min(
        extent.rows,
        boundedInteger(layout?.frozenRows ?? panes.row ?? 0, EXCEL_LIMITS.rows, "冻结行"),
      ),
      frozenColumns: Math.min(
        extent.columns,
        boundedInteger(layout?.frozenColumns ?? panes.col ?? 0, EXCEL_LIMITS.columns, "冻结列"),
      ),
    };
  } finally {
    worksheet.free();
  }
}

/** @param {Uint8Array} data @param {string} sourcePath @returns {Promise<ExcelDocument>} */
export async function openExcel(data, sourcePath) {
  assertExcelInput(data);
  if (typeof sourcePath !== "string" || !/\.(xlsx|xlsm|xls)$/i.test(sourcePath.trim()))
    throw new Error("Excel 文件格式不支持");
  const metadata = await inspectExcelArchive(data);
  const module = await sheetsWasm();
  let workbook;
  try {
    workbook = module.Workbook.fromBytes(data);
    boundedInteger(workbook.sheetCount, EXCEL_LIMITS.sheets, "工作表数量");
    boundedInteger(workbook.chartsheetCount, EXCEL_LIMITS.sheets, "图表工作表数量");
    const worksheets = [];
    let totalCells = 0;
    for (let index = 0; index < workbook.sheetCount; index += 1) {
      const worksheet = workbook.getSheet(index);
      try {
        totalCells += boundedInteger(worksheet.cellCount, EXCEL_LIMITS.cells, "单元格数量");
        if (totalCells > EXCEL_LIMITS.cells) throw new Error("Excel 全工作簿单元格数量超过上限");
        const source = metadata?.workbookSheets.find((sheet) => sheet.name === worksheet.name);
        if ((source?.visibility ?? worksheet.visibility) !== "visible") continue;
        const layout = source ? metadata.sheets.get(source.path) : undefined;
        const extent = worksheetExtent(worksheet, layout);
        worksheets.push({
          workbookIndex: index,
          layout,
          info: { index: 0, name: worksheet.name, rows: extent.rows, columns: extent.columns },
        });
      } finally {
        worksheet.free();
      }
    }
    const charts = workbook.chartsheets ?? [];
    const order = workbook.sheetOrder?.length
      ? workbook.sheetOrder
      : worksheets.map((entry) => ({ slotType: "worksheet", index: entry.workbookIndex }));
    const descriptors = order.flatMap((slot) => {
      if (slot.slotType !== "chartsheet") {
        const worksheet = worksheets.find((entry) => entry.workbookIndex === slot.index);
        return worksheet ? [worksheet] : [];
      }
      const chart = charts[slot.index];
      const source = metadata?.workbookSheets.find((sheet) => sheet.name === chart?.name);
      if (!chart || (source && source.visibility !== "visible")) return [];
      return [{ chart: true, info: { index: 0, name: chart.name, rows: 1, columns: 1 } }];
    });
    if (descriptors.length === 0 || descriptors.length > EXCEL_LIMITS.sheets)
      throw new Error("Excel 没有可见工作表或数量超过上限");
    descriptors.forEach((entry, index) => {
      entry.info.index = index;
      Object.freeze(entry.info);
    });
    const model = Object.freeze({
      kind: "excel",
      sheets: Object.freeze(descriptors.map((entry) => entry.info)),
    });
    const visibleNames = new Set(descriptors.map((entry) => entry.info.name));
    let closed = false;
    let activeReads = 0;
    let freed = false;
    const release = () => {
      // worksheet 必须先退出 finally/free；close 只撤销租约，最后一个读任务负责释放 workbook。
      if (closed && activeReads === 0 && !freed) {
        freed = true;
        workbook.free();
      }
    };
    return {
      model,
      async readSheet(index, signal) {
        const checkActive = () => {
          if (closed) throw new Error("Excel 文档已关闭");
          if (signal?.aborted) throw new Error("Excel 读取请求已取消");
        };
        checkActive();
        if (!Number.isInteger(index) || index < 0 || index >= descriptors.length)
          throw new Error("Excel 工作表索引无效");
        const descriptor = descriptors[index];
        if (descriptor.chart)
          return {
            ...descriptor.info,
            columnWidths: [480],
            rowHeights: [48],
            cells: [
              {
                row: 0,
                column: 0,
                text: "图表工作表：当前原生图表渲染未支持",
                style: excelCellStyle({}, 0, null, ""),
              },
            ],
            merges: [],
            frozenRows: 0,
            frozenColumns: 0,
          };
        activeReads += 1;
        try {
          const result = await readWorksheet(
            workbook,
            descriptor,
            metadata,
            visibleNames,
            checkActive,
          );
          checkActive();
          return result;
        } finally {
          activeReads -= 1;
          release();
        }
      },
      close() {
        closed = true;
        release();
      },
    };
  } catch (error) {
    workbook?.free();
    throw new Error(`Excel 文件损坏、加密或不支持 (${error.message})`);
  }
}
