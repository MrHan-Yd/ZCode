import assert from "node:assert/strict";
import test from "node:test";
import {
  BROWSER_VIEWPORT_LIMITS,
  BROWSER_VIEWPORT_PRESETS,
  DEFAULT_EMBEDDED_BROWSER_VIEWPORT_PREFERENCE,
} from "@zcode/shared";
import {
  filterSidePaneFeatures,
  matchQuickAccessEntries,
  normalizeQuickAccessUrl,
} from "../src/app-shell/sidePaneSearchAccess.js";
import { resolveOpenTabLauncherItemIds } from "../src/app-shell/animatedSidePanePanelModel.js";
import {
  activateAccessSidePane,
  activateSearchSidePane,
  getActiveSidePaneTab,
} from "../src/lib/workspaceSidePane.js";
import {
  clampOffset,
  redoHistory,
  undoHistory,
  updateHistory,
  zoomAtPoint,
} from "../src/image-preview-editor/geometry.js";
import {
  captureImageComposerTarget,
  registerImageComposerTarget,
} from "../src/image-preview-editor/composerTarget.js";
import {
  browserExportFileName,
  canExportBrowserPage,
} from "../src/browser-use/browserPageExport.js";
import {
  collectLiveReloadResourcePaths,
  fileUrlToLocalPath,
  liveReloadPathKey,
  resolveLiveReloadWatchDirectories,
  shouldLiveReloadForChange,
} from "../src/browser-use/useBrowserFileLiveReload.js";
import {
  getBrowserVisitScopeKey,
  readBrowserRecentVisits,
  recordBrowserVisit,
  removeBrowserRecentVisit,
  updateBrowserVisitMetadata,
  updateBrowserVisitPreview,
} from "../src/store/browserRecentVisitsStore.js";
import { FILE_VIEWER_MAX_TEXT_BYTES } from "../src/lib/codeViewer.js";
import enUS from "../src/i18n/locales/en-US.js";
import zhCN from "../src/i18n/locales/zh-CN.js";

test("侧栏 Search/Access 状态复用既有 owner 并可激活", () => {
  const search = activateSearchSidePane(null);
  assert.equal(getActiveSidePaneTab(search)?.type, "search");
  const access = activateAccessSidePane(search, { remoteSessionId: "remote-1" });
  const active = getActiveSidePaneTab(access);
  assert.equal(active?.type, "access");
  assert.equal(active?.type === "access" ? active.remoteSessionId : null, "remote-1");
  // 同类型 tab 复用同 id，不重复打开。
  const again = activateSearchSidePane(access);
  assert.equal(again.tabs.filter((tab) => tab.type === "search").length, 1);
});

test("新标签页入口包含 Search 与 Access", () => {
  const items = resolveOpenTabLauncherItemIds({
    developerToolsEnabled: true,
    hasReviewTab: false,
    canOpenSelectionSideConversation: true,
    supportsEmbeddedBrowser: true,
  });
  assert.ok(items.includes("search"));
  assert.ok(items.includes("access"));
});

test("Search/Access 过滤与网址归一化", () => {
  const entries = [
    { id: "terminal", label: "Terminal", description: "Open shell" },
    { id: "browser", label: "Browser", description: "Open URL" },
  ];
  assert.deepEqual(
    matchQuickAccessEntries(entries, "shell").map((entry) => entry.id),
    ["terminal"],
  );
  assert.deepEqual(
    filterSidePaneFeatures(entries, "browser url").map((entry) => entry.id),
    ["browser"],
  );
  assert.equal(normalizeQuickAccessUrl("example.com/path"), "https://example.com/path");
  assert.equal(normalizeQuickAccessUrl("https://example.com/a"), "https://example.com/a");
  assert.equal(normalizeQuickAccessUrl("file:///tmp/a.html"), "file:///tmp/a.html");
  assert.equal(normalizeQuickAccessUrl("javascript:alert(1)"), null);
  assert.equal(normalizeQuickAccessUrl("not a url"), null);
});

test("设备视口预设落在安全边界内，默认偏好仍是手机尺寸", () => {
  assert.ok(BROWSER_VIEWPORT_PRESETS.some((preset) => preset.id === "phone"));
  assert.ok(BROWSER_VIEWPORT_PRESETS.some((preset) => preset.id === "tablet"));
  assert.ok(BROWSER_VIEWPORT_PRESETS.some((preset) => preset.id === "desktop"));
  for (const preset of BROWSER_VIEWPORT_PRESETS) {
    assert.ok(preset.width >= BROWSER_VIEWPORT_LIMITS.minWidth);
    assert.ok(preset.width <= BROWSER_VIEWPORT_LIMITS.maxWidth);
    assert.ok(preset.height >= BROWSER_VIEWPORT_LIMITS.minHeight);
    assert.ok(preset.height <= BROWSER_VIEWPORT_LIMITS.maxHeight);
  }
  assert.deepEqual(DEFAULT_EMBEDDED_BROWSER_VIEWPORT_PREFERENCE.viewport, {
    width: 393,
    height: 852,
  });
});

