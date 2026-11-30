import assert from "node:assert/strict";
import { test } from "node:test";
import { extractRegistry } from "../adapters/source-registry.mjs";

const source = [
  'const ENTRIES = [{ id: "one", enabled: true }, { id: "two", enabled: false }] as const;',
  "const PAYLOADS = { send: schema(), stop: schema() } as const;",
  'type Names = "first" | "second";',
  'interface First { type: "first"; id: string }',
  'interface Second { type: "second"; id: string }',
  "type Panes = First | Second;",
  'const METHODS = z.enum(["click", "fill"]);',
  'const HIDDEN = new Set<Names>(["second"]);',
  'function commands() { const items = [{ id: "base" }, ...(flag ? [{ id: "conditional" }] : [])]; items.push({ id: "later" }); return items; }',
].join("\n");

function extract(kind, symbol, options = {}) {
  return extractRegistry("fixture.ts", source, { kind, symbol, ...options });
}

test("static object-array catalogs retain availability metadata", () => {
  assert.deepEqual(
    extract("array-property", "ENTRIES", { property: "id", metadata: ["enabled"] }),
    [
      { key: "one", metadata: { enabled: true } },
      { key: "two", metadata: { enabled: false } },
    ],
  );
});

test("payload object keys, literal unions and local interface discriminants are complete", () => {
  assert.deepEqual(
    extract("object-keys", "PAYLOADS").map((item) => item.key),
    ["send", "stop"],
  );
  assert.deepEqual(
    extract("type-union", "Names").map((item) => item.key),
    ["first", "second"],
  );
  assert.deepEqual(
    extract("discriminated-union", "Panes", { property: "type" }).map((item) => item.key),
    ["first", "second"],
  );
});

test("zod enum and literal Set catalogs are parsed without evaluating source", () => {
  assert.deepEqual(
    extract("enum-call", "METHODS").map((item) => item.key),
    ["click", "fill"],
  );
  assert.deepEqual(
    extract("set-values", "HIDDEN").map((item) => item.key),
    ["second"],
  );
});

test("conditional function catalogs include hidden branches and pushed commands", () => {
  assert.deepEqual(
    extract("function-property", "commands", { property: "id" }).map((item) => item.key),
    ["base", "conditional", "later"],
  );
});

test("unsupported, missing or dynamic registry shapes fail instead of silently dropping keys", () => {
  assert.throws(() => extract("array-property", "MISSING", { property: "id" }), /MISSING/);
  assert.throws(() => extract("unknown", "ENTRIES"), /unsupported/);
  assert.throws(
    () =>
      extractRegistry("fixture.ts", "const ITEMS = [{ id: dynamic() }];", {
        kind: "array-property",
        symbol: "ITEMS",
        property: "id",
      }),
    /literal/,
  );
  assert.throws(
    () =>
      extractRegistry("fixture.ts", "const ITEMS = { ...other };", {
        kind: "object-keys",
        symbol: "ITEMS",
      }),
    /spread/,
  );
  assert.throws(
    () =>
      extractRegistry("fixture.ts", 'type N = string | "known";', {
        kind: "type-union",
        symbol: "N",
      }),
    /literal/,
  );
  assert.throws(
    () =>
      extractRegistry("fixture.ts", "const ITEMS = [", {
        kind: "array-property",
        symbol: "ITEMS",
        property: "id",
      }),
    /parse/,
  );
});

test("duplicate same-name declarations fail instead of keeping only the first", () => {
  assert.throws(
    () =>
      extractRegistry(
        "fixture.ts",
        'const ITEMS = [{ id: "one" }];\nconst ITEMS = [{ id: "two" }];',
        { kind: "array-property", symbol: "ITEMS", property: "id" },
      ),
    /ambiguous/,
  );
  assert.throws(
    () =>
      extractRegistry("fixture.ts", 'type Names = "first";\ntype Names = "second";', {
        kind: "type-union",
        symbol: "Names",
      }),
    /ambiguous/,
  );
  assert.throws(
    () =>
      extractRegistry(
        "fixture.ts",
        'interface Pane { type: "a" }\ninterface Pane { type: "b" }\ntype Union = Pane;',
        { kind: "discriminated-union", symbol: "Union", property: "type" },
      ),
    /ambiguous/,
  );
  assert.throws(
    () =>
      extractRegistry(
        "fixture.ts",
        'function commands() { const items = [{ id: "a" }]; return items; }\nfunction commands() { return []; }',
        { kind: "function-property", symbol: "commands", property: "id" },
      ),
    /ambiguous/,
  );
});

