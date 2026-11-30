# ND00：协议命令与传输账本

## 范围、基线与证据口径

本账本审计当前检出的 V4 命令注册、实际 handler、权威 owner、ACK/查询语义、持久化与传输边界。它不重复导航、设置、内容或辅助账本的内部审计。基线与状态定义见 [ND00 README](README.md)、[重构任务书](../reconstruction-tasks.md) 与 [根工作规则](../../../AGENTS.md)。核对分支为 `native/mygo`，起点 `38014a7a737005f14773879741a3bec84c8ded2f`；原版基线为 `f78689fd243dc02be37e38d6b34afa2137bdb4ac`。

- 注册来源：[command.ts](../../../packages/shared/src/zcode-protocol-v4/command.ts) 的 `commandPayloadSchemas`，**37 个键**。这不是 legacy `session/*`、RPC service method、浏览器方法或动态工作流工具名的并集。
- 执行来源：[handlers/index.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/index.ts) 的 `NATIVE_HANDLERS` 展开 11 个组文件，37 个键均有同名 handler。`V4CommandExecutor.supports/execute` 位于 [executor.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/executor.ts)。这里的“native handler”是 TypeScript 原生命令执行器，**不是已实现的 MyGo/Go**。
- 真实宿主接线：[v4-bridge.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol/v4-bridge.ts) 构造 `coreHost` 并把 `executeCommand` 指向 `nativeExecutor`；[v4-gateway.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/v4-gateway.ts) 的 `handleCommand` 是命令信封入口；[command-inbox.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/command-inbox.ts) 是唯一外部 accepted admission owner。仅凭 schema、handler import 或测试文件存在都不算接线证据。
- 传输来源：[transport.ts](../../../packages/shared/src/zcode-protocol-v4/transport.ts) 的 `V4_METHODS` 与 `V4_NOTIFICATIONS`、[core.ts](../../../packages/shared/src/zcode-protocol-v4/core.ts) 的 `V4_WIRE_PROTOCOL_VERSION = 3`、[snapshot.ts](../../../packages/shared/src/zcode-protocol-v4/snapshot.ts) 的 `protocolVersion: z.literal(1)`。订阅、query、ACK 激活、附件事务与 read/range 单独见 [命令传输账本](commands-transport.md)；它们不增加命令 key 数量。
- 本域 37 个 handler 的完整协议/原生场景未执行；本轮已运行部分 Core admission、row-target、防护/字节上界及合成 ACK 的逻辑断言，范围见 [validation.md](validation.md)。未启动窗口、应用或真实网络。所有 `SC-CMD-*` 场景继续 `planned`，源码接线为 `source-reviewed`，不能由局部测试推导全命令通过。

## 1. 注册全集与计数

### 1.1 37 个 key 的完整映射

`R` = 必带 `baseRevision`；`E` = row command，必带并校验 `baseLogEpoch`；`—` = 不在 revision CAS 集合。主 ND 是产品实施责任；同组共享语义见第 4 节，正文另列其他相关 ND。

|   # | key                               | 组              | CAS | 主 ND | scenario  |
| --: | --------------------------------- | --------------- | --- | ----- | --------- |
|   1 | `createSession`                   | G-CREATE        | —   | ND15  | SC-CMD-01 |
|   2 | `sendText`                        | G-INPUT         | —   | ND15  | SC-CMD-02 |
|   3 | `createSelectionSideSession`      | G-CREATE        | —   | ND19  | SC-CMD-03 |
|   4 | `sendGoalCommand`                 | G-GOAL          | —   | ND20  | SC-CMD-04 |
|   5 | `stop`                            | G-STOP          | —   | ND15  | SC-CMD-05 |
|   6 | `compact`                         | G-COMPACT       | —   | ND15  | SC-CMD-06 |
|   7 | `forkAssistant`                   | G-ROW           | R+E | ND18  | SC-CMD-07 |
|   8 | `applyFileRewind`                 | G-ROW           | R+E | ND18  | SC-CMD-08 |
|   9 | `editUserQuery`                   | G-ROW           | R+E | ND18  | SC-CMD-09 |
|  10 | `retryTurn`                       | G-ROW           | R+E | ND18  | SC-CMD-10 |
|  11 | `setAssistantFeedback`            | G-ROW           | R+E | ND19  | SC-CMD-11 |
|  12 | `sendQueuedNow`                   | G-QUEUE         | R   | ND15  | SC-CMD-12 |
|  13 | `editQueueItem`                   | G-QUEUE         | R   | ND15  | SC-CMD-13 |
|  14 | `reorderQueueItem`                | G-QUEUE         | R   | ND15  | SC-CMD-14 |
|  15 | `deleteQueueItem`                 | G-QUEUE         | R   | ND15  | SC-CMD-15 |
|  16 | `setAutoDrain`                    | G-QUEUE         | R   | ND15  | SC-CMD-16 |
|  17 | `resolveInteraction`              | G-INTERACTION   | —   | ND16  | SC-CMD-17 |
|  18 | `respondWorkspaceHookReview`      | G-HOOK          | —   | ND36  | SC-CMD-18 |
|  19 | `toggleWorkspaceHookReviewItem`   | G-HOOK          | —   | ND36  | SC-CMD-19 |
|  20 | `revokeWorkspaceHookTrust`        | G-HOOK          | —   | ND36  | SC-CMD-20 |
|  21 | `requestWorkspaceHookReview`      | G-HOOK          | —   | ND36  | SC-CMD-21 |
|  22 | `snoozeInteractionAutoResolution` | G-INTERACTION   | —   | ND16  | SC-CMD-22 |
|  23 | `switchModelConfig`               | G-CONFIG        | R   | ND20  | SC-CMD-23 |
|  24 | `switchCollaborationMode`         | G-CONFIG        | R   | ND20  | SC-CMD-24 |
|  25 | `setFollowupMode`                 | G-QUEUE         | R   | ND15  | SC-CMD-25 |
|  26 | `setOrchestration`                | G-ORCHESTRATION | —   | ND29  | SC-CMD-26 |
|  27 | `cancelOrchestrationRun`          | G-ORCHESTRATION | —   | ND29  | SC-CMD-27 |
|  28 | `pauseGoal`                       | G-GOAL          | R   | ND20  | SC-CMD-28 |
|  29 | `resumeGoal`                      | G-GOAL          | R   | ND20  | SC-CMD-29 |
|  30 | `cancelBackgroundWork`            | G-WORKFLOW      | —   | ND29  | SC-CMD-30 |
|  31 | `resumeWorkflowRun`               | G-WORKFLOW      | —   | ND29  | SC-CMD-31 |
|  32 | `startSavedWorkflow`              | G-WORKFLOW      | —   | ND29  | SC-CMD-32 |
|  33 | `amendWorkflowRunSettings`        | G-WORKFLOW      | —   | ND30  | SC-CMD-33 |
|  34 | `renameSession`                   | G-LIFECYCLE     | —   | ND09  | SC-CMD-34 |
|  35 | `deleteSession`                   | G-LIFECYCLE     | —   | ND09  | SC-CMD-35 |
|  36 | `purgeSession`                    | G-LIFECYCLE     | —   | ND38  | SC-CMD-36 |
|  37 | `discardSharedContext`            | G-LIFECYCLE     | —   | ND19  | SC-CMD-37 |

### 1.2 CAS 集合的精确成员

- `COMMANDS_REQUIRING_BASE_REVISION`（15）：`applyFileRewind`、`forkAssistant`、`editUserQuery`、`retryTurn`、`setAssistantFeedback`、`sendQueuedNow`、`editQueueItem`、`reorderQueueItem`、`deleteQueueItem`、`setAutoDrain`、`switchModelConfig`、`switchCollaborationMode`、`setFollowupMode`、`pauseGoal`、`resumeGoal`。
- `ROW_TARGETING_COMMANDS`（5）：`applyFileRewind`、`forkAssistant`、`editUserQuery`、`retryTurn`、`setAssistantFeedback`。这 5 个同时要求 `baseLogEpoch`；其余 10 个只比较 revision。
- 另外 22 个命令不走 revision/epoch CAS，但仍受 input、run、interaction、digest、generation、capability、lease 等 guard。不得把“没有 CAS”表述为“没有并发保护”。

### 1.3 不在 commandPayloadSchemas 的同域面

下列能力真实存在，但**不是** V4 命令 key，不能为了“全集”把它们塞进 37 个 handler 或另造 accepted 队列：

- automations/off-peak：没有独立的 V4 command。调度/tool CRUD（CronCreate/CronUpdate/CronDelete/OffPeakCreate 等）由 agent 工具执行；V4 只通过 `sendText.automationId`、`sendText.offPeakTaskId`、`sendText.offPeakRunType`、`sendText.toolDisallowlist` 与 `createSession.offPeakToolEnabled`/`dynamicWorkflowEnabled` 把 turn 归因和工具面门禁送入 runtime。scheduler 的 claim/dispatch/settle 归 ND40/ND46，不新建第二业务队列。
- 动态工作流：CreateWorkflow/AmendWorkflow/Resume/Save/Eval 是 agent 工具；V4 命令只负责 run 控制（`startSavedWorkflow`、`resumeWorkflowRun`、`cancelBackgroundWork`、`amendWorkflowRunSettings`、`cancelOrchestrationRun`）。
- browser-use 方法、controller/task-index 方法、usage/rows/plans/workflow-events 查询、附件事务与订阅是独立协议面（ND05/ND28/ND45 与 [命令传输账本](commands-transport.md)），不增加命令 key。
- legacy `session/*`、RPC service method、HTTP server 路由和手机 Web 端口不是 V4 命令的别名；迁移时必须逐项确认语义，不能按名字映射。

## 2. 唯一 owner、admission 与事件顺序

```text
Desktop / mobile 用户入口
  │  草稿、焦点、pending optimistic overlay（客户端所有，非 accepted 队列）
  ▼
冻结 workspace identity / sessionId / commandId / clientId / payload 意图
  ▼
窗口级 Host attachment：可信 scope、connectionId、clientMode、owner/lease、跨 Host 路由
  │  Main / relay 只做鉴权、配对、心跳、转发与 attachment 调度
  ▼
CLI V4 gateway.handleCommand
  ▼
CommandInbox：同 key gate → per-session FIFO admission gate → CAS/row target 裁决
  │  admitted 时分配 admissionSeq / admittedAt / queueItemId
  ▼
durable input ledger（session_input）+ live input pin（inFlight/liveInputs）
  ▼
V4CommandExecutor → handler → ZCodeApp / Core runtime / Host 端口（唯一业务 owner）
  ▼
ACK accepted / failed / noop / stale / rejected + 可选 result
  ▼
sourceCommandId 关联的权威 transcript / timeline / child / discarded 事实
  ▼
publisher snapshot/delta → 客户端只读 projection 对账
```

- **唯一外部 accepted owner**：`CommandInbox.handle` 是外部命令的 admission 与幂等边界。`CommandInbox.query` 与 `handleCommand` 共用 key gate；`inFlight` 与 `liveInputs` 永不进入 512/session LRU，只有 settled ACK 进入 LRU。
- **内部 auto-drain 例外**：`v4-bridge.ts` 的 `autoDrainV4QueueIfReady` 直接调用 `nativeExecutor.execute`，使用合成 `commandId=auto-<kind>-...` 和 `{autoDrainPromotion:true}`，不经过 `CommandInbox`。它不是第二条 accepted 队列：输入在首次 admission 时已进入 ledger，提升保留原 `QueueItem.sourceCommandId`；该路径只消费已有队首。
- **Main/relay 只路由**：`packages/services/src/zcode-agent/zcodeAgentService.ts` 把命令请求发到 CLI 的 `V4_METHODS.command`；relay/Main 不保存 accepted queue、snapshot、任务队列或第二业务状态。手机 remote 复用桌面 Host 已有 attachment 与同一 CommandInbox。
- **identity**：隔离 key 为 `workspaceIdentity?.trim() || workspacePath`；文件操作、cwd、Git 与展示使用 `workspacePath`。远端链路贯穿 `workspaceIdentity` 与 `remoteSessionId`；不得只按路径匹配。`sendText` 的 Bot 来源与 automation/off-peak 归因由可信 Host 注入，客户端 schema 合法不等于来源可信。
- **编码分层**：V4 的 RPC 读写复用 JSON-RPC 载体（stdio NDJSON / socket），方法名带 `v4/` 前缀；物理 wire 版本是 **3**，projection snapshot 版本独立为 **1**。RPC socket 的内部二进制编码（[packages/rpc/src/protocol.ts](../../../packages/rpc/src/protocol.ts)）是另一套协议，不能与 V4 JSON 帧或 snapshot 混用。
- **两种恢复语义**：`desktop-continuous` 与 `web-remote-replayable` 由可信宿主从 `clientHello`/attachment 注入，客户端不能自行降级。二者共享业务 owner 与 CommandInbox，但 delivery profile、行可见性过滤、flush 窗口与 stream path 不同；细节见 [命令传输账本](commands-transport.md)。

## 3. 信封、CAS、ACK 与 query 公共合同

### 3.1 信封与解析

