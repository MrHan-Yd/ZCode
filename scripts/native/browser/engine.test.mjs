import assert from "node:assert/strict";
import { createServer } from "node:http";
import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { chromium } from "playwright-core";

import { BrowserEngine } from "./engine.mjs";
import { RecordingRegistry } from "./recordings.mjs";
import { dialogOf, handleDialogOnTab } from "./capabilities.mjs";
import { importChromeCookies } from "./settings.mjs";
import { stat } from "node:fs/promises";

const GPU_DISABLE_ARGS = ["--disable-gpu", "--disable-gpu-compositing"];

for (const [label, value] of [
  ["default", undefined],
  ["false", "0"],
  ["true", "1"],
]) {
  test(`ND31 fake Chromium browser launch: ${label}`, async (t) => {
    const root = await mkdtemp(path.join(os.tmpdir(), "nd31-browser-launch-"));
    t.after(() => rm(root, { recursive: true, force: true }));
    const env = process.env;
    for (const [key, next] of Object.entries({
      ZCODE_NATIVE_CHROMIUM_HARDWARE_ACCELERATION_ENABLED: value,
      ZCODE_BROWSER_CHROMIUM_PATH: process.execPath,
    })) {
      const previous = env[key];
      if (next === undefined) delete env[key];
      else env[key] = next;
      t.after(() => {
        if (previous === undefined) delete env[key];
        else env[key] = previous;
      });
    }
    const context = {
      async route(pattern) {
        assert.equal(pattern, "**/*");
      },
      on(event) {
        assert.equal(event, "page");
      },
      async close() {},
    };
    const launch = t.mock.method(chromium, "launchPersistentContext", async (profile, options) => {
      assert.equal(profile, path.join(root, "profile"));
      assert.equal(options.executablePath, process.execPath);
      assert.equal(options.headless, true);
      assert.equal(options.viewport, null);
      assert.equal(options.acceptDownloads, true);
      assert.deepEqual(options.args, [
        ...(value === "0" ? GPU_DISABLE_ARGS : []),
        "--ignore-certificate-errors",
      ]);
      return context;
    });
    const engine = new BrowserEngine({
      profileDir: path.join(root, "profile"),
      downloadDir: path.join(root, "downloads"),
      certMode: "accept-all",
      emit() {},
    });
    t.after(() => engine.shutdown());
    await engine.start();
    assert.equal(engine.context, context);
    assert.equal(engine.generation, 1);
    env.ZCODE_NATIVE_CHROMIUM_HARDWARE_ACCELERATION_ENABLED = value === "0" ? "1" : "0";
    await engine.start();
    assert.equal(launch.mock.callCount(), 1, "偏好变化不能重建正在使用的 Chromium");
    assert.equal(engine.context, context);
    assert.equal(engine.generation, 1);
  });
}

for (const [label, value] of [
  ["default", undefined],
  ["false", "0"],
  ["true", "1"],
]) {
  test(`ND31 fake Chromium cookie import launch: ${label}`, async (t) => {
    const root = await mkdtemp(path.join(os.tmpdir(), "nd31-cookie-launch-"));
    t.after(() => rm(root, { recursive: true, force: true }));
    const profile = path.join(root, "Default");
    await mkdir(path.join(profile, "Network"), { recursive: true });
    await writeFile(path.join(profile, "Network", "Cookies"), "fake-cookie-db");
    const env = process.env;
    for (const [key, next] of Object.entries({
      ZCODE_NATIVE_CHROMIUM_HARDWARE_ACCELERATION_ENABLED: value,
      ZCODE_BROWSER_CHROMIUM_PATH: process.execPath,
      ZCODE_CHROME_PROFILE_DIR: profile,
    })) {
      const previous = env[key];
      if (next === undefined) delete env[key];
      else env[key] = next;
      t.after(() => {
        if (previous === undefined) delete env[key];
        else env[key] = previous;
      });
    }
    let closed = false;
    let temporaryProfile;
    t.mock.method(chromium, "launchPersistentContext", async (directory, options) => {
      temporaryProfile = directory;
      assert.notEqual(directory, profile, "导入不得启动真实 Chrome profile");
      assert.equal(options.executablePath, process.execPath);
      assert.equal(options.headless, true);
      assert.equal(options.viewport, null);
      assert.deepEqual(options.args || [], value === "0" ? GPU_DISABLE_ARGS : []);
      return {
        async cookies() {
          return [];
        },
        async close() {
          closed = true;
        },
      };
    });
    const result = await importChromeCookies({});
    assert.equal(result.error, "chrome_cookie_protection_unsupported");
    assert.equal(closed, true);
    await assert.rejects(stat(temporaryProfile), { code: "ENOENT" });
  });
}

