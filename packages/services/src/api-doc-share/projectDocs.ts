import { readdir, readFile, realpath, stat } from "node:fs/promises";
import { isAbsolute, relative, resolve, sep } from "node:path";
import { MAX_DOC_SHARE_BYTES } from "./apiDocShare.js";

const MAX_SCAN_ENTRIES = 20_000;
const MAX_SCAN_FILES = 5_000;
const MAX_REL_PATH_LENGTH = 512;

const IGNORED_DIRS = new Set([
  ".git",
  "node_modules",
  ".pnpm-store",
  "dist",
  "build",
  "out",
  ".next",
  ".nuxt",
  ".output",
  "coverage",
  "target",
  ".venv",
  "venv",
  "vendor",
  ".cache",
  ".turbo",
  ".workbuddy",
  ".zcode",
]);

export function normalizeSelectedPaths(paths: readonly string[]): string[] {
  return [...new Set(paths)].sort();
}

export const MAX_IGNORED_DIRS = 100;
const MAX_IGNORE_DIR_LENGTH = 200;

/** 校验并规范化忽略目录（POSIX 相对目录路径，去首尾空白与尾部斜杠；非法返回 null）。 */
export function normalizeIgnoredDir(value: unknown): string | null {
  if (typeof value !== "string") return null;
  const trimmed = value.trim().replace(/\/+$/, "");
  if (
    !trimmed ||
    trimmed.length > MAX_IGNORE_DIR_LENGTH ||
    trimmed.includes("\\") ||
    trimmed.startsWith("/") ||
    /^[A-Za-z]:/.test(trimmed)
  ) {
    return null;
  }
  const segments = trimmed.split("/");
  if (segments.some((segment) => !segment || segment === "." || segment === "..")) return null;
  return trimmed;
}

export function normalizeIgnoredDirs(values: readonly string[]): string[] | null {
  const normalized: string[] = [];
  for (const item of values) {
    const dir = normalizeIgnoredDir(item);
    if (dir === null) return null;
    if (!normalized.includes(dir)) normalized.push(dir);
  }
  return normalized.length > MAX_IGNORED_DIRS ? null : normalized.sort();
}

/** 判断相对文件路径是否落入被忽略目录前缀内（要求整段目录匹配，不误伤 .opencode-bak 这类前缀）。 */
export function isFileUnderIgnoredDirs(
  relFilePath: string,
  ignoredDirs: readonly string[],
): boolean {
  return ignoredDirs.some((dir) => relFilePath.startsWith(`${dir}/`));
}

function isDirIgnored(relDirPath: string, extraIgnoredDirs: readonly string[]): boolean {
  return extraIgnoredDirs.includes(relDirPath);
}

/** 严格项目内 POSIX 相对 Markdown 路径：拒绝绝对路径、反斜杠、空段、. 与 .. 段。 */
export function isValidRelativeDocPath(value: unknown): boolean {
  if (typeof value !== "string" || value.length === 0 || value.length > MAX_REL_PATH_LENGTH) {
    return false;
  }
  if (value.includes("\\") || value.startsWith("/") || /^[A-Za-z]:/.test(value)) return false;
  const segments = value.split("/");
  if (segments.some((segment) => !segment || segment === "." || segment === "..")) return false;
  return /\.(?:md|markdown)$/i.test(value);
}

function isInsideDir(rootReal: string, fileReal: string): boolean {
  const rel = relative(rootReal, fileReal);
  return Boolean(rel && rel !== ".." && !rel.startsWith(`..${sep}`) && !isAbsolute(rel));
}

