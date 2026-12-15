import assert from "node:assert/strict";
import test from "node:test";
import {
  isProviderCodeShaped,
  readProviderBusinessFailureFromBody,
} from "../src/model/model-execution.js";
import { detectProviderBusinessFinishError } from "../src/model/provider-finish-business-error.js";
import {
  AiSdkModelAdapterError,
  createLocalProviderConfigurationErrorContext,
} from "../src/model/errors.js";

const SCRIPT_CODE = "const x = 1;\nprocess.exit(1);";

test("providerCode 形状校验只接受数字或短标识符", () => {
  assert.equal(isProviderCodeShaped("3007"), true);
  assert.equal(isProviderCodeShaped("insufficient_quota"), true);
  assert.equal(isProviderCodeShaped("provider.code-1"), true);
  assert.equal(isProviderCodeShaped(SCRIPT_CODE), false);
  assert.equal(isProviderCodeShaped("a".repeat(65)), false);
});

test("响应体 code 为多行脚本时不当作 providerCode", () => {
  assert.equal(readProviderBusinessFailureFromBody({ code: SCRIPT_CODE }), undefined);
  assert.equal(readProviderBusinessFailureFromBody({ providerCode: SCRIPT_CODE }), undefined);

  const failure = readProviderBusinessFailureFromBody({ success: false, code: SCRIPT_CODE });
  assert.equal(failure?.providerCode, undefined);
  assert.equal(readProviderBusinessFailureFromBody({ success: false, code: "3007" })?.providerCode, "3007");
});

test("finish 错误 code 为多行脚本时不构造业务错误", () => {
  assert.equal(
    detectProviderBusinessFinishError({
      providerId: "test",
      providerKind: "openai-compatible",
      source: { type: "error", finishReason: "stop", error: { providerCode: SCRIPT_CODE } },
    }),
    undefined,
  );
  assert.equal(
    detectProviderBusinessFinishError({
      providerId: "test",
      providerKind: "openai-compatible",
      source: { type: "error", finishReason: "stop", error: { code: SCRIPT_CODE } },
    }),
    undefined,
  );
  assert.equal(
    detectProviderBusinessFinishError({
      providerId: "test",
      providerKind: "openai-compatible",
      source: { type: "error", finishReason: "stop", providerCode: SCRIPT_CODE },
    }),
    undefined,
  );
  const valid = detectProviderBusinessFinishError({
    providerId: "test",
    providerKind: "openai-compatible",
    source: { type: "error", finishReason: "stop", error: { code: "3007" } },
  });
  assert.equal(valid?.providerCode, "3007");
});

test("finish error chunk 里的本地配置错误不被重建成供应商业务错误", () => {
  const localError = new AiSdkModelAdapterError(
    "provider_not_configured",
    "Model provider is missing an API key.",
    { context: createLocalProviderConfigurationErrorContext({ providerId: "official" }) },
  );
  assert.equal(
    detectProviderBusinessFinishError({
      providerId: "test",
      providerKind: "openai-compatible",
      source: { type: "error", finishReason: "stop", error: localError },
    }),
    undefined,
  );
});
