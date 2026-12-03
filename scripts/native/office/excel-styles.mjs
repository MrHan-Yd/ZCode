const child = (node, name) => node.children.find((item) => item.name === name);
const flag = (node, name) => {
  const item = child(node, name);
  return Boolean(item && item.attrs.val !== "0" && item.attrs.val !== "false");
};
const colorInput = (node) => node?.attrs;

/** Normalize source OOXML style indexes, which this WASM release can misassociate with borders. */
export function xmlStylePart(node) {
  if (node.name === "font")
    return {
      name: child(node, "name")?.attrs.val,
      size: Number(child(node, "sz")?.attrs.val ?? 11),
      bold: flag(node, "b"),
      italic: flag(node, "i"),
      color: colorInput(child(node, "color")),
    };
  if (node.name === "fill") {
    const pattern = child(node, "patternFill");
    const gradient = child(node, "gradientFill");
    return {
      fillType: pattern?.attrs.patternType ?? (gradient ? "gradient" : "none"),
      color: colorInput(child(pattern ?? gradient ?? node, "fgColor")),
      foreground: colorInput(child(pattern ?? node, "fgColor")),
      background: colorInput(child(pattern ?? node, "bgColor")),
    };
  }
  if (node.name === "border")
    return Object.fromEntries(
      ["top", "right", "bottom", "left"].map((side) => {
        const edge = child(node, side);
        return [
          side,
          edge ? { style: edge.attrs.style, color: colorInput(child(edge, "color")) } : undefined,
        ];
      }),
    );
  const alignment = child(node, "alignment")?.attrs ?? {};
  return {
    fontId: Number(node.attrs.fontId ?? 0),
    fillId: Number(node.attrs.fillId ?? 0),
    borderId: Number(node.attrs.borderId ?? 0),
    alignment,
  };
}

const INDEXED = (
  "000000 FFFFFF FF0000 00FF00 0000FF FFFF00 FF00FF 00FFFF " +
  "000000 FFFFFF FF0000 00FF00 0000FF FFFF00 FF00FF 00FFFF " +
  "800000 008000 000080 808000 800080 008080 C0C0C0 808080 " +
  "9999FF 993366 FFFFCC CCFFFF 660066 FF8080 0066CC CCCCCC " +
  "000080 FF00FF FFFF00 00FFFF 800080 800000 008080 0000FF " +
  "00CCFF CCFFFF CCFFCC FFFF99 99CCFF FF99CC CC99FF FFCC99 " +
  "3366FF 33CCCC 99CC00 FFCC00 FF9900 FF6600 666699 969696 " +
  "003366 339966 003300 333300 993300 993366 333399 333333"
).split(" ");
const THEMES = [
  "FFFFFF",
  "000000",
  "E7E6E6",
  "44546A",
  "4472C4",
  "ED7D31",
  "A5A5A5",
  "FFC000",
  "5B9BD5",
  "70AD47",
  "0563C1",
  "954F72",
];
const hexByte = (value) =>
  Math.round(Math.max(0, Math.min(255, value)))
    .toString(16)
    .padStart(2, "0")
    .toUpperCase();

function tintColor(rgb, tint) {
  if (!Number.isFinite(tint) || tint === 0) return rgb;
  const values = [0, 2, 4].map(
    (offset) => Number.parseInt(rgb.slice(offset, offset + 2), 16) / 255,
  );
  const max = Math.max(...values),
    min = Math.min(...values);
  const lightness = (max + min) / 2;
  const delta = max - min;
  let hue = 0;
  if (delta) {
    const [r, g, b] = values;
    hue =
      max === r
        ? (g - b) / delta + (g < b ? 6 : 0)
        : max === g
          ? (b - r) / delta + 2
          : (r - g) / delta + 4;
    hue /= 6;
  }
  const saturation = delta === 0 ? 0 : delta / (1 - Math.abs(2 * lightness - 1));
  const l = Math.max(
    0,
    Math.min(1, tint < 0 ? lightness * (1 + tint) : lightness * (1 - tint) + tint),
  );
  const c = (1 - Math.abs(2 * l - 1)) * saturation;
  const x = c * (1 - Math.abs(((hue * 6) % 2) - 1));
  const m = l - c / 2;
  const components =
    hue < 1 / 6
      ? [c, x, 0]
      : hue < 2 / 6
        ? [x, c, 0]
        : hue < 3 / 6
          ? [0, c, x]
          : hue < 4 / 6
            ? [0, x, c]
            : hue < 5 / 6
              ? [x, 0, c]
              : [c, 0, x];
  return components.map((value) => hexByte((value + m) * 255)).join("");
}

