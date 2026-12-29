export interface DocListItem {
  path: string;
  name: string;
  subDir: string;
  missing: boolean;
}

export interface DocDirectoryGroup {
  /** 一级目录名；根目录下直接放置的文件 key 为空串 "" */
  key: string;
  label: string;
  rows: DocListItem[];
  selectedCount: number;
}

function groupKeyOf(path: string): string {
  const slash = path.indexOf("/");
  return slash >= 0 ? path.slice(0, slash) : "";
}

function groupSortRank(key: string): number {
  if (key === "") return 0; // 根目录最前
  return key.startsWith(".") ? 2 : 1; // 普通目录居中，.opencode 等隐藏/Agent 目录沉底
}

/** 将过滤后的文档按一级目录分组并排序（根目录 → 普通目录 → 隐藏目录），统计每组已选数。 */
export function buildDocDirectoryGroups(
  items: readonly DocListItem[],
  selectedPaths: readonly string[],
  rootLabel: string,
): DocDirectoryGroup[] {
  const selectedSet = new Set(selectedPaths);
  const map = new Map<string, DocListItem[]>();
  for (const item of items) {
    const key = groupKeyOf(item.path);
    const bucket = map.get(key);
    if (bucket) bucket.push(item);
    else map.set(key, [item]);
  }
  return [...map.entries()]
    .sort(([left], [right]) => {
      const rankDiff = groupSortRank(left) - groupSortRank(right);
      if (rankDiff !== 0) return rankDiff;
      return left < right ? -1 : left > right ? 1 : 0;
    })
    .map(([key, rows]) => ({
      key,
      label: key === "" ? rootLabel : key,
      rows,
      selectedCount: rows.filter((row) => selectedSet.has(row.path)).length,
    }));
}

export function toDocListItem(path: string, rootLabel: string, missing = false): DocListItem {
  const slash = path.lastIndexOf("/");
  const name = slash >= 0 ? path.slice(slash + 1) : path;
  const key = groupKeyOf(path);
  let subDir = key === "" ? rootLabel : key;
  if (slash >= 0) {
    const restDir = path.slice(key.length + 1, slash);
    subDir = restDir ? restDir : key === "" ? rootLabel : key;
  }
  return { path, name, subDir, missing };
}
