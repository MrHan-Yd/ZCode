import assert from "node:assert/strict";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { createFileService } from "../src/file/fileService.js";

test("readTextSlice 在 offset=0 时不误裁非 UTF-8 首字节，writeDesignSourceFile 校验大小与乐观锁", async () => {
  const dir = await mkdtemp(join(tmpdir(), "zcode-file-service-"));
  const service = createFileService();
  try {
    // 含非法 UTF-8 续字节 0x80 开头的文本切片：offset=0 时应完整读取（含后续 ASCII）。
    const rawPath = join(dir, "leading-byte.txt");
    await writeFile(rawPath, Buffer.from([0x80, 0x41, 0x42, 0x43]));
    const slice = await service.readTextFile({ path: rawPath, offset: 0, length: 16 });
    assert.ok(slice.content.includes("ABC"));
    assert.ok(slice.content.length >= 4);

    // 设计模式写回：并发 expectedContent 不一致返回 written:false，超过 4MB 拒绝写入且不破坏原文件。
    const htmlPath = join(dir, "page.html");
    await writeFile(htmlPath, "<!DOCTYPE html><html><body>v1</body></html>", "utf-8");
    const mismatch = await service.writeDesignSourceFile({
      path: htmlPath,
      expectedContent: "stale",
      content: "<!DOCTYPE html><html><body>v2</body></html>",
    });
    assert.equal(mismatch.written, false);

    await assert.rejects(
      () =>
        service.writeDesignSourceFile({
          path: htmlPath,
          expectedContent: "<!DOCTYPE html><html><body>v1</body></html>",
          content: "a".repeat(4 * 1024 * 1024 + 64),
        }),
      /maximum size/u,
    );
    const preserved = await service.readDesignSourceFile({ path: htmlPath });
    assert.equal(preserved.content, "<!DOCTYPE html><html><body>v1</body></html>");

    const updated = await service.writeDesignSourceFile({
      path: htmlPath,
      expectedContent: "<!DOCTYPE html><html><body>v1</body></html>",
      content: "<!DOCTYPE html><html><body>v2</body></html>",
    });
    assert.equal(updated.written, true);
    const reread = await service.readDesignSourceFile({ path: htmlPath });
    assert.equal(reread.content, "<!DOCTYPE html><html><body>v2</body></html>");
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
});
