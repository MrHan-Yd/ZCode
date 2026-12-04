import { randomUUID } from "node:crypto";
import { mkdir, open, readFile, rename, rm, stat } from "node:fs/promises";
import path from "node:path";
import type { ISettingService } from "@zcode/services";
import { appSettingsPatchSchema, appSettingsSchema, type AppSettings } from "@zcode/shared";
import {
  assertNoSymlinks,
  copyNativeData,
  isInside,
  nativeSettingsError,
  validateNativeTarget,
} from "./settings-paths.js";

interface RuntimePreferences {
  askUserQuestionAutoResolutionEnabled: boolean;
  modelIoFullRetentionEnabled: boolean;
}

export interface NativeSettingsOptions {
  settingsFile: string;
  bootstrapRoot: string;
  dataBaseDir: string;
  userHome: string;
  syncRuntimePreferences?: (preferences: RuntimePreferences) => Promise<void>;
}

export function readNativeSettingsEnvironment(
  env: Record<string, string | undefined>,
): NativeSettingsOptions {
  const options = {
    settingsFile: env.ZCODE_NATIVE_SETTINGS_FILE?.trim() ?? "",
    bootstrapRoot: env.ZCODE_NATIVE_BOOTSTRAP_ROOT?.trim() ?? "",
    dataBaseDir: env.ZCODE_DATA_BASE_DIR?.trim() ?? "",
    userHome: env.ZCODE_NATIVE_USER_HOME?.trim() ?? "",
  };
  if (
    Object.values(options).some((value) => !path.isAbsolute(value)) ||
    !isInside(options.settingsFile, options.bootstrapRoot) ||
    [options.settingsFile, options.bootstrapRoot, options.dataBaseDir].some((value) =>
      isInside(value, path.join(options.userHome, ".zcode")),
    )
  ) {
    throw nativeSettingsError("NATIVE_SETTINGS_ROOT_INVALID");
  }
  return options;
}

function normalizeNativePatch(input: Partial<AppSettings>): Partial<AppSettings> {
  if (!input || typeof input !== "object" || Array.isArray(input))
    throw nativeSettingsError("NATIVE_SETTINGS_INVALID");
  const patch = { ...input };
  // normalizeSettingsPatch 未公开导出；这里仅保持当前公开 schema 所需的 locale/空串/auto reset 语义，null 不作通用删除。
  if (typeof patch.locale === "string" && !("localePreference" in patch))
    patch.localePreference = patch.locale;
  for (const key of [
    "terminalFontFamily",
    "httpProxy",
    "httpProxyNoProxy",
    "httpProxyCaCertPath",
    "zcodeEndpointOrigin",
    "providerFamilyDomain",
  ] as const) {
    if (typeof patch[key] === "string") {
      const value = patch[key].trim();
      Object.assign(patch, { [key]: value || undefined });
    }
  }
  if (patch.integratedTerminalShell?.mode === "auto") patch.integratedTerminalShell = undefined;
  return patch;
}

function validateSettings(raw: unknown): AppSettings {
  const parsed = appSettingsSchema.safeParse(raw);
  if (!parsed.success) throw nativeSettingsError("NATIVE_SETTINGS_INVALID");
  return parsed.data;
}

async function atomicWrite(
  file: string,
  value: Record<string, unknown>,
  signal: AbortSignal,
): Promise<void> {
  signal.throwIfAborted();
  await assertNoSymlinks(file);
  await mkdir(path.dirname(file), { recursive: true });
  const temporary = path.join(path.dirname(file), `.setting.${randomUUID()}.tmp`);
  try {
    const handle = await open(temporary, "wx", 0o600);
    try {
      await handle.writeFile(`${JSON.stringify(value, null, 2)}\n`, "utf8");
      await handle.sync();
    } finally {
      await handle.close();
    }
    await assertNoSymlinks(file);
    signal.throwIfAborted();
    await rename(temporary, file);
  } finally {
    await rm(temporary, { force: true });
  }
}

export interface NativeSettingService extends ISettingService {
  beginShutdown(): void;
  dispose(): Promise<void>;
}

