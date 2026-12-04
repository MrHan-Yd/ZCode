# ND30 工作流目录、详情、Actor、Workspace 与产物

**状态：已完成（2026-12-03，工作流 UI 竖切；真实模型触发的 run 受本机无模型限制）。** 对应 [任务书](../reconstruction-tasks.md) ND30，依赖 ND10、ND17、ND21、ND24、ND29。全部实现留在 `native/mygo`；run/node/journal/artifact 的权威事实仍在 CLI 与 `dynamic-workflow` 运行时，原生端只做只读查询、视图模型与命令提交。

## 1. 目标与边界

ND29 已交付 `workflowRuns` 实时投影、`orchestrationState` 查询与六条命令，但没有工作流 UI，也没有读取 journal 的查询面。ND30 补齐：

- 会话内 run 卡（启动轮 / 设置轮 / 工具行关联）；
- 工作流目录、run 详情、Actor 子会话、Workspace transcript、产物五个侧栏标签；
- 因果图/阶段/节点/日志的视图模型与真实状态、pending 问题、取消/恢复/配置修订、来源 provenance；
- 用户面产物与脚本返回值的区分，内容字节、版本、看板分页与文件打开/Reveal/复制。

不做：解析或执行 workflow 脚本、在 MyGo 每帧运行 DAG、把 `workflowRuns` 投影扩展成执行事实、自动回答 pending 问题、自动重试拒绝命令。

### 1.1 唯一所有者

| 状态/行为 | 唯一所有者 |
| --- | --- |
| run/node 生命周期、journal 事件、artifact 版本与字节、workspace 节点正文 | CLI + `dynamic-workflow` + journal store |
| `workflowRuns` 实时投影 | ND29 `ConversationProjection`（按会话快照/增量归并） |
| journal 查询（events/runs/artifacts/data/read/workspace/nodeResult） | `ports.WorkflowQueryGateway` → `transport.WorkflowClient` |
| 取消/恢复/配置修订/启动已保存工作流 | ND29 `app.SessionCommandController`（本项只调用） |
| 阶段/车道/节点/actor 视图模型、artifact preset 投影、provenance 解析 | `internal/contracts` 纯函数 |
| 标签打开/版本选择/展开态/本地分页游标 | `internal/ui/workbench` 视图状态 + `app.WorkflowController` 查询缓存 |

依赖方向：`ui/workbench → app.WorkflowController → ports.WorkflowQueryGateway → transport → Host → CLI`。`ui/workbench → app.SessionCommandController → ports.CommandGateway` 只用于命令。UI 不直接调用 transport，也不解析 journal wire JSON。

## 2. 查询面

新增 7 条只读查询，均为无状态、超时重发安全，不带 `baseRevision`/`atSeq`：

| 方法 | 参数 | 返回 |
| --- | --- | --- |
| `conversationWorkflowRunEventsV4` | `sessionId`、`runId`、可选 `afterSequence`、`limit` 1..500 | `{ events[{sequence,type,payload,truncated?}], hasMore }` |
| `conversationWorkflowRunsV4` | `sessionId`、可选 `limit` 1..64 | `{ runs[{runId,toolCallId?,label?,updatedAt?,status,stopReason?,resumedFrom?,supersededBy?,failureCode?,failureMessage?,resumable}] }` |
| `conversationWorkflowRunArtifactsV4` | `sessionId`、`runId` | `{ artifacts[WorkflowRunArtifact] }` |
| `conversationWorkflowRunArtifactDataV4` | `sessionId`、`runId`、`artifactId`、可选 `afterSequence`、`limit` 1..500（缺省 200） | `{ items[{sequence,siteId,ordinal,item}], hasMore }` |
| `conversationWorkflowRunArtifactReadV4` | `sessionId`、`runId`、`artifactId`、`version` 1..16、`offset`、`limit` ≤ 512KiB | `{ dataBase64, mediaType, totalBytes, nextOffset }` |
| `conversationWorkflowRunWorkspaceV4` | `sessionId`、`runId` | `{ nodes[WorkflowRunWorkspaceNode], truncated? }` |
| `conversationWorkflowRunNodeResultV4` | `sessionId`、`runId`、`siteId`、`ordinal`、可选 `maxBytes` ≤ 32KiB | `{ status, result?, error?, truncated, totalBytes }` |

旧 runtime 缺方法时统一分类为 `ErrWorkflowUnavailable`，UI fail-closed 显示“该能力不可用”，不伪造空结果。

### 2.1 严格解析与边界

