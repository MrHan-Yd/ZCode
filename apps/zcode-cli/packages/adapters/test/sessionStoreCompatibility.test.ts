import assert from "node:assert/strict";
import { DatabaseSync } from "node:sqlite";
import test from "node:test";
import type { MessageId, MessageInfo, MessagePart, PartId, SessionId } from "@zcode/contracts";
import { decodeMessageRow, decodePartRow } from "../src/storage/session-store/codecs.js";
import { runSqliteSessionMigrations } from "../src/storage/session-store/migration-runner.js";
import { saveMessage, savePart } from "../src/storage/session-store/repositories/messages.js";

const SESSION_ID = "session-compat" as SessionId;

function migrate(db: DatabaseSync): void {
  runSqliteSessionMigrations(db, ":memory:");
}

function seedSession(db: DatabaseSync): void {
  db.prepare(
    `insert into session (id, project_id, slug, directory, title, version, time_created, time_updated)
     values (?, 'project', 'slug', 'D:/workspace', 'title', '0.0.0', 1000, 1000)`,
  ).run(SESSION_ID);
}

function tableSchema(db: DatabaseSync): string {
  return JSON.stringify(
    db
      .prepare(
        "select type, name, sql from sqlite_master where type in ('table','trigger','view') order by name",
      )
      .all(),
  );
}

function indexNames(db: DatabaseSync): Set<string> {
  return new Set(
    (
      db.prepare("select name from sqlite_master where type='index'").all() as { name: string }[]
    ).map((row) => row.name),
  );
}

test("0025 升级只删索引：用户行与原表结构保持不变，旧数据仍可解码", () => {
  const db = new DatabaseSync(":memory:");
  try {
    migrate(db);
    seedSession(db);
    db.prepare(
      `insert into message (id, session_id, time_created, time_updated, data)
       values ('msg_old', ?, 2000, 2000, ?)`,
    ).run(
      SESSION_ID,
      JSON.stringify({
        role: "assistant",
        time: { created: 2000, completed: 3000 },
        providerID: "anthropic",
        modelID: "claude-old",
        variant: "high",
        cost: 0,
        tokens: { input: 1, output: 2, reasoning: 0, cache: { read: 0, write: 0 } },
      }),
    );
    db.prepare(
      `insert into part (id, message_id, session_id, time_created, time_updated, data)
       values ('part_old', 'msg_old', ?, 2000, 2000, ?)`,
    ).run(
      SESSION_ID,
      JSON.stringify({
        type: "tool",
        tool: "Read",
        callID: "call_old",
        state: { status: "completed", input: {}, output: "old output" },
      }),
    );

    // 还原成「旧版本刚打开过」的库：两个索引还在、账本里没有 0025。
    db.exec("create index if not exists part_message_id_id_idx on part(message_id, id)");
    db.exec("create index if not exists part_session_idx on part(session_id)");
    db.prepare("delete from schema_migration where id='0025_part_index_cleanup'").run();

    const schemaBefore = tableSchema(db);
    const messagesBefore = JSON.stringify(
      db.prepare("select id, data from message order by id").all(),
    );
    const partsBefore = JSON.stringify(db.prepare("select id, data from part order by id").all());

    // 新版本启动：只追加 0025。
    migrate(db);

    assert.equal(tableSchema(db), schemaBefore, "升级不能改变任何表结构");
    assert.equal(
      JSON.stringify(db.prepare("select id, data from message order by id").all()),
      messagesBefore,
      "升级不能改写消息行",
    );
    assert.equal(
      JSON.stringify(db.prepare("select id, data from part order by id").all()),
      partsBefore,
      "升级不能改写 part 行",
    );

    const indexes = indexNames(db);
    assert.equal(indexes.has("part_session_idx"), false);
    assert.equal(indexes.has("part_message_id_id_idx"), false);
    assert.equal(indexes.has("part_message_sequence_idx"), true);
    assert.equal(indexes.has("part_session_message_sequence_idx"), true);

    const ledger = db
      .prepare("select count(*) c from schema_migration where id='0025_part_index_cleanup'")
      .get() as { c: number };
    assert.equal(ledger.c, 1);

    // 老数据仍能按原格式解码。
    const messageRow = db.prepare("select * from message where id='msg_old'").get() as never;
    const partRow = db.prepare("select * from part where id='part_old'").get() as never;
    assert.equal(decodeMessageRow(messageRow).role, "assistant");
    const decodedPart = decodePartRow(partRow);
    assert.equal(decodedPart.type, "tool");
    assert.equal(decodedPart.type === "tool" ? decodedPart.state.status : undefined, "completed");
  } finally {
    db.close();
  }
});

test("新版本写入仍保留旧字段快照，回滚到旧二进制也能读", () => {
  const db = new DatabaseSync(":memory:");
  try {
    migrate(db);
    seedSession(db);

    const userMessage = {
      id: "msg_user" as MessageId,
      sessionID: SESSION_ID,
      role: "user",
      time: { created: 2000 },
      modelSelection: { providerId: "prov", modelId: "model" },
    } as unknown as MessageInfo;
    saveMessage(db, userMessage);

    const modelChange = {
      id: "part_model_change" as PartId,
      sessionID: SESSION_ID,
      messageID: userMessage.id,
      type: "timeline",
      timelineType: "model_change",
      fromModel: { providerId: "prov", modelId: "model-a" },
      toModel: { providerId: "prov", modelId: "model-b" },
      time: { start: 2000 },
    } as unknown as MessagePart;
    savePart(db, modelChange);

    const rawMessage = JSON.parse(
      (db.prepare("select data from message where id='msg_user'").get() as { data: string }).data,
    ) as Record<string, unknown>;
    // 旧二进制读的是 model；新版 Reader 读 modelSelection。两者必须同时存在。
    assert.deepEqual(rawMessage.model, { providerID: "prov", modelID: "model" });
    assert.deepEqual(rawMessage.modelSelection, { providerId: "prov", modelId: "model" });

    const rawPart = JSON.parse(
      (db.prepare("select data from part where id='part_model_change'").get() as { data: string })
        .data,
    ) as Record<string, unknown>;
    assert.equal((rawPart.toModel as Record<string, unknown>).modelID, "model-b");
    assert.deepEqual(rawPart.toModelSelection, { providerId: "prov", modelId: "model-b" });
    assert.deepEqual(rawPart.fromModelSelection, { providerId: "prov", modelId: "model-a" });
  } finally {
    db.close();
  }
});
