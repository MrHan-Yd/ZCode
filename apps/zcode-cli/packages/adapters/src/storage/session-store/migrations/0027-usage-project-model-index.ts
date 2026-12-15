/**
 * 0027：项目用量排行「按模型拆分」的聚合索引，并回收 0026 的窄索引。
 *
 * 项目内模型拆分需要按 (session.directory, model_id) 分组，并从 `model_usage` 读取
 * `session_id`、`model_id` 与 `computed_total_tokens`。0026 的索引不含 `model_id`；
 * 新索引列集同时覆盖项目会话数查询（started_at / session_id）与模型拆分查询，
 * 因此 0026 的窄索引在该查询上已被完全覆盖，继续保留只会增加每次写入的索引维护成本。
 *
 * 只调整索引，不改表结构与用户数据。
 */
export const USAGE_PROJECT_MODEL_INDEX_MIGRATION_SQL = `
  create index if not exists model_usage_project_model_agg_idx
    on model_usage(started_at, session_id, model_id, computed_total_tokens);

  drop index if exists model_usage_project_agg_idx;
`;
