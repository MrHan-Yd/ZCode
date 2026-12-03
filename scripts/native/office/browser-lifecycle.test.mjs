import assert from "node:assert/strict";
import test from "node:test";
import { OfficeBrowser } from "./browser.mjs";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { chromium } = require("playwright-core");

test("closing an in-flight Chromium start disposes the late browser before resolving", async () => {
  const browser = new OfficeBrowser();
  const original = chromium.launch;
  let launched;
  let signalStart;
  let releaseStart;
  const started = new Promise((resolve) => { signalStart = resolve; });
  const released = new Promise((resolve) => { releaseStart = resolve; });
  chromium.launch = async (...args) => {
    signalStart();
    await released;
    launched = await original.call(chromium, ...args);
    return launched;
  };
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
    chromium.launch = original;
    await browser.close();
  }
});
