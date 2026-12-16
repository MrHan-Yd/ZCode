import assert from "node:assert/strict";
import test, { mock } from "node:test";

mock.module(new URL("../src/main/logger.ts", import.meta.url).href, {
  namedExports: {
    logger: {
      info: () => {},
      warn: () => {},
      error: () => {},
      debug: () => {},
    },
  },
});

const { detectTextFileEncoding } = await import("../src/main/exportLogs.js");

test("日志导出 64KB 采样切在中文 UTF-8 字符中间时仍识别为 utf-8，不误判成 UTF-16/二进制", () => {
  const source = Buffer.from("中文日志".repeat(30_000), "utf8");
  const sample = source.subarray(0, 64 * 1024);
  // 3 字节中文让 65536 字节恰好落在字符中间。
  assert.equal(sample.length, 65_536);
  assert.deepEqual(detectTextFileEncoding(sample), {
    encoding: "utf-8",
    bomLength: 0,
    bomBytes: Buffer.alloc(0),
  });
});

test("日志导出采样识别保留 BOM 与二进制判定", () => {
  const bom = Buffer.from("中文", "utf8");
  assert.equal(
    detectTextFileEncoding(Buffer.concat([Buffer.from([0xef, 0xbb, 0xbf]), bom]))?.encoding,
    "utf-8",
  );
  assert.equal(
    detectTextFileEncoding(Buffer.from([0xff, 0xfe, 0x2d, 0x4e]))?.encoding,
    "utf-16le",
  );
  assert.equal(detectTextFileEncoding(Buffer.from([0xff, 0xff, 0xff, 0xff])), null);
});
