import type { DatabaseSync, SQLInputValue } from "node:sqlite";
import type {
  AppUsageDayModelRow,
  AppUsageDayRow,
  AppUsageModelRow,
  AppUsageProjectModelRow,
  AppUsageProjectRow,
  AppUsageQueryInput,
  AppUsageQueryResult,
  AppUsageToolRow,
  TaskUsageQueryInput,
  TaskUsageQueryResult,
  SessionPerformanceQueryInput,
  SessionPerformanceQueryResult,
  ModelUsageRecord,
  ToolUsageRecord,
  TurnUsageRecord,
} from "@zcode/contracts";
import { encodeJson } from "../json.js";

const USAGE_RETENTION_DAYS = 30;
const USAGE_RETENTION_MS = USAGE_RETENTION_DAYS * 24 * 60 * 60 * 1000;

export async function recordModelUsage(db: DatabaseSync, input: ModelUsageRecord): Promise<void> {
  const computedTotalTokens =
    input.computedTotalTokens ??
    inputSideTokensFromNormalizedUsage(
      input.inputTokens,
      input.cacheCreationInputTokens,
      input.cacheReadInputTokens,
    ) + integer(input.outputTokens);

  // 数据库沿用 0010 创建的历史列名；领域层使用更准确的 reasoningLevel。
  db.prepare(
    `
      insert into model_usage (
        id,
        logical_request_id,
        attempt_index,
        session_id,
        turn_id,
        trace_id,
        span_id,
        assistant_message_id,
        parent_user_message_id,
        query_source,
        provider_id,
        model_id,
        variant,
        agent,
        mode,
        task_type,
        status,
        started_at,
        first_token_at,
        completed_at,
        duration_ms,
        time_to_first_token_ms,
        finish_reason,
        tool_call_count,
        input_tokens,
        output_tokens,
        reasoning_tokens,
        cache_creation_input_tokens,
        cache_read_input_tokens,
        provider_total_tokens,
        computed_total_tokens,
        retry_count,
        retryable,
        cancelled_by_user,
        context_exceeded,
        error_type,
        error_code,
        error_message,
        raw_usage_json,
        provider_metadata_json,
        cost_usd,
        http_status
      )
      values (
        ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
        ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
        ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
        ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
      )
      on conflict(id) do update set
        logical_request_id = excluded.logical_request_id,
        attempt_index = excluded.attempt_index,
        session_id = excluded.session_id,
        turn_id = excluded.turn_id,
        trace_id = excluded.trace_id,
        span_id = excluded.span_id,
        assistant_message_id = excluded.assistant_message_id,
        parent_user_message_id = excluded.parent_user_message_id,
        query_source = excluded.query_source,
        provider_id = excluded.provider_id,
        model_id = excluded.model_id,
        variant = excluded.variant,
        agent = excluded.agent,
        mode = excluded.mode,
        task_type = excluded.task_type,
        status = excluded.status,
        started_at = excluded.started_at,
        first_token_at = excluded.first_token_at,
        completed_at = excluded.completed_at,
        duration_ms = excluded.duration_ms,
        time_to_first_token_ms = excluded.time_to_first_token_ms,
        finish_reason = excluded.finish_reason,
        tool_call_count = excluded.tool_call_count,
        input_tokens = excluded.input_tokens,
        output_tokens = excluded.output_tokens,
        reasoning_tokens = excluded.reasoning_tokens,
        cache_creation_input_tokens = excluded.cache_creation_input_tokens,
        cache_read_input_tokens = excluded.cache_read_input_tokens,
        provider_total_tokens = excluded.provider_total_tokens,
        computed_total_tokens = excluded.computed_total_tokens,
        retry_count = excluded.retry_count,
        retryable = excluded.retryable,
        cancelled_by_user = excluded.cancelled_by_user,
        context_exceeded = excluded.context_exceeded,
        error_type = excluded.error_type,
        error_code = excluded.error_code,
        error_message = excluded.error_message,
        raw_usage_json = excluded.raw_usage_json,
        provider_metadata_json = excluded.provider_metadata_json,
        cost_usd = excluded.cost_usd,
        http_status = excluded.http_status
      `,
  ).run(
    input.id,
    input.logicalRequestId,
    integer(input.attemptIndex),
    input.sessionID,
    input.turnID ?? null,
    input.traceID ?? null,
    input.spanID ?? null,
    input.assistantMessageID ?? null,
    input.parentUserMessageID ?? null,
    input.querySource,
    input.providerId,
    input.modelId,
    input.reasoningLevel ?? null,
    input.agent ?? null,
    input.mode ?? null,
    input.taskType ?? null,
    input.status,
    input.startedAt,
    input.firstTokenAt ?? null,
    input.completedAt ?? null,
    input.durationMs ?? null,
    input.timeToFirstTokenMs ?? null,
    input.finishReason ?? null,
    integer(input.toolCallCount),
    integer(input.inputTokens),
    integer(input.outputTokens),
    integer(input.reasoningTokens),
    integer(input.cacheCreationInputTokens),
    integer(input.cacheReadInputTokens),
    input.providerTotalTokens ?? null,
    computedTotalTokens,
    integer(input.retryCount),
    boolean(input.retryable),
    boolean(input.cancelledByUser),
    boolean(input.contextExceeded),
    input.errorType ?? null,
    input.errorCode ?? null,
    input.errorMessage ?? null,
    encodeJson(input.rawUsage),
    encodeJson(input.providerMetadata),
    typeof input.costUsd === "number" && Number.isFinite(input.costUsd) && input.costUsd >= 0
      ? input.costUsd
      : null,
    typeof input.httpStatus === "number" &&
      Number.isInteger(input.httpStatus) &&
      input.httpStatus >= 100 &&
      input.httpStatus <= 599
      ? input.httpStatus
      : null,
  );
  await pruneUsage(db);
}