`commandEnvelopeSchema` 包含 `commandId`、`clientId`、`sessionId: string | null`、可选 `baseRevision`、`baseLogEpoch`、`ttft`、`type`、`payload: unknown`、`issuedAt`。`parseCommandEnvelope` 先解析信封，再按 `type` 解析 payload；随后强制：

- `COMMANDS_REQUIRING_BASE_REVISION` 缺 `baseRevision` → 解析失败。
- `ROW_TARGETING_COMMANDS` 缺 `baseLogEpoch` → 解析失败。

因此通过 `CommandInbox.handle` 观察到的“缺 CAS 字段”ACK 是 **`rejected/proto.invalidPayload`**；`CommandInbox.decide` 中 `proto.missingBaseRevision` 分支对 schema 可解析信封不可达，属于防御性代码，不能当作既有可测路径。`CommandInbox.decide` 的实际顺序是：session 存在性 →（仅 row 命令）epoch → revision → `validateRowTarget` → 可选 `host.guard`（当前 gateway 未注入）→ allow。

`commandId` 由客户端生成（UI 为 uuid v7），重试必须复用同一值；`clientId` 是持久稳定的提交端标识。`sessionId=null` 只属于 create/global 幂等桶，不是省略 session 关联的捷径。`issuedAt` 只用于遥测，不参与排序。

### 3.2 当前 gateway 实际接入的 guard 面

[v4-gateway.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/v4-gateway.ts) 构造 `CommandInbox` 时只注入 `getRevision`、`getLogEpoch`、`validateRowTarget` 与四个持久化 lookup，**没有注入 `guard`**。因此：

- `rejected` 只来自 parse 失败、`proto.sessionNotFound`、`validateRowTarget` 的 reject。
- `stale` 只来自 epoch 不匹配、revision 不匹配、row target 解析为 stale（`proto.staleTarget` 或 resolver reason）。
- 业务拒绝（held、compact lock、plan/goal 冲突、provider 不在 registry、workflow 拒绝等）发生在 handler 执行阶段，由 gateway 映射为 **`failed`**，不是 `rejected`。
- `noop` 只由 `V4CommandNoopError` 产生；`duplicate` 只由 `retryAck` 产生；`failed` 是终态，不会被 duplicate 覆盖。

### 3.3 ACK 状态与作者

`commandAckSchema.status` 值域：`accepted | rejected | stale | duplicate | noop | failed`；`revisionAtDecision` 是 admission 决策时 revision，不是执行终点 revision。

| 状态        | 真实产生点                                                   | 说明                                                                         |
| ----------- | ------------------------------------------------------------ | ---------------------------------------------------------------------------- |
| `accepted`  | gateway `settleOnce({status:"accepted", result?})`           | 只表示 handler 快返回成功；不表示模型执行完成、文件已变更或 run 已结束       |
| `rejected`  | inbox parse/sessionNotFound/validateRowTarget                | 未执行 handler                                                               |
| `stale`     | inbox epoch/revision/row resolver                            | 未执行 handler；不缓存可修正的 stale 决策                                    |
| `noop`      | `V4CommandNoopError`                                         | 同值/晚到/目标已变化；会 `cancelDurableInput`                                |
| `duplicate` | `retryAck`                                                   | 复用 in-flight final、live ACK 或 settled 缓存；`failed` 保持 failed         |
| `failed`    | handler 抛错、`V4CommandNotImplementedError`、admission 异常 | `reasonCode` 优先取错误的 `reasonCode`，否则 `fault.command.executionFailed` |

`memoryEnabled` 由 gateway 从结果会话读取；`ttftExcluded:"capacity"` 只在本地 TTFT 容量拒绝时附加。`accepted` 不承诺跨 CLI 进程存活，最终以 `sourceCommandId` 的权威数据为准。

### 3.4 持久输入 admission 与取消账本

- gateway 对每个命令都调用 `host.admitCommandInput`；bridge 的包装只在 `isConversationInputAdmissionCommand`（`sendText`、`sendGoalCommand`、`compact`、`editUserQuery`、`retryTurn`）且 sessionId 非空时写入父会话 `session_input`。`createSelectionSideSession` 的 child firstInput 由 handler 直接调用 `host.admitInputCommand(envelope, childSessionId, …)`，因此写 child ledger；`forkAssistant`/`sendQueuedNow`/`resumeGoal` 的输入事实由 child/queue/target 端口管理。
- `subagent_child` 会话上的输入命令、`resumeGoal`、`sendQueuedNow`、`forkAssistant`、`createSelectionSideSession` → `guard.subagentReadOnly` failed。
- `selection_side_chat` 会话上禁止 `sendGoalCommand`、`pauseGoal`、`resumeGoal`、`editUserQuery`、`retryTurn`、`forkAssistant`、`discardSharedContext`、`purgeSession` → `guard.selectionSideChatRestrictedCommand` failed。
- admission 时 `admitInputCommand` 写 `session_input`，并 pin 到 `liveInputs`；handler 成功且输入进入 transcript 后由事件结算释放；失败/noop 时 gateway 调 `cancelCommandInput` 写 `cancelled` 并把 reserved 的共享上下文退回 pending。`cancelInputCommand` 失败只告警，不覆盖原 ACK。
- 重启时，`session_input` 中 `discarded`/`cancelled` 的事实转成持久 `discarded` source：`fault.command.inputDiscardedOnRestart` 或原 fault/guard reason；discarded 还携带 `inputDisposition` 的原始 delivery，不能由当前 UI phase 猜测。

### 3.5 commands/query 与 unknown

`commandsQueryParamsSchema` 最多 64 个 `{sessionId, commandId}`；`clock:true` 只允许全部 `sessionId=null`，是纯时钟探测，不查账本、不建索引。`CommandInbox.query` 与服务端 `queryCommands` 共用 key gate；持久化 fallback 顺序是 transcript → timeline → child → discarded，同一 session 首次查询惰性建索引。找不到返回 `"unknown"`，不是 rejected。

`v4-bridge.ts` 的 lookup：`createSession` 走 `lookupGlobalCreateSessionCommand`；其余 transcript/timeline/child/discarded 由 `persistentCommands` 精确命中 `sourceCommandId`。`compact` 的 timeline fact、`forkAssistant`/`createSelectionSideSession` 的 child fact、输入丢弃的 discarded fact 分别补足无 user message 的查重。

### 3.6 ACK result 不等于权威结果

- `createSession`/`createSelectionSideSession`/`forkAssistant` 的 result 给目标 sessionId；`startSavedWorkflow`/`amendWorkflowRunSettings` 给新 runId/toolCallId；`applyFileRewind` 给 applied/preview/response；`editUserQuery` 给 disposition/reasonCode/preview；`sendText` 给 inputAccepted。
- `commandResultSchema` 仍包含 `resolveInteraction` 的 `resolvedBy` 分支，但当前原生 handler 返回 `undefined`，gateway 不会生成该 result；该分支只保留旧 ACK 解码兼容，不能据此宣称 handler 返回 resolvedBy。
- `inputDisposition` 只在重启 discarded 的持久 fact 中出现，不是 handler 的普通 ACK result。
- `editUserQuery` 的 `fork` disposition 仅保留旧 ACK 解码兼容；新 handler 不创建 child。`applyFileRewind` 的 `applied=false` 可随 accepted 返回，必须读 result。

## 4. 组合同

组合同只描述共享语义；每个 key 的差异在第 5 节逐项列出。不同语义的命令不因同组而共享结论。

### 4.1 G-CREATE：创建与 child

- `createSession` 的 host 执行面是过渡钩子 `host.createSessionRecord`（[v4-bridge.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol/v4-bridge.ts) 的 `createSessionRecordForV4`）：一律 `persistence:"deferred"`，draft 不进 sqlite；首条输入由 `startPromptTurn` 提升为 immediate。`offPeakToolEnabled`、`dynamicWorkflowEnabled`、`mcpServers` 是 runtime 创建期配置，必须随 create 一次性进入 record。
- `createSelectionSideSession` 的 host 执行面是 `runtime.createSelectionSideConversation` 后 `registerCommittedForkBestEffort`；child 先注册，首条输入只写 child，父 queue/turn 不参与。
- 创建和首发是分阶段结果：create 成功不等于首发成功；首发失败会 `cancelInputCommand`，但已建 record 不会自动回滚成“未创建”。客户端不能用新 commandId 盲目再次 create。
- ACK result 可选携带 `input.delivery/inputId/messageId`；`messageId` 不是 accepted 必需项。
- owner：Host 会话注册表 + Core runtime。当前 record 创建仍在旧协议宿主内联实现，属于过渡面，不是原生已收编证据。

### 4.2 G-INPUT：普通输入与冻结意图

- 正文或附件至少一个（`hasPromptInput`）。附件 `AttachmentRef` 在 handler 内映射为 core `TurnAttachment`；URI ref 不内联大图，非图片文本 ≤64KiB，失效引用只保留展示元信息。
- 执行意图在 admission 时冻结：旧发送端缺 `modelSelection/mode/planEnabled` 时由 `resolveSubmittedExecutionState` 固定当前稀疏 selection；之后 queue/guide/drain 不重新读 UI 或可变的 session 展示值。
- 路由由 Core admission 唯一裁决：`requestedDelivery` 只是请求；`startPromptTurn` 调 `app.sendInput`，Core 返回 started/queued/rejected。ACK 的 `inputAccepted.delivery` 只区分 `queue` 与 `startNow`，不能凭 payload 的 `guide` 宣称 ACK 必带 guide。
- `held`（inputRouting.mode=choice）必须给 `heldQueueDisposition`，并按需校验 `expectedHeldQueueItemIds`（唯一、数量一致、每项仍存在）。失败 reason：`heldQueueDispositionRequired`、`guard.heldQueueConfirmationStale`。
- `startNow` 先取得 `send-now:<commandId>` foreground promotion lease，再处理 held、抢占旧 turn、等待 idle（25ms 轮询、5s 明确超时），最后 `requireIdle` 提交；失败释放 lease。超时是显式失败，不是用 timeout 掩盖同步。
- 持久化：`session_input` ledger 是权威 admitted 事实；queue 投影不持久化（CLI 进程死亡即丢，客户端对账后由用户决定重发）。
- 权限：`automationId`/`offPeakTaskId`/`botDeliveryTarget` 只能由可信 Host 来源注入；schema 只做互斥/依赖校验，不做来源授权。

### 4.3 G-STOP：精确停止

- `stop` 读取 `expectedForegroundExecutionId`。runtime 返回 `idle`/`mismatch` 且带 expected token → `noop/guard.stopTargetChanged`，不 abort 新 controller。
- `stopped` 时先处理 runtime-owned verifier/continuation，再 abort bootstrap controller；若 queue 非空，显式 `setQueueAutoDrain(false)`（verifier 可能已越过普通 turn catch）；再 `updateTargetStatus("paused")`。
- 无 expected token 时保留旧客户端/compact 的 controller 兼容路径。
- 取消 execution、隐藏 pane、unsubscribe、关闭 session 是四种不同动作；本命令只做 Stop。

### 4.4 G-COMPACT：维护型 FIFO

- payload 为 `{}`；无 instructions、无 revision CAS。`sourceCommandId` 是幂等边界。
- 已有 compact（runtime activeTurn.kind=compact、manualCompactControllers WeakSet、投影 queue 中 `kind=compact`）→ `compactOperationLock` failed；`restoreWarning` → 拒绝。
- busy/enqueue/guide/choice → typed queue（`commandKind=compact`），保留在同一 Core FIFO；不伪装成普通文本。
- idle → `startManualCompact`：`ensureModelReady`、登记可 Stop 的 bootstrap controller、后台 `submitPrompt("/compact")`。
- 成功/失败/取消最终都尝试写 timeline command fact，防重启重放；finally 按 controller 身份释放 lease/controller，再 ready hook。不能用 UI timer 代替 ownership。

### 4.5 G-QUEUE：权威队列修改与提升

- 队列唯一 owner 是 App/Core；V4 投影 `getQueueItem/hasQueueItemKind/getQueueLength` 只读。`queueItemId ≡ Core pendingInputId`，无需翻译。
- `sendQueuedNow` 必须读取完整 `QueueItem`（sourceCommandId、clientId、附件、执行意图、provenance），禁止 text-only 重发。顺序：`reserveQueueItem` → promotion lease（手动 `after-current`，auto-drain `idle-only`）→ 取消活动编排 run → stop/idle barrier → `markQueueItemPromoting` → 按 kind start（普通/typed goal/compact）→ `removeQueueItem(reason:"promoted")`。
- start 前失败释放 reservation，原项原位保留；start 已 admitted 后 remove 失败 → `fault.command.queuePromotionCommitFailed` 且保持 promoting，不能释放后让另一端重跑。
- 手动 edit/reorder 未命中当前只 warn 后 accepted；delete 未命中抛 `V4CommandNoopError("queue.itemMissing")`。这一不对称是当前行为，不是统一 noop 语义。
- `setAutoDrain(true)` 不只翻位，还经 ready hook 触发队首提升；busy 只武装，idle 才提升。`setFollowupMode` 只改会话后续路由，不改已冻结的 queue intent。
- 队列投影不持久化；admission ledger 持久。auto-drain 内部执行不经过 CommandInbox，但只消费已 admitted 队首，保留原 `sourceCommandId`。

