import type { OfficeRequest, OfficeModel } from "./contract.js";

export const openWordExample: OfficeRequest = {
  id: "request-1",
  method: "open",
  source: { path: "example.docx", kind: "docx", data: "UEs=" },
};
export const emptySheetExample: OfficeModel = {
  kind: "excel",
  sheets: [{ index: 0, name: "Sheet1", rows: 0, columns: 0 }],
};