export async function upsertTurnUsage(db: DatabaseSync, input: TurnUsageRecord): Promise<void> {
  db.prepare(
    `
      insert into turn_usage (
        session_id,
        turn_id,
        trace_id,
        user_message_id,
        status,
        started_at,
        first_model_start_at,
        first_token_at,
        completed_at,
        duration_ms,
        time_to_first_token_ms,
        model_request_count,
        model_retry_count,
        tool_call_count,
        tool_error_count,
        input_tokens,
        output_tokens,
        reasoning_tokens,
        cache_creation_input_tokens,
        cache_read_input_tokens,
        computed_total_tokens,
        retryable,
        cancelled_by_user,
        context_exceeded,
        error_type,
        error_code
      )
      values (
        ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
        ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
        ?, ?, ?, ?, ?, ?
      )
      on conflict(session_id, turn_id) do update set
        trace_id = coalesce(excluded.trace_id, turn_usage.trace_id),
        user_message_id = coalesce(excluded.user_message_id, turn_usage.user_message_id),
        status = excluded.status,
        started_at = min(turn_usage.started_at, excluded.started_at),
        first_model_start_at = coalesce(turn_usage.first_model_start_at, excluded.first_model_start_at),
        first_token_at = coalesce(turn_usage.first_token_at, excluded.first_token_at),
        completed_at = coalesce(excluded.completed_at, turn_usage.completed_at),
        duration_ms = coalesce(excluded.duration_ms, turn_usage.duration_ms),
        time_to_first_token_ms = coalesce(excluded.time_to_first_token_ms, turn_usage.time_to_first_token_ms),
        model_request_count = excluded.model_request_count,
        model_retry_count = excluded.model_retry_count,
        tool_call_count = excluded.tool_call_count,
        tool_error_count = excluded.tool_error_count,
        input_tokens = excluded.input_tokens,
        output_tokens = excluded.output_tokens,
        reasoning_tokens = excluded.reasoning_tokens,
        cache_creation_input_tokens = excluded.cache_creation_input_tokens,
        cache_read_input_tokens = excluded.cache_read_input_tokens,
        computed_total_tokens = excluded.computed_total_tokens,
        retryable = excluded.retryable,
        cancelled_by_user = excluded.cancelled_by_user,
        context_exceeded = excluded.context_exceeded,
        error_type = coalesce(excluded.error_type, turn_usage.error_type),
        error_code = coalesce(excluded.error_code, turn_usage.error_code)
      `,
  ).run(
    input.sessionID,
    input.turnID,
    input.traceID ?? null,
    input.userMessageID ?? null,
    input.status,
    input.startedAt,
    input.firstModelStartAt ?? null,
    input.firstTokenAt ?? null,
    input.completedAt ?? null,
    input.durationMs ?? null,
    input.timeToFirstTokenMs ?? null,
    integer(input.modelRequestCount),
    integer(input.modelRetryCount),
    integer(input.toolCallCount),
    integer(input.toolErrorCount),
    integer(input.inputTokens),
    integer(input.outputTokens),
    integer(input.reasoningTokens),
    integer(input.cacheCreationInputTokens),
    integer(input.cacheReadInputTokens),
    integer(input.computedTotalTokens),
    boolean(input.retryable),
    boolean(input.cancelledByUser),
    boolean(input.contextExceeded),
    input.errorType ?? null,
    input.errorCode ?? null,
  );
  await pruneUsage(db);
}

