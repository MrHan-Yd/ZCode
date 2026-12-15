import assert from "node:assert/strict";
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import test from "node:test";
import { createCommandsService } from "../src/commands/commandsService.js";
import { updateJsonObjectFile } from "../src/fs/atomicFileUtils.js";
import { createHooksService } from "../src/hooks/hooksService.js";
import { createSettingsSyncService } from "../src/settings-sync/settingsSyncService.js";

async function withTempHome(
  run: (homePath: string, workspacePath: string) => Promise<void>,
): Promise<void> {
  const homePath = await mkdtemp(join(tmpdir(), "zcode-config-home-"));
  const workspacePath = await mkdtemp(join(tmpdir(), "zcode-config-workspace-"));
  const previousHome = process.env.HOME;
  const previousUserProfile = process.env.USERPROFILE;
  process.env.HOME = homePath;
  process.env.USERPROFILE = homePath;
  try {
    await run(homePath, workspacePath);
  } finally {
    if (previousHome === undefined) delete process.env.HOME;
    else process.env.HOME = previousHome;
    if (previousUserProfile === undefined) delete process.env.USERPROFILE;
    else process.env.USERPROFILE = previousUserProfile;
    await rm(homePath, { recursive: true, force: true });
    await rm(workspacePath, { recursive: true, force: true });
  }
}

