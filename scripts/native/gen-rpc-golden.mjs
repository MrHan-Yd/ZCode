import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { tsImport } from "tsx/esm/api";

const repoRoot = path.resolve(import.meta.dirname, "../..");
const outputDir = path.join(
  repoRoot,
  "apps/zcode-native/internal/transport/testdata/rpc",
);

const rpc = await tsImport(
  pathToFileURL(path.join(repoRoot, "packages/rpc/src/index.ts")).href,
  import.meta.url,
);
const { BufferWriter, serialize } = rpc;

function payloadHex(header, body) {
  const writer = new BufferWriter();
  serialize(writer, header);
  serialize(writer, body);
  return Buffer.from(writer.buffer.buffer).toString("hex");
}

function valueHex(value) {
  const writer = new BufferWriter();
  serialize(writer, value);
  return Buffer.from(writer.buffer.buffer).toString("hex");
}

function frameHex(payload) {
  const bytes = Buffer.from(payload, "hex");
  const header = Buffer.alloc(13);
  header.writeUInt8(1, 0);
  header.writeUInt32BE(0, 1);
  header.writeUInt32BE(0, 5);
  header.writeUInt32BE(bytes.length, 9);
  return Buffer.concat([header, bytes]).toString("hex");
}

const values = [
  ["undefined", undefined],
  ["string_ascii", "system"],
  ["string_unicode", "héllo"],
  ["bytes", new Uint8Array([1, 2, 255])],
  ["array_empty", []],
  ["array_mixed", [1, "x", true, null, { a: 1 }]],
  ["int_zero", 0],
  ["int_128", 128],
  ["int_negative", -1],
  ["bool_true", true],
  ["null", null],
  ["object", { z: 1, a: "x", nested: { b: true } }],
];

const messages = [
  ["initialize", [200], undefined],
  ["call_info", [100, 0, "system", "info"], []],
  ["call_watch", [100, 1, "file-watcher", "watch"], [{ path: "C:\\tmp", recursive: false }]],
  ["listen_dynamic", [102, 2, "file-watcher", "onDynamicChange"], "watch-1"],
  ["cancel", [101, 3], undefined],
  ["dispose", [103, 4], undefined],
  ["success", [201, 5], { platform: "win32" }],
  ["error", [202, 6], { message: "Method not found: x", name: "Error", code: -32601 }],
  ["event", [204, 7], { type: "change", path: "a.txt" }],
];

const valueCases = values.map(([name, value]) => ({ name, payloadHex: valueHex(value) }));
const messageCases = messages.map(([name, header, body]) => {
  const payload = payloadHex(header, body);
  return { name, payloadHex: payload, frameHex: frameHex(payload) };
});

await mkdir(outputDir, { recursive: true });
await writeFile(
  path.join(outputDir, "vql-values.json"),
  `${JSON.stringify({ schemaVersion: 1, cases: valueCases }, null, 2)}\n`,
  "utf8",
);
await writeFile(
  path.join(outputDir, "channel-messages.json"),
  `${JSON.stringify({ schemaVersion: 1, cases: messageCases }, null, 2)}\n`,
  "utf8",
);
console.log(`[golden] wrote ${valueCases.length} values and ${messageCases.length} messages`);
