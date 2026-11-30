// ND01 content probe: renders the B01–B03 fixtures in a real Chromium
// build and records what the engine produced.
//
// It is an engine-level probe, not the product surface and not CEF
// packaging. Screenshots and JSON go to ND01_EVIDENCE_DIR (system temp by
// default); nothing is committed.
import { access, mkdir, readdir, writeFile } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

import { chromium } from "playwright-core";
import { createServer } from "vite";

const root = fileURLToPath(new URL("../..", import.meta.url));
const outDir = process.env.ND01_EVIDENCE_DIR || path.join(os.tmpdir(), "nd01-content-evidence");

// The installed headless shell may be newer than playwright-core expects;
// point at it explicitly instead of downloading another build.
async function findChromium() {
  if (process.env.ND01_CHROMIUM_PATH) return process.env.ND01_CHROMIUM_PATH;
  const base = path.join(os.homedir(), "AppData", "Local", "ms-playwright");
  try {
    const dirs = (await readdir(base))
      .filter((dir) => dir.startsWith("chromium_headless_shell-"))
      .sort()
      .reverse();
    for (const dir of dirs) {
      const exe = path.join(base, dir, "chrome-headless-shell-win64", "chrome-headless-shell.exe");
      try {
        await access(exe);
        return exe;
      } catch {
        // try the next installed build
      }
    }
  } catch {
    // no ms-playwright cache; fall back to playwright's own lookup
  }
  return undefined;
}

function collect(page) {
  const consoleErrors = [];
  const pageErrors = [];
  const failedRequests = [];
  const externalRequests = [];
  page.on("console", (message) => {
    if (message.type() === "error") consoleErrors.push(message.text());
  });
  page.on("pageerror", (error) => pageErrors.push(String(error)));
  page.on("requestfailed", (request) => {
    failedRequests.push(`${request.url()} ${request.failure()?.errorText ?? ""}`.trim());
  });
  page.on("request", (request) => {
    const url = new URL(request.url());
    if (url.protocol.startsWith("http") && !["127.0.0.1", "localhost"].includes(url.hostname)) {
      externalRequests.push(request.url());
    }
  });
  return { consoleErrors, pageErrors, failedRequests, externalRequests };
}

async function main() {
  await mkdir(outDir, { recursive: true });
  const report = {
    status: "blocked",
    chromium: null,
    results: null,
    probeError: null,
    errors: null,
    screenshot: null,
  };

  let server;
  let browser;
  try {
    server = await createServer({
      root,
      logLevel: "error",
      appType: "spa",
      server: { host: "127.0.0.1", port: 0, strictPort: false },
    });
    await server.listen();
    const address = server.httpServer.address();
    if (!address || typeof address === "string") throw new Error("vite server has no port");
    const url = `http://127.0.0.1:${address.port}/scripts/nd01-content/harness/index.html`;

    browser = await chromium.launch({ headless: true, executablePath: await findChromium() });
    report.chromium = browser.version();
    const page = await browser.newPage({ viewport: { width: 1200, height: 900 } });
    const errors = collect(page);
    await page.goto(url, { waitUntil: "load", timeout: 60000 });
    await page.waitForFunction(() => window.__nd01Ready === true, null, { timeout: 90000 });
    report.results = await page.evaluate(() => window.__nd01Results);
    report.probeError = await page.evaluate(() => window.__nd01Error);
    report.errors = errors;
    report.screenshot = path.join(outDir, "content-probe.png");
    await page.screenshot({ path: report.screenshot, fullPage: true });
    report.status = report.probeError ? "partial" : "ok";
  } catch (error) {
    report.status = "blocked";
    report.probeError = String(error);
  } finally {
    if (browser) await browser.close();
    if (server) await server.close();
  }

  const file = path.join(outDir, "content-probe.json");
  await writeFile(file, JSON.stringify(report, null, 2));
  console.log(JSON.stringify({ status: report.status, chromium: report.chromium, file, screenshot: report.screenshot }, null, 2));
  if (report.probeError) console.error(report.probeError);
}

main().catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
