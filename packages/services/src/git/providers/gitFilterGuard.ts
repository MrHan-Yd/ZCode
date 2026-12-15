import { spawn } from "node:child_process";

const GIT_CONFIG_INDEXED_ENV_PATTERN = /^GIT_CONFIG_(KEY|VALUE)_(\d+)$/i;

/**
 * 将配置覆写追加到环境变量的 GIT_CONFIG_COUNT 序列中。
 * 大小写无关地读取并规整已有 GIT_CONFIG_* 变量，避免 Windows 上产生异大小写重复键。
 */
export function mergeGitConfigEnv(
  baseEnv: NodeJS.ProcessEnv,
  entries: ReadonlyArray<readonly [string, string]>,
): NodeJS.ProcessEnv {
  if (entries.length === 0) return baseEnv;
  let existingCount = 0;
  const existingKeys = new Map<number, string>();
  const existingValues = new Map<number, string>();
  const env: NodeJS.ProcessEnv = {};
  for (const [key, value] of Object.entries(baseEnv)) {
    const upper = key.toUpperCase();
    if (upper === "GIT_CONFIG_COUNT") {
      if (typeof value === "string" && /^\d+$/u.test(value)) {
        existingCount = Number.parseInt(value, 10);
      }
      continue;
    }
    const indexedMatch = key.match(GIT_CONFIG_INDEXED_ENV_PATTERN);
    if (indexedMatch) {
      const kind = indexedMatch[1]!.toUpperCase();
      const index = Number.parseInt(indexedMatch[2]!, 10);
      if (typeof value === "string") {
        if (kind === "KEY") existingKeys.set(index, value);
        else existingValues.set(index, value);
      }
      continue;
    }
    env[key] = value;
  }
  const combined: Array<readonly [string, string]> = [];
  for (let index = 0; index < existingCount; index += 1) {
    const existingKey = existingKeys.get(index);
    const existingValue = existingValues.get(index);
    if (existingKey !== undefined && existingValue !== undefined) {
      combined.push([existingKey, existingValue]);
    }
  }
  combined.push(...entries);
  env.GIT_CONFIG_COUNT = String(combined.length);
  combined.forEach(([configKey, configValue], index) => {
    env[`GIT_CONFIG_KEY_${index}`] = configKey;
    env[`GIT_CONFIG_VALUE_${index}`] = configValue;
  });
  return env;
}

export interface ProbeResult {
  stdout: string;
  stderr: string;
  exitCode: number | null;
  timedOut: boolean;
  outputTruncated: boolean;
}

export function runProbeProcess(
  binaryPath: string,
  args: readonly string[],
  cwd: string,
  env: NodeJS.ProcessEnv,
  timeoutMs: number,
): Promise<ProbeResult> {
  return new Promise((resolve) => {
    let stdout = "";
    let stderr = "";
    let settled = false;
    let outputTruncated = false;
    const child = spawn(binaryPath, [...args], {
      cwd,
      env,
      stdio: ["ignore", "pipe", "pipe"],
      windowsHide: true,
    });
    const finish = (result: ProbeResult) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      child.removeAllListeners("error");
      child.removeAllListeners("close");
      child.stdout?.destroy();
      child.stderr?.destroy();
      resolve(result);
    };
    const timer = setTimeout(() => {
      child.kill();
      finish({ stdout, stderr, exitCode: null, timedOut: true, outputTruncated });
    }, Math.max(1, timeoutMs));
    const appendChunk = (target: "stdout" | "stderr", chunk: Buffer) => {
      if (outputTruncated) return;
      const current = target === "stdout" ? stdout : stderr;
      if (Buffer.byteLength(current) + chunk.byteLength > 256 * 1024) {
        outputTruncated = true;
        child.kill();
        return;
      }
      if (target === "stdout") stdout += chunk.toString("utf8");
      else stderr += chunk.toString("utf8");
    };
    child.stdout?.on("data", (chunk: Buffer) => appendChunk("stdout", chunk));
    child.stderr?.on("data", (chunk: Buffer) => appendChunk("stderr", chunk));
    child.once("error", (error) => {
      finish({
        stdout: "",
        stderr: error instanceof Error ? error.message : String(error),
        exitCode: -2,
        timedOut: false,
        outputTruncated,
      });
    });
    child.once("close", (exitCode) => {
      finish({ stdout, stderr, exitCode, timedOut: false, outputTruncated });
    });
  });
}

export async function detectSupportsGitConfigCount(
  binaryPath: string,
  cwd: string,
  env: NodeJS.ProcessEnv,
): Promise<boolean> {
  const result = await runProbeProcess(binaryPath, ["--version"], cwd, env, 3_000);
  if (result.exitCode !== 0) return false;
  const match = /git version (\d+)\.(\d+)/u.exec(result.stdout);
  if (!match) return false;
  const major = Number.parseInt(match[1]!, 10);
  const minor = Number.parseInt(match[2]!, 10);
  return major > 2 || (major === 2 && minor >= 31);
}
