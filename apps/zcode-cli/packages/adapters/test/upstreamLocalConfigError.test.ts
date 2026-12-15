import assert from "node:assert/strict";
import test from "node:test";
import { APICallError } from "ai";
import { classifyModelFailure } from "../src/model/failure-classifier.js";
import {
  AiSdkModelAdapterError,
  createLocalProviderConfigurationErrorContext,
} from "../src/model/errors.js";

const localError = () =>
  new AiSdkModelAdapterError("provider_not_configured", "Model provider is missing an API key.", {
    cause: new Error("local credential check failed"),
    context: createLocalProviderConfigurationErrorContext({ providerId: "official" }),
  });

test("请求发出前的本地配置错误保留 provider_not_configured 且不重试", () => {
  assert.deepEqual(classifyModelFailure(localError()), {
    code: "provider_not_configured",
    message: "Model provider is missing an API key.",
    reason: "provider_not_configured",
    retryReason: "auth_refresh",
    retryable: false,
    statusCode: undefined,
  });
  assert.deepEqual(classifyModelFailure(new Error("wrap", { cause: localError() })), {
    code: "provider_not_configured",
    message: "Model provider is missing an API key.",
    reason: "provider_not_configured",
    retryReason: "auth_refresh",
    retryable: false,
    statusCode: undefined,
  });
});

test("AI SDK 缺 Key 的 AI_LoadAPIKeyError 也归为本地配置错误且不重试", () => {
  const sdkError = Object.assign(new Error("OpenAI API key is missing."), {
    name: "AI_LoadAPIKeyError",
  });
  assert.deepEqual(classifyModelFailure(sdkError), {
    code: "provider_not_configured",
    message: "OpenAI API key is missing.",
    reason: "provider_not_configured",
    retryReason: "auth_refresh",
    retryable: false,
    statusCode: undefined,
  });
  assert.deepEqual(classifyModelFailure(new Error("wrap", { cause: sdkError })), {
    code: "provider_not_configured",
    message: "OpenAI API key is missing.",
    reason: "provider_not_configured",
    retryReason: "auth_refresh",
    retryable: false,
    statusCode: undefined,
  });
});

test("已归一化的 401 provider_not_configured 错误重分类时不被改写 reason", () => {
  const normalized401 = new AiSdkModelAdapterError(
    "provider_not_configured",
    "Provider authentication failed.",
    {
      cause: new APICallError({
        message: "Unauthorized",
        url: "https://provider.example.com/v1/messages",
        requestBodyValues: {},
        statusCode: 401,
      }),
      context: { reason: "auth_failed", retryable: false, source: "provider", statusCode: 401 },
    },
  );
  assert.equal(classifyModelFailure(new Error("wrap", { cause: normalized401 })).reason, "auth_failed");
  assert.equal(classifyModelFailure(normalized401).statusCode, 401);
});

test("用户中断优先于本地配置错误", () => {
  const controller = new AbortController();
  controller.abort();
  const classification = classifyModelFailure(localError(), controller.signal);
  assert.equal(classification.code, "model_request_cancelled");
  assert.equal(classification.reason, "cancelled");
});

test("只有 code 没有 runtime 归因的错误不当作本地配置错误", () => {
  const bare = Object.assign(new Error("Something broke"), { code: "provider_not_configured" });
  assert.equal(classifyModelFailure(bare).code, "model_request_failed");
  assert.equal(classifyModelFailure(bare).reason, "unknown");
});
