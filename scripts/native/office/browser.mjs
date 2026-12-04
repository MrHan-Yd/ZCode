import { access, readFile, readdir, realpath } from "node:fs/promises";
import { createServer } from "node:http";
import os from "node:os";
import path from "node:path";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";

const require = createRequire(import.meta.url);
const { chromium } = require("playwright-core");
const repo = fileURLToPath(new URL("../../..", import.meta.url));
const assets = path.resolve(
  process.env.ZCODE_OFFICE_ASSETS || path.join(repo, "apps/zcode-native/.deps/office"),
);
const MIME = {
  ".html": "text/html",
  ".js": "text/javascript",
  ".css": "text/css",
  ".wasm": "application/wasm",
  ".woff2": "font/woff2",
};

export async function findChromium() {
  if (process.env.ZCODE_OFFICE_CHROMIUM_PATH) {
    await access(process.env.ZCODE_OFFICE_CHROMIUM_PATH);
    return process.env.ZCODE_OFFICE_CHROMIUM_PATH;
  }
  const defaults =
    process.platform === "win32"
      ? path.join(os.homedir(), "AppData/Local/ms-playwright")
      : process.platform === "darwin"
        ? path.join(os.homedir(), "Library/Caches/ms-playwright")
        : path.join(os.homedir(), ".cache/ms-playwright");
  const cache = process.env.PLAYWRIGHT_BROWSERS_PATH || defaults;
  for (const folder of (await readdir(cache).catch(() => [])).sort().reverse()) {
    if (!folder.startsWith("chromium")) continue;
    const suffixes =
      process.platform === "win32"
        ? ["chrome-headless-shell-win64/chrome-headless-shell.exe", "chrome-win64/chrome.exe"]
        : process.platform === "darwin"
          ? [
              "chrome-headless-shell-mac-arm64/chrome-headless-shell",
              "chrome-headless-shell-mac-x64/chrome-headless-shell",
              "chrome-mac/Chromium.app/Contents/MacOS/Chromium",
            ]
          : ["chrome-headless-shell-linux64/chrome-headless-shell", "chrome-linux/chrome"];
    for (const suffix of suffixes) {
      const executable = path.join(cache, folder, suffix);
      try {
        await access(executable);
        return executable;
      } catch {
        /* 继续已安装版本。 */
      }
    }
  }
  const executable = chromium.executablePath();
  await access(executable);
  return executable;
}

async function serveAssets() {
  const root = await realpath(assets);
  const server = createServer((request, response) => {
    void (async () => {
      if (request.method !== "GET") {
        response.writeHead(405).end();
        return;
      }
      const url = new URL(request.url, "http://127.0.0.1");
      const relative = decodeURIComponent(url.pathname === "/" ? "/index.html" : url.pathname);
      const file = await realpath(path.join(root, relative));
      if (
        file !== path.join(root, "index.html") &&
        !file.startsWith(root + path.sep + "assets" + path.sep)
      ) {
        response.writeHead(403).end();
        return;
      }
      const bytes = await readFile(file);
      response
        .writeHead(200, {
          "Content-Type": MIME[path.extname(file)] || "application/octet-stream",
          "Cache-Control": "no-store",
          "Content-Security-Policy":
            "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src data: blob:; font-src 'self' data: blob:; connect-src 'self'; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'",
        })
        .end(bytes);
    })().catch(() => response.writeHead(404).end());
  });
  await new Promise((resolve, reject) => {
    server.once("error", reject);
    server.listen(0, "127.0.0.1", resolve);
  });
  const address = server.address();
  return { server, origin: `http://127.0.0.1:${address.port}` };
}

export class OfficeBrowser {
  #browser;
  #server;
  #origin;
  #opening;
  #generation = 0;
  #closing;

