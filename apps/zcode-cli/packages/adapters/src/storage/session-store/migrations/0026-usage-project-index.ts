/**
 * 0026：App Usage「项目用量排行」的聚合索引。
 *
 * 排行按 `session.directory` 分组，需要从 `model_usage` 读取 `session_id` 与
 * `computed_total_tokens`。已有 0023 的覆盖索引不包含 `session_id`，新查询会回表；
 * 这里补一条只服务该聚合的窄索引，保持按 `started_at` 过滤后仍可 index-only scan。
 * 只新增索引，不改表结构与用户数据。
 */
export const USAGE_PROJECT_RANKING_INDEX_MIGRATION_SQL = `
  create index if not exists model_usage_project_agg_idx
    on model_usage(started_at, session_id, computed_total_tokens);
`;