export async function upsertToolUsage(db: DatabaseSync, input: ToolUsageRecord): Promise<void> {
  db.prepare(
    `
      insert into tool_usage (
        id,
        session_id,
        turn_id,
        trace_id,
        tool_call_id,
        tool_name,
        side_effect_scope,
        read_only,
        destructive,
        approval_status,
        status,
        started_at,
        first_output_at,
        completed_at,
        duration_ms,
        time_to_first_output_ms,
        exit_code,
        output_bytes,
        stdout_bytes,
        stderr_bytes,
        truncated,
        retry_count,
        retryable,
        cancelled_by_user,
        error_type,
        error_code,
        error_message
      )
      values (
        ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
        ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
        ?, ?, ?, ?, ?, ?, ?
      )
      on conflict(id) do update set
        session_id = excluded.session_id,
        turn_id = coalesce(excluded.turn_id, tool_usage.turn_id),
        trace_id = coalesce(excluded.trace_id, tool_usage.trace_id),
        tool_call_id = excluded.tool_call_id,
        tool_name = case
          when excluded.tool_name = 'unknown' then tool_usage.tool_name
          else excluded.tool_name
        end,
        side_effect_scope = coalesce(excluded.side_effect_scope, tool_usage.side_effect_scope),
        read_only = coalesce(excluded.read_only, tool_usage.read_only),
        destructive = coalesce(excluded.destructive, tool_usage.destructive),
        approval_status = coalesce(excluded.approval_status, tool_usage.approval_status),
        status = case
          when tool_usage.status in ('completed', 'error', 'cancelled') and excluded.status = 'running'
            then tool_usage.status
          else excluded.status
        end,
        started_at = min(tool_usage.started_at, excluded.started_at),
        first_output_at = coalesce(tool_usage.first_output_at, excluded.first_output_at),
        completed_at = coalesce(excluded.completed_at, tool_usage.completed_at),
        duration_ms = coalesce(excluded.duration_ms, tool_usage.duration_ms),
        time_to_first_output_ms = coalesce(excluded.time_to_first_output_ms, tool_usage.time_to_first_output_ms),
        exit_code = coalesce(excluded.exit_code, tool_usage.exit_code),
        output_bytes = max(tool_usage.output_bytes, excluded.output_bytes),
        stdout_bytes = max(tool_usage.stdout_bytes, excluded.stdout_bytes),
        stderr_bytes = max(tool_usage.stderr_bytes, excluded.stderr_bytes),
        truncated = max(tool_usage.truncated, excluded.truncated),
        retry_count = excluded.retry_count,
        retryable = excluded.retryable,
        cancelled_by_user = excluded.cancelled_by_user,
        error_type = coalesce(excluded.error_type, tool_usage.error_type),
        error_code = coalesce(excluded.error_code, tool_usage.error_code),
        error_message = coalesce(excluded.error_message, tool_usage.error_message)
      `,
  ).run(...toolUsageValues(input));
  await pruneUsage(db);
}

export async function pruneUsage(
  db: DatabaseSync,
  input: { beforeTime?: number } = {},
): Promise<void> {
  const beforeTime = input.beforeTime ?? Date.now() - USAGE_RETENTION_MS;
  db.exec("begin immediate");
  try {
    db.prepare("delete from model_usage where started_at < ?").run(beforeTime);
    db.prepare("delete from turn_usage where started_at < ?").run(beforeTime);
    db.prepare("delete from tool_usage where started_at < ?").run(beforeTime);
    db.exec("commit");
  } catch (error) {
    db.exec("rollback");
    throw error;
  }
}

function toolUsageValues(input: ToolUsageRecord): SQLInputValue[] {
  return [
    input.id,
    input.sessionID,
    input.turnID ?? null,
    input.traceID ?? null,
    input.toolCallID,
    input.toolName,
    input.sideEffectScope ?? null,
    nullableBoolean(input.readOnly),
    nullableBoolean(input.destructive),
    input.approvalStatus ?? null,
    input.status,
    input.startedAt,
    input.firstOutputAt ?? null,
    input.completedAt ?? null,
    input.durationMs ?? null,
    input.timeToFirstOutputMs ?? null,
    input.exitCode ?? null,
    integer(input.outputBytes),
    integer(input.stdoutBytes),
    integer(input.stderrBytes),
    boolean(input.truncated),
    integer(input.retryCount),
    boolean(input.retryable),
    boolean(input.cancelledByUser),
    input.errorType ?? null,
    input.errorCode ?? null,
    input.errorMessage ?? null,
  ];
}

