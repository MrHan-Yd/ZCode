import { createHash } from "node:crypto";
import { basename, join, resolve } from "node:path";
import { PROJECT_MEMORY_FALLBACK_SLUG, sanitizeProjectMemorySlug } from "@zcode/shared";

interface ProjectMemoryRootInput {
  cliStorageRoot: string;
  workspaceIdentity?: string;
  workspacePath: string;
}

export function resolveProjectMemoryRoot(input: ProjectMemoryRootInput): string {
  const workspaceIdentity = input.workspaceIdentity?.trim();
  const normalizedWorkspacePath = resolve(input.workspacePath);
  const keySource =
    workspaceIdentity ||
    (process.platform === "win32"
      ? normalizedWorkspacePath.toLowerCase()
      : normalizedWorkspacePath);
  const hash = createHash("sha256").update(keySource).digest("hex").slice(0, 16);
  // 4.2.1 修复：旧 slug 只保留 ASCII，中文项目名全被折叠成 "project"，
  // 设置页因此无法区分不同项目目录并可能把记忆归属到错误项目。改用共享 Unicode slug 规则。
  const slug = workspaceIdentity
    ? PROJECT_MEMORY_FALLBACK_SLUG
    : sanitizeProjectMemorySlug(basename(normalizedWorkspacePath) || PROJECT_MEMORY_FALLBACK_SLUG);

  return join(input.cliStorageRoot, "memories", "projects", `${slug}-${hash}`, "memory");
}
