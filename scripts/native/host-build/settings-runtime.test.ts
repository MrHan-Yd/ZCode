import assert from "node:assert/strict";
import { mkdtemp, rm } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { tsImport } from "tsx/esm/api";
const options = {
  parentURL: import.meta.url,
  tsconfig: path.join(import.meta.dirname, "tsconfig.json"),
};
const { createNativeSettingService } = (await tsImport(
  "./settings-service.ts",
  options,
)) as typeof import("./settings-service.js");
const { initializeNativeRuntimePreferences, disposeNativeSettingsAndServices } = (await tsImport(
  "./settings-runtime.ts",
  options,
)) as typeof import("./settings-runtime.js");

test("service resource cleanup starts even while committed settings sync is pending", async () => {
  let release!: () => void;
  const pending = new Promise<void>((resolve) => {
    release = resolve;
  });
  let closed = false;
  let servicesStarted = false;
  const disposal = disposeNativeSettingsAndServices(
    {
      beginShutdown() {
        closed = true;
      },
      dispose() {
        return pending;
      },
    },
    async () => {
      servicesStarted = true;
    },
  );
  assert.equal(closed, true);
  assert.equal(servicesStarted, true);
  release();
  await disposal;
  let secondCleanup = false;
  await assert.rejects(
    disposeNativeSettingsAndServices(
      {
        beginShutdown() {},
        async dispose() {
          throw new Error("drain failed");
        },
      },
      async () => {
        secondCleanup = true;
      },
    ),
    /native shutdown cleanup failed/,
  );
  assert.equal(secondCleanup, true);
});

test("cold start synchronizes persisted full IO preferences before exposing sessions", async () => {
  const root = await mkdtemp(path.join(os.tmpdir(), "nd31-runtime-"));
  try {
    const settingsOptions = {
      settingsFile: path.join(root, ".zcode-native", "v2", "setting.json"),
      bootstrapRoot: path.join(root, ".zcode-native"),
      dataBaseDir: path.join(root, "data"),
      userHome: root,
    };
    await createNativeSettingService(settingsOptions).update({
      modelIoFullRetentionEnabled: true,
      askUserQuestionAutoResolutionEnabled: false,
    });
    const restored = createNativeSettingService(settingsOptions);
    const observed: unknown[] = [];
    await initializeNativeRuntimePreferences(restored, async (value) => {
      observed.push(value);
    });
    assert.deepEqual(observed, [
      { modelIoFullRetentionEnabled: true, askUserQuestionAutoResolutionEnabled: false },
    ]);
    await assert.rejects(
      initializeNativeRuntimePreferences(restored, async () => {
        throw new Error("sync unavailable");
      }),
      /sync unavailable/,
    );
    assert.equal((await restored.get()).modelIoFullRetentionEnabled, true);
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});
