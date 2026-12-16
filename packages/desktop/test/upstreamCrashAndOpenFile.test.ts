import assert from "node:assert/strict";
import test from "node:test";
import {
  buildRendererCrashInfo,
  isRecoverableRendererCrash,
  normalizeRendererCrashReason,
} from "@zcode/shared";
import {
  createDeepLinkSingleInstanceData,
  extractOpenAttachmentPathsFromArgs,
  extractOpenAttachmentPathsFromSingleInstanceData,
  hasAttachmentFileAssociationExtension,
} from "../src/main/desktopDeepLinkUrl.js";

test("崩溃信息识别：clean-exit 与 killed(0) 不算崩溃，其它异常退出需恢复提示", () => {
  assert.equal(isRecoverableRendererCrash({ reason: "clean-exit", exitCode: 0 }), false);
  assert.equal(isRecoverableRendererCrash({ reason: "killed", exitCode: 0 }), false);
  assert.equal(isRecoverableRendererCrash({ reason: "killed", exitCode: 9 }), true);
  assert.equal(isRecoverableRendererCrash({ reason: "crashed", exitCode: 1 }), true);
  assert.equal(isRecoverableRendererCrash({ reason: "oom" }), true);
});

test("崩溃原因归一化与信息构造保留退出码", () => {
  assert.equal(normalizeRendererCrashReason("oom"), "oom");
  assert.equal(normalizeRendererCrashReason("something-new"), "unknown");
  const info = buildRendererCrashInfo({ reason: "crashed", exitCode: 139, at: 123 });
  assert.deepEqual(info, { reason: "crashed", exitCode: 139, at: 123 });
});

test("系统打开文件参数只接受登记扩展名的绝对路径并跳过开关与 deep link", () => {
  assert.equal(hasAttachmentFileAssociationExtension("C:/tmp/a.PNG"), true);
  assert.equal(hasAttachmentFileAssociationExtension("C:/tmp/a.ts"), false);
  const paths = extractOpenAttachmentPathsFromArgs([
    "zcode.exe",
    "--flag",
    "zcode://oauth/callback?code=1",
    "C:/tmp/a.pdf",
    "/home/me/notes.md",
    "relative/file.txt",
    "C:/tmp/code.ts",
    "C:/tmp/a.pdf",
  ]);
  assert.deepEqual(paths, ["C:/tmp/a.pdf", "/home/me/notes.md"]);
});

test("second-instance 预解析的附件路径同样经过白名单校验", () => {
  const data = createDeepLinkSingleInstanceData([
    "zcode.exe",
    "C:/tmp/image.png",
    "zcode://workspace/open?path=C:/repo",
  ]);
  assert.deepEqual(extractOpenAttachmentPathsFromSingleInstanceData(data), ["C:/tmp/image.png"]);
  assert.deepEqual(
    extractOpenAttachmentPathsFromSingleInstanceData({
      openAttachmentPaths: ["C:/tmp/a.ts", "C:/tmp/doc.docx"],
    }),
    ["C:/tmp/doc.docx"],
  );
  assert.equal(extractOpenAttachmentPathsFromSingleInstanceData(null), null);
});
