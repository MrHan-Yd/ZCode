import assert from "node:assert/strict";
import { Emitter } from "@zcode/rpc";
import test from "node:test";
import {
  ZCodeStorageStartupError,
  isStorageStartupTransportClosedError,
  retryOnceOnStorageStartupTransportClosed,
} from "../src/zcode-agent/zcodeStorageStartupGate.js";
import { ZCodeProtocolClient } from "../src/zcode-agent/zcodeProtocolClient.js";

function createFakeTransport() {
  const message = new Emitter<unknown>();
  const close = new Emitter<{ reason?: string }>();
  return {
    kind: "memory" as const,
    onMessage: message.event,
    onClose: close.event,
    async send() {},
    dispose() {
      close.fire({ reason: "test-close" });
      message.dispose();
      close.dispose();
    },
  };
}

test("启动中 transport_closed 失败后在新 runtime 上重试一次", async () => {
  let attempts = 0;
  const retried: string[] = [];
  const result = await retryOnceOnStorageStartupTransportClosed(
    async () => {
      attempts += 1;
      if (attempts === 1) throw new ZCodeStorageStartupError("transport_closed");
      return "accepted";
    },
    (error) => retried.push(error.errorCode),
  );
  assert.equal(result, "accepted");
  assert.equal(attempts, 2);
  assert.deepEqual(retried, ["transport_closed"]);
});

test("只有 transport_closed 允许重试，其他启动失败与普通异常直接抛出", async () => {
  for (const error of [
    new ZCodeStorageStartupError("lock_timeout"),
    new ZCodeStorageStartupError("startup_status_timeout"),
    new Error("ZCode agent transport closed"),
  ]) {
    let attempts = 0;
    await assert.rejects(
      retryOnceOnStorageStartupTransportClosed(async () => {
        attempts += 1;
        throw error;
      }),
      (thrown: unknown) => thrown === error,
    );
    assert.equal(attempts, 1);
  }
});

test("重试后仍失败时向上抛出，最多执行两次", async () => {
  let attempts = 0;
  await assert.rejects(
    retryOnceOnStorageStartupTransportClosed(async () => {
      attempts += 1;
      throw new ZCodeStorageStartupError("transport_closed");
    }),
    (error: unknown) =>
      error instanceof ZCodeStorageStartupError && error.errorCode === "transport_closed",
  );
  assert.equal(attempts, 2);
});

test("ZCodeProtocolClient 启动期断开抛出的错误可被重试判定识别", async () => {
  const client = new ZCodeProtocolClient(createFakeTransport() as never, {
    requireStorageStartup: true,
  });
  const request = client.request("plugins/list" as never, {});
  client.dispose();
  const error = await request.catch((reason: unknown) => reason);
  assert.ok(error instanceof ZCodeStorageStartupError);
  assert.equal(error.errorCode, "transport_closed");
  assert.equal(isStorageStartupTransportClosedError(error), true);
});
