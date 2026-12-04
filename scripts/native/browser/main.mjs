import readline from "node:readline";
import path from "node:path";
import os from "node:os";
import { pathToFileURL } from "node:url";

import { BrowserEngine } from "./engine.mjs";
import { ActionError } from "./actions.mjs";
import {
  dialogOf,
  downloadsOf,
  handleDialogOnTab,
  highlightElement,
  playwrightOnTab,
  waitTimeout,
} from "./capabilities.mjs";
import { clearAll, clearCache, importChromeCookies, setCertificateMode } from "./settings.mjs";
import { RecordingRegistry } from "./recordings.mjs";
import { encodeResponse, encodeFrame, MAX_PROTOCOL_BYTES } from "./protocol.mjs";

export function createBrowserHost(options) {
  const engine =
    options.engine || new BrowserEngine({ ...options, emit: (event) => writeEvent(event) });
  const pending = new Map();
  const chains = new Map();
  let closing = false;
  let closePromise;
  const write = options.write || ((line) => process.stdout.write(line));
  const recordings = new RecordingRegistry({
    dir: path.join(options.downloadDir || os.tmpdir(), "recordings"),
    emit: (event) => writeEvent(event),
  });

  function writeEvent(event) {
    if (event.event === "frame") {
      const line = encodeFrame(event);
      if (!line) return false;
      return write(line);
    }
    write(encodeResponse(event));
    return true;
  }

  // 同一 tab 的命令串行，避免 viewport/input/snapshot 互相踩；不同 tab 可以并行。
  function serial(key, task) {
    const previous = chains.get(key) || Promise.resolve();
    const next = previous.then(task, task);
    chains.set(
      key,
      next
        .catch(() => {})
        .finally(() => {
          if (chains.get(key) === next) chains.delete(key);
        }),
    );
    return next;
  }

  async function dispatch(request) {
    if (
      !request ||
      typeof request.id !== "string" ||
      !/^[a-z0-9-]{1,80}$/iu.test(request.id) ||
      typeof request.method !== "string"
    ) {
      throw new ActionError("execution_error", "浏览器请求信封无效", "none");
    }
    if (request.method === "cancel") {
      pending.get(request.targetId)?.abort();
      return {};
    }
    if (request.method === "shutdown") {
      await close();
      return {};
    }
    if (closing) throw new ActionError("backend_unavailable", "浏览器内容引擎已关闭", "none");
    if (pending.has(request.id))
      throw new ActionError("execution_error", "浏览器 requestId 重复", "none");
    const controller = new AbortController();
    pending.set(request.id, controller);
    const key = request.tabId || "_";
    const cancelled = new Promise((_, reject) => {
      controller.signal.addEventListener(
        "abort",
        () => reject(new ActionError("cancelled", "浏览器命令已取消", "uncertain")),
        { once: true },
      );
    });
    try {
      return await serial(key, () => Promise.race([run(request, controller.signal), cancelled]));
    } finally {
      pending.delete(request.id);
    }
  }

  async function run(request, signal) {
    const aborted = () => {
      if (!signal.aborted) return;
      throw new ActionError("cancelled", "浏览器命令已取消", "uncertain");
    };
    aborted();
    let result;
    switch (request.method) {
      case "openTab":
        result = await engine.openTab({
          tabId: request.tabId,
          url: request.url,
          viewport: request.viewport,
        });
        break;
      case "closeTab":
      case "close":
        await engine.closeTab(request.tabId);
        result = {};
        break;
      case "adoptPopup":
        result = await engine.adoptPopup(request.popupId, request.tabId);
        break;
      case "closePopup":
        await engine.closePopup(request.popupId);
        result = {};
        break;
      case "navigate":
        result = await engine.navigate(request.tabId, request.url);
        break;
      case "history":
        result = await engine.history(request.tabId, request.action);
        break;
      case "state":
        result = await engine.state(request.tabId);
        break;
      case "setViewport":
        result = await engine.setViewport(request.tabId, request.viewport || {});
        break;
      case "input":
        await engine.input(request.tabId, request.events);
        result = {};
        break;
      case "startFrames":
        await engine.startFrames(request.tabId, request.options || {});
        result = {};
        break;
      case "stopFrames":
        await engine.stopFrames(request.tabId);
        result = {};
        break;
      case "screenshot":
        result = await engine.screenshot(request.tabId, request.options || {});
        break;
      case "snapshot":
        result = await engine.snapshot(request.tabId, request.options || {});
        break;
      case "elementInfo":
        result = await engine.elementInfo(request.tabId, request.x, request.y);
        break;
      case "action":
        await engine.action(request.tabId, request.action || {}, request.timeoutMs);
        result = {};
        break;
      case "evaluate":
        result = await engine.evaluate(request.tabId, request.expression);
        break;
      case "waitFor":
        await engine.wait(request.tabId, request.options || {});
        result = {};
        break;
      case "getDialog":
        result = dialogOf(engine.tab(request.tabId));
        break;
      case "handleDialog":
        await handleDialogOnTab(
          engine.tab(request.tabId),
          request.accept === true,
          request.promptText,
          (event) => engine.emit(event),
        );
        result = {};
        break;
      case "downloads":
        result = downloadsOf(engine.tab(request.tabId));
        break;
      case "playwright": {
        const tab = engine.tab(request.tabId);
        result = await playwrightOnTab(tab, request.action || {});
        break;
      }
      case "playwrightWaitForTimeout":
        await waitTimeout(engine.tab(request.tabId), request.timeoutMs || 0);
        result = {};
        break;
      case "highlight":
        await highlightElement(
          engine.tab(request.tabId),
          request.selector || "",
          request.durationMs,
        );
        result = {};
        break;
      case "recordingStart":
        result = await recordings.start(engine, engine.tab(request.tabId), request.options || {});
        break;
      case "recordingStatus":
        result = recordings.status(request.recordingId);
        break;
      case "recordingCancel":
        result = await recordings.cancel(request.recordingId);
        break;
      case "clearCache":
        result = await clearCache(engine);
        break;
      case "clearAll":
        result = await clearAll(engine);
        break;
      case "setCertMode":
        result = await setCertificateMode(engine, request.mode || "system");
        break;
      case "importChromeData":
        result = await importChromeCookies(engine);
        break;
      case "capabilities":
        result = {
          id: "zcode-native-browser",
          generation: engine.generation,
          type: "cdp",
          capabilities: { tab: [] },
        };
        break;
      case "ping":
        result = { ok: true };
        break;
      default:
        throw new ActionError(
          "capability_unsupported",
          `不支持的浏览器方法 ${request.method}`,
          "none",
        );
    }
    aborted();
    return result;
  }

  function close() {
    // shutdown 请求与 stdin EOF 会并发到达；必须共享完成屏障，不能把 closing 当成已关闭。
    if (!closePromise) {
      closing = true;
      closePromise = (async () => {
        for (const controller of pending.values()) controller.abort();
        await engine.shutdown();
      })();
    }
    return closePromise;
  }

  return { dispatch, close, engine };
}

