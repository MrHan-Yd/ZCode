import assert from "node:assert/strict";
import test from "node:test";
import { REPLY_LANGUAGE_MAX_LENGTH, TID_SETTINGS_REPLY_LANGUAGE_INPUT } from "@zcode/shared";
import type { ProjectMemoryWorkspaceSummary } from "@zcode/services";
import enUS from "../src/i18n/locales/en-US.js";
import zhCN from "../src/i18n/locales/zh-CN.js";
import {
  buildWorkspaceMemoryDisplayMetadata,
  resolveMemoryDisplayWorkspaces,
} from "../src/settings/memoryWorkspaceDisplay.js";

function memoryWorkspace(id: string, label: string, updatedAt: number): ProjectMemoryWorkspaceSummary {
  return {
    id,
    label,
    updatedAt,
    files: [
      {
        name: "MEMORY.md",
        path: `/memories/${id}/memory/MEMORY.md`,
        kind: "index",
        size: 10,
        updatedAt,
      },
    ],
  };
}

test("回复语言设置文案、上限与输入框测试 ID 与官方语义一致", () => {
  assert.equal(REPLY_LANGUAGE_MAX_LENGTH, 256);
  assert.equal(TID_SETTINGS_REPLY_LANGUAGE_INPUT, "settings-reply-language-input");
  assert.equal(zhCN["settings.replyLanguage"], "回复语言");
  assert.match(zhCN["settings.replyLanguageLocalOnly"] ?? "", /本地桌面端/);
  assert.equal(enUS["settings.replyLanguage"], "Reply language");
  assert.match(enUS["settings.replyLanguageLocalOnly"] ?? "", /local desktop/i);
});

test("设置页按 Unicode 项目名匹配记忆目录，通用/歧义 key 不误分配到其它项目", () => {
  const metadata = buildWorkspaceMemoryDisplayMetadata(["我的项目", "另一个项目"]);
  assert.equal(metadata.displayNameBySlug.get("我的项目"), "我的项目");
  assert.equal(metadata.displayNameBySlug.get("另一个项目"), "另一个项目");
  assert.equal(metadata.displayNameBySlug.get("project"), undefined);

  const workspaces = [
    memoryWorkspace("另一个项目-0123456789abcdef", "另一个项目", 10),
    memoryWorkspace("我的项目-aaaaaaaaaaaaaaaa", "我的项目", 20),
    memoryWorkspace("project-bbbbbbbbbbbbbbbb", "project", 30),
  ];
  const resolved = resolveMemoryDisplayWorkspaces(workspaces, ["我的项目", "另一个项目"]);
  assert.deepEqual(
    resolved.map((workspace) => workspace.label),
    ["我的项目", "另一个项目", "project"],
  );
  assert.equal(resolved[2]?.id, "project-bbbbbbbbbbbbbbbb");

  const ambiguous = resolveMemoryDisplayWorkspaces(
    [memoryWorkspace("my-project-cccccccccccccccc", "my-project", 1)],
    ["My Project", "my-project"],
  );
  assert.equal(ambiguous[0]?.label, "my-project");
});
