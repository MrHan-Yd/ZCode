/**
 * 原生宿主入口：与 packages/server 的 stdio entry 保持同一握手/生命周期，
 * 注入固定原生设置 owner，并把 Agent 的 browser-use 命令经认证回环桥转给原生浏览器内容进程。
 *
 * packages/** 不修改；本入口只在 native 宿主 bundle 中使用。设置根缺失/非法时拒绝启动；
 * 未配置 ZCODE_NATIVE_BROWSER_BRIDGE 时仅 browser-use 不可用。
 */
import { IZCodeAgentService } from "@zcode/services";
import { createNativeSettingService, readNativeSettingsEnvironment } from "./settings-service.js";
import {
  initializeNativeRuntimePreferences,
  disposeNativeSettingsAndServices,
} from "./settings-runtime.js";
import {
  createLocalServices,
  disposeServiceResourcesAndWait,
  getAppConfigDir,
} from "@zcode/services/node";
import {
  ZCODE_VERSION,
  SERVICE_AUTHORITY_MODE_ENV,
  ZCODE_REMOTE_HTTP_PROXY_ENV_KEY,
  ZCODE_REMOTE_NO_PROXY_ENV_KEY,
  ZCODE_REMOTE_RUNTIME_NETWORK_AUTHORITY_ENV_KEY,
  formatLogPrefix,
  formatZodError,
  helloAckMessageSchema,
  parseServiceAuthorityMode,
} from "@zcode/shared";
import { createStdioServer } from "../../../packages/server/src/stdio.js";
import { registerStdioProcessLifecycle } from "../../../packages/server/src/stdio-lifecycle.js";
import { ensureRemoteServerDeviceMid } from "../../../packages/server/src/stdioDeviceMid.js";
import {
  materializeBundledZCodeBuiltinProviderConfig,
  readBundledZCodeBuiltinProviderConfig,
} from "../../../packages/server/src/bundledZCodeBuiltinProviderConfig.js";

const log = (...args: unknown[]) =>
  console.error(formatLogPrefix("zcode-server:native", process.pid), ...args);
const stderrConsoleLog = (...args: unknown[]) => console.error(...args);

// stdio 的 stdout 只能承载协议帧。
console.log = stderrConsoleLog;
console.info = stderrConsoleLog;
console.warn = stderrConsoleLog;
console.debug = stderrConsoleLog;

if (process.argv.includes("--version")) {
  process.stdout.write(ZCODE_VERSION + "\n");
  process.exit(0);
}

interface NativeBridgeConfig {
  url: string;
  token: string;
}

function readNativeBridge(): NativeBridgeConfig | undefined {
  const raw = process.env.ZCODE_NATIVE_BROWSER_BRIDGE;
  if (!raw) return undefined;
  try {
    const parsed = JSON.parse(raw) as Partial<NativeBridgeConfig>;
    if (typeof parsed.url !== "string" || typeof parsed.token !== "string") return undefined;
    if (!parsed.url.startsWith("http://127.0.0.1:") || parsed.token.length < 32) return undefined;
    return { url: parsed.url, token: parsed.token };
  } catch {
    return undefined;
  }
}

function createNativeBrowserControlExecutor(
  config: NativeBridgeConfig | undefined,
): Parameters<typeof createLocalServices>[0]["browserControlExecutor"] {
  if (!config) return undefined;
  const post = async (path: string, body: unknown): Promise<unknown> => {
    const response = await fetch(`${config.url}${path}`, {
      method: "POST",
      headers: { "content-type": "application/json", authorization: `Bearer ${config.token}` },
      body: JSON.stringify(body),
    });
    const payload = (await response.json()) as { result?: unknown; error?: { message?: string } };
    if (!response.ok || payload.error) {
      throw new Error(payload.error?.message || `原生浏览器控制请求失败 (${response.status})`);
    }
    return payload.result;
  };
  return {
    async list(input: unknown) {
      type Executor = NonNullable<
        Parameters<typeof createLocalServices>[0]["browserControlExecutor"]
      >;
      const result = (await post("/list", input)) as {
        browsers: Awaited<ReturnType<Executor["list"]>>;
      };
      return result.browsers;
    },
    async execute(input: unknown) {
      const result = (await post("/execute", input)) as { ok: boolean };
      return result;
    },
  };
}

