/**
 * 0025：删除 part 表上两个被覆盖的索引，降低每次 part 写入的索引维护与 WAL 体积。
 *
 * - `part_session_idx(session_id)` 是
 *   `part_session_message_sequence_idx(session_id, message_id, sequence)` 的前缀列；
 * - `part_message_id_id_idx(message_id, id)` 被
 *   `part_message_sequence_idx(message_id, sequence, time_created, id)` 覆盖。
 *
 * 只删除冗余索引，不改表结构、不读写用户行数据；外键级联仍可使用剩余索引的前缀列。
 */
export const PART_INDEX_CLEANUP_MIGRATION_SQL = `
  drop index if exists part_session_idx;
  drop index if exists part_message_id_id_idx;
`;
