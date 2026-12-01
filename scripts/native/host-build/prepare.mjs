import { createHash } from "node:crypto";
import { createRequire } from "node:module";
import {
  chmod,
  copyFile,
  cp,
  mkdir,
  readFile,
  realpath,
  rm,
  stat,
  writeFile,
} from "node:fs/promises";
import path from "node:path";

import { stageNodeNotices, stageThirdPartyNotices } from "../../third-party-notices.mjs";

import {
  bundleDir,
  bundleFile,
  nodeModulesDir,
  repoRoot,
  runtimeDir,
  runtimeFile,
  sbomFile,
} from "./paths.mjs";

const serverRequire = createRequire(path.join(repoRoot, "packages/server/package.json"));

async function sha256(file) {
  const bytes = await readFile(file);
  return createHash("sha256").update(bytes).digest("hex");
}

async function expectedNodeVersion() {
  const mise = await readFile(path.join(repoRoot, "mise.toml"), "utf8");
  const match = mise.match(/^\s*node\s*=\s*"([^"]+)"/m);
  if (!match) throw new Error("mise.toml 未声明 node 版本");
  return match[1];
}

async function requireFile(file, label) {
  try {
    await stat(file);
  } catch {
    throw new Error(`${label} 不存在：${file}；请先运行 pnpm native:host:bundle`);
  }
}

export async function prepareHost() {
  const version = await expectedNodeVersion();
  if (process.versions.node !== version) {
    throw new Error(
      `当前 Node ${process.versions.node} 与 mise.toml ${version} 不一致；请用固定版本运行构建`,
    );
  }
  await requireFile(bundleFile, "Host bundle");

  await mkdir(runtimeDir, { recursive: true });
  await copyFile(process.execPath, runtimeFile);
  await chmod(runtimeFile, 0o755);
  await stageNodeNotices(runtimeDir, version, repoRoot);

  const ptyPackageJson = serverRequire.resolve("node-pty/package.json");
  const ptySourceDir = await realpath(path.dirname(ptyPackageJson));
  const ptyVersion = JSON.parse(await readFile(ptyPackageJson, "utf8")).version;
  const ptyDestDir = path.join(nodeModulesDir, "node-pty");
  await rm(ptyDestDir, { recursive: true, force: true });
  await mkdir(nodeModulesDir, { recursive: true });
  await cp(ptySourceDir, ptyDestDir, { recursive: true, dereference: true });

  const licenseDir = path.join(bundleDir, "licenses");
  await mkdir(licenseDir, { recursive: true });
  await copyFile(
    path.join(ptyDestDir, "LICENSE"),
    path.join(licenseDir, "node-pty.LICENSE"),
  );
  await stageThirdPartyNotices(bundleDir, repoRoot);

  const sbom = {
    schemaVersion: 1,
    generatedAt: new Date().toISOString(),
    node: { version, file: path.relative(repoRoot, runtimeFile), sha256: await sha256(runtimeFile) },
    bundle: {
      version: JSON.parse(await readFile(path.join(repoRoot, "package.json"), "utf8")).version,
      file: path.relative(repoRoot, bundleFile),
      sha256: await sha256(bundleFile),
    },
    external: ["node-pty"],
    packages: {
      "node-pty": {
        version: ptyVersion,
        license: path.relative(repoRoot, path.join(licenseDir, "node-pty.LICENSE")),
      },
    },
  };
  await writeFile(sbomFile, `${JSON.stringify(sbom, null, 2)}\n`, "utf8");
  console.log(`[host] prepared runtime ${version} and node-pty ${ptyVersion}`);
  return sbom;
}