test("duplicate discriminant property signatures fail instead of keeping only the first", () => {
  assert.throws(
    () =>
      extractRegistry("fixture.ts", 'interface Pane { type: "a"; type: "b" }\ntype Union = Pane;', {
        kind: "discriminated-union",
        symbol: "Union",
        property: "type",
      }),
    /duplicated/,
  );
  assert.throws(
    () =>
      extractRegistry(
        "fixture.ts",
        'interface Pane { type: "a"; "type": "b" }\ntype Union = Pane;',
        { kind: "discriminated-union", symbol: "Union", property: "type" },
      ),
    /duplicated/,
  );
});

test("duplicate key and metadata properties fail instead of last-wins", () => {
  assert.throws(
    () =>
      extractRegistry("fixture.ts", 'const ITEMS = [{ id: "one", id: "two" }];', {
        kind: "array-property",
        symbol: "ITEMS",
        property: "id",
      }),
    /duplicated/,
  );
  assert.throws(
    () =>
      extractRegistry(
        "fixture.ts",
        'const ITEMS = [{ id: "one", enabled: true, enabled: false }];',
        { kind: "array-property", symbol: "ITEMS", property: "id", metadata: ["enabled"] },
      ),
    /duplicated/,
  );
  assert.throws(
    () =>
      extractRegistry("fixture.ts", 'const ITEMS = [{ id: "one", "id": "two" }];', {
        kind: "array-property",
        symbol: "ITEMS",
        property: "id",
      }),
    /duplicated/,
  );
  assert.throws(
    () =>
      extractRegistry("fixture.ts", "const ITEMS = { send: schema(), send: schema() };", {
        kind: "object-keys",
        symbol: "ITEMS",
      }),
    /duplicated/,
  );
});

test("computed property names fail closed in registry entries and object keys", () => {
  assert.throws(
    () =>
      extractRegistry("fixture.ts", "const ITEMS = [{ [name]: 'one' }];", {
        kind: "array-property",
        symbol: "ITEMS",
        property: "id",
      }),
    /static name/,
  );
  assert.throws(
    () =>
      extractRegistry("fixture.ts", "const ITEMS = { [name]: schema() };", {
        kind: "object-keys",
        symbol: "ITEMS",
      }),
    /static name/,
  );
});

test("function catalogs use only the returned table and its static pushes", () => {
  const text = [
    "function commands() {",
    '  const decoy = [{ id: "decoy" }];',
    '  const table = [{ id: "base" }, ...(flag ? [{ id: "conditional" }] : [])];',
    '  table.push({ id: "tail" });',
    '  if (flag) table.push({ id: "gated" });',
    '  return table.filter((item) => item.id !== "hidden");',
    "}",
  ].join("\n");
  assert.deepEqual(
    extractRegistry("fixture.ts", text, {
      kind: "function-property",
      symbol: "commands",
      property: "id",
    }).map((item) => item.key),
    ["base", "conditional", "tail", "gated"],
  );
});

test("function catalogs reject external tables, factories and unknown appends", () => {
  const descriptor = { kind: "function-property", symbol: "commands", property: "id" };
  const base = 'const BASE = [{ id: "base" }];\n';
  assert.throws(
    () =>
      extractRegistry(
        "fixture.ts",
        `${base}function commands() { const items = [...BASE]; return items; }`,
        descriptor,
      ),
    /static array/,
  );
  assert.throws(
    () =>
      extractRegistry(
        "fixture.ts",
        "function commands() { const items = [...build()]; return items; }",
        descriptor,
      ),
    /static array/,
  );
  assert.throws(
    () =>
      extractRegistry(
        "fixture.ts",
        `${base}function commands() { const items = [{ id: "base" }]; return BASE; }`,
        descriptor,
      ),
    /not declared|return the registry table/,
  );
  assert.throws(
    () =>
      extractRegistry(
        "fixture.ts",
        'function commands() { const items = [{ id: "base" }]; return build(); }',
        descriptor,
      ),
    /return the registry table/,
  );
  assert.throws(
    () =>
      extractRegistry(
        "fixture.ts",
        'function commands() { const items = [{ id: "base" }]; items.push(make()); return items; }',
        descriptor,
      ),
    /object literal/,
  );
  assert.throws(
    () =>
      extractRegistry(
        "fixture.ts",
        `${base}function commands() { const items = [{ id: "base" }]; items.push(...BASE); return items; }`,
        descriptor,
      ),
    /object literal/,
  );
  assert.throws(
    () =>
      extractRegistry(
        "fixture.ts",
        'function commands() { const items = [{ id: "base" }]; items.push({ id: name }); return items; }',
        descriptor,
      ),
    /literal/,
  );
  assert.throws(
    () =>
      extractRegistry(
        "fixture.ts",
        'function commands() { const items = [{ id: "base" }]; items.unshift({ id: "x" }); return items; }',
        descriptor,
      ),
    /unsupported use/,
  );
});