// 说明：按本地日归桶用固定偏移 tzOffsetMs，dayIndex = floor((started_at + off)/DAY)。
// DST 跨日边界存在最多 1 小时误差，对用量统计可接受。
export async function queryAppUsage(
  db: DatabaseSync,
  input: AppUsageQueryInput,
): Promise<AppUsageQueryResult> {
  const { since, until, tzOffsetMs } = input;
  const DAY_MS = 86_400_000;

  // 首次打开设置页时 range=all 会扫全表。旧实现把 totals/models/days/dayModels 拆成 4 条
  // SQL、tool 拆成 2 条，每条都要回表读 token 列；这里按 (本地日, model) 一次分组，
  // 再由同一批行派生 4 个视图。配合迁移 0023 的覆盖索引可走 index-only scan。
  const modelGroups = db
    .prepare(
      `select
         cast((started_at + ?) / ? as integer) as dayIndex,
         model_id as modelId,
         sum(computed_total_tokens) as totalTokens,
         sum(input_tokens) as inputTokens,
         sum(output_tokens) as outputTokens,
         sum(reasoning_tokens) as reasoningTokens,
         sum(cache_creation_input_tokens) as cacheCreationTokens,
         sum(cache_read_input_tokens) as cacheReadTokens,
         count(*) as requestCount,
         sum(case when status = 'error' then 1 else 0 end) as modelErrorCount,
         sum(time_to_first_token_ms) as ttftSumMs,
         count(time_to_first_token_ms) as ttftCount
       from model_usage
       where started_at >= ? and started_at <= ?
       group by dayIndex, model_id`,
    )
    .all(tzOffsetMs, DAY_MS, since, until) as Array<{
    dayIndex: number;
    modelId: string | null;
    totalTokens: number | null;
    inputTokens: number | null;
    outputTokens: number | null;
    reasoningTokens: number | null;
    cacheCreationTokens: number | null;
    cacheReadTokens: number | null;
    requestCount: number;
    modelErrorCount: number | null;
    ttftSumMs: number | null;
    ttftCount: number;
  }>;

  const totals = {
    totalTokens: 0,
    inputTokens: 0,
    outputTokens: 0,
    reasoningTokens: 0,
    cacheCreationTokens: 0,
    cacheReadTokens: 0,
    modelRequestCount: 0,
    modelErrorCount: 0,
    ttftSumMs: 0,
    ttftCount: 0,
  };
  const modelAgg = new Map<string | null, AppUsageModelRow>();
  const dayAgg = new Map<number, { dayIndex: number; totalTokens: number }>();
  const dayModels: AppUsageDayModelRow[] = [];
  for (const row of modelGroups) {
    const totalTokens = Number(row.totalTokens ?? 0);
    const inputTokens = Number(row.inputTokens ?? 0);
    const outputTokens = Number(row.outputTokens ?? 0);
    const requestCount = Number(row.requestCount ?? 0);
    totals.totalTokens += totalTokens;
    totals.inputTokens += inputTokens;
    totals.outputTokens += outputTokens;
    totals.reasoningTokens += Number(row.reasoningTokens ?? 0);
    totals.cacheCreationTokens += Number(row.cacheCreationTokens ?? 0);
    totals.cacheReadTokens += Number(row.cacheReadTokens ?? 0);
    totals.modelRequestCount += requestCount;
    totals.modelErrorCount += Number(row.modelErrorCount ?? 0);
    totals.ttftSumMs += Number(row.ttftSumMs ?? 0);
    totals.ttftCount += Number(row.ttftCount ?? 0);

    const model = modelAgg.get(row.modelId) ?? {
      modelId: row.modelId,
      totalTokens: 0,
      inputTokens: 0,
      outputTokens: 0,
      requestCount: 0,
    };
    model.totalTokens += totalTokens;
    model.inputTokens += inputTokens;
    model.outputTokens += outputTokens;
    model.requestCount += requestCount;
    modelAgg.set(row.modelId, model);

    const day = dayAgg.get(row.dayIndex) ?? { dayIndex: row.dayIndex, totalTokens: 0 };
    day.totalTokens += totalTokens;
    dayAgg.set(row.dayIndex, day);

    dayModels.push({ dayIndex: row.dayIndex, modelId: row.modelId, totalTokens });
  }

  const turnTotals = db
    .prepare(
      `select
         count(distinct session_id) as totalSessions,
         count(*) as totalTurns,
         avg(case when status = 'completed' then duration_ms else null end) as avgTurnDurationMs
       from turn_usage
       where started_at >= ? and started_at <= ?`,
    )
    .get(since, until) as Record<string, number | null>;
  const longestSession = db
    .prepare(
      `select coalesce(max(sessionDurationMs), 0) as longestSessionMs
       from (
         select coalesce(sum(case when status = 'completed' then duration_ms else 0 end), 0)
           as sessionDurationMs
         from turn_usage
         where started_at >= ? and started_at <= ?
         group by session_id
       )`,
    )
    .get(since, until) as Record<string, number | null>;

  // 同上：toolTotals / tools / toolDays 共用一次 (本地日, tool) 分组。
  const toolGroups = db
    .prepare(
      `select
         cast((started_at + ?) / ? as integer) as dayIndex,
         tool_name as toolName,
         count(*) as callCount,
         sum(case when status = 'error' then 1 else 0 end) as errorCount,
         sum(duration_ms) as durationSumMs,
         count(duration_ms) as durationCount
       from tool_usage
       where started_at >= ? and started_at <= ?
       group by dayIndex, tool_name`,
    )
    .all(tzOffsetMs, DAY_MS, since, until) as Array<{
    dayIndex: number;
    toolName: string;
    callCount: number;
    errorCount: number | null;
    durationSumMs: number | null;
    durationCount: number;
  }>;

  const toolTotals = { toolCallCount: 0, toolErrorCount: 0 };
  const toolAgg = new Map<
    string,
    {
      toolName: string;
      callCount: number;
      errorCount: number;
      durationSumMs: number;
      durationCount: number;
    }
  >();
  const toolDayAgg = new Map<number, number>();
  for (const row of toolGroups) {
    const callCount = Number(row.callCount ?? 0);
    const errorCount = Number(row.errorCount ?? 0);
    toolTotals.toolCallCount += callCount;
    toolTotals.toolErrorCount += errorCount;
    const tool = toolAgg.get(row.toolName) ?? {
      toolName: row.toolName,
      callCount: 0,
      errorCount: 0,
      durationSumMs: 0,
      durationCount: 0,
    };
    tool.callCount += callCount;
    tool.errorCount += errorCount;
    tool.durationSumMs += Number(row.durationSumMs ?? 0);
    tool.durationCount += Number(row.durationCount ?? 0);
    toolAgg.set(row.toolName, tool);
    toolDayAgg.set(row.dayIndex, (toolDayAgg.get(row.dayIndex) ?? 0) + callCount);
  }

  const turnDays = db
    .prepare(
      `select cast((started_at + ?) / ? as integer) as dayIndex, count(*) as turnCount
       from turn_usage
       where started_at >= ? and started_at <= ?
       group by dayIndex`,
    )
    .all(tzOffsetMs, DAY_MS, since, until) as Array<{ dayIndex: number; turnCount: number }>;

  // 合并三类按日统计到同一 dayIndex
  const dayMap = new Map<number, AppUsageDayRow>();
  for (const row of dayAgg.values()) {
    dayMap.set(row.dayIndex, {
      dayIndex: row.dayIndex,
      totalTokens: Number(row.totalTokens),
      turnCount: 0,
      toolCallCount: 0,
    });
  }
  for (const row of turnDays) {
    const existing = dayMap.get(row.dayIndex) ?? {
      dayIndex: row.dayIndex,
      totalTokens: 0,
      turnCount: 0,
      toolCallCount: 0,
    };
    existing.turnCount = Number(row.turnCount);
    dayMap.set(row.dayIndex, existing);
  }
  for (const [dayIndex, toolCallCount] of toolDayAgg) {
    const existing = dayMap.get(dayIndex) ?? {
      dayIndex,
      totalTokens: 0,
      turnCount: 0,
      toolCallCount: 0,
    };
    existing.toolCallCount = toolCallCount;
    dayMap.set(dayIndex, existing);
  }

  const models = [...modelAgg.values()].sort(compareModelUsageByTokens);
  const tools: AppUsageToolRow[] = [...toolAgg.values()]
    .map((tool) => ({
      toolName: tool.toolName,
      callCount: tool.callCount,
      errorCount: tool.errorCount,
      avgDurationMs: tool.durationCount > 0 ? tool.durationSumMs / tool.durationCount : null,
    }))
    .sort((left, right) => right.callCount - left.callCount);

  // 项目维度按 session.directory 分组，而不是按可碰撞的 project_id：
  // project_id 由路径 slug 生成，特殊字符会被折叠（如 F:\a-b\c 与 F:\a\b\c）。
  // usage 行随 session 外键级联删除，join 只统计仍然存在的会话。
  // 会话数必须按项目去重，单独聚合；Token 与请求数从下面的模型拆分结果派生，
  // 保证项目总量恒等于各模型段之和，即使两条查询之间发生并发写入也不会让段宽超出 100%。
  const projectSessionGroups = db
    .prepare(
      `select
         s.directory as projectPath,
         min(s.project_id) as projectId,
         count(distinct m.session_id) as sessionCount
       from model_usage m
       join session s on s.id = m.session_id
       where m.started_at >= ? and m.started_at <= ?
       group by s.directory`,
    )
    .all(since, until) as Array<{
    projectPath: string;
    projectId: string;
    sessionCount: number;
  }>;
  const projectMetaByPath = new Map<string, { projectId: string; sessionCount: number }>();
  for (const row of projectSessionGroups) {
    projectMetaByPath.set(row.projectPath, {
      projectId: row.projectId,
      sessionCount: Number(row.sessionCount ?? 0),
    });
  }

  const projectModelGroups = db
    .prepare(
      `select
         s.directory as projectPath,
         m.model_id as modelId,
         sum(m.computed_total_tokens) as totalTokens,
         count(*) as requestCount
       from model_usage m
       join session s on s.id = m.session_id
       where m.started_at >= ? and m.started_at <= ?
       group by s.directory, m.model_id`,
    )
    .all(since, until) as Array<{
    projectPath: string;
    modelId: string | null;
    totalTokens: number | null;
    requestCount: number;
  }>;
  const projectsByPath = new Map<
    string,
    {
      projectPath: string;
      totalTokens: number;
      requestCount: number;
      models: AppUsageProjectModelRow[];
    }
  >();
  for (const row of projectModelGroups) {
    const entry = projectsByPath.get(row.projectPath) ?? {
      projectPath: row.projectPath,
      totalTokens: 0,
      requestCount: 0,
      models: [],
    };
    const totalTokens = Number(row.totalTokens ?? 0);
    entry.totalTokens += totalTokens;
    entry.requestCount += Number(row.requestCount ?? 0);
    entry.models.push({ modelId: row.modelId, totalTokens });
    projectsByPath.set(row.projectPath, entry);
  }

  const projects: AppUsageProjectRow[] = [...projectsByPath.values()]
    .map((entry) => {
      const meta = projectMetaByPath.get(entry.projectPath);
      return {
        // 并发写入可能让项目只出现在其中一条查询里；缺失时退回路径，保证行仍可展示。
        projectId: meta?.projectId ?? entry.projectPath,
        projectPath: entry.projectPath,
        sessionCount: meta?.sessionCount ?? 0,
        totalTokens: entry.totalTokens,
        requestCount: entry.requestCount,
        models: entry.models.sort(compareModelUsageByTokens),
      };
    })
    .sort(
      (left, right) =>
        right.totalTokens - left.totalTokens ||
        (left.projectPath < right.projectPath ? -1 : left.projectPath > right.projectPath ? 1 : 0),
    );

  return {
    totals: {
      totalTokens: totals.totalTokens,
      inputTokens: totals.inputTokens,
      outputTokens: totals.outputTokens,
      reasoningTokens: totals.reasoningTokens,
      cacheCreationTokens: totals.cacheCreationTokens,
      cacheReadTokens: totals.cacheReadTokens,
      modelRequestCount: totals.modelRequestCount,
      modelErrorCount: totals.modelErrorCount,
      avgTimeToFirstTokenMs:
        totals.ttftCount > 0 ? totals.ttftSumMs / totals.ttftCount : null,
    },
    turnTotals: {
      totalSessions: Number(turnTotals.totalSessions ?? 0),
      totalTurns: Number(turnTotals.totalTurns ?? 0),
      avgTurnDurationMs:
        turnTotals.avgTurnDurationMs == null ? null : Number(turnTotals.avgTurnDurationMs),
      longestSessionMs: Number(longestSession.longestSessionMs ?? 0),
    },
    toolTotals: {
      toolCallCount: toolTotals.toolCallCount,
      toolErrorCount: toolTotals.toolErrorCount,
    },
    models,
    tools,
    days: [...dayMap.values()].sort((a, b) => a.dayIndex - b.dayIndex),
    dayModels,
    projects,
  };
}