test("图片标注几何与历史栈纯函数", () => {
  assert.deepEqual(clampOffset({ x: 50, y: -50 }, 1, { width: 100, height: 100 }, { width: 200, height: 200 }), {
    x: 0,
    y: 0,
  });
  assert.deepEqual(clampOffset({ x: 999, y: -999 }, 1, { width: 400, height: 300 }, { width: 200, height: 200 }), {
    x: 100,
    y: -50,
  });
  const zoomed = zoomAtPoint({ scale: 1, offset: { x: 0, y: 0 } }, 2, { x: 10, y: 20 });
  assert.deepEqual(zoomed, { scale: 2, offset: { x: -10, y: -20 } });
  let history = updateHistory({ past: [], present: [], future: [] }, [1]);
  history = updateHistory(history, [1, 2]);
  assert.deepEqual(history.present, [1, 2]);
  const undone = undoHistory(history);
  assert.deepEqual(undone.present, [1]);
  assert.deepEqual(redoHistory(undone).present, [1, 2]);
});

test("图片 Composer 目标同步捕获且销毁后拒绝追加", () => {
  const events = new EventTarget();
  const received: string[] = [];
  const dispose = registerImageComposerTarget(
    { append: (file) => (received.push(file.name), true) },
    events,
  );
  const target = captureImageComposerTarget(events);
  assert.ok(target);
  assert.equal(target.append(new File(["x"], "edited.png", { type: "image/png" })), true);
  assert.deepEqual(received, ["edited.png"]);
  dispose();
  assert.equal(captureImageComposerTarget(events), null);
});

test("浏览器页面导出命名与可用条件", () => {
  assert.equal(browserExportFileName("My: Page / Title?", "png"), "My Page Title.png");
  assert.equal(browserExportFileName("", "pdf"), "page.pdf");
  assert.equal(canExportBrowserPage("https://example.com"), true);
  assert.equal(canExportBrowserPage("file:///C:/tmp/index.html"), true);
  assert.equal(canExportBrowserPage("about:blank"), false);
  assert.equal(canExportBrowserPage(""), false);
});

test("本地 HTML live reload 资源解析与路径键", () => {
  assert.equal(fileUrlToLocalPath("file:///C:/tmp/index.html"), "C:/tmp/index.html");
  assert.equal(fileUrlToLocalPath("https://example.com/a.html"), null);
  assert.equal(liveReloadPathKey("C:\\Tmp\\Index.HTML"), "c:/tmp/index.html");
  const main = "C:/tmp/index.html";
  const resources = collectLiveReloadResourcePaths(main, [
    "file:///C:/tmp/styles/a.css",
    "https://example.com/not-local.css",
    "file:///C:/tmp/node_modules/pkg/b.css",
    "file:///C:/tmp/index.html",
  ]);
  assert.deepEqual(resources, ["C:/tmp/index.html", "C:/tmp/styles/a.css"]);
  assert.deepEqual(resolveLiveReloadWatchDirectories(resources), ["C:/tmp", "C:/tmp/styles"]);
  assert.equal(shouldLiveReloadForChange("C:/tmp/node_modules/x.js"), false);
  assert.equal(shouldLiveReloadForChange("C:/tmp/a.css"), true);
  assert.equal(shouldLiveReloadForChange(undefined), true);
});

test("最近访问按 scope 记录标题、图标、缩略图并可删除", () => {
  const scopeKey = getBrowserVisitScopeKey({ workspaceKey: "ws-1", remoteSessionId: "r1" });
  assert.ok(scopeKey);
  recordBrowserVisit(scopeKey, {
    url: "https://example.com/docs",
    title: "",
    faviconUrl: null,
    lastVisitedAt: 100,
  });
  updateBrowserVisitMetadata(scopeKey, "https://example.com/docs", 100, {
    title: "Example Docs",
    faviconUrl: "https://example.com/favicon.ico",
  });
  updateBrowserVisitPreview(scopeKey, "https://example.com/docs", 100, "data:image/jpeg;base64,AAAA");
  const visits = readBrowserRecentVisits(scopeKey);
  assert.equal(visits[0]?.title, "Example Docs");
  assert.equal(visits[0]?.faviconUrl, "https://example.com/favicon.ico");
  assert.equal(visits[0]?.previewDataUrl, "data:image/jpeg;base64,AAAA");
  // 旧访问版本的迟到元数据不能改写新访问。
  updateBrowserVisitMetadata(scopeKey, "https://example.com/docs", 999, {
    title: "Stale",
    faviconUrl: null,
  });
  assert.equal(readBrowserRecentVisits(scopeKey)[0]?.title, "Example Docs");
  removeBrowserRecentVisit(scopeKey, "https://example.com/docs");
  assert.deepEqual(readBrowserRecentVisits(scopeKey), []);
});

test("大文本预览上限 512 KB 且提示同步", () => {
  assert.equal(FILE_VIEWER_MAX_TEXT_BYTES, 512 * 1024);
  assert.match(zhCN["codeViewer.fileTooLarge"] ?? "", /512 KB/);
  assert.match(enUS["codeViewer.fileTooLarge"] ?? "", /512 KB/);
});