### 4.6 G-GOAL：目标控制

- `sendGoalCommand`：trim 后空目标 `emptyObjective`；Plan 与 Goal 互斥（`guard.planGoalMutuallyExclusive`，检查先于写入）；busy/compacting/verifier → typed `sendGoalCommand` 入队；idle/held → `applyGoalCommand`：held 裁决 → 写 `setTarget(status:"active")` → `continueGoalAfterChange`。已有 target 按 replace 语义，不要求第二次确认。
- `pauseGoal`：读 target；非 active 直接 accepted 无变更；先 `updateTargetStatus("paused")`，再 abort 当前 controller，然后 legacy 广播。它不是通用 stop 的 queue hold。
- `resumeGoal`：running controller 拒绝 `activeTurn`；Plan + 已有 target 拒绝；`updateTargetStatus("active")` 无 target 返回 accepted 无变更；成功后 `continueGoalAfterChange`。
- 续跑后台使用 `continueActiveTarget`，finally 按 controller 身份释放；ACK 不等待 verifier 或目标完成。目标事实由 app/Core 持久。

### 4.7 G-ROW：稳定实体、文件与会话分支

- 5 个 row 命令均使用严格 `target{rowId:int>=0, entityId:trim.min(1)}` 且 R+E。admission 时 `validateRowTarget` 先解析；handler 再经 `resolveRowActionTarget` 同源解析。翻译不到 → `fault.command.executionFailed`（`V4RowTranslationError`），绝不回落 latestCheckpoint。
- 语义分离：
  - `forkAssistant`：复制稳定旧轮为 child；不停 parent、不 rewind workspace、不复制 queue/active work。
  - `applyFileRewind`：只恢复该 turn 的文件，不截断聊天。
  - `editUserQuery`：截断该 user turn 的聊天分支，可选 `workspaceMode=rewind` 在同一 commit gate 先安全恢复文件；不创建 child。
  - `retryTurn`：截断最新 assistant turn 并重发 canonical user intent。
  - `setAssistantFeedback`：先写 transcript metadata，再发布同 entity 投影。
- 明确 guard：`guard.forkTargetNotStable`、`guard.forkTargetAmbiguous`、`guard.latestQueryEditOnly`、`guard.latestAssistantRetryOnly`、`guard.workspaceRewindUnsafeFiles`、`guard.workspaceRewindIgnoredFiles`、`guard.workspaceRewindUnavailable`、`guard.workspaceRewindApplyConflict`。
- conversation rewind 没有独立 command key；旧 `editUserQuery` 的 `fork` disposition 仅解码兼容。

### 4.8 G-INTERACTION：first-wins 与自动处理暂停

- `resolveInteraction` 经 `V4InteractionRegistry.resolve` 把答案投递给 broker deferred；`optionId === PERMISSION_FULL_ACCESS_OPTION_ID` 走 `resolveFullAccess`，要求同 session 且该交互具备 fullAccess 能力，失败抛普通 Error（gateway 归 `fault.command.executionFailed`，不是专门 reasonCode）。
- 未命中（已被应答/注销/未知 id）只记录 info 后返回 accepted，体现 first-wins 与晚到无害。handler 不做 `requireRecord`，因此会话已收口/删除后的晚到应答仍安全。
- `snoozeInteractionAutoResolution` 只对 askUserQuestion、存在 autoResolution 且未 snoozed 的项生效；首次有效操作永久暂停本次倒计时，重复/晚到返回 false 后 accepted。
- owner 是 interaction registry/broker 的 deferred 与 timer；runtime 事件拥有投影。**当前 gateway 没有注入 inbox `guard`**，因此 `proto.alreadyResolved` 不会由本 gateway 产生；只有 registry 未命中后 accepted 的幂等路径。这是与旧账本表述的差异，属于证据缺口。

### 4.9 G-HOOK：命令边界

[workspace-hook-review.ts](../../../packages/shared/src/zcode-protocol-v4/workspace-hook-review.ts) 的精确合同：

- flow target：`sessionId/taskId/runId/remoteSessionId?/workspaceIdentity/bundleDigest/reviewFlowId/generation/interactionId`；digest 是 64 位小写 sha256，generation 正整数。
- `respondWorkspaceHookReview` = flow target + `decision{action:"trust_selected", reviewItemIds:非空且不重复}`。
- `toggleWorkspaceHookReviewItem` = flow target + `reviewItemId` + `enabled`。
- `revokeWorkspaceHookTrust` = flow target + `reviewItemIds`，或 non-flow `sessionId/remoteSessionId?/workspaceIdentity/bundleDigest/hookDeclarationDigests:非空且不重复`。
- `requestWorkspaceHookReview` = non-flow `sessionId/remoteSessionId?/workspaceIdentity/bundleDigest`，不要求 declaration digests。
- 所有 hook 命令先校验 `envelope.sessionId === payload.sessionId`，否则 `workspace_hooks_snapshot_mismatch`；执行面是 `app.*` review controller/trust store；`result.accepted=false` 的 reasonCode 原样变 failed ACK。toggle 只改 enabled，不自动授权；UI/Host 不缓存“已授权”作事实。

### 4.10 G-CONFIG：会话配置与下次提交意图

- `switchModelConfig`：revision CAS + `runSessionModelConfigMutation` 串行化；临界区内先快照 previous。provider 不在当前 Environment Registry → `provider.notInRegistry`；同 provider/model/thought → `noop/config.unchanged`；显式 thought pin 必须调用 setter，不因 effective 值相同而吞掉。跨模型走 `app.setModel`，同模型走 `app.setThoughtLevel`，之后 `runtime.emitModelSelected`。当前允许 running 时切换，没有额外 activeTurn guard。
- `switchCollaborationMode`：值域 `build|edit|plan|yolo`（`auto` 非用户可切）；同 mode 且 Plan 关闭 → noop；`app.setMode` 统一持久化并发 `SessionModeChanged`，handler 不重复发事件。它与 Office/Coding 界面模式不同。
- 配置 owner 是 app/runtime；composer 选择是下次提交意图，不能回写已 accepted 输入的冻结 intent。

### 4.11 G-ORCHESTRATION：配置与指定 run 取消

- `setOrchestration{enabled,team?,maxConcurrency?}` 为 strict；enabled=true 必须有非空 team；上限 `ORCHESTRATION_MAX_CONCURRENCY`。只调 `app.setOrchestration`；runtime 负责工具面重注册、session entry 持久与服务生命周期；活动 run 不变，下一 turn 生效。
- `cancelOrchestrationRun{runId:min(1)}` strict；只取消指定 run，不取消主 turn/别的 run；缺能力 → `fault.command.capabilityUnsupported`；已结束产物留 journal；迟到 generation 由 RunStore fencing 拒绝，不能用 revision CAS 替代。
- 两者都不带 revision CAS。

### 4.12 G-WORKFLOW：后台任务与工作流控制

- `cancelBackgroundWork{workId}`：workId ≡ taskId（workflow 时 ≡ runId）；`app.cancelBackgroundTask` 返回 reason 时 failed `fault.command.backgroundWorkCancelRejected.<reason>`（reason 去掉 `background_task_` 前缀）；能力缺席 → `fault.command.capabilityUnsupported`。UI 看到 running 不等于可取消成功。
- `resumeWorkflowRun{workId,name?}`：可恢复集 = cancelled ∪ failed+Interrupted；拒绝前缀 `fault.command.workflowRunResumeRejected.`，词表 `not_found/not_resumable/superseded/already_running/script_missing/script_mismatch/compile_failed`；命令成功不造新 run ID。
- `startSavedWorkflow{name,scope?,args?}`：解析、args、编译、idle、submit 预检；拒绝前缀 `fault.command.savedWorkflowStartRejected.`，词表 `invalid_name/not_found/invalid_args/compile_failed/session_busy/start_failed`；accepted result `{runId,toolCallId}`。
- `amendWorkflowRunSettings{workId,subagentModel?,maxConcurrency?}`：三态（省略/`null`/值）；全部预检先于停止旧 run；拒绝前缀 `fault.command.workflowRunSettingsRejected.`，词表 `not_found/not_configurable/unchanged/script_missing/model_unavailable/compile_failed/missing_boundaries/start_failed`；accepted result 为新 `{runId,toolCallId,supersededRunId?}`。
- 能力缺席统一 `V4CapabilityUnsupportedError`；执行与 journal owner 是 app/Core 的 dynamic workflow port，不是 run 卡 UI；关闭 pane 不取消 run。

### 4.13 G-LIFECYCLE：改名、关闭、物理删除、共享上下文

- `renameSession`：`runtime.setCustomSessionTitle`；custom title 粘性，后续自动标题被短路；`SessionTitleUpdated` 经投影收口，不做 legacy 广播。
- `deleteSession`：`host.closeSession` 只关闭运行时/订阅/注册，历史保留；缺能力显式 failed，不静默成功。
- `purgeSession`：`PERSISTED_DATA_COMMANDS` 豁免，可作用于未常驻归档会话；先 close 再 `sessionStore.purgeSession` + `purgeSessionDataDirs`；不可恢复；缺能力失败，不降级 close。
- `discardSharedContext`：strict `contextId:trim.min(1)`；只把 session-scoped pending imported context 从 `pending` 转 `discarded`；已提交/不存在 → `fault.command.inputRejected`；不是删除已注入消息。
- 清理注意：`closeSessionRecord` 顺序是退订事件 → `app.close()` → `gateway.disposeSession` → 注册表删除；`disposeSession` 调 `cleanupSessionRuntime({clearCommandInbox:false})`，不会清 CommandInbox；`deactivateSession` 才在有 pinned 事实保护下清 inbox。删除会话后未及时 deactivate 时，settled/in-flight 映射的回收是证据缺口。

## 5. 逐键合同

本节每个命令均给出真实 handler、参数、identity、CAS、guard/ACK、权威 owner、持久化/清理与 fixture 缺口。共享语义引用第 4 节组合同；不把 schema 存在当作接线。

### CMD-createSession createSession

- Registry: v4Commands; key: createSession; task: ND15; scenario: SC-CMD-01.
- Handler: `createSession` in [session-mgmt.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/session-mgmt.ts); group G-CREATE. Related ND08/ND11.
- Wire: `v4/command` request (`V4_METHODS.command`); response `commandAck`; no notification. Envelope `sessionId` should be `null`; schema allows `string | null` and inbox has no explicit `createSession` non-null reject, which is a contract gap.
- Params: `workspaceId` required; optional `firstInput{text,attachments,modelSelection,mode,planEnabled}`, sparse `config{modelSelection,provider,model,thought,followupMode,mode,planEnabled,orchestration}`, `mcpServers[]`, `offPeakToolEnabled`, `dynamicWorkflowEnabled`. `config.mode` is wide string validated by `SWITCHABLE_MODES` in `applyRequestedSessionConfig`.
- Request/identity: workspace identity is `workspaceId`; local fallback is `workspacePath`, remote identity is parsed by `resolveWorkspaceRefFromId`. commandId/clientId source the durable `sourceCommandId`; `firstInput` shares the same admission path as `sendText`.
- CAS: none. Idempotency is the global bucket `{sessionId:null, commandId}`; duplicate/settled lookup uses `lookupGlobalCreateSessionCommand`.
- Guards/ACK: empty `firstInput` rejected **before** record creation (`proto.invalidPayload`); config apply failure is warn-only and session keeps runtime defaults; first input failure cancels durable input then rethrows. ACK accepted result `{type:"createSession", sessionId, input?{delivery,inputId,messageId?}}`; `memoryEnabled` may be attached by gateway.
- Owner: `host.createSessionRecord` → `createSessionRecordForV4` (record/event wiring/catalog/failure cleanup) + Core `app.sendInput`. The hook is still implemented in the legacy host binder, not a Go/native session registry.
- Persistence/cleanup: record starts `deferred` (not in sqlite); first input promotes to `immediate`; `session_input` ledger is written during first-input admission; failure cancellation does not delete the record; no cross-command rollback.
- Fixtures/gaps: no dedicated `createSession` handler/ACK test found under `apps/zcode-cli/packages/bootstrap/test` or `packages/ui/test`; existing tests are adjacent (prewarm/status panel). Need protocol fixture for non-null sessionId rejection decision.

### CMD-sendText sendText

