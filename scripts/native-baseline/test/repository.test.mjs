import assert from "node:assert/strict";
import { mkdtemp, mkdir, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import {
  readRegistryCatalog,
  readLedgerDocument,
  readTaskIds,
  checkLocalLinks,
} from "../adapters/repository.mjs";

const root = fileURLToPath(new URL("../../../", import.meta.url));

test("all declared source registries parse in the current checkout", async () => {
  const catalog = await readRegistryCatalog(root);
  assert.deepEqual(
    catalog.map((registry) => registry.id),
    [
      "settings-sections",
      "settings-registration",
      "settings-hidden",
      "settings-groups",
      "theme-modes",
      "shortcut-commands",
      "shortcut-command-ids",
      "quick-pick-commands",
      "quick-pick-sections",
      "workspace-main-views",
      "side-panes",
      "preview-sources",
      "image-formats",
      "media-formats",
      "excel-formats",
      "docx-formats",
      "legacy-doc-formats",
      "v4-commands",
      "v4-cas-commands",
      "v4-row-commands",
      "browser-methods",
      "bot-providers",
      "bot-reply-modes",
      "remote-control-bot-entries",
    ],
  );
  assert.equal(catalog.find((registry) => registry.id === "side-panes").items.length, 19);
  assert.equal(catalog.find((registry) => registry.id === "v4-commands").items.length, 37);
  assert.equal(catalog.find((registry) => registry.id === "shortcut-commands").items.length, 24);
  assert.equal(catalog.find((registry) => registry.id === "browser-methods").items.length, 49);
});

test("ledger reader refuses missing files, missing anchors and paths outside the ledger", async () => {
  const directory = await mkdtemp(join(tmpdir(), "zcode-native-ledger-"));
  try {
    const ledger = join(directory, "specs/native-desktop/nd00");
    await mkdir(ledger, { recursive: true });
    await writeFile(join(ledger, "sample.md"), "## Entry\n\nThe `sample` key.\n", "utf8");
    assert.match(await readLedgerDocument(directory, "sample.md#entry"), /sample/);
    await assert.rejects(readLedgerDocument(directory, "sample.md#missing"), /anchor/);
    await assert.rejects(readLedgerDocument(directory, "missing.md#entry"), /ENOENT/);
    await assert.rejects(readLedgerDocument(directory, "../outside.md#entry"), /reference/);
  } finally {
    await rm(directory, { recursive: true, force: true });
  }
});

test("local links ignore fenced examples and validate reference-style targets", async () => {
  const directory = await mkdtemp(join(tmpdir(), "zcode-native-references-"));
  try {
    const document = join(directory, "ledger.md");
    const text =
      "# Ledger\n```markdown\n[Example](missing.md)\n# Fake\n```\n`server[name][key]`\n[Reference][source]\n[source]: existing.ts\n";
    await writeFile(document, text, "utf8");
    await writeFile(join(directory, "existing.ts"), "export {};\n", "utf8");
    assert.deepEqual(await checkLocalLinks(directory, document, text), []);
    assert.match(
      (
        await checkLocalLinks(
          directory,
          document,
          text.replace("[source]: existing.ts", "[source]: missing.ts"),
        )
      ).join("\n"),
      /missing\.ts/,
    );
    assert.match(
      (await checkLocalLinks(directory, document, "[Unknown][missing]")).join("\n"),
      /undefined/,
    );
  } finally {
    await rm(directory, { recursive: true, force: true });
  }
});

test("the real task catalog is complete and duplicate task IDs fail closed", async () => {
  const tasks = await readTaskIds(root);
  assert.equal(tasks.size, 50);
  assert.ok(tasks.has("ND00") && tasks.has("ND49"));
  const directory = await mkdtemp(join(tmpdir(), "zcode-native-tasks-"));
  try {
    await mkdir(join(directory, "specs/native-desktop"), { recursive: true });
    await writeFile(
      join(directory, "specs/native-desktop/reconstruction-tasks.md"),
      "### ND00 First\n### ND00 Duplicate\n",
      "utf8",
    );
    await assert.rejects(readTaskIds(directory), /duplicate/);
  } finally {
    await rm(directory, { recursive: true, force: true });
  }
});

test("local evidence links reject nonexistent paths and preserve code/path-only links", async () => {
  const directory = await mkdtemp(join(tmpdir(), "zcode-native-links-"));
  try {
    const document = join(directory, "ledger.md");
    await writeFile(document, "# Ledger\n\n[Existing](source.ts) [Missing](missing.ts)\n", "utf8");
    await writeFile(join(directory, "source.ts"), "export {};\n", "utf8");
    const errors = await checkLocalLinks(directory, document, await readFile(document, "utf8"));
    assert.equal(errors.length, 1);
    assert.match(errors[0], /missing\.ts/);
    assert.equal(resolve(document).startsWith(directory), true);
  } finally {
    await rm(directory, { recursive: true, force: true });
  }
});