async function main() {
  const profileDir = process.env.ZCODE_BROWSER_PROFILE_DIR;
  const downloadDir = process.env.ZCODE_BROWSER_DOWNLOAD_DIR;
  if (!profileDir || !downloadDir) {
    process.stderr.write("ZCODE_BROWSER_PROFILE_DIR/ZCODE_BROWSER_DOWNLOAD_DIR 未设置\n");
    process.exitCode = 1;
    return;
  }
  const host = createBrowserHost({
    profileDir,
    downloadDir,
    certMode: process.env.ZCODE_BROWSER_CERT_MODE || "system",
  });
  const input = readline.createInterface({ input: process.stdin, crlfDelay: Infinity });
  const work = new Set();
  input.on("line", (line) => {
    if (Buffer.byteLength(line) > MAX_PROTOCOL_BYTES) {
      process.stdout.write(
        encodeResponse({
          id: "",
          error: { code: "execution_error", message: "浏览器协议帧超过上限" },
        }),
      );
      return;
    }
    let request;
    try {
      request = JSON.parse(line);
    } catch {
      process.stdout.write(
        encodeResponse({
          id: "",
          error: { code: "execution_error", message: "浏览器协议 JSON 无效" },
        }),
      );
      return;
    }
    const task = (async () => {
      try {
        const result = await host.dispatch(request);
        process.stdout.write(encodeResponse({ id: request.id, result }));
      } catch (error) {
        process.stdout.write(
          encodeResponse({
            id: request?.id || "",
            error: {
              code: error instanceof ActionError ? error.code : "execution_error",
              message: error instanceof Error ? error.message : String(error),
              sideEffect: error instanceof ActionError ? error.sideEffect : "none",
            },
          }),
        );
      }
    })();
    work.add(task);
    void task.finally(() => work.delete(task));
  });
  await new Promise((resolve) => input.once("close", resolve));
  await host.close();
  await Promise.allSettled(work);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main().catch((error) => {
    process.stderr.write(`${error?.stack || error}\n`);
    process.exitCode = 1;
  });
}
