# ND00 分册：Usage 与 request logs

## 分册边界与共享合同

本分册记录当前原版 Settings `usage` 与 `requestLogs`：应用使用统计、Coding Plan 来源/套餐 tab、模型请求日志的分页/筛选/字段、远端身份与环境范围，以及与“完整模型 I/O 留存”的区别。主归属 ND38（Coding Plan/额度交易归 ND39，本册只记录使用统计展示与来源 gate）。

本轮为只读源码审查；**SC 设计场景仍为 `planned`，领域完整 UI/native 尚未执行**。主会话已运行 modelRequestLogs logic 等局部断言并通过，scope 见 [validation](validation.md)；modelRequestLogs service、真实网络/远端环境未运行。所有场景保持 `planned`，没有新增 `passed`。

**owner、环境与端口**

- `usage`：[`UsageStatsSection`](../../../packages/ui/src/settings/UsageStatsSection.tsx) → `AppUsagePanel` / `CodingPlanUsagePanel`；数据来自 `useUsageStats`/`useAppUsageStats` 的 `IUsageStatsService`（[useUsageStats.ts](../../../packages/ui/src/hooks/useUsageStats.ts)）。
- `requestLogs`：[`RequestLogsSection`](../../../packages/ui/src/settings/request-logs/RequestLogsSection.tsx) → `useWorkspaceServicesResolution` 后包 `ServiceProvider`，用 **target 环境** 的 `usageStatsService` 与 `providerSettingsService`，并传 `remoteSessionId`。
- 两者均不是“完整 I/O 正文”入口；完整模型 I/O 留存由 `modelIoFullRetentionEnabled` + CLI rollout/debug 数据源管理（见 storage/archive 分册）。
- Usage 的来源 gate 由 `SettingsPage` 的 provider access/entitlement 计算（`useProviderSettingsView`、`useUsageEntitlement`、`useEnterpriseCodingPlanProducts`），不是 Usage 子面板自行猜测。

**实际数据与字段**

- App Usage：`AppUsageRange = today|7d|30d|all`；`AppUsageSnapshot` 含 totals、models、days、dayModels、tools、heatmap、range、generatedAt。`AppUsagePanel` 同时请求 `all`（lifetime summary + heatmap）和当前 range；刷新用 `force`。
- Coding Plan：`CodingPlanUsageRange = 7d|30d`（趋势）；snapshot 含 quota/limits/reset、tokens、cost、requests、provider/model 系列；entitlement snapshot 优先用于 quota remaining。
- Request logs：`view = requests|providers|models`；`range = today|7d|30d`；`status = running|completed|error|cancelled`（可选）；`page` 1..100000、`pageSize` 上限 `MODEL_REQUEST_LOG_MAX_PAGE_SIZE`；`sortDirection=asc|desc`；`timeZone` 来自浏览器；请求还带 `workspacePath/workspaceIdentity/remoteSessionId`。
- Request row：`id,sessionId,startedAt,querySource,providerId,modelId,status,inputTokens,uncachedInputTokens,outputTokens,cacheReadTokens,cacheCreationTokens,totalTokens,cacheHitRate,tokensPerSecond,timeToFirstTokenMs,durationMs,costUsd,httpStatus,retryCount`；group row：`providerId,modelId,requestCount,totalTokens,costUsd,costKnownCount,successRate,tokensPerSecond,timeToFirstTokenMs`。
- 表格列：requests 视图显示 model/provider、input、output、cache、speed、first token、duration、status；providers/models 视图显示 group 聚合列。未知计量用 `—`，不伪造 0。

**失败、迟到与范围**

- Request logs 用 generation + targetKey + snapshotScope：同环境同视图刷新失败可保留旧快照；换筛选失败不展示旧筛选结果；换 target 不复用旧环境数据。
- 分页/计数与视图无关，同一 target 内切视图/筛选/翻页保留上次 counts/total，避免宽度抖动。
- Usage 的 Coding Plan 来源只在已确认套餐时生成；`hasActiveCodingPlanSnapshot` 除明确 `no_plan` 外，`unavailable` 仍保留 tab，避免额度临时失败时入口闪没。加载中的编码计划 tab 不立即回退，确认无套餐后才回 App。
- App Usage 聚合本地 session 历史，但服务实例来自当前 context；不要把它写成“永远本机”。

## CAP 条目

### CAP-USAGE-TABS Usage section, app tab, and coding plan source tabs

