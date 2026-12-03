# ND29 编排与动态工作流执行合同

**状态：已完成（2026-12-03，命令面/投影/拒绝语义竖切；真实 Host 命令验证受本机模型限制）。** 对应 [任务书](../reconstruction-tasks.md) ND29，依赖 ND04–ND08、ND15–ND16。全部实现留在 `native/mygo`；编排/动态工作流引擎、工具面、脚本校验、权限、capability/realm、调度与 journal 仍由 CLI/runtime 唯一拥有，原生端只补命令提交端与只读投影。

## 1. 现状与目标

原版编排与动态工作流的事实分布在两个 runtime 子系统：

- **编排（orchestration）**：`setOrchestration` 写会话 runtime 配置，下一轮 turn 生效；活动 run 的 journal 已冻结 team，不被配置变更打断。`cancelOrchestrationRun` 只按 `runId` 取消指定 run，不停止主会话 turn 或其他后台任务。只读状态走 `v4/conversation/orchestrationState`，`config` 来自 runtime，`runs` 由 `OrchestrationRunStore` 投影。
- **动态工作流（dwf）**：`CreateWorkflow`/`AmendWorkflow`/`Resume`/`Save`/`Eval` 等工具由 `dynamicWorkflowEnabled` 灰度门决定是否注册；`resumeWorkflowRun`、`startSavedWorkflow`、`amendWorkflowRunSettings`、`cancelBackgroundWork` 是 GUI 直接触发的 V4 命令。run 的实时状态通过会话投影的 `workflowRuns` 键下发，高频变化允许 `workflowRun.updated` / `workflowRun.removed` 键级增量。

ND15 已交付原生命令信封/ACK/待对账账本与发送链路，但原生端目前：

- 没有 `setOrchestration`、`cancelOrchestrationRun`、`cancelBackgroundWork`、`resumeWorkflowRun`、`startSavedWorkflow`、`amendWorkflowRunSettings` 任何一个命令；
- `createSession.config` 不透传 `orchestration`，命令也不透传 `dynamicWorkflowEnabled`，因此原生创建的会话无法启用编排或注册 dwf 工具；
- `sendText` 不透传 `orchestrationInput`，活动 run 期间的输入语义无法与 Core 对齐；
- 会话投影不解析 `workflowRuns`，也没有 `orchestrationState` 读接口。

ND29 的目标是让原生提交端与 Core 使用同一套执行事实：命令形状、拒绝词表、能力缺席、取消/恢复/修订语义都原样透传，不建立第二个执行 owner，不把 UI 任务列表变成可执行 DAG。

## 2. 实现边界与唯一所有者

| 状态/行为 | 唯一所有者 |
| --- | --- |
| 编排配置、run/step 生命周期、journal、团队冻结、并发与依赖调度、取消/修订/恢复 | CLI/Core `AgentRuntime` + `OrchestrationRunStore` |
| dwf 脚本校验、工具面注册、capability/realm、子代理执行、run journal 与产物 | CLI/Core + `dynamic-workflow` 运行时 |
| V4 命令信封、ACK、命令查询、待对账账本 | 既有 `app.SessionCommandController`（ND15） |
| 编排/工作流命令 payload 校验、ACK 结论映射、能力缺席分类 | `internal/contracts` + `app.SessionCommandController`（本项新增） |
| `workflowRuns` 只读投影、`orchestrationState` 查询 | `internal/contracts` 解析 + `ConversationProjection` 持有 |
| run/step/actor 的渲染、面板、问题回答 | ND30（本项只提供数据与命令面，不新增专用 UI 入口） |

依赖方向：`ui/workbench → app.SessionCommandController → ports.CommandGateway / ConversationQueryGateway → transport → Host → CLI/runtime`。原生端不解析脚本、不执行工作流、不生成 run 状态。

## 3. 命令面

所有命令都经既有 V4 信封提交，不携 `baseRevision`（`workflowRuns` 面免 revision，与 `cancelBackgroundWork` 同类）。

| 命令 | payload | ACK 语义 |
| --- | --- | --- |
| `setOrchestration` | `enabled`、可选 `team`、可选 `maxConcurrency` | accepted；开启时 team 必须非空；活动 run 不受影响 |
| `cancelOrchestrationRun` | `runId` | accepted 或能力缺席；只取消指定 run |
| `cancelBackgroundWork` | `workId` | 业务拒绝以 `fault.command.backgroundWorkCancelRejected.<reason>` 回 ACK |
| `resumeWorkflowRun` | `workId`、可选 `name` | 业务拒绝以 `fault.command.workflowRunResumeRejected.<reason>` 回 ACK；不接受 errored/user-cancelled 的任意重启 |
| `startSavedWorkflow` | `name`、可选 `scope`、可选 `args` | 成功返回 `runId` + `toolCallId`；拒绝前缀 `savedWorkflowStartRejected` |
| `amendWorkflowRunSettings` | `workId`、三态 `subagentModel`/`maxConcurrency` | 成功返回新 `runId`/`toolCallId` 与可选 `supersededRunId`；拒绝前缀 `workflowRunSettingsRejected` |

