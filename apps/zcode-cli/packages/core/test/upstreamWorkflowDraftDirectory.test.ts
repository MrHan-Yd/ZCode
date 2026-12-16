import assert from "node:assert/strict";
import { mkdtemp, readFile, rm, stat } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { WORKFLOW_DRAFTS_DIR } from "@zcode/contracts";
import { writeWorkflowDraft } from "../src/tool/handlers/workflow-drafts.js";

test("草稿目录缺失时先递归创建目录再写草稿，新建任务不再失败", async () => {
  const cwd = await mkdtemp(join(tmpdir(), "zcode-workflow-draft-missing-dir-"));
  try {
    const draft = await writeWorkflowDraft({
      cwd,
      name: "新任务工作流",
      source: "export default {};\n",
    });
    assert.ok(draft);
    const draftDir = join(cwd, WORKFLOW_DRAFTS_DIR);
    assert.equal((await stat(draftDir)).isDirectory(), true);
    assert.equal((await stat(draft.path)).isFile(), true);
    assert.equal(await readFile(draft.path, "utf8"), "export default {};\n");
    assert.equal(await readFile(join(draftDir, ".gitignore"), "utf8"), "*\n");
  } finally {
    await rm(cwd, { recursive: true, force: true });
  }
});
