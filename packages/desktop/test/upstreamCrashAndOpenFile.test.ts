import assert from "node:assert/strict";
import test, { mock } from "node:test";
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

const showMessageBoxCalls: unknown[] = [];
mock.module("electron", {
  namedExports: {
    app: { relaunch() {}, exit() {} },
    dialog: {
      async showMessageBox(_win: unknown, options: unknown) {
        showMessageBoxCalls.push(options);
        return { response: 1 };
      },
    },
  },
});

const {
  AUTO_RELOAD_WINDOW_MS,
  MAX_AUTO_RELOADS_IN_WINDOW,
  handleRendererProcessGone,
  resetCrashRecoveryStateForTests,
} = await import("../src/main/desktopCrashRecovery.js");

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
    "--config",
    "C:/tmp/should-skip.json",
    "--open-workspace",
    "C:/tmp/workspace.json",
    "zcode://oauth/callback?code=1",
    "C:/tmp/a.pdf",
    "/home/me/notes.md",
    "relative/file.txt",
    "C:/tmp/code.ts",
    "C:/tmp/a.pdf",
  ]);
  assert.deepEqual(paths, ["C:/tmp/a.pdf", "/home/me/notes.md"]);
  // `--` 之后的参数均为位置文件参数，不再按开关跳过。
  assert.deepEqual(
    extractOpenAttachmentPathsFromArgs(["zcode.exe", "--", "C:/tmp/after-dash.json"]),
    ["C:/tmp/after-dash.json"],
  );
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

test("渲染进程连续崩溃触发熔断并停止无限 reload，launch-failed 立即熔断", () => {
  resetCrashRecoveryStateForTests();
  showMessageBoxCalls.length = 0;
  let reloadCount = 0;
  const fakeWin = {
    isDestroyed: () => false,
    webContents: {
      id: 42,
      isDestroyed: () => false,
      reload: () => {
        reloadCount += 1;
      },
    },
  } as never;
  const silentLogger = { info() {}, warn() {}, error() {} };

  // 滑动窗口内最多自动 reload MAX_AUTO_RELOADS_IN_WINDOW 次。
  const t0 = 1_000_000;
  for (let attempt = 0; attempt < MAX_AUTO_RELOADS_IN_WINDOW; attempt += 1) {
    assert.equal(
      handleRendererProcessGone(fakeWin, { reason: "crashed", exitCode: 1 }, silentLogger, t0 + attempt * 1000),
      true,
    );
  }
  assert.equal(reloadCount, MAX_AUTO_RELOADS_IN_WINDOW);

  // 超出上限触发熔断：不再自动 reload，转交原生对话框。
  assert.equal(
    handleRendererProcessGone(fakeWin, { reason: "crashed", exitCode: 1 }, silentLogger, t0 + 5_000),
    false,
  );
  assert.equal(reloadCount, MAX_AUTO_RELOADS_IN_WINDOW);
  assert.equal(showMessageBoxCalls.length, 1);

  // 超过滑动窗口后恢复自动 reload 额度，但 launch-failed 始终直接熔断。
  assert.equal(
    handleRendererProcessGone(
      fakeWin,
      { reason: "launch-failed", exitCode: 1 },
      silentLogger,
      t0 + AUTO_RELOAD_WINDOW_MS + 10_000,
    ),
    false,
  );
  assert.equal(reloadCount, MAX_AUTO_RELOADS_IN_WINDOW);
  resetCrashRecoveryStateForTests();
});
