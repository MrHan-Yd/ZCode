import assert from "node:assert/strict";
import { createServer } from "node:http";
import { mkdtemp, rm } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import test from "node:test";

import { BrowserEngine } from "./engine.mjs";
import { RecordingRegistry } from "./recordings.mjs";
import { dialogOf, handleDialogOnTab } from "./capabilities.mjs";
import { stat } from "node:fs/promises";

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
    res.end(req.url === "/second" ? "<!doctype html><title>Second</title><p>second page</p>" : PAGE);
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
    const opened = await engine.openTab({ tabId: "t1", url: `${origin}/`, viewport: { width: 800, height: 600, dpr: 1 } });
    assert.equal(opened.url, `${origin}/`);
    assert.equal(opened.title, "浏览器测试");
    assert.equal(opened.canGoBack, false);
    assert.equal(opened.viewportWidth, 800);

    const snapshot = await engine.snapshot("t1", {});
    assert.ok(snapshot.elements.length >= 4);
    const button = snapshot.elements.find((element) => element.tag === "button" && element.name === "Press");
    const input = snapshot.elements.find((element) => element.tag === "input");
    assert.ok(button?.ref && input?.ref);
    assert.ok(button.selector.length > 0 && button.xpath.length > 0);

    await engine.action("t1", { type: "click", ref: button.ref }, 5_000);
    await new Promise((resolve) => setTimeout(resolve, 200));
    assert.equal((await engine.evaluate("t1", "document.getElementById('out').textContent")).value, "clicked");

    await engine.action("t1", { type: "fill", ref: input.ref, value: "中文值" }, 5_000);
    assert.equal((await engine.evaluate("t1", "document.getElementById('name').value")).value, "中文值");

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
    await engine.openTab({ tabId: "t1", url: `${origin}/`, viewport: { width: 640, height: 480, dpr: 1 } });
    await engine.startFrames("t1", { quality: 60 });
    const frame = await waitFor(() => events.find((event) => event.event === "frame"), 15_000);
    assert.ok(frame.width > 0 && frame.height > 0);
    assert.ok(frame.data.length > 100);
    await engine.stopFrames("t1");

    const shot = await engine.screenshot("t1", {});
    assert.ok(shot.png.startsWith("iVBORw0KGgo"));

    await assert.rejects(engine.navigate("t1", "file:///C:/Windows/win.ini"), (error) => error.code === "navigation_blocked");
    await assert.rejects(engine.navigate("t1", "javascript:alert(1)"), (error) => error.code === "navigation_blocked");
  });
});

test("真实 Chromium：dialog 不自动 dismiss，按命令处理", { timeout: 90_000 }, async () => {
  await withFixture(async ({ engine, origin, events }) => {
    await engine.openTab({ tabId: "t1", url: `${origin}/`, viewport: { width: 640, height: 480, dpr: 1 } });
    const snapshot = await engine.snapshot("t1", {});
    const alertRef = snapshot.elements.find((element) => element.name === "Alert").ref;
    void engine.action("t1", { type: "click", ref: alertRef }, 5_000).catch(() => {});
    const dialogEvent = await waitFor(() => events.find((event) => event.event === "dialog"), 10_000);
    assert.equal(dialogEvent.dialog.type, "alert");
    assert.equal(dialogEvent.dialog.message, "hi");
    assert.equal(dialogOf(engine.tab("t1")).dialog.type, "alert");
    await handleDialogOnTab(engine.tab("t1"), true, "", (event) => engine.emit(event));
    assert.equal(dialogOf(engine.tab("t1")).dialog, null);
    const closed = await waitFor(() => events.find((event) => event.event === "dialogClosed"), 5_000);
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
    await engine.openTab({ tabId: "t1", url: origin + "/", viewport: { width: 320, height: 240, dpr: 1 } });
    const root = await import("node:os").then((os) => os.tmpdir());
    const recording = new RecordingRegistry({ dir: root + "/zcode-recording-test", emit: () => {} });
    const tab = engine.tab("t1");
    const job = await recording.start(engine, tab, { fps: 5, jpegQuality: 50, maxDurationMs: 2000, settleMs: 50 });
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
