import assert from "node:assert/strict";
import { DatabaseSync } from "node:sqlite";
import test from "node:test";
import { runSqliteSessionMigrations } from "../src/storage/session-store/migration-runner.js";
import * as messageRepository from "../src/storage/session-store/repositories/messages.js";

const SESSION_ID = "sess-order-parity";

test("messages/tailMessages 排序与旧 SQL 的 NULL 与 rowid 平局口径完全一致", async () => {
  const db = new DatabaseSync(":memory:");
  try {
    runSqliteSessionMigrations(db, ":memory:");
    db.prepare(
      `insert into session (id, project_id, slug, directory, title, version, time_created, time_updated)
       values (?, 'project', 'slug', 'D:/workspace', 'title', '0.0.0', 0, 0)`,
    ).run(SESSION_ID);

    const insertMessage = (id: string, sequence: number | null, time: number) => {
      db.prepare(
        `insert into message (id, session_id, time_created, time_updated, data, sequence)
         values (?, ?, ?, ?, ?, ?)`,
      ).run(id, SESSION_ID, time, time, JSON.stringify({ role: "assistant", time: { created: time } }), sequence);
    };
    const insertPart = (id: string, messageID: string, sequence: number | null, time: number) => {
      db.prepare(
        `insert into part (id, message_id, session_id, time_created, time_updated, data, sequence)
         values (?, ?, ?, ?, ?, ?, ?)`,
      ).run(id, messageID, SESSION_ID, time, time, JSON.stringify({ type: "text", text: id }), sequence);
    };

    // 同 sequence/time 下按 rowid 而不是 id 排序：先插入 z，再插入 a。
    insertMessage("z-msg", 1, 10);
    insertMessage("a-msg", 1, 10);
    insertMessage("null-msg", null, 1);
    insertPart("z-part", "z-msg", 1, 1);
    insertPart("a-part", "z-msg", 1, 1);
    insertPart("null-part", "z-msg", null, 0);

    const expectedIds = db
      .prepare(
        `select id from message where session_id = ?
         order by sequence is null, sequence, time_created, rowid`,
      )
      .all(SESSION_ID)
      .map((row) => row.id);
    const expectedPartIds = db
      .prepare(
        `select id from part where session_id = ?
         order by message_id, sequence is null, sequence, time_created, id`,
      )
      .all(SESSION_ID)
      .map((row) => row.id);
    const expectedTailIds = db
      .prepare(
        `select id from message where session_id = ?
         order by sequence is null desc, sequence desc, time_created desc, rowid desc limit ?`,
      )
      .all(SESSION_ID, 2)
      .map((row) => row.id)
      .reverse();

    const actual = await messageRepository.messages(db, { sessionID: SESSION_ID as never });
    const actualTail = await messageRepository.tailMessages(db, {
      sessionID: SESSION_ID as never,
      limit: 2,
    });

    assert.deepEqual(actual.map((message) => String(message.info.id)), expectedIds);
    assert.deepEqual(
      actual.flatMap((message) => message.parts.map((part) => String(part.id))),
      expectedPartIds,
    );
    assert.deepEqual(actualTail.map((message) => String(message.info.id)), expectedTailIds);
  } finally {
    db.close();
  }
});
