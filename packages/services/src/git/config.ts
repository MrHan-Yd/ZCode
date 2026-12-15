import { join } from "node:path";

export const DEFAULT_GIT_DISCOVERY_TIMEOUT_MS = 3_000;
export const DEFAULT_GIT_COMMAND_TIMEOUT_MS = 15_000;
// `git commit` 是显式用户动作，可能被仓库 hook、杀软扫描或大仓库对象写入拖长；
// 通用 15s 超时会把仍在正常执行的提交误判为失败，并在 Windows 上留下 index.lock。
// 与 push/pull 保持一致，单独放宽到 10 分钟。
export const DEFAULT_GIT_COMMIT_TIMEOUT_MS = 10 * 60_000;
// `git push` 可能会被仓库的 pre-push hook 阻塞较长时间（例如执行 `pnpm test`）。
// 继续沿用普通 Git 命令的 15s 超时会把显式 push 误判成失败，因此单独放宽 push 超时。
export const DEFAULT_GIT_PUSH_TIMEOUT_MS = 10 * 60_000;
// `git pull` 要等网络往返，还可能触发 post-merge 等 hook。沿用普通命令的 15s 会把
// 慢网络下的正常拉取误判成失败，因此和 push 一样单独放宽超时。
export const DEFAULT_GIT_PULL_TIMEOUT_MS = 10 * 60_000;
export const DEFAULT_GIT_DIFF_TIMEOUT_MS = 20_000;
export const DEFAULT_GIT_OUTPUT_BYTES = 512 * 1024;
// pre-push hook 可能会输出完整测试日志；继续沿用普通 Git 命令的 512KB 上限，
// 会在真正 push 完成前因为日志过多被截断终止。这里仅给 push 单独放宽输出配额。
export const DEFAULT_GIT_PUSH_OUTPUT_BYTES = 8 * 1024 * 1024;
// 拉取一个远端大改动时 `git pull` 会打印逐文件统计；沿用 512KB 会在命令成功前被截断，
// 反而把成功的拉取报成失败。这里同样单独放宽。
export const DEFAULT_GIT_PULL_OUTPUT_BYTES = 8 * 1024 * 1024;
export const DEFAULT_GIT_DIFF_BYTES = 1024 * 1024;
export const GIT_UNTRACKED_STAT_MAX_BYTES = 1024 * 1024;
export const GIT_UNTRACKED_STAT_CHUNK_BYTES = 64 * 1024;
export const GIT_UNTRACKED_STAT_CONCURRENCY = 4;

const WINDOWS_GIT_BINARY_CANDIDATES = [
  join(
    process.env.ProgramW6432 ?? process.env.ProgramFiles ?? "C:\\Program Files",
    "Git",
    "cmd",
    "git.exe",
  ),
  join(
    process.env.ProgramW6432 ?? process.env.ProgramFiles ?? "C:\\Program Files",
    "Git",
    "bin",
    "git.exe",
  ),
  join(process.env["ProgramFiles(x86)"] ?? "C:\\Program Files (x86)", "Git", "cmd", "git.exe"),
  join(process.env["ProgramFiles(x86)"] ?? "C:\\Program Files (x86)", "Git", "bin", "git.exe"),
];
const GIT_LOCAL_ENV_VARS = new Set([
  "GIT_ALTERNATE_OBJECT_DIRECTORIES",
  "GIT_COMMON_DIR",
  "GIT_CONFIG",
  "GIT_CONFIG_COUNT",
  "GIT_CONFIG_PARAMETERS",
  "GIT_DIR",
  "GIT_GRAFT_FILE",
  "GIT_IMPLICIT_WORK_TREE",
  "GIT_INDEX_FILE",
  "GIT_INTERNAL_SUPER_PREFIX",
  "GIT_NAMESPACE",
  "GIT_OBJECT_DIRECTORY",
  "GIT_PREFIX",
  "GIT_REPLACE_REF_BASE",
  "GIT_SHALLOW_FILE",
  "GIT_WORK_TREE",
]);
const GIT_CONFIG_INDEXED_ENV_PATTERN = /^GIT_CONFIG_(KEY|VALUE)_\d+$/i;
const FIXED_GIT_COMMAND_ENV = {
  GIT_OPTIONAL_LOCKS: "0",
  GIT_PAGER: "cat",
  PAGER: "cat",
  TERM: "dumb",
  LC_ALL: "C",
  LANG: "C",
} as const;
const FIXED_GIT_COMMAND_ENV_KEYS = new Set(Object.keys(FIXED_GIT_COMMAND_ENV));