- Registry: v4Commands; key: sendText; task: ND15; scenario: SC-CMD-02.
- Handler: `sendText` in [session-flow.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/session-flow.ts); group G-INPUT. Related ND14/ND20.
- Wire: `v4/command`; response `commandAck`; `inputAccepted` result. `commandPayloadSchemas.sendText` has `superRefine` rules (automation vs offPeak; `offPeakRunType` requires task; `modelExecution` requires `modelSelection`).
- Params: `text`; optional `attachments`, `requestedDelivery:startNow|queue|guide`, `browserAmbientContext`, `context_refs` (max 1), `heldQueueDisposition:clearQueueAndSend|keepQueueAndSend`, `expectedHeldQueueItemIds`, `modelSelection`, `mode`, `planEnabled`, `orchestrationInput`, `modelExecution`, `automationId`, `offPeakTaskId`, `offPeakRunType:init|resume`, `botDeliveryTarget`, `toolDisallowlist`.
- Request/identity: `sessionId` required; `inputId=queryId=commandId`; `queueItemId=queue_<commandId>` from admission; `clientId` from envelope. Bot/automation/off-peak sources must be Host-injected; schema legality is not authorization.
- CAS: none. Durable admission + live pin provide idempotency; `session_input` and transcript `sourceCommandId` are authoritative.
- Guards/ACK: empty text+attachments → `proto.invalidPayload`; held choice without disposition → `heldQueueDispositionRequired`; stale expected IDs → `guard.heldQueueConfirmationStale`; startNow lease conflict → `fault.command.inputRejected`; idle timeout → `fault.command.executionFailed` via `V4SessionIdleTimeoutError` (no reasonCode); Core rejected → `V4PromptRejectedError("activePrompt")`; restoreWarning → failed. ACK `inputAccepted{delivery,inputId,messageId?}`; delivery is `queue` only when Core admission queued, else `startNow`; it does not claim guide.
- Owner: Core `app.sendInput` via `startPromptTurn`; turn-scoped `activeAutomationId`/`activeOffPeakTaskId`/`activeBotDeliveryTarget` are set and restored in `finally`; `toolDisallowlist` is augmented for automation (Cron mutation tools) and off-peak (OffPeakCreate/SendMessage/Workflow).
- Persistence/cleanup: `session_input` durable; queue projection not durable; startNow preempt sets `inputPresentation:"user_steer"` only for plain text; lease released in `finally`; no second accepted queue.
- Fixtures/gaps: adjacent tests include `apps/zcode-cli/packages/core/test/orchestrationAdmission.test.ts` and UI orchestration send-policy tests, but no dedicated sendText handler/held-queue protocol test. Need coverage for guide-with-attachments fallback and ACK delivery vs requested guide.

### CMD-createSelectionSideSession createSelectionSideSession

- Registry: v4Commands; key: createSelectionSideSession; task: ND19; scenario: SC-CMD-03.
- Handler: `createSelectionSideSession` in [selection-side-session.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/selection-side-session.ts); group G-CREATE. Related ND11/ND18.
- Wire: `v4/command`; ACK result `{type:"createSelectionSideSession", sessionId, input?}`. Parent is `envelope.sessionId`; command is not in `COMMANDS_REQUIRING_BASE_REVISION`.
- Params: optional `firstInput{text:trim.min(1), modelSelection}`. Child inherits parent full runtime config; `modelSelection` only overrides the child selection.
- Request/identity: child `sourceCommandId=commandId`, `revisionAtDecision=baseRevision ?? 0`; same commandId duplicates the same child, different commandId can create different children. Parent turn/queue are not touched.
- CAS: none at envelope level; child creation carries the parent revision for provenance.
- Guards/ACK: `subagent_child` parent is read-only via bridge admission (`guard.subagentReadOnly`); child first input uses `startPromptTurn`; failure cancels child durable input. ACK without `firstInput` returns child only.
- Owner: `runtime.createSelectionSideConversation` + `registerCommittedForkBestEffort`; child record then Core input admission.
- Persistence/cleanup: child bundle/child command fact durable; parent queue unchanged; child first input durable ledger; failure does not mutate parent.
- Fixtures/gaps: no dedicated side-session protocol test found; side-chat UI/runtime tests exist elsewhere. Need same-key/different-key child identity and parent isolation fixture.

### CMD-sendGoalCommand sendGoalCommand

- Registry: v4Commands; key: sendGoalCommand; task: ND20; scenario: SC-CMD-04.
- Handler: `sendGoalCommand` in [goal-compact.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/goal-compact.ts); group G-GOAL. Related ND15.
- Wire: `v4/command`; no result. Not CAS: it is intentionally not in `COMMANDS_REQUIRING_BASE_REVISION`; pause/resume are.
- Params: `text`; optional `displayText`, `modelSelection`, `mode`, `planEnabled`, `heldQueueDisposition`, `expectedHeldQueueItemIds`.
- Request/identity: `sessionId` required; `inputId=commandId`; typed queue item keeps `commandKind:"sendGoalCommand"` and canonical objective (not the display text).
- Guards/ACK: empty objective → `emptyObjective`; Plan enabled → `guard.planGoalMutuallyExclusive` before busy routing; busy/enqueue/guide → typed queue; idle/held → `applyGoalCommand` with held guard and `setTarget(status:"active")`; existing target is replaced. ACK accepted only proves target write/queue admission, not continuation completion.
- Owner: `app.setTarget`, `app.updateTargetStatus`, `app.continueActiveTarget`; background continuation registers a bootstrap controller and restores it in `finally`.
- Persistence/cleanup: target fact persisted by app/Core; `afterLegacyStateMutation(goal_set|goal_replaced)` after continuation start; lease released by continuation owner; no separate target queue.
- Fixtures/gaps: no dedicated goal command handler test; `orchestrationAdmission` tests are adjacent. Need Plan/Goal exclusivity and replace-vs-confirm protocol evidence.

### CMD-stop stop

- Registry: v4Commands; key: stop; task: ND15; scenario: SC-CMD-05.
- Handler: `stop` in [session-flow.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/session-flow.ts); group G-STOP. Related ND20.
- Wire: `v4/command`; no result; `noop` possible.
- Params: optional `expectedForegroundExecutionId:min(1)`.
- Request/identity: `sessionId` required; execution identity comes from the active projection (`activeWorks`), not from a client-generated id.
- CAS: none.
- Guards/ACK: expected token + runtime idle/mismatch → `noop/guard.stopTargetChanged`; stopped → abort controller, hold queue via `setQueueAutoDrain(false)`, pause active goal; no token → legacy controller abort. ACK accepted means the stop path ran, not that all background work ended.
- Owner: `runtime.stopActiveForegroundExecution`, `record.activeAbortController`, `app.updateTargetStatus("paused")`.
- Persistence/cleanup: no durable stop record; queue held state is projection; controller abort is runtime-local; unrelated sessions/tasks untouched. Stop does not delete/rewind rows or files.
- Fixtures/gaps: no dedicated stop guard test. Need old-token-vs-new-execution race fixture (A finished, B started) and queue hold observation.

### CMD-compact compact

- Registry: v4Commands; key: compact; task: ND15; scenario: SC-CMD-06.
- Handler: `compact` in [goal-compact.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/goal-compact.ts); group G-COMPACT. Related ND20.
- Wire: `v4/command`; payload `{}`; no result. No CAS; `sourceCommandId` idempotency.
- Params: none.
- Request/identity: `sessionId` required; `inputId=commandId`; typed queue `kind=compact`; background controller is runtime-owned.
- Guards/ACK: active/queued compact or manual controller → `compactOperationLock`; `restoreWarning` → failed; busy/held/routing enqueue/guide/choice → typed FIFO; idle → `startManualCompact`. ACK accepted for queued or started.
- Owner: `startManualCompact` → `app.submitPrompt("/compact")`; controller registered in `record.activeAbortController` and `manualCompactControllers` WeakSet; lease held/released by background compact.
- Persistence/cleanup: timeline command fact written on success/failure/cancel; controller/lease released in `finally`, then ready hook; failed/stopped compact holds the following queue; no UI timer.
- Fixtures/gaps: no compact protocol test; `apps/zcode-cli/packages/bootstrap/test` has unrelated file-change tests. Need lock/queued-duplicate/restoreWarning fixtures.

### CMD-forkAssistant forkAssistant

- Registry: v4Commands; key: forkAssistant; task: ND18; scenario: SC-CMD-07.
- Handler: `forkAssistant` in [fork-edit-retry.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/fork-edit-retry.ts); group G-ROW. Related ND19.
- Wire: `v4/command`; ACK result `{type:"forkAssistant", sessionId}`. R+E.
- Params: `target{rowId,entityId}`.
- Request/identity: target must be the last assistant segment of its logical turn; `sourceCommandId` and `revisionAtDecision` go into the child bundle.
- CAS: row epoch first, then revision; `validateRowTarget` plus `resolveRowActionTarget` and `resolveStableForkTarget`.
- Guards/ACK: not stable → `guard.forkTargetNotStable` or resolver reason (`guard.forkTargetAmbiguous`); capability missing → failed. Parent is not stopped; workspace and queue are not copied. ACK result is the child sessionId; child runtime start failure after bundle commit does not flip parent ACK.
- Owner: `runtime.forkStableConversationAtMessage` + `registerCommittedForkBestEffort`; `recordForkStartFailure` keeps child failure separate.
- Persistence/cleanup: child command fact durable (`lookupChildCommand`); parent active work untouched; child registration is a new record, not a second parent runtime.
- Fixtures/gaps: no fork handler test; `resolveStableForkTargetFromTranscript`/transcript code exist. Need stable-vs-middle-segment and parent-running fixtures.

### CMD-applyFileRewind applyFileRewind

- Registry: v4Commands; key: applyFileRewind; task: ND18; scenario: SC-CMD-08.
- Handler: `applyFileRewind` in [file-rewind.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/file-rewind.ts); group G-ROW. Related ND21.
- Wire: `v4/command`; ACK result `{type:"applyFileRewind", applied, preview, response}`. R+E.
- Params: `target{rowId,entityId}`.
- Request/identity: resolver maps the row to all `messageIds` of the turn and `turnId`; target is a stable row entity, not a path.
- CAS: epoch then revision; row resolver must allow `applyFileRewind`.
- Guards/ACK: resolver failure → `fault.command.executionFailed`; `applied=false` may still be accepted, with preview/response. accepted never implies files changed.
- Owner: `runtime.applyWorkspaceFileRewind`; no chat branch cut, no assistant row mutation.
- Persistence/cleanup: real file writes (transactional core behavior), preview result; no conversation truncation; cancellation/conflict must not overwrite newer files.
- Fixtures/gaps: no handler test; core file-rewind tests are not in bootstrap. Need multi-segment turn, unsafe files, and concurrent disk write fixtures.

### CMD-editUserQuery editUserQuery

- Registry: v4Commands; key: editUserQuery; task: ND18; scenario: SC-CMD-09.
- Handler: `editUserQuery` in [fork-edit-retry.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/fork-edit-retry.ts); group G-ROW. Related ND15/ND19.
- Wire: `v4/command`; ACK result `{type:"editUserQuery", disposition:"rewind"|"blocked", sessionId, reasonCode?, preview?}`. R+E.
- Params: `target{rowId,entityId}`, `newText`, optional `attachments`, optional `workspaceMode:"preserve"|"rewind"` (default preserve).
- Request/identity: target must be the latest real-user canonical intent; attachments default to the stable old refs, explicit `[]` clears; effective empty input is rejected before rewind.
- CAS: epoch then revision; `validateRowTarget` + `resolveRowActionTarget(action:"editUserQuery")`; resolver must expose `editTarget`.
- Guards/ACK: not latest → `guard.latestQueryEditOnly`; empty effective input → `proto.invalidPayload`; unsafe/ignored/no-safe preview or apply conflict → accepted with `disposition:"blocked"` + reason + preview and `cancelInputCommand`; `preserve` cuts only the conversation branch; `rewind` commits files and branch cut in one gate. No child session.
- Owner: `runtime.previewWorkspaceFileRewind`/`applyWorkspaceFileRewind` with `commitAfterApply` → `runtime.rewindConversationToMessage` (ActiveChain) → `startCanonicalIntent` (normal prompt or `applyGoalCommand`).
- Persistence/cleanup: transcript branch cut; optional file writes; old attachments preserved by default; failure before rewind leaves history/files intact; cancel durable input on blocked.
- Fixtures/gaps: no handler test. Need latest-only, attachment preflight, preserve-vs-rewind, and blocked-atomicity fixtures.

### CMD-retryTurn retryTurn

- Registry: v4Commands; key: retryTurn; task: ND18; scenario: SC-CMD-10.
- Handler: `retryTurn` in [fork-edit-retry.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/fork-edit-retry.ts); group G-ROW. Related ND15.
- Wire: `v4/command`; no result. R+E.
- Params: `target{rowId,entityId}`.
- Request/identity: target must be the latest assistant reply; canonical user intent, attachments, model/mode/plan/provenance are frozen **before** rewind; no reading visible text after truncation.
- CAS: epoch then revision; `resolveRowActionTarget(action:"retryTurn")`; resolver must expose `messageId` and `editTarget`.
- Guards/ACK: not latest → `guard.latestAssistantRetryOnly`; resolver/translation failure → failed; rewind failure → no resend; original kind `sendGoalCommand` replays via `applyGoalCommand`, otherwise normal prompt.
- Owner: `runtime.rewindConversationToMessage` then `startCanonicalIntent`; `resolveTurnUserPrompt` host hook exists but the handler uses `editTarget.intent.text`, not the hook.
- Persistence/cleanup: branch cut + new input; attachments mapped before rewind; no file rewind; no child session.
- Fixtures/gaps: no handler test. Need latest-only, goal-kind retry, and attachment/provenance preservation fixtures.

### CMD-setAssistantFeedback setAssistantFeedback

