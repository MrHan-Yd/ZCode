// BrowserEngine：每窗口一个持久 Chromium；tab 是 page 租约，帧流只服务可见 tab。
import { mkdir } from "node:fs/promises";
import { chromium } from "playwright-core";

import { findBrowserChromium } from "./chromium.mjs";
import { performAction, evaluateExpression, waitFor, ActionError } from "./actions.mjs";
import { captureSnapshot, elementAt } from "./snapshot.mjs";
import { FrameStream } from "./frames.mjs";
import { BrowserInput } from "./input.mjs";
import { registerDownload } from "./downloads.mjs";
import { PopupRegistry } from "./popups.mjs";
import { MAX_TABS } from "./protocol.mjs";

const NAVIGATION_TIMEOUT = 30_000;

function allowedURL(value) {
  try {
    const url = new URL(value);
    return url.protocol === "http:" || url.protocol === "https:" || url.protocol === "about:";
  } catch {
    return false;
  }
}

export class BrowserEngine {
  #context;
  #opening;
  #closing = false;
  #tabs = new Map();
  #timers = new Map();
  #emit;
  #profileDir;
  #downloadDir;
  #certMode;
  #generation = 0;
  #popups;
  constructor(options) {
    this.#emit = options.emit;
    this.#profileDir = options.profileDir;
    this.#downloadDir = options.downloadDir;
    this.#certMode = options.certMode || "system";
    this.#popups = new PopupRegistry({
      emit: this.#emit,
      tabForPage: (page) => [...this.#tabs.values()].find((tab) => tab.page === page),
    });
  }

  get generation() {
    return this.#generation;
  }

  async start() {
    if (this.#closing) throw new ActionError("backend_unavailable", "浏览器内容引擎正在关闭", "none");
    if (this.#context) return;
    if (!this.#opening) {
      this.#opening = (async () => {
        await mkdir(this.#profileDir, { recursive: true });
        await mkdir(this.#downloadDir, { recursive: true });
        const executablePath = await findBrowserChromium();
        const args = [];
        if (this.#certMode === "accept-all") args.push("--ignore-certificate-errors");
        const context = await chromium.launchPersistentContext(this.#profileDir, {
          headless: true,
          executablePath,
          viewport: null,
          acceptDownloads: true,
          args,
        });
        if (this.#closing) {
          await context.close();
          throw new ActionError("cancelled", "浏览器内容引擎启动已取消", "none");
        }
        await this.#installPolicy(context);
        context.on("page", (page) => this.#popups.onPage(page));
        this.#context = context;
        this.#generation += 1;
      })();
    }
    try {
      await this.#opening;
    } catch (error) {
      throw new ActionError("backend_unavailable", `浏览器内容引擎未安装或启动失败：${error.message}`, "none");
    } finally {
      this.#opening = undefined;
    }
  }

  async #installPolicy(context) {
    await context.route("**/*", async (route) => {
      const request = route.request();
      if (!request.isNavigationRequest()) return route.continue();
      let mainFrame = true;
      try {
        const frame = request.frame();
        mainFrame = !frame || frame === frame.page().mainFrame();
      } catch {
        mainFrame = true;
      }
      if (!mainFrame) return route.continue();
      if (!allowedURL(request.url())) return route.abort("blockedbyclient");
      return route.continue();
    });
  }

  async #ensure() {
    await this.start();
    if (!this.#context) throw new ActionError("backend_unavailable", "浏览器内容引擎不可用", "none");
  }

  tab(tabId) {
    const tab = this.#tabs.get(tabId);
    if (!tab) throw new ActionError("ref_not_found", `浏览器标签 ${tabId} 不存在`, "none");
    return tab;
  }

  async openTab({ tabId, url, viewport }) {
    await this.#ensure();
    if (this.#tabs.size >= MAX_TABS) throw new ActionError("execution_error", "浏览器标签数量超过上限", "none");
    if (this.#tabs.has(tabId)) throw new ActionError("execution_error", `浏览器标签 ${tabId} 已存在`, "none");
    const page = await this.#context.newPage();
    await this.#adopt(tabId, page, viewport, null);
    if (url && url !== "about:blank") await this.navigate(tabId, url);
    return this.state(tabId);
  }

  async #adopt(tabId, page, viewport, openerTabId) {
    const session = await this.#context.newCDPSession(page);
    const tab = {
      id: tabId,
      page,
      session,
      input: new BrowserInput(session),
      refs: new Map(),
      frames: null,
      dialog: null,
      downloads: new Map(),
      viewport: { width: 1280, height: 720, dpr: 1 },
      openerTabId,
    };
    this.#tabs.set(tabId, tab);
    this.#attach(tab);
    await this.setViewport(tabId, viewport || tab.viewport);
    return tab;
  }

  #attach(tab) {
    const page = tab.page;
    page.on("dialog", (dialog) => {
      tab.dialog = dialog;
      this.#emit({
        event: "dialog",
        tabId: tab.id,
        dialog: { type: dialog.type(), message: dialog.message(), defaultPrompt: dialog.defaultValue() || undefined },
      });
    });
    page.on("download", (download) =>
      registerDownload({ tab, download, dir: this.#downloadDir, emit: this.#emit }),
    );
    page.on("crash", () => this.#emit({ event: "crashed", tabId: tab.id }));
    page.on("close", () => {
      if (this.#tabs.get(tab.id) === tab) {
        this.#tabs.delete(tab.id);
        this.#clearTimer(tab.id);
        this.#emit({ event: "closed", tabId: tab.id });
      }
    });
    page.on("framenavigated", (frame) => {
      if (frame !== page.mainFrame()) return;
      tab.refs.clear();
      this.#scheduleState(tab);
    });
    page.on("domcontentloaded", () => this.#scheduleState(tab));
    page.on("load", () => {
      this.#scheduleState(tab);
      void this.#emitFavicon(tab);
    });
  }

  #clearTimer(tabId) {
    const timer = this.#timers.get(tabId);
    if (timer) clearTimeout(timer);
    this.#timers.delete(tabId);
  }

  #scheduleState(tab) {
    this.#clearTimer(tab.id);
    this.#timers.set(
      tab.id,
      setTimeout(() => {
        this.#timers.delete(tab.id);
        void this.state(tab.id)
          .then((state) => this.#emit({ event: "state", tabId: tab.id, state }))
          .catch(() => {});
      }, 60),
    );
  }

  async #emitFavicon(tab) {
    const href = await tab.page
      .evaluate(() => document.querySelector('link[rel~="icon"]')?.href || "")
      .catch(() => "");
    if (href) this.#emit({ event: "favicon", tabId: tab.id, url: href });
  }

  async adoptPopup(popupId, tabId) {
    const popup = this.#popups.adopt(popupId);
    await this.#adopt(tabId, popup.page, null, popup.openerTabId);
    return this.state(tabId);
  }

  async closePopup(popupId) {
    await this.#popups.close(popupId);
  }

  async closeTab(tabId) {
    const tab = this.#tabs.get(tabId);
    if (!tab) return;
    this.#tabs.delete(tabId);
    this.#clearTimer(tabId);
    if (tab.frames) await tab.frames.stop().catch(() => {});
    if (tab.dialog) await tab.dialog.dismiss().catch(() => {});
    await tab.page.close().catch(() => {});
  }

  async navigate(tabId, url) {
    const tab = this.tab(tabId);
    if (!allowedURL(url)) throw new ActionError("navigation_blocked", `不允许导航到 ${url}`, "none");
    await tab.page.goto(url, { waitUntil: "domcontentloaded", timeout: NAVIGATION_TIMEOUT }).catch((error) => {
      if (!/net::ERR_ABORTED|frame was detached|Target closed/i.test(error.message)) throw error;
    });
    return this.state(tabId);
  }

  async history(tabId, action) {
    const tab = this.tab(tabId);
    const options = { waitUntil: "domcontentloaded", timeout: NAVIGATION_TIMEOUT };
    if (action === "back") await tab.page.goBack(options).catch(() => {});
    else if (action === "forward") await tab.page.goForward(options).catch(() => {});
    else await tab.page.reload(options).catch(() => {});
    return this.state(tabId);
  }

  async state(tabId) {
    const tab = this.tab(tabId);
    let canGoBack = false;
    let canGoForward = false;
    try {
      const history = await tab.session.send("Page.getNavigationHistory");
      canGoBack = history.currentIndex > 0;
      canGoForward = history.currentIndex < history.entries.length - 1;
      // 新建 tab 的 about:blank 不是用户可回退的历史，避免首屏就显示可后退。
      if (canGoBack && history.currentIndex === 1 && history.entries[0]?.url === "about:blank") canGoBack = false;
    } catch {
      /* 导航中历史不可读：保留 false。 */
    }
    const scroll = await tab.page
      .evaluate(() => ({ x: window.scrollX, y: window.scrollY, width: window.innerWidth, height: window.innerHeight }))
      .catch(() => ({ x: 0, y: 0, width: tab.viewport.width, height: tab.viewport.height }));
    return {
      url: tab.page.url(),
      title: await tab.page.title().catch(() => ""),
      canGoBack,
      canGoForward,
      scrollX: scroll.x,
      scrollY: scroll.y,
      viewportWidth: scroll.width,
      viewportHeight: scroll.height,
    };
  }

  async setViewport(tabId, viewport) {
    const tab = this.tab(tabId);
    const width = Math.max(320, Math.min(3840, Math.round(viewport.width || 1280)));
    const height = Math.max(320, Math.min(2160, Math.round(viewport.height || 720)));
    const dpr = Math.max(1, Math.min(2, viewport.dpr || 1));
    tab.viewport = { width, height, dpr };
    await tab.session.send("Emulation.setDeviceMetricsOverride", {
      width,
      height,
      deviceScaleFactor: dpr,
      mobile: false,
      screenWidth: width,
      screenHeight: height,
      dontSetVisibleSize: true,
    });
    if (tab.frames) {
      await tab.frames.stop().catch(() => {});
      tab.frames = null;
      await this.startFrames(tabId);
    }
    return { width, height, dpr };
  }

  async input(tabId, events) {
    await this.tab(tabId).input.apply(events);
  }

  async startFrames(tabId, options = {}) {
    const tab = this.tab(tabId);
    if (tab.frames) return;
    const stream = new FrameStream(
      tab.session,
      (frame) => this.#emit({ ...frame, tabId }),
      {
        quality: options.quality ?? 70,
        maxWidth: options.maxWidth ?? Math.min(1600, Math.round(tab.viewport.width * tab.viewport.dpr)),
        maxHeight: options.maxHeight ?? Math.min(1200, Math.round(tab.viewport.height * tab.viewport.dpr)),
      },
    );
    tab.frames = stream;
    await stream.start();
  }

  async stopFrames(tabId) {
    const tab = this.#tabs.get(tabId);
    if (!tab || !tab.frames) return;
    await tab.frames.stop().catch(() => {});
    tab.frames = null;
  }

  async screenshot(tabId, options) {
    const tab = this.tab(tabId);
    let png;
    if (options?.ref) {
      const selector = tab.refs.get(options.ref);
      if (!selector) throw new ActionError("ref_not_found", `元素引用 ${options.ref} 不存在`, "none");
      png = await tab.page.locator(selector).first().screenshot({ type: "png", timeout: 15_000 });
    } else {
      png = await tab.page.screenshot({
        type: "png",
        fullPage: options?.fullPage === true,
        clip: options?.clip,
        timeout: 15_000,
      });
    }
    return { png: png.toString("base64") };
  }

  async snapshot(tabId, options) {
    const tab = this.tab(tabId);
    const snapshot = await captureSnapshot(tab.page, options || {});
    tab.refs.clear();
    for (const element of snapshot.elements) tab.refs.set(element.ref, element.selector);
    return snapshot;
  }

  async elementInfo(tabId, x, y) {
    const tab = this.tab(tabId);
    const element = await elementAt(tab.page, x, y);
    if (!element) return null;
    element.ref = `e${tab.refs.size + 1}`;
    tab.refs.set(element.ref, element.selector);
    return element;
  }

  async action(tabId, action, timeout) {
    await performAction(this.tab(tabId).page, action, this.tab(tabId).refs, timeout);
  }

  async evaluate(tabId, expression) {
    return { value: await evaluateExpression(this.tab(tabId).page, expression) };
  }

  async wait(tabId, options) {
    await waitFor(this.tab(tabId).page, options, 15_000);
  }

  get context() { return this.#context; }
  get profileDir() { return this.#profileDir; }
  get certMode() { return this.#certMode; }
  set certMode(mode) { this.#certMode = mode; }
  get tabsList() { return [...this.#tabs.values()]; }
  emit(event) { return this.#emit(event); }
  async reset() {
    for (const tabId of this.#tabs.keys()) await this.closeTab(tabId);
    await this.#popups.closeAll();
    if (this.#context) await this.#context.close().catch(() => {});
    this.#context = undefined;
  }
  async shutdown() {
    this.#closing = true;
    for (const tabId of this.#tabs.keys()) await this.closeTab(tabId);
    await this.#popups.closeAll();
    if (this.#context) await this.#context.close().catch(() => {});
    this.#context = undefined;
  }
}
