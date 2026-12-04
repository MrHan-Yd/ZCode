import { access, readdir } from "node:fs/promises";
import { createRequire } from "node:module";
import os from "node:os";
import path from "node:path";

const require = createRequire(import.meta.url);
const { chromium } = require("playwright-core");

// ND31 只消费原生入口在启动时冻结的环境偏好；保留软件渲染，不影响 MyGo GPU。
export function browserChromiumLaunchArgs(env = process.env) {
  return env.ZCODE_NATIVE_CHROMIUM_HARDWARE_ACCELERATION_ENABLED === "0"
    ? ["--disable-gpu", "--disable-gpu-compositing"]
    : [];
}

// 浏览器需要真实合成器输出 screencast，优先完整 Chromium，其次 headless shell。
// Office 侧偏好 headless shell；两者的优先级不能混用。
export async function findBrowserChromium() {
  if (process.env.ZCODE_BROWSER_CHROMIUM_PATH) {
    await access(process.env.ZCODE_BROWSER_CHROMIUM_PATH);
    return process.env.ZCODE_BROWSER_CHROMIUM_PATH;
  }
  const defaults =
    process.platform === "win32"
      ? path.join(os.homedir(), "AppData/Local/ms-playwright")
      : process.platform === "darwin"
        ? path.join(os.homedir(), "Library/Caches/ms-playwright")
        : path.join(os.homedir(), ".cache/ms-playwright");
  const cache = process.env.PLAYWRIGHT_BROWSERS_PATH || defaults;
  const suffixes =
    process.platform === "win32"
      ? ["chrome-win64/chrome.exe", "chrome-headless-shell-win64/chrome-headless-shell.exe"]
      : process.platform === "darwin"
        ? [
            "chrome-mac/Chromium.app/Contents/MacOS/Chromium",
            "chrome-headless-shell-mac-arm64/chrome-headless-shell",
            "chrome-headless-shell-mac-x64/chrome-headless-shell",
          ]
        : ["chrome-linux/chrome", "chrome-headless-shell-linux64/chrome-headless-shell"];
  const folders = (await readdir(cache).catch(() => []))
    .filter((name) => name.startsWith("chromium"))
    .sort()
    .reverse();
  for (const folder of folders) {
    for (const suffix of suffixes) {
      const executable = path.join(cache, folder, suffix);
      try {
        await access(executable);
        return executable;
      } catch {
        /* 继续已安装版本。 */
      }
    }
  }
  const executable = chromium.executablePath();
  await access(executable);
  return executable;
}
