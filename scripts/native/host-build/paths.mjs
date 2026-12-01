import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));

export const repoRoot = path.resolve(here, "../../..");
export const nativeRoot = path.join(repoRoot, "apps/zcode-native");
export const hostRoot = path.join(nativeRoot, "bin/host");
export const bundleDir = path.join(hostRoot, "bundle");
export const bundleFile = path.join(bundleDir, "index.cjs");
export const runtimeDir = path.join(hostRoot, "runtime");
export const runtimeFile = path.join(runtimeDir, process.platform === "win32" ? "node.exe" : "node");
export const nodeModulesDir = path.join(bundleDir, "node_modules");
export const metafileFile = path.join(hostRoot, "metafile.json");
export const sbomFile = path.join(hostRoot, "sbom.json");

export function platformArch() {
  const arch = process.arch === "x64" ? "x64" : process.arch;
  return `${process.platform}-${arch}`;
}