另外两条既有命令补充字段：

- `createSession.config.orchestration`：`{ enabled, team?, maxConcurrency? }`，在 `firstInput` 之前应用，否则首轮工具表仍是经典模式；开启时 team 必须非空。
- `createSession.dynamicWorkflowEnabled`：仅当为 `true` 时透传，决定 dwf 工具是否注册。
- `sendText.orchestrationInput`：`guide | queue | interrupt`；没有活动 run 时被 Core 忽略。原生端按核心同一策略裁决：有活动 run 且请求 `startNow` → `interrupt`，其余活动 run 输入 → `queue`，无活动 run → 省略。

### 3.1 拒绝词表

原生端只透传并分类，不按错误文本判断，也不自动重试：

| 前缀 | 来源 |
| --- | --- |
| `fault.command.capabilityUnsupported` | 旧 runtime/端口缺席；UI fail-closed |
| `fault.command.workflowRunResumeRejected.` | not_found / not_resumable / superseded / already_running / script_missing / script_mismatch / compile_failed |
| `fault.command.savedWorkflowStartRejected.` | invalid_name / not_found / invalid_args / compile_failed / session_busy / start_failed |
| `fault.command.workflowRunSettingsRejected.` | not_found / not_configurable / unchanged / script_missing / model_unavailable / compile_failed / missing_boundaries / start_failed |
| `fault.command.backgroundWorkCancelRejected.` | not_found / not_running / cancel_not_supported |

`compile_failed` 等诊断文本只随 `ack.message` 展示，不进入流程判断。

## 4. 投影与查询

### 4.1 `workflowRuns`（会话快照/增量）

- 冷快照包含 `workflowRuns` 时严格解析为有界模型：最多 8 条 run，run 内 actors/nodes 各 1024、reports 64、pendingQuestions 32、artifacts 32、phases 32；字符串上界与 `WORKFLOW_RUNS_LIMITS` 同值。
- `state.updated.patch.workflowRuns` 是整键替换；未知的 `workflowRun.updated`/`workflowRun.removed` 不改动其他状态键。
- run 级增量的施加顺序固定为 **header → removed → upsert**；`revision` 取增量携带的绝对值；重复的 actor/node 按 `(siteId, ordinal)` 整条替换；`cleared` 的 header 键变成缺席。
- 解析失败按协议处理：已知键的非法载荷拒绝该帧，不静默丢弃半份 run；旧 CLI 不携带该键时保持 `nil`，不伪造空 run。
- 投影只读；取消/恢复/修订一律回到命令面，不直接改本地 run 列表。

### 4.2 `orchestrationState`

- 新增 `ConversationQueryGateway.OrchestrationState` → `conversationOrchestrationStateV4`，参数 `{ sessionId, limit? }`，limit 1..16。
- 结果为 `{ config, runs }`；config 含 `enabled/team/maxConcurrency`，runs 最多 8 条，按活动 run 在前、其余 `updatedAt` 倒序。
- 旧 runtime 没有该方法时错误按能力缺席处理；原生控制器缓存最近一次成功结果，查询失败清缓存并保留 `ErrOrchestrationStateUnavailable`，不把旧值当权威。

## 5. 时序

```mermaid
sequenceDiagram
  participant U as UI (ND30)
  participant C as SessionCommandController
  participant H as Host / CLI
  participant R as Runtime
  U->>C: setOrchestration(enabled,team,maxConcurrency)
  C->>H: V4 setOrchestration（无 baseRevision）
  H->>R: app.setOrchestration（唯一入口）
  R-->>H: 新 config（下一 turn 生效）
  H-->>C: accepted
  U->>C: sendText(..., orchestrationInput=queue)
  C->>H: V4 sendText
  H->>R: CommandInbox admission + decideOrchestrationInput
  R-->>C: conversation 帧（workflowRuns / orchestration runs）
  U->>C: cancelOrchestrationRun(runId)
  C->>H: V4 cancelOrchestrationRun
  H->>R: service.cancel(runId)
  R-->>C: run 终态经 journal/投影收口
```

