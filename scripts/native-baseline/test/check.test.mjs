import assert from "node:assert/strict";
import { test } from "node:test";
import { checkBaselineCoverage } from "../app/check.mjs";

const mapping = {
  keys: ["sample"],
  tasks: ["ND15"],
  entry: "commands.md#cmd-sample",
  scenario: "commands.md#sc-cmd-01-sample",
  classic: "implemented",
  native: "missing-native-evidence",
};
const snapshot = {
  version: 1,
  baseline: {
    version: "4.1.3",
    classicCommit: "a".repeat(40),
    nativeStartCommit: "b".repeat(40),
    branch: "native/mygo",
  },
  registries: [
    {
      id: "commands",
      source: "source.ts",
      symbol: "PAYLOADS",
      groups: [mapping],
      metadata: { sample: {} },
    },
  ],
};
const catalog = [
  {
    id: "commands",
    source: "source.ts",
    symbol: "PAYLOADS",
    items: [{ key: "sample", metadata: {} }],
  },
];
const documents = new Map([
  [mapping.entry, "## CMD sample\n- Key: `sample`\n- Task: ND15; scenario: SC-CMD-01."],
  [
    mapping.scenario,
    "### SC-CMD-01 sample\n- setup: fixture.\n- action: submit.\n- assertions: once.\n- required evidence: protocol.\n- status: planned.",
  ],
]);

function dependencies(overrides = {}) {
  return {
    readBaselineSnapshot: async () => structuredClone(snapshot),
    readRegistryCatalog: async () => structuredClone(catalog),
    readTaskIds: async () => new Set(["ND15"]),
    readLedgerDocument: async (_root, reference) => documents.get(reference),
    readLedgerFiles: async () => [],
    checkLocalLinks: async () => [],
    checkGitBaseline: async () => [],
    ...overrides,
  };
}

async function check(overrides = {}) {
  return checkBaselineCoverage({ repositoryRoot: "/example/zcode" }, dependencies(overrides));
}

test("read-only orchestration reports the complete admitted index", async () => {
  const result = await check();
  assert.equal(result.ok, true);
  assert.equal(result.mappings, 1);
  assert.equal(result.scenarios, 1);
});

test("removing a whole registry cannot bypass the fixed discovery set", async () => {
  const result = await check({
    readBaselineSnapshot: async () => ({ ...snapshot, registries: [] }),
  });
  assert.equal(result.ok, false);
  assert.match(result.errors.join("\n"), /commands/);
});

test("availability metadata drift and duplicate registry IDs fail closed", async () => {
  const changed = structuredClone(snapshot);
  changed.registries[0].metadata = { sample: { implemented: false } };
  assert.equal((await check({ readBaselineSnapshot: async () => changed })).ok, false);
  const duplicate = { ...snapshot, registries: [...snapshot.registries, ...snapshot.registries] };
  assert.match(
    (await check({ readBaselineSnapshot: async () => duplicate })).errors.join("\n"),
    /duplicate/,
  );
});

test("missing formal documents, baseline drift and adapter failures are reported", async () => {
  for (const overrides of [
    {
      readLedgerDocument: async () => {
        throw new Error("missing document");
      },
    },
    { checkGitBaseline: async () => ["baseline drift"] },
    {
      readBaselineSnapshot: async () => {
        throw new Error("malformed snapshot");
      },
    },
  ]) {
    const result = await check(overrides);
    assert.equal(result.ok, false);
    assert.ok(result.errors.length > 0);
  }
});

test("invalid snapshot shapes are rejected without silently accepting empty coverage", async () => {
  for (const value of [
    null,
    {},
    { version: 2, registries: [] },
    { ...snapshot, registries: "invalid" },
  ]) {
    assert.equal((await check({ readBaselineSnapshot: async () => value })).ok, false);
  }
});

test("null metadata and task/scenario substitutions cannot pass a complete registry", async () => {
  const nullMetadata = structuredClone(snapshot);
  nullMetadata.registries[0].metadata.sample = null;
  assert.equal((await check({ readBaselineSnapshot: async () => nullMetadata })).ok, false);
  const unrelatedTask = structuredClone(snapshot);
  unrelatedTask.registries[0].groups[0].tasks = ["ND01"];
  const result = await check({
    readBaselineSnapshot: async () => unrelatedTask,
    readTaskIds: async () => new Set(["ND01", "ND15"]),
  });
  assert.equal(result.ok, false);
  assert.match(result.errors.join("\n"), /task/);
});

test("formal scenario IDs are globally unique and case insensitive", async () => {
  const body =
    "### SC-CMD-01 Sample\n- Setup: fixture.\n- Action: submit.\n- Assertions: once.\n- Required evidence: protocol.\n- Status: planned.\n";
  const result = await check({
    readLedgerFiles: async () => [
      { file: "/example/zcode/first.md", text: body },
      { file: "/example/zcode/second.md", text: body.replace("SC-CMD-01", "sc-cmd-01") },
    ],
  });
  assert.equal(result.ok, false);
  assert.match(result.errors.join("\n"), /duplicate formal scenario/);
});

test("metadata comparison is key-order independent but rejects missing recorded keys", async () => {
  const actual = structuredClone(catalog);
  actual[0].items[0].metadata = { channel: "window", scope: "global" };
  const reordered = structuredClone(snapshot);
  reordered.registries[0].metadata.sample = { scope: "global", channel: "window" };
  assert.equal(
    (
      await check({
        readBaselineSnapshot: async () => reordered,
        readRegistryCatalog: async () => actual,
      })
    ).ok,
    true,
  );
  const missing = structuredClone(snapshot);
  delete missing.registries[0].metadata;
  assert.equal((await check({ readBaselineSnapshot: async () => missing })).ok, false);
});
