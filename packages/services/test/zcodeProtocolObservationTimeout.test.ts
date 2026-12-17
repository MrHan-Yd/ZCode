import assert from "node:assert/strict";
import test, { mock } from "node:test";
import { Emitter } from "@zcode/rpc";
import {
  ZCodeProtocolClient,
  ZCodeProtocolRequestTimeoutError,
} from "../src/zcode-agent/zcodeProtocolClient.js";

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

test("观测请求超时只失败本请求，不触发运行时回收事件", async () => {
  mock.timers.enable({ apis: ["setTimeout"] });
  const client = new ZCodeProtocolClient(createFakeTransport() as never);
  const observed: unknown[] = [];
  client.onRequestTimeout((event) => observed.push(event));
  try {
    const request = client.request(
      "plugins/list" as never,
      {},
      undefined,
      { timeoutMs: 5_000, lifecycle: "observation" },
    );
    const rejection = request.catch((error: unknown) => error);
    mock.timers.tick(5_000);
    const error = await rejection;
    assert.ok(error instanceof ZCodeProtocolRequestTimeoutError);
    assert.equal(error.timeoutMs, 5_000);
    assert.deepEqual(observed, []);
  } finally {
    client.dispose();
    mock.timers.reset();
  }
});

test("业务请求超时仍会上报 requestTimeout 事件", async () => {
  mock.timers.enable({ apis: ["setTimeout"] });
  const client = new ZCodeProtocolClient(createFakeTransport() as never);
  const observed: unknown[] = [];
  client.onRequestTimeout((event) => observed.push(event));
  try {
    const request = client.request(
      "workspace/cancelGenerateText" as never,
      {},
      undefined,
      { timeoutMs: 180_000 },
    );
    const rejection = request.catch((error: unknown) => error);
    mock.timers.tick(180_000);
    await rejection;
    assert.equal(observed.length, 1);
  } finally {
    client.dispose();
    mock.timers.reset();
  }
});
