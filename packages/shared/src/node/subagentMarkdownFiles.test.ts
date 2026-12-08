import assert from "node:assert/strict";
import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { isSubagentLockDirectoryName, listSubagentMarkdownFiles } from "./subagentMarkdownFiles.js";

async function withTempRoot(run: (root: string) => Promise<void>): Promise<void> {
  const root = await mkdtemp(join(tmpdir(), "zcode-agent-scan-"));
  try {
    await run(root);
  } finally {
    await rm(root, { recursive: true, force: true });
  }
}

test("递归列出 Markdown 文件并按路径排序", async () => {
  await withTempRoot(async (root) => {
    await mkdir(join(root, "nested"), { recursive: true });
    await writeFile(join(root, "beta.md"), "---\nname: beta\n---\n");
    await writeFile(join(root, "alpha.markdown"), "---\nname: alpha\n---\n");
    await writeFile(join(root, "nested", "gamma.md"), "---\nname: gamma\n---\n");
    await writeFile(join(root, "notes.txt"), "ignored");

    const files = await listSubagentMarkdownFiles(root);

    assert.deepEqual(files, [
      join(root, "alpha.markdown"),
      join(root, "beta.md"),
      join(root, "nested", "gamma.md"),
    ]);
  });
});

test("锁目录整体跳过，不把锁内文件当内容", async () => {
  await withTempRoot(async (root) => {
    const lockDir = join(root, "code-diagnostician.md.lock");
    await mkdir(lockDir, { recursive: true });
    await writeFile(join(lockDir, "owner-1-2-abc.json"), "{}");
    // 锁目录即使混入 Markdown，也不能被当成子智能体内容递归出来。
    await writeFile(join(lockDir, "stray.md"), "---\nname: stray\n---\n");
    await writeFile(join(root, "code-diagnostician.md"), "---\nname: code-diagnostician\n---\n");

    const files = await listSubagentMarkdownFiles(root);

    assert.deepEqual(files, [join(root, "code-diagnostician.md")]);
    // 直接把锁目录当根传入也不能读出内容。
    assert.deepEqual(await listSubagentMarkdownFiles(lockDir), []);
  });
});

test("根目录不存在或是普通文件时返回空列表", async () => {
  await withTempRoot(async (root) => {
    assert.deepEqual(await listSubagentMarkdownFiles(join(root, "missing")), []);

    const filePath = join(root, "agent.md");
    await writeFile(filePath, "---\nname: agent\n---\n");
    assert.deepEqual(await listSubagentMarkdownFiles(filePath), []);
  });
});

test("只把 agent Markdown 的锁目录识别为锁", () => {
  assert.equal(isSubagentLockDirectoryName("code-diagnostician.md.lock"), true);
  assert.equal(isSubagentLockDirectoryName("code-diagnostician.markdown.lock"), true);
  assert.equal(isSubagentLockDirectoryName("code-diagnostician.MD.LOCK"), true);
  assert.equal(isSubagentLockDirectoryName("code-diagnostician.md"), false);
  assert.equal(isSubagentLockDirectoryName("nested.lock"), false);
});