- 主归属：ND38/ND39。场景：SC-CAP-36。
- 实现：`implemented`。源码：`SettingsPage` 的 `usageActiveTab`、`SettingsUsageProviderTabs`、`usageCodingPlanSources`、`handleUsageTabSelect`；`UsageStatsSection`。
- tab = `app` + 每个有效 coding plan source `codingPlan:<sourceId>`；legacy `codingPlan` 会落到第一份真实 source；sidebar preference 优先，缺失回退第一份；source 消失回第一份或 app。
- 只有 `showUsageCodingPlanTab` 为 true 时才显示套餐 tab；确认无套餐且 provider/entitlement 加载结束后才回 App。
- 证据/状态：`source-reviewed`；本审计范围未定位 usage tab 专属 UI 测试（未执行）。

### CAP-USAGE-APP App usage ranges, lifetime strip, heatmap, and refresh

- 主归属：ND38。场景：SC-CAP-37。
- 实现：`implemented`。源码：`AppUsagePanel`；`useAppUsageStats`；`appUsageSummaryStripViewModel`；`UsageHeatmap`。
- 固定请求 lifetime `all` + 当前 range；range tabs 不含 `all`（lifetime 单独展示）；loading 且无 snapshot 显示 loading 空态；有 lifetime 但无当前 range 仍显示 strip；错误显示 error notice + 空态；刷新 force 两者。
- 图表 lazy load，避免 recharts 阻断 renderer；图表失败由 `UsageChartLoadBoundary` 隔离，不影响 strip。
- 证据/状态：`source-reviewed`；`appUsageSummaryStrip.test.ts` 覆盖摘要 view model（未执行）。

### CAP-USAGE-CODING-PLAN Coding plan source gating, quota, and chart ranges

- 主归属：ND38/ND39。场景：SC-CAP-38。
- 实现：`conditional`。源码：`SettingsPage` 的 entitlement/provider access；`CodingPlanUsagePanel` 的 `useUsageEntitlement` 分支、quota cards、趋势图、quota reset opportunity。
- 个人 source 需 provider access + active snapshot；team source 需 team account access + subscribed products；team 走 teamEntitlement，不误用 individual。`CodingPlanUsagePanel` 明确 `void workspaceIdentity/workspacePath`，数据来自当前环境服务，不是 target 参数。
- quota reset/purchase/购买属于 ND39 服务动作；本册只记录展示与 gates，不在本轮触发任何购买/重置。
- 证据/状态：`source-reviewed`；无 Coding Plan UI 专属测试（本审计范围；未执行）。

### CAP-USAGE-ENV Environment scope of usage vs request logs

- 主归属：ND38。场景：SC-CAP-36、SC-CAP-39。
- 实现：`implemented`（但两者不同）。源码：`UsageStatsSection` 未包 target provider；`RequestLogsSection` 的 `useWorkspaceServicesResolution`。
- Usage 使用激活环境 `useServices()`；Request logs 使用 target workspace 并传 `remoteSessionId`。原生实现不能把二者合并为同一“当前环境”假设。
- 远端断开/切换时，request logs 不复用旧 target 快照；usage 按激活环境服务行为，当前远端/本机差异未定义（`undefined`），需 ND38 明确。
- 证据/状态：`source-reviewed`；无跨环境 UI 测试（未执行）。

### CAP-USAGE-ERROR-EMPTY Empty, loading, error, and stale snapshot

- 主归属：ND38。场景：SC-CAP-37、SC-CAP-38。
- 实现：`implemented`。源码：`AppUsagePanel`、`CodingPlanUsagePanel`、`UsageStatsErrorNotice`、`usageStatsUiParts`。
- App：无 snapshot + error → error notice + empty；有 snapshot + error → 保留数据并提示。Coding Plan：无来源/加载中/错误分别展示，不用旧的 app snapshot 冒充套餐数据。
- 旧请求按 requestVersion 丢弃；切 source/range 不复用不匹配快照。
- 证据/状态：`source-reviewed`；无 UI 测试（未执行）。

### CAP-LOGS-QUERY Request log views, range, status, paging, and sort

