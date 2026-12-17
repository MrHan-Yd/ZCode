import assert from "node:assert/strict";
import { PassThrough } from "node:stream";
import test from "node:test";
import { V4_METHODS } from "@zcode/shared/zcode-protocol-v4";
import { ZCodeProtocolNdjsonConnection } from "../src/zcode-protocol/transport.js";

function waitFor(predicate: () => boolean, timeoutMs = 1_000): Promise<void> {
  const startedAt = Date.now();
  return new Promise((resolve, reject) => {
    const check = () => {
      if (predicate()) {
        resolve();
        return;
      }
      if (Date.now() - startedAt > timeoutMs) {
        reject(new Error("Timed out waiting for transport condition"));
        return;
      }
      setTimeout(check, 5);
    };
    check();
  });
}

test("并发尾部预览按单飞上限排队，不无界并发", async () => {
  const input = new PassThrough();
  const output = new PassThrough();
  const firstStarted = Promise.withResolvers<void>();
  const releaseFirst = Promise.withResolvers<void>();
  let active = 0;
  let maxActive = 0;
  let handledCount = 0;
  const connection = new ZCodeProtocolNdjsonConnection({
    input,
    output,
    handleMessage: async (message) => {
      if (!("id" in message) || !("method" in message)) return undefined;
      if (message.method === V4_METHODS.conversationTailPreview) {
        active += 1;
        maxActive = Math.max(maxActive, active);
        try {
          const first = handledCount === 0;
          handledCount += 1;
          if (first) {
            firstStarted.resolve();
            await releaseFirst.promise;
          }
          return {
            id: message.id,
            result: { sessionId: "sess-1", hasMore: false, messages: [] },
          };
        } finally {
          active -= 1;
        }
      }
      return { id: message.id, result: {} };
    },
  });
  connection.start();
  try {
    for (const id of [1, 2]) {
      input.write(
        `${JSON.stringify({
          id,
          method: V4_METHODS.conversationTailPreview,
          params: { sessionId: "sess-1" },
        })}\n`,
      );
    }
    await firstStarted.promise;
    await new Promise((resolve) => setTimeout(resolve, 20));
    assert.equal(handledCount, 1);
    assert.equal(maxActive, 1);
    releaseFirst.resolve();
    await waitFor(() => handledCount === 2);
    assert.equal(maxActive, 1);
  } finally {
    releaseFirst.resolve();
    input.end();
    await connection.waitForClose();
  }
});

test("尾部预览绕过被订阅恢复占住的串行请求队列", async () => {
  const input = new PassThrough();
  const output = new PassThrough();
  const subscribeStarted = Promise.withResolvers<void>();
  const releaseSubscribe = Promise.withResolvers<void>();
  const handled: string[] = [];
  const connection = new ZCodeProtocolNdjsonConnection({
    input,
    output,
    handleMessage: async (message) => {
      if (!("id" in message) || !("method" in message)) return undefined;
      if (message.method === V4_METHODS.conversationSubscribe) {
        handled.push("subscribe");
        subscribeStarted.resolve();
        await releaseSubscribe.promise;
        return { id: message.id, result: { ack: { subscriptionId: "sub-1" } } };
      }
      if (message.method === V4_METHODS.conversationTailPreview) {
        handled.push("tailPreview");
        return {
          id: message.id,
          result: { sessionId: "sess-1", hasMore: false, messages: [] },
        };
      }
      return { id: message.id, result: {} };
    },
  });
  connection.start();
  try {
    input.write(
      `${JSON.stringify({
        id: 1,
        method: V4_METHODS.conversationSubscribe,
        params: { topic: "conversation/sess-1" },
      })}\n`,
    );
    input.write(
      `${JSON.stringify({
        id: 2,
        method: V4_METHODS.conversationTailPreview,
        params: { sessionId: "sess-1" },
      })}\n`,
    );
    await subscribeStarted.promise;
    await waitFor(() => handled.includes("tailPreview"));
    assert.deepEqual(handled, ["subscribe", "tailPreview"]);
    releaseSubscribe.resolve();
  } finally {
    releaseSubscribe.resolve();
    input.end();
    await connection.waitForClose();
  }
});
