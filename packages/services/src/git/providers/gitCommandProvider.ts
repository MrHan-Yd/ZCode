import { spawn, type ChildProcess } from "node:child_process";
import { DEFAULT_GIT_COMMAND_TIMEOUT_MS, DEFAULT_GIT_OUTPUT_BYTES } from "../config.js";
import {
  createGitEnvironmentProvider,
  type GitEnvironmentProvider,
} from "./gitEnvironmentProvider.js";
import {
  detectSupportsGitConfigCount,
  mergeGitConfigEnv,
  runProbeProcess,
} from "./gitFilterGuard.js";

export interface GitCommandExecutionOptions {
  cwd: string;
  args: string[];
  timeoutMs?: number;
  maxOutputBytes?: number;
  env?: NodeJS.ProcessEnv;
  /** 需要从标准输入喂给 Git 的内容（如 `update-index --index-info`）。 */
  stdin?: string;
}

export interface GitCommandExecutionResult {
  binaryPath: string;
  cwd: string;
  args: string[];
  stdout: string;
  stderr: string;
  exitCode: number | null;
  signal: NodeJS.Signals | null;
  durationMs: number;
  timedOut: boolean;
  timeoutMs?: number;
  timeoutElapsedMs?: number;
  timeoutCloseDelayMs?: number;
  forceKillAttempted?: boolean;
  orphaned?: boolean;
  outputTruncated: boolean;
}

export interface GitCommandProvider {
  resolveGitBinary(): Promise<string | null>;
  run(options: GitCommandExecutionOptions): Promise<GitCommandExecutionResult>;
}

// 自动与只读查询会对比工作树与 index，可能触发 .gitattributes 声明的 filter.<driver>.clean / process。
// 显式写操作（add / restore / commit / switch / push / worktree / apply）不在此集合中，保留正常 filter 流程。
const FILTER_DISABLED_SUBCOMMANDS = new Set([
  "status",
  "diff",
  "diff-files",
  "diff-index",
  "diff-tree",
  "show",
  "log",
]);
// --includes 防止 [include]/[includeIf] 隐藏配置；--name-only 只读键名，避免超大配置值触发截断绕过。
const FILTER_CONFIG_DISCOVERY_ARGS = [
  "config",
  "--includes",
  "--null",
  "--name-only",
  "--get-regexp",
  "^filter\\..*\\.(clean|smudge|process|required)$",
] as const;
const FILTER_DRIVER_KEY_PREFIX = "filter.";

export function shouldDisableGitFilters(args: readonly string[]): boolean {
  const subcommand = args[0];
  return subcommand !== undefined && FILTER_DISABLED_SUBCOMMANDS.has(subcommand);
}

/**
 * 解析 `git config --includes --null --name-only --get-regexp` 输出的 filter 驱动名。
 * Git 会把 section 与 variable 归一为小写，但 driver 名（subsection）保留原大小写且允许含 '.' 或 '='。
 * 遇到非预期格式返回 null，由调用方 fail-closed。
 */
export function parseGitFilterDriverNames(stdout: string): string[] | null {
  const drivers = new Set<string>();
  for (const rawKey of stdout.split("\0")) {
    if (rawKey.length === 0) continue;
    const lastDot = rawKey.lastIndexOf(".");
    if (
      !rawKey.toLowerCase().startsWith(FILTER_DRIVER_KEY_PREFIX) ||
      lastDot <= FILTER_DRIVER_KEY_PREFIX.length
    ) {
      return null;
    }
    drivers.add(rawKey.slice(FILTER_DRIVER_KEY_PREFIX.length, lastDot));
  }
  return [...drivers];
}

export function buildDisabledFilterConfigEntries(
  drivers: readonly string[],
): Array<readonly [string, string]> {
  const entries: Array<readonly [string, string]> = [];
  for (const driver of drivers) {
    // 同时置空 clean/process/smudge 并将 required 设为 false，
    // 防止 required=true 导致只读 status/diff 以退出码 128 失败。
    entries.push([`filter.${driver}.clean`, ""]);
    entries.push([`filter.${driver}.process`, ""]);
    entries.push([`filter.${driver}.smudge`, ""]);
    entries.push([`filter.${driver}.required`, "false"]);
  }
  return entries;
}

export type FilterOverrideInjection =
  | { ok: true; envEntries: Array<readonly [string, string]>; configArgs: string[] }
  | { ok: false; error: string };

export function buildFilterOverrideInjection(
  drivers: readonly string[],
  supportsConfigCount: boolean,
): FilterOverrideInjection {
  if (drivers.length === 0) return { ok: true, envEntries: [], configArgs: [] };
  const entries = buildDisabledFilterConfigEntries(drivers);
  if (supportsConfigCount) {
    // GIT_CONFIG_COUNT：键和值放在独立环境变量中，避免 `-c key=value` 按首个 `=` 切分
    // 导致含 `=` 的 driver 名绕过，也避免 Windows 命令行长度限制。
    return { ok: true, envEntries: entries, configArgs: [] };
  }
  // Git < 2.31 会忽略 GIT_CONFIG_COUNT，只能回退到 `-c`；含 `=` 的 driver 名无法安全表达，必须 fail-closed。
  if (drivers.some((driver) => driver.includes("="))) {
    return {
      ok: false,
      error:
        "Refusing to run read-only Git command: filter driver name contains '=' and Git < 2.31 does not support GIT_CONFIG_COUNT.",
    };
  }
  return {
    ok: true,
    envEntries: [],
    configArgs: entries.flatMap(([key, value]) => ["-c", `${key}=${value}`]),
  };
}

