import type { ApiDocShareServerSettings } from "./apiDocShare.js";
import {
  launchApiDocShareHttpServer,
  type RunningApiDocShareHttpServer,
} from "./apiDocShareServer.js";
import type { ApiDocShareMcpDataSource } from "./mcpTools.js";
import { createServiceLogger } from "../logger/serviceLogger.js";

const logger = createServiceLogger("apiDocShare");

export interface ListenerLifecycleOptions {
  getToken: () => string;
  resolveSource: (shareId: string) => ApiDocShareMcpDataSource | null;
  /** 端口为 0 自动分配后回写实际端口，保证重启后 URL 不变。 */
  onStickyPortAssigned: (port: number) => Promise<void>;
}

/**
 * 局域网 HTTP 监听生命周期管理：与配置持久化分离，纯执行启停逻辑，串行顺序由外部调用方（Service 写队列）保证。
 * 支持端口粘滞回写、零停机优先替换、失败自动回滚旧监听、释放期并发启动自关闭。
 */
export class ApiDocShareListenerLifecycle {
  private server: RunningApiDocShareHttpServer | null = null;
  private startedAt: string | null = null;
  private disposed = false;
  private readonly options: ListenerLifecycleOptions;

  constructor(options: ListenerLifecycleOptions) {
    this.options = options;
  }

  get runtime(): { running: boolean; host: string; port: number; startedAt: string | null } {
    return {
      running: this.server !== null,
      host: this.server?.host ?? "",
      port: this.server?.port ?? 0,
      startedAt: this.startedAt,
    };
  }

  private async launch(settings: ApiDocShareServerSettings) {
    if (this.disposed) return { ok: false as const, message: "服务已随 Host 释放，不能再次启动" };
    const launched = await launchApiDocShareHttpServer(
      settings,
      this.options.getToken,
      this.options.resolveSource,
    );
    if (!launched.ok) return launched;
    if (this.disposed) {
      await launched.server.close().catch(() => {});
      return { ok: false as const, message: "服务已随 Host 释放，不能再次启动" };
    }
    logger.info(undefined, "api doc share MCP server started", {
      host: launched.server.host,
      port: launched.server.port,
    });
    return launched;
  }

  private async commitInstance(
    server: RunningApiDocShareHttpServer,
    settings: ApiDocShareServerSettings,
  ) {
    this.server = server;
    this.startedAt = new Date().toISOString();
    if (settings.port === 0 && server.port !== 0) {
      await this.options.onStickyPortAssigned(server.port);
    }
  }

  async start(settings: ApiDocShareServerSettings): Promise<{ ok: boolean; message?: string }> {
    if (this.server) return { ok: true };
    const launched = await this.launch(settings);
    if (!launched.ok) return { ok: false, message: launched.message };
    await this.commitInstance(launched.server, settings);
    return { ok: true };
  }

  /** 运行中改监听参数：优先新监听起来再关旧监听（零停机）；重叠失败停旧重试，仍失败回滚旧监听。 */
  async replace(
    settings: ApiDocShareServerSettings,
    prevSettings: ApiDocShareServerSettings,
  ): Promise<{ ok: boolean; message: string }> {
    const oldServer = this.server;
    if (!oldServer) return (await this.start(settings)) as { ok: boolean; message: string };
    const direct = await this.launch(settings);
    if (direct.ok) {
      this.server = null;
      await this.commitInstance(direct.server, settings);
      await oldServer.close().catch(() => {});
      return { ok: true, message: "" };
    }
    this.server = null;
    this.startedAt = null;
    await oldServer.close().catch(() => {});
    const retry = await this.launch(settings);
    if (retry.ok) {
      await this.commitInstance(retry.server, settings);
      return { ok: true, message: "" };
    }
    const restored = await this.launch(prevSettings);
    if (restored.ok) {
      this.server = restored.server;
      this.startedAt = new Date().toISOString();
    }
    return {
      ok: false,
      message: `${retry.message ?? direct.message}${
        restored.ok ? "；已恢复原监听地址继续运行" : "；且恢复原监听失败，服务已停止"
      }`,
    };
  }

  async stop(): Promise<void> {
    await this.stopInternal();
  }

  private async stopInternal(): Promise<void> {
    const current = this.server;
    this.server = null;
    this.startedAt = null;
    if (current) {
      await current.close().catch(() => {});
      logger.info(undefined, "api doc share MCP server stopped");
    }
  }

  /** 同步释放钩子：立即关闭当前监听，并拦截任何尚在 await listen 的启动实例自关闭。 */
  disposeAll(): void {
    this.disposed = true;
    const current = this.server;
    this.server = null;
    this.startedAt = null;
    if (current) void current.close().catch(() => {});
  }

  markDisposed(): void {
    this.disposed = true;
  }
}
