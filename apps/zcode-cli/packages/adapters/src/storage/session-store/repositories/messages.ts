import type { DatabaseSync } from "node:sqlite";
import type {
  MessageId,
  MessageInfo,
  MessagePart,
  MessageWithParts,
  PartId,
  SessionId,
  SessionStorePort,
} from "@zcode/contracts";
import { decodeMessageRow, decodePartRow, partCreatedAt } from "../codecs.js";
import { encodeJson } from "../json.js";
import type { MessageRow, PartRow } from "../rows.js";
import { touchSession } from "./sessions.js";

// 只补回旧版快照字段，不合并整个 JSON：递归 merge 会让已清空的 metadata/options 残留。
function preserveLegacyMembers(table: "message" | "part", keys: readonly string[]): string {
  return keys.reduce(
    (sql, key) =>
      `(select case when json_type(${table}.data, '$.${key}') is not null
      then json_set(previous.data, '$.${key}', json_extract(${table}.data, '$.${key}')) else previous.data end
      from (select ${sql} as data) as previous)`,
    "excluded.data",
  );
}

const MESSAGE_DATA_UPDATE = preserveLegacyMembers("message", [
  "model",
  "providerID",
  "modelID",
  "variant",
]);
const PART_DATA_UPDATE = preserveLegacyMembers("part", ["fromModel", "toModel", "model"]);

// on-conflict 的 sequence 规则：
// 同 scope 再保存必须原样保留现有 sequence——包括 NULL。coalesce(existing, excluded)
// 会把 NULL 历史行（迁移遗漏/旧版本二进制写入）在任何一次再保存时重排到队尾（excluded=max+1），
// assistant 完成后的二次 save 就足以触发，造成时间线漂移；NULL 由 0015 backfill 统一修复。
// 跨 scope 改绑（id 冲突但 session/message 不同，仅导入 upsert 场景）才取 excluded 的新 scope 队尾。
export async function saveMessage(
  db: DatabaseSync,
  input: MessageInfo,
  copyFrom?: Parameters<SessionStorePort["saveMessage"]>[1],
): Promise<void> {
  const { id, sessionID, ...data } = input;
  // 冻结旧版协议 mapper 无条件读取 user.model；缺少整个对象会让正文也无法打开。
  // 只补必需对象；旧行的原 model 仍由冲突更新/复制逻辑保留，新版 Reader 不使用它。
  const storedData =
    input.role === "user"
      ? {
          ...data,
          model: input.modelSelection
            ? {
                providerID: input.modelSelection.providerId,
                modelID: input.modelSelection.modelId,
                ...(input.modelSelection.options?.reasoningLevel
                  ? { variant: input.modelSelection.options.reasoningLevel }
                  : {}),
              }
            : {},
        }
      : data;
  const timeCreated = input.time.created;
  const timeUpdated =
    input.role === "assistant" ? (input.time.completed ?? Date.now()) : timeCreated;

  db.prepare(
    `
      insert into message (id, session_id, time_created, time_updated, data, sequence)
      values (
        ?,
        ?,
        ?,
        ?,
        ?,
        (
          select coalesce(max(sequence), -1) + 1
          from message
          where session_id = ?
        )
      )
      on conflict(id) do update set
        session_id = excluded.session_id,
        time_updated = excluded.time_updated,
        -- 旧字段是回滚快照，不能因新版 Reader 隐藏了它们而在普通更新时丢掉。
        data = case when message.session_id = excluded.session_id then ${MESSAGE_DATA_UPDATE} else excluded.data end,
        sequence = case
          when message.session_id = excluded.session_id then message.sequence
          else excluded.sequence
        end
      `,
  ).run(
    id,
    sessionID,
    timeCreated,
    timeUpdated,
    encodeJson(copyLegacyMembers(db, "message", storedData, copyFrom)),
    sessionID,
  );
  touchSession(db, sessionID, timeUpdated);
}

export async function removeMessage(
  db: DatabaseSync,
  input: { sessionID: SessionId; messageID: MessageId },
): Promise<void> {
  db.prepare("delete from message where id = ? and session_id = ?").run(
    input.messageID,
    input.sessionID,
  );
}