- 所有未知枚举值、越界字段、缺失 `runId`/`artifactId`/`sessionId` 拒绝整条结果；`payload`/`item`/`spec`/`result` 保持原始 JSON，由视图模型按需解释。
- 上限与线上常量一致：artifacts 32、versions 16、items/page 500、事件 500、workspace 2000、node result 32KiB、artifact read 512KiB。
- `workflowRunArtifacts` 返回全量元数据；`workflowRuns[].artifacts` 只是高频摘要，不含 `versions/spec/sourcePath`。
- 字节读取按 chunk 循环，最多 96 块（48MiB）后停止并标记截断；不把单文件无界读入内存。

## 3. 视图模型（contracts 纯函数）

### 3.1 run 卡与 provenance

- 会话 `turnHeader` / `userInput` 行解析 `workflowLaunch`：`runId`、`toolCallId`、`name?`、`scope?`、`path?`、`args?`、`description?`、`display.causalityGraph?`、`amend?`。
- 工具行 `display.kind == "create_workflow"` 时解析有界因果图；解析失败只丢图，不拒行。
- 关联键是 `toolCallId`（不是工具名或文本）。run 卡优先取实时投影中 `WorkflowRunState.ToolCallID` 匹配的 run；投影淘汰后回落到 journal `workflowRuns` 摘要。
- 设置轮 `amend.predecessorRunId` 缺席表示就地并发调整，不为同一 run 再画一张卡。

### 3.2 阶段/节点时间线

`BuildWorkflowTimeline(run, graph)`：

- 站点顺序：因果图 `phases` 优先；否则 `run.phaseNames`；run 中出现但未声明的阶段追加在后。
- 站点状态：owned node 有 `failed` → failed；有 `executing/repairing/nudged`，或 run 活动且是 currentPhase → running；已进入且全部 settled → done；其余 pending。
- 站点内容：出生阶段匹配的 actors 与 `kind=world-read` 节点。actor 状态以投影为准（ND29 已含派生 status）。graph 的 lane 名仅用于展示名与排序，不创建执行事实。
- 计数：`settled/total` 必须含 `usage.nodesUnlisted`/`nodesUnlistedSettled`；`truncated` 且展示数少于总数时显示“仅显示 N/M 步”。
- pending 问题按 `actorSiteId@actorOrdinal` 挂到对应 actor；无匹配时作为 orphan 问题块，不丢弃。
- 已淘汰/冷开时没有实时 run：详情显示“实时状态已淘汰，以下来自 journal”，不伪造阶段完成度。

### 3.3 产物

- 身份是 `artifactId`；版本不是标签身份。再次打开同一 artifact 回到最新版，除非显式指定 `version`。
- 合并：实时摘要顺序优先，journal-only 追加；`primary` 前置；`versions`、`spec`、`sourcePath` 只能来自 journal 全量元数据。
- 预置看板 `chart/table/metrics/board` 由 spec + 打标签 report 条目纯函数投影：
  - chart：字段路径取数，x 缺失跳过，series 上限 6，点数上限 2000；
  - table：keyed upsert，缺 key 回落到 `siteId@ordinal`，最多 200 行；
  - metrics：每个字段取最后一条含该字段的条目；
  - board：keyed upsert，未知状态进末尾“其他”列且只在该列非空时出现。
- 内容产物：按 `contentType` 分派 markdown/text/image；PDF/Office/PPTX 只显示元数据卡并提供“在工作区显示/打开源文件”，不冒充已渲染。旧版本不提供浏览器打开。
- 复制仅限文本 MIME/JSON；Reveal 仅限本地 workspace 且存在 `sourcePath`。

## 4. 侧栏标签

| 标签 | 身份 | 行为 |
| --- | --- | --- |
| `workflow-run-directory` | `(workspaceKey, parentSessionId)` | 运行中/已结束分组；journal 摘要 + 实时投影合并；空/不可用/截断分开显示 |
| `workflow-run` | `(workspaceKey, parentSessionId, runId)` | 头部、lineage、用量、并发、结果、provenance、阶段 spine、问题、产物；停止/恢复/配置 |
| `workflow-actor-session` | `+ (siteId@ordinal)` | 有 `sessionId` 时只读 child 时间线；`notStarted`/`unknown` 分开显示 |
| `workflow-workspace` | `(workspaceKey, parentSessionId, runId)` | workspace 节点卡片、按需正文、复制、读文件定位；`focusPhaseId` 打开时滚动到该阶段 |
| `workflow-artifact` | `+ artifactId` | 版本步进、reload、字节分块、看板分页、复制/Reveal |

标签均按 `parentSessionId` 归属当前会话，关闭标签不停止 run。父对话 edit/retry 或 8-run 窗口淘汰后，已打开的详情标签不自动关闭；实时缺失时降级到 journal 并明确标注。

## 5. 时序