## 6. 验收场景与测试

| 场景 | 动作 | 断言 |
| --- | --- | --- |
| 配置生效 | 创建会话时带 `orchestration`，再 `setOrchestration` | 首轮前应用；开启缺 team 在本地拒绝；活动 run 不被取消 |
| 活动 run 输入 | 有活动 run 时普通发送 / `startNow` | 分别映射 `queue` / `interrupt`；无活动 run 省略 |
| 取消 | `cancelOrchestrationRun` 指定 runId | 只取消目标 run；未知 run 不改本地投影 |
| 恢复 | `resumeWorkflowRun` 对未知/不可恢复 run | 拒绝 reasonCode 原样保留，不自动重试、不产生新 run |
| 保存启动 | `startSavedWorkflow` 非法名/缺脚本 | 拒绝前缀正确；成功 result 带 runId/toolCallId |
| 修订 | `amendWorkflowRunSettings` 三态与拒绝 | `null` 回到默认、值生效、省略不变；拒绝时旧 run 照旧 |
| 能力缺席 | 旧 runtime 无对应方法 | `capabilityUnsupported` 分类，UI 可 fail-closed 隐藏入口 |
| 投影 | 快照 + state.updated + run 级增量 | header→removed→upsert 顺序、cleared、revision、上限与解析失败行为正确 |
| 跨 scope | 不同 workspace identity / session | 命令与投影不串线 |

测试分层：

- 纯合同：payload 校验、拒绝码分类、`workflowRuns` 快照/增量归约、`orchestrationState` 严格解析。
- app：假 gateway 断言命令类型/信封/payload 与 ACK 映射；能力缺席与拒绝码不误判为成功。
- 集成（`-tags=integration`）：真实 Host 创建会话（带 `orchestration` 与 `dynamicWorkflowEnabled`）、`conversationOrchestrationStateV4`、`setOrchestration` 接受、未知 run 的取消/恢复拒绝；不触发真实模型。

## 7. 已知边界

- ND29 不新增编排/工作流专用 UI；run 卡、详情、Actor、Workspace、产物与问题回答属 ND30。
- 不在 MyGo 每帧执行脚本，不把 UI 任务列表变成可执行 DAG；子代理仍由原 runtime 执行。
- `workflowRuns` 只做有界展示投影；journal 事件、产物字节与节点结果查询属 ND30。
- 多窗口、远端 workspace、手机远控与 macOS/Linux 验证分别随 ND10/ND45/ND49。
- 本机没有可用模型供应商时，真实 Host 集成测试无法创建会话；测试只验证新版 Host 已注册 `conversationOrchestrationStateV4` 后跳过。命令语义由 app 假 gateway 测试覆盖，真实模型/工作流执行验证随环境具备凭据时补跑。

## 8. 验证记录（2026-12-03）

已交付代码：

- 合同：`contracts/session_orchestration.go`、`contracts/orchestration_state.go`、`contracts/workflow_runs*.go`、`contracts/conversation_projection_wire.go`；命令类型、payload 校验、三态 `amendWorkflowRunSettings`、拒绝词表分类、`workflowRuns` 快照/增量归并与深拷贝。
- 适配：`app/session_orchestration.go`（六条命令 + 状态查询缓存/能力缺席）、`ports.ConversationQueryGateway.OrchestrationState`、`transport.CommandClient.OrchestrationState`；`createSession` 透传 `orchestration`/`dynamicWorkflowEnabled`，`sendText` 透传 `orchestrationInput`。
- UI 接线：composer 在活动编排 run 存在时按 Core 同款策略映射 `queue`/`interrupt`，无活动 run 时省略。

实际执行：

- `bash scripts/native/go-native.sh build ./...`、`vet ./...`、`test ./...` 全绿（含新增 contracts/app/transport 单元测试；workbench 既有 rowsRange/rewind 测试回归）。
- `bash scripts/native/fmt-check.sh`：`gofmt: OK`。
- `pnpm typecheck`：通过。
- `pnpm lint`：0 errors / 69 pre-existing warnings。
- `pnpm architecture:check --changed`：0 violations。
- `go test -tags=integration -run TestOrchestrationExecutionContractRealHost`：真实 Host 启动、握手与 Host 方法注册通过；本机无可用模型供应商，创建会话前跳过命令断言并记录原因。

未完成（环境受限）：

- 真实会话上的 `setOrchestration`/`cancelOrchestrationRun`/`resumeWorkflowRun`/`amendWorkflowRunSettings` 端到端结果、真实模型触发的 dwf run 投影尚未在本机跑通。
