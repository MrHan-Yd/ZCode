import path from "node:path";
import { promises as fs } from "node:fs";

import { goImportKind, layerForFile } from "./policy.mjs";

/** Go managed 模块的必需产物：根 go.mod 与 contracts 层 Go 源文件。 */
export async function goModuleArtifactIssues(module, moduleFiles) {
  const issues = [];
  const goMod = path.join(module.roots[0], "go.mod");
  let hasGoMod = true;
  try {
    await fs.access(goMod);
  } catch {
    hasGoMod = false;
  }
  if (!hasGoMod) {
    issues.push({ file: goMod, detail: "go.mod", message: `模块 ${module.id} 缺少 go.mod` });
  }
  const hasContracts = moduleFiles.some(
    (file) => file.endsWith(".go") && layerForFile(file, module) === "contracts",
  );
  if (!hasContracts) {
    issues.push({
      file: module.roots[0],
      detail: "contracts",
      message: `模块 ${module.id} 缺少 contracts 层 Go 源文件`,
    });
  }
  return issues;
}

/** contracts 层只允许标准库；本模块或第三方导入均为违规。 */
export function contractDependencyIssue(module, importerLayer, specifier) {
  if (importerLayer !== "contracts" || goImportKind(specifier, module) === "stdlib") return null;
  return {
    rule: "contract-dependency",
    detail: specifier,
    message: "contracts 层只能依赖标准库",
  };
}
