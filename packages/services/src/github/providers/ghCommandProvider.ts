import { spawn } from "node:child_process";
import { join } from "node:path";
import { createServiceLogger } from "#src/logger/serviceLogger.js";
import { getGitCommandEnv } from "../../git/config.js";

const log = createServiceLogger("gh-env");

const DEFAULT_GH_DISCOVERY_TIMEOUT_MS = 3_000;
const DEFAULT_GH_COMMAND_TIMEOUT_MS = 20_000;
const DEFAULT_GH_OUTPUT_BYTES = 2 * 1024 * 1024;

export interface GhCommandResult {
  stdout: string;
  stderr: string;
  exitCode: number | null;
  timedOut: boolean;
  outputTruncated: boolean;
}

export interface GhCommandProvider {
  resolveGhBinary(): Promise<string | null>;
  run(args: string[], options: { cwd: string; timeoutMs?: number }): Promise<GhCommandResult>;
}

export interface GhCommandProviderOptions {
  /** ZCode GitHub 账号 token；缺省时让 gh 使用自己的登录态。 */
  getToken?: () => Promise<string | null>;
  /** 设置页网络环境（代理）；与 git 共用同一份 host 解析。 */
  networkEnv?: () => Promise<Record<string, string>>;
  platform?: NodeJS.Platform;
}

function getGhBinaryCandidates(platform: NodeJS.Platform): string[] {
  const candidates = [process.env.ZCODE_GH_BINARY?.trim(), "gh"];
  if (platform === "win32") {
    const programFiles = process.env.ProgramW6432 ?? process.env.ProgramFiles ?? "C:\\Program Files";
    const localAppData = process.env.LOCALAPPDATA;
    candidates.push(join(programFiles, "GitHub CLI", "gh.exe"));
    if (localAppData) {
      candidates.push(join(localAppData, "GitHubCLI", "gh.exe"));
    }
  }
  return candidates.filter((candidate): candidate is string => Boolean(candidate));
}

async function canExecuteGh(candidate: string, env: NodeJS.ProcessEnv): Promise<boolean> {
  return await new Promise<boolean>((resolve) => {
    const child = spawn(candidate, ["--version"], {
      env,
      stdio: "ignore",
      windowsHide: true,
    });
    const timer = setTimeout(() => {
      child.kill();
      resolve(false);
    }, DEFAULT_GH_DISCOVERY_TIMEOUT_MS);
    child.once("error", () => {
      clearTimeout(timer);
      resolve(false);
    });
    child.once("close", (code) => {
      clearTimeout(timer);
      resolve(code === 0);
    });
  });
}

export function createGhCommandProvider(options: GhCommandProviderOptions = {}): GhCommandProvider {
  const platform = options.platform ?? process.platform;
  let cachedBinaryPromise: Promise<string | null> | null = null;

  async function buildEnv(): Promise<NodeJS.ProcessEnv> {
    const networkEnv = options.networkEnv ? await options.networkEnv() : undefined;
    const env = getGitCommandEnv(networkEnv);
    env.GH_PROMPT_DISABLED = "1";
    env.GH_NO_UPDATE_NOTIFIER = "1";
    env.NO_COLOR = "1";
    env.CLICOLOR = "0";
    if (options.getToken) {
      const token = await options.getToken();
      if (token) {
        // 只注入环境，不写日志：token 属于凭据，不能出现在诊断输出里。
        env.GH_TOKEN = token;
      }
    }
    return env;
  }

  return {
    async resolveGhBinary(): Promise<string | null> {
      if (cachedBinaryPromise) {
        return await cachedBinaryPromise;
      }
      cachedBinaryPromise = (async () => {
        const env = getGitCommandEnv();
        for (const candidate of getGhBinaryCandidates(platform)) {
          if (await canExecuteGh(candidate, env)) {
            return candidate;
          }
        }
        log.warn(undefined, "未找到可用的 gh 二进制，变更请求面板将不可用", {
          ghBinaryOverride: process.env.ZCODE_GH_BINARY ?? null,
        });
        return null;
      })();
      return await cachedBinaryPromise;
    },

    async run(args, runOptions): Promise<GhCommandResult> {
      const binary = await this.resolveGhBinary();
      if (!binary) {
        throw new Error("GitHub CLI is not available");
      }
      const env = await buildEnv();
      const timeoutMs = runOptions.timeoutMs ?? DEFAULT_GH_COMMAND_TIMEOUT_MS;

      return await new Promise<GhCommandResult>((resolve) => {
        let stdout = "";
        let stderr = "";
        let stdoutBytes = 0;
        let stderrBytes = 0;
        let timedOut = false;
        let outputTruncated = false;
        let settled = false;

        const child = spawn(binary, args, {
          cwd: runOptions.cwd,
          env,
          stdio: ["ignore", "pipe", "pipe"],
          windowsHide: true,
        });

        const settle = (exitCode: number | null) => {
          if (settled) return;
          settled = true;
          clearTimeout(timer);
          child.stdout?.off("data", onStdout);
          child.stderr?.off("data", onStderr);
          child.removeAllListeners("error");
          child.removeAllListeners("close");
          resolve({ stdout, stderr, exitCode, timedOut, outputTruncated });
        };

        const append = (chunk: Buffer, target: "stdout" | "stderr") => {
          if (outputTruncated) return;
          const bytes = chunk.byteLength;
          const used = target === "stdout" ? stdoutBytes : stderrBytes;
          if (used + bytes > DEFAULT_GH_OUTPUT_BYTES) {
            outputTruncated = true;
            child.kill();
            return;
          }
          if (target === "stdout") {
            stdout += chunk.toString("utf-8");
            stdoutBytes += bytes;
          } else {
            stderr += chunk.toString("utf-8");
            stderrBytes += bytes;
          }
        };
        const onStdout = (chunk: Buffer) => append(chunk, "stdout");
        const onStderr = (chunk: Buffer) => append(chunk, "stderr");

        const timer = setTimeout(() => {
          timedOut = true;
          child.kill();
        }, timeoutMs);

        child.once("error", (error) => {
          stderr = error instanceof Error ? error.message : String(error);
          settle(-2);
        });
        child.stdout?.on("data", onStdout);
        child.stderr?.on("data", onStderr);
        child.once("close", (exitCode) => settle(exitCode));
      });
    },
  };
}
