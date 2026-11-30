import type {
  NativeBaselineCheckRequest,
  NativeBaselineCheckResult,
  NativeBaselineVerifier,
} from "./contract.js";

export const exampleRequest: NativeBaselineCheckRequest = {
  repositoryRoot: "/example/zcode",
};

export const exampleResult: NativeBaselineCheckResult = {
  ok: true,
  registries: [{ id: "side-panes", source: "packages/ui/src/lib/workspaceSidePane.ts", items: 19 }],
  mappings: 19,
  scenarios: 1,
  errors: [],
};

export async function verifyExample(verifier: NativeBaselineVerifier) {
  return verifier.check(exampleRequest);
}