test("shutdown 等待在途 Chromium launch 与 context.close 的同一个屏障", async (t) => {
  const root = await mkdtemp(path.join(os.tmpdir(), "nd31-browser-shutdown-"));
  const previous = process.env.ZCODE_BROWSER_CHROMIUM_PATH;
  process.env.ZCODE_BROWSER_CHROMIUM_PATH = process.execPath;
  const launching = Promise.withResolvers();
  const launched = Promise.withResolvers();
  const closing = Promise.withResolvers();
  const exited = Promise.withResolvers();
  let closes = 0;
  const context = {
    async route() {},
    on() {},
    async close() {
      closes++;
      closing.resolve();
      await exited.promise;
    },
  };
  t.mock.method(chromium, "launchPersistentContext", async () => {
    launching.resolve();
    await launched.promise;
    return context;
  });
  const engine = new BrowserEngine({
    profileDir: path.join(root, "profile"),
    downloadDir: path.join(root, "downloads"),
    emit() {},
  });
  const opening = engine.start().catch((error) => error);
  let firstClosed = false;
  let repeatedClosed = false;
  try {
    await launching.promise;
    const first = engine.shutdown().then(() => {
      firstClosed = true;
    });
    const repeated = engine.shutdown().then(() => {
      repeatedClosed = true;
    });
    await Promise.resolve();
    await Promise.resolve();
    assert.equal(firstClosed, false, "launch 未完成时 shutdown 不能返回");
    assert.equal(repeatedClosed, false, "重复 shutdown 不能越过 launch");
    launched.resolve();
    await closing.promise;
    assert.equal(firstClosed, false, "context.close 未完成时 shutdown 不能返回");
    exited.resolve();
    await Promise.all([first, repeated]);
    assert.equal(closes, 1);
    assert.equal(engine.context, undefined);
    assert.ok((await opening) instanceof Error);
  } finally {
    launched.resolve();
    exited.resolve();
    await opening;
    await engine.shutdown();
    if (previous === undefined) delete process.env.ZCODE_BROWSER_CHROMIUM_PATH;
    else process.env.ZCODE_BROWSER_CHROMIUM_PATH = previous;
    await rm(root, { recursive: true, force: true });
  }
});

test("shutdown 传播 context.close 失败且不重复关闭", async (t) => {
  const root = await mkdtemp(path.join(os.tmpdir(), "nd31-browser-close-failure-"));
  const previous = process.env.ZCODE_BROWSER_CHROMIUM_PATH;
  process.env.ZCODE_BROWSER_CHROMIUM_PATH = process.execPath;
  const failure = new Error("Chromium exit failed");
  let closes = 0;
  t.mock.method(chromium, "launchPersistentContext", async () => ({
    async route() {},
    on() {},
    async close() {
      closes++;
      throw failure;
    },
  }));
  const engine = new BrowserEngine({
    profileDir: path.join(root, "profile"),
    downloadDir: path.join(root, "downloads"),
    emit() {},
  });
  try {
    await engine.start();
    await assert.rejects(engine.shutdown(), (error) => error === failure);
    await assert.rejects(engine.shutdown(), (error) => error === failure);
    assert.equal(closes, 1);
  } finally {
    if (previous === undefined) delete process.env.ZCODE_BROWSER_CHROMIUM_PATH;
    else process.env.ZCODE_BROWSER_CHROMIUM_PATH = previous;
    await rm(root, { recursive: true, force: true });
  }
});

const PAGE = `<!doctype html><html><head><meta charset="utf-8"><title>浏览器测试</title></head><body>
<h1>标题</h1>
<button id="go" onclick="document.getElementById('out').textContent='clicked'">Press</button>
<input id="name" aria-label="名字">
<a id="next" href="/second">second</a>
<button id="alert" onclick="alert('hi')">Alert</button>
<div id="out"></div>
</body></html>`;

async function withFixture(run) {
  const server = createServer((req, res) => {
    res.writeHead(200, { "content-type": "text/html; charset=utf-8" });
    res.end(
      req.url === "/second" ? "<!doctype html><title>Second</title><p>second page</p>" : PAGE,
    );
  });
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  const origin = `http://127.0.0.1:${server.address().port}`;
  const root = await mkdtemp(path.join(os.tmpdir(), "nd28-engine-"));
  const events = [];
  const engine = new BrowserEngine({
    profileDir: path.join(root, "profile"),
    downloadDir: path.join(root, "downloads"),
    certMode: "system",
    emit(event) {
      events.push(event);
      return true;
    },
  });
  try {
    await run({ engine, origin, events });
  } finally {
    await engine.shutdown();
    await new Promise((resolve) => server.close(resolve));
    await rm(root, { recursive: true, force: true });
  }
}