function remoteAgentNetworkFromEnv(env: Record<string, string | undefined>) {
  if (env[ZCODE_REMOTE_RUNTIME_NETWORK_AUTHORITY_ENV_KEY]?.trim() !== "1") return undefined;
  return {
    httpProxy: env[ZCODE_REMOTE_HTTP_PROXY_ENV_KEY]?.trim() || undefined,
    noProxy: env[ZCODE_REMOTE_NO_PROXY_ENV_KEY]?.trim() || undefined,
  };
}

async function main() {
  let syncRuntimePreferences: Parameters<
    typeof createNativeSettingService
  >[0]["syncRuntimePreferences"];
  const settingService = createNativeSettingService({
    ...readNativeSettingsEnvironment(process.env),
    syncRuntimePreferences: async (preferences) => {
      if (syncRuntimePreferences) await syncRuntimePreferences(preferences);
    },
  });
  // 在其它 Host owner 启动前验证固定原生文件；非法文件不能回退默认或读原版 HOME。
  await settingService.get();
  const hello = {
    type: "zcode-hello" as const,
    version: ZCODE_VERSION,
    platform: process.platform,
    arch: process.arch,
    pid: process.pid,
  };
  process.stdout.write(JSON.stringify(hello) + "\n");
  const ack = await waitForAck();
  log(`client connected: ${ack.clientId} (v${ack.version})`);

  await ensureRemoteServerDeviceMid({ log });

  const providerConfigPath = await materializeBundledZCodeBuiltinProviderConfig({
    environmentConfigRoot: getAppConfigDir(),
    content: readBundledZCodeBuiltinProviderConfig(),
  });
  const authority = parseServiceAuthorityMode(process.env);
  if (authority.invalidRawValue) {
    log(
      `${SERVICE_AUTHORITY_MODE_ENV}=${authority.invalidRawValue} 非法，按默认本机 Environment 权威模式启动`,
    );
  }
  const bridge = readNativeBridge();
  if (!bridge) log("未配置原生浏览器控制桥，browser-use 不可用");
  const services = createLocalServices({
    settingService,
    zcodeBuiltinProviderConfigFilePath: providerConfigPath,
    serviceAuthorityMode: authority.mode,
    remoteAgentNetwork: remoteAgentNetworkFromEnv(process.env),
    browserControlExecutor: createNativeBrowserControlExecutor(bridge),
  });
  syncRuntimePreferences = (preferences) =>
    services.get(IZCodeAgentService).syncAppRuntimePreferences(preferences);
  await initializeNativeRuntimePreferences(settingService, syncRuntimePreferences);
  const stdioServer = createStdioServer(services);
  registerStdioProcessLifecycle({
    stdin: process.stdin,
    signalSource: process,
    log,
    stopRpc: async () => {
      settingService.beginShutdown();
      await stdioServer.stop();
    },
    dispose: () =>
      disposeNativeSettingsAndServices(settingService, () =>
        disposeServiceResourcesAndWait(services),
      ),
    exit: (code) => process.exit(code),
  });
  log("native stdio mode ready");
}

function waitForAck(): Promise<{ clientId: string; version: string }> {
  return new Promise((resolve, reject) => {
    const timeout = setTimeout(() => {
      reject(new Error("Handshake timeout: no hello-ack received within 10s"));
    }, 10_000);

    let buffer = "";
    const onData = (chunk: Buffer) => {
      buffer += chunk.toString("utf-8");
      const newlineIndex = buffer.indexOf("\n");
      if (newlineIndex === -1) return;
      const line = buffer.slice(0, newlineIndex).trim();
      process.stdin.removeListener("data", onData);
      clearTimeout(timeout);
      try {
        const result = helloAckMessageSchema.safeParse(JSON.parse(line));
        if (!result.success) {
          reject(new Error(`Invalid hello-ack: ${formatZodError(result.error)}`));
          return;
        }
        const remaining = buffer.slice(newlineIndex + 1);
        if (remaining.length > 0) process.stdin.unshift(Buffer.from(remaining, "utf-8"));
        resolve({ clientId: result.data.clientId, version: result.data.version });
      } catch (error) {
        reject(new Error(`Failed to parse hello-ack: ${error}`));
      }
    };
    process.stdin.on("data", onData);
  });
}

main().catch((error) => {
  log("fatal:", error);
  process.exit(1);
});
