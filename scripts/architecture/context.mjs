import path from "node:path";

import { discoverFiles, layerForFile, loadPolicy, moduleForFile, posix } from "./policy.mjs";

export async function generateContext({ cwd = process.cwd(), moduleId }) {
  const policy = await loadPolicy(cwd);
  const module = policy.modules.find((item) => item.id === moduleId);
  if (!module) throw new Error(`未知模块: ${moduleId}`);
  const files = await discoverFiles(policy);
  const moduleFiles = files.filter((file) => moduleForFile(file, policy)?.id === moduleId);
  const isGo = module.kind === "go";
  const manifest = isGo ? null : moduleFiles.find((file) => path.basename(file) === "module.ts");
  const contracts = isGo
    ? moduleFiles.filter(
        (file) => file.endsWith(".go") && layerForFile(file, module) === "contracts",
      )
    : moduleFiles.filter((file) => path.basename(file).startsWith("contract."));
  const dependencyContracts = module.requires.flatMap((dependencyId) => {
    const dependencyFiles = files.filter(
      (file) => moduleForFile(file, policy)?.id === dependencyId,
    );
    return dependencyFiles
      .filter((file) => path.basename(file) === "contract.ts")
      .map((file) => `- ${posix(path.relative(cwd, file))}`);
  });
  return [
    `# Architecture context: ${module.id}`,
    `owner: ${module.owner ?? "unassigned"}`,
    `managed: ${module.managed}`,
    `requires: ${module.requires.join(", ") || "none"}`,
    "",
    "## Files",
    ...(isGo
      ? [`- ${posix(path.relative(cwd, path.join(module.roots[0], "go.mod")))}`]
      : manifest
        ? [`- ${posix(path.relative(cwd, manifest))}`]
        : ["- module.ts: missing"]),
    ...contracts.map((file) => `- ${posix(path.relative(cwd, file))}`),
    ...module.publicEntrypoints.map((entry) => `- public: ${entry}`),
    "",
    "## Direct dependency contracts",
    ...(dependencyContracts.length > 0 ? dependencyContracts : ["- none discovered"]),
    "",
    "## Boundaries",
    "- Cross-module imports must use declared requirements and public entrypoints.",
    "- Add a contract example before exposing a new capability.",
  ].join("\n");
}
