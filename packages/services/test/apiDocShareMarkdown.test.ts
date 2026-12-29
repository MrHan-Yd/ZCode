import assert from "node:assert/strict";
import test from "node:test";
import {
  deriveSummary,
  extractSections,
  extractTitle,
  sliceSection,
} from "../src/api-doc-share/markdown.js";
import { isValidRelativeDocPath } from "../src/api-doc-share/projectDocs.js";

test("markdown extracts H1, summary and H2 sections while skipping code fences", () => {
  const md = [
    "```md",
    "# 假标题",
    "## 假接口",
    "```",
    "# 订单接口",
    "",
    "订单模块接口集合。",
    "支持创建与查询。",
    "",
    "```http",
    "## 代码块里的二级标题",
    "```",
    "## 创建订单",
    "POST /orders",
    "## 查询订单 ##",
    "GET /orders/:id",
  ].join("\n");
  assert.equal(extractTitle(md), "订单接口");
  assert.equal(deriveSummary(md), "订单模块接口集合。 支持创建与查询。");
  assert.deepEqual(extractSections(md), ["创建订单", "查询订单"]);
});

test("4-backtick outer fence is not closed by 3-backtick inner fence", () => {
  const md = [
    "````markdown",
    "## 外层示例里的伪接口",
    "```",
    "## 内层伪接口",
    "```",
    "````",
    "## 真实接口",
    "ok",
  ].join("\n");
  assert.deepEqual(extractSections(md), ["真实接口"]);
  const section = sliceSection(md, "真实接口");
  assert.equal(section, "## 真实接口\nok");
});

test("sliceSection returns only requested section and supports case-insensitive fallback", () => {
  const md =
    "# Title\n\nintro\n## Alpha\nline-a\n```md\n## fake\n```\n### sub\nkeep\n## Beta\nline-b";
  assert.equal(sliceSection(md, "Alpha"), "## Alpha\nline-a\n```md\n## fake\n```\n### sub\nkeep");
  assert.equal(sliceSection(md, "beta"), "## Beta\nline-b");
  assert.equal(sliceSection(md, "missing"), null);
  assert.equal(deriveSummary("没有一级标题的正文\n## 接口\nbody"), "");
});

test("isValidRelativeDocPath rejects traversal, absolute and non-markdown paths", () => {
  assert.equal(isValidRelativeDocPath("docs/api/order.md"), true);
  assert.equal(isValidRelativeDocPath("API.MARKDOWN"), true);
  for (const bad of [
    "../secret.md",
    "docs/../secret.md",
    "/abs.md",
    "D:/abs.md",
    "docs\\a.md",
    "./a.md",
    "a//b.md",
    "a.txt",
    "",
  ]) {
    assert.equal(isValidRelativeDocPath(bad), false, bad);
  }
});
