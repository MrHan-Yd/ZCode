/**
 * Project Memory 目录名（slug）与设置页项目匹配共用的归一化规则。
 *
 * 4.2.1 修复：旧实现只保留 ASCII `a-z0-9._-`，中文项目名会被整体折叠成通用兜底 `project`，
 * 导致 CLI 生成的记忆目录（`project-<hash>`）在设置页无法区分，容易被匹配到错误的项目。
 * 这里改用 Unicode 字母/数字保留中文，并按码点截断避免切坏代理对；CLI 写目录与 UI 匹配必须共用本模块。
 */

export const PROJECT_MEMORY_FALLBACK_SLUG = "project";
export const PROJECT_MEMORY_SLUG_MAX_CODE_POINTS = 48;
const PROJECT_MEMORY_SLUG_DROP_PATTERN = /[^\p{L}\p{N}_.-]+/gu;

function normalizeProjectMemorySlug(value: string): string {
  const collapse = value
    .toLowerCase()
    .replace(PROJECT_MEMORY_SLUG_DROP_PATTERN, "-")
    .replace(/^-+|-+$/g, "");
  return Array.from(collapse).slice(0, PROJECT_MEMORY_SLUG_MAX_CODE_POINTS).join("");
}

/** 生成目录名 slug；空结果回落到通用 `project`（与历史目录兼容）。 */
export function sanitizeProjectMemorySlug(value: string): string {
  const slug = normalizeProjectMemorySlug(value);
  return slug.length > 0 ? slug : PROJECT_MEMORY_FALLBACK_SLUG;
}

/**
 * 设置页匹配项目显示名用的 key。空/纯符号名称返回 null，不参与任何猜测匹配，
 * 避免通用兜底键把某个记忆目录错误分配给同名/无关项目。
 */
export function normalizeProjectMemoryMatchKey(value: string): string | null {
  const slug = normalizeProjectMemorySlug(value);
  return slug.length > 0 ? slug : null;
}