- Registry: v4Commands; key: setAssistantFeedback; task: ND19; scenario: SC-CMD-11.
- Handler: `setAssistantFeedback` in [assistant-feedback.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/assistant-feedback.ts); group G-ROW. Related ND18.
- Wire: `v4/command`; no result. R+E.
- Params: `target{rowId,entityId}`, `feedback:"like"|"dislike"|null`.
- Request/identity: resolver must yield `messageId` and `row.kind==="assistantText"`; `entityId` must match the target row.
- CAS: epoch then revision; row resolver action `setAssistantFeedback`.
- Guards/ACK: resolver failure/row mismatch → `fault.command.executionFailed`; missing `host.setAssistantFeedback` throws a plain `Error("fault.command.assistantFeedbackUnsupported")`, so the ACK reasonCode is `fault.command.executionFailed` with that text in `message` (schema-visible gap, not a distinct reasonCode).
- Owner: `host.setAssistantFeedback` → [assistant-feedback-persistence.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/assistant-feedback-persistence.ts) writes transcript metadata first, then event/projection; retry can idempotently complete from the same durable fact.
- Persistence/cleanup: transcript metadata durable; projection event same entity; no external feedback upload; null clears feedback.
- Fixtures/gaps: no feedback handler test; persistence helper exists. Need durable-before-projection and failure-injection fixtures.

### CMD-sendQueuedNow sendQueuedNow

- Registry: v4Commands; key: sendQueuedNow; task: ND15; scenario: SC-CMD-12.
- Handler: `sendQueuedNow` in [queue.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/queue.ts); group G-QUEUE. Related ND08/ND20.
- Wire: `v4/command`; no result. R only (revision CAS, no epoch requirement).
- Params: `queueItemId:string`.
- Request/identity: queue item is read from the authoritative projection (`host.getQueueItem`); must be complete (sourceCommandId/clientId/attachments/intent/provenance). `queueItemId` is a Core pending-input id.
- CAS: baseRevision only; no baseLogEpoch; no row target.
- Guards/ACK: missing item → `V4QueueItemTextUnavailableError` (no reasonCode → `fault.command.executionFailed`); reserve conflict → `guard.queueItemReserved`; lease conflict → `guard.queuePromotionBusy`; goal objective empty → `emptyObjective`; start not admitted / queued → `guard.queuePromotionBusy`; remove failure → `fault.command.queuePromotionCommitFailed`. Start-before failure releases reservation; after start admitted, keep promoting.
- Owner: Core queue APIs (`reserveQueueItem`, `markQueueItemPromoting`, `removeQueueItem`, `releaseQueueItemReservation`) + `startPromptTurn`/`startManualCompact`/`applyGoalCommand`; foreground promotion lease.
- Persistence/cleanup: queue projection is not durable; `session_input` remains durable; manual promotion cancels active orchestration runs best-effort; auto-drain internal call bypasses CommandInbox but keeps original sourceCommandId; compact promotion re-runs ready hook after removal.
- Fixtures/gaps: no promotion test. Need reservation/lease/start-remove fault injection and auto-drain idle-only fixture.

### CMD-editQueueItem editQueueItem

- Registry: v4Commands; key: editQueueItem; task: ND15; scenario: SC-CMD-13.
- Handler: `editQueueItem` in [queue.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/queue.ts); group G-QUEUE. Related ND11.
- Wire: `v4/command`; no result. R.
- Params: `queueItemId`, `newText`.
- Request/identity: same queue id; attachments/config/source remain unchanged; compact items are not editable.
- CAS: baseRevision only.
- Guards/ACK: compact → `guard.queueItemNotEditable`; missing item → warn + accepted (no explicit noop), which is asymmetric with delete. accepted does not prove a row changed.
- Owner: `app.editQueueItem` (same-id in-place reducer).
- Persistence/cleanup: queue projection only (not durable); no new intent; no composer restoration.
- Fixtures/gaps: no queue test. Need compact-reject and missing-item ACK-shape fixture.

### CMD-reorderQueueItem reorderQueueItem

- Registry: v4Commands; key: reorderQueueItem; task: ND15; scenario: SC-CMD-14.
- Handler: `reorderQueueItem` in [queue.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/queue.ts); group G-QUEUE. Related ND10.
- Wire: `v4/command`; no result. R.
- Params: `queueItemId`; `beforeQueueItemId:string|null` (`null` = tail).
- Request/identity: IDs must be current queue items; ordering is Core-owned.
- CAS: baseRevision only.
- Guards/ACK: missing target → warn + accepted; no explicit noop; stale revision rejected by inbox before handler.
- Owner: `app.reorderQueueItem`.
- Persistence/cleanup: projection order only; no new queue item; no persisted order across restart.
- Fixtures/gaps: no queue test. Need tail/null and missing-target fixtures.

### CMD-deleteQueueItem deleteQueueItem

- Registry: v4Commands; key: deleteQueueItem; task: ND15; scenario: SC-CMD-15.
- Handler: `deleteQueueItem` in [queue.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/queue.ts); group G-QUEUE. Related ND11.
- Wire: `v4/command`; no result. R.
- Params: `queueItemId`.
- Request/identity: only removes an unconsumed queued item; consumed/reserved states are Core facts.
- CAS: baseRevision only.
- Guards/ACK: `removeQueueItem` false → `V4CommandNoopError("queue.itemMissing")` → `noop`; this differs from edit/reorder accepted-on-miss. accepted means the item was removed.
- Owner: `app.removeQueueItem`.
- Persistence/cleanup: queue projection only; must not restore consumed text into the composer; durable session_input record remains for audit.
- Fixtures/gaps: no queue test. Need concurrent drain/delete and consumed-item no-op fixture.

### CMD-setAutoDrain setAutoDrain

- Registry: v4Commands; key: setAutoDrain; task: ND15; scenario: SC-CMD-16.
- Handler: `setAutoDrain` in [queue.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/queue.ts); group G-QUEUE. Related ND15.
- Wire: `v4/command`; no result. R.
- Params: `autoDrain:boolean`.
- Request/identity: session-level queue gate; no queue item id.
- CAS: baseRevision only.
- Guards/ACK: false only flips the gate; true also calls `afterLegacyStateMutation(record,"queue_auto_drain_resumed")` → `autoDrainV4QueueIfReady`, which arms when busy and promotes the head when idle. No UI timer becomes the owner.
- Owner: `app.setQueueAutoDrain` + gateway auto-drain path; promotion uses the same queue APIs.
- Persistence/cleanup: autoDrain in projection (not durable); retry timer is short internal re-evaluation (100ms, unref) not a second queue; stop/compact failure writes false.
- Fixtures/gaps: no auto-drain test. Need busy-arm vs idle-promote and ready-hook ordering fixture.

### CMD-resolveInteraction resolveInteraction

- Registry: v4Commands; key: resolveInteraction; task: ND16; scenario: SC-CMD-17.
- Handler: `resolveInteraction` in [interaction-background.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/interaction-background.ts); group G-INTERACTION. Related ND19/ND20.
- Wire: `v4/command`; no result from the native handler. The ACK schema still has a `resolvedBy` branch for legacy decode, but this handler does not produce it.
- Params: `interactionId`; `answer{optionId?,freeText?,action?:accept|decline|cancel,content?:record}`.
- Request/identity: registry is addressed by `interactionId`; full-access path also requires `envelope.sessionId` to match the registered interaction session. No `requireRecord`.
- CAS: none.
- Guards/ACK: first-wins; unknown/already-resolved → info log + accepted; fullAccess mismatch/capability → plain Error → `fault.command.executionFailed`; repeated fullAccess awaits the same operation. No inbox `proto.alreadyResolved` in this gateway (evidence gap versus older ledger wording).
- Owner: `V4InteractionRegistry`/broker deferred; projection comes from runtime events.
- Persistence/cleanup: pending deferred/timer memory-owned; close/launch must not fabricate a resolution; no durable "answered" record in this command itself.
- Fixtures/gaps: no interaction command test. Need multi-client first-wins, full-access failure, and unknown-id ACK fixtures.

### CMD-respondWorkspaceHookReview respondWorkspaceHookReview

- Registry: v4Commands; key: respondWorkspaceHookReview; task: ND36; scenario: SC-CMD-18.
- Handler: `respondWorkspaceHookReview` in [interaction-background.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/interaction-background.ts); group G-HOOK. Related ND16.
- Wire: `v4/command`; no result. No CAS.
- Params: flow target + `decision{action:"trust_selected", reviewItemIds:非空且不重复}`; flow target includes `sessionId/taskId/runId/remoteSessionId?/workspaceIdentity/bundleDigest/reviewFlowId/generation/interactionId`.
- Request/identity: envelope.sessionId must equal payload.sessionId; digest/generation/flow identity must match the current snapshot.
- CAS: none; generation + digest are the fencing values.
- Guards/ACK: mismatch → `workspace_hooks_snapshot_mismatch`; controller `accepted=false` reasonCode → failed unchanged. accepted means trust persisted for the selected items, not that hooks executed.
- Owner: `app.respondWorkspaceHookReview` → review controller/trust store; runtime execution gate consumes trust separately.
- Persistence/cleanup: trust store/declaration digests durable; stale generation/digest cannot overwrite current; no UI-side “already trusted” cache.
- Fixtures/gaps: no hook review command test. Need exact-item trust, duplicate IDs, stale generation/digest, and damaged store fixtures.

### CMD-toggleWorkspaceHookReviewItem toggleWorkspaceHookReviewItem

- Registry: v4Commands; key: toggleWorkspaceHookReviewItem; task: ND36; scenario: SC-CMD-19.
- Handler: `toggleWorkspaceHookReviewItem` in [interaction-background.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/interaction-background.ts); group G-HOOK. Related ND16.
- Wire: `v4/command`; no result. No CAS.
- Params: flow target + `reviewItemId:trim.min(1)` + `enabled:boolean`.
- Request/identity: same session equality check; item must belong to the current flow/declaration.
- CAS: none; generation/digest fence.
- Guards/ACK: readonly/stale item and controller rejection → failed reasonCode; toggling enabled never grants trust.
- Owner: `app.toggleWorkspaceHookReviewItem` → review controller.
- Persistence/cleanup: declaration enabled state/digest owned by controller; no trust write; UI cannot persist authorization.
- Fixtures/gaps: no handler test. Need readonly item, stale generation, and enabled-but-untrusted fixtures.

### CMD-revokeWorkspaceHookTrust revokeWorkspaceHookTrust

- Registry: v4Commands; key: revokeWorkspaceHookTrust; task: ND36; scenario: SC-CMD-20.
- Handler: `revokeWorkspaceHookTrust` in [interaction-background.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/interaction-background.ts); group G-HOOK. Related ND16.
- Wire: `v4/command`; no result. No CAS.
- Params: flow target + `reviewItemIds[]`, **or** non-flow `{sessionId,remoteSessionId?,workspaceIdentity,bundleDigest,hookDeclarationDigests[]}`; arrays non-empty and unique.
- Request/identity: `workspaceIdentity`/`remoteSessionId` identify the authority; a revoke cannot target another workspace's digest.
- CAS: none; digest/generation fence.
- Guards/ACK: session mismatch → `workspace_hooks_snapshot_mismatch`; controller rejection → failed reasonCode. accepted means trust rows were revoked.
- Owner: `app.revokeWorkspaceHookTrust` → trust store.
- Persistence/cleanup: durable trust revocation; next execution must not reuse old digest; no cross-workspace deletion.
- Fixtures/gaps: no handler test. Need flow and non-flow variants, duplicate digest rejection, and cross-identity isolation.

### CMD-requestWorkspaceHookReview requestWorkspaceHookReview

- Registry: v4Commands; key: requestWorkspaceHookReview; task: ND36; scenario: SC-CMD-21.
- Handler: `requestWorkspaceHookReview` in [interaction-background.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/interaction-background.ts); group G-HOOK. Related ND16.
- Wire: `v4/command`; no result. No CAS.
- Params: non-flow `{sessionId,remoteSessionId?,workspaceIdentity,bundleDigest}`; no declaration digests.
- Request/identity: session equality check; bundle digest must match current workspace snapshot.
- CAS: none; soft gate (on-demand).
- Guards/ACK: existing active flow is reused idempotently; no pending items → safe no-op; mismatch → `workspace_hooks_snapshot_mismatch`; controller rejection → failed. Repeated clicks must not create multiple flows.
- Owner: `app.requestWorkspaceHookReview` → `openOrReuseFlow` + `superviseFlow`.
- Persistence/cleanup: active flow identity/lifecycle owned by controller; no inline trust write; no duplicate flow.
- Fixtures/gaps: no handler test. Need pending/no-pending/active-flow reuse fixtures.

### CMD-snoozeInteractionAutoResolution snoozeInteractionAutoResolution

- Registry: v4Commands; key: snoozeInteractionAutoResolution; task: ND16; scenario: SC-CMD-22.
- Handler: `snoozeInteractionAutoResolution` in [interaction-background.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/interaction-background.ts); group G-INTERACTION. Related ND19.
- Wire: `v4/command`; no result. No CAS.
- Params: `interactionId`.
- Request/identity: global registry by interaction id; no session record required.
- CAS: none.
- Guards/ACK: only askUserQuestion with active autoResolution and not already snoozed; repeated/late → false + accepted (info log); it never answers the request or restarts a timer.
- Owner: `V4InteractionRegistry.snoozeAutoResolution`/auto-resolution timer.
- Persistence/cleanup: timer converted to snoozed; no request resolution; late call is harmless.
- Fixtures/gaps: no handler test. Need first-action snooze, repeat noop, and non-ask interaction fixture.

