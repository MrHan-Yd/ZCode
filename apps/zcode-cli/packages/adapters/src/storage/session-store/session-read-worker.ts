import { Worker } from "node:worker_threads";
import type {
  SessionTailPreviewRawMessage,
  SessionTailPreviewRawPart,
} from "@zcode/contracts";
import type { MessageRow, PartRow } from "./rows.js";

export interface SessionReadRows {
  messageRows: MessageRow[];
  partRows: PartRow[];
}

export interface SessionReadPreviewResult {
  hasMore: boolean;
  messageRows: SessionTailPreviewRawMessage[];
  partRows: SessionTailPreviewRawPart[];
}

type SessionReadRequest =
  | { op: "messages"; sessionID: string }
  | { op: "tailMessages"; sessionID: string; limit: number }
  | { op: "tailPreview"; sessionID: string; limit: number };

type SessionReadWorkerResult = SessionReadRows | SessionReadPreviewResult;

interface SessionReadWorkerMessage {
  id?: number;
  ok?: boolean;
  result?: SessionReadWorkerResult;
  error?: string;
  startupError?: string;
}

/**
 * 只读 transcript 查询工作线程。
 *
 * 大库冷读的 SQLite DatabaseSync 会阻塞调用线程；把全量 messages / tail messages /
 * 轻量尾部预览挪到独立只读连接后，CLI 主事件循环可以继续处理尾预览等旁路请求。
 * worker 空闲自动退出，避免每个 Agent 进程常驻额外隔离环境。
 */
const SESSION_READ_WORKER_SOURCE = String.raw`
const { parentPort, workerData } = require("node:worker_threads");
const { DatabaseSync } = require("node:sqlite");

let db;
try {
  db = new DatabaseSync(workerData.dbPath, { readOnly: true });
  db.exec("pragma busy_timeout = 5000");
  db.exec("pragma cache_size = -32768");
  db.exec("pragma mmap_size = 134217728");
  db.exec("pragma temp_store = memory");
  db.exec("pragma query_only = on");
} catch (error) {
  parentPort.postMessage({
    startupError: error && error.message ? error.message : String(error),
  });
  process.exit(0);
}

const messageSql =
  "select rowid as __rowid, * from message where session_id = ?";
const partSql =
  "select * from part where session_id = ?";
const tailMessageSql =
  "select rowid as __rowid, * from message where session_id = ? order by sequence is null desc, sequence desc, time_created desc, rowid desc limit ?";
const tailPreviewMessageSql =
  "select id, time_created as createdAt, json_extract(data, '$.role') as role, " +
  "json_extract(data, '$.synthetic') as synthetic, json_extract(data, '$.source') as source " +
  "from message where session_id = ? " +
  "order by sequence is null desc, sequence desc, time_created desc, rowid desc limit ?";

parentPort.on("message", (request) => {
  try {
    if (request.op === "messages") {
      const messageRows = db.prepare(messageSql).all(request.sessionID);
      const partRows = db.prepare(partSql).all(request.sessionID);
      parentPort.postMessage({ id: request.id, ok: true, result: { messageRows, partRows } });
      return;
    }
    if (request.op === "tailMessages") {
      if (request.limit <= 0) {
        parentPort.postMessage({ id: request.id, ok: true, result: { messageRows: [], partRows: [] } });
        return;
      }
      const messageRows = db.prepare(tailMessageSql).all(request.sessionID, request.limit);
      if (messageRows.length === 0) {
        parentPort.postMessage({ id: request.id, ok: true, result: { messageRows: [], partRows: [] } });
        return;
      }
      const messageIds = messageRows.map((row) => row.id);
      const placeholders = messageIds.map(() => "?").join(", ");
      const partRows = db
        .prepare(
          "select * from part where session_id = ? and message_id in (" +
            placeholders +
            ")",
        )
        .all(request.sessionID, ...messageIds);
      parentPort.postMessage({ id: request.id, ok: true, result: { messageRows, partRows } });
      return;
    }
    if (request.op === "tailPreview") {
      if (request.limit <= 0) {
        parentPort.postMessage({
          id: request.id,
          ok: true,
          result: { hasMore: false, messageRows: [], partRows: [] },
        });
        return;
      }
      const loaded = db.prepare(tailPreviewMessageSql).all(request.sessionID, request.limit + 1);
      const hasMore = loaded.length > request.limit;
      const descendingTail = hasMore ? loaded.slice(0, request.limit) : loaded;
      const messageRows = descendingTail.slice().reverse();
      let partRows = [];
      if (messageRows.length > 0) {
        const messageIds = messageRows.map((row) => row.id);
        const placeholders = messageIds.map(() => "?").join(", ");
        partRows = db
          .prepare(
            "select message_id as messageID, " +
              "json_extract(data, '$.type') as type, " +
              "case when json_extract(data, '$.type') = 'text' then json_extract(data, '$.text') else null end as text, " +
              "json_extract(data, '$.ignored') as ignored, " +
              "json_extract(data, '$.synthetic') as synthetic " +
              "from part where session_id = ? and message_id in (" +
              placeholders +
              ") order by message_id, sequence is null, sequence, time_created, id",
          )
          .all(request.sessionID, ...messageIds);
      }
      parentPort.postMessage({
        id: request.id,
        ok: true,
        result: { hasMore, messageRows, partRows },
      });
      return;
    }
    throw new Error("Unknown session read op: " + String(request.op));
  } catch (error) {
    parentPort.postMessage({
      id: request.id,
      ok: false,
      error: error && error.stack ? error.stack : String(error),
    });
  }
});
`;

