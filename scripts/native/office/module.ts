export const nativeOfficeModule = {
  id: "native-office",
  owner: "native-content-engine",
  requires: [],
  layers: ["adapters", "ui"],
  publicEntrypoints: ["scripts/native/office/contract.ts"],
} as const;
