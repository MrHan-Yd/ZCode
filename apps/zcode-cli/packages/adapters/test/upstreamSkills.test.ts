import assert from "node:assert/strict";
import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test, { after, mock } from "node:test";
import type { SkillDiagnostic, SkillLoadOutcome } from "@zcode/contracts";

// 回归：技能根下单个直接子条目读不出来时，不再让整个根返回空；插件根仍保持整根失败。
const fsp = await import("node:fs/promises");
const failures = new Map<string, () => NodeJS.ErrnoException>();
const originalStat = fsp.stat;

mock.module("node:fs/promises", {
  namedExports: {
    ...fsp,
    stat: async (path: Parameters<typeof fsp.stat>[0], ...rest: unknown[]) => {
      const failure = failures.get(String(path));
      await new Promise<void>((resolve) => setTimeout(resolve, 2));
      if (failure) throw failure();
      return (originalStat as (...args: unknown[]) => Promise<unknown>)(path, ...rest);
    },
  },
});

const { createNodeSkillAdapter } = await import("../src/skills/index.js");

const errno = (code: string, path: string): NodeJS.ErrnoException =>
  Object.assign(new Error(`${code}: injected for ${path}`), { code });

const roots: string[] = [];

async function makeFixture(): Promise<{ root: string; skills: string }> {
  const root = await mkdtemp(join(tmpdir(), "upstream-skills-"));
  roots.push(root);
  const skills = join(root, "skills");
  await mkdir(join(skills, "good"), { recursive: true });
  await writeFile(
    join(skills, "good", "SKILL.md"),
    "---\nname: good\ndescription: good skill\n---\nbody\n",
  );
  await mkdir(join(skills, "dev"), { recursive: true });
  await mkdir(join(skills, "do"), { recursive: true });
  return { root, skills };
}

function scanFailed(outcome: SkillLoadOutcome): SkillDiagnostic[] {
  return outcome.diagnostics
    .filter((diagnostic) => diagnostic.code === "skill_scan_failed")
    .toSorted((left, right) => String(left.path).localeCompare(String(right.path)));
}

function failEntry(skills: string, entry: string, code = "EACCES"): void {
  failures.set(join(skills, entry, "SKILL.md"), () => errno(code, entry));
}

after(async () => {
  failures.clear();
  await Promise.all(roots.map((root) => rm(root, { recursive: true, force: true })));
});

test("非插件根读不出来的条目逐条跳过并报诊断，同根其他技能照常加载", async () => {
  const { root, skills } = await makeFixture();
  failEntry(skills, "dev");
  failEntry(skills, "do");
  try {
    const outcome = await createNodeSkillAdapter().discoverSkills({
      roots: [{ path: skills, priority: 0, scope: "user", source: "zcode" }],
      workingDirectory: root,
    });
    assert.deepEqual(
      outcome.skills.map((skill) => skill.name),
      ["good"],
    );
    const diagnostics = scanFailed(outcome);
    assert.deepEqual(
      diagnostics.map((diagnostic) => diagnostic.path),
      [join(skills, "do"), join(skills, "dev")].sort((left, right) => left.localeCompare(right)),
    );
    for (const diagnostic of diagnostics) {
      assert.equal(diagnostic.severity, "warning");
      assert.match(diagnostic.message, /EACCES/u);
    }
  } finally {
    failures.clear();
  }
});

test("ENOTDIR 按常态缺失跳过且不报诊断", async () => {
  const { root, skills } = await makeFixture();
  failEntry(skills, "do", "ENOTDIR");
  failEntry(skills, "dev");
  try {
    const outcome = await createNodeSkillAdapter().discoverSkills({
      roots: [{ path: skills, priority: 0, scope: "user", source: "zcode" }],
      workingDirectory: root,
    });
    assert.deepEqual(
      outcome.skills.map((skill) => skill.name),
      ["good"],
    );
    assert.deepEqual(
      scanFailed(outcome).map((diagnostic) => diagnostic.path),
      [join(skills, "dev")],
    );
  } finally {
    failures.clear();
  }
});

test("插件来源的根保持整根失败，只有根级诊断", async () => {
  const { root, skills } = await makeFixture();
  failEntry(skills, "dev");
  failEntry(skills, "do");
  try {
    const outcome = await createNodeSkillAdapter().discoverSkills({
      roots: [{ path: skills, priority: 0, scope: "user", source: "plugin" }],
      workingDirectory: root,
    });
    assert.deepEqual(outcome.skills, []);
    const [diagnostic, ...rest] = scanFailed(outcome);
    assert.equal(rest.length, 0);
    assert.equal(diagnostic?.code, "skill_scan_failed");
    assert.equal(diagnostic?.path, skills);
  } finally {
    failures.clear();
  }
});

test("描述超过 1024 字符的技能截断后照常加载，并保留代理对边界", async () => {
  const { root, skills } = await makeFixture();
  const longDescription = `${"x".repeat(1023)}🚀tail`;
  await mkdir(join(skills, "long"), { recursive: true });
  await writeFile(
    join(skills, "long", "SKILL.md"),
    `---\nname: long\ndescription: ${longDescription}\n---\nbody\n`,
  );
  try {
    const outcome = await createNodeSkillAdapter().discoverSkills({
      roots: [{ path: skills, priority: 0, scope: "user", source: "zcode" }],
      workingDirectory: root,
    });
    const longSkill = outcome.skills.find((skill) => skill.name === "long");
    assert.ok(longSkill, "超长描述技能应被加载");
    assert.equal(longSkill.description.length, 1023);
    assert.equal(longSkill.description.endsWith("\ud83d"), false);
    assert.equal(longSkill.description.isWellFormed(), true);
    const diagnostic = outcome.diagnostics.find(
      (item) => item.code === "skill_description_too_long",
    );
    assert.ok(diagnostic);
    assert.equal(diagnostic.severity, "warning");
  } finally {
    failures.clear();
  }
});
