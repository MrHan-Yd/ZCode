import { realpathSync } from "node:fs";
import { delimiter, isAbsolute, resolve } from "node:path";
import { analyzeBashCommand, type BashCommandInvocation } from "./bash-command-parser.js";
import type { BashReadonlyRuntimeContext } from "./bash-git-runtime-safety.js";

/**
 * 修复原因（4.2.1）：Git 目录变更必须限制在当前 workspace/仓库范围内。
 * 旧实现只看命令本身是否只读，没有检查以下会让 git 改到别的仓库/目录的路径：
 * - `git -C <dir>` / `--git-dir` / `--work-tree` / `-c core.worktree=...`
 * - `cd <outside> && git ...`（同一命令内先切换目录再执行 git）
 * - `GIT_DIR=/outside/.git git ...` 等环境变量注入
 * 这里按命令顺序跟踪静态 cd 目标并校验所有 git 目录/环境覆盖；解析不出来的动态路径一律按越界处理。
 */
export interface GitWorkspaceEscape {
  commandText: string;
  reason: string;
}

const GIT_REPO_PATH_ENV_KEYS = new Set([
  "GIT_DIR",
  "GIT_WORK_TREE",
  "GIT_COMMON_DIR",
  "GIT_INDEX_FILE",
  "GIT_OBJECT_DIRECTORY",
  "GIT_ALTERNATE_OBJECT_DIRECTORIES",
  "GIT_GRAFT_FILE",
  "GIT_SHALLOW_FILE",
  "GIT_NAMESPACE",
  "GIT_IMPLICIT_WORK_TREE",
  "GIT_INTERNAL_SUPER_PREFIX",
]);
const GIT_CONFIG_ENV_KEYS = new Set(["GIT_CONFIG", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT"]);
const GIT_CONFIG_INDEXED_ENV_KEY = /^GIT_CONFIG_(KEY|VALUE)_\d+$/i;
const GIT_ESCAPING_CONFIG_KEY = /^core\.(worktree|bare|hookspath)$/i;

interface UnwrappedGitInvocation {
  argv: string[];
  envAssignments: Array<{ name: string; value: string | undefined }>;
  envCwd?: string;
  dynamicEnvCwd?: boolean;
}

function unwrapCommandInvocation(invocation: BashCommandInvocation): UnwrappedGitInvocation {
  const envAssignments = invocation.envAssignments.flatMap((assignment) =>
    assignment.name ? [{ name: assignment.name, value: assignment.value }] : [],
  );
  let words = [...invocation.argv];
  let envCwd: string | undefined;
  let dynamicEnvCwd = false;
  for (;;) {
    const name = words[0];
    if (name === "command") {
      let index = 1;
      while (words[index] && /^-p+$/.test(words[index]!)) index += 1;
      if (words[index] === "--") index += 1;
      if (index >= words.length || words[index]?.startsWith("-")) {
        return { argv: words, envAssignments };
      }
      words = words.slice(index);
      continue;
    }
    if (name === "builtin" || name === "noglob") {
      const index = name === "builtin" && words[1] === "--" ? 2 : 1;
      if (index >= words.length) return { argv: words, envAssignments };
      words = words.slice(index);
      continue;
    }
    if (name === "env") {
      let index = 1;
      let envOptionsDone = false;
      while (index < words.length) {
        const token = words[index]!;
        if (!envOptionsDone && token === "--") {
          envOptionsDone = true;
          index += 1;
          continue;
        }
        if (!envOptionsDone && (token === "-u" || token === "--unset")) {
          index += 2;
          continue;
        }
        if (!envOptionsDone && token.startsWith("--unset=")) {
          index += 1;
          continue;
        }
        if (!envOptionsDone && (token === "-C" || token === "--chdir")) {
          const value = words[index + 1];
          if (!value) dynamicEnvCwd = true;
          else envCwd = value;
          index += 2;
          continue;
        }
        if (!envOptionsDone && token.startsWith("--chdir=")) {
          envCwd = token.slice("--chdir=".length);
          index += 1;
          continue;
        }
        if (!envOptionsDone && token.startsWith("-")) {
          index += 1;
          continue;
        }
        const equals = token.indexOf("=");
        if (
          !envOptionsDone &&
          equals > 0 &&
          /^[A-Za-z_][A-Za-z0-9_]*$/.test(token.slice(0, equals))
        ) {
          envAssignments.push({ name: token.slice(0, equals), value: token.slice(equals + 1) });
          index += 1;
          continue;
        }
        break;
      }
      words = words.slice(index);
      if (words.length === 0) {
        return {
          argv: words,
          envAssignments,
          ...(envCwd ? { envCwd } : {}),
          ...(dynamicEnvCwd ? { dynamicEnvCwd } : {}),
        };
      }
      continue;
    }
    return {
      argv: words,
      envAssignments,
      ...(envCwd ? { envCwd } : {}),
      ...(dynamicEnvCwd ? { dynamicEnvCwd } : {}),
    };
  }
}

function normalizePathForScope(path: string, base: string): string {
  const resolved = isAbsolute(path) ? resolve(path) : resolve(base, path);
  try {
    return normalizeCanonicalPath(realpathSync.native(resolved));
  } catch {
    return normalizeCanonicalPath(resolved);
  }
}

function normalizeCanonicalPath(path: string): string {
  return path.replace(/\\/g, "/").normalize("NFC").toLowerCase();
}

function pathIsSameOrInside(path: string, base: string): boolean {
  const normalizedBase = base.endsWith("/") ? base : `${base}/`;
  return path === base || path.startsWith(normalizedBase);
}

function isPathInsideWorkspace(path: string, workspaceRoot: string): boolean {
  const normalizedPath = normalizePathForScope(path, workspaceRoot);
  const normalizedRoot = normalizePathForScope(workspaceRoot, workspaceRoot);
  return pathIsSameOrInside(normalizedPath, normalizedRoot);
}

function resolveScopeBase(
  context: BashReadonlyRuntimeContext | undefined,
): { base: string; root: string } | null {
  const root = context?.workspaceRoot?.trim() || context?.workingDirectory?.trim();
  if (!root) return null;
  const base = context?.workingDirectory?.trim() || root;
  return { base, root };
}

function pathValuesFromEnvValue(value: string): string[] {
  // Windows 盘符自带冒号，必须按当前平台 PATH 分隔符拆分，否则 C:... 会被截断误判越界。
  return value
    .split(delimiter)
    .map((part) => part.trim())
    .filter(Boolean);
}

function checkGitConfigValue(
  key: string,
  value: string | undefined,
  workspaceRoot: string,
): string | null {
  if (!GIT_ESCAPING_CONFIG_KEY.test(key.trim())) return null;
  if (value === undefined || value.length === 0) {
    return `git config ${key} is dynamic or empty`;
  }
  if (key.trim().toLowerCase() === "core.bare") {
    return value.trim().toLowerCase() === "true" ? "git config core.bare=true" : null;
  }
  const path = value.trim();
  if (/^~/.test(path)) return `git config ${key} points outside workspace`;
  if (!isPathInsideWorkspace(path, workspaceRoot)) {
    return `git config ${key} points outside workspace`;
  }
  return null;
}

export function findGitWorkspaceEscape(
  commands: readonly BashCommandInvocation[],
  context?: BashReadonlyRuntimeContext,
): GitWorkspaceEscape | null {
  const scope = resolveScopeBase(context);
  if (!scope) return null;
  const { base: initialBase, root: workspaceRoot } = scope;
  let currentDir: string | null = initialBase;

  for (const command of commands) {
    const unwrapped = unwrapCommandInvocation(command);
    const executable = unwrapped.argv[0];
    if (!executable) continue;
    if (executable === "cd" || executable === "pushd" || executable === "popd") {
      if (executable === "popd") {
        // 没有完整维护目录栈时无法静态证明仍在 workspace 内，保守视为未知目录。
        currentDir = null;
        continue;
      }
      const target = unwrapped.argv[1];
      if (!target || target === "-" || unwrapped.argv.length > 2) {
        currentDir = null;
        continue;
      }
      currentDir = isAbsolute(target)
        ? resolve(target)
        : currentDir
          ? resolve(currentDir, target)
          : null;
      continue;
    }
    if (executable !== "git") continue;

    if (unwrapped.dynamicEnvCwd) {
      return { commandText: command.commandText, reason: "env --chdir target is dynamic" };
    }
    const baseDir = unwrapped.envCwd
      ? isAbsolute(unwrapped.envCwd)
        ? unwrapped.envCwd
        : currentDir
          ? resolve(currentDir, unwrapped.envCwd)
          : null
      : currentDir;
    if (!baseDir) {
      return {
        commandText: command.commandText,
        reason: "git runs after an untracked directory change",
      };
    }
    if (!isPathInsideWorkspace(baseDir, workspaceRoot)) {
      return { commandText: command.commandText, reason: "git runs outside the current workspace" };
    }

    // 1. 环境变量覆盖（GIT_DIR/GIT_WORK_TREE/GIT_CONFIG_* 等）
    for (const assignment of unwrapped.envAssignments) {
      const upper = assignment.name.toUpperCase();
      const isPathEnv =
        GIT_REPO_PATH_ENV_KEYS.has(upper) ||
        GIT_CONFIG_ENV_KEYS.has(upper) ||
        GIT_CONFIG_INDEXED_ENV_KEY.test(upper);
      if (!isPathEnv) continue;
      if (assignment.value === undefined) {
        return {
          commandText: command.commandText,
          reason: `git environment ${assignment.name} is dynamic`,
        };
      }
      if (GIT_CONFIG_ENV_KEYS.has(upper) || GIT_CONFIG_INDEXED_ENV_KEY.test(upper)) {
        const configText = assignment.value;
        const configMatch = configText.match(
          /core\.(?:worktree|bare|hooksPath)(?:=|\s+)([^\s'"]+)/i,
        );
        if (configMatch) {
          const configKey = `core.${configText.slice(configText.toLowerCase().indexOf("core.") + 5).split(/[=\s]/u)[0] ?? ""}`;
          const escape = checkGitConfigValue(configKey, configMatch[1], workspaceRoot);
          if (escape) return { commandText: command.commandText, reason: escape };
        } else if (/core\.(worktree|bare|hooksPath)/i.test(configText)) {
          return {
            commandText: command.commandText,
            reason: `git config via ${assignment.name} changes repository layout`,
          };
        } else if (upper === "GIT_CONFIG" || upper === "GIT_CONFIG_PARAMETERS") {
          for (const candidate of pathValuesFromEnvValue(assignment.value)) {
            if (
              (isAbsolute(candidate) || candidate.includes("..")) &&
              !isPathInsideWorkspace(candidate, workspaceRoot)
            ) {
              return {
                commandText: command.commandText,
                reason: `git config via ${assignment.name} points outside workspace`,
              };
            }
          }
        }
        continue;
      }
      for (const candidate of pathValuesFromEnvValue(assignment.value)) {
        if (!isPathInsideWorkspace(candidate, baseDir)) {
          return {
            commandText: command.commandText,
            reason: `git environment ${assignment.name} points outside workspace`,
          };
        }
      }
    }

    // 2. Git 全局参数里的目录/配置覆盖
    let gitDir = baseDir;
    let index = 1;
    while (index < unwrapped.argv.length) {
      const arg = unwrapped.argv[index]!;
      if (!arg.startsWith("-")) break;
      if (arg === "-C" || arg.startsWith("-C")) {
        const value = arg === "-C" ? unwrapped.argv[index + 1] : arg.slice(2);
        if (!value) {
          return { commandText: command.commandText, reason: "git -C target is missing" };
        }
        if (command.hasDynamicWords) {
          return { commandText: command.commandText, reason: "git -C target is dynamic" };
        }
        gitDir = isAbsolute(value) ? resolve(value) : resolve(gitDir, value);
        if (!isPathInsideWorkspace(gitDir, workspaceRoot)) {
          return {
            commandText: command.commandText,
            reason: "git -C points outside the current workspace",
          };
        }
        index += arg === "-C" ? 2 : 1;
        continue;
      }
      if (arg === "-c" || arg.startsWith("-c")) {
        const value = arg === "-c" ? unwrapped.argv[index + 1] : arg.slice(2);
        if (!value) {
          return { commandText: command.commandText, reason: "git -c value is missing" };
        }
        if (command.hasDynamicWords) {
          return { commandText: command.commandText, reason: "git -c value is dynamic" };
        }
        const equals = value.indexOf("=");
        const key = equals >= 0 ? value.slice(0, equals) : value;
        const configValue = equals >= 0 ? value.slice(equals + 1) : undefined;
        const configEscape = checkGitConfigValue(key, configValue, workspaceRoot);
        if (configEscape) return { commandText: command.commandText, reason: configEscape };
        index += arg === "-c" ? 2 : 1;
        continue;
      }
      const valueFlag = arg.match(
        /^(--git-dir|--work-tree|--namespace|--super-prefix|--shallow-file|--exec-path|--attr-source|--config-env)(?:=(.*))?$/,
      );
      if (valueFlag) {
        const value = valueFlag[2] ?? unwrapped.argv[index + 1];
        if (!value) {
          return {
            commandText: command.commandText,
            reason: `git ${valueFlag[1]} value is missing`,
          };
        }
        if (command.hasDynamicWords) {
          return {
            commandText: command.commandText,
            reason: `git ${valueFlag[1]} value is dynamic`,
          };
        }
        if (valueFlag[1] === "--config-env") {
          const equals = value.indexOf("=");
          const key = equals >= 0 ? value.slice(0, equals) : value;
          const envName = equals >= 0 ? value.slice(equals + 1) : undefined;
          const envValue = envName
            ? unwrapped.envAssignments.find((item) => item.name === envName)?.value
            : undefined;
          if (GIT_ESCAPING_CONFIG_KEY.test(key.trim())) {
            const configEscape = checkGitConfigValue(key, envValue, workspaceRoot);
            if (configEscape) return { commandText: command.commandText, reason: configEscape };
          }
        } else if (valueFlag[1] === "--git-dir" || valueFlag[1] === "--work-tree") {
          const candidate = isAbsolute(value) ? value : resolve(gitDir, value);
          if (!isPathInsideWorkspace(candidate, workspaceRoot)) {
            return {
              commandText: command.commandText,
              reason: `git ${valueFlag[1]} points outside the current workspace`,
            };
          }
        }
        index += valueFlag[2] === undefined ? 2 : 1;
        continue;
      }
      if (arg === "--no-pager" || arg === "--paginate" || arg === "-p" || arg === "-P") {
        index += 1;
        continue;
      }
      if (arg !== "--") {
        return {
          commandText: command.commandText,
          reason: `unsupported git global option ${arg}`,
        };
      }
      break;
    }
    currentDir = gitDir;
  }
  return null;
}

export function findGitWorkspaceEscapeInCommand(
  command: string,
  context?: BashReadonlyRuntimeContext,
): GitWorkspaceEscape | null {
  const analysis = analyzeBashCommand(command);
  if (analysis.hasParseErrors) return null;
  return findGitWorkspaceEscape(analysis.commands, context);
}