- 主归属：ND38。场景：SC-CAP-39。
- 实现：`implemented`。源码：`RequestLogsPanel`；[modelRequestLogs.ts](../../../packages/ui/src/lib/modelRequestLogs.ts)；`useModelRequestLogs`。
- 默认 `today/requests/page 1/desc`；视图/range/status 变化重置 page=1；sort 切换方向并回 page 1；page clamp 1..100000；pageSize 来自 shared 常量。
- 查询严格 schema：远程请求必须有 workspacePath；`workspaceIdentity/remoteSessionId` 不被 CLI 查询接收（Host 路由身份只在服务契约携带）。
- 证据/状态：`source-reviewed`；本轮运行的是 `packages/ui/src/lib/modelRequestLogs.test.ts` 的 UI 纯逻辑断言，scope 见 validation；`packages/shared/src/model-request-logs.test.ts` 与 `modelRequestLogsService.test.ts` 未执行。

### CAP-LOGS-FIELDS Request log table columns and unknown metrics

- 主归属：ND38。场景：SC-CAP-39。
- 实现：`implemented`。源码：`RequestLogTable`；`formatRequestLogDuration/Percent/Speed/Cache`。
- requests 视图逐行展示 token/cache/speed/first token/duration/status；providers/models 展示 group 聚合；未知值用 `—`，cost 已知 0 与未知区分（`costKnownCount`）；provider 名称缺失回退 providerId。
- 表格不显示完整 request/response 正文、system prompt 或 tool I/O；那是 `modelIoFullRetentionEnabled` 的 rollout/debug 数据。
- 证据/状态：`source-reviewed`；`modelRequestLogs.test.ts` 本轮已运行并通过（scope 见 validation）；`modelRequestLogsService.test.ts` 未执行。

### CAP-LOGS-IDENTITY Remote identity and target-environment routing

- 主归属：ND38。场景：SC-CAP-39、SC-CAP-40。
- 实现：`implemented`。源码：`RequestLogsSection` 的 `useWorkspaceServicesResolution(workspacePath, undefined, workspaceIdentity)` + `remoteSessionId`；`useModelRequestLogs` targetKey。
- 同路径不同 identity 不能复用旧快照；`remoteSessionId` 贯穿；切换 target 时 loading 且不展示旧 target 数据。
- 服务契约要求 remote request logs 带 workspacePath；path-only 关联被测试拒绝。
- 证据/状态：`source-reviewed`；`modelRequestLogsService.test.ts` 覆盖远端身份转发（未执行）。

### CAP-LOGS-FAILURE Failure, retry, and no-empty-on-error

- 主归属：ND38。场景：SC-CAP-40。
- 实现：`implemented`。源码：`useModelRequestLogs` 的 error/snapshotScope；`RequestLogsPanel` 的 error alert + retry。
- 失败不把错误变成空数据；同 target 同视图失败保留旧快照并显示 error；换筛选失败丢弃旧筛选快照；重试重新请求；未连接显示 connecting，不伪造 0 行。
- 证据/状态：`source-reviewed`；`modelRequestLogsService.test.ts` 断言“对端不可用保留失败”（未执行）。

### CAP-LOGS-VS-MODEL-IO Request facts vs full model I/O retention

- 主归属：ND38/ND31。场景：SC-CAP-41。
- 实现：`implemented`（不同数据源）。源码：`settings.modelIoFullRetention`（general）；CLI `getModelIoDir`（`cli/debug` vs `cli/rollout`）；request logs 只读模型请求统计。
- 完整 I/O 留存开关不改变 request logs 的字段/来源；request logs 不是完整正文；model trajectory 又是不同数据源（`cli/debug`/`cli/rollout` 分类）。
- 不得把三者合并成一个日志 cache；权限、脱敏与保留策略分别归属。
- 证据/状态：`source-reviewed`；无直接测试（未执行）。

## 固定长尾

- `usage` tab：`app`、`codingPlan`、`codingPlan:<sourceId>`（个人/团队、zai/bigmodel）；无套餐时只有 app。
- App range：`today/7d/30d/all`；只有前三个是 tab，`all` 用于 lifetime strip+heatmap。
- Request logs：3 视图、3 range、4 状态、asc/desc、page/pageSize 上限、时区、未连接/加载/错误/空、未知计量。
- 远端：path+identity+remoteSessionId；usage 与 request logs 环境语义不同，保持 `undefined` 直到 ND38 明确。
- 不恢复已移除的 provider 默认入口 / 旧 usage 聚合 fallback；request logs 不读 monitor 或聚合作为 fallback。

## 正式场景

### SC-CAP-36 Usage tabs, sources, entitlement gates, and fallback

