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
  await assert.rejects(host.dispatch({ id: "browser-1", method: "nope" }), (error) => error.code === "capability_unsupported");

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
  await assert.rejects(pending, (error) => error.code === "cancelled" || error.code === "execution_error");
  release();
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
  const result = await host.dispatch({ id: "browser-4", method: "openTab", tabId: "t1", url: "https://example.com" });
  assert.equal(result.url, "https://example.com");
});
