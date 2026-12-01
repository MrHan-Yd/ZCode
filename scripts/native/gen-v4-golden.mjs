// 由真实 TypeScript V4 codec 生成 Go 侧 golden vectors，保证跨语言对账来自合同源，
// 而不是在 Go 里手抄一份期望值。
//
// 合同源：
//   packages/shared/src/zcode-protocol-v4/wire-binary.ts  (CRC32 / base64)
//   packages/shared/src/zcode-protocol-v4/wire-codec.ts   (encodeTopicWireFrames)
import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { tsImport } from "tsx/esm/api";

const repoRoot = path.resolve(import.meta.dirname, "../..");
const outputDir = path.join(repoRoot, "apps/zcode-native/internal/transport/testdata/v4");

const binary = await tsImport(
  pathToFileURL(path.join(repoRoot, "packages/shared/src/zcode-protocol-v4/wire-binary.ts")).href,
  import.meta.url,
);
const codec = await tsImport(
  pathToFileURL(path.join(repoRoot, "packages/shared/src/zcode-protocol-v4/wire-codec.ts")).href,
  import.meta.url,
);

const { crc32WireBytes, encodeWireBytesBase64 } = binary;
const { encodeTopicWireFrames } = codec;
const encoder = new TextEncoder();
const measure = (wire) => encoder.encode(JSON.stringify(wire)).byteLength;

// 二进制向量：覆盖空、单字节、跨 3 字节边界、非 ASCII UTF-8。
const binaryInputs = [
  ["empty", new Uint8Array([])],
  ["one_byte_00", Uint8Array.from([0x00])],
  ["one_byte_ff", Uint8Array.from([0xff])],
  ["three_bytes", Uint8Array.from([0x01, 0x02, 0x03])],
  ["four_bytes", Uint8Array.from([0x01, 0x02, 0x03, 0x04])],
  ["utf8_chinese", encoder.encode("hello 世界")],
  ["json_like", encoder.encode('{"a":1,"b":"x"}')],
];

const binaryCases = binaryInputs.map(([name, bytes]) => ({
  name,
  inputHex: Buffer.from(bytes).toString("hex"),
  crc32: crc32WireBytes(bytes),
  base64: encodeWireBytesBase64(bytes),
}));

// 逻辑帧工厂：outer topic/subscriptionId 必须与 inner 一致（Go 严格解码会核对）。
function makeLogicalFrame(topic, subscriptionId, padding) {
  return {
    topic,
    subscriptionId,
    fromSeq: 0,
    toSeq: 12,
    sentAt: 1764547200000,
    payload: { kind: "snapshot", snapshot: { note: padding } },
  };
}

function encodeCase({
  name,
  topic,
  subscriptionId,
  logicalFrameId,
  ordinal,
  deliveryKind,
  maxPhysicalFrameBytes,
  frame,
}) {
  const frames = encodeTopicWireFrames(frame, {
    deliveryKind,
    topic,
    subscriptionId,
    logicalFrameId,
    logicalFrameOrdinal: ordinal,
    maxPhysicalFrameBytes,
    maxAssemblyBytes: 1 << 20,
    measurePhysicalFrameBytes: measure,
  });
  return {
    name,
    logicalFrameJson: JSON.stringify(frame),
    deliveryKind,
    topic,
    subscriptionId,
    logicalFrameId,
    logicalFrameOrdinal: ordinal,
    maxPhysicalFrameBytes,
    kind: frames[0].kind,
    wireFrames: frames,
  };
}

const completeFrame = makeLogicalFrame("conversation/sess-1", "sub-1", "small");
const fragmentFrame = makeLogicalFrame("conversation/sess-1", "sub-1", "x".repeat(4000));

const frameCases = [
  encodeCase({
    name: "complete_snapshot",
    topic: "conversation/sess-1",
    subscriptionId: "sub-1",
    logicalFrameId: "lf-complete-1",
    ordinal: 1,
    deliveryKind: "initial",
    maxPhysicalFrameBytes: 1 << 20,
    frame: completeFrame,
  }),
  encodeCase({
    name: "fragment_snapshot",
    topic: "conversation/sess-1",
    subscriptionId: "sub-1",
    logicalFrameId: "lf-fragment-1",
    ordinal: 2,
    deliveryKind: "online",
    maxPhysicalFrameBytes: 600,
    frame: fragmentFrame,
  }),
].map((entry) => {
  if (entry.kind === "complete") return entry;
  // 校验分片确实被触发。
  if (entry.wireFrames.length < 2) {
    throw new Error(`expected fragmentation for ${entry.name}, got ${entry.wireFrames.length}`);
  }
  return entry;
});

await mkdir(outputDir, { recursive: true });
const payload = {
  schemaVersion: 1,
  wireProtocolVersion: 3,
  binary: binaryCases,
  frames: frameCases,
};
// 必须用紧凑序列化：complete 帧内嵌 frame 对象，pretty-print 会改变内嵌字节，
// 使"重组字节 == logicalFrameJson"这一跨语言断言失效。
await writeFile(path.join(outputDir, "wire-golden.json"), `${JSON.stringify(payload)}\n`, "utf8");
console.log(
  `[v4-golden] wrote ${binaryCases.length} binary and ${frameCases.length} frame cases ` +
    `(${frameCases.map((c) => `${c.name}:${c.wireFrames.length}`).join(", ")})`,
);
