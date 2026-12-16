import assert from "node:assert/strict";
import test from "node:test";
import { createSessionId, createTraceId } from "@zcode/contracts";
import {
  ZCODE_REPLY_LANGUAGE_REQUEST_TIMEOUT_MS,
  zcodeProtocolMethods,
  zcodeSessionReadReplyLanguageResultSchema,
} from "@zcode/shared";
import { createWorkspaceZCodeApp } from "../src/zcode-protocol/workspace-model-runtime.js";

test("CLI bootstrap 通过 session/readReplyLanguage 反向请求读取回复语言，2s 超时且校验应答", async () => {
  const calls: Array<{
    method: string;
    params: unknown;
    options: unknown;
  }> = [];
  let capturedReadReplyLanguage: ((input: {
    sessionId: string;
    signal?: AbortSignal;
    traceContext: { traceId: string; sessionId: string };
  }) => Promise<string | null>) | undefined;

  const context = {
    deps: {
      platform: {},
      createZCodeApp: async (options: {
        readReplyLanguage?: typeof capturedReadReplyLanguage;
      }) => {
        capturedReadReplyLanguage = options.readReplyLanguage;
        return {};
      },
    },
    requestClient: async (
      method: string,
      params: unknown,
      schema: { parse(value: unknown): unknown },
      options: unknown,
    ) => {
      calls.push({ method, params, options });
      return schema.parse({ language: "简体中文" });
    },
  };

  await createWorkspaceZCodeApp(
    context as never,
    { workspacePath: "/tmp/workspace", workspaceKey: "/tmp/workspace" } as never,
    { runtimeConfig: { workingDirectory: "/tmp/workspace" } } as never,
  );

  assert.ok(capturedReadReplyLanguage);
  const sessionId = createSessionId("reply-language-session");
  const traceContext = { traceId: createTraceId(), sessionId };
  const language = await capturedReadReplyLanguage!({
    sessionId: String(sessionId),
    traceContext,
  });
  assert.equal(language, "简体中文");
  assert.equal(calls.length, 1);
  assert.equal(calls[0]?.method, zcodeProtocolMethods.sessionReadReplyLanguage);
  assert.deepEqual(calls[0]?.params, { sessionId: String(sessionId) });
  const requestOptions = calls[0]?.options as { timeoutMs?: number; trace?: unknown };
  assert.equal(requestOptions.timeoutMs, ZCODE_REPLY_LANGUAGE_REQUEST_TIMEOUT_MS);
  assert.equal(ZCODE_REPLY_LANGUAGE_REQUEST_TIMEOUT_MS, 2_000);
  assert.ok(requestOptions.trace);
  assert.deepEqual(zcodeSessionReadReplyLanguageResultSchema.parse({ language: null }), {
    language: null,
  });
  assert.equal(zcodeSessionReadReplyLanguageResultSchema.safeParse({ language: "" }).success, false);
});
