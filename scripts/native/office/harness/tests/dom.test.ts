import assert from "node:assert/strict";
import { after, before, test } from "node:test";
import { access, mkdtemp, readFile, rm } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { build } from "vite";
import { chromium, type Browser, type Page } from "playwright-core";
import { docxFixture, legacyDocFixture } from "./fixtures.js";

let temporary = "";
let browser: Browser;
let page: Page;
const blocked: string[] = [];
const harness = fileURLToPath(new URL("..", import.meta.url));

before(async () => {
  temporary = await mkdtemp(path.join(os.tmpdir(), "nd26-word-dom-"));
  await build({
    root: harness,
    configFile: false,
    logLevel: "silent",
    build: { outDir: temporary, emptyOutDir: true, target: "es2022" },
  });
  let executablePath = process.env.ZCODE_OFFICE_CHROMIUM_PATH ?? chromium.executablePath();
  for (const candidate of [
    executablePath,
    "C:/Program Files/Google/Chrome/Application/chrome.exe",
    "C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe",
  ]) {
    try {
      await access(candidate);
      executablePath = candidate;
      break;
    } catch {
      /* 只使用本地 Chromium。 */
    }
  }
  browser = await chromium.launch({ headless: true, executablePath });
  const context = await browser.newContext({ serviceWorkers: "block" });
  await context.route("**/*", async (route) => {
    const url = new URL(route.request().url());
    if (
      url.origin !== "http://127.0.0.1" ||
      (url.pathname !== "/" && !url.pathname.startsWith("/assets/"))
    ) {
      blocked.push(url.protocol);
      await route.abort();
      return;
    }
    const file = path.join(temporary, url.pathname === "/" ? "index.html" : url.pathname.slice(1));
    const types: Record<string, string> = {
      ".html": "text/html",
      ".js": "text/javascript",
      ".css": "text/css",
      ".wasm": "application/wasm",
    };
    try {
      await route.fulfill({ body: await readFile(file), contentType: types[path.extname(file)] });
    } catch {
      await route.abort();
    }
  });
  page = await context.newPage();
  await page.goto("http://127.0.0.1");
  await page.waitForFunction(() => Boolean(window.__office));
});

after(async () => {
  try {
    await browser?.close();
  } finally {
    if (temporary) await rm(temporary, { recursive: true, force: true });
  }
});

test(
  "legacy complete Viewer resolves opening, mounts every surface and closes idempotently",
  { timeout: 20_000 },
  async () => {
    const model = await page.evaluate(
      (base64) => window.__office.openWord(base64, "doc", "legacy.doc"),
      Buffer.from(legacyDocFixture()).toString("base64"),
    );
    assert.equal(model.pages.length, 2);
    const state = await page.evaluate(() => ({
      surfaces: document.querySelectorAll('[data-docx-page-surface="true"]').length,
      wrappers: document.querySelectorAll('[data-docx-page-wrapper="true"][data-docx-page-index]')
        .length,
      loading: Boolean(document.querySelector('[data-docx-initial-layout-overlay="true"]')),
      last: window.__office.getPageElement(1).textContent,
    }));
    assert.deepEqual(
      { surfaces: state.surfaces, wrappers: state.wrappers, loading: state.loading },
      { surfaces: 2, wrappers: 2, loading: false },
    );
    assert.ok(state.last?.includes("分页后"));
    await page.evaluate(async () => {
      await window.__office.close();
      await window.__office.close();
    });
    assert.equal(await page.locator("main").count(), 0);
  },
);

test(
  "real Range geometry preserves trailing tabs, blank paragraphs, repeated linebreaks and emoji",
  { timeout: 20_000 },
  async () => {
    const body =
      '<w:p><w:r><w:t>中文😀</w:t><w:tab/></w:r></w:p><w:p/><w:p><w:r><w:t>前</w:t><w:br/><w:br/><w:t>后</w:t></w:r></w:p><w:sectPr><w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="720" w:right="720" w:bottom="720" w:left="720"/></w:sectPr>';
    const model = await page.evaluate(
      (base64) => window.__office.openWord(base64, "docx", "range.docx"),
      Buffer.from(docxFixture({ body })).toString("base64"),
    );
    const chars = model.pages[0]!.chars;
    assert.equal(
      chars.map((character) => String.fromCodePoint(character.rune)).join(""),
      "中文😀\t\n\n前\n\n后\n",
    );
    const rect = await page.evaluate(() => {
      const surface = window.__office.getPageElement(0);
      const walker = document.createTreeWalker(surface, NodeFilter.SHOW_TEXT);
      let node: Node | null = walker.nextNode();
      while (node && node.textContent !== "中文😀") node = walker.nextNode();
      if (!node) throw new Error("Missing Unicode text node");
      const range = document.createRange();
      range.setStart(node, 2);
      range.setEnd(node, 4);
      const box = range.getBoundingClientRect(),
        origin = surface.getBoundingClientRect();
      return {
        left: box.left - origin.left,
        top: box.top - origin.top,
        right: box.right - origin.left,
        bottom: box.bottom - origin.top,
      };
    });
    const emoji = chars.find((character) => character.rune === 0x1f600)!;
    assert.deepEqual(
      { left: emoji.left, top: emoji.top, right: emoji.right, bottom: emoji.bottom },
      rect,
    );
  },
);

test(
  "close and overlapping opens discard stale results and release every old document root",
  { timeout: 20_000 },
  async () => {
    const base64 = Buffer.from(docxFixture()).toString("base64");
    const state = await page.evaluate(async (data) => {
      const old = window.__office.openWord(data, "docx", "old.docx");
      const oldOutcome = old.then(
        () => "accepted",
        (error: Error) => error.name,
      );
      const latest = await window.__office.openWord(data, "docx", "latest.docx");
      const count = document.querySelectorAll("main").length;
      await window.__office.close();
      const cancelled = window.__office.openWord(data, "doc", "cancel.doc");
      const outcome = cancelled.then(
        () => "accepted",
        (error: Error) => error.name,
      );
      await window.__office.close();
      return {
        old: await oldOutcome,
        kind: latest.kind,
        count,
        cancelled: await outcome,
        remaining: document.querySelectorAll("main").length,
      };
    }, base64);
    assert.deepEqual(state, {
      old: "AbortError",
      kind: "docx",
      count: 1,
      cancelled: "AbortError",
      remaining: 0,
    });
    assert.deepEqual(blocked, []);
  },
);
