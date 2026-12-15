import assert from "node:assert/strict";
import test from "node:test";
import {
  createChatComposerAttachment,
  isMediaChatComposerAttachment,
  MAX_CHAT_ATTACHMENTS,
  normalizeComposerMimeType,
  serializeChatComposerAttachment,
  type ChatComposerAttachment,
} from "../src/lib/chatAttachments.js";
import { buildAssistantPreviewCardsFromReferences } from "../src/lib/assistantPreviewCards.js";
import { projectAssistantCodeComments } from "../src/lib/assistantCodeComment.js";

test("会话附件上限为 10", () => {
  assert.equal(MAX_CHAT_ATTACHMENTS, 10);
});

test("历史或队列恢复的 .ts 附件仍按扩展名纠正 video/* 类型", () => {
  assert.equal(
    normalizeComposerMimeType("video/mp2t", "restored.ts"),
    "application/octet-stream",
  );
  assert.equal(
    normalizeComposerMimeType("VIDEO/MP2T; charset=utf-8", "a.mts"),
    "application/octet-stream",
  );
  assert.equal(
    normalizeComposerMimeType("application/pdf; charset=binary", "a.pdf"),
    "application/pdf",
  );
  assert.equal(normalizeComposerMimeType("video/mp4", "clip.mp4"), "video/mp4");
});

test(".ts/.mts/.cts 附件遇到浏览器 video/* 类型时按文件附件处理", async () => {
  const urlApi = URL as typeof URL & {
    createObjectURL?: (blob: Blob) => string;
    revokeObjectURL?: (url: string) => void;
  };
  const originalCreate = urlApi.createObjectURL;
  if (typeof urlApi.createObjectURL !== "function") {
    urlApi.createObjectURL = () => "blob:upstream-attachment";
  }
  try {
    for (const filename of ["sample.ts", "module.mts", "legacy.cts"]) {
      const attachment = createChatComposerAttachment(
        new File(["export const value = 1;\n"], filename, { type: "video/mp2t" }),
      );
      assert.equal(attachment.mimeType.startsWith("video/"), false, filename);
      assert.equal(isMediaChatComposerAttachment(attachment), false, filename);
      const serialized = await serializeChatComposerAttachment(attachment);
      assert.equal(serialized.kind, "file", filename);
      assert.equal(
        serialized.kind === "file" && serialized.mimeType?.startsWith("video/"),
        false,
        filename,
      );
    }
    const video: ChatComposerAttachment = createChatComposerAttachment(
      new File(["video"], "clip.mp4", { type: "video/mp4" }),
    );
    assert.equal(video.mimeType, "video/mp4");
    assert.equal(isMediaChatComposerAttachment(video), true);
  } finally {
    if (originalCreate === undefined) {
      Reflect.deleteProperty(urlApi, "createObjectURL");
    } else {
      urlApi.createObjectURL = originalCreate;
    }
  }
});

test("本机链接紧跟中文标点只取网址，external localhost 子域不出卡", () => {
  const cards = buildAssistantPreviewCardsFromReferences(
    "看下 面板（http://127.0.0.1:8000/admin）里给模型的结果，再看 http://localhost.example.com/x。",
    "/workspace",
    [],
  );
  const websiteCards = cards.filter((card) => card.type === "website");
  assert.equal(websiteCards.length, 1);
  const card = websiteCards[0];
  assert.ok(card);
  if (card.type !== "website") return;
  assert.equal(card.url, "http://127.0.0.1:8000/admin");
  assert.equal(card.title, "admin");

  const boundary = buildAssistantPreviewCardsFromReferences(
    "打开 http://127.0.0.1:8000/report.html【新窗口】和 http://localhost:3000/「入口」。",
    "/workspace",
    [],
  );
  assert.deepEqual(
    boundary
      .filter((card) => card.type === "website")
      .map((card) => (card.type === "website" ? card.url : "")),
    ["http://localhost:3000/", "http://127.0.0.1:8000/report.html"],
  );
});

test("code-comment 兼容单/三冒号与弯引号，错位弯引号跨行不吞后文", () => {
  for (const directive of [
    ':code-comment{title="单冒号" body="正文" file="src/a.ts" start="2" end="3"}',
    ':::code-comment{title="三冒号" body="正文" file="src/a.ts" start="2" end="3"}',
    "::code-comment{title=“弯引号 标题” body=“正文” file=“src/a.ts”}",
  ]) {
    const projected = projectAssistantCodeComments(directive, { streaming: false });
    assert.equal(projected.comments.length, 1, directive);
    assert.equal(projected.visibleText.trim(), "");
    assert.equal(projected.comments[0]?.body, "正文");
  }

  const broken = projectAssistantCodeComments(
    "审查前文 ::code-comment{title=“错位引号\n后面正文仍然显示",
    { streaming: true },
  );
  assert.equal(broken.comments.length, 0);
  assert.ok(broken.visibleText.includes("后面正文仍然显示"));

  const fourColon = projectAssistantCodeComments(
    '::::code-comment{title="四冒号" body="正文" file="a.ts"}',
    { streaming: false },
  );
  assert.equal(fourColon.comments.length, 0);
  assert.ok(fourColon.visibleText.includes("::::code-comment"));
});
