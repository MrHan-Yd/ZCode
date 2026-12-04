import assert from "node:assert/strict";
import { mkdtemp, mkdir, readFile, writeFile, rm, symlink, readdir } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { tsImport } from "tsx/esm/api";
import type { NativeSettingsOptions } from "./settings-service.js";
import type { AppSettings } from "@zcode/shared";

const { createNativeSettingService, readNativeSettingsEnvironment } = (await tsImport(
  "./settings-service.ts",
  { parentURL: import.meta.url, tsconfig: path.join(import.meta.dirname, "tsconfig.json") },
)) as typeof import("./settings-service.js");

async function fixture(run: (options: NativeSettingsOptions, root: string) => Promise<void>) {
  const root = await mkdtemp(path.join(os.tmpdir(), "nd31-settings-"));
  const options = {
    settingsFile: path.join(root, "home", ".zcode-native", "v2", "setting.json"),
    bootstrapRoot: path.join(root, "home", ".zcode-native"),
    dataBaseDir: path.join(root, "active", ".zcode-native"),
    userHome: path.join(root, "home"),
  };
  const sentinel = path.join(options.userHome, ".zcode", "v2", "setting.json");
  await mkdir(path.dirname(sentinel), { recursive: true });
  const original = '{"locale":"en-US","httpProxy":"classic.invalid","secret":"sentinel"}';
  await writeFile(sentinel, original);
  try {
    await run(options, root);
    assert.equal(await readFile(sentinel, "utf8"), original);
  } finally {
    await rm(root, { recursive: true, force: true });
  }
}

async function persisted(options: NativeSettingsOptions): Promise<Record<string, unknown>> {
  return JSON.parse(await readFile(options.settingsFile, "utf8"));
}

test("native settings environment is explicit, absolute and never classic HOME", async () => {
  await fixture(async (options) => {
    assert.throws(() => readNativeSettingsEnvironment({}), /NATIVE_SETTINGS_ROOT_INVALID/);
    const env = {
      ZCODE_NATIVE_SETTINGS_FILE: options.settingsFile,
      ZCODE_NATIVE_BOOTSTRAP_ROOT: options.bootstrapRoot,
      ZCODE_DATA_BASE_DIR: options.dataBaseDir,
      ZCODE_NATIVE_USER_HOME: options.userHome,
    };
    assert.deepEqual(readNativeSettingsEnvironment(env), options);
    assert.throws(
      () => readNativeSettingsEnvironment({ ...env, ZCODE_NATIVE_SETTINGS_FILE: "relative.json" }),
      /ROOT_INVALID/,
    );
    assert.throws(
      () =>
        readNativeSettingsEnvironment({
          ...env,
          ZCODE_NATIVE_SETTINGS_FILE: path.join(options.userHome, ".zcode", "v2", "setting.json"),
        }),
      /ROOT_INVALID/,
    );
  });
});

test("get/update/restart isolate defaults, serialize patches, retain unknown compatibility fields", async () => {
  await fixture(async (options) => {
    const service = createNativeSettingService(options);
    assert.equal((await service.get()).locale, "zh-CN");
    await writeFile(
      options.settingsFile,
      JSON.stringify({ ...(await persisted(options)), future: { retained: true } }),
    );
    await Promise.all([
      service.update({ locale: "en-US" }),
      service.update({ keepAwakeWhileRunning: true }),
      service.update({ messageStreamShowTodos: true }),
    ]);
    const snapshot = await createNativeSettingService(options).get();
    assert.equal(snapshot.localePreference, "en-US");
    assert.equal(snapshot.keepAwakeWhileRunning, true);
    assert.equal(snapshot.messageStreamShowTodos, true);
    assert.deepEqual((await persisted(options)).future, { retained: true });
    assert.deepEqual(await readdir(path.dirname(options.settingsFile)), ["setting.json"]);
  });
});