### CMD-switchModelConfig switchModelConfig

- Registry: v4Commands; key: switchModelConfig; task: ND20; scenario: SC-CMD-23.
- Handler: `switchModelConfig` in [model-config.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/model-config.ts); group G-CONFIG. Related ND32.
- Wire: `v4/command`; no result except noop. R.
- Params: `provider`, `model`, `thought`.
- Request/identity: session-scoped selection; `thought` is a reasoning level string, empty means no explicit thought change.
- CAS: baseRevision; serialized inside `runSessionModelConfigMutation`; previous is snapshotted inside the critical section.
- Guards/ACK: provider not in registry → `provider.notInRegistry` failed; same model/thought → `noop/config.unchanged`; explicit valid pin is saved even if effective value matches. Emits `ModelSelected`; no credentials snapshot pushed.
- Owner: `app.setModel`/`app.setThoughtLevel` + `runtime.emitModelSelected`.
- Persistence/cleanup: session selection persisted by Core; running switch allowed (no activeTurn guard); failed provider check leaves previous selection.
- Fixtures/gaps: no handler test. Need concurrent mutation ordering, same-value noop, and provider-missing fixtures.

### CMD-switchCollaborationMode switchCollaborationMode

- Registry: v4Commands; key: switchCollaborationMode; task: ND20; scenario: SC-CMD-24.
- Handler: `switchCollaborationMode` in [model-config.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/model-config.ts); group G-CONFIG. Related ND12.
- Wire: `v4/command`; no result except noop. R.
- Params: `mode:"build"|"edit"|"plan"|"yolo"`; `auto` is not accepted.
- Request/identity: session execution mode; distinct from Office/Coding interface mode.
- CAS: baseRevision.
- Guards/ACK: same mode and Plan disabled → `noop/config.unchanged`; `app.setMode` writes execution state and emits `SessionModeChanged`; handler does not emit a second event.
- Owner: `app.setMode`.
- Persistence/cleanup: session execution state persisted; running turn not force-stopped; Plan state handled by the same setter.
- Fixtures/gaps: no handler test. Need same-mode + Plan-enabled (not noop) fixture and auto rejection.

### CMD-setFollowupMode setFollowupMode

- Registry: v4Commands; key: setFollowupMode; task: ND15; scenario: SC-CMD-25.
- Handler: `setFollowupMode` in [queue.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/queue.ts); group G-QUEUE. Related ND20.
- Wire: `v4/command`; no result. R.
- Params: `mode:"queue"|"guide"`.
- Request/identity: session-level followup routing; no queue item.
- CAS: baseRevision.
- Guards/ACK: no hidden noop; changes only future session routing. It does not reinterpret existing frozen queue intents or this command's requestedDelivery override.
- Owner: `app.setFollowupMode`.
- Persistence/cleanup: session entry/config persisted; queue items untouched; runtime default is queue.
- Fixtures/gaps: no handler test. Need existing-intent-preservation fixture.

### CMD-setOrchestration setOrchestration

- Registry: v4Commands; key: setOrchestration; task: ND29; scenario: SC-CMD-26.
- Handler: `setOrchestration` in [orchestration.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/orchestration.ts); group G-ORCHESTRATION. Related ND20.
- Wire: `v4/command`; no result. No CAS.
- Params: `enabled:boolean`, optional `team`, optional `maxConcurrency:int 1..ORCHESTRATION_MAX_CONCURRENCY`; `.strict()`.
- Request/identity: session runtime config; not a run id.
- CAS: none.
- Guards/ACK: schema enforces enabled → non-empty team; `app.setOrchestration` only; no active-run cancellation; next turn applies.
- Owner: `app.setOrchestration`; runtime re-registers tools, persists session entry and service lifecycle.
- Persistence/cleanup: session entry/runtime config persisted; active runs untouched; disabling does not delete run history.
- Fixtures/gaps: no handler test; UI orchestration tests exist but not protocol. Need empty-team/over-limit schema and pre/post-turn effectiveness.

### CMD-cancelOrchestrationRun cancelOrchestrationRun

- Registry: v4Commands; key: cancelOrchestrationRun; task: ND29; scenario: SC-CMD-27.
- Handler: `cancelOrchestrationRun` in [orchestration.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/orchestration.ts); group G-ORCHESTRATION. Related ND30.
- Wire: `v4/command`; no result. No CAS.
- Params: `runId:min(1)`; `.strict()`.
- Request/identity: run id from the timeline/run projection; not a row id and not a queue item.
- CAS: none; RunStore generation fencing is the stale guard.
- Guards/ACK: capability missing → `fault.command.capabilityUnsupported`; only the named run is cancelled; main turn and other runs continue; finished artifacts stay in journal.
- Owner: `app.cancelOrchestrationRun(runId)` → Core orchestration RunStore/engine.
- Persistence/cleanup: journal/artifacts retained; late generation results rejected; no second execution owner.
- Fixtures/gaps: adjacent runtime tests (`orchestrationCancellation.test.ts`) exist but are not protocol-level and were not run. Need active/ended/unknown run and stale generation fixtures.

### CMD-pauseGoal pauseGoal

- Registry: v4Commands; key: pauseGoal; task: ND20; scenario: SC-CMD-28.
- Handler: `pauseGoal` in [goal-compact.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/goal-compact.ts); group G-GOAL. Related ND15.
- Wire: `v4/command`; payload `{}`; no result. R.
- Params: none.
- Request/identity: session target; no target id.
- CAS: baseRevision.
- Guards/ACK: no active target → accepted no change; otherwise `updateTargetStatus("paused")` before aborting the controller; failure to pause returns accepted without abort. It is not a generic queue stop.
- Owner: `app.readTarget`/`app.updateTargetStatus`, `record.activeAbortController`.
- Persistence/cleanup: target status persisted; controller abort is local; queue is not held by this command (unlike stop).
- Fixtures/gaps: no handler test. Need active/paused/no-target and abort-order fixtures.

### CMD-resumeGoal resumeGoal

- Registry: v4Commands; key: resumeGoal; task: ND20; scenario: SC-CMD-29.
- Handler: `resumeGoal` in [goal-compact.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/goal-compact.ts); group G-GOAL. Related ND15.
- Wire: `v4/command`; payload `{}`; no result. R.
- Params: none.
- Request/identity: session target.
- CAS: baseRevision.
- Guards/ACK: active controller → `activeTurn`; Plan + existing target → `guard.planGoalMutuallyExclusive`; no target → accepted no change; success writes active then `continueGoalAfterChange`.
- Owner: `app.updateTargetStatus("active")` + `app.continueActiveTarget`.
- Persistence/cleanup: target/continuation durable; controller and lease released by background continuation in `finally`; not a second execution owner.
- Fixtures/gaps: no handler test. Need busy/Plan/no-target and single-continuation fixtures.

### CMD-cancelBackgroundWork cancelBackgroundWork

- Registry: v4Commands; key: cancelBackgroundWork; task: ND29; scenario: SC-CMD-30.
- Handler: `cancelBackgroundWork` in [interaction-background.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/interaction-background.ts); group G-WORKFLOW. Related ND20/ND23/ND30.
- Wire: `v4/command`; no result. No CAS.
- Params: `workId`.
- Request/identity: workId ≡ taskId; for workflow work it is the run id. Not a queue item.
- CAS: none; run/task status is the guard.
- Guards/ACK: capability missing → `fault.command.capabilityUnsupported`; Core returns reason → `fault.command.backgroundWorkCancelRejected.<not_found|not_running|cancel_not_supported>`; only a real cancellation is accepted. UI “running” is not authority.
- Owner: `app.cancelBackgroundTask(workId)`; lifecycle events are Core-owned (`BackgroundTask*`), v4 projection self-updates.
- Persistence/cleanup: work/journal lifecycle retained; closing pane does not cancel; no legacy broadcast needed.
- Fixtures/gaps: no handler test. Need not_found/not_running/terminal/capability fixtures.

### CMD-resumeWorkflowRun resumeWorkflowRun

- Registry: v4Commands; key: resumeWorkflowRun; task: ND29; scenario: SC-CMD-31.
- Handler: `resumeWorkflowRun` in [interaction-background.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/interaction-background.ts); group G-WORKFLOW. Related ND30.
- Wire: `v4/command`; no result. No CAS.
- Params: `workId`, optional `name` (completion notification subject only; no baseRevision).
- Request/identity: workId ≡ runId; no new run id is created.
- CAS: none; CLI-side resumable predicate is authoritative.
- Guards/ACK: capability missing → `fault.command.capabilityUnsupported`; rejection prefix `fault.command.workflowRunResumeRejected.` with `not_found/not_resumable/superseded/already_running/script_missing/script_mismatch/compile_failed`; `compile_failed` carries bounded diagnostics in `ack.message`.
- Owner: `app.resumeWorkflowRun` → dynamic workflow port/journal; RunStore fencing.
- Persistence/cleanup: old journal/cache retained; no duplicate run; resume does not depend on the original tool input after restart.
- Fixtures/gaps: no handler test; runtime restore tests exist. Need superseded/already_running/script mismatch and compile diagnostics fixtures.

### CMD-startSavedWorkflow startSavedWorkflow

- Registry: v4Commands; key: startSavedWorkflow; task: ND29; scenario: SC-CMD-32.
- Handler: `startSavedWorkflow` in [interaction-background.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/interaction-background.ts); group G-WORKFLOW. Related ND40.
- Wire: `v4/command`; ACK result `{type:"startSavedWorkflow", runId, toolCallId}`. No CAS.
- Params: `name:min(1)`, optional `scope:"project"|"global"`, optional `args:record`.
- Request/identity: saved workflow name+scope are resolved by the agent; the command does not accept a name override result.
- CAS: none.
- Guards/ACK: capability missing → `fault.command.capabilityUnsupported`; rejection prefix `fault.command.savedWorkflowStartRejected.` with `invalid_name/not_found/invalid_args/compile_failed/session_busy/start_failed`; accepted result links the synthesized launch row/run card.
- Owner: `app.startSavedWorkflow` → dynamic workflow port/run service; not a chat-composed prompt.
- Persistence/cleanup: new run/journal and tool call row; failure creates no extra run; args/definition resolved before submit.
- Fixtures/gaps: no handler test. Need scope/args/compile/session-busy and result linkage fixtures.

### CMD-amendWorkflowRunSettings amendWorkflowRunSettings

- Registry: v4Commands; key: amendWorkflowRunSettings; task: ND30; scenario: SC-CMD-33.
- Handler: `amendWorkflowRunSettings` in [interaction-background.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/interaction-background.ts); group G-WORKFLOW. Related ND29.
- Wire: `v4/command`; ACK result `{type:"amendWorkflowRunSettings", runId, toolCallId, supersededRunId?}`. No CAS.
- Params: `workId` (≡ runId), optional `subagentModel:string|null`, optional `maxConcurrency:int>=1|null`; omitted = keep, null = default, value = set.
- Request/identity: run id; new run result is the linkage identity.
- CAS: none; run status/script/compiled boundary are guards.
- Guards/ACK: capability missing → `fault.command.capabilityUnsupported`; rejection prefix `fault.command.workflowRunSettingsRejected.` with `not_found/not_configurable/unchanged/script_missing/model_unavailable/compile_failed/missing_boundaries/start_failed`; preflight rejection leaves the old run running.
- Owner: `app.amendWorkflowRunSettings` → workflow port; new run starts only after all preflight.
- Persistence/cleanup: old run/journal retained when rejected; successful amend creates a superseding run and returns its linkage; detail pane closure does not stop runs.
- Fixtures/gaps: no handler test. Need three-state settings, model unavailable, missing boundaries, and old-run-survives fixtures.

### CMD-renameSession renameSession

- Registry: v4Commands; key: renameSession; task: ND09; scenario: SC-CMD-34.
- Handler: `renameSession` in [session-mgmt.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/session-mgmt.ts); group G-LIFECYCLE. Related ND10/ND19.
- Wire: `v4/command`; no result. No CAS.
- Params: `title:string` (schema does not trim; runtime applies product rules).
- Request/identity: `sessionId` required; `traceContext` is the session root trace, not a new trace.
- CAS: none.
- Guards/ACK: runtime capability failure → failed; custom title is sticky and blocks later auto-title; event `SessionTitleUpdated` updates projection.
- Owner: `runtime.setCustomSessionTitle`.
- Persistence/cleanup: session title metadata durable (`titleSource:"custom"`); no other session changes; no legacy broadcast.
- Fixtures/gaps: no handler test. Need auto-title-after-custom fixture and identity non-change assertion.

### CMD-deleteSession deleteSession

