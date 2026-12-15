// 冻结本次迁移 SQL：取消归档真实 1→0 的时间，供自动归档排除用户刚取消归档的任务。
// 只新增列，不改已有 migration checksum；旧行该列为 NULL，自动归档按 0 处理。
export const TASK_UNARCHIVED_AT_MIGRATION_SQL = "ALTER TABLE tasks ADD COLUMN unarchived_at INTEGER;";
