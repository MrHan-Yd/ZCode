import assert from "node:assert/strict";
import { DatabaseSync } from "node:sqlite";
import test from "node:test";
import type { SessionId } from "@zcode/contracts";
import { applySessionStoreConnectionPragmas } from "../src/storage/session-store/connection-pragmas.js";
import { runSqliteSessionMigrations } from "../src/storage/session-store/migration-runner.js";
import { touchSession } from "../src/storage/session-store/repositories/sessions.js";

function pragma<T>(db: DatabaseSync, name: string): T {
  return db.prepare(`pragma ${name}`).get() as T;
}

function explain(db: DatabaseSync, sql: string, ...params: string[]): string {
  return (db.prepare(`explain query plan ${sql}`).all(...params) as { detail: string }[])
    .map((row) => row.detail)
    .join(" | ");
}

test("大库连接参数调优：页缓存、同步模式与临时表", () => {
  const db = new DatabaseSync(":memory:");
  try {
    applySessionStoreConnectionPragmas(db);

    assert.equal(pragma<{ cache_size: number }>(db, "cache_size").cache_size, -32768);
    assert.equal(pragma<{ synchronous: number }>(db, "synchronous").synchronous, 1);
    assert.equal(pragma<{ temp_store: number }>(db, "temp_store").temp_store, 2);
  } finally {
    db.close();
  }
});

test("迁移删除被覆盖的 part 索引，关键查询仍命中剩余索引", () => {
  const db = new DatabaseSync(":memory:");
  try {
    runSqliteSessionMigrations(db, ":memory:");
    const indexes = new Set(
      (
        db.prepare("select name from sqlite_master where type='index'").all() as {
          name: string;
        }[]
      ).map((row) => row.name),
    );

    assert.equal(indexes.has("part_session_idx"), false);
    assert.equal(indexes.has("part_message_id_id_idx"), false);
    assert.equal(indexes.has("part_message_sequence_idx"), true);
    assert.equal(indexes.has("part_session_message_sequence_idx"), true);

    const sessionPlan = explain(
      db,
      "select * from part where session_id=? order by message_id, sequence is null, sequence, time_created, id",
      "session-1",
    );
    assert.match(sessionPlan, /part_session_message_sequence_idx/);

    const messagePlan = explain(
      db,
      "select * from part where message_id in (?,?) order by message_id, sequence is null, sequence, time_created, id",
      "message-1",
      "message-2",
    );
    assert.match(messagePlan, /part_message_sequence_idx/);
  } finally {
    db.close();
  }
});

test("touchSession 1s 内不重复前推，超过 1s 才更新且不回退", () => {
  const db = new DatabaseSync(":memory:");
  try {
    runSqliteSessionMigrations(db, ":memory:");
    const sessionID = "session-touch" as SessionId;
    db.prepare(
      `insert into session (id, project_id, slug, directory, title, version, time_created, time_updated)
       values (?, 'project', 'slug', 'D:/workspace', 'title', '0.0.0', 1000, 1000)`,
    ).run(sessionID);

    const read = () =>
      (
        db.prepare("select time_updated from session where id=?").get(sessionID) as {
          time_updated: number;
        }
      ).time_updated;

    touchSession(db, sessionID, 1500);
    assert.equal(read(), 1000);

    touchSession(db, sessionID, 2500);
    assert.equal(read(), 2500);

    // 更早的时间不能把 time_updated 回退。
    touchSession(db, sessionID, 2000);
    assert.equal(read(), 2500);
  } finally {
    db.close();
  }
});