- Registry: v4Commands; key: deleteSession; task: ND09; scenario: SC-CMD-35.
- Handler: `deleteSession` in [session-mgmt.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/session-mgmt.ts); group G-LIFECYCLE. Related ND38.
- Wire: `v4/command`; payload `{}`; no result. No CAS.
- Params: none.
- Request/identity: session must be resident (`requireRecord`); history is retained.
- CAS: none.
- Guards/ACK: `host.closeSession` missing → failed (no silent success); close order is unsubscribe → `app.close()` → `gateway.disposeSession` → registry delete.
- Owner: `host.closeSession` / `closeSessionRecord`.
- Persistence/cleanup: runtime/subscriptions/registry released; transcript/history retained and cold-queryable; `disposeSession` does **not** clear CommandInbox (`clearCommandInbox:false`), which is a cleanup gap relative to resident deactivation.
- Fixtures/gaps: no handler test; `sessionPurge.test.ts` covers adapter purge, not this command. Need close/resource/transcript-retained and inbox-cleanup fixture.

### CMD-purgeSession purgeSession

- Registry: v4Commands; key: purgeSession; task: ND38; scenario: SC-CMD-36.
- Handler: `purgeSession` in [session-mgmt.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/session-mgmt.ts); group G-LIFECYCLE. Related ND06.
- Wire: `v4/command`; payload `{}`; no result. No CAS.
- Params: none.
- Request/identity: `sessionId` must be non-null; `PERSISTED_DATA_COMMANDS` exempts it from resident session existence, so archived history can be purged.
- CAS: none.
- Guards/ACK: explicit user confirmation is in Host/UI, not payload; capability missing → failed; null sessionId → session-not-found error. No downgrade to close.
- Owner: `host.purgeSession` → `closeSessionRecord` + `sessionStore.purgeSession` + `purgeSessionDataDirs`.
- Persistence/cleanup: irreversible deletion of session rows/messages/artifacts; close happens before delete; other sessions retained; confirmation failure must produce no side effect.
- Fixtures/gaps: adapter `sessionPurge.test.ts` exists; command-level ACK/confirmation and resident-vs-archived are gaps.

### CMD-discardSharedContext discardSharedContext

- Registry: v4Commands; key: discardSharedContext; task: ND19; scenario: SC-CMD-37.
- Handler: `discardSharedContext` in [session-mgmt.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/commands/handlers/session-mgmt.ts); group G-LIFECYCLE. Related ND19.
- Wire: `v4/command`; no result. No CAS; payload `.strict()`.
- Params: `contextId:trim.min(1)`.
- Request/identity: session-scoped pending imported context; `contextId` is not a message id.
- CAS: none.
- Guards/ACK: no session/capability → failed; `transitionSharedContextImport(pending→discarded)` false → `fault.command.inputRejected`; already reserved/committed is not pending and is rejected. Selection side chat restriction applies.
- Owner: `host.discardSharedContext` → session store entry + gateway `updateSharedContextImport`.
- Persistence/cleanup: only pending durable state becomes discarded; injected messages are not deleted; other sessions/contexts untouched.
- Fixtures/gaps: no handler test. Need pending/reserved/committed/cross-session fixtures.

## 6. 正式验收场景

共用 setup：合成 workspace、session、固定 `commandId/clientId`、可观察的 App/Core/storage adapter 与 V4 gateway；不使用生产数据。UI 发起项需保存真实原生输入、焦点和覆盖层证据；protocol-only 不能放行 UI。所有 accepted 场景还要断言重复 key 不二次执行、错误不污染其它 scope。CAS 项参数化缺 revision、stale revision；5 个 row 项再覆盖缺/stale epoch 与 row/entity mismatch。

### SC-CMD-01 createSession draft, config, first input, and idempotency

- Setup: synthetic workspace; draft/default mode; variants with no `firstInput`, valid `firstInput`, attachment-only `firstInput`, sparse `config`, and failing config/first input.
- Action: submit `createSession` with `workspaceId`, optional `firstInput`/`config`/`mcpServers`/`offPeakToolEnabled`/`dynamicWorkflowEnabled`; retry the same `commandId`; also send a non-null `sessionId` variant.
- Assertions: empty first input rejected before record creation; no first input leaves a deferred draft; config applies before first input and config failure only warns; ACK result carries the created `sessionId`; duplicate returns the same session; first-input failure and record creation are separate facts; non-null sessionId behavior is explicit and documented.
- Required evidence: `v4/command` request/ACK, record creation count, session entry/transcript, first-input cancel fact, native submission trace.
- Status: planned.

### SC-CMD-02 sendText busy delivery, held choice, and frozen intent

- Setup: idle/running/guide/held sessions; attachment-only input; frozen model/mode/plan; mobile concurrent queue changes; Host-injected automation/off-peak/bot sources.
- Action: submit `sendText` with parameterized `requestedDelivery`, `heldQueueDisposition`, `expectedHeldQueueItemIds`, `context_refs`, `modelExecution`, `automationId`/`offPeakTaskId`/`offPeakRunType`, `botDeliveryTarget`, `toolDisallowlist`; include empty text, empty attachments, and stale expected IDs branches.
- Assertions: empty input rejected; held choice without disposition rejected; stale expected IDs do not clear the queue; startNow acquires the lease and does not create a transient queue item; busy input keeps the frozen intent; guide-with-attachments falls back without claiming guide; ACK delivery reflects Core admission, not requested text; sourceCommandId is authoritative; no second accepted queue.
- Required evidence: admission/lease/event trace, `session_input` ledger, transcript/queue projection, Host trusted-source context, native submit/restore trace.
- Status: planned.

### SC-CMD-03 createSelectionSideSession inheritance and parent isolation

- Setup: running parent with stable persisted config; two different commandIds; same-key retry; with/without `firstInput` and model override.
- Action: submit `createSelectionSideSession` on the parent; retry same key; submit a different key; send first input.
- Assertions: parent turn/queue unchanged; child inherits parent config; only the child selection is overridden; first input lands only in the child; same key yields the same child, different keys may yield multiple children; failure does not mutate the parent.
- Required evidence: child bundle/provenance, parent/child events, ACK, native side-chat trace.
- Status: planned.

### SC-CMD-04 sendGoalCommand queue, replace, and Plan exclusivity

- Setup: idle/busy/held goal sessions; Plan enabled; existing target; held queue with expected IDs.
- Action: submit `sendGoalCommand` with text/displayText and parameterized Plan/held fields; retry same key.
- Assertions: empty objective rejected; Plan+Goal rejected before target write; busy input becomes a typed `sendGoalCommand` queue item; idle/held applies the held guard and replaces the existing target; continuation is not part of the ACK; duplicate does not duplicate continuation.
- Required evidence: target store, typed queue intent, ACK/events, native goal UI, continuation controller cleanup.
- Status: planned.

### SC-CMD-05 stop target fencing and queue hold

- Setup: old foreground A finished and new B started; variants with verifier/compact/goal controller; expected token A/B/absent.
- Action: submit `stop` with each expected token branch.
- Assertions: stale A token yields `noop/guard.stopTargetChanged` and B remains alive; matching stop aborts the right execution, holds the queue, and pauses the active goal; no token uses the legacy controller fallback; unrelated tasks are not killed.
- Required evidence: execution ids, abort/target/queue events, ACK status, native Stop input.
- Status: planned.

### SC-CMD-06 compact FIFO, lock, and restart fact

- Setup: idle, busy, held, queued typed compact, and `restoreWarning` sessions.
- Action: submit `compact`; stop/fail during compact; submit again while active; retry same key.
- Assertions: duplicate lock rejection; busy/held enqueues one typed compact, not a text prompt; idle registers a stoppable controller; failure/stop holds the following queue; timeline fact is written for success/failure/cancel; controller and lease are released by identity; restart query does not replay it.
- Required evidence: input/timeline ledger, compact lifecycle events, controller/lease counters, native entry.
- Status: planned.

### SC-CMD-07 forkAssistant stable boundary, no parent mutation

- Setup: running parent with a stable old turn and an unstable latest turn; wrong entity and stale epoch branches.
- Action: submit `forkAssistant` for a stable, middle, wrong-entity, and stale target; retry same key.
- Assertions: only the stable last segment forks; parent is not stopped; workspace and queue are not copied; child sourceCommandId is durable; duplicate returns the same child; a child runtime start failure after bundle commit does not flip the parent ACK.
- Required evidence: resolver target/boundary, child bundle/fact, parent events, disk before/after, ACK.
- Status: planned.

### SC-CMD-08 applyFileRewind files-only safety

- Setup: multi-segment same turn with safe/unsafe/ignored files and a concurrent disk write.
- Action: submit `applyFileRewind` for safe, unsafe, conflicting, and stale-revision targets.
- Assertions: all turn files are restored or `applied=false`; conversation branch is untouched; unsafe/conflict does not overwrite newer files; stale CAS has no side effect; result must be inspected.
- Required evidence: preview/result, real file hashes, conversation root, ACK/guard, native action.
- Status: planned.

### SC-CMD-09 editUserQuery latest-only, preserve vs rewind

- Setup: latest real user and older user rows; running turn; attachments default/`[]`; preserve/rewind modes; unsafe/ignored/no-safe/apply-conflict files.
- Action: submit `editUserQuery` with parameterized `workspaceMode`, attachments, and newText; include blocked branches.
- Assertions: latest-only; attachment validation happens before truncation; preserve cuts only the branch; rewind commits files and branch cut atomically; blocked returns accepted with reason/preview and no half commit; canonical kind/config is preserved; no child session.
- Required evidence: canonical intent, branch root, file transaction/rollback, ACK.result, native edit trace.
- Status: planned.

### SC-CMD-10 retryTurn frozen original intent

- Setup: latest and older assistant rows; original canonical goal/normal prompt with attachments/model/provenance.
- Action: submit `retryTurn` for latest, older, wrong-entity, and stale targets; retry same key.
- Assertions: latest-only; original intent is frozen before rewind; visible summary text is never used as prompt; goal-kind retry uses `applyGoalCommand`; older/stale targets do not truncate; duplicate does not resend twice.
- Required evidence: canonical input, transcript root, event order, ACK, native retry.
- Status: planned.

### SC-CMD-11 setAssistantFeedback durable-first projection

- Setup: assistant entity, wrong row kind, stale epoch, and injected persistence failure.
- Action: submit `setAssistantFeedback` with like/dislike/null; retry.
- Assertions: transcript metadata is written before projection; failure does not show a false saved state; null clears feedback; no external upload; stale/wrong-entity rejected before write.
- Required evidence: transcript metadata, same-entity projection, ACK, native feedback interaction.
- Status: planned.

### SC-CMD-12 sendQueuedNow promotion transaction

- Setup: ordinary/goal/compact queue items; active turn; reservation/lease conflict; start/remove failure injection; auto-drain path.
- Action: submit `sendQueuedNow` with each item kind and failure branch.
- Assertions: full intent is read; reserve/lease/cancel-run/stop/start/remove order holds; source attachments/config/provenance are preserved; pre-start failure rolls back in place; post-start remove failure keeps promoting and does not re-run; auto-drain uses idle-only and bypasses inbox only for the already-admitted head.
- Required evidence: reservation/lease trace, queue/input ledger, abort/events, fault injection, native immediate-send.
- Status: planned.

### SC-CMD-13 editQueueItem in-place and compact rejection

- Setup: ordinary, compact, and missing queue items; stale revision.
- Action: submit `editQueueItem` for each.
- Assertions: same-id in-place edit preserves attachments/config/source; compact rejected with `guard.queueItemNotEditable`; missing item is warn+accepted (not a noop ACK); stale revision has no write.
- Required evidence: queue reducer before/after, ACK, native queue edit.
- Status: planned.

### SC-CMD-14 reorderQueueItem order and missing target

- Setup: three queue items; missing target; `null` before id; stale revision.
- Action: submit `reorderQueueItem` with a specific before item, `null`, missing id, and stale revision.
- Assertions: order matches before/tail; missing target changes nothing but returns accepted; stale revision has no side effect; no new intent is created.
- Required evidence: queue order/IDs, ACK, native drag/reorder trace.
- Status: planned.

### SC-CMD-15 deleteQueueItem concurrent drain

- Setup: queued, reserved, and consumed items; concurrent mobile delete/drain.
- Action: submit `deleteQueueItem` for each; repeat same key.
- Assertions: only unconsumed queue facts are removed; missing item yields `noop/queue.itemMissing`; consumed text is not restored to the composer; duplicate does not delete twice.
- Required evidence: runtime queue, cancel/disposition events, ACK, native withdraw/delete.
- Status: planned.

### SC-CMD-16 setAutoDrain busy-arm vs idle-promote

- Setup: held idle queue and busy queued session; ready hook observation.
- Action: submit `setAutoDrain(false)` then `setAutoDrain(true)` in both states.
- Assertions: false only holds; true arms when busy and promotes once when idle; no UI timer or second queue; promotion uses `sendQueuedNow` semantics; stop/compact failure writes false.
- Required evidence: ready/lease/admission events, queue/source IDs, ACK, native toggle.
- Status: planned.

### SC-CMD-17 resolveInteraction first-wins and full access

- Setup: same permission/question/elicitation/plan request answered by two clients; full-access interaction; unknown id.
- Action: submit `resolveInteraction` with option/freeText/action/content/full-access branches and a late duplicate.
- Assertions: first answer wins; multi-question content/annotations are preserved; late/unknown is accepted and harmless; full access requires same session and capability and writes execution state before answering; wrong scope fails.
- Required evidence: broker deferred/permission state, interaction events, ACK, native multi-question/approval trace.
- Status: planned.

