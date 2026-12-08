import { setTimeout as delay } from "node:timers/promises";

// SQLite 主错误码；扩展码（如 SQLITE_BUSY_SNAPSHOT）通过低 8 位归一。
const SQLITE_BUSY = 5;

export const DEFAULT_SQLITE_BUSY_RETRY_BUDGET_MS = 60_000;
const RETRY_INITIAL_DELAY_MS = 25;
const RETRY_MAX_DELAY_MS = 500;

export interface SqliteBusyRetryOptions {
  maxDelayMs?: number;
  initialDelayMs?: number;
  /** 从第一次尝试开始计算的总预算；耗尽后抛原始错误。 */
  timeoutMs?: number;
}

export function isSqliteBusyError(error: unknown): boolean {
  return (
    typeof error === "object" &&
    error !== null &&
    "errcode" in error &&
    typeof (error as { errcode?: unknown }).errcode === "number" &&
    ((error as { errcode: number }).errcode & 0xff) === SQLITE_BUSY
  );
}

/**
 * 多个 Agent 进程共享同一个 WAL 库，长事务（fork、purge + VACUUM、慢盘 fsync）会让单次
 * busy_timeout（5s）不够用。这里在方法边界做有界重试：每次尝试内部仍由 SQLite 等待，
 * 重试之间 await 让出事件循环，避免整段等待冻结流式输出。
 *
 * 只用于写路径；WAL 下读不会被写锁阻塞，重试只会掩盖真实错误。
 */
export async function withSqliteBusyRetry<T>(
  operation: () => T | Promise<T>,
  options: SqliteBusyRetryOptions = {},
): Promise<T> {
  const deadline =
    Date.now() + Math.max(0, options.timeoutMs ?? DEFAULT_SQLITE_BUSY_RETRY_BUDGET_MS);
  const maxDelayMs = options.maxDelayMs ?? RETRY_MAX_DELAY_MS;
  let delayMs = options.initialDelayMs ?? RETRY_INITIAL_DELAY_MS;

  for (;;) {
    try {
      return await operation();
    } catch (error) {
      if (!isSqliteBusyError(error)) throw error;
      const remainingMs = deadline - Date.now();
      if (remainingMs <= 0) throw error;
      await delay(Math.min(remainingMs, delayMs));
      delayMs = Math.min(maxDelayMs, delayMs * 2);
    }
  }
}