export async function queryTaskUsage(
  db: DatabaseSync,
  input: TaskUsageQueryInput,
): Promise<TaskUsageQueryResult> {
  const rows = db
    .prepare(
      `select
         id,
         query_source as querySource,
         status,
         input_tokens as inputTokens,
         output_tokens as outputTokens,
         reasoning_tokens as reasoningTokens,
         cache_creation_input_tokens as cacheCreationTokens,
         cache_read_input_tokens as cacheReadTokens,
         computed_total_tokens as computedTotalTokens,
         provider_total_tokens as providerTotalTokens
       from model_usage
       where session_id = ?
       order by started_at asc, id asc`,
    )
    .all(input.sessionID) as Array<{
    cacheCreationTokens: number;
    cacheReadTokens: number;
    computedTotalTokens: number;
    inputTokens: number;
    outputTokens: number;
    providerTotalTokens: number | null;
    querySource: string;
    reasoningTokens: number;
    status: string;
  }>;

  let totalTokens = 0;
  let inputTokens = 0;
  let outputTokens = 0;
  let reasoningTokens = 0;
  let cacheCreationTokens = 0;
  let cacheReadTokens = 0;
  let modelErrorCount = 0;
  const inputBaselineBySource: Record<string, number> = {};

  for (const row of rows) {
    const rawTotalTokens = Number(row.providerTotalTokens ?? row.computedTotalTokens ?? 0);
    const inputSideTokens = inputSideTokensFromStoredUsage(row);
    const source = taskUsageInputBaselineSource(row.querySource);
    const incrementalInputTokens =
      source === undefined
        ? inputSideTokens
        : Math.max(0, inputSideTokens - (inputBaselineBySource[source] ?? 0));
    if (source !== undefined) {
      // 压缩会让后续 context input 变小；累计消耗不能因此回扣历史，
      // 但 baseline 必须降到压缩后的值，后续新增轮次才能继续按增量计算。
      inputBaselineBySource[source] = inputSideTokens;
    }

    const nonInputTokens = Math.max(0, rawTotalTokens - inputSideTokens);
    const rowOutputTokens = Number(row.outputTokens ?? 0);
    const rowReasoningTokens = Number(row.reasoningTokens ?? 0);
    totalTokens += incrementalInputTokens + nonInputTokens;
    inputTokens += incrementalInputTokens;
    outputTokens += rowOutputTokens;
    reasoningTokens += rowReasoningTokens;
    if (source === undefined) {
      cacheCreationTokens += Number(row.cacheCreationTokens ?? 0);
      cacheReadTokens += Number(row.cacheReadTokens ?? 0);
    }
    if (row.status === "error") {
      modelErrorCount += 1;
    }
  }

  return {
    sessionID: input.sessionID,
    totalTokens,
    inputTokens,
    outputTokens,
    reasoningTokens,
    cacheCreationTokens,
    cacheReadTokens,
    modelRequestCount: rows.length,
    modelErrorCount,
    inputBaselineBySource,
  };
}

