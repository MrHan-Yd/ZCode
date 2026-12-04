// 浏览器设置与数据：清缓存/清全部、证书模式、Chrome Cookie 导入。
import { cp, mkdir, mkdtemp, rm, stat } from "node:fs/promises";
import { createRequire } from "node:module";
import os from "node:os";
import path from "node:path";

import { browserChromiumLaunchArgs, findBrowserChromium } from "./chromium.mjs";

const require = createRequire(import.meta.url);
const { chromium } = require("playwright-core");

async function exists(target) {
  try {
    await stat(target);
    return true;
  } catch {
    return false;
  }
}

function emptyLocalStorage() {
  return { originsImported: 0, entriesImported: 0, originsSkipped: 0, originsFailed: 0 };
}

function chromeProfileDir() {
  if (process.env.ZCODE_CHROME_PROFILE_DIR) return process.env.ZCODE_CHROME_PROFILE_DIR;
  if (process.platform === "win32") {
    const base = process.env.LOCALAPPDATA || path.join(os.homedir(), "AppData", "Local");
    return path.join(base, "Google", "Chrome", "User Data", "Default");
  }
  if (process.platform === "darwin") {
    return path.join(os.homedir(), "Library", "Application Support", "Google", "Chrome", "Default");
  }
  return path.join(os.homedir(), ".config", "google-chrome", "Default");
}

async function chromeCookieFile(profile) {
  const network = path.join(profile, "Network", "Cookies");
  if (await exists(network)) return network;
  const legacy = path.join(profile, "Cookies");
  return (await exists(legacy)) ? legacy : "";
}

function normalizeCookie(cookie) {
  const out = {
    name: cookie.name,
    value: cookie.value,
    domain: cookie.domain,
    path: cookie.path || "/",
    secure: cookie.secure === true,
    httpOnly: cookie.httpOnly === true,
  };
  if (Number.isFinite(cookie.expires) && cookie.expires > 0) out.expires = cookie.expires;
  if (["Strict", "Lax", "None"].includes(cookie.sameSite)) out.sameSite = cookie.sameSite;
  return out;
}

export async function clearCache(engine) {
  for (const tab of engine.tabsList) {
    await tab.session.send("Network.clearBrowserCache").catch(() => {});
    try {
      const origin = new URL(tab.page.url()).origin;
      await tab.session
        .send("Storage.clearDataForOrigin", {
          origin,
          storageTypes: "cache_storage,service_workers,shader_cache",
        })
        .catch(() => {});
    } catch {
      /* about:blank 等没有 origin。 */
    }
  }
  return { success: true };
}

export async function clearAll(engine) {
  await engine.reset();
  await rm(engine.profileDir, { recursive: true, force: true });
  return { success: true };
}

export async function setCertificateMode(engine, mode) {
  if (mode !== "system" && mode !== "accept-all") {
    return { success: false, error: "unknown_certificate_mode" };
  }
  await engine.reset();
  engine.certMode = mode;
  return { success: true };
}

// 用同一用户身份的 Chromium 读取 Chrome Cookie 数据库副本，让 Chromium 自己完成
// DPAPI/系统密钥解密；原始 profile 只读，副本导入后立即删除。
export async function importChromeCookies(engine) {
  const profile = chromeProfileDir();
  const cookieFile = await chromeCookieFile(profile);
  if (!cookieFile) {
    return {
      success: false,
      cookies: { imported: 0, skipped: 0, failed: 0 },
      localStorage: emptyLocalStorage(),
      error: "chrome_profile_not_found",
    };
  }
  const userData = path.dirname(profile);
  const localState = path.join(userData, "Local State");
  const temp = await mkdtemp(path.join(os.tmpdir(), "zcode-chrome-import-"));
  let cookies = [];
  try {
    if (await exists(localState))
      await cp(localState, path.join(temp, "Local State")).catch(() => {});
    await mkdir(path.join(temp, "Default", "Network"), { recursive: true });
    await cp(cookieFile, path.join(temp, "Default", "Network", "Cookies"));
    for (const suffix of ["-wal", "-shm"]) {
      const source = cookieFile + suffix;
      if (await exists(source))
        await cp(source, path.join(temp, "Default", "Network", "Cookies" + suffix)).catch(() => {});
    }
    const context = await chromium.launchPersistentContext(temp, {
      headless: true,
      executablePath: await findBrowserChromium(),
      viewport: null,
      args: browserChromiumLaunchArgs(),
    });
    try {
      await new Promise((resolve) => setTimeout(resolve, 300));
      cookies = await context.cookies();
    } finally {
      await context.close().catch(() => {});
    }
  } catch {
    return {
      success: false,
      cookies: { imported: 0, skipped: 0, failed: 0 },
      localStorage: emptyLocalStorage(),
      error: "chrome_profile_locked",
    };
  } finally {
    await rm(temp, { recursive: true, force: true });
  }
  if (cookies.length === 0) {
    return {
      success: false,
      cookies: { imported: 0, skipped: 0, failed: 0 },
      localStorage: emptyLocalStorage(),
      error: "chrome_cookie_protection_unsupported",
    };
  }
  await engine.start();
  let imported = 0;
  let failed = 0;
  for (const cookie of cookies) {
    try {
      await engine.context.addCookies([normalizeCookie(cookie)]);
      imported += 1;
    } catch {
      failed += 1;
    }
  }
  return {
    success: imported > 0,
    cookies: { imported, skipped: cookies.length - imported - failed, failed },
    localStorage: emptyLocalStorage(),
    ...(imported > 0 ? {} : { error: "chrome_data_import_failed" }),
  };
}
