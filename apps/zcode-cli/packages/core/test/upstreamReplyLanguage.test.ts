import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import type { ModelRequest } from "@zcode/contracts";
import { systemReminderAttachmentEntry } from "../src/agent/message-history.js";
import { resolveProjectMemoryRoot } from "../src/memory/project-root.js";
import {
  LANGUAGE_CLEARED_REMINDER,
  buildLanguageReminderBody,
  buildPostCompactLanguageReminderBody,
  buildReplyLanguageAnnouncementBody,
  languageOfReminderBody,
  latestAnnouncedLanguage,
} from "../src/runtime/helpers/runtime-reminders.js";
import {
  completedModelResponse,
  fixtureRuntime,
  permissionTestModel,
  withPermissionTestDirectory,
} from "./upstreamRuntimePermissionFixtures.js";

test("回复语言公告使用官方模板并转义 XML 与控制字符", () => {
  const body = buildLanguageReminderBody("中文 & <English>\n\u2028");
  assert.ok(body.startsWith("# Language\nAlways respond in 中文 &amp; &lt;English&gt;&#10;&#8232;."));
  assert.ok(
    body.includes(
      'Maintain full orthographic correctness for 中文 &amp; &lt;English&gt;&#10;&#8232;, including all required diacritical marks',
    ),
  );
  assert.equal(
    languageOfReminderBody(body),
    "中文 &amp; &lt;English&gt;&#10;&#8232;",
  );
  assert.equal(languageOfReminderBody("not a language reminder"), undefined);
});

test("回复语言只在变化时公告、清空追加清除公告、读取失败跳过、compaction 后重述", () => {
  const entries: ReturnType<typeof systemReminderAttachmentEntry>[] = [];
  const first = buildReplyLanguageAnnouncementBody(entries, "简体中文");
  assert.ok(first);
  entries.push(systemReminderAttachmentEntry("language", first));
  assert.equal(buildReplyLanguageAnnouncementBody(entries, "简体中文"), undefined);
  // 读取失败 / 未读不能当作清空。
  assert.equal(buildReplyLanguageAnnouncementBody(entries, undefined), undefined);
  assert.equal(latestAnnouncedLanguage(entries), "简体中文");
  assert.equal(
    buildPostCompactLanguageReminderBody(entries, []),
    first,
  );
  // 保留段已有公告则不重复。
  assert.equal(buildPostCompactLanguageReminderBody(entries, entries), undefined);

  const cleared = buildReplyLanguageAnnouncementBody(entries, null);
  assert.equal(cleared, LANGUAGE_CLEARED_REMINDER);
  entries.push(systemReminderAttachmentEntry("language", cleared!));
  assert.equal(buildReplyLanguageAnnouncementBody(entries, null), undefined);
  assert.equal(latestAnnouncedLanguage(entries), undefined);
  // 已清除后 compaction 不再重述语言。
  assert.equal(buildPostCompactLanguageReminderBody(entries, []), undefined);

  const next = buildReplyLanguageAnnouncementBody(entries, "English");
  assert.equal(next, buildLanguageReminderBody("English"));
});

test("主线程声明回复语言，subagent 不读取也不注入", async () => {
  await withPermissionTestDirectory(async (directory) => {
    const requests: ModelRequest[] = [];
    const model = permissionTestModel((request) => {
      requests.push(request);
      return completedModelResponse("ok");
    });
    let reads = 0;
    const fixture = fixtureRuntime({
      directory,
      model,
      readReplyLanguage: async () => {
        reads += 1;
        return "日本語";
      },
    });
    try {
      await fixture.runtime.executeTurn("hello");
      assert.equal(reads, 1);
      const serialized = JSON.stringify(requests[0]?.messages ?? []);
      assert.ok(serialized.includes("Always respond in 日本語"));
      // 第二轮语言未变，不重复公告。
      await fixture.runtime.executeTurn("again");
      assert.equal(reads, 2);
      const second = JSON.stringify(requests[1]?.messages ?? []);
      assert.equal(second.split("Always respond in 日本語").length - 1, 1);
    } finally {
      fixture.runtime.beginShutdown();
    }
  });

  await withPermissionTestDirectory(async (directory) => {
    const requests: ModelRequest[] = [];
    const model = permissionTestModel((request) => {
      requests.push(request);
      return completedModelResponse("ok");
    });
    let reads = 0;
    const fixture = fixtureRuntime({
      directory,
      model,
      config: { taskType: "subagent_child" },
      readReplyLanguage: async () => {
        reads += 1;
        return "English";
      },
    });
    try {
      await fixture.runtime.executeTurn("child");
      assert.equal(reads, 0);
      assert.equal(
        JSON.stringify(requests[0]?.messages ?? []).includes("Always respond in English"),
        false,
      );
    } finally {
      fixture.runtime.beginShutdown();
    }
  });
});

test("中文项目记忆目录 slug 保留中文，并在旧版 project-<hash> 目录存在时保持升级兼容", () => {
  const storageRoot = mkdtempSync(join(tmpdir(), "zcode-memory-root-"));
  try {
    const workspacePath = join(storageRoot, "projects", "中文项目");
    const preferred = resolveProjectMemoryRoot({
      cliStorageRoot: storageRoot,
      workspacePath,
    });
    assert.ok(preferred.includes("中文项目-"));
    assert.ok(!preferred.includes("project-"));

    // 模拟 4.1.6 老版本已写入的 project-<hash>/memory 目录：升级后必须继续复用，不静默丢记忆。
    const hash = preferred.match(/中文项目-([0-9a-f]{16})/)?.[1];
    assert.ok(hash);
    const legacyDir = join(storageRoot, "memories", "projects", `project-${hash}`, "memory");
    mkdirSync(legacyDir, { recursive: true });
    assert.equal(
      resolveProjectMemoryRoot({ cliStorageRoot: storageRoot, workspacePath }),
      legacyDir,
    );

    const ascii = resolveProjectMemoryRoot({
      cliStorageRoot: storageRoot,
      workspacePath: join(storageRoot, "projects", "My Project"),
    });
    assert.ok(ascii.includes("my-project-"));
  } finally {
    rmSync(storageRoot, { recursive: true, force: true });
  }
});
