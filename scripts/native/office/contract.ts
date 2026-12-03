export type OfficeKind = "docx" | "doc" | "excel";

export interface OfficeCharacter {
  rune: number;
  left: number;
  top: number;
  right: number;
  bottom: number;
}
export interface OfficeLink {
  left: number;
  top: number;
  right: number;
  bottom: number;
  href: string;
}
export interface OfficePage {
  index: number;
  width: number;
  height: number;
  chars: OfficeCharacter[];
  links: OfficeLink[];
  anchors: { id: string; left: number; top: number }[];
}
export interface OfficeSheetInfo {
  index: number;
  name: string;
  rows: number;
  columns: number;
}
export type OfficeModel =
  | { kind: "docx" | "doc"; pages: OfficePage[] }
  | { kind: "excel"; sheets: OfficeSheetInfo[] };

export interface OfficeCellBorder {
  color: string;
  width: number;
  style: "solid" | "dashed" | "dotted" | "double";
}
export interface OfficeCellStyle {
  fontFamily: string;
  fontSize: number;
  bold: boolean;
  italic: boolean;
  foreground: string;
  background: string;
  alignment: "left" | "center" | "right";
  verticalAlignment: "top" | "middle" | "bottom";
  wrap: boolean;
  borderTop?: OfficeCellBorder;
  borderRight?: OfficeCellBorder;
  borderBottom?: OfficeCellBorder;
  borderLeft?: OfficeCellBorder;
}
export interface OfficeSheet extends OfficeSheetInfo {
  columnWidths: number[];
  rowHeights: number[];
  cells: {
    row: number;
    column: number;
    text: string;
    formula?: string;
    style: OfficeCellStyle;
    href?: string;
  }[];
  merges: { row: number; column: number; rowSpan: number; columnSpan: number }[];
  frozenRows: number;
  frozenColumns: number;
}
export interface OfficePageRender {
  index: number;
  png: string;
  width: number;
  height: number;
}
export type OfficeRequest =
  | { id: string; method: "open"; source: { path: string; kind: OfficeKind; data: string } }
  | { id: string; method: "readSheet" | "renderPage"; documentId: string; index: number }
  | { id: string; method: "close"; documentId: string }
  | { id: string; method: "cancel"; targetId: string }
  | { id: string; method: "shutdown" };
export interface OfficeResponse {
  id: string;
  result?:
    | { documentId: string; model: OfficeModel }
    | OfficeSheet
    | OfficePageRender
    | Record<string, never>;
  error?: { message: string };
}
