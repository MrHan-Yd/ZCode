/** 与 services/git/worktrees/gitWorktreeRepo 的 sanitizeWorktreeSlug 保持一致；UI 层独立实现避免跨包引用实现细节。 */
export function sanitizeWorktreeSlug(value: string): string {
  const slug = value
    .trim()
    .replace(/[\\/:*?"<>|\s]+/g, "-")
    .replace(/[^A-Za-z0-9._-]/g, "-")
    .replace(/-+/g, "-")
    .replace(/^[-.]+|[-.]+$/g, "")
    .slice(0, 48);
  return slug || "worktree";
}
