import { createHash } from "node:crypto";
import { existsSync } from "node:fs";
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
  const preferredRoot = join(input.cliStorageRoot, "memories", "projects", `${slug}-${hash}`, "memory");
  // 升级兼容：4.1.6 及以前的非 ASCII 项目已把记忆存在 project-<hash>/memory；
  // 新目录尚不存在而旧目录存在时继续复用旧目录，避免升级后已有项目记忆静默丢失或分裂。
  if (slug !== PROJECT_MEMORY_FALLBACK_SLUG && !existsSync(preferredRoot)) {
    const legacyRoot = join(
      input.cliStorageRoot,
      "memories",
      "projects",
      `${PROJECT_MEMORY_FALLBACK_SLUG}-${hash}`,
      "memory",
    );
    if (existsSync(legacyRoot)) return legacyRoot;
  }

  return preferredRoot;
}
