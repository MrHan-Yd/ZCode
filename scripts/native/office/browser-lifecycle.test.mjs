import assert from "node:assert/strict";
import test from "node:test";
import { createRequire } from "node:module";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import os from "node:os";
import path from "node:path";

const require = createRequire(import.meta.url);
const { chromium } = require("playwright-core");
const GPU_DISABLE_ARGS = ["--disable-gpu", "--disable-gpu-compositing"];

async function withFakeAssets(t, acceleration) {
  const root = await mkdtemp(path.join(os.tmpdir(), "nd31-office-launch-"));
  t.after(() => rm(root, { recursive: true, force: true }));
  await writeFile(path.join(root, "index.html"), "<!doctype html>");
  for (const [key, next] of Object.entries({
    ZCODE_NATIVE_CHROMIUM_HARDWARE_ACCELERATION_ENABLED: acceleration,
    ZCODE_OFFICE_CHROMIUM_PATH: process.execPath,
    ZCODE_OFFICE_ASSETS: root,
  })) {
    const previous = process.env[key];
    if (next === undefined) delete process.env[key];
    else process.env[key] = next;
    t.after(() => {
      if (previous === undefined) delete process.env[key];
      else process.env[key] = previous;
    });
  }
  const { OfficeBrowser } = await import(`./browser.mjs?fixture=${encodeURIComponent(root)}`);
  const browser = new OfficeBrowser();
  t.after(() => browser.close());
  return browser;
}

function fakeChromiumBrowser() {
  let connected = true;
  const contexts = [];
  return {
    contexts,
    isConnected() {
      return connected;
    },
    async close() {
      connected = false;
    },
    async newContext(options) {
      assert.equal(options.acceptDownloads, false);
      assert.equal(options.serviceWorkers, "block");
      assert.deepEqual(options.viewport, { width: 1600, height: 1200 });
      const context = {
        closed: false,
        routes: [],
        async close() {
          context.closed = true;
        },
        async route(pattern, handler) {
          assert.equal(pattern, "**/*");
          context.routes.push(handler);
        },
        async routeWebSocket(pattern) {
          assert.equal(pattern, "**/*");
        },
        async newPage() {
          return {
            on() {},
            async goto(origin) {
              assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/);
            },
            async waitForFunction() {},
            async evaluate(_expression, params) {
              return { kind: params.type || "pptx", pages: [] };
            },
          };
        },
      };
      contexts.push(context);
      return context;
    },
  };
}

for (const [label, value] of [
  ["default", undefined],
  ["false", "0"],
  ["true", "1"],
]) {
  test(`ND31 fake Chromium Office launch: ${label}`, async (t) => {
    const browser = await withFakeAssets(t, value);
    const fake = fakeChromiumBrowser();
    const launch = t.mock.method(chromium, "launch", async (options) => {
      assert.equal(options.headless, true);
      assert.equal(options.executablePath, process.execPath);
      assert.deepEqual(options.args || [], value === "0" ? GPU_DISABLE_ARGS : []);
      return fake;
    });
    const word = await browser.openWord(Buffer.from("fake-word"), "docx", "fixture.docx");
    t.after(() => word.close());
    process.env.ZCODE_NATIVE_CHROMIUM_HARDWARE_ACCELERATION_ENABLED = value === "0" ? "1" : "0";
    const pptx = await browser.openPptx(Buffer.from("fake-pptx"), "fixture.pptx");
    t.after(() => pptx.close());
    assert.equal(launch.mock.callCount(), 1, "偏好变化不能重建 Word/PPTX 已使用的 Chromium");
    assert.equal(fake.isConnected(), true);
    assert.equal(fake.contexts[0].closed, false);
    assert.equal(fake.contexts.length, 2, "不同文档保持独立 context");
    for (const context of fake.contexts) {
      let blocked = false;
      await context.routes[0]({
        request: () => ({
          url: () => "https://outside.invalid/asset",
          isNavigationRequest: () => false,
        }),
        async abort() {
          blocked = true;
        },
        async continue() {
          assert.fail("Office 不得放行外网");
        },
      });
      assert.equal(blocked, true);
    }
    await browser.close();
    assert.equal(fake.isConnected(), false);
  });
}

test("closing an in-flight Chromium start disposes the late browser before resolving", async (t) => {
  const browser = await withFakeAssets(t);
  const launched = fakeChromiumBrowser();
  let signalStart;
  let releaseStart;
  const started = new Promise((resolve) => {
    signalStart = resolve;
  });
  const released = new Promise((resolve) => {
    releaseStart = resolve;
  });
  t.mock.method(chromium, "launch", async () => {
    signalStart();
    await released;
    return launched;
  });
  try {
    const opening = browser.openWord(Buffer.from("not-word"), "docx", "fixture.docx");
    const rejected = assert.rejects(opening, /启动已取消|未安装/);
    await started;
    const closing = browser.close();
    releaseStart();
    await closing;
    await rejected;
    assert.equal(launched.isConnected(), false);
  } finally {
    releaseStart();
    await browser.close();
  }
});
