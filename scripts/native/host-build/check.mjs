import { execFileSync } from "node:child_process";
import { readFile, stat } from "node:fs/promises";
import path from "node:path";

import {
  bundleDir,
  bundleFile,
  nodeModulesDir,
  platformArch,
  repoRoot,
  runtimeDir,
  runtimeFile,
  sbomFile,
} from "./paths.mjs";

async function exists(file) {
  try {
    await stat(file);
    return true;
  } catch {
    return false;
  }
}

function run(command, args, options = {}) {
  return (
    execFileSync(command, args, {
      encoding: "utf8",
      timeout: 30_000,
      ...options,
    })?.trim() ?? ""
  );
}

export async function checkHost() {
  // scripts/ 下独立适配不在根项目引用中；check 必须覆盖入口、设置 owner 与正式测试的 TS 契约。
  run(
    process.execPath,
    [
      path.join(repoRoot, "node_modules/typescript/bin/tsc"),
      "-p",
      path.join(repoRoot, "scripts/native/host-build/tsconfig.json"),
    ],
    { cwd: repoRoot, timeout: 120_000, stdio: "inherit" },
  );
  const required = [
    bundleFile,
    runtimeFile,
    path.join(runtimeDir, "LICENSE.node.txt"),
    path.join(runtimeDir, "NODE-SOURCES.json"),
    path.join(bundleDir, "THIRD-PARTY-NOTICES.md"),
    sbomFile,
    path.join(nodeModulesDir, "node-pty", "package.json"),
  ];
  const missing = [];
  for (const file of required) {
    if (!(await exists(file))) missing.push(path.relative(repoRoot, file));
  }
  if (missing.length > 0) {
    throw new Error(`Host 产物缺失：${missing.join(", ")}；请先运行 pnpm native:host:prepare`);
  }

  const packageVersion = JSON.parse(
    await readFile(path.join(repoRoot, "package.json"), "utf8"),
  ).version;
  const reported = run(runtimeFile, [bundleFile, "--version"]);
  if (reported !== packageVersion) {
    throw new Error(`Host --version = ${reported}，期望 ${packageVersion}`);
  }

  const ptySmoke = run(
    runtimeFile,
    ["-e", 'require("node-pty"); process.stdout.write("node-pty-ok")'],
    { cwd: bundleDir },
  );
  if (ptySmoke !== "node-pty-ok") {
    throw new Error(`node-pty 加载冒烟失败：${ptySmoke}`);
  }

  const prebuildDir = path.join(nodeModulesDir, "node-pty", "prebuilds", platformArch());
  if (!(await exists(path.join(prebuildDir, "pty.node")))) {
    throw new Error(`node-pty 缺少 ${platformArch()} prebuild：${prebuildDir}`);
  }
  if (process.platform === "win32" && !(await exists(path.join(prebuildDir, "conpty.node")))) {
    throw new Error(`node-pty 缺少 Windows conpty.node：${prebuildDir}`);
  }

  await readFile(sbomFile, "utf8");
  console.log(`[host] check ok: node ${process.versions.node}, ${platformArch()}, node-pty loaded`);
  return true;
}
