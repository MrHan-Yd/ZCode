import assert from "node:assert/strict";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import {
  REPLY_LANGUAGE_MAX_LENGTH,
  appSettingsSchema,
  getIncompleteUtf8TailLength,
  getLeadingUtf8ContinuationLength,
  normalizeProjectMemoryMatchKey,
  redactTelemetryText,
  replyLanguageSchema,
  sanitizeProjectMemorySlug,
  trimIncompleteUtf8Tail,
  truncateCodePoints,
  truncateUtf16Safe,
} from "@zcode/shared";
import { createFileService } from "../src/file/fileService.js";
import { normalizeSettingsPatch } from "../src/setting/normalizeSettingsPatch.js";

test("回复语言设置校验：trim、非空、最多 256 字符；损坏值读取时按未设置处理", () => {
  assert.equal(replyLanguageSchema.parse("  简体中文  "), "简体中文");
  assert.equal(replyLanguageSchema.safeParse("").success, false);
  assert.equal(replyLanguageSchema.safeParse("   ").success, false);
  assert.equal(replyLanguageSchema.safeParse("x".repeat(REPLY_LANGUAGE_MAX_LENGTH)).success, true);
  assert.equal(
    replyLanguageSchema.safeParse("x".repeat(REPLY_LANGUAGE_MAX_LENGTH + 1)).success,
    false,
  );
  assert.equal(appSettingsSchema.parse({ replyLanguage: "  " }).replyLanguage, undefined);
  assert.equal(
    appSettingsSchema.parse({ replyLanguage: "x".repeat(REPLY_LANGUAGE_MAX_LENGTH + 1) })
      .replyLanguage,
    undefined,
  );
  assert.equal(normalizeSettingsPatch({ replyLanguage: "  " }).replyLanguage, undefined);
  assert.equal(normalizeSettingsPatch({ replyLanguage: " English " }).replyLanguage, "English");
});

test("UTF-8/UTF-16 截断安全工具不切多字节字符、代理对或破坏文本", () => {
  const chinese = Buffer.from("A中B", "utf8");
  assert.equal(getIncompleteUtf8TailLength(chinese.subarray(0, 2)), 1);
  assert.equal(trimIncompleteUtf8Tail(chinese.subarray(0, 2)).toString("utf8"), "A");
  assert.equal(getIncompleteUtf8TailLength(chinese.subarray(0, 4)), 0);
  assert.equal(getIncompleteUtf8TailLength(chinese.subarray(0, 3)), 2);
  assert.equal(trimIncompleteUtf8Tail(chinese.subarray(0, 3)).toString("utf8"), "A");
  assert.equal(trimIncompleteUtf8Tail(chinese.subarray(0, 4)).toString("utf8"), "A中");
  assert.equal(getLeadingUtf8ContinuationLength(chinese.subarray(2)), 2);

  assert.equal(truncateUtf16Safe("a🚀b", 2), "a");
  assert.equal(truncateUtf16Safe("a🚀b", 3), "a🚀");
  assert.equal(truncateCodePoints("🚀中文", 2), "🚀中");
  const redacted = redactTelemetryText("🚀".repeat(20), { maxLength: 5 });
  assert.equal(redacted, "🚀🚀");
});

test("文件文本读取按字节上限截断时补全/裁掉半个 UTF-8 字符，不输出乱码", async () => {
  const dir = await mkdtemp(join(tmpdir(), "zcode-upstream-utf8-read-"));
  try {
    const filePath = join(dir, "chinese.txt");
    await writeFile(filePath, "中文测试ABC", "utf8");
    const service = createFileService();
    const firstSlice = await service.readTextFile({ path: filePath, length: 2 });
    assert.equal(firstSlice.isBinary, false);
    assert.equal(firstSlice.content.includes("\uFFFD"), false);
    assert.equal(firstSlice.content, "中");
    assert.equal(firstSlice.bytesRead, 3);

    const midSlice = await service.readTextFile({ path: filePath, offset: 1, length: 4 });
    assert.equal(midSlice.content.includes("\uFFFD"), false);
    assert.equal(midSlice.content, "文");

    const whole = await service.readTextFile({ path: filePath });
    assert.equal(whole.content, "中文测试ABC");
    assert.equal(whole.truncated, false);
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
});

test("项目记忆名归一化保留中文，纯符号名称不参与错误匹配", () => {
  assert.equal(sanitizeProjectMemorySlug("我的项目"), "我的项目");
  assert.equal(sanitizeProjectMemorySlug("My Project"), "my-project");
  assert.equal(sanitizeProjectMemorySlug("!!!"), "project");
  assert.equal(normalizeProjectMemoryMatchKey("我的项目"), "我的项目");
  assert.equal(normalizeProjectMemoryMatchKey("!!!"), null);
});