export async function savePart(
  db: DatabaseSync,
  input: MessagePart,
  copyFrom?: Parameters<SessionStorePort["savePart"]>[1],
): Promise<void> {
  const { id, sessionID, messageID, ...data } = input;
  let storedData: Record<string, unknown> = data;
  if (input.type === "timeline" && input.timelineType === "model_change") {
    const { fromModel, toModel, ...part } = data as typeof input;
    // 冻结旧版 Reader 直接访问 toModel.providerID；只为这一个必需对象做最小兼容写入。
    // 当前 Reader 不读它，更新同一旧行时 SQL 保留原快照，不持续反向同步。
    const oldToModel = toModel
      ? {
          providerID: toModel.providerId,
          modelID: toModel.modelId,
          ...(toModel.options?.reasoningLevel ? { variant: toModel.options.reasoningLevel } : {}),
          label: toModel.label,
        }
      : {};
    storedData = {
      ...part,
      toModel: oldToModel,
      fromModelSelection: fromModel,
      toModelSelection: toModel,
    };
  } else if (input.type === "subtask") {
    const { model, ...part } = data as typeof input;
    storedData = { ...part, modelSelection: model };
  }
  const now = Date.now();

  db.prepare(
    `
      insert into part (id, message_id, session_id, time_created, time_updated, data, sequence)
      values (
        ?,
        ?,
        ?,
        ?,
        ?,
        ?,
        (
          select coalesce(max(sequence), -1) + 1
          from part
          where message_id = ?
        )
      )
      on conflict(id) do update set
        message_id = excluded.message_id,
        session_id = excluded.session_id,
        time_updated = excluded.time_updated,
        data = case when part.message_id = excluded.message_id and part.session_id = excluded.session_id
          then ${PART_DATA_UPDATE} else excluded.data end,
        sequence = case
          when part.message_id = excluded.message_id and part.session_id = excluded.session_id
            then part.sequence
          else excluded.sequence
        end
      `,
  ).run(
    id,
    messageID,
    sessionID,
    partCreatedAt(input, now),
    now,
    encodeJson(copyLegacyMembers(db, "part", storedData, copyFrom)),
    messageID,
  );
  touchSession(db, sessionID, now);
}

function copyLegacyMembers(
  db: DatabaseSync,
  table: "message" | "part",
  data: Record<string, unknown>,
  source: Parameters<SessionStorePort["saveMessage"]>[1],
): Record<string, unknown> {
  if (!source) return data;
  // 复制只搬运存储快照；运行层不读取旧字段，也不能凭当前选择重建旧值。
  const row = db
    .prepare(`SELECT data FROM ${table} WHERE id=? AND session_id=?`)
    .get(source.id, source.sessionID);
  if (!row) throw new Error(`Storage copy source missing: ${table}/${source.id}`);
  const original = JSON.parse(String(row.data)) as Record<string, unknown>;
  const result = { ...data };
  const keys =
    table === "message"
      ? ["model", "providerID", "modelID", "variant"]
      : ["fromModel", "toModel", "model"];
  for (const key of keys) if (Object.hasOwn(original, key)) result[key] = original[key];
  return result;
}

export async function removePart(
  db: DatabaseSync,
  input: {
    sessionID: SessionId;
    messageID: MessageId;
    partID: PartId;
  },
): Promise<void> {
  db.prepare("delete from part where id = ? and message_id = ? and session_id = ?").run(
    input.partID,
    input.messageID,
    input.sessionID,
  );
}

type OrderedMessageRow = MessageRow & { __rowid?: number };

function compareStrings(a: string, b: string): number {
  return a < b ? -1 : a > b ? 1 : 0;
}

function compareMessageRows(a: OrderedMessageRow, b: OrderedMessageRow): number {
  const aNull = a.sequence === null ? 1 : 0;
  const bNull = b.sequence === null ? 1 : 0;
  if (aNull !== bNull) return aNull - bNull;
  if (a.sequence !== null && b.sequence !== null && a.sequence !== b.sequence) {
    return a.sequence - b.sequence;
  }
  if (a.time_created !== b.time_created) return a.time_created - b.time_created;
  if (typeof a.__rowid === "number" && typeof b.__rowid === "number" && a.__rowid !== b.__rowid) {
    return a.__rowid - b.__rowid;
  }
  return compareStrings(String(a.id), String(b.id));
}

function comparePartRows(a: PartRow, b: PartRow): number {
  const aNull = a.sequence === null ? 1 : 0;
  const bNull = b.sequence === null ? 1 : 0;
  if (aNull !== bNull) return aNull - bNull;
  if (a.sequence !== null && b.sequence !== null && a.sequence !== b.sequence) {
    return a.sequence - b.sequence;
  }
  if (a.time_created !== b.time_created) return a.time_created - b.time_created;
  return compareStrings(String(a.id), String(b.id));
}

