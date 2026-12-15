import assert from "node:assert/strict";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import type { ZCodeTaskMeta } from "@zcode/shared";
import { setDataBaseDir } from "../src/paths.js";
import { TaskIndexRepo } from "../src/session/taskIndexRepo.js";
import { runTaskAutoArchiveSweep } from "../src/session/taskAutoArchive.js";

const DAY_MS = 24 * 60 * 60 * 1000;
const WORKSPACE = { workspacePath: "/example/unarchive", workspaceIdentity: "unarchive-ws" };

function buildMeta(taskId: string, updatedAt: number): ZCodeTaskMeta {
  return {
    taskId,
    traceId: `trace-${taskId}`,
    title: taskId,
    workspacePath: WORKSPACE.workspacePath,
    workspaceIdentity: WORKSPACE.workspaceIdentity,
    mode: "build",
    status: "completed",
    createdAt: updatedAt,
    updatedAt,
  };
}

test("手动取消归档的超期会话不会被下一轮自动归档再次归档", async () => {
  const dir = await mkdtemp(join(tmpdir(), "zcode-unarchive-"));
  setDataBaseDir(dir);
  const repo = new TaskIndexRepo(join(dir, "tasks.sqlite"));
  try {
    const now = Date.now();
    const old = now - 8 * DAY_MS;
    await repo.syncTaskMeta({ meta: buildMeta("manual", old) });
    await repo.syncTaskMeta({ meta: buildMeta("control", old) });
    await repo.syncTaskMeta({ meta: buildMeta("recent", now - DAY_MS) });

    await repo.updateTaskState({ ...WORKSPACE, taskId: "manual", patch: { archived: true } });
    await repo.updateTaskState({ ...WORKSPACE, taskId: "manual", patch: { archived: false } });

    // Claude 原生导入等 syncTaskMeta 路径用 archived=false 覆盖旧归档任务，也必须记录 unarchived_at。
    await repo.syncTaskMeta({ meta: buildMeta("reimported", old), archived: true });
    await repo.syncTaskMeta({ meta: buildMeta("reimported", old), archived: false });

    const { archivedCount } = await runTaskAutoArchiveSweep({
      taskIndexRepo: repo,
      settingService: {
        async get() {
          return { taskAutoArchiveEnabled: true, taskAutoArchiveOlderThanDays: 7 };
        },
      },
      scopes: [WORKSPACE],
    });
    assert.equal(archivedCount, 1);
    const archived = await repo.listTaskMetas({ ...WORKSPACE, archived: true });
    assert.deepEqual(
      archived.map((task) => task.taskId),
      ["control"],
    );
    assert.ok(await repo.getTaskMeta({ ...WORKSPACE, taskId: "manual" }));
    assert.ok(await repo.getTaskMeta({ ...WORKSPACE, taskId: "reimported" }));
  } finally {
    repo.close();
    setDataBaseDir(null);
    await rm(dir, { recursive: true, force: true });
  }
});
