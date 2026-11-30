import assert from "node:assert/strict";
import { test } from "node:test";
import {
  compareRegistry,
  markdownSections,
  validateMapping,
  validateScenario,
} from "../domain/coverage.mjs";

const mapping = {
  key: "sample",
  tasks: ["ND15"],
  entry: "commands.md#cmd-sample",
  scenario: "commands.md#sc-cmd-01-sample",
  classic: "implemented",
  native: "missing-native-evidence",
};
const entry =
  "### CMD sample\n- Key: `sample`\n- Task: ND15; scenario: SC-CMD-01.\n\nThe command belongs to the runtime.";
const scenario = [
  "### SC-CMD-01 sample",
  "- setup: synthetic workspace.",
  "- action: submit the command.",
  "- assertions: one accepted input and no stale writes.",
  "- required evidence: protocol and native E2E.",
  "- status: planned.",
].join("\n");

test("registry comparison accepts the complete frozen set", () => {
  assert.deepEqual(compareRegistry("commands", ["sample"], ["sample"]), []);
});

test("registry comparison reports newly added and removed source keys", () => {
  const errors = compareRegistry("commands", ["new"], ["old"]);
  assert.match(errors.join("\n"), /new/);
  assert.match(errors.join("\n"), /old/);
});

test("registry comparison rejects duplicate source and ledger keys", () => {
  assert.match(
    compareRegistry("commands", ["sample", "sample"], ["sample"]).join("\n"),
    /duplicate/,
  );
  assert.match(
    compareRegistry("commands", ["sample"], ["sample", "sample"]).join("\n"),
    /duplicate/,
  );
});

test("mapping requires a valid task, local entry, formal scenario and separate statuses", () => {
  assert.deepEqual(validateMapping(mapping, new Set(["ND15"]), entry), []);
  for (const invalid of [
    { ...mapping, tasks: [] },
    { ...mapping, tasks: ["ND50"] },
    { ...mapping, entry: "https://example.invalid/entry" },
    { ...mapping, scenario: "commands.md#ordinary-heading" },
    { ...mapping, classic: "passed" },
    { ...mapping, native: "implemented" },
  ]) {
    assert.ok(validateMapping(invalid, new Set(["ND15"]), entry).length > 0);
  }
});

test("mapping entry must explicitly contain its registry key", () => {
  assert.match(validateMapping(mapping, new Set(["ND15"]), "Unrelated command").join("\n"), /key/);
});

test("a formal scenario requires every acceptance field, not just a heading", () => {
  assert.deepEqual(validateScenario(mapping.scenario, scenario), []);
  for (const field of ["setup", "action", "assertions", "required evidence", "status"]) {
    const incomplete = scenario
      .split("\n")
      .filter((line) => !line.startsWith(`- ${field}:`))
      .join("\n");
    assert.ok(validateScenario(mapping.scenario, incomplete).length > 0, field);
  }
});

test("path references cannot escape the ledger or use absolute filesystem paths", () => {
  for (const value of ["../outside.md#entry", "/absolute.md#entry", "C:/secret.md#entry"]) {
    assert.ok(validateMapping({ ...mapping, entry: value }, new Set(["ND15"]), entry).length > 0);
  }
});

test("scenario fields accept Markdown emphasis and parameterized labels", () => {
  const formatted = scenario
    .replace("- setup:", "- **Setup**：")
    .replace("- action:", "- Action（all registered keys）:")
    .replace("- status: planned.", "- **Status:** planned（source-reviewed; not executed）.");
  assert.deepEqual(validateScenario(mapping.scenario, formatted), []);
});

test("multiline action lists are nonempty fields, not empty labels", () => {
  const multiline = scenario.replace(
    "- action: submit the command.",
    "- action:\n  - submit the command.\n  - retry with the same command ID.",
  );
  assert.deepEqual(validateScenario(mapping.scenario, multiline), []);
});