- Setup: 无套餐；仅个人 zai；仅 bigmodel；team source；个人+team 多来源；sidebar preference 指向不存在 source；provider/entitlement 加载中/失败/`no_plan`/`unavailable`。
- Action: 打开 usage；切换 tab；从 sidebar“更多”进入 codingPlan；等加载结束；切 source 后关闭重开。
- Assertions: 只有有效来源生成 tab；legacy `codingPlan` 落第一真实 source；preference 优先、缺失回退；加载中不闪回 app；`no_plan` 隐藏、`unavailable` 保留；多来源 label 不重复；app tab 始终有。
- Required evidence: `SettingsPage` usage source/entitlement、`SettingsUsageProviderTabs`、`UsageStatsSection`、`hasActiveCodingPlanSnapshot`、`shouldFallbackSettingsUsageTabToApp`。现有测试：本审计范围未定位 usage tab 专属 UI 测试；未执行。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-37 App usage ranges, lifetime, heatmap, loading, and error

- Setup: 空历史；只有 lifetime；当前 range 无数据；成功/失败 snapshot；图表 lazy 失败。
- Action: 打开 usage app；切换 today/7d/30d；刷新；图表加载失败。
- Assertions: lifetime `all` 与当前 range 分开请求；range 变化只影响当前图表；loading 不清 lifetime；错误时已有数据保留、无数据给空态；strip 不依赖图表成功；未知计量不伪造 0。
- Required evidence: `AppUsagePanel`、`useAppUsageStats`、`appUsageSummaryStripViewModel`、`UsageChartLoadBoundary`、`appUsageSummaryStrip.test.ts`。未执行。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-38 Coding plan quota, individual/team isolation, ranges, and reset opportunity

- Setup: zai individual、bigmodel individual、zai team、bigmodel team；subscribed/non-subscribed team products；entitlement loading/error/unavailable；quota full/partial；reset opportunity visible/processing/completed。
- Action: 打开各 source tab；切换 7d/30d；刷新；查看 quota/reset 入口（不实际购买/重置）。
- Assertions: individual 与 team 不串 provider；team 只用 team entitlement；无订阅不生成 source；quota 优先 entitlement；reset 入口只展示不自动触发；失败不清空已有图表。
- Required evidence: `CodingPlanUsagePanel`、`buildCodingPlanUsageSources`、`useUsageEntitlement`、`useEnterpriseCodingPlanProducts`、quota reset view model。未执行。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-39 Request log views, filters, pagination, sort, and fields

- Setup: 多 provider/model 的合成 rows/groups；四种 status；空结果；大 total；未知 cost/tokens/rate；多时区。
- Action: 切 requests/providers/models；切 range/status；翻页；切排序；刷新。
- Assertions: 查询参数准确、page 重置规则正确；请求行/分组字段与 unknown 展示正确；counts/total 跨视图保留；排序只改方向；未连接不伪造空；敏感正文不在列中。
- Required evidence: `RequestLogsPanel`、`modelRequestLogs.ts`、`RequestLogTable`、`useModelRequestLogs`；`packages/ui/src/lib/modelRequestLogs.test.ts` 的局部纯逻辑断言本轮已运行并通过（scope 见 validation）；shared schema 的 `model-request-logs.test.ts`、`modelRequestLogsService.test.ts` 与真实 UI 流程未执行。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-40 Request log target switch, identity, failure, and retry

- Setup: 同路径不同 identity、远端 session、断连、快速切 workspace、同视图失败/换筛选失败。
- Action: 切 target；刷新失败的同一筛选；换筛选后失败；点 retry。
- Assertions: remoteSessionId 贯穿；不同 identity 不复用旧快照；同视图失败保留旧数据并报错；换筛选失败不显示旧行；retry 重新请求；未连接显示 connecting；错误不转成空数据。
- Required evidence: `RequestLogsSection` target resolution、`useModelRequestLogs` generation/snapshotScope、`modelRequestLogsService` identity 转发。未执行。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-41 Model I/O retention vs request facts

- Setup: `modelIoFullRetentionEnabled` true/false；rollout/debug 目录有/无；request logs 有数据但完整 I/O 关闭；storage 分类。
- Action: 切换完整 I/O；查看 request logs；查看 storage 分类；不读取真实请求正文。
- Assertions: 开关只影响 I/O 留存数据源，不改变 request logs 查询/列；request logs 不包含完整正文；trajectory/rollout/debug 与 request logs 分源；storage 分类不把请求日志当可清理正文。
- Required evidence: `settingsPageHelpers` 的 modelIo 控件、`SettingsPage.handleModelIoFullRetentionEnabledChange`、`getModelIoDir`、`modelRequestLogs` schema。未执行。
- Status: planned（source-reviewed；未执行）。