test("public schema rejects illegal patches/null, normalizes empty/auto resets and nullable values", async () => {
  await fixture(async (options) => {
    const service = createNativeSettingService(options);
    await service.update({
      httpProxy: " proxy.invalid:8080 ",
      httpProxyNoProxy: "localhost",
      httpProxyCaCertPath: "cert.pem",
      terminalFontFamily: "Mono",
      shortcutBindings: { send: [] },
    });
    const before = await readFile(options.settingsFile, "utf8");
    for (const patch of [
      { locale: "unknown" },
      { keepAwakeWhileRunning: null },
      { httpProxy: null },
      { shortcutBindings: null },
      { taskAutoArchiveOlderThanDays: 366 },
    ]) {
      await assert.rejects(
        service.update(patch as unknown as Partial<AppSettings>),
        /NATIVE_SETTINGS_INVALID/,
      );
      assert.equal(await readFile(options.settingsFile, "utf8"), before);
    }
    await service.update({
      httpProxy: " ",
      httpProxyNoProxy: "",
      httpProxyCaCertPath: "",
      terminalFontFamily: "",
      integratedTerminalShell: { mode: "auto" },
      gitCommitMessageModelSelection: null,
      shortcutBindings: {},
    });
    const value = await persisted(options);
    for (const key of [
      "httpProxy",
      "httpProxyNoProxy",
      "httpProxyCaCertPath",
      "terminalFontFamily",
      "integratedTerminalShell",
    ])
      assert.equal(key in value, false);
    assert.equal(value.gitCommitMessageModelSelection, null);
    assert.deepEqual(value.shortcutBindings, {});
    await assert.rejects(
      service.update({ dataBaseDir: path.join(options.userHome, "bypass") }),
      /USE_UPDATE_DATA_BASE_DIR/,
    );
  });
});

test("corrupt JSON/schema and symlink settings fail closed without fallback or overwriting", async () => {
  await fixture(async (options, root) => {
    await mkdir(path.dirname(options.settingsFile), { recursive: true });
    const service = createNativeSettingService(options);
    for (const body of ["{broken secret-value", '{"locale":"invalid"}']) {
      await writeFile(options.settingsFile, body);
      await assert.rejects(service.get(), /NATIVE_SETTINGS_INVALID/);
      await assert.rejects(
        service.update({ keepAwakeWhileRunning: true }),
        /NATIVE_SETTINGS_INVALID/,
      );
      assert.equal(await readFile(options.settingsFile, "utf8"), body);
    }
    await rm(options.settingsFile);
    const external = path.join(root, "external.json");
    await writeFile(external, "{}");
    try {
      await symlink(external, options.settingsFile, "file");
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code === "EPERM") return;
      throw error;
    }
    await assert.rejects(service.get(), /SYMLINK/);
    assert.equal(await readFile(external, "utf8"), "{}");
  });
});

test("commit precedes runtime sync; persisted sync failure does not poison write queue", async () => {
  await fixture(async (options) => {
    const observed: Array<{
      askUserQuestionAutoResolutionEnabled: boolean;
      modelIoFullRetentionEnabled: boolean;
    }> = [];
    let fail = true;
    const service = createNativeSettingService({
      ...options,
      async syncRuntimePreferences(value) {
        observed.push(value);
        assert.equal(
          (await persisted(options)).askUserQuestionAutoResolutionEnabled,
          value.askUserQuestionAutoResolutionEnabled,
        );
        if (fail) throw new Error("private-secret");
      },
    });
    await assert.rejects(
      service.update({
        askUserQuestionAutoResolutionEnabled: false,
        modelIoFullRetentionEnabled: true,
      }),
      (error) => {
        assert.equal((error as Error).message, "NATIVE_SETTINGS_SYNC_FAILED: 已保存、同步失败");
        assert.equal((error as NodeJS.ErrnoException).code, "NATIVE_SETTINGS_SYNC_FAILED");
        return true;
      },
    );
    assert.equal((await service.get()).modelIoFullRetentionEnabled, true);
    fail = false;
    await service.update({ askUserQuestionAutoResolutionEnabled: true });
    await service.update({ locale: "en-US" });
    assert.equal(observed.length, 2);
  });
});

