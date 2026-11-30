export const nativeBaselineVerificationModule = {
  id: "native-baseline-verification",
  owner: "native-verification",
  requires: [],
  layers: ["domain", "app", "adapters"],
  publicEntrypoints: ["scripts/native-baseline/contract.ts"],
} as const;
