import { Component, useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import {
  DocxEditorViewer,
  useDocxEditor,
  useDocxModel,
  setWasmSource,
  type DocModel,
  type DocNode,
  type ParagraphNode,
} from "@extend-ai/react-docx";
import wasmUrl from "@extend-ai/react-docx/docx_wasm_bg.wasm?url";
import { LIMITS, PAGE_WRAPPER } from "./contract.js";
import { layoutReady, pageElements, resourcesReady, waitForDom } from "./layout.js";
import { isEmbeddedResource, sanitizeHref } from "./safety.js";

setWasmSource(wasmUrl);
const ALL_PAGES = Object.freeze({ enabled: false });

function cleanModel(model: DocModel): DocModel {
  let characters = 0;
  const seen = new Set<DocNode>();
  const clean = (nodes: DocNode[]) => {
    for (const node of nodes) {
      if (seen.has(node)) continue;
      seen.add(node);
      if (node.type === "table") {
        node.rows.forEach((row) => row.cells.forEach((cell) => clean(cell.nodes)));
        continue;
      }
      for (const run of node.children) {
        if (run.type === "text") {
          characters += [...run.text].length;
          if (characters > LIMITS.documentChars) throw new Error("Word 全文字符超过上限");
        }
        if ("link" in run && run.link) run.link = sanitizeHref(run.link) ?? undefined;
        if (run.type === "image" && run.src && !isEmbeddedResource(run.src)) run.src = undefined;
      }
    }
  };
  clean(model.nodes);
  for (const region of [...model.metadata.headerSections, ...model.metadata.footerSections])
    clean(region.nodes);
  for (const section of model.metadata.sections ?? []) {
    for (const region of [...section.headerSections, ...section.footerSections])
      clean(region.nodes);
  }
  for (const note of [...(model.metadata.footnotes ?? []), ...(model.metadata.endnotes ?? [])])
    clean(note.nodes ?? []);
  return model;
}

class ParseBoundary extends Component<
  { children: ReactNode; fail: (error: Error) => void },
  { failed: boolean }
> {
  state = { failed: false };
  static getDerivedStateFromError() {
    return { failed: true };
  }
  componentDidCatch(error: Error) {
    this.props.fail(error);
  }
  render() {
    return this.state.failed ? null : this.props.children;
  }
}

function FullViewer({
  model,
  path,
  root,
  signal,
  finish,
  fail,
}: {
  model: DocModel;
  path: string;
  root: HTMLElement;
  signal: AbortSignal;
  finish: () => void;
  fail: (error: Error) => void;
}) {
  const editor = useDocxEditor({
    starterModel: model,
    initialFileName: path,
    initialDocumentTheme: "light",
    initialShowComments: false,
    initialShowTrackedChanges: false,
  });
  const [deferPaint, setDeferPaint] = useState(true);
  const resolvedPages = useRef(0);
  const onPageCountChange = useCallback(
    (count: number) => {
      if (!Number.isInteger(count) || count < 1 || count > LIMITS.pages) {
        fail(new Error("Word 页数无效或超过 2048 页上限"));
        return;
      }
      resolvedPages.current = count;
    },
    [fail],
  );
  useEffect(() => {
    if (!deferPaint) return;
    let active = true;
    void waitForDom(
      root,
      () =>
        root.querySelectorAll(PAGE_WRAPPER).length > 0 &&
        !root.querySelector('[data-docx-initial-layout-overlay="true"]'),
      signal,
    ).then(
      () => {
        if (active) setDeferPaint(false);
      },
      (error: Error) => {
        if (active) fail(error);
      },
    );
    return () => {
      active = false;
    };
  }, [deferPaint, root, signal, fail]);
  useEffect(() => {
    if (deferPaint) return;
    let active = true;
    void (async () => {
      // 初次 reveal 后库仍推迟 expensive refinement；公开 prop 解除 defer 使完整
      // reconciliation 在本次提交启用。后续仅等待资源/DOM/Resize 的真实稳定帧。
      await resourcesReady(root, signal);
      // controller.totalPages 初始值可停留为 1，捕获它的 effect 会永远拒绝已完成
      // 的两页 DOM；只使用本 Viewer 的公开分页回调，ref 读取最新 owner 投影。
      await layoutReady(root, signal, () => resolvedPages.current);
      if (active) {
        installModelAnchors(model, root);
        finish();
      }
    })().catch((error: Error) => {
      if (active) fail(error);
    });
    return () => {
      active = false;
    };
  }, [deferPaint, model, root, signal, finish, fail]);
  return (
    <DocxEditorViewer
      editor={editor}
      mode="read-only"
      pageVirtualization={ALL_PAGES}
      onPageCountChange={onPageCountChange}
      deferInitialPaginationPaint={deferPaint}
      showTrackedChanges={false}
      showComments={false}
      loadingState={null}
      pageGapBackgroundColor="transparent"
      renderContextMenu={() => null}
      renderTableContextMenu={() => null}
    />
  );
}

function ParseViewer(
  props: Omit<Parameters<typeof FullViewer>[0], "model"> & { buffer: ArrayBuffer },
) {
  const { model, isLoading, error } = useDocxModel(props.buffer);
  const [safeModel, setSafeModel] = useState<DocModel>();
  useEffect(() => {
    if (isLoading) return;
    if (error || !model) {
      props.fail(error ?? new Error("DOC 未生成文档模型"));
      return;
    }
    try {
      setSafeModel(cleanModel(model));
    } catch (failure) {
      props.fail(failure as Error);
    }
  }, [isLoading, error, model, props.fail]);
  return safeModel ? <FullViewer {...props} model={safeModel} /> : null;
}

function installModelAnchors(model: DocModel, root: HTMLElement): void {
  const byIndex = new Map<number, ParagraphNode>();
  model.nodes.forEach((node, index) => {
    if (node.type === "paragraph") byIndex.set(index, node);
  });
  for (const page of pageElements(root)) {
    for (const host of page.querySelectorAll<HTMLElement>(
      '[data-docx-paragraph-host="true"][data-docx-paragraph-node-index]',
    )) {
      if (Number(host.dataset.docxParagraphStartLine) > 0) continue;
      const source = byIndex.get(Number(host.dataset.docxParagraphNodeIndex))?.sourceXml;
      if (!source || !source.includes("bookmarkStart")) continue;
      const xml = new DOMParser().parseFromString(source, "application/xml");
      for (const bookmark of xml.getElementsByTagNameNS("*", "bookmarkStart")) {
        const id = bookmark.getAttribute("w:name");
        if (!id || !sanitizeHref(`#${id}`)) continue;
        const marker = document.createElement("span");
        marker.dataset.officeAnchor = id;
        host.prepend(marker);
      }
    }
  }
}

export function mountLegacy(
  buffer: ArrayBuffer,
  path: string,
  root: HTMLElement,
  signal: AbortSignal,
): { ready: Promise<void>; dispose: () => void } {
  const react = createRoot(root);
  let finish!: () => void;
  let fail!: (error: Error) => void;
  const ready = new Promise<void>((resolve, reject) => {
    finish = resolve;
    fail = reject;
  });
  const abort = () => fail(signal.reason);
  signal.addEventListener("abort", abort, { once: true });
  react.render(
    <ParseBoundary fail={fail}>
      <ParseViewer
        buffer={buffer}
        path={path}
        root={root}
        signal={signal}
        finish={finish}
        fail={fail}
      />
    </ParseBoundary>,
  );
  return {
    ready,
    dispose: () => {
      signal.removeEventListener("abort", abort);
      react.unmount();
    },
  };
}