function errorText(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

export type ReadProjectDocResult =
  | { ok: true; content: string; updatedAt: string }
  | { ok: false; error: string };

/**
 * 实时读取项目内源文件：每次调用重新 realpath 并校验不越界（含符号链接），再校验大小后读取。
 * 绝不缓存正文，保证前端 Agent 下次工具调用读到最新保存内容。
 */
export async function readProjectDocFile(
  rootDir: string,
  relPath: string,
): Promise<ReadProjectDocResult> {
  if (!isValidRelativeDocPath(relPath)) {
    return { ok: false, error: `非法的相对文档路径: ${JSON.stringify(relPath)}` };
  }
  try {
    const rootReal = await realpath(rootDir);
    const candidate = resolve(rootReal, ...relPath.split("/"));
    const fileReal = await realpath(candidate);
    if (!isInsideDir(rootReal, fileReal) || !/\.(?:md|markdown)$/i.test(fileReal)) {
      return { ok: false, error: `文档 "${relPath}" 解析后的真实路径越出项目目录` };
    }
    const fileStat = await stat(fileReal);
    if (!fileStat.isFile()) return { ok: false, error: `文档 "${relPath}" 不是普通文件` };
    if (fileStat.size > MAX_DOC_SHARE_BYTES) {
      return { ok: false, error: `文档 "${relPath}" 超过 2 MiB 大小上限` };
    }
    const content = await readFile(fileReal, "utf8");
    if (Buffer.byteLength(content, "utf8") > MAX_DOC_SHARE_BYTES) {
      return { ok: false, error: `文档 "${relPath}" 超过 2 MiB 大小上限` };
    }
    return { ok: true, content, updatedAt: fileStat.mtime.toISOString() };
  } catch (error) {
    return { ok: false, error: `读取文档 "${relPath}" 失败: ${errorText(error)}` };
  }
}

export interface ProjectMarkdownScanItem {
  path: string;
  title: string;
  sizeBytes: number;
}

export async function scanProjectMarkdownFiles(
  rootDir: string,
  extraIgnoredDirs: readonly string[] = [],
): Promise<
  { ok: true; files: ProjectMarkdownScanItem[]; truncated: boolean } | { ok: false; error: string }
> {
  let rootReal: string;
  try {
    rootReal = await realpath(rootDir);
    if (!(await stat(rootReal)).isDirectory()) {
      return { ok: false, error: `目录不存在或不是文件夹: ${rootDir}` };
    }
  } catch (error) {
    return { ok: false, error: `无法访问目录 ${rootDir}: ${errorText(error)}` };
  }

  const queue: string[] = [rootReal];
  const files: ProjectMarkdownScanItem[] = [];
  let visited = 0;
  let truncated = false;

  while (queue.length > 0 && !truncated) {
    const dir = queue.shift()!;
    let entries;
    try {
      entries = await readdir(dir, { withFileTypes: true });
    } catch {
      // 子目录无权限时跳过该子目录，不阻断整个项目扫描。
      continue;
    }
    entries.sort((left, right) => (left.name < right.name ? -1 : left.name > right.name ? 1 : 0));
    for (const entry of entries) {
      visited += 1;
      if (visited > MAX_SCAN_ENTRIES || files.length >= MAX_SCAN_FILES) {
        truncated = true;
        break;
      }
      if (entry.isSymbolicLink()) continue;
      const fullPath = resolve(dir, entry.name);
      if (entry.isDirectory()) {
        const relDirPath = relative(rootReal, fullPath).split(sep).join("/");
        if (!IGNORED_DIRS.has(entry.name) && !isDirIgnored(relDirPath, extraIgnoredDirs)) {
          queue.push(fullPath);
        }
        continue;
      }
      if (!entry.isFile() || !/\.(?:md|markdown)$/i.test(entry.name)) continue;
      const relPath = relative(rootReal, fullPath).split(sep).join("/");
      let sizeBytes = 0;
      try {
        sizeBytes = (await stat(fullPath)).size;
      } catch {
        continue;
      }
      files.push({
        path: relPath,
        title: entry.name.replace(/\.(?:md|markdown)$/i, ""),
        sizeBytes,
      });
    }
  }

  files.sort((left, right) => (left.path < right.path ? -1 : left.path > right.path ? 1 : 0));
  return { ok: true, files, truncated };
}

export function computeIgnoredDirsUpdate(
  selectedPaths: readonly string[],
  rawIgnoredDirs: unknown,
): { ok: true; ignoredDirs: string[]; nextSelected: string[] } | { ok: false; message: string } {
  const normalized = Array.isArray(rawIgnoredDirs)
    ? normalizeIgnoredDirs(rawIgnoredDirs as string[])
    : null;
  if (!normalized) {
    return {
      ok: false,
      message: "忽略目录必须是不含 .. 或反斜杠的项目内相对目录路径（最多 100 条）",
    };
  }
  return {
    ok: true,
    ignoredDirs: normalized,
    nextSelected: selectedPaths.filter((relPath) => !isFileUnderIgnoredDirs(relPath, normalized)),
  };
}
