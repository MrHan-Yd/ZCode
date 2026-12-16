import { randomUUID } from "node:crypto";
import { Emitter } from "@zcode/rpc";
import {
  zcodeStorageStartupStateSchema,
  type ZCodeStorageStartupState,
  type DatabaseStartupErrorCode,
} from "@zcode/shared";

// 首帧等待包含进程 spawn、Electron-as-Node 冷启动和 bundle 解析；实测高负载下
// 可达 30.8s，旧 30s 会把随后 3s 内就绪的正常 runtime 误判为启动失败。
const FIRST_STATUS_TIMEOUT_MS = 60_000;

export class ZCodeStorageStartupError extends Error {
  constructor(readonly errorCode: DatabaseStartupErrorCode) {
    super(`SQLite startup failed: ${errorCode}`);
    this.name = "ZCodeStorageStartupError";
  }
}

/**
 * gate 在 transport 关闭时抛出的 `transport_closed` 发生在请求写入 transport 之前，
 * 重新获取 runtime 后重试一次不会重复执行命令；其余启动失败或已发送后的断开不在此列。
 */
export function isStorageStartupTransportClosedError(
  error: unknown,
): error is ZCodeStorageStartupError {
  return error instanceof ZCodeStorageStartupError && error.errorCode === "transport_closed";
}

export async function retryOnceOnStorageStartupTransportClosed<T>(
  action: () => Promise<T>,
  onRetry?: (error: ZCodeStorageStartupError) => void,
): Promise<T> {
  try {
    return await action();
  } catch (error) {
    if (!isStorageStartupTransportClosedError(error)) throw error;
    onRetry?.(error);
    return action();
  }
}

/** 一个 protocol client 对应一个进程代次，状态只来自该连接的合法控制帧。 */
export class ZCodeStorageStartupGate {
  private current?: ZCodeStorageStartupState;
  private terminalError?: ZCodeStorageStartupError;
  private pending?: Promise<void>;
  private resolve?: () => void;
  private reject?: (error: Error) => void;
  private timer?: ReturnType<typeof setTimeout>;
  private readonly changed = new Emitter<ZCodeStorageStartupState>();
  readonly onDidChange = this.changed.event;

  constructor(required: boolean, firstStatusTimeoutMs = FIRST_STATUS_TIMEOUT_MS) {
    if (required) {
      this.ensurePending();
      this.timer = setTimeout(() => this.fail("startup_status_timeout"), firstStatusTimeoutMs);
      this.timer.unref?.();
    }
  }

  get isWaiting(): boolean {
    return Boolean(this.terminalError || (this.pending && this.current?.phase !== "ready"));
  }

  /** gate 已进入终止失败态；该 client 会永久拒绝后续请求，调用方不得再复用。 */
  get isFailed(): boolean {
    return this.terminalError !== undefined;
  }

  get snapshot(): ZCodeStorageStartupState | undefined {
    return this.current;
  }

  accept(input: unknown): boolean {
    const parsed = zcodeStorageStartupStateSchema.safeParse(input);
    if (!parsed.success || this.terminalError) return false;
    const next = parsed.data;
    if (
      this.current &&
      (next.attemptId !== this.current.attemptId ||
        next.databaseId !== this.current.databaseId ||
        next.sequence <= this.current.sequence ||
        this.current.phase === "ready" ||
        this.current.phase === "failed")
    )
      return false;
    clearTimeout(this.timer);
    this.current = next;
    if (next.phase === "ready") this.resolve?.();
    else if (next.phase === "failed") this.fail(next.errorCode ?? "sql_failed");
    else this.ensurePending();
    this.changed.fire(next);
    return true;
  }

  async wait(signal?: AbortSignal): Promise<void> {
    signal?.throwIfAborted();
    if (this.terminalError) throw this.terminalError;
    if (!this.pending || this.current?.phase === "ready") return;
    if (!signal) return this.pending;
    let abort!: () => void;
    try {
      await Promise.race([
        this.pending,
        new Promise<never>((_, reject) => {
          abort = () => reject(signal.reason);
          signal.addEventListener("abort", abort, { once: true });
        }),
      ]);
    } finally {
      signal.removeEventListener("abort", abort);
    }
  }

  dispose(): void {
    clearTimeout(this.timer);
    if (this.pending && this.current?.phase !== "ready" && !this.terminalError)
      this.fail("transport_closed");
    this.changed.dispose();
  }

  private ensurePending(): void {
    if (this.pending) return;
    this.pending = new Promise<void>((resolve, reject) => {
      this.resolve = resolve;
      this.reject = reject;
    });
    // 尚无业务调用时也可能先收到失败；仍保留 rejected promise 给之后的调用者。
    void this.pending.catch(() => undefined);
  }

  private fail(code: DatabaseStartupErrorCode): void {
    // 首帧之前失败也必须形成快照；未知数据库身份不能伪装成某个已解析路径。
    if (this.current?.phase !== "failed") {
      this.current = this.current
        ? { ...this.current, phase: "failed", errorCode: code, sequence: this.current.sequence + 1 }
        : {
            schemaVersion: 1,
            attemptId: randomUUID(),
            databaseId: `unresolved:${randomUUID()}`,
            databaseKind: "session",
            sequence: 1,
            phase: "failed",
            elapsedMs: 0,
            errorCode: code,
          };
      this.changed.fire(this.current);
    }
    this.terminalError = new ZCodeStorageStartupError(code);
    this.reject?.(this.terminalError);
  }
}
