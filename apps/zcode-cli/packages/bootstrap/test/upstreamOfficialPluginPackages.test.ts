import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import test from "node:test";
import { DEFAULT_ENABLED_OFFICIAL_PLUGIN_IDS } from "@zcode/shared";
import { OFFICIAL_PLUGIN_DEFINITIONS } from "../src/app/official-plugin-definitions.js";

const packagesDir = join(import.meta.dirname, "..", "..");

function definition(name: string) {
  const found = OFFICIAL_PLUGIN_DEFINITIONS.find((candidate) => candidate.name === name);
  assert.ok(found, `missing official plugin definition: ${name}`);
  return found;
}

test("Design / ZCode Sites 官方插件定义与 manifest 一致", () => {
  const design = definition("design");
  const designRoot = join(packagesDir, "design-plugin");
  const designManifest = JSON.parse(
    readFileSync(join(designRoot, ".zcode-plugin", "plugin.json"), "utf8"),
  ) as { name: string; version: string; skills?: string };
  assert.equal(designManifest.name, "design");
  assert.equal(designManifest.version, design.version);
  assert.equal(design.defaultEnabled, undefined);
  for (const required of design.requiredSeedPaths ?? []) {
    assert.ok(existsSync(join(designRoot, ...required.split("/"))), required);
  }
  assert.ok(designManifest.skills);
  assert.ok(existsSync(join(designRoot, "hooks", "design-rules")));

  const site = definition("zcode-site");
  const siteRoot = join(packagesDir, "zcode-site-plugin");
  const siteManifest = JSON.parse(
    readFileSync(join(siteRoot, ".zcode-plugin", "plugin.json"), "utf8"),
  ) as {
    name: string;
    version: string;
    mcpServers?: { sites?: { command?: string; auth?: { type?: string; provider?: string } } };
  };
  assert.equal(siteManifest.name, "zcode-site");
  assert.equal(siteManifest.version, site.version);
  assert.equal(site.defaultEnabled, true);
  assert.equal(siteManifest.mcpServers?.sites?.auth?.type, "zcode_official");
  assert.equal(siteManifest.mcpServers?.sites?.auth?.provider, "jwt_token");
  assert.ok(existsSync(join(siteRoot, "skills", "site-deploy", "scripts", "zcode-site.mjs")));
  assert.ok(existsSync(join(siteRoot, "src", "server", "main.ts")));
  assert.ok(site.requiredSeedPaths?.includes("dist/server.mjs"));

  assert.ok(DEFAULT_ENABLED_OFFICIAL_PLUGIN_IDS.has("zcode-site@zcode-plugins-official"));
  assert.equal(DEFAULT_ENABLED_OFFICIAL_PLUGIN_IDS.has("design@zcode-plugins-official"), false);
});