/**
 * 会话性能累计：只读聚合 `model_usage` / `tool_usage` 的既有列，不引入新的写入路径。
 * 模型侧只取成功完成的**该会话自身**请求——失败/取消的请求可能带着残缺的 usage 与时间计量，
 * 混进 TPS 会同时污染分子与分母。工具侧按已落库调用累加，重叠并发的工具各算各的时长。
 *
 * 「自身请求」是哪些 `query_source` 由调用方给（`input.querySources`）：主会话是主链
 * `main_turn`，子智能体的子会话是 `subagent`。写死成 `main_turn` 会让子会话读出全 0。
 */
export async function querySessionPerformance(
  db: DatabaseSync,
  input: SessionPerformanceQueryInput,
): Promise<SessionPerformanceQueryResult> {
  // 口径是闭集且最多两个值：占位符按排序后的固定顺序拼，让同一套参数形状复用同一条
  // 预编译语句，避免每次都产生新 SQL 触发重编译。
  const sources = [...new Set(input.querySources)].sort();
  // 首内容可能晚于隐藏推理或缓冲输出，扣除 TTFT 会放大累计速度，并漏掉无 TTFT 的成功请求。
  // 与请求日志统一按正耗时请求的完整输出 / 总耗时聚合；TTFT 只参与独立平均，不影响 TPS 选样。
  const model = db
    .prepare(
      `select
         coalesce(sum(case when duration_ms is not null then duration_ms else 0 end), 0) as modelMs,
         count(*) as modelRequestCount,
         coalesce(sum(case when time_to_first_token_ms is not null then time_to_first_token_ms else 0 end), 0) as ttftSumMs,
         coalesce(sum(case when time_to_first_token_ms is not null then 1 else 0 end), 0) as ttftCount,
         coalesce(sum(case when duration_ms > 0 then output_tokens else 0 end), 0) as tpsOutputTokens,
         coalesce(sum(case when duration_ms > 0 then duration_ms else 0 end), 0) as tpsDurationMs
       from model_usage
       where session_id = ? and query_source in (${sources.map(() => "?").join(", ")}) and status = 'completed'`,
    )
    .get(input.sessionID, ...sources) as {
    modelMs: number;
    modelRequestCount: number;
    ttftSumMs: number;
    ttftCount: number;
    tpsOutputTokens: number;
    tpsDurationMs: number;
  };
  const tool = db
    .prepare(
      `select
         coalesce(sum(case when duration_ms is not null then duration_ms else 0 end), 0) as toolMs,
         count(*) as toolCallCount
       from tool_usage
       where session_id = ?`,
    )
    .get(input.sessionID) as { toolMs: number; toolCallCount: number };

  return {
    sessionID: input.sessionID,
    modelMs: Number(model.modelMs),
    toolMs: Number(tool.toolMs),
    modelRequestCount: Number(model.modelRequestCount),
    toolCallCount: Number(tool.toolCallCount),
    ttftSumMs: Number(model.ttftSumMs),
    ttftCount: Number(model.ttftCount),
    tpsOutputTokens: Number(model.tpsOutputTokens),
    tpsDurationMs: Number(model.tpsDurationMs),
  };
}

