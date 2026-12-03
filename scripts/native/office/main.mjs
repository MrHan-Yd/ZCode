import readline from "node:readline";
import { pathToFileURL } from "node:url";
import { OfficeBrowser } from "./browser.mjs";
import { openExcel } from "./excel.mjs";
import { assertProtocolSize, decodeOfficeBase64, encodeOfficeResponse, MAX_PROTOCOL_BYTES } from "./protocol.mjs";

export function createOfficeHost() {
  const browser = new OfficeBrowser();
  const documents = new Map();
  const pending = new Map();
  let nextDocument = 0;
  let closing = false;

  async function closeDocument(documentId) {
    const document = documents.get(documentId);
    documents.delete(documentId);
    if (document) await document.close();
  }

  async function dispatch(request) {
    if (
      !request ||
      typeof request.id !== "string" ||
      !/^[a-z0-9-]{1,80}$/iu.test(request.id) ||
      typeof request.method !== "string"
    ) {
      throw new Error("Office 请求信封无效");
    }
    if (request.method === "cancel") {
      const active = pending.get(request.targetId);
      active?.abort();
      return {};
    }
    if (request.method === "close") {
      await closeDocument(request.documentId);
      return {};
    }
    if (request.method === "shutdown") {
      await close();
      return {};
    }
    if (closing) throw new Error("Office 内容引擎已关闭");
    if (pending.has(request.id)) throw new Error("Office requestId 重复");
    const controller = new AbortController();
    pending.set(request.id, controller);
    try {
      if (request.method === "open") {
        const source = request.source;
        if (
          !source ||
          !["docx", "doc", "excel", "pptx"].includes(source.kind) ||
          typeof source.path !== "string" ||
          typeof source.data !== "string"
        ) {
          throw new Error("Office 文档来源无效");
        }
        const bytes = decodeOfficeBase64(source.data);
        const document =
          source.kind === "excel"
            ? await openExcel(bytes, source.path)
            : source.kind === "pptx"
              ? await browser.openPptx(bytes, source.path, controller.signal)
              : await browser.openWord(bytes, source.kind, source.path, controller.signal);
        if (controller.signal.aborted || closing) {
          await document.close();
          throw new Error("Office 请求已取消");
        }
        const documentId = `office-${++nextDocument}`;
        const result = { documentId, model: document.model };
        try { assertProtocolSize({ id: request.id, result }); }
        catch (error) { await document.close(); throw error; }
        documents.set(documentId, document);
        return result;
      }
      const document = documents.get(request.documentId);
      if (!document) throw new Error("Office 文档租约不存在");
      if (!Number.isInteger(request.index) || request.index < 0)
        throw new Error("Office 页/工作表索引无效");
      let result;
      if (request.method === "renderPage" && document.model.kind === "pptx") {
        const scale = request.scale === undefined ? 1 : request.scale;
        const measure = request.measure !== false;
        if (!Number.isFinite(scale) || scale <= 0) throw new Error("PPTX 渲染倍率无效");
        result = await document.renderPage(request.index, scale, measure, controller.signal);
      } else if (request.method === "renderPage" && document.model.kind !== "excel") {
        result = await document.renderPage(request.index, controller.signal);
      } else if (request.method === "exportPdf" && document.model.kind === "pptx") {
        const pdf = await document.exportPdf(controller.signal);
        result = { data: pdf.toString("base64") };
      } else if (request.method === "readSheet" && document.model.kind === "excel") {
        result = await document.readSheet(request.index, controller.signal);
      } else {
        throw new Error("Office 方法与文档类型不匹配");
      }
      if (controller.signal.aborted || closing || documents.get(request.documentId) !== document) {
        throw new Error("Office 请求已取消或租约已关闭");
      }
      return result;
    } finally {
      pending.delete(request.id);
    }
  }

  async function close() {
    if (closing) return;
    closing = true;
    for (const controller of pending.values()) controller.abort();
    await Promise.allSettled([...documents.keys()].map(closeDocument));
    await browser.close();
  }
  return { dispatch, close };
}

async function main() {
  const host = createOfficeHost();
  const input = readline.createInterface({ input: process.stdin, crlfDelay: Infinity });
  const work = new Set();
  input.on("line", (line) => {
    const task = (async () => {
      let request;
      try {
        if (Buffer.byteLength(line) > MAX_PROTOCOL_BYTES) throw new Error("Office 协议帧超过上限");
        request = JSON.parse(line);
        const result = await host.dispatch(request);
        process.stdout.write(encodeOfficeResponse({ id: request.id, result }));
      } catch (error) {
        process.stdout.write(
          encodeOfficeResponse({
            id: request?.id || "",
            error: { message: error instanceof Error ? error.message : String(error) },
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
  main().catch(() => {
    process.exitCode = 1;
  });
}