export function getGitBinaryCandidates(): string[] {
  const candidates = [process.env.ZCODE_GIT_BINARY?.trim(), "git"];
  if (process.platform === "win32") {
    candidates.push(...WINDOWS_GIT_BINARY_CANDIDATES);
  }

  return candidates.filter((candidate): candidate is string => Boolean(candidate));
}

/**
 * `extraEnv` 用来叠加 host 显式下发的网络环境（设置页代理）。
 * host 启动时已把 HTTP(S)_PROXY 从 process.env 剥离，只给工具子进程恢复，
 * 所以 git 必须靠这份注入拿到代理，且设置页的值要覆盖任何继承来的同名变量。
 */
export function getGitCommandEnv(
  extraEnv?: Record<string, string>,
  baseEnv: NodeJS.ProcessEnv = process.env,
): NodeJS.ProcessEnv {
  const env: NodeJS.ProcessEnv = {};

  // pre-push hook 或宿主环境会向子进程注入 GIT_DIR/GIT_WORK_TREE/GIT_CONFIG_* 等变量。
  // 如果原样透传，Git 服务命令会“串仓”或与产品注入的 GIT_CONFIG_COUNT 覆写冲突。
  // 这里按大小写无关规则清理（兼容 Windows 环境变量大小写不敏感），再叠加 ZCode 约束变量。
  for (const [key, value] of Object.entries(baseEnv)) {
    const upper = key.toUpperCase();
    if (
      GIT_LOCAL_ENV_VARS.has(upper) ||
      GIT_CONFIG_INDEXED_ENV_PATTERN.test(key) ||
      FIXED_GIT_COMMAND_ENV_KEYS.has(upper)
    ) {
      continue;
    }
    env[key] = value;
  }

  return {
    ...env,
    ...FIXED_GIT_COMMAND_ENV,
    ...extraEnv,
  };
}

export function getGitNullDevicePath(): string {
  return process.platform === "win32" ? "NUL" : "/dev/null";
}

export function normalizeGitPath(path: string): string {
  return path.replace(/\\/g, "/");
}

export function normalizeWorkspaceInRepoPath(path: string): string {
  const normalized = normalizeGitPath(path)
    .replace(/^\.?\//, "")
    .replace(/\/+$/, "");
  return normalized.length > 0 ? normalized : ".";
}

export function isPathInWorkspaceScope(
  repoRelativePath: string,
  workspaceInRepoPath: string,
): boolean {
  const normalizedPath = normalizeGitPath(repoRelativePath).replace(/^\.?\//, "");
  const normalizedWorkspace = normalizeWorkspaceInRepoPath(workspaceInRepoPath);
  if (normalizedWorkspace === ".") {
    return true;
  }

  return (
    normalizedPath === normalizedWorkspace || normalizedPath.startsWith(`${normalizedWorkspace}/`)
  );
}

export function toWorkspaceRelativeGitPath(
  repoRelativePath: string,
  workspaceInRepoPath: string,
): string {
  const normalizedPath = normalizeGitPath(repoRelativePath).replace(/^\.?\//, "");
  const normalizedWorkspace = normalizeWorkspaceInRepoPath(workspaceInRepoPath);
  if (normalizedWorkspace === ".") {
    return normalizedPath;
  }

  if (normalizedPath === normalizedWorkspace) {
    return ".";
  }

  return normalizedPath.startsWith(`${normalizedWorkspace}/`)
    ? normalizedPath.slice(normalizedWorkspace.length + 1)
    : normalizedPath;
}
