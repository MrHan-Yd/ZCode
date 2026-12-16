import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type {
  GitCommandExecutionOptions,
  GitCommandExecutionResult,
  GitCommandProvider,
} from "../providers/gitCommandProvider.js";

// Windows CreateProcess 的命令行上限是 32,767 字符，且可执行文件路径、子命令、
// Git 的 `-c` 配置与提交消息都会计入。按 2 倍字符数估算并留出余量，超过预算时
// 把路径从 argv 移到 pathspec 文件，避免 Node/libuv 在启动 git 前抛出 ENAMETOOLONG。
export const GIT_ARGV_PATH_BUDGET_CHARS = 24 * 1024;

export function estimateGitArgvLength(args: readonly string[]): number {
  let total = 0;
  for (const arg of args) {
    // 参数可能需要加引号、转义；用 2 倍长度 + 引号/分隔符开销做保守估计。
    total += arg.length * 2 + 3;
  }
  return total;
}

export function shouldUseGitPathspecFile(
  baseArgs: readonly string[],
  paths: readonly string[],
): boolean {
  if (paths.length === 0) return false;
  return estimateGitArgvLength([...baseArgs, ...paths]) > GIT_ARGV_PATH_BUDGET_CHARS;
}

export function splitGitPathBatches(
  baseArgs: readonly string[],
  paths: readonly string[],
  options?: { maxPathsPerBatch?: number },
): string[][] {
  if (paths.length === 0) return [];
  const maxPathsPerBatch = Math.max(1, Math.floor(options?.maxPathsPerBatch ?? Number.POSITIVE_INFINITY));
  const baseLength = estimateGitArgvLength(baseArgs);
  const batches: string[][] = [];
  let current: string[] = [];
  let currentLength = baseLength;

  const flush = () => {
    if (current.length > 0) {
      batches.push(current);
      current = [];
      currentLength = baseLength;
    }
  };

  for (const path of paths) {
    const pathLength = estimateGitArgvLength([path]);
    if (
      current.length > 0 &&
      (current.length >= maxPathsPerBatch || currentLength + pathLength > GIT_ARGV_PATH_BUDGET_CHARS)
    ) {
      flush();
    }
    current.push(path);
    currentLength += pathLength;
  }
  flush();
  return batches;
}

export interface GitPathspecCommandOptions {
  cwd: string;
  /** 子命令与固定参数；路径由本函数追加，不要预先包含 `--` 或 pathspec。 */
  baseArgs: readonly string[];
  paths: readonly string[];
  timeoutMs?: number;
  maxOutputBytes?: number;
  env?: NodeJS.ProcessEnv;
}

/**
 * 执行支持 `--pathspec-from-file` 的 Git 命令（add / restore / commit / reset）。
 * 小批量保持 argv 形式；超过安全预算时写入临时 NUL 分隔文件，避免 Windows
 * 命令行长度上限导致的 `spawn ENAMETOOLONG`。
 */
export async function runGitCommandWithPathspecs(
  commandProvider: GitCommandProvider,
  options: GitPathspecCommandOptions,
): Promise<GitCommandExecutionResult> {
  const baseOptions: Omit<GitCommandExecutionOptions, "args"> = {
    cwd: options.cwd,
    timeoutMs: options.timeoutMs,
    maxOutputBytes: options.maxOutputBytes,
    env: options.env,
  };

  if (options.paths.length === 0) {
    return await commandProvider.run({
      ...baseOptions,
      args: [...options.baseArgs],
    });
  }

  if (!shouldUseGitPathspecFile(options.baseArgs, options.paths)) {
    return await commandProvider.run({
      ...baseOptions,
      args: [...options.baseArgs, "--", ...options.paths],
    });
  }

  const tempDir = await mkdtemp(join(tmpdir(), "zcode-git-pathspec-"));
  try {
    const pathspecPath = join(tempDir, "pathspec");
    await writeFile(pathspecPath, `${options.paths.join("\0")}\0`, "utf8");
    const normalizedPathspecPath = pathspecPath.replace(/\\/g, "/");
    return await commandProvider.run({
      ...baseOptions,
      args: [
        ...options.baseArgs,
        `--pathspec-from-file=${normalizedPathspecPath}`,
        "--pathspec-file-nul",
      ],
    });
  } finally {
    // 清理失败只影响临时目录是否残留，不能覆盖本次 Git 命令的结果或错误。
    await rm(tempDir, { recursive: true, force: true }).catch(() => undefined);
  }
}
