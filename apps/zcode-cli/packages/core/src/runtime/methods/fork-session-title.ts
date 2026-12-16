/**
 * fork 子会话标题：只递增父标题末尾的 `(数字)`，没有则追加 `(2)`，不查库计数；
 * 同父重复 fork 允许同名，正文中非数字括号后缀原样保留。旧 `Fork of ...` 只作为普通父标题。
 */
export function buildForkedSessionTitle(parentTitle: string): string {
  return parentTitle.replace(
    /(?:\((\d+)\))?$/,
    (_suffix, number: string | undefined) => `(${BigInt(number ?? 1) + 1n})`,
  );
}