/** 将原始 message/part 行解码为有序消息；sync 与只读 worker 共用同一解码与全序口径。 */
export function messagesFromRows(
  messageRows: readonly MessageRow[],
  partRows: readonly PartRow[],
): MessageWithParts[] {
  const partsByMessage = new Map<string, MessagePart[]>();
  const orderedPartRows = [...partRows].sort((a, b) => {
    const byMessage = compareStrings(String(a.message_id), String(b.message_id));
    return byMessage !== 0 ? byMessage : comparePartRows(a, b);
  });
  for (const row of orderedPartRows) {
    const part = decodePartRow(row);
    const list = partsByMessage.get(row.message_id) ?? [];
    list.push(part);
    partsByMessage.set(row.message_id, list);
  }
  const orderedMessageRows = [...messageRows].sort((a, b) =>
    compareMessageRows(a as OrderedMessageRow, b as OrderedMessageRow),
  );
  return orderedMessageRows.map((row) => ({
    info: decodeMessageRow(row),
    parts: partsByMessage.get(row.id) ?? [],
  }));
}

export async function messages(
  db: DatabaseSync,
  input: { sessionID: SessionId },
): Promise<MessageWithParts[]> {
  // 不在 SQLite 内做 temp B-tree 排序：按索引扫描后在 JS 用同一全序比较器排序，
  // 同时保留 NULL sequence 排最后与 rowid 平局语义（不新增 schema/索引写入成本）。
  const messageRows = db
    .prepare("select rowid as __rowid, * from message where session_id = ?")
    .all(input.sessionID) as unknown as MessageRow[];
  const partRows = db
    .prepare("select * from part where session_id = ?")
    .all(input.sessionID) as unknown as PartRow[];
  return messagesFromRows(messageRows, partRows);
}

/**
 * 最后 `limit` 条消息（含 parts，升序）。
 *
 * 冷开首帧的只读预览只读这一段，避免为了先看到最后几屏而读完整 transcript。
 * 顺序是 `messages()` 的尾部截取：先按全序倒序取 N 条，再反转恢复升序。
 */
export async function tailMessages(
  db: DatabaseSync,
  input: { sessionID: SessionId; limit: number },
): Promise<MessageWithParts[]> {
  if (input.limit <= 0) return [];
  const messageRows = db
    .prepare(
      `
      select rowid as __rowid, * from message
      where session_id = ?
      order by sequence is null desc, sequence desc, time_created desc, rowid desc
      limit ?
      `,
    )
    .all(input.sessionID, input.limit) as unknown as MessageRow[];
  if (messageRows.length === 0) return [];

  const messageIds = messageRows.map((row) => row.id);
  const placeholders = messageIds.map(() => "?").join(", ");
  const partRows = db
    .prepare(
      `
      select * from part
      where session_id = ? and message_id in (${placeholders})
      `,
    )
    .all(input.sessionID, ...messageIds) as unknown as PartRow[];
  return messagesFromRows(messageRows, partRows);
}

/**
 * 最后一条 assistant 消息（含 parts）。
 *
 * 子 agent manifest 只用最后一条 assistant 推导终态/摘要，而 `messages()` 要读该
 * 子会话的全部 part。子会话多、单会话工具输出大时，全量读取是冷恢复的主要 IO；
 * 这里按 `(session_id, sequence)` 索引倒序只取一条。排序是 `messages()` 的严格逆序：
 * 那里排最后的 assistant 就是这里选中的（NULL sequence 在 `messages()` 升序里排最后，
 * 因此倒序必须排最前）。
 */
export async function lastAssistantMessage(
  db: DatabaseSync,
  input: { sessionID: SessionId },
): Promise<MessageWithParts | null> {
  const row = db
    .prepare(
      `
      select id from message
      where session_id = ? and json_extract(data, '$.role') = 'assistant'
      order by sequence is null desc, sequence desc, time_created desc, rowid desc
      limit 1
      `,
    )
    .get(input.sessionID) as { id: string } | undefined;
  if (!row) return null;
  return messageWithParts(db, {
    sessionID: input.sessionID,
    messageID: row.id as MessageId,
  });
}

export async function messageWithParts(
  db: DatabaseSync,
  input: { sessionID: SessionId; messageID: MessageId },
): Promise<MessageWithParts | null> {
  const messageRow = db
    .prepare("select * from message where id = ? and session_id = ?")
    .get(input.messageID, input.sessionID) as unknown as MessageRow | undefined;
  if (!messageRow) return null;

  const partRows = db
    .prepare(
      `
      select * from part
      where message_id = ? and session_id = ?
      order by sequence is null, sequence, time_created, id
      `,
    )
    .all(input.messageID, input.sessionID) as unknown as PartRow[];
  return {
    info: decodeMessageRow(messageRow),
    parts: partRows.map(decodePartRow),
  };
}
