import assert from "node:assert/strict";
import test from "node:test";
import { classifyModelFailure } from "../src/model/failure-classifier.js";

test("AI_MissingToolResultsError 归类为不可重试的本地请求错误", () => {
  const error = Object.assign(new Error("Tool results are missing for tool call call_abc."), {
    name: "AI_MissingToolResultsError",
    toolCallIds: ["call_abc"],
  });

  const failure = classifyModelFailure(error);

  assert.equal(failure.code, "invalid_model_request");
  assert.equal(failure.reason, "invalid_request");
  assert.equal(failure.retryable, false);
  assert.match(failure.message, /tool calls without results/);
});

test("普通未知错误仍走 ModelRequestFailed 兜底", () => {
  const failure = classifyModelFailure(new Error("boom"));

  assert.equal(failure.code, "model_request_failed");
  assert.equal(failure.retryable, false);
});
