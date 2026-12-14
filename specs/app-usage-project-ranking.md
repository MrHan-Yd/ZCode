# App Usage 项目用量排行

## 背景

设置页「使用统计 → 应用用量」目前只有按日趋势、Token 活动热力图和模型用量。用户需要知道
Token 花在哪些项目（工作区）上，因此在「模型用量」下方新增「项目用量排行」。

参考布局（仅示意字段，不是最终样式）：每行左侧为项目名 + 路径，右侧为会话数、Token 用量、
占比，下方是一条按占比填充的进度条。

## 产品规则

1. 区块顺序固定：摘要条 → 热力图 → 范围切换 → 每日趋势图 → 模型用量 → **项目用量排行** →
   刷新按钮。项目排行跟随当前范围（7d / 30d）的 `AppUsageSnapshot`。
2. 每个项目展示四项信息：
   - 项目名：工作区目录的最后一段（`basenameFromPath`），路径为空时回退为完整路径；
   - 项目路径：`session.directory` 原样展示，窄屏隐藏（`sm` 以上显示）；
   - 会话数：该项目在统计范围内产生过模型用量的去重会话数；
   - Token 用量 + 占比：Token 使用与模型用量区块一致的 compact 记法（中文 `12.5 亿`），
     占比按项目 Token 总量归一化。
3. 排序按 Token 用量降序；0 Token 的项目不展示。
4. 最多展示 6 行；超过 6 个项目时，保留前 5 个并其余合并为一行「其他项目」，会话数与会话 Token
   求和、占比继续参与归一化，进度条使用第 6 个图表色（调色板只有 6 色，6 行可保证颜色不重复）。
5. 空态复用 `settings.usage.emptyTitle` / `settings.usage.emptyDescription`，与同页其他
   图表一致。
6. 进度条颜色复用 `getAppUsageModelChartColor(index)`，与模型饼图保持同一套主题色；
   轨道使用 `bg-border/60`，暗色/亮色主题自动适配。

## 状态所有者

- 事实源仍是 CLI 进程 SQLite 的 `model_usage` / `session` 表，唯一聚合入口是
  `apps/zcode-cli/packages/adapters/src/storage/session-store/repositories/usage.ts`
  的 `queryAppUsage`。
- `buildAppUsageSnapshot` 只做纯映射与占比归一化，不新增缓存或状态。
- UI 侧 `AppUsageProjectRanking` 是纯展示组件，数据由 `AppUsagePanel` 已持有的
  `snapshot` 下发，不新增 hook 或请求。

## 接口

`AppUsageSnapshot` 增加字段：

```ts
projects: Array<{
  projectId: string;
  projectPath: string;
  sessionCount: number;
  totalTokens: number;
  requestCount: number;
  share: number; // 0..1，按 projects 的 Token 总量归一化
}>;
```

`AppUsageQueryResult` 增加 `projects: AppUsageProjectRow[]`，由 `queryAppUsage` 额外执行
一条聚合 SQL：

```sql
select
  s.directory as projectPath,
  min(s.project_id) as projectId,
  count(distinct m.session_id) as sessionCount,
  sum(m.computed_total_tokens) as totalTokens,
  count(*) as requestCount
from model_usage m
join session s on s.id = m.session_id
where m.started_at >= ? and m.started_at <= ?
group by s.directory
order by totalTokens desc;
```

会话删除时 usage 行随外键级联删除，因此 `join` 不会产生无法归属项目的 orphan 行；
占比在项目 Token 总量内归一化，每行占比之和仍为 100%。

为保持查询 index-only，新增迁移 0026：

```sql
create index if not exists model_usage_project_agg_idx
  on model_usage(started_at, session_id, computed_total_tokens);
```

`schema` 中 `projects` 使用 `.default([])`，兼容尚未升级的远端 CLI。

i18n 新增 `settings.usage.projectRankingTitle`、`settings.usage.projectRanking.sessions`、
`settings.usage.projectRanking.other`、`settings.usage.projectRanking.unknownProject`
（zh-CN / en-US）。

## 验收场景

1. 打开「设置 → 使用统计 → 应用用量」，模型用量下方出现「项目用量排行」。
2. 每行显示项目名、路径、会话数、Token 用量和占比；Token 记法与模型用量区块一致。
3. 排名按 Token 降序；占比之和在未触发「其他项目」时等于 100%。
4. 切换 7d / 30d，项目排行随范围变化，不残留上一个范围的数据。
5. 没有任何项目用量时显示同一套空态文案。
6. 超过 6 个项目时，保留前 5 个，其余合并为「其他项目」，其会话数与 Token 为剩余项目之和。
7. 窄屏下路径隐藏，项目名与右侧指标不横向溢出。
8. 旧版远端 CLI 不返回 `projects` 时，快照解析为 `[]`，页面显示空态而不是报错。

## 已知限制

- 项目按 `session.directory` 原始字符串分组，不做大小写或分隔符归一化：Windows 上同一路径的
  大小写变体可能拆成两行；同一绝对路径但不同 `workspaceIdentity` 的远端工作区无法区分。
  这两类情况都罕见，换取的是避免 `project_id` slug 碰撞导致的错误合并。
- 已删除会话的 usage 行随外键级联删除，不会留下无法归属项目的 orphan。
- 「其他项目」行只聚合会话数与 Token，不提供下钻列表。
