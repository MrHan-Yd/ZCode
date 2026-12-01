import { test } from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

import { checkArchitecture } from "./index.mjs";

const POLICY = `version: 1
modules:
  - id: native
    kind: go
    roots: [apps/zcode-native]
    managed: true
    modulePath: zcode-native
    requires: []
    layers:
      contracts: internal/contracts
      app: internal/app
      ui: internal/ui
    layerOrder: [contracts, app, ui]
global:
  maxFileLines: 400
  forbidCycles: true
  forbidDeepImports: true
  managedOnly: true
exceptions: []
`;

function write(file, content) {
  mkdirSync(path.dirname(file), { recursive: true });
  writeFileSync(file, content);
}

function setupFixture() {
  const root = mkdtempSync(path.join(tmpdir(), "zcode-native-arch-"));
  write(path.join(root, "architecture-policy.yaml"), POLICY);
  write(path.join(root, "apps/zcode-native/go.mod"), "module zcode-native\n\ngo 1.27.3\n");
  write(
    path.join(root, "apps/zcode-native/internal/contracts/contract.go"),
    'package contracts\n\nconst Name = "x"\n',
  );
  write(
    path.join(root, "apps/zcode-native/internal/app/app.go"),
    'package app\n\nimport "zcode-native/internal/contracts"\n\nfunc Name() string { return contracts.Name }\n',
  );
  write(
    path.join(root, "apps/zcode-native/internal/ui/ui.go"),
    'package ui\n\nimport "zcode-native/internal/app"\n\nfunc Name() string { return app.Name() }\n',
  );
  return root;
}

test("Go 模块分层方向正确时不报违规", async () => {
  const root = setupFixture();
  try {
    const result = await checkArchitecture({ cwd: root });
    assert.equal(result.newViolations.length, 0, JSON.stringify(result.newViolations, null, 2));
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("contracts 依赖内部实现与低层依赖高层会被拒绝", async () => {
  const root = setupFixture();
  try {
    write(
      path.join(root, "apps/zcode-native/internal/contracts/bad.go"),
      'package contracts\n\nimport "zcode-native/internal/app"\n\nvar _ = app.Name\n',
    );
    write(
      path.join(root, "apps/zcode-native/internal/app/bad.go"),
      'package app\n\nimport "zcode-native/internal/ui"\n\nvar _ = ui.Name\n',
    );
    const result = await checkArchitecture({ cwd: root });
    const rules = new Set(result.newViolations.map((item) => item.rule));
    assert.ok(rules.has("contract-dependency"), `contract-dependency missing: ${[...rules]}`);
    assert.ok(rules.has("layer-direction"), `layer-direction missing: ${[...rules]}`);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