function compareModelUsageByTokens(
  left: { modelId: string | null; totalTokens: number },
  right: { modelId: string | null; totalTokens: number },
): number {
  const byTokens = right.totalTokens - left.totalTokens;
  if (byTokens !== 0) return byTokens;
  // 同 Token 的模型按 id 稳定排序，避免 SQL 分组顺序决定前端第 5/6 名与配色。
  const leftId = left.modelId ?? "";
  const rightId = right.modelId ?? "";
  return leftId < rightId ? -1 : leftId > rightId ? 1 : 0;
}

function inputSideTokensFromNormalizedUsage(
  inputTokens: number | null | undefined,
  cacheCreationTokens: number | null | undefined,
  cacheReadTokens: number | null | undefined,
): number {
  const input = integer(inputTokens);
  if (input > 0) {
    return input;
  }
  return integer(cacheCreationTokens) + integer(cacheReadTokens);
}

export function inputSideTokensFromStoredUsage(row: {
  cacheCreationTokens: number;
  cacheReadTokens: number;
  computedTotalTokens: number;
  inputTokens: number;
  outputTokens: number;
  providerTotalTokens: number | null;
}): number {
  const input = integer(row.inputTokens);
  const cache = integer(row.cacheCreationTokens) + integer(row.cacheReadTokens);
  if (input <= 0) {
    return cache;
  }
  if (cache <= 0) {
    return input;
  }

  const output = integer(row.outputTokens);
  const total = integer(row.providerTotalTokens ?? row.computedTotalTokens);
  if (total > 0) {
    const totalInputDistance = Math.abs(total - (input + output));
    const noCacheInputDistance = Math.abs(total - (input + cache + output));
    if (noCacheInputDistance < totalInputDistance) {
      return input + cache;
    }
  }

  // AI SDK v6 写入的 inputTokens 已经是 total input；历史表里 cache 字段只是 breakdown。
  // task usage 和 compact 基线不能再把 cache read/write 叠到 inputTokens 上。
  return input;
}

function taskUsageInputBaselineSource(querySource: string): string | undefined {
  if (
    querySource === "main_turn" ||
    querySource === "subagent" ||
    querySource === "workflow_child"
  ) {
    return querySource;
  }
  return undefined;
}

function integer(value: number | null | undefined): number {
  // providerTotalTokens 这类旧记录字段可能是 null；adapters 独立 tsc 需要先完成类型收窄。
  if (typeof value !== "number" || !Number.isFinite(value)) {
    return 0;
  }
  return Math.max(0, Math.trunc(value));
}

function boolean(value: boolean | undefined): number {
  return value ? 1 : 0;
}

function nullableBoolean(value: boolean | undefined): number | null {
  return value === undefined ? null : boolean(value);
}
