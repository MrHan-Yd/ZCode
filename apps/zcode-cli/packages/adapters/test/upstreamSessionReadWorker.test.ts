import assert from "node:assert/strict";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import test from "node:test";
import { buildSessionTailPreviewFromMessages } from "@zcode/contracts";
import { runSqliteSessionMigrations } from "../src/storage/session-store/migration-runner.js";
import * as messageRepository from "../src/storage/session-store/repositories/messages.js";
import { SessionReadWorker } from "../src/storage/session-store/session-read-worker.js";
import { SqliteSessionStore } from "../src/storage/session-store/sqlite-session-store.js";

const SESSION_ID = "sess-read-worker";

function insertMessage(
  db: DatabaseSync,
  input: { id: string; sequence: number | null; time: number; role: "user" | "assistant" },
): void {
  db.prepare(
    `insert into message (id, session_id, time_created, time_updated, data, sequence)
     values (?, ?, ?, ?, ?, ?)`,
  ).run(
    input.id,
    SESSION_ID,
    input.time,
    input.time,
    JSON.stringify({ role: input.role, time: { created: input.time } }),
    input.sequence,
  );
}

function insertPart(db: DatabaseSync, messageID: string, id: string, text: string): void {
  insertPartData(db, messageID, id, { type: "text", text });
}

function insertPartData(
  db: DatabaseSync,
  messageID: string,
  id: string,
  data: Record<string, unknown>,
): void {
  db.prepare(
    `insert into part (id, message_id, session_id, time_created, time_updated, data, sequence)
     values (?, ?, ?, 0, 0, ?, 0)`,
  ).run(id, messageID, SESSION_ID, JSON.stringify(data));
}

test("只读 worker 读取 messages/tailMessages 与同步 repository 结果一致", async () => {
  const directory = await mkdtemp(join(tmpdir(), "zcode-read-worker-"));
  const dbPath = join(directory, "session.sqlite");
  let db: DatabaseSync | undefined;
  let store: SqliteSessionStore | undefined;
  try {
    db = new DatabaseSync(dbPath);
    runSqliteSessionMigrations(db, dbPath);
    db.prepare(
      `insert into session (id, project_id, slug, directory, title, version, time_created, time_updated)
       values (?, 'project', 'slug', 'D:/workspace', 'title', '0.0.0', 0, 0)`,
    ).run(SESSION_ID);
    insertMessage(db, { id: "msg-1", sequence: 1, time: 10, role: "user" });
    insertPart(db, "msg-1", "part-1", "hello");
    insertMessage(db, { id: "msg-2", sequence: 2, time: 20, role: "assistant" });
    insertPart(db, "msg-2", "part-2", "world");
    insertPartData(db, "msg-2", "part-tool", {
      type: "tool",
      callID: "call-1",
      tool: "bash",
      state: { status: "completed", input: { command: "huge" }, output: "x".repeat(10_000) },
    });
    insertMessage(db, { id: "msg-null", sequence: null, time: 99, role: "assistant" });

    const expectedMessages = await messageRepository.messages(db, {
      sessionID: SESSION_ID as never,
    });
    const expectedTail = await messageRepository.tailMessages(db, {
      sessionID: SESSION_ID as never,
      limit: 2,
    });
    const expectedPreview = buildSessionTailPreviewFromMessages({
      messages: expectedTail,
      hasMore: true,
    });
    db.close();
    db = undefined;

    store = new SqliteSessionStore({ dbPath });
    const actualMessages = await store.messages({ sessionID: SESSION_ID as never });
    const actualTail = await store.tailMessages({ sessionID: SESSION_ID as never, limit: 2 });
    const actualPreview = await store.tailPreview({ sessionID: SESSION_ID as never, limit: 2 });

    assert.deepEqual(actualMessages, expectedMessages);
    assert.deepEqual(actualTail, expectedTail);
    assert.deepEqual(actualPreview, expectedPreview);
    assert.equal(actualPreview.messages[0]?.toolCallCount, 1);
    assert.deepEqual(
      actualTail.map((message) => message.info.id),
      ["msg-2", "msg-null"],
    );
  } finally {
    db?.close();
    store?.close();
    await rm(directory, { recursive: true, force: true });
  }
});

test("只读 worker 空闲退出后可重建，dispose 后拒绝新请求", async () => {
  const directory = await mkdtemp(join(tmpdir(), "zcode-read-worker-recreate-"));
  const dbPath = join(directory, "session.sqlite");
  let db: DatabaseSync | undefined;
  let worker: SessionReadWorker | undefined;
  try {
    db = new DatabaseSync(dbPath);
    runSqliteSessionMigrations(db, dbPath);
    db.prepare(
      `insert into session (id, project_id, slug, directory, title, version, time_created, time_updated)
       values (?, 'project', 'slug', 'D:/workspace', 'title', '0.0.0', 0, 0)`,
    ).run(SESSION_ID);
    insertMessage(db, { id: "msg-1", sequence: 1, time: 10, role: "user" });
    db.close();
    db = undefined;

    worker = new SessionReadWorker(dbPath, 5);
    const first = await worker.request({ op: "messages", sessionID: SESSION_ID });
    await new Promise((resolve) => setTimeout(resolve, 40));
    const second = await worker.request({ op: "messages", sessionID: SESSION_ID });
    assert.deepEqual(second, first);
    worker.dispose();
    await assert.rejects(
      worker.request({ op: "messages", sessionID: SESSION_ID }),
      /Session read worker disposed/,
    );
  } finally {
    db?.close();
    worker?.dispose();
    await rm(directory, { recursive: true, force: true });
  }
});