test("updateJsonObjectFile 拒绝损坏配置且保持字节不变", async () => {
  const dir = await mkdtemp(join(tmpdir(), "zcode-config-writer-"));
  try {
    const filePath = join(dir, "config.json");
    const corrupted = '{"mcp":';
    await writeFile(filePath, corrupted, "utf8");
    await assert.rejects(
      () => updateJsonObjectFile(filePath, (current) => ({ ...current, touched: true })),
      /not valid JSON|Failed to read config file/u,
    );
    assert.equal(await readFile(filePath, "utf8"), corrupted);

    const validPath = join(dir, "valid.json");
    await updateJsonObjectFile(validPath, (current) => ({ ...current, a: 1 }));
    assert.deepEqual(JSON.parse(await readFile(validPath, "utf8")), { a: 1 });
    await updateJsonObjectFile(validPath, (current) => ({ ...current, b: 2 }));
    assert.deepEqual(JSON.parse(await readFile(validPath, "utf8")), { a: 1, b: 2 });
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
});

test("命令开关写配置时损坏文件拒绝写入，正常文件保留其他字段", async () => {
  await withTempHome(async (homePath) => {
    const configPath = join(homePath, ".zcode", "cli", "config.json");
    await mkdir(dirname(configPath), { recursive: true });
    const corrupted = "{ broken json";
    await writeFile(configPath, corrupted, "utf8");
    const commands = createCommandsService();
    await assert.rejects(() =>
      commands.setCommandEnabled({ commandId: "cmd", filePath: "/tmp/a.md", enabled: false }),
    );
    assert.equal(await readFile(configPath, "utf8"), corrupted);

    await writeFile(
      configPath,
      JSON.stringify({ mcp: { servers: { demo: { command: "echo" } } }, custom: true }),
      "utf8",
    );
    await commands.setCommandEnabled({ commandId: "cmd", filePath: "/tmp/a.md", enabled: false });
    const next = JSON.parse(await readFile(configPath, "utf8")) as Record<string, unknown>;
    assert.deepEqual(next.mcp, { servers: { demo: { command: "echo" } } });
    assert.equal(next.custom, true);
    assert.deepEqual(next.command, { "/tmp/a.md": { enable: false } });
  });
});

test("钩子保存配置时损坏文件拒绝写入，正常文件保留其他字段", async () => {
  await withTempHome(async (homePath, workspacePath) => {
    const configPath = join(homePath, ".zcode", "cli", "config.json");
    await mkdir(dirname(configPath), { recursive: true });
    const corrupted = "not json at all";
    await writeFile(configPath, corrupted, "utf8");
    const hooks = createHooksService();
    await assert.rejects(() => hooks.saveHooks({ workspacePath, hooks: [] }));
    assert.equal(await readFile(configPath, "utf8"), corrupted);

    await writeFile(configPath, JSON.stringify({ mcp: { servers: {} }, custom: 7 }), "utf8");
    await hooks.saveHooks({ workspacePath, hooks: [] });
    const next = JSON.parse(await readFile(configPath, "utf8")) as Record<string, unknown>;
    assert.deepEqual(next.mcp, { servers: {} });
    assert.equal(next.custom, 7);
    assert.ok(next.hooks);
  });
});

test("技能开关写配置时损坏文件拒绝写入，正常文件保留其他字段", async () => {
  await withTempHome(async (homePath, workspacePath) => {
    const skillRoot = join(workspacePath, ".zcode", "skills", "demo");
    await mkdir(skillRoot, { recursive: true });
    await writeFile(
      join(skillRoot, "SKILL.md"),
      "---\nname: demo\ndescription: Demo skill\n---\n\nbody\n",
      "utf8",
    );
    const configPath = join(homePath, ".zcode", "cli", "config.json");
    await mkdir(dirname(configPath), { recursive: true });
    const corrupted = "{bad";
    await writeFile(configPath, corrupted, "utf8");

    const { createSkillsService } = await import("../src/skills/skillsService.js");
    const skills = createSkillsService({ isDesktopRuntime: true });
    const listed = await skills.list({ workspacePath });
    const skill = listed.skills.find((item) => item.name === "demo");
    assert.ok(skill);
    await assert.rejects(() =>
      skills.setEnabled({ workspacePath, skillId: skill.id, enabled: false }),
    );
    assert.equal(await readFile(configPath, "utf8"), corrupted);

    await writeFile(configPath, JSON.stringify({ mcp: { servers: {} }, other: 3 }), "utf8");
    await skills.setEnabled({ workspacePath, skillId: skill.id, enabled: false });
    const next = JSON.parse(await readFile(configPath, "utf8")) as Record<string, unknown>;
    assert.deepEqual(next.mcp, { servers: {} });
    assert.equal(next.other, 3);
    assert.ok(next.skills);
  });
});

test("配置同步迁移导入 MCP 时损坏文件标记失败且字节不变，正常文件保留其他字段", async () => {
  await withTempHome(async (homePath) => {
    await mkdir(join(homePath, ".claude"), { recursive: true });
    await writeFile(
      join(homePath, ".claude", "settings.json"),
      JSON.stringify({ mcpServers: { demo: { command: "echo" } } }),
      "utf8",
    );
    const configPath = join(homePath, ".zcode", "cli", "config.json");
    await mkdir(dirname(configPath), { recursive: true });
    const corrupted = "broken";
    await writeFile(configPath, corrupted, "utf8");
    const service = createSettingsSyncService({} as never);
    const selection = {
      agent: "claudeCode",
      category: "mcpServers",
      sourceScope: "global",
      targetScope: "global",
    } as const;
    const failed = await service.importSelected({
      selections: [
        {
          agent: selection.agent,
          category: selection.category,
          sourceScope: selection.sourceScope,
          targetScope: selection.targetScope,
        },
      ],
    });
    assert.equal(failed.failedCount, 1);
    assert.equal(await readFile(configPath, "utf8"), corrupted);

    await writeFile(configPath, JSON.stringify({ hooks: { enabled: true }, custom: 1 }), "utf8");
    const imported = await service.importSelected({
      selections: [
        {
          agent: selection.agent,
          category: selection.category,
          sourceScope: selection.sourceScope,
          targetScope: selection.targetScope,
        },
      ],
    });
    assert.equal(imported.failedCount, 0);
    const next = JSON.parse(await readFile(configPath, "utf8")) as Record<string, unknown>;
    assert.deepEqual(next.hooks, { enabled: true });
    assert.equal(next.custom, 1);
    assert.deepEqual((next.mcp as { servers: Record<string, unknown> }).servers.demo, {
      command: "echo",
    });
  });
});
