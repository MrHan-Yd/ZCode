import assert from "node:assert/strict";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { ZCodeAgentProcessManager } from "../src/zcode-agent/zcodeAgentProcessManager.js";
import type { ZCodeAgentStorageStartupSnapshot } from "../src/zcode-agent/zcodeAgent.js";

const FAKE_AGENT_SOURCE = `
import { appendFileSync } from "node:fs";
appendFileSync(process.env.ZCODE_TEST_AGENT_MARKER, "spawn\\n");
const params = {
  schemaVersion: 1,
  attemptId: "attempt-1",
  databaseId: "db-1",
  databaseKind: "session",
  sequence: 1,
  phase: "failed",
  elapsedMs: 0,
  errorCode: "lock_timeout",
};
process.stdout.write(JSON.stringify({ method: "startup/storageState", params }) + "\\n");
process.stdin.resume();
`;

const delay = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

async function waitForSpawnCount(marker: string, expected: number): Promise<void> {
  const deadline = Date.now() + 5_000;
  while (Date.now() < deadline) {
    let count = 0;
    try {
      count = readFileSync(marker, "utf8")
        .split("\n")
        .filter((line) => line.length > 0).length;
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code !== "ENOENT") throw error;
    }
    if (count >= expected) return;
    await delay(20);
  }
  throw new Error(`fake agent 没有启动到 ${expected} 次`);
}

async function waitFor(condition: () => boolean): Promise<void> {
  const deadline = Date.now() + 5_000;
  while (Date.now() < deadline) {
    if (condition()) return;
    await delay(20);
  }
  throw new Error("条件在 5s 内未满足");
}

/**
 * 回归：一次性失败曾经把坏 client 永久留在池里，后续请求 0.1ms 连续失败，
 * 手动重连也复用同一个 client。失败帧必须退休 runtime，下一次 getClient 才重新 spawn。
 */
test("存储启动失败后退休 runtime，下一次 getClient 重新 spawn", async () => {
  const dir = mkdtempSync(join(tmpdir(), "zcode-storage-failure-"));
  const previousDataBaseDir = process.env.ZCODE_DATA_BASE_DIR;
  const marker = join(dir, "spawns.txt");
  const script = join(dir, "fake-agent.mjs");
  writeFileSync(script, FAKE_AGENT_SOURCE);
  // 编译缓存跟随数据根，避免测试把文件写进用户主目录。
  process.env.ZCODE_DATA_BASE_DIR = dir;
  const manager = new ZCodeAgentProcessManager({
    commandResolver: () => ({
      command: process.execPath,
      args: [script],
      env: { ZCODE_TEST_AGENT_MARKER: marker },
      supportsStorageStartup: true,
    }),
  });
  const failed = new Promise<ZCodeAgentStorageStartupSnapshot>((resolve) => {
    const disposable = manager.onStorageStartupChanged((event) => {
      if (event.snapshot.state?.phase !== "failed") return;
      disposable.dispose();
      resolve(event.snapshot);
    });
  });
  try {
    const first = await manager.getClient({ workspacePath: dir });
    await waitForSpawnCount(marker, 1);
    const snapshot = await failed;
    assert.equal(snapshot.state?.errorCode, "lock_timeout");
    // 失败快照发布时 runtime 必须已经从池里移除；否则后续请求会复用终止态 client。
    assert.equal(manager.getStorageStartupState({ workspacePath: dir }), null);
    await waitFor(() => first.isDisposed);

    await manager.getClient({ workspacePath: dir });
    await waitForSpawnCount(marker, 2);
  } finally {
    await manager.disposeAllAndWait();
    if (previousDataBaseDir === undefined) delete process.env.ZCODE_DATA_BASE_DIR;
    else process.env.ZCODE_DATA_BASE_DIR = previousDataBaseDir;
    rmSync(dir, { recursive: true, force: true });
  }
});