/** 单窗口 native AppSettings owner；所有读取、初始化、补丁和迁移提交经过同一串行队列。 */
export function createNativeSettingService(options: NativeSettingsOptions): NativeSettingService {
  readNativeSettingsEnvironment({
    ZCODE_NATIVE_SETTINGS_FILE: options.settingsFile,
    ZCODE_NATIVE_BOOTSTRAP_ROOT: options.bootstrapRoot,
    ZCODE_DATA_BASE_DIR: options.dataBaseDir,
    ZCODE_NATIVE_USER_HOME: options.userHome,
  });
  const lifecycle = new AbortController();
  let queue: Promise<unknown> = Promise.resolve();
  const assertWritable = () => lifecycle.signal.throwIfAborted();
  const enqueue = <T>(operation: () => Promise<T>): Promise<T> => {
    if (lifecycle.signal.aborted) return Promise.reject(lifecycle.signal.reason);
    const run = async () => {
      assertWritable();
      return operation();
    };
    const next = queue.then(run, run);
    queue = next.catch(() => {});
    return next;
  };
  const read = async (): Promise<{ raw: Record<string, unknown>; settings: AppSettings }> => {
    await assertNoSymlinks(options.settingsFile);
    let raw: unknown;
    try {
      const text = await readFile(options.settingsFile, "utf8");
      try {
        raw = JSON.parse(text);
      } catch {
        throw nativeSettingsError("NATIVE_SETTINGS_INVALID");
      }
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code !== "ENOENT") throw error;
      const settings = validateSettings({});
      await atomicWrite(options.settingsFile, { ...settings }, lifecycle.signal);
      return { raw: { ...settings }, settings };
    }
    if (!raw || typeof raw !== "object" || Array.isArray(raw))
      throw nativeSettingsError("NATIVE_SETTINGS_INVALID");
    return { raw: raw as Record<string, unknown>, settings: validateSettings(raw) };
  };
  const commit = async (raw: Record<string, unknown>, settings: AppSettings) => {
    // schema 负责已知字段，未知兼容字段仍保留；可选字段 reset 必须删除，不能被旧 raw 回填。
    const value: Record<string, unknown> = { ...raw, ...settings };
    const known = appSettingsPatchSchema.shape;
    for (const key of Object.keys(known)) if (!(key in settings)) delete value[key];
    await atomicWrite(options.settingsFile, value, lifecycle.signal);
  };
  const beginShutdown = () => {
    // RPC PromiseCancel 不会传到服务方法；Host owner 必须自己关写门禁并拒绝迟到提交。
    if (!lifecycle.signal.aborted) lifecycle.abort(nativeSettingsError("NATIVE_SETTINGS_CLOSED"));
  };
  return {
    beginShutdown,
    async dispose() {
      beginShutdown();
      await queue;
    },
    get: () => enqueue(async () => (await read()).settings),
    update: (patch, expectedAccountSettings) =>
      enqueue(async () => {
        if (patch && Object.hasOwn(patch, "dataBaseDir"))
          throw nativeSettingsError("NATIVE_SETTINGS_USE_UPDATE_DATA_BASE_DIR");
        const parsed = appSettingsPatchSchema.safeParse(normalizeNativePatch(patch));
        if (!parsed.success) throw nativeSettingsError("NATIVE_SETTINGS_INVALID");
        const { raw, settings } = await read();
        if (expectedAccountSettings) {
          const expected = appSettingsPatchSchema.safeParse(expectedAccountSettings);
          if (
            !expected.success ||
            settings.providerFamilyDomain !== expected.data.providerFamilyDomain ||
            JSON.stringify(settings.providerFamilyConnectionSelections ?? {}) !==
              JSON.stringify(expected.data.providerFamilyConnectionSelections ?? {})
          ) {
            throw nativeSettingsError("NATIVE_SETTINGS_ACCOUNT_CHANGED");
          }
        }
        const merged = validateSettings({ ...settings, ...parsed.data });
        merged.recentProjects = [...new Set(merged.recentProjects)].slice(0, 10);
        await commit(raw, merged);
        if (
          options.syncRuntimePreferences &&
          (Object.hasOwn(patch, "askUserQuestionAutoResolutionEnabled") ||
            Object.hasOwn(patch, "modelIoFullRetentionEnabled"))
        ) {
          const saved = (await read()).settings;
          try {
            await options.syncRuntimePreferences({
              askUserQuestionAutoResolutionEnabled:
                saved.askUserQuestionAutoResolutionEnabled !== false,
              modelIoFullRetentionEnabled: saved.modelIoFullRetentionEnabled === true,
            });
          } catch {
            throw nativeSettingsError(
              "NATIVE_SETTINGS_SYNC_FAILED",
              "NATIVE_SETTINGS_SYNC_FAILED: 已保存、同步失败",
            );
          }
        }
      }),
    updateDataBaseDir: (newDir) =>
      enqueue(async () => {
        if (newDir != null && typeof newDir !== "string")
          throw nativeSettingsError("NATIVE_SETTINGS_TARGET_INVALID");
        const base = newDir?.trim() || undefined;
        const source = path.join(options.dataBaseDir, ".zcode");
        const target = base
          ? validateNativeTarget(base, source, options.userHome)
          : path.join(options.bootstrapRoot, ".zcode");
        const { raw, settings } = await read();
        await copyNativeData(source, target, lifecycle.signal);
        assertWritable();
        // 复制成功后才提交用户 base 指针；当前 Node 的 dataBaseDir 固定到进程结束，不热切。
        await commit(raw, validateSettings({ ...settings, dataBaseDir: base }));
      }),
    ensureDefaultProject: (home) =>
      enqueue(async () => {
        if (!path.isAbsolute(home)) throw nativeSettingsError("NATIVE_SETTINGS_TARGET_INVALID");
        const project = path.join(home, "ZCodeProject");
        await assertNoSymlinks(project);
        let existed = true;
        try {
          await stat(project);
        } catch (error) {
          if ((error as NodeJS.ErrnoException).code !== "ENOENT") throw error;
          existed = false;
        }
        await mkdir(project, { recursive: true });
        return { path: project, created: !existed };
      }),
  };
}