  async #ready() {
    if (this.#closing) throw new Error("Office 内容引擎正在关闭");
    if (this.#browser) return;
    if (!this.#opening) {
      const generation = this.#generation;
      this.#opening = (async () => {
        let browser, server;
        try {
          const resources = await serveAssets();
          server = resources.server;
          // ND31 只在启动时消费内容 Chromium 偏好；不改变已用文档，也不禁用软件渲染。
          browser = await chromium.launch({
            headless: true,
            executablePath: await findChromium(),
            args:
              process.env.ZCODE_NATIVE_CHROMIUM_HARDWARE_ACCELERATION_ENABLED === "0"
                ? ["--disable-gpu", "--disable-gpu-compositing"]
                : [],
          });
          // close 必须撤销初始化代际；迟到资源不能重新发布到 owner。
          if (generation !== this.#generation) throw new Error("Office 内容引擎启动已取消");
          this.#server = server;
          this.#origin = resources.origin;
          this.#browser = browser;
        } catch (error) {
          if (browser) await browser.close();
          if (server) await new Promise((resolve) => server.close(resolve));
          throw new Error("Office 内容引擎未安装或启动已取消", { cause: error });
        }
      })();
    }
    const opening = this.#opening;
    try {
      await opening;
    } finally {
      if (this.#opening === opening) this.#opening = undefined;
    }
  }

  async openWord(data, kind, sourcePath, signal) {
    if (signal?.aborted) throw new Error("Office 请求已取消");
    await this.#ready();
    if (signal?.aborted) throw new Error("Office 请求已取消");
    const context = await this.#browser.newContext({
      viewport: { width: 1600, height: 1200 },
      deviceScaleFactor: 1,
      acceptDownloads: false,
      serviceWorkers: "block",
    });
    if (signal?.aborted) {
      await context.close();
      throw new Error("Office 请求已取消");
    }
    const onAbort = () => {
      void context.close();
    };
    signal?.addEventListener("abort", onAbort, { once: true });
    try {
      const page = await context.newPage();
      const blocked = [];
      await context.route("**/*", async (route) => {
        const request = route.request();
        const url = new URL(request.url());
        const local =
          url.origin === this.#origin &&
          (url.pathname === "/" ||
            url.pathname === "/index.html" ||
            url.pathname.startsWith("/assets/"));
        if (
          !local ||
          (request.isNavigationRequest() && url.pathname !== "/" && url.pathname !== "/index.html")
        ) {
          blocked.push(url.protocol);
          await route.abort();
          return;
        }
        await route.continue();
      });
      await context.routeWebSocket("**/*", (socket) => socket.close());
      page.on("popup", (popup) => void popup.close());
      page.on("download", (download) => void download.cancel());
      await page.goto(this.#origin, { waitUntil: "load", timeout: 60_000 });
      await page.waitForFunction(() => Boolean(window.__office), null, { timeout: 60_000 });
      const model = await page.evaluate(
        ({ base64, type, name }) => window.__office.openWord(base64, type, name),
        { base64: Buffer.from(data).toString("base64"), type: kind, name: sourcePath },
      );
      let renderTail = Promise.resolve();
      const renderPage = async (index, renderSignal) => {
        if (renderSignal?.aborted) throw new Error("Office 请求已取消");
        const abortRender = () => {
          void context.close();
        };
        renderSignal?.addEventListener("abort", abortRender, { once: true });
        try {
          const dimensions = await page.evaluate((i) => {
            const element = window.__office.getPageElement(i);
            for (const previous of document.querySelectorAll("[data-office-capture]"))
              previous.removeAttribute("data-office-capture");
            element.setAttribute("data-office-capture", String(i));
            const rect = element.getBoundingClientRect();
            return { width: Math.ceil(rect.width), height: Math.ceil(rect.height) };
          }, index);
          if (
            dimensions.width <= 0 ||
            dimensions.height <= 0 ||
            dimensions.width > 8192 ||
            dimensions.height > 8192 ||
            dimensions.width * dimensions.height > 24_000_000
          ) {
            throw new Error("Word 页面位图超过上限");
          }
          const png = await page
            .locator(`[data-office-capture="${index}"]`)
            .screenshot({ type: "png", timeout: 60_000 });
          if (renderSignal?.aborted) throw new Error("Office 请求已取消");
          return { index, ...dimensions, png: png.toString("base64") };
        } finally {
          renderSignal?.removeEventListener("abort", abortRender);
        }
      };
      return {
        model,
        blocked,
        renderPage(index, renderSignal) {
          // 同文档截图会滚动共享 page，完整的测量和截页必须串行。
          const result = renderTail.then(() => renderPage(index, renderSignal));
          renderTail = result.catch(() => {});
          return result;
        },
        async close() {
          await context.close();
        },
      };
    } catch (error) {
      await context.close();
      throw error;
    } finally {
      signal?.removeEventListener("abort", onAbort);
    }
  }

