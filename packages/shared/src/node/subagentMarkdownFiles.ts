import { readdir } from "node:fs/promises";
import { basename, join } from "node:path";

const AGENT_MARKDOWN_PATTERN = /\.(?:md|markdown)$/iu;
// 文件锁与被锁文件同目录同名：`<agent>.md.lock` 是一个目录。它只承载 owner 元数据，
// 不是内容目录；扫描时整体跳过，否则会递归进入正在被并发释放的锁目录。
const LOCK_DIRECTORY_PATTERN = /\.(?:md|markdown)\.lock$/iu;

export function isSubagentLockDirectoryName(name: string): boolean {
  return LOCK_DIRECTORY_PATTERN.test(name);
}

/**
 * 递归列出 agent 根目录下的 Markdown 文件。
 *
 * 扫描与写入并发时目录可能在 `readdir` 前消失（锁释放、用户删除）；`ENOENT` /
 * `ENOTDIR` 按空目录处理，避免一次竞态让整个子智能体目录加载失败。
 */
export async function listSubagentMarkdownFiles(root: string): Promise<string[]> {
  // 调用方可能把子目录直接丢进来；锁目录自身永远不是 agent 根。
  if (isSubagentLockDirectoryName(basename(root))) return [];
  const result = await collect(root);
  return result.sort((left, right) => left.localeCompare(right));
}

async function collect(directory: string): Promise<string[]> {
  let entries;
  try {
    entries = await readdir(directory, { withFileTypes: true });
  } catch (error) {
    if (isMissingDirectoryError(error)) return [];
    throw error;
  }

  const result: string[] = [];
  for (const entry of entries) {
    const path = join(directory, entry.name);
    if (entry.isDirectory()) {
      if (isSubagentLockDirectoryName(entry.name)) continue;
      result.push(...(await collect(path)));
      continue;
    }
    if (entry.isFile() && AGENT_MARKDOWN_PATTERN.test(entry.name)) {
      result.push(path);
    }
  }
  return result;
}

function isMissingDirectoryError(error: unknown): boolean {
  const code =
    typeof error === "object" && error !== null && "code" in error
      ? (error as { code?: unknown }).code
      : undefined;
  return code === "ENOENT" || code === "ENOTDIR";
}
