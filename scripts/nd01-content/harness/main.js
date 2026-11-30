import katex from "katex";
import mermaid from "mermaid";
import * as pdfjs from "pdfjs-dist";
import workerSrc from "pdfjs-dist/build/pdf.worker.min.mjs?url";
import "katex/dist/katex.min.css";

import diagramText from "../../../apps/zcode-native/qualification/testdata/fidelity/diagram.mmd?raw";
import diagramError from "../../../apps/zcode-native/qualification/testdata/fidelity/diagram-error.mmd?raw";
import formulaText from "../../../apps/zcode-native/qualification/testdata/fidelity/formula.tex?raw";
import formulaError from "../../../apps/zcode-native/qualification/testdata/fidelity/formula-error.tex?raw";

pdfjs.GlobalWorkerOptions.workerSrc = workerSrc;

const results = {
  html: {},
  mermaid: {},
  katex: {},
  pdf: {},
};

function waitForFrame(frame) {
  return new Promise((resolve, reject) => {
    if (frame.contentDocument?.readyState === "complete") {
      resolve();
      return;
    }
    frame.addEventListener("load", resolve, { once: true });
    setTimeout(() => reject(new Error("iframe load timeout")), 15000);
  });
}

async function probeHTML() {
  const frame = document.getElementById("html-frame");
  await waitForFrame(frame);
  const doc = frame.contentDocument;
  const win = frame.contentWindow;
  const intro = doc.getElementById("intro");
  const range = doc.createRange();
  range.selectNodeContents(intro);
  const selection = win.getSelection();
  selection.removeAllRanges();
  selection.addRange(range);
  results.html = {
    title: doc.title,
    heading: doc.getElementById("title")?.textContent?.trim() ?? "",
    tableRows: [...doc.querySelectorAll("#sample-table tbody tr")].map((row) =>
      [...row.children].map((cell) => cell.textContent.trim()),
    ),
    link: doc.getElementById("external-link")?.getAttribute("href") ?? "",
    linkHref: doc.getElementById("external-link")?.href ?? "",
    selection: selection.toString().trim(),
    cookieState: doc.documentElement.dataset.cookie ?? "",
    code: doc.getElementById("code-block")?.textContent ?? "",
    editable: doc.getElementById("editable")?.isContentEditable ?? false,
    scrollHeight: doc.getElementById("scroll-region")?.scrollHeight ?? 0,
  };
}

async function probeMermaid() {
  mermaid.initialize({
    startOnLoad: false,
    securityLevel: "strict",
    suppressErrorRendering: true,
  });
  const { svg } = await mermaid.render("nd01-mermaid", diagramText);
  const host = document.getElementById("mermaid");
  host.innerHTML = svg;
  results.mermaid = {
    rendered: svg.length > 0,
    svgLength: svg.length,
    text: host.textContent.trim().slice(0, 200),
  };
  try {
    await mermaid.parse(diagramError);
    results.mermaid.errorAccepted = true;
  } catch (error) {
    results.mermaid.errorRejected = true;
    results.mermaid.error = String(error).slice(0, 200);
  }
}

async function probeKaTeX() {
  const block = formulaText.split("$$")[1]?.trim() ?? formulaText;
  katex.render(block, document.getElementById("katex"), {
    displayMode: true,
    throwOnError: true,
  });
  results.katex = {
    rendered: document.getElementById("katex").innerHTML.length > 0,
    text: document.getElementById("katex").textContent.trim().slice(0, 200),
  };
  try {
    katex.render(formulaError, document.getElementById("katex-error"), {
      displayMode: true,
      throwOnError: true,
    });
    results.katex.errorAccepted = true;
  } catch (error) {
    results.katex.errorRejected = true;
    results.katex.error = String(error).slice(0, 200);
  }
}

function buildPDF() {
  const encoder = new TextEncoder();
  const chunks = [];
  const offsets = [];
  let length = 0;
  const push = (text) => {
    const bytes = encoder.encode(text);
    chunks.push(bytes);
    length += bytes.length;
  };
  const object = (body) => {
    offsets.push(length);
    push(`${offsets.length} 0 obj\n${body}\nendobj\n`);
  };
  push("%PDF-1.4\n");
  object("<< /Type /Catalog /Pages 2 0 R >>");
  object("<< /Type /Pages /Kids [3 0 R] /Count 1 >>");
  object(
    "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R /Annots [6 0 R] >>",
  );
  object("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>");
  const content = "BT /F1 18 Tf 72 700 Td (ND01 PDF sample) Tj ET";
  object(`<< /Length ${content.length} >>\nstream\n${content}\nendstream`);
  object(
    "<< /Type /Annot /Subtype /Link /Rect [72 690 260 712] /Border [0 0 0] /A << /S /URI /URI (https://example.com/) >> >>",
  );
  const xref = length;
  push(`xref\n0 ${offsets.length + 1}\n0000000000 65535 f \n`);
  for (const offset of offsets) {
    push(`${String(offset).padStart(10, "0")} 00000 n \n`);
  }
  push(
    `trailer\n<< /Size ${offsets.length + 1} /Root 1 0 R >>\nstartxref\n${xref}\n%%EOF\n`,
  );
  const out = new Uint8Array(length);
  let at = 0;
  for (const chunk of chunks) {
    out.set(chunk, at);
    at += chunk.length;
  }
  return out;
}

async function probePDF() {
  const bytes = buildPDF();
  const doc = await pdfjs.getDocument({ data: bytes }).promise;
  const page = await doc.getPage(1);
  const viewport = page.getViewport({ scale: 2 });
  const canvas = document.getElementById("pdf-canvas");
  canvas.width = Math.ceil(viewport.width);
  canvas.height = Math.ceil(viewport.height);
  const context = canvas.getContext("2d");
  await page.render({ canvasContext: context, viewport }).promise;
  const text = await page.getTextContent();
  const annotations = await page.getAnnotations();
  let painted = 0;
  const pixels = context.getImageData(0, 0, canvas.width, canvas.height).data;
  for (let i = 3; i < pixels.length; i += 4) {
    if (pixels[i] !== 0) painted++;
  }
  results.pdf = {
    pages: doc.numPages,
    textItems: text.items.length,
    text: text.items.map((item) => item.str).join(""),
    paintedPixels: painted,
    links: annotations.map((annotation) => annotation.url ?? annotation.unsafeUrl ?? "").filter(Boolean),
  };
}

(async () => {
  try {
    await probeHTML();
    await probeMermaid();
    await probeKaTeX();
    await probePDF();
    window.__nd01Results = results;
    window.__nd01Error = null;
  } catch (error) {
    window.__nd01Results = results;
    window.__nd01Error = String(error);
  } finally {
    window.__nd01Ready = true;
  }
})();
