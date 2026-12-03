import { spawnSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import path from "node:path";

const repoRoot = path.resolve(import.meta.dirname, "../..");
const nativeRoot = path.join(repoRoot, "apps/zcode-native");
const hostRoot = path.join(nativeRoot, "bin/host");
const runtimeFile = path.join(
  hostRoot,
  "runtime",
  process.platform === "win32" ? "node.exe" : "node",
);
const bundleFile = path.join(hostRoot, "bundle/index.cjs");
const overheadFile = path.join(hostRoot, "overhead.json");

for (const [file, hint] of [
  [runtimeFile, "pnpm native:host:prepare"],
  [bundleFile, "pnpm native:host:bundle"],
]) {
  if (!existsSync(file)) {
    console.error(`[integration] 缺少 ${path.relative(repoRoot, file)}；请先运行 ${hint}`);
    process.exit(1);
  }
}

const version = JSON.parse(readFileSync(path.join(repoRoot, "package.json"), "utf8")).version;
const result = spawnSync(
  "bash",
  [
    "scripts/native/go-native.sh",
    "test",
    "-tags=integration",
    "-timeout=180s",
    "-count=1",
    "-v",
    "./internal/transport/...",
    "./internal/platform/pdfium/...",
    "./internal/platform/office/...",
  ],
  {
    cwd: repoRoot,
    stdio: "inherit",
    env: {
      ...process.env,
      ZCODE_NATIVE_HOST_RUNTIME: runtimeFile,
      ZCODE_NATIVE_HOST_BUNDLE: bundleFile,
      ZCODE_NATIVE_VERSION: version,
      ZCODE_NATIVE_OVERHEAD_OUT: overheadFile,
    },
  },
);
process.exit(result.status ?? 1);
