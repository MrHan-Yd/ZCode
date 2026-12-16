import assert from "node:assert/strict";
import test from "node:test";
import { normalizeRuntimeProcessEnv } from "../src/runtime-tools/runtimeCommandEnv.js";

test("Linux 子进程环境把 PATH/Path 变体归一成唯一大写 PATH", () => {
  const normalized = normalizeRuntimeProcessEnv(
    {
      PATH: "/usr/bin",
      Path: "/opt/homebrew/bin:/usr/bin",
      HOME: "/home/user",
      LANG: "zh_CN.UTF-8",
      DROPPED_UNDEFINED: undefined,
    },
    "linux",
  );
  assert.equal(normalized.PATH, "/opt/homebrew/bin:/usr/bin");
  assert.equal(normalized.Path, undefined);
  assert.equal(normalized.HOME, "/home/user");
  assert.equal(normalized.LANG, "zh_CN.UTF-8");
  assert.equal("DROPPED_UNDEFINED" in normalized, false);
});

test("Windows 继续大小写无关归一 PATH，后出现值优先", () => {
  const normalized = normalizeRuntimeProcessEnv(
    {
      Path: "C:\\Windows\\System32",
      PATH: "C:\\Tools",
      USERPROFILE: "C:\\Users\\demo",
    },
    "win32",
  );
  assert.equal(normalized.PATH, "C:\\Tools");
  assert.equal(normalized.Path, undefined);
  assert.equal(normalized.USERPROFILE, "C:\\Users\\demo");
});

test("没有 PATH 时不凭空注入 PATH", () => {
  const normalized = normalizeRuntimeProcessEnv({ HOME: "/home/user" }, "linux");
  assert.equal("PATH" in normalized, false);
});
