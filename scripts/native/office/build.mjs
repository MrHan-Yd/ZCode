import { access, mkdir, rm, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { build } = require("vite");
const repo = fileURLToPath(new URL("../../..", import.meta.url));
const output = path.join(repo, "apps/zcode-native/.deps/office");
const harness = path.join(repo, "scripts/native/office/harness");

// 只重建本脚本拥有的专用资源目录，不触及其它引擎或生产数据。
await mkdir(output, { recursive: true });
const manifestPath = path.join(output, "manifest.json");
try {
  await access(path.join(output, "index.html"));
  const { readFile } = await import("node:fs/promises");
  const manifest = JSON.parse(await readFile(manifestPath, "utf8"));
  if (manifest.owner !== "zcode-native-office")
    throw new Error("现有 Office 资源目录不属于此构建器");
  await rm(path.join(output, "assets"), { recursive: true, force: true });
} catch (error) {
  if (error.code !== "ENOENT") throw error;
}
await build({
  root: harness,
  configFile: false,
  logLevel: "error",
  build: { outDir: output, emptyOutDir: false, sourcemap: false, target: "es2022" },
});
await writeFile(
  manifestPath,
  JSON.stringify(
    {
      owner: "zcode-native-office",
      renderers: {
        "docx-preview": "0.4.0",
        "@extend-ai/react-docx": "0.8.1",
        "@extend-ai/react-xlsx": "0.16.0",
        "@dukelib/sheets-wasm": "0.1.21",
        "@aiden0z/pptx-renderer": "1.2.4",
      },
      licenses: ["Apache-2.0", "MIT", "Chromium BSD-3 and third-party notices"],
    },
    null,
    2,
  ),
);
process.stdout.write("Office 内容资源已构建（专用 .deps/office，非工作台 WebView）。\n");