test("shared format groups bind each explicitly listed key to their task and scenario", () => {
  const group =
    "### Formats\n- Registry: formats; group: examples; task: ND15; scenario: SC-CMD-01.\n- Keys: `sample`, `other`.";
  assert.deepEqual(validateMapping(mapping, new Set(["ND15"]), group), []);
  assert.ok(validateMapping({ ...mapping, key: "absent" }, new Set(["ND15"]), group).length > 0);
});

test("group keys must be explicitly listed, not merely mentioned in surrounding prose", () => {
  const group =
    "### Formats\n- Registry: formats; group: examples; task: ND15; scenario: SC-CMD-01.\n- Keys: `other`.\nThe `sample` value is not in this group.";
  assert.ok(validateMapping(mapping, new Set(["ND15"]), group).length > 0);
});

test("scenario fields reject empty values, invalid statuses and substring lookalikes", () => {
  for (const invalid of [
    scenario.replace("- setup: synthetic workspace.", "- setup:"),
    scenario.replace("- status: planned.", "- status:"),
    scenario.replace("- status: planned.", "- status: done"),
    scenario.replace("- action:", "- interaction:"),
  ]) {
    assert.ok(validateScenario(mapping.scenario, invalid).length > 0);
  }
});

test("fenced examples cannot supply entry keys or acceptance fields", () => {
  assert.ok(
    validateScenario(mapping.scenario, `### SC-CMD-01 sample\n\n\`\`\`text\n${scenario}\n\`\`\``)
      .length > 0,
  );
  const exampleOnly =
    "### CMD sample\n- Task: ND15; scenario: SC-CMD-01.\n```text\n- Key: `sample`\n```";
  assert.ok(validateMapping(mapping, new Set(["ND15"]), exampleOnly).length > 0);
});

test("entry bindings must match the recorded key, task and formal scenario", () => {
  for (const invalid of [
    { ...mapping, tasks: ["ND01"] },
    { ...mapping, tasks: ["ND15", "ND15"] },
    { ...mapping, scenario: "commands.md#sc-cmd-02-different" },
  ]) {
    assert.ok(validateMapping(invalid, new Set(["ND01", "ND15"]), entry).length > 0);
  }
  assert.ok(
    validateMapping(mapping, new Set(["ND15"]), entry.replace("`sample`", "`other`")).length > 0,
  );
  const childOnly =
    "### CMD sample\n- Task: ND15; scenario: SC-CMD-01.\n#### Unrelated\n- Key: `sample`";
  assert.ok(validateMapping(mapping, new Set(["ND15"]), childOnly).length > 0);
});

test("registry bindings bind their own key even when one entry has multiple rows", () => {
  const bound =
    "### Entry\n- Registry: commands; key: sample; task: ND15; scenario: SC-CMD-01.\n- Registry: commands; key: other; task: ND01; scenario: SC-CMD-02.\n- Key: `sample`\n- Key: `other`";
  assert.deepEqual(validateMapping(mapping, new Set(["ND01", "ND15"]), bound), []);
  assert.ok(
    validateMapping(
      { ...mapping, tasks: ["ND01"], scenario: "commands.md#sc-cmd-02-different" },
      new Set(["ND01", "ND15"]),
      bound,
    ).length > 0,
  );
});

test("Markdown sections ignore fenced headings and keep collision-safe GitHub anchors", () => {
  const markdown =
    "## Parent\n```bash\n# Fake\n```\n### Foo\nfirst\n### Foo-1\nsecond\n### Foo\nthird\n## Closed ##\nend";
  const sections = markdownSections(markdown);
  assert.equal(sections.has("fake"), false);
  assert.ok(sections.get("parent").includes("third"));
  assert.match(sections.get("foo"), /first/);
  assert.match(sections.get("foo-1"), /second/);
  assert.match(sections.get("foo-2"), /third/);
  assert.equal(sections.has("closed"), true);
});
