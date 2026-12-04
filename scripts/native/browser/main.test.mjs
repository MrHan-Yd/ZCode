import assert from "node:assert/strict";
import test from "node:test";

import { createBrowserHost } from "./main.mjs";

function fakeEngine(overrides = {}) {
  return {
    generation: 3,
    async openTab(input) {
      return { url: input.url, title: "fake", canGoBack: false, canGoForward: false };
    },
    async closeTab() {},
    async state() {
      return { url: "about:blank", title: "", canGoBack: false, canGoForward: false };
    },
    async shutdown() {},
    ...overrides,
  };
}

test("信封校验、未知方法与重复 requestId", async () => {
  const host = createBrowserHost({ engine: fakeEngine(), write: () => true });
  await assert.rejects(host.dispatch({ id: "bad id", method: "state" }), /信封无效/);
  await assert.rejects(
    host.dispatch({ id: "browser-1", method: "nope" }),
    (error) => error.code === "capability_unsupported",
  );

  let release;
  const blocked = new Promise((resolve) => {
    release = resolve;
  });
  const slow = createBrowserHost({
    engine: fakeEngine({
      async state() {
        await blocked;
        return { url: "about:blank", title: "", canGoBack: false, canGoForward: false };
      },
    }),
    write: () => true,
  });
  const first = slow.dispatch({ id: "browser-2", method: "state", tabId: "t1" });
  await assert.rejects(slow.dispatch({ id: "browser-2", method: "state", tabId: "t1" }), /重复/);
  release();
  await first;
});

test("cancel 让等待中的命令返回 cancelled", async () => {
  let release;
  const blocked = new Promise((resolve) => {
    release = resolve;
  });
  const host = createBrowserHost({
    engine: fakeEngine({
      async state() {
        await blocked;
        return { url: "about:blank", title: "", canGoBack: false, canGoForward: false };
      },
    }),
    write: () => true,
  });
  const pending = host.dispatch({ id: "browser-3", method: "state", tabId: "t1" });
  await new Promise((resolve) => setTimeout(resolve, 20));
  await host.dispatch({ id: "control-1", method: "cancel", targetId: "browser-3" });
  await assert.rejects(
    pending,
    (error) => error.code === "cancelled" || error.code === "execution_error",
  );
  release();
});

test("shutdown 与 EOF/repeated close 共享 context 关闭屏障", async () => {
  const started = Promise.withResolvers();
  const exit = Promise.withResolvers();
  let calls = 0;
  const host = createBrowserHost({
    engine: fakeEngine({
      async shutdown() {
        calls++;
        started.resolve();
        await exit.promise;
      },
    }),
    write: () => true,
  });
  const response = host.dispatch({ id: "shutdown-1", method: "shutdown" });
  await started.promise;
  let eofClosed = false;
  let repeatedReplied = false;
  const eof = host.close().then(() => {
    eofClosed = true;
  });
  const repeated = host.dispatch({ id: "shutdown-2", method: "shutdown" }).then(() => {
    repeatedReplied = true;
  });
  try {
    await Promise.resolve();
    await Promise.resolve();
    assert.equal(eofClosed, false, "EOF 不能越过进行中的 Chromium close");
    assert.equal(repeatedReplied, false, "重复 shutdown 不能提前响应");
    await assert.rejects(host.dispatch({ id: "ping-closed", method: "ping" }), /已关闭/);
  } finally {
    exit.resolve();
    await Promise.all([response, eof, repeated]);
  }
  assert.equal(calls, 1);
});

test("shutdown 失败不能被后续 EOF/repeated close 吞掉", async () => {
  const failure = new Error("context close failed");
  const host = createBrowserHost({
    engine: fakeEngine({
      async shutdown() {
        throw failure;
      },
    }),
    write: () => true,
  });
  await assert.rejects(host.close(), (error) => error === failure);
  await assert.rejects(host.close(), (error) => error === failure);
  await assert.rejects(
    host.dispatch({ id: "shutdown-failed", method: "shutdown" }),
    (error) => error === failure,
  );
});

test("帧事件写入失败时不影响响应", async () => {
  const lines = [];
  const host = createBrowserHost({
    engine: fakeEngine(),
    write: (line) => {
      lines.push(line);
      return false;
    },
  });
  const result = await host.dispatch({
    id: "browser-4",
    method: "openTab",
    tabId: "t1",
    url: "https://example.com",
  });
  assert.equal(result.url, "https://example.com");
});
