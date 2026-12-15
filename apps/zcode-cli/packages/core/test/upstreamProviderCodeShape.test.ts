import assert from "node:assert/strict";
import test from "node:test";
import { createCoreErrorFromProviderBusinessLike } from "../src/runtime/helpers/provider-business-error.js";

const SCRIPT_CODE = "const x = 1;\nprocess.exit(1);";

test("核心错误归一化不把多行脚本写成 providerCode", () => {
  const longCodeError = {
    providerCode: SCRIPT_CODE,
  };
  assert.equal(createCoreErrorFromProviderBusinessLike(longCodeError), undefined);

  const validError = createCoreErrorFromProviderBusinessLike({
    ...longCodeError,
    providerCode: "3007",
  });
  assert.equal(validError?.context?.providerCode, "3007");
});

test("核心错误归一化在 success=false 时保留消息但不保留脚本码", () => {
  const failed = createCoreErrorFromProviderBusinessLike({
    success: false,
    providerCode: SCRIPT_CODE,
    message: "upstream failed",
  });
  assert.equal(failed?.context?.providerCode, undefined);
  assert.equal(failed?.message, "upstream failed");
});

test("核心错误归一化跳过 ProviderBusinessError 包装码并保留真实 providerCode", () => {
  const wrapped = createCoreErrorFromProviderBusinessLike({
    isProviderBusinessError: true,
    name: "ProviderBusinessError",
    code: "PROVIDER_BUSINESS_ERROR",
    providerCode: "3007",
    providerMessage: "quota exceeded",
  });
  assert.equal(wrapped?.context?.providerCode, "3007");
  assert.equal(wrapped?.message, "quota exceeded");
});