### SC-CMD-18 respondWorkspaceHookReview exact trust

- Setup: flow target with full identity/run/digest/generation; changed declarations; damaged store; wrong session.
- Action: submit `respondWorkspaceHookReview` with exact item ids, duplicates, and stale target.
- Assertions: only current snapshot items are trusted; duplicates/stale/wrong-session rejected; damaged store fails closed; no partial trust.
- Required evidence: review snapshot, trust store, controller guard, ACK, native review.
- Status: planned.

### SC-CMD-19 toggleWorkspaceHookReviewItem no implicit trust

- Setup: editable/read-only item; stale generation; current flow.
- Action: submit `toggleWorkspaceHookReviewItem` with enabled true/false and stale/readonly branches.
- Assertions: only the specified declaration changes; toggling enabled never trusts; readonly/stale rejected; other items unchanged.
- Required evidence: controller result, declaration file/digest, trust state, ACK, native toggle.
- Status: planned.

### SC-CMD-20 revokeWorkspaceHookTrust scope isolation

- Setup: flow and non-flow targets; trusted declaration; other workspace identity.
- Action: submit `revokeWorkspaceHookTrust` with both target shapes, duplicate digests, and cross-identity branch.
- Assertions: specified trust is revoked persistently; next execution cannot reuse the old digest; another identity cannot revoke; duplicates rejected.
- Required evidence: trust before/after, runtime execution gate, snapshot/ACK, native revoke.
- Status: planned.

### SC-CMD-21 requestWorkspaceHookReview open-or-reuse

- Setup: pending items, no pending items, existing active flow.
- Action: submit `requestWorkspaceHookReview` twice; include wrong bundle/identity.
- Assertions: only one active flow is opened or reused; no pending is a safe no-op; mismatch fails closed; no inline trust.
- Required evidence: flow IDs/count, supervisor lifecycle, ACK, native “go review”.
- Status: planned.

### SC-CMD-22 snoozeInteractionAutoResolution first action only

- Setup: askUserQuestion with auto-resolution countdown; first action, repeat, late, non-ask interaction.
- Action: submit `snoozeInteractionAutoResolution` in each branch.
- Assertions: first call permanently stops this countdown; repeat/late does not restart; request is not answered; non-ask interaction is harmless.
- Required evidence: timer/deferred counters, interaction lifecycle, ACK, native first input action.
- Status: planned.

### SC-CMD-23 switchModelConfig serialization and noop

- Setup: current provider in registry, missing provider, same model/thought, explicit valid pin, concurrent mutations.
- Action: submit `switchModelConfig` and concurrent registry changes.
- Assertions: CAS/serial previous is correct; same value yields `noop/config.unchanged`; explicit pin is saved; missing provider fails without credentials snapshot; `ModelSelected` matches the session selection.
- Required evidence: registry/selection, mutation order, ModelSelected, ACK, native model picker.
- Status: planned.

### SC-CMD-24 switchCollaborationMode mode and Plan

- Setup: build/yolo/plan states; same mode with Plan enabled/disabled.
- Action: submit `switchCollaborationMode` for build/edit/plan/yolo, same value, Plan-enabled, and auto.
- Assertions: auto rejected; same mode + Plan off is noop; same mode + Plan on is not noop; one `SessionModeChanged`; no second event.
- Required evidence: execution state/session entry, SessionModeChanged, ACK, native mode control.
- Status: planned.

### SC-CMD-25 setFollowupMode future routing only

- Setup: frozen queue intent; busy/idle session.
- Action: submit `setFollowupMode` queue→guide and guide→queue.
- Assertions: only future session routing changes; existing intents are not reinterpreted; this command's override is not persisted as the old command's delivery.
- Required evidence: session entry, routing/queue intent, ACK, native followup control.
- Status: planned.

### SC-CMD-26 setOrchestration schema and next-turn effect

- Setup: active run A; empty team; over-limit concurrency; next-turn observation.
- Action: submit `setOrchestration` enabled false/true with team/concurrency branches.
- Assertions: schema fail-closed; A unchanged; next turn uses the new config; tool registrations/session entry/service lifecycle agree.
- Required evidence: runtime config, tool registrations, run generation, ACK, native team UI.
- Status: planned.

### SC-CMD-27 cancelOrchestrationRun scoped fencing

- Setup: active A/B, ended run, unknown run, no capability, late generation.
- Action: submit `cancelOrchestrationRun(A)` and the other branches.
- Assertions: only A is cancelled; main turn/B continue; journal/artifacts retained; late generation does not write a new run; unknown/capability errors are explicit.
- Required evidence: RunStore fencing, journal, events, ACK, native cancel.
- Status: planned.

### SC-CMD-28 pauseGoal target-first abort

- Setup: active/paused/no target; active controller.
- Action: submit `pauseGoal`.
- Assertions: target is paused before abort; no target is a no-change accepted; it is not a generic queue hold; queue semantics unchanged.
- Required evidence: target store, abort order, queue before/after, ACK, native goal pause.
- Status: planned.

### SC-CMD-29 resumeGoal guards and one continuation

- Setup: paused goal, busy turn, Plan active, no target.
- Action: submit `resumeGoal` in each branch.
- Assertions: busy/Plan checks precede active write; no target is a no-change accepted; one continuation; controller/lease cleaned in `finally`.
- Required evidence: target/events/controller, ACK, native resume.
- Status: planned.

### SC-CMD-30 cancelBackgroundWork authority reason

- Setup: running, terminal, missing, and non-cancellable background work.
- Action: submit `cancelBackgroundWork` for each; close the pane.
- Assertions: only real cancellations are accepted; Core reason is propagated as the fault code; UI “running” does not fake success; pane close does not cancel.
- Required evidence: Core cancel result, work/journal lifecycle, ACK, native work cancel.
- Status: planned.

### SC-CMD-31 resumeWorkflowRun resumable set

- Setup: cancelled, Interrupted, superseded, running, script missing/mismatch, compile failure.
- Action: submit `resumeWorkflowRun` for each.
- Assertions: only the resumable set succeeds; same runId; script/status preflight prevents duplicate starts; old journal/cache retained; compile diagnostics bounded.
- Required evidence: resume port result, journal/status/script digest, ACK, native resume.
- Status: planned.

### SC-CMD-32 startSavedWorkflow dedicated launch

- Setup: project/global saved scripts; invalid name/args; compile failure; busy session.
- Action: submit `startSavedWorkflow` for each scope and failure branch.
- Assertions: no chat text bypass; rejection vocabulary exact; accepted `runId/toolCallId` links the launch; failure creates no extra run.
- Required evidence: parsed definition/args, compiler/submit, journal/tool row, ACK, native launcher.
- Status: planned.

### SC-CMD-33 amendWorkflowRunSettings three-state preflight

- Setup: running/terminal run; omitted/null/value settings; model unavailable; missing boundaries.
- Action: submit `amendWorkflowRunSettings` for each state and failure branch.
- Assertions: omitted/null/value preserved correctly; all preflight precedes stopping the old run; failure leaves the old run alive; success returns the new run and supersedes correctly.
- Required evidence: normalized caps/model, compile/preflight, old/new journal/cache, ACK, native settings dialog.
- Status: planned.

### SC-CMD-34 renameSession custom title stickiness

- Setup: auto-titled session; later auto-title attempt.
- Action: submit `renameSession`, then allow auto-title.
- Assertions: custom title persists and blocks auto-title; identity unchanged; `SessionTitleUpdated` occurs once; other sessions unchanged.
- Required evidence: session title metadata, SessionTitleUpdated, ACK, native rename.
- Status: planned.

### SC-CMD-35 deleteSession close retains history

- Setup: resident running session with persisted history.
- Action: submit `deleteSession`; query/cold-open afterward.
- Assertions: runtime/subscriptions/registry released; history remains cold-queryable; missing capability is not silent success; unrelated sessions unchanged.
- Required evidence: close order/resource counters, transcript existence, ACK, native close confirmation.
- Status: planned.

### SC-CMD-36 purgeSession confirmation and irreversible delete

- Setup: resident and archived sessions with exclusive artifacts; cancel confirmation branch.
- Action: submit `purgeSession` after explicit confirmation; also cancel before sending.
- Assertions: no side effect before confirmation; resident closes before delete; session rows/messages/artifacts are deleted; not downgraded to close; other sessions retained.
- Required evidence: native double confirmation, Host scope, close/delete IO trace, disk/database before-after, ACK.
- Status: planned.

### SC-CMD-37 discardSharedContext pending-only

- Setup: pending imported context, reserved, committed, nonexistent, other-session context.
- Action: submit `discardSharedContext` for each.
- Assertions: only pending becomes discarded; reserved/committed rejected with `fault.command.inputRejected`; old scope cannot clear a new draft; side-chat restriction applies.
- Required evidence: provenance/context store, projection, ACK, native discard-import.
- Status: planned.

## 7. 现有 fixture 与证据缺口

### 7.1 现有正式测试与可执行入口

本轮已执行 Core `orchestrationAdmission` 及 run/revision/input-policy、Bootstrap row-target/字节上界、UI 触发符/合成 ACK 的局部断言，实际文件与结果见 [validation.md](validation.md)。以下其余 fixture 仍为待执行参考；37 个 handler 的完整协议场景和 `SC-CMD-*` 不因此变为 passed。

- 运行时编排：`apps/zcode-cli/packages/core/test/orchestrationAdmission.test.ts`、`orchestrationCancellation.test.ts`、`orchestrationRestore.test.ts`。
- 输入触发与引用：`packages/ui/test/promptInputTriggers.test.ts`、`mentionMarkdown.test.ts`。
- 状态发送浏览器：`packages/ui/test/statusPanelSendAutoOpen.browser.test.ts`。
- 会话清理适配器：`apps/zcode-cli/packages/adapters/test/sessionPurge.test.ts`。
- 桌面回归 runner：`node scripts/test-desktop-regressions.mjs --list`（ND48 入口；不是 V4 命令单测）。
- 根工具链：`pnpm typecheck`、`pnpm lint`、`pnpm architecture:check --changed`。

### 7.2 已确认的源码接线结论

- 37 个 key 均有同名原生 handler，`supports` 全部命中；当前 `executeCommand` 不会回落到旧协议命令实现，未知类型走 `V4CommandNotImplementedError`。
- `createSession`、`sendText`、`createSelectionSideSession` 的首条输入共用 `startPromptTurn` → `app.sendInput` 路径；创建与发送是分阶段事实。
- 5 个 row 命令共用 resolver，但语义不同：fork 只复制会话、applyFileRewind 只改文件、editUserQuery 可组合文件+分支、retryTurn 重发 canonical intent、feedback 只写 metadata。
- `stop`、`sendQueuedNow`、`compact`、goal 续跑分别有独立 controller/lease/cleanup；不存在统一“关闭即 kill”或第二 accepted 队列。
- `setOrchestration`/`cancelOrchestrationRun`/`cancelBackgroundWork`/`resumeWorkflowRun`/`startSavedWorkflow`/`amendWorkflowRunSettings` 均直驱 app/Core 端口；能力缺席统一 `fault.command.capabilityUnsupported`。
- 外部命令的唯一 accepted owner 是 CommandInbox；内部 auto-drain 只消费已 admitted 队首并保留原 sourceCommandId。

### 7.3 需要后续补证的缺口

- 没有针对 37 个 handler 的 bootstrap 协议测试；现有测试集中在 UI、core 编排和适配器，不能证明命令信封、CAS、ACK 或持久化。
- `createSession` 的 `sessionId` 非 null 没有显式拒绝路径；需要决定是否在 inbox 或 schema 收口。
- gateway 未注入 `CommandInbox.guard`，`proto.alreadyResolved` 和 `proto.missingBaseRevision` 在当前路径不可观察；旧账本的相关表述需修正。
- `setAssistantFeedback` 缺能力时抛普通 Error，ACK reasonCode 实际是 `fault.command.executionFailed`，不是独立 fault code。
- `editQueueItem`/`reorderQueueItem` 未命中返回 accepted，`deleteQueueItem` 返回 noop；需要产品确认这是有意的不对称。
- `deleteSession`/`purgeSession` 的 `disposeSession` 不清 CommandInbox；需要补 resident 回收或关闭后的 `clearSession` 证据。
- `resolveInteraction` 的 `resolvedBy` ACK 结果分支没有当前 producer；只能按旧解码兼容处理。
- `sendText` 的 `requestedDelivery=guide` 不会让 ACK 必带 guide；需要原生 UI 对 `inputAccepted.delivery` 与 `inputRouting.mode` 的对账证据。
- 附件 adopt 不是 V4 wire 方法：它是 Desktop transfer service 的 `adopt(operationId)`，在 send ACK 后把 staging 记录标记为 adopted 并删除；协议身份仍是 `AttachmentRef`。需要明确“已归 session 的 ref 不得二次上传”的跨层 fixture。
- 所有场景仍需真实执行；原生 MyGo/Go 实现、真实 Input Method、PTY、跨平台和性能证据不属于 ND00 的纯合同交付，继续由 ND01–ND49 负责。

传输侧（subscribe/query/ACK→activate、附件 begin/chunk/commit/abort/read/range、连接流控）见 [命令传输账本](commands-transport.md)。