  async openPptx(data, sourcePath, signal) {
    if (signal?.aborted) throw new Error("Office 请求已取消");
    await this.#ready();
    if (signal?.aborted) throw new Error("Office 请求已取消");
    const context = await this.#browser.newContext({
      viewport: { width: 1600, height: 1200 },
      deviceScaleFactor: 1,
      acceptDownloads: false,
      serviceWorkers: "block",
    });
    if (signal?.aborted) {
      await context.close();
      throw new Error("Office 请求已取消");
    }
    const onAbort = () => {
      void context.close();
    };
    signal?.addEventListener("abort", onAbort, { once: true });
    try {
      const page = await context.newPage();
      const blocked = [];
      await context.route("**/*", async (route) => {
        const request = route.request();
        const url = new URL(request.url());
        const local =
          url.origin === this.#origin &&
          (url.pathname === "/" ||
            url.pathname === "/index.html" ||
            url.pathname.startsWith("/assets/"));
        if (
          !local ||
          (request.isNavigationRequest() && url.pathname !== "/" && url.pathname !== "/index.html")
        ) {
          blocked.push(url.protocol);
          await route.abort();
          return;
        }
        await route.continue();
      });
      await context.routeWebSocket("**/*", (socket) => socket.close());
      page.on("popup", (popup) => void popup.close());
      page.on("download", (download) => void download.cancel());
      await page.goto(this.#origin, { waitUntil: "load", timeout: 60_000 });
      await page.waitForFunction(() => Boolean(window.__office), null, { timeout: 60_000 });
      const model = await page.evaluate(
        ({ base64, name }) => window.__office.openPptx(base64, name),
        { base64: Buffer.from(data).toString("base64"), name: sourcePath },
      );
      const renderPageOnce = async (index, scale, measure, renderSignal) => {
        if (renderSignal?.aborted) throw new Error("Office 请求已取消");
        const abortRender = () => {
          void context.close();
        };
        renderSignal?.addEventListener("abort", abortRender, { once: true });
        try {
          const result = await page.evaluate(
            ({ pageIndex, pageScale, shouldMeasure }) =>
              window.__office.renderPptxPage(pageIndex, pageScale, shouldMeasure),
            { pageIndex: index, pageScale: scale, shouldMeasure: measure },
          );
          if (
            !result ||
            !Number.isInteger(result.width) ||
            !Number.isInteger(result.height) ||
            result.width <= 0 ||
            result.height <= 0 ||
            result.width > 8192 ||
            result.height > 8192 ||
            result.width * result.height > 24_000_000
          ) {
            throw new Error("PPTX 页面位图超过上限");
          }
          const png = await page
            .locator('[data-office-pptx-capture="1"]')
            .screenshot({ type: "png", timeout: 60_000 });
          if (renderSignal?.aborted) throw new Error("Office 请求已取消");
          return { ...result, png: png.toString("base64") };
        } finally {
          renderSignal?.removeEventListener("abort", abortRender);
          await page.evaluate(() => window.__office.clearPptxRenderSurface()).catch(() => {});
        }
      };
      const exportPdfOnce = async (exportSignal) => {
        if (exportSignal?.aborted) throw new Error("Office 请求已取消");
        const abortExport = () => {
          void context.close();
        };
        exportSignal?.addEventListener("abort", abortExport, { once: true });
        try {
          await page.evaluate(() => window.__office.exportPptxPdf());
          if (exportSignal?.aborted) throw new Error("Office 请求已取消");
          const pdf = await page.pdf({
            printBackground: true,
            preferCSSPageSize: true,
            margin: { top: "0", bottom: "0", left: "0", right: "0" },
          });
          if (exportSignal?.aborted) throw new Error("Office 请求已取消");
          return pdf;
        } finally {
          exportSignal?.removeEventListener("abort", abortExport);
          await page.evaluate(() => window.__office.clearPptxPdfExport()).catch(() => {});
        }
      };
      let renderTail = Promise.resolve();
      const serialize = (run) => {
        // 同一文档的截图与 PDF 导出共享 page，必须串行。
        const result = renderTail.then(run);
        renderTail = result.catch(() => {});
        return result;
      };
      return {
        model,
        blocked,
        renderPage(index, scale, measure, renderSignal) {
          return serialize(() => renderPageOnce(index, scale, measure, renderSignal));
        },
        exportPdf(exportSignal) {
          return serialize(() => exportPdfOnce(exportSignal));
        },
        async close() {
          await context.close();
        },
      };
    } catch (error) {
      await context.close();
      throw error;
    } finally {
      signal?.removeEventListener("abort", onAbort);
    }
  }

  async close() {
    if (this.#closing) return this.#closing;
    this.#generation += 1;
    const opening = this.#opening;
    this.#closing = (async () => {
      await opening?.catch(() => {});
      const browser = this.#browser,
        server = this.#server;
      this.#browser = undefined;
      this.#server = undefined;
      if (browser) await browser.close();
      if (server) await new Promise((resolve) => server.close(resolve));
    })();
    try {
      await this.#closing;
    } finally {
      this.#closing = undefined;
    }
  }
}
