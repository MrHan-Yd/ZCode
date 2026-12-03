import assert from "node:assert/strict";
import { after, before, test } from "node:test";
import { access, mkdtemp, readFile, rm } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { build } from "vite";
import { chromium, type Browser, type Page } from "playwright-core";
import { pptxFixture } from "./presentation-fixtures.js";

let temporary = "";
let browser: Browser;
let page: Page;
let ready = false;

const harness = fileURLToPath(new URL("..", import.meta.url));

before(async () => {
  temporary = await mkdtemp(path.join(os.tmpdir(), "nd27-pptx-dom-"));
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
      await route.fulfill({ status: 404, body: "" });
    }
  });
  page = await context.newPage();
  await page.goto("http://127.0.0.1/", { waitUntil: "load" });
  await page.waitForFunction(() => Boolean((window as unknown as { __office?: unknown }).__office));
  ready = true;
});

after(async () => {
  try {
    await browser?.close();
  } finally {
    if (temporary) await rm(temporary, { recursive: true, force: true });
  }
});

test("PPTX 内容上下文返回元素/字符/链接并导出 PDF", async (t) => {
  assert.ok(ready, "PPTX 内容上下文未初始化");
  const fixture = pptxFixture();
  const base64 = Buffer.from(fixture).toString("base64");
  const model = await page.evaluate(
    ({ data }) => {
      const office = (window as unknown as { __office: { openPptx: (value: string, name: string) => unknown } }).__office;
      return office.openPptx(data, "deck.pptx");
    },
    { data: base64 },
  );
  const typed = model as {
    kind: string;
    width: number;
    height: number;
    pages: Array<{ index: number; elements: Array<{ nodeId: string; nodeType: string }> }>;
  };
  assert.equal(typed.kind, "pptx");
  assert.equal(typed.pages.length, 2);
  assert.ok(Math.abs(typed.width - 960) < 1);
  assert.ok(Math.abs(typed.height - 720) < 1);
  assert.ok(typed.pages[1]!.elements.some((element) => element.nodeType === "table"));
  assert.ok(typed.pages[1]!.elements.some((element) => element.nodeType === "table-cell"));

  const first = await page.evaluate(() =>
    (window as unknown as {
      __office: { renderPptxPage: (index: number, scale: number, measure: boolean) => unknown };
    }).__office.renderPptxPage(0, 1, true),
  );
  const firstRender = first as {
    width: number;
    height: number;
    chars: Array<{ rune: number }>;
    links: Array<{ href?: string; targetSlide?: number }>;
  };
  assert.equal(firstRender.width, 960);
  assert.equal(firstRender.height, 720);
  assert.ok(firstRender.chars.length > 0);
  assert.ok(firstRender.chars.some((character) => character.rune === "ND27".codePointAt(0)));
  assert.ok(firstRender.links.some((link) => link.href === "https://example.com/nd27"));
  assert.ok(await page.locator('[data-office-pptx-capture="1"]').isVisible());

  const second = await page.evaluate(() =>
    (window as unknown as {
      __office: { renderPptxPage: (index: number, scale: number, measure: boolean) => unknown };
    }).__office.renderPptxPage(1, 0.25, false),
  );
  const secondRender = second as { width: number; height: number; chars: unknown[] };
  assert.equal(secondRender.width, 240);
  assert.equal(secondRender.height, 180);
  assert.equal(secondRender.chars.length, 0);

  await page.evaluate(() =>
    (window as unknown as { __office: { exportPptxPdf: () => unknown } }).__office.exportPptxPdf(),
  );
  const pdf = await page.pdf({
    printBackground: true,
    preferCSSPageSize: true,
    margin: { top: "0", bottom: "0", left: "0", right: "0" },
  });
  assert.ok(pdf.length > 1000);
  assert.equal(pdf.subarray(0, 5).toString(), "%PDF-");
  await page.evaluate(() =>
    (window as unknown as { __office: { clearPptxPdfExport: () => void } }).__office.clearPptxPdfExport(),
  );

  await page.evaluate(() =>
    (window as unknown as { __office: { clearPptxRenderSurface: () => void } }).__office.clearPptxRenderSurface(),
  );
  await page.evaluate(() => (window as unknown as { __office: { close: () => unknown } }).__office.close());
  t.diagnostic(`PPTX chars=${firstRender.chars.length} links=${firstRender.links.length} pdf=${pdf.length}`);
});
