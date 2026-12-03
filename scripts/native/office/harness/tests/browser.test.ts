import assert from "node:assert/strict";
import { after, before, test } from "node:test";
import { access, mkdtemp, rm } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { build } from "vite";
import type { WordModel } from "../contract.js";
import { docxFixture, legacyDocFixture, paragraph, section } from "./fixtures.js";

type BrowserOwner = InstanceType<typeof import("../../browser.mjs").OfficeBrowser>;
let browser: BrowserOwner;
let temporary = "";
let unavailable = "";
const oldAssets = process.env.ZCODE_OFFICE_ASSETS;
const oldBrowser = process.env.ZCODE_OFFICE_CHROMIUM_PATH;

before(async () => {
  try {
    if (!process.env.ZCODE_OFFICE_CHROMIUM_PATH && process.platform === "win32") {
      for (const candidate of [
        "C:/Program Files/Google/Chrome/Application/chrome.exe",
        "C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe",
      ]) {
        try {
          await access(candidate);
          process.env.ZCODE_OFFICE_CHROMIUM_PATH = candidate;
          break;
        } catch {
          /* 仅使用本地浏览器。 */
        }
      }
    }
    temporary = await mkdtemp(path.join(os.tmpdir(), "nd26-word-test-"));
    const assets = path.join(temporary, "assets");
    await build({
      root: fileURLToPath(new URL("..", import.meta.url)),
      configFile: false,
      logLevel: "silent",
      build: { outDir: assets, emptyOutDir: true, target: "es2022" },
    });
    process.env.ZCODE_OFFICE_ASSETS = assets;
    const module = await import("../../browser.mjs");
    await module.findChromium();
    browser = new module.OfficeBrowser();
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === "ENOENT")
      unavailable = `本地 Chromium 不可用: ${(error as Error).message}`;
    else throw error;
  }
});

after(async () => {
  try {
    await browser?.close();
  } finally {
    if (temporary) await rm(temporary, { recursive: true, force: true });
    if (oldAssets === undefined) delete process.env.ZCODE_OFFICE_ASSETS;
    else process.env.ZCODE_OFFICE_ASSETS = oldAssets;
    if (oldBrowser === undefined) delete process.env.ZCODE_OFFICE_CHROMIUM_PATH;
    else process.env.ZCODE_OFFICE_CHROMIUM_PATH = oldBrowser;
  }
});

const text = (model: WordModel) =>
  model.pages
    .map((page) => page.chars.map((character) => String.fromCodePoint(character.rune)).join(""))
    .join("");
function checkGeometry(model: WordModel) {
  model.pages.forEach((page, index) => {
    assert.equal(page.index, index);
    assert.ok(page.width > 0 && page.height > 0);
    for (const character of page.chars) {
      assert.ok(character.rune < 0xd800 || character.rune > 0xdfff);
      assert.ok(Number.isFinite(character.left) && Number.isFinite(character.top));
      assert.ok(
        character.left >= 0 &&
          character.top >= 0 &&
          character.right <= page.width &&
          character.bottom <= page.height,
      );
      assert.ok(character.right >= character.left && character.bottom >= character.top);
    }
  });
}

test(
  "DOCX real pages include headers/footers/notes, Unicode, tabs, cells, safe links and screenshot",
  { timeout: 90_000 },
  async (t) => {
    if (unavailable) {
      t.skip(unavailable);
      return;
    }
    const doc = await browser.openWord(docxFixture(), "docx", "display-only.docx");
    try {
      const model = doc.model as WordModel;
      assert.equal(model.kind, "docx");
      assert.equal(model.pages.length, 1);
      const content = text(model);
      for (const expected of [
        "页眉中文",
        "页脚",
        "脚注内容",
        "尾注内容",
        "中文😀\ttab\n换行",
        "左格\t右格\n",
      ])
        assert.ok(content.includes(expected), JSON.stringify({ expected, content }));
      checkGeometry(model);
      assert.ok(model.pages[0]!.links.some((link) => link.href === "https://example.com/docs"));
      assert.ok(model.pages[0]!.links.some((link) => link.href === "#章节_😀"));
      assert.ok(model.pages[0]!.anchors.some((anchor) => anchor.id === "章节_😀"));
      assert.equal(doc.blocked.length, 0);
      const image = await doc.renderPage(0);
      assert.equal(Buffer.from(image.png, "base64").readUInt32BE(0), 0x89504e47);
    } finally {
      await doc.close();
    }
  },
);

test(
  "DOCX retains same-size section margins and explicit page breaks",
  { timeout: 90_000 },
  async (t) => {
    if (unavailable) {
      t.skip(unavailable);
      return;
    }
    const body = `<w:p><w:pPr>${section(12240, 0)}</w:pPr><w:r><w:t>封面</w:t></w:r></w:p>${paragraph("正文不同边距")}<w:p><w:r><w:br w:type="page"/><w:t>显式分页之后</w:t></w:r></w:p>${section(12240, 1440)}`;
    const doc = await browser.openWord(docxFixture({ body }), "docx", "sections.docx");
    try {
      const model = doc.model as WordModel;
      assert.equal(model.pages.length, 3);
      assert.ok(text({ kind: "docx", pages: [model.pages[2]!] }).includes("显式分页之后"));
      const cover = model.pages[0]!.chars.find(
        (character) => character.rune === "封".codePointAt(0),
      );
      const main = model.pages[1]!.chars.find(
        (character) => character.rune === "正".codePointAt(0),
      );
      assert.ok(cover && main && main.left - cover.left > 80);
      const images = await Promise.all([doc.renderPage(0), doc.renderPage(1), doc.renderPage(2)]);
      assert.deepEqual(images.map((image) => image.index), [0, 1, 2]);
      for (const image of images) assert.equal(Buffer.from(image.png, "base64").readUInt32BE(0), 0x89504e47);
    } finally {
      await doc.close();
    }
  },
);

test(
  "full legacy DOC viewer parses genuine FIB/Clx and preserves pagebreak/Unicode/tab",
  { timeout: 90_000 },
  async (t) => {
    if (unavailable) {
      t.skip(unavailable);
      return;
    }
    const doc = await browser.openWord(legacyDocFixture(), "doc", "legacy.doc");
    try {
      const model = doc.model as WordModel;
      assert.equal(model.kind, "doc");
      assert.ok(model.pages.length >= 2, `pages=${model.pages.length}`);
      assert.ok(text(model).includes("旧格式中文😀\t制表"), text(model));
      assert.ok(text(model).includes("分页后"), text(model));
      checkGeometry(model);
      assert.equal(doc.blocked.length, 0);
      await doc.renderPage(model.pages.length - 1);
    } finally {
      await doc.close();
    }
  },
);

test(
  "Word fails closed on corrupted DOC/DOCX and recovers without cross-lease state",
  { timeout: 90_000 },
  async (t) => {
    if (unavailable) {
      t.skip(unavailable);
      return;
    }
    for (const kind of ["docx", "doc"] as const)
      await assert.rejects(browser.openWord(Buffer.from("not a document"), kind, `broken.${kind}`));
    const doc = await browser.openWord(
      docxFixture({ body: `${paragraph("恢复文档")}${section()}` }),
      "docx",
      "same-path.docx",
    );
    try {
      assert.ok(text(doc.model as WordModel).includes("恢复文档"));
      await assert.rejects(doc.renderPage(500));
    } finally {
      await doc.close();
    }
  },
);