```mermaid
sequenceDiagram
  participant U as UI
  participant W as app.WorkflowController
  participant C as SessionCommandController
  participant H as Host/CLI
  participant R as Runtime
  U->>C: cancel/resume/amend
  C->>H: V4 command
  H->>R: 唯一执行入口
  R-->>H: journal 终态
  U->>W: 打开 run/目录/产物
  W->>H: workflowRun* 查询
  H-->>W: journal 投影
  H-->>U: conversation 帧 workflowRuns（实时）
  W-->>U: 只读快照（live 优先，journal 补全）
```

## 6. 验收场景与测试

| 场景 | 动作 | 断言 |
| --- | --- | --- |
| 冷开 | 无 `workflowRuns` 投影，仅 journal 摘要 | 详情/目录可打开，标注实时缺失，不伪造阶段 |
| 淘汰 | run 已不在 8 条窗口 | 已打开详情不关闭；目录用 `workflowRuns` 查询补全 |
| 父分支改变 | parent edit/retry | 标签仍按 parentSessionId 归属；不串其他会话 |
| 阶段与节点 | phases + actors + nodes + unlisted | 站点状态、计数含 unlisted、truncated 提示正确 |
| 问题 | pendingQuestions 有匹配/无匹配 | 匹配挂 actor，orphan 单独显示 |
| 取消/恢复/修订 | 命令拒绝/接收 | 拒绝码原样显示，不本地改 run；resume 仅用服务端 `resumable` |
| 产物版本 | 选择旧版本 | 字节读取带对应 version；标签身份不变 |
| 大正文 | 多页 artifact data / node result 截断 | 游标分页、上限、truncated 诚实 |
| 看板 | chart/table/metrics/board spec + items | 纯函数投影；未知状态进其他列；空态正确 |
| 能力缺席 | 旧 runtime | UI 显示不可用，不崩溃、不清空已有 projection |

测试分层：

- 纯合同：严格解析、上限、timeline、preset 投影、provenance。
- app：分页/字节循环、能力缺席、缓存代际、命令拒绝透传。
- transport：假 channel 断言方法名与参数。
- UI：headless 渲染 run 详情、目录、artifact 看板、workspace 卡片。

## 7. 已知边界

- 不在 UI 显示事件日志/脚本源码全文（与原版一致）；journal 事件查询仅用于恢复与诊断。
- 图表用 MyGo `ui/chart` 绘制，不引入 Web 渲染器；复杂图形（Mermaid 等）不在本项。
- PDF/Office/PPTX 产物的内嵌渲染随文件预览链路，不在 artifact 标签内重复实现。
- 多窗口、远端 workspace、手机远控、macOS/Linux 与真实模型 run 验证分别随 ND10/ND45/ND49 和凭据环境。

## 8. 验证记录（2026-12-03）

已交付代码：

- 合同：`contracts/workflow_query_params.go`、`workflow_query_results.go`、`workflow_artifact_types.go`、`workflow_presets*.go`、`workflow_timeline.go`、`workflow_launch.go`、`workflow_graph.go`；会话行新增 `workflowLaunch` 与 `create_workflow` 因果图解析。
- 适配：`ports.WorkflowQueryGateway`、`transport.WorkflowClient` 七条查询；`app.WorkflowController`（目录/产物元数据/看板分页/字节分块/Workspace/节点正文，能力缺席分类）。
- UI：`ui/workbench/workflow_*`——会话 run 卡、目录、详情、Actor、Workspace、产物与四种看板、因果图车道/交接与阶段节点明细；Header「工作流」入口；侧栏标签新增 run/actor/artifact 身份字段。
- 命令复用：取消/恢复/配置修订走 ND29 `SessionCommandController`，不新增执行 owner。

实际执行：

- `bash scripts/native/go-native.sh build ./...`、`vet ./...`、`test ./...` 全绿（含新增合同、app、transport、headless UI 测试）。
- `bash scripts/native/fmt-check.sh`：`gofmt: OK`。
- `pnpm architecture:check --changed`：0 violations。
- `pnpm typecheck`：通过。
- `pnpm lint`：0 errors / 69 pre-existing warnings。
- 集成测试：`go test -tags=integration ./internal/app/` 编译通过；真实 Host 查询方法注册由 `TestWorkflowJournalQueryContractRealHost` 覆盖（需设置 `ZCODE_NATIVE_HOST_*`）。

未完成（环境受限）：

- 真实模型触发的 run、阶段推进、pending 问题回答与产物发布尚未在本机跑通；需具备模型供应商凭据后补跑。
- 图表为原生折线/柱状绘制，不包含 Web 版的完整图例交互；PDF/Office/PPTX 产物在标签内只显示元数据卡，渲染沿用文件预览链路。
- 多窗口、远端 workspace、手机远控、macOS/Linux 未验证。