const DEFAULT_READ_WORKER_IDLE_TIMEOUT_MS = 60_000;

export class SessionReadWorker {
  private worker: Worker | null = null;
  private readonly pending = new Map<
    number,
    { resolve: (value: SessionReadWorkerResult) => void; reject: (error: Error) => void }
  >();
  private readonly terminatingWorkers = new WeakSet<Worker>();
  private nextId = 1;
  private idleTimer: ReturnType<typeof setTimeout> | null = null;
  private disposed = false;

  constructor(
    private readonly dbPath: string,
    private readonly idleTimeoutMs = DEFAULT_READ_WORKER_IDLE_TIMEOUT_MS,
  ) {}

  request(request: { op: "messages"; sessionID: string }): Promise<SessionReadRows>;
  request(request: { op: "tailMessages"; sessionID: string; limit: number }): Promise<SessionReadRows>;
  request(request: { op: "tailPreview"; sessionID: string; limit: number }): Promise<SessionReadPreviewResult>;
  async request(request: SessionReadRequest): Promise<SessionReadWorkerResult> {
    if (this.disposed) throw new Error("Session read worker disposed");
    const worker = this.ensureWorker();
    const id = this.nextId++;
    this.clearIdleTimer();
    return new Promise<SessionReadWorkerResult>((resolve, reject) => {
      this.pending.set(id, { resolve, reject });
      worker.ref();
      worker.postMessage({ id, ...request });
    });
  }

  dispose(): void {
    if (this.disposed) return;
    this.disposed = true;
    this.clearIdleTimer();
    this.rejectAll(new Error("Session read worker disposed"));
    const worker = this.worker;
    this.worker = null;
    if (worker) this.terminateWorker(worker);
  }

  private ensureWorker(): Worker {
    if (this.worker) return this.worker;
    const worker = new Worker(SESSION_READ_WORKER_SOURCE, {
      eval: true,
      workerData: { dbPath: this.dbPath },
      execArgv: ["--no-warnings"],
    });
    worker.on("message", (message: SessionReadWorkerMessage) => {
      if (this.worker !== worker) return;
      if (message.startupError) {
        this.failWorker(worker, new Error(`Session read worker startup failed: ${message.startupError}`));
        return;
      }
      if (typeof message.id !== "number") return;
      const pending = this.pending.get(message.id);
      if (!pending) return;
      this.pending.delete(message.id);
      if (message.ok && message.result) pending.resolve(message.result);
      else pending.reject(new Error(message.error ?? "Session read worker request failed"));
      if (this.pending.size === 0) this.markIdle(worker);
    });
    worker.on("error", (error) => {
      if (this.worker !== worker) return;
      this.failWorker(worker, error);
    });
    worker.on("exit", (code) => {
      if (this.terminatingWorkers.has(worker)) return;
      if (this.worker !== worker) return;
      this.failWorker(worker, new Error(`Session read worker exited with code ${code}`));
    });
    worker.unref();
    this.worker = worker;
    return worker;
  }

  private failWorker(worker: Worker, error: Error): void {
    if (this.worker !== worker) return;
    this.worker = null;
    this.rejectAll(error);
    this.terminateWorker(worker);
  }

  private rejectAll(error: Error): void {
    for (const pending of this.pending.values()) pending.reject(error);
    this.pending.clear();
  }

  private markIdle(worker: Worker): void {
    worker.unref();
    this.clearIdleTimer();
    this.idleTimer = setTimeout(() => {
      this.idleTimer = null;
      if (this.pending.size === 0 && this.worker === worker) {
        this.worker = null;
        this.terminateWorker(worker);
      }
    }, this.idleTimeoutMs);
    this.idleTimer.unref?.();
  }

  private clearIdleTimer(): void {
    if (this.idleTimer === null) return;
    clearTimeout(this.idleTimer);
    this.idleTimer = null;
  }

  private terminateWorker(worker: Worker): void {
    this.clearIdleTimer();
    this.terminatingWorkers.add(worker);
    void worker.terminate();
  }
}
