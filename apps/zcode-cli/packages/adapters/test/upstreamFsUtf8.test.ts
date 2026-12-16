import assert from "node:assert/strict";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { NodeFileSystemAdapter } from "../src/fs/index.js";
import {
  decodeTextBuffer,
  detectTextEncoding,
  getUtf8CompletionBytes,
} from "../src/fs/text-metadata.js";

test("文件文本读取按 maxBytes 截断时裁掉半个中文字符，不输出 U+FFFD", async () => {
  const dir = await mkdtemp(join(tmpdir(), "zcode-adapters-utf8-"));
  try {
    const filePath = join(dir, "chinese.txt");
    const content = "中文测试".repeat(200);
    await writeFile(filePath, content, "utf8");
    const adapter = new NodeFileSystemAdapter();
    for (const maxBytes of [1, 2, 4, 5, 64]) {
      const result = await adapter.readTextFile({ path: filePath, maxBytes });
      assert.equal(result.encoding, "utf8");
      assert.equal(result.truncated, true);
      assert.equal(result.content.includes("\uFFFD"), false, `maxBytes=${maxBytes}`);
      assert.ok(content.startsWith(result.content), `maxBytes=${maxBytes}`);
    }
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
});

test("截断样本编码探测容忍末尾不完整 UTF-8 序列，仍判为 utf8", () => {
  const bytes = Buffer.from("a中文", "utf8");
  const cutAfterLead = bytes.subarray(0, 2);
  assert.equal(detectTextEncoding(cutAfterLead, undefined, { truncated: true }), "utf8");
  // 未告知截断时不能把残缺 UTF-8 当作合法 utf8（旧逻辑会误走 GBK/抛错）。
  assert.notEqual(detectTextEncoding(cutAfterLead), "utf8");
  const decoded = decodeTextBuffer({ buffer: cutAfterLead, truncated: true });
  assert.equal(decoded.encoding, "utf8");
  assert.equal(decoded.content, "a");
  assert.equal(getUtf8CompletionBytes(Buffer.from("中", "utf8").subarray(0, 1)), 2);
});