test("migration copies native files and credentials, skips symlinks/settings/locks/temp and keeps active root", async () => {
  await fixture(async (options, root) => {
    const source = path.join(options.dataBaseDir, ".zcode");
    const base = path.join(root, "selected");
    const target = path.join(base, ".zcode-native", ".zcode");
    await mkdir(path.join(source, "v2", "sessions"), { recursive: true });
    await mkdir(path.join(target, "v2", "sessions"), { recursive: true });
    await writeFile(path.join(source, "v2", "sessions", "existing.json"), "source");
    await writeFile(path.join(source, "v2", "sessions", "new.json"), "new");
    await writeFile(path.join(source, "v2", "credentials.json"), "native-only");
    for (const name of ["setting.json", "owner.lock", "part.tmp", ".cache.tmp"])
      await writeFile(path.join(source, name), "skip");
    let linked = false;
    try {
      await symlink(options.userHome, path.join(source, "link"), "junction");
      linked = true;
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code !== "EPERM") throw error;
    }
    const service = createNativeSettingService(options);
    await service.updateDataBaseDir(base);
    assert.equal((await persisted(options)).dataBaseDir, base);
    assert.equal(
      await readFile(path.join(target, "v2", "sessions", "existing.json"), "utf8"),
      "source",
    );
    assert.equal(
      await readFile(path.join(target, "v2", "credentials.json"), "utf8"),
      "native-only",
    );
    assert.equal(await readFile(path.join(target, "v2", "sessions", "new.json"), "utf8"), "new");
    assert.deepEqual(await readdir(target), ["v2"]);
    assert.equal(await readFile(path.join(source, "v2", "sessions", "new.json"), "utf8"), "new");
    if (linked) assert.equal((await readdir(target)).includes("link"), false);
    await service.updateDataBaseDir(undefined);
    assert.equal("dataBaseDir" in (await persisted(options)), false);
    assert.equal(
      await readFile(
        path.join(options.bootstrapRoot, ".zcode", "v2", "sessions", "new.json"),
        "utf8",
      ),
      "new",
    );
  });
});

test("migration rejects existing target and active databases without committing a pointer", async () => {
  await fixture(async (options, root) => {
    const service = createNativeSettingService(options);
    await service.get();
    const source = path.join(options.dataBaseDir, ".zcode");
    const base = path.join(root, "selected");
    const target = path.join(base, ".zcode-native", ".zcode");
    await mkdir(source, { recursive: true });
    await mkdir(target, { recursive: true });
    await writeFile(path.join(source, "source.json"), "source");
    await writeFile(path.join(target, "existing.json"), "target");
    await assert.rejects(service.updateDataBaseDir(base), /目标数据目录已有文件/);
    assert.deepEqual(await readdir(target), ["existing.json"]);
    assert.equal("dataBaseDir" in (await persisted(options)), false);
    await rm(target, { recursive: true });
    for (const name of ["history.db", "history.db-wal", "history.db-shm", "unknown.bin"]) {
      await writeFile(path.join(source, name), "SQLite format 3\0payload");
      await assert.rejects(service.updateDataBaseDir(base), /一致性快照/);
      assert.equal("dataBaseDir" in (await persisted(options)), false);
      await rm(path.join(source, name));
    }
  });
});

test("shutdown closes admission, cancels queued writes and drains committed sync", async () => {
  await fixture(async (options, root) => {
    let enter!: () => void;
    let release!: () => void;
    const entered = new Promise<void>((resolve) => {
      enter = resolve;
    });
    const barrier = new Promise<void>((resolve) => {
      release = resolve;
    });
    const service = createNativeSettingService({
      ...options,
      async syncRuntimePreferences() {
        enter();
        await barrier;
      },
    });
    const accepted = service.update({ modelIoFullRetentionEnabled: true });
    await entered;
    const queued = service.update({ locale: "en-US" });
    const queuedFailure = assert.rejects(queued, /NATIVE_SETTINGS_CLOSED/);
    service.beginShutdown();
    let disposed = false;
    const drain = service.dispose().then(() => {
      disposed = true;
    });
    await Promise.resolve();
    assert.equal(disposed, false);
    await assert.rejects(
      service.updateDataBaseDir(path.join(root, "late-target")),
      /NATIVE_SETTINGS_CLOSED/,
    );
    release();
    await accepted;
    await queuedFailure;
    await drain;
    assert.equal((await persisted(options)).locale, "zh-CN");
    assert.equal((await persisted(options)).modelIoFullRetentionEnabled, true);
    assert.equal("dataBaseDir" in (await persisted(options)), false);
  });
});

test("migration validates roots and never commits pointer on failure", async () => {
  await fixture(async (options, root) => {
    const service = createNativeSettingService(options);
    await service.get();
    for (const target of [
      "relative",
      path.join(options.userHome, ".zcode"),
      options.dataBaseDir,
      path.join(options.dataBaseDir, ".zcode", "nested"),
    ]) {
      await assert.rejects(service.updateDataBaseDir(target), /NATIVE_SETTINGS_TARGET_INVALID/);
    }
    const blocked = path.join(root, "blocked");
    await writeFile(blocked, "not-directory");
    await assert.rejects(service.updateDataBaseDir(blocked));
    assert.equal("dataBaseDir" in (await persisted(options)), false);
    await service.update({ messageStreamShowTodos: true });
    assert.equal((await service.get()).messageStreamShowTodos, true);
  });
});