export function excelColor(input, metadata, fallback) {
  if (!input || input.auto === "1" || input.colorType === "auto") return fallback;
  let hex = input.rgb ?? input.argb ?? input.hex;
  if (!hex && (input.theme !== undefined || input.themeIndex !== undefined)) {
    const index = Number(input.theme ?? input.themeIndex);
    hex = metadata?.theme.colors[index] ?? THEMES[index];
  }
  if (!hex && (input.indexed !== undefined || input.paletteIndex !== undefined)) {
    const index = Number(input.indexed ?? input.paletteIndex);
    hex = metadata?.styles.indexedColors[index] ?? INDEXED[index];
  }
  if (!hex && [input.r, input.g, input.b].every(Number.isFinite))
    hex = [input.r, input.g, input.b].map(hexByte).join("");
  if (typeof hex !== "string") return fallback;
  hex = hex.replace(/^#/, "").toUpperCase();
  if (!/^(?:[A-F\d]{6}|[A-F\d]{8})$/.test(hex)) return fallback;
  const alpha = hex.length === 8 ? hex.slice(0, 2) : "FF";
  const rgb = tintColor(hex.length === 8 ? hex.slice(2) : hex, Number(input.tint ?? 0));
  return `#${rgb}${alpha === "FF" ? "" : alpha}`;
}

function borderStyle(edge, metadata) {
  if (!edge?.style || edge.style === "none") return undefined;
  const width =
    edge.style === "double" || edge.style === "thick" ? 3 : edge.style.startsWith("medium") ? 2 : 1;
  const style =
    edge.style === "double"
      ? "double"
      : /dot/i.test(edge.style)
        ? "dotted"
        : /dash/i.test(edge.style)
          ? "dashed"
          : "solid";
  return { color: excelColor(edge.color, metadata, "#000000"), width, style };
}

/** @typedef {import('./contract.js').OfficeCellBorder} ExcelBorder */
/** @typedef {import('./contract.js').OfficeCellStyle} ExcelCellStyle */

/** Return only native-readable values, never a JS or WASM style object. @returns {ExcelCellStyle} */
export function excelCellStyle(raw, xmlStyleId, metadata, text, numeric = false) {
  const xf = metadata?.styles.xfs[xmlStyleId];
  const font = xf ? (metadata.styles.fonts[xf.fontId] ?? raw?.font ?? {}) : (raw?.font ?? {});
  const fill = xf ? (metadata.styles.fills[xf.fillId] ?? raw?.fill ?? {}) : (raw?.fill ?? {});
  const border = xf
    ? (metadata.styles.borders[xf.borderId] ?? raw?.border ?? {})
    : (raw?.border ?? {});
  const align = xf ? xf.alignment : (raw?.alignment ?? {});
  const horizontal = align.horizontal;
  const style = {
    fontFamily:
      typeof font.name === "string" && font.name
        ? font.name
        : metadata?.theme.minorFont || "Calibri",
    fontSize:
      ((Number.isFinite(font.size) && font.size > 0 ? Math.min(font.size, 4096) : 11) * 96) / 72,
    bold: Boolean(font.bold),
    italic: Boolean(font.italic),
    foreground: excelColor(font.color, metadata, "#000000"),
    background:
      fill.fillType === "none"
        ? "#FFFFFF"
        : excelColor(fill.color ?? fill.foreground ?? fill.background, metadata, "#FFFFFF"),
    alignment:
      horizontal === "center" || horizontal === "centerContinuous"
        ? "center"
        : horizontal === "right" ||
            ((!horizontal || horizontal === "general") &&
              (numeric || /^[-+]?\d[\d.,%\s]*$/.test(text)))
          ? "right"
          : "left",
    verticalAlignment:
      align.vertical === "top" ? "top" : align.vertical === "center" ? "middle" : "bottom",
    wrap: align.wrapText === "1" || align.wrapText === "true" || align.wrapText === true,
  };
  for (const [side, name] of [
    ["top", "borderTop"],
    ["right", "borderRight"],
    ["bottom", "borderBottom"],
    ["left", "borderLeft"],
  ]) {
    const edge = borderStyle(border[side], metadata);
    if (edge) style[name] = edge;
  }
  return style;
}

export function columnWidthPixels(width) {
  const value = Number.isFinite(width) && width >= 0 ? width : 8.43;
  return value < 1
    ? Math.floor(value * 12 + 0.5)
    : Math.floor(((256 * value + Math.floor(128 / 7)) / 256) * 7);
}