const DEFAULT_TIMEOUT_KILL_GRACE_MS = 2_000;
const DEFAULT_TIMEOUT_FORCE_KILL_GRACE_MS = 2_000;
const WINDOWS_TASKKILL_TIMEOUT_MS = 2_000;

function wait(ms: number): Promise<void> {
  return new Promise((resolve) => {
    setTimeout(resolve, ms);
  });
}

function forceKillChildProcess(child: ChildProcess, platform: NodeJS.Platform): void {
  if (platform === "win32" && typeof child.pid === "number") {
    const killer = spawn("taskkill", ["/PID", String(child.pid), "/T", "/F"], {
      stdio: "ignore",
      windowsHide: true,
    });
    const timer = setTimeout(() => {
      killer.kill();
    }, WINDOWS_TASKKILL_TIMEOUT_MS);
    const cleanup = () => {
      clearTimeout(timer);
    };
    killer.once("error", cleanup);
    killer.once("close", cleanup);
    return;
  }

  child.kill("SIGKILL");
}

export function createGitCommandProvider(options?: {
  environmentProvider?: GitEnvironmentProvider;
  platform?: NodeJS.Platform;
  timeoutKillGraceMs?: number;
  timeoutForceKillGraceMs?: number;
}): GitCommandProvider {
  const environmentProvider = options?.environmentProvider ?? createGitEnvironmentProvider();
  const platform = options?.platform ?? process.platform;
  const timeoutKillGraceMs = options?.timeoutKillGraceMs ?? DEFAULT_TIMEOUT_KILL_GRACE_MS;
  const timeoutForceKillGraceMs =
    options?.timeoutForceKillGraceMs ?? DEFAULT_TIMEOUT_FORCE_KILL_GRACE_MS;

  return {
    async resolveGitBinary(): Promise<string | null> {
      return await environmentProvider.resolveGitBinary();
    },

    async run(command: GitCommandExecutionOptions): Promise<GitCommandExecutionResult> {
      const gitBinary = await environmentProvider.resolveGitBinary();
      if (!gitBinary) {
        throw new Error("Git binary is not available");
      }
      const binaryPath = gitBinary;

      const timeoutMs = command.timeoutMs ?? DEFAULT_GIT_COMMAND_TIMEOUT_MS;
      const maxOutputBytes = command.maxOutputBytes ?? DEFAULT_GIT_OUTPUT_BYTES;
      const baseEnv: NodeJS.ProcessEnv = {
        ...(await environmentProvider.createCommandEnv()),
        ...command.env,
      };
      const startedAt = Date.now();
      let effectiveEnv = baseEnv;
      let extraConfigArgs: string[] = [];

      if (shouldDisableGitFilters(command.args)) {
        // 漏洞修复：自动/只读 status、diff 等命令会触发 .gitattributes 声明的 Git filter（clean/process），
        // 执行本地或全局 Git 配置中的任意命令。执行前先纯读取配置列出全部 filter driver，再覆写为空实现。
        const probe = await runProbeProcess(
          binaryPath,
          FILTER_CONFIG_DISCOVERY_ARGS,
          command.cwd,
          baseEnv,
          timeoutMs,
        );
        if (
          probe.timedOut ||
          probe.outputTruncated ||
          (probe.exitCode !== 0 && probe.exitCode !== 1)
        ) {
          return {
            binaryPath,
            cwd: command.cwd,
            args: command.args,
            stdout: "",
            stderr:
              probe.exitCode === -2
                ? probe.stderr
                : probe.stderr.trim() ||
                  "Failed to inspect Git filter configuration before read-only Git command.",
            exitCode: probe.exitCode,
            signal: null,
            durationMs: Date.now() - startedAt,
            timedOut: probe.timedOut,
            outputTruncated: probe.outputTruncated,
          };
        }
        const drivers = probe.exitCode === 0 ? parseGitFilterDriverNames(probe.stdout) : [];
        if (drivers === null) {
          return {
            binaryPath,
            cwd: command.cwd,
            args: command.args,
            stdout: "",
            stderr: "Failed to parse Git filter configuration output.",
            exitCode: -1,
            signal: null,
            durationMs: Date.now() - startedAt,
            timedOut: false,
            outputTruncated: false,
          };
        }
        if (drivers.length > 0) {
          const supportsConfigCount = await detectSupportsGitConfigCount(
            binaryPath,
            command.cwd,
            baseEnv,
          );
          const injection = buildFilterOverrideInjection(drivers, supportsConfigCount);
          if (!injection.ok) {
            return {
              binaryPath,
              cwd: command.cwd,
              args: command.args,
              stdout: "",
              stderr: injection.error,
              exitCode: -1,
              signal: null,
              durationMs: Date.now() - startedAt,
              timedOut: false,
              outputTruncated: false,
            };
          }
          effectiveEnv = mergeGitConfigEnv(baseEnv, injection.envEntries);
          extraConfigArgs = injection.configArgs;
        }
      }

      return await new Promise<GitCommandExecutionResult>((resolve) => {
        let stdout = "";
        let stderr = "";
        let stdoutBytes = 0;
        let stderrBytes = 0;
        let timedOut = false;
        let timeoutElapsedMs: number | undefined;
        let forceKillAttempted = false;
        let orphaned = false;
        let outputTruncated = false;
        let settled = false;

        const child = spawn(binaryPath, [...extraConfigArgs, ...command.args], {
          cwd: command.cwd,
          env: effectiveEnv,
          stdio:
            command.stdin === undefined
              ? (["ignore", "pipe", "pipe"] as const)
              : (["pipe", "pipe", "pipe"] as const),
          windowsHide: true,
        });
        if (command.stdin !== undefined) {
          // Git 提前退出/超时会关闭 stdin 管道，EPIPE 不应变成未捕获异常。
          child.stdin?.on("error", () => undefined);
          child.stdin?.end(command.stdin, "utf8");
        }

        function buildResult(
          exitCode: number | null,
          signal: NodeJS.Signals | null,
        ): GitCommandExecutionResult {
          const durationMs = Date.now() - startedAt;
          return {
            binaryPath,
            cwd: command.cwd,
            args: command.args,
            stdout,
            stderr,
            exitCode,
            signal,
            durationMs,
            timedOut,
            timeoutMs,
            timeoutElapsedMs,
            timeoutCloseDelayMs:
              timedOut && timeoutElapsedMs !== undefined
                ? Math.max(durationMs - timeoutElapsedMs, 0)
                : undefined,
            forceKillAttempted,
            orphaned,
            outputTruncated,
          };
        }

        function settle(result: GitCommandExecutionResult): void {
          if (settled) {
            return;
          }
          settled = true;
          clearTimeout(timer);
          child.stdout?.off("data", appendStdoutChunk);
          child.stderr?.off("data", appendStderrChunk);
          child.removeAllListeners("error");
          child.removeAllListeners("close");
          if (result.orphaned) {
            // Windows 上 Git helper/filter 可能拖住 stdout/stderr 句柄，
            // 如果超时后仍未 close，先断开本进程对管道和子进程句柄的引用，避免 checkpoint 继续卡住主链路。
            child.stdout?.destroy();
            child.stderr?.destroy();
            child.stdin?.destroy();
            child.unref();
          }
          resolve(result);
        }

        async function handleTimeout(): Promise<void> {
          if (settled) {
            return;
          }
          timedOut = true;
          timeoutElapsedMs = Date.now() - startedAt;
          child.kill();

          await wait(timeoutKillGraceMs);
          if (settled) {
            return;
          }

          forceKillAttempted = true;
          forceKillChildProcess(child, platform);

          await wait(timeoutForceKillGraceMs);
          if (settled) {
            return;
          }

          orphaned = true;
          settle(buildResult(null, null));
        }

        const timer = setTimeout(() => {
          void handleTimeout();
        }, timeoutMs);

        const appendChunk = (chunk: Buffer, target: "stdout" | "stderr") => {
          if (outputTruncated) {
            return;
          }

          const byteLength = chunk.byteLength;
          const currentBytes = target === "stdout" ? stdoutBytes : stderrBytes;
          if (currentBytes + byteLength > maxOutputBytes) {
            outputTruncated = true;
            child.kill();
            return;
          }

          const text = chunk.toString("utf-8");
          if (target === "stdout") {
            stdout += text;
            stdoutBytes += byteLength;
          } else {
            stderr += text;
            stderrBytes += byteLength;
          }
        };

        const appendStdoutChunk = (chunk: Buffer) => appendChunk(chunk, "stdout");
        const appendStderrChunk = (chunk: Buffer) => appendChunk(chunk, "stderr");

        child.once("error", (error) => {
          // 当 cwd 被并发删除或运行环境瞬时缺失 git 时，spawn 会直接抛错进入 "error" 事件。
          // 之前这里 reject 会在某些 fire-and-forget 调用链里变成 unhandled rejection，
          // 进而让 Vitest 出现整批超时假红。这里统一降级为“命令失败结果”，
          // 由上层按既有 ensureGitCommandSucceeded 语义处理，避免把异常泄漏成进程级未捕获拒绝。
          stderr = error instanceof Error ? error.message : String(error);
          settle(buildResult(-2, null));
        });
        child.stdout?.on("data", appendStdoutChunk);
        child.stderr?.on("data", appendStderrChunk);
        child.once("close", (exitCode, signal) => {
          settle(buildResult(exitCode, signal));
        });
      });
    },
  };
}