test("真实 Chromium：导航、快照、点击、填表与视口", { timeout: 90_000 }, async () => {
  await withFixture(async ({ engine, origin }) => {
    const opened = await engine.openTab({
      tabId: "t1",
      url: `${origin}/`,
      viewport: { width: 800, height: 600, dpr: 1 },
    });
    assert.equal(opened.url, `${origin}/`);
    assert.equal(opened.title, "浏览器测试");
    assert.equal(opened.canGoBack, false);
    assert.equal(opened.viewportWidth, 800);

    const snapshot = await engine.snapshot("t1", {});
    assert.ok(snapshot.elements.length >= 4);
    const button = snapshot.elements.find(
      (element) => element.tag === "button" && element.name === "Press",
    );
    const input = snapshot.elements.find((element) => element.tag === "input");
    assert.ok(button?.ref && input?.ref);
    assert.ok(button.selector.length > 0 && button.xpath.length > 0);

    await engine.action("t1", { type: "click", ref: button.ref }, 5_000);
    await new Promise((resolve) => setTimeout(resolve, 200));
    assert.equal(
      (await engine.evaluate("t1", "document.getElementById('out').textContent")).value,
      "clicked",
    );

    await engine.action("t1", { type: "fill", ref: input.ref, value: "中文值" }, 5_000);
    assert.equal(
      (await engine.evaluate("t1", "document.getElementById('name').value")).value,
      "中文值",
    );

    const resized = await engine.setViewport("t1", { width: 640, height: 480, dpr: 1 });
    assert.deepEqual(resized, { width: 640, height: 480, dpr: 1 });
    const state = await engine.state("t1");
    assert.equal(state.viewportWidth, 640);

    await engine.navigate("t1", `${origin}/second`);
    assert.equal((await engine.state("t1")).title, "Second");
    await engine.history("t1", "back");
    assert.equal((await engine.state("t1")).title, "浏览器测试");
  });
});

test("真实 Chromium：帧流、截图与导航策略", { timeout: 90_000 }, async () => {
  await withFixture(async ({ engine, origin, events }) => {
    await engine.openTab({
      tabId: "t1",
      url: `${origin}/`,
      viewport: { width: 640, height: 480, dpr: 1 },
    });
    await engine.startFrames("t1", { quality: 60 });
    const frame = await waitFor(() => events.find((event) => event.event === "frame"), 15_000);
    assert.ok(frame.width > 0 && frame.height > 0);
    assert.ok(frame.data.length > 100);
    await engine.stopFrames("t1");

    const shot = await engine.screenshot("t1", {});
    assert.ok(shot.png.startsWith("iVBORw0KGgo"));

    await assert.rejects(
      engine.navigate("t1", "file:///C:/Windows/win.ini"),
      (error) => error.code === "navigation_blocked",
    );
    await assert.rejects(
      engine.navigate("t1", "javascript:alert(1)"),
      (error) => error.code === "navigation_blocked",
    );
  });
});

test("真实 Chromium：dialog 不自动 dismiss，按命令处理", { timeout: 90_000 }, async () => {
  await withFixture(async ({ engine, origin, events }) => {
    await engine.openTab({
      tabId: "t1",
      url: `${origin}/`,
      viewport: { width: 640, height: 480, dpr: 1 },
    });
    const snapshot = await engine.snapshot("t1", {});
    const alertRef = snapshot.elements.find((element) => element.name === "Alert").ref;
    void engine.action("t1", { type: "click", ref: alertRef }, 5_000).catch(() => {});
    const dialogEvent = await waitFor(
      () => events.find((event) => event.event === "dialog"),
      10_000,
    );
    assert.equal(dialogEvent.dialog.type, "alert");
    assert.equal(dialogEvent.dialog.message, "hi");
    assert.equal(dialogOf(engine.tab("t1")).dialog.type, "alert");
    await handleDialogOnTab(engine.tab("t1"), true, "", (event) => engine.emit(event));
    assert.equal(dialogOf(engine.tab("t1")).dialog, null);
    const closed = await waitFor(
      () => events.find((event) => event.event === "dialogClosed"),
      5_000,
    );
    assert.equal(closed.tabId, "t1");
  });
});

async function waitFor(predicate, timeout) {
  const started = Date.now();
  while (Date.now() - started < timeout) {
    const value = predicate();
    if (value) return value;
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
  throw new Error("等待条件超时");
}

test("真实 Chromium：录制生成 WebM 产物", { timeout: 90_000 }, async () => {
  await withFixture(async ({ engine, origin }) => {
    await engine.openTab({
      tabId: "t1",
      url: origin + "/",
      viewport: { width: 320, height: 240, dpr: 1 },
    });
    const root = await import("node:os").then((os) => os.tmpdir());
    const recording = new RecordingRegistry({
      dir: root + "/zcode-recording-test",
      emit: () => {},
    });
    const tab = engine.tab("t1");
    const job = await recording.start(engine, tab, {
      fps: 5,
      jpegQuality: 50,
      maxDurationMs: 2000,
      settleMs: 50,
    });
    let status = job;
    for (let i = 0; i < 40 && status.status === "running"; i += 1) {
      await new Promise((resolve) => setTimeout(resolve, 100));
      status = recording.status(job.id);
    }
    if (status.status !== "completed" || !status.artifact) {
      throw new Error("录制未完成: " + JSON.stringify(status));
    }
    const info = await stat(status.artifact.path);
    if (info.size <= 0) throw new Error("WebM 产物为空");
    await import("node:fs/promises").then((fs) => fs.rm(status.artifact.path, { force: true }));
  });
});
