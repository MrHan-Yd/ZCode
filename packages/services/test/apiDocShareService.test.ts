import assert from "node:assert/strict";
import { mkdir, mkdtemp, readdir, readFile, rm, symlink, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { createApiDocShareService } from "../src/api-doc-share/apiDocShareService.js";
import { readProjectDocFile, scanProjectMarkdownFiles } from "../src/api-doc-share/projectDocs.js";

async function makeTempRoot(): Promise<string> {
  return await mkdtemp(join(tmpdir(), "zcode-doc-share-"));
}

test("project add, selection persistence, validation and shareId stability", async () => {
  const base = await makeTempRoot();
  try {
    const dataDir = join(base, "data");
    const rootA = join(base, "proj-a");
    const rootB = join(base, "proj-b");
    await mkdir(join(rootA, "docs"), { recursive: true });
    await mkdir(rootB, { recursive: true });
    await writeFile(join(rootA, "docs", "a.md"), "# A\nbody");
    await writeFile(join(rootB, "b.md"), "# B\nbody");

    const service = createApiDocShareService({ dataDir });
    const initial = await service.getState();
    assert.equal(initial.settings.port, 7321);
    assert.equal(initial.runtime.running, false);

    const badDir = await service.addProject({ rootDir: join(base, "missing") });
    assert.equal(badDir.ok, false);

    const addedA = await service.addProject({ rootDir: rootA, label: "项目A" });
    const addedB = await service.addProject({ rootDir: rootB });
    assert.ok(addedA.ok && addedB.ok);
    if (!addedA.ok || !addedB.ok) return;
    assert.match(addedA.value.shareId, /^p-[0-9a-f]{10}$/);
    assert.notEqual(addedA.value.shareId, addedB.value.shareId);

    // 幂等添加同一路径返回同一记录
    const againA = await service.addProject({ rootDir: rootA });
    assert.ok(againA.ok && againA.value.shareId === addedA.value.shareId);

    const badPaths = await service.setProjectDocs({
      projectKey: addedA.value.projectKey,
      selectedPaths: ["../b.md"],
    });
    assert.equal(badPaths.ok, false);
    const afterBad = await service.getState();
    assert.deepEqual(afterBad.projects[0]?.selectedPaths, []);

    const good = await service.setProjectDocs({
      projectKey: addedA.value.projectKey,
      selectedPaths: ["docs/a.md", "docs/a.md"],
    });
    assert.ok(good.ok);

    // 重启 Host（重新创建实例）后配置保留、shareId 不变、运行状态不自动恢复
    const recreated = createApiDocShareService({ dataDir });
    const state2 = await recreated.getState();
    assert.equal(state2.runtime.running, false);
    assert.deepEqual(
      state2.projects.find((p) => p.projectKey === addedA.value.projectKey)?.selectedPaths,
      ["docs/a.md"],
    );
    assert.equal(
      state2.projects.find((p) => p.projectKey === addedA.value.projectKey)?.shareId,
      addedA.value.shareId,
    );

    const removed = await recreated.removeProject({ projectKey: addedA.value.projectKey });
    assert.ok(removed.ok && removed.value.projects.length === 1);
  } finally {
    await rm(base, { recursive: true, force: true });
  }
});

test("path escape, symlink escape and size limits are rejected without leaking content", async () => {
  const base = await makeTempRoot();
  try {
    const rootDir = join(base, "root");
    const outsideDir = join(base, "outside");
    await mkdir(rootDir, { recursive: true });
    await mkdir(outsideDir, { recursive: true });
    await writeFile(join(outsideDir, "secret.md"), "TOP-SECRET-CONTENT");
    await writeFile(join(rootDir, "ok.md"), "# OK\nsafe");

    const traversal = await readProjectDocFile(rootDir, "../outside/secret.md");
    assert.equal(traversal.ok, false);

    let symlinkOk = false;
    try {
      await symlink(join(outsideDir, "secret.md"), join(rootDir, "leak.md"), "file");
      symlinkOk = true;
    } catch {
      // Windows 未开启开发者模式时 symlink 可能 EPERM，跳过符号链接用例但保留越界校验。
    }
    if (symlinkOk) {
      const viaSymlink = await readProjectDocFile(rootDir, "leak.md");
      assert.equal(viaSymlink.ok, false);
      assert.ok(!JSON.stringify(viaSymlink).includes("TOP-SECRET-CONTENT"));
    }

    const bigPath = join(rootDir, "big.md");
    await writeFile(bigPath, "x".repeat(2 * 1024 * 1024 + 16));
    const tooLarge = await readProjectDocFile(rootDir, "big.md");
    assert.equal(tooLarge.ok, false);
  } finally {
    await rm(base, { recursive: true, force: true });
  }
});

test("scan skips ignored directories, sorts paths, and corrupt config is backed up", async () => {
  const base = await makeTempRoot();
  try {
    const dataDir = join(base, "data");
    await mkdir(dataDir, { recursive: true });
    const rootDir = join(base, "repo");
    await mkdir(join(rootDir, "node_modules", "pkg"), { recursive: true });
    await mkdir(join(rootDir, "docs"), { recursive: true });
    await writeFile(join(rootDir, "node_modules", "pkg", "README.md"), "dep");
    await writeFile(join(rootDir, "docs", "z.md"), "z");
    await writeFile(join(rootDir, "b.md"), "b");

    const scanned = await scanProjectMarkdownFiles(rootDir);
    assert.ok(scanned.ok);
    if (scanned.ok)
      assert.deepEqual(
        scanned.files.map((f) => f.path),
        ["b.md", "docs/z.md"],
      );

    await writeFile(join(dataDir, "api-doc-share.json"), "{ broken json");
    const service = createApiDocShareService({ dataDir });
    const state = await service.getState();
    assert.ok(state.warning);
    assert.deepEqual(state.projects, []);
    const files = await readdir(dataDir);
    assert.ok(files.some((name) => name.includes(".corrupt-") && name.endsWith(".bak")));
    const backup = files.find((name) => name.includes(".corrupt-"));
    assert.ok(backup);
    if (backup) assert.equal(await readFile(join(dataDir, backup), "utf8"), "{ broken json");
  } finally {
    await rm(base, { recursive: true, force: true });
  }
});

test("shareId and project URL stay fixed across doc edits, server restart and Host recreation", async () => {
  const base = await makeTempRoot();
  let service: ReturnType<typeof createApiDocShareService> | null = null;
  try {
    const dataDir = join(base, "data");
    const rootA = join(base, "proj-a");
    await mkdir(rootA, { recursive: true });
    await writeFile(join(rootA, "a.md"), "# A\nV1");
    service = createApiDocShareService({ dataDir });
    const added = await service.addProject({ rootDir: rootA });
    assert.ok(added.ok);
    if (!added.ok) return;
    const shareId = added.value.shareId;

    await service.setProjectDocs({ projectKey: added.value.projectKey, selectedPaths: ["a.md"] });
    await service.updateServerSettings({ host: "127.0.0.1", port: 0 });
    assert.ok((await service.startServer()).ok);
    assert.equal((await service.getState()).projects[0]?.shareId, shareId);
    assert.ok((await service.stopServer()).ok);
    assert.ok((await service.startServer()).ok);
    assert.equal((await service.getState()).projects[0]?.shareId, shareId);

    // Host 重建后重新加载同一配置文件，shareId 不变
    await service.disposeAllAndWait();
    service = createApiDocShareService({ dataDir });
    assert.equal((await service.getState()).projects[0]?.shareId, shareId);

    // 幂等重复 addProject 仍返回同一个 shareId
    const reAdd = await service.addProject({ rootDir: rootA });
    assert.ok(reAdd.ok && reAdd.value.shareId === shareId);
  } finally {
    if (service) await service.disposeAllAndWait();
    await rm(base, { recursive: true, force: true });
  }
});

test("ignoredDirs skips exact dir prefix in scan and atomically unshares selected files inside", async () => {
  const base = await makeTempRoot();
  let service: ReturnType<typeof createApiDocShareService> | null = null;
  try {
    const dataDir = join(base, "data");
    const rootDir = join(base, "repo");
    await mkdir(join(rootDir, ".opencode", "skills"), { recursive: true });
    await mkdir(join(rootDir, ".opencode-bak"), { recursive: true });
    await mkdir(join(rootDir, "docs", "generated"), { recursive: true });
    await mkdir(join(rootDir, "docs", "api"), { recursive: true });
    await writeFile(join(rootDir, ".opencode", "skills", "SKILL.md"), "agent skill");
    await writeFile(join(rootDir, ".opencode-bak", "keep.md"), "keep me");
    await writeFile(join(rootDir, "docs", "generated", "auto.md"), "gen");
    await writeFile(join(rootDir, "docs", "api", "real.md"), "# Real doc");

    service = createApiDocShareService({ dataDir });
    const added = await service.addProject({ rootDir, label: "repo" });
    assert.ok(added.ok);
    if (!added.ok) return;
    const key = added.value.projectKey;

    const before = await service.listProjectFiles({ projectKey: key });
    assert.ok(before.ok);
    if (before.ok) {
      assert.equal(
        before.value.files.some((f) => f.path.startsWith(".opencode/")),
        true,
      );
      assert.equal(
        before.value.files.some((f) => f.path.startsWith(".opencode-bak/")),
        true,
      );
    }

    await service.setProjectDocs({
      projectKey: key,
      selectedPaths: [
        ".opencode/skills/SKILL.md",
        ".opencode-bak/keep.md",
        "docs/generated/auto.md",
        "docs/api/real.md",
      ],
    });
    const ignored = await service.setIgnoredDirs({
      projectKey: key,
      ignoredDirs: [".opencode", "docs/generated/"],
    });
    assert.ok(ignored.ok);
    if (ignored.ok) {
      const project = ignored.value.projects[0]!;
      assert.deepEqual(project.ignoredDirs, [".opencode", "docs/generated"]);
      // 被忽略目录下的已勾选文件被取消共享，未命中的 .opencode-bak 与真实文档保留
      assert.deepEqual(project.selectedPaths, [".opencode-bak/keep.md", "docs/api/real.md"]);
    }

    const afterScan = await service.listProjectFiles({ projectKey: key });
    assert.ok(afterScan.ok);
    if (afterScan.ok) {
      assert.deepEqual(
        afterScan.value.files.map((f) => f.path),
        [".opencode-bak/keep.md", "docs/api/real.md"],
      );
    }

    // 非法忽略目录被拒绝且不改配置
    const bad = await service.setIgnoredDirs({ projectKey: key, ignoredDirs: ["../outside"] });
    assert.equal(bad.ok, false);
    assert.deepEqual((await service.getState()).projects[0]?.ignoredDirs, [
      ".opencode",
      "docs/generated",
    ]);

    // 持久化到 JSON 后重建实例保留 ignoredDirs
    await service.disposeAllAndWait();
    service = createApiDocShareService({ dataDir });
    assert.deepEqual((await service.getState()).projects[0]?.ignoredDirs, [
      ".opencode",
      "docs/generated",
    ]);
  } finally {
    if (service) await service.disposeAllAndWait();
    await rm(base, { recursive: true, force: true });
  }
});

test("legacy config without ignoredDirs loads cleanly without corrupt warning", async () => {
  const base = await makeTempRoot();
  try {
    const dataDir = join(base, "data");
    await mkdir(dataDir, { recursive: true });
    const legacy = {
      schemaVersion: 1,
      settings: { host: "0.0.0.0", port: 7321, token: "" },
      projects: [
        {
          projectKey: "/tmp/legacy",
          shareId: "p-1234567890",
          rootDir: "/tmp/legacy",
          label: "legacy",
          selectedPaths: ["a.md"],
        },
      ],
    };
    await writeFile(join(dataDir, "api-doc-share.json"), JSON.stringify(legacy));
    const service = createApiDocShareService({ dataDir });
    const state = await service.getState();
    assert.equal(state.warning, null);
    assert.deepEqual(state.projects[0]?.ignoredDirs, []);
    assert.deepEqual(state.projects[0]?.selectedPaths, ["a.md"]);
  } finally {
    await rm(base, { recursive: true, force: true });
  }
});
