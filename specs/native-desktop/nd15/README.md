# ND15 创建、发送、队列、指导与未知结果对账

**状态：已完成（2026-12-01，命令信封/ACK/查询合同、创建与首发分阶段 ACK、busy 投递与 held 队列处置、
队列命令、待对账账本与显式重放；最小会话投影订阅已落地，消息/队列界面随 ND16/ND17）。**

本记录对应 [reconstruction-tasks.md](../reconstruction-tasks.md) 的 ND15。目标是在 ND05 wire、
ND08 窗口 Host、ND11–ND14 composer 之上打通真实会话的创建与发送：创建与首发分别处理 ACK，
提交时冻结模型/模式/plan 意图，按 CLI `inputRouting` 复刻 startNow/queue/guide 与 held 队列处置，
队列编辑/移除/重排/立即发送/autodrain 只调用既有 V4 命令，未知结果按 `commandId` 查询对账，
只有用户显式重发才使用新 `commandId`。

## 1. 取证结论

| 事实 | 证据 |
| --- | --- |
| 信封 = `commandId`（uuid v7，重试不变）+ `clientId` + `sessionId`（createSession 为 null）+ `type` + `payload` + `issuedAt`；`issuedAt` 只做遥测，不参与裁决 | `packages/shared/src/zcode-protocol-v4/command.ts` `commandEnvelopeSchema`、`packages/ui/src/v4/commandFactory.ts` |
| CAS 命令（队列五项、setFollowupMode、switchModelConfig 等）必须带 `baseRevision`；row-target 命令还要 `baseLogEpoch`。ND15 命令组中无 row-target | 同上 `COMMANDS_REQUIRING_BASE_REVISION`、`ROW_TARGETING_COMMANDS` |
| ACK 状态 = accepted/rejected/stale/duplicate/noop/failed；rejected/stale/noop/failed 必带 `reasonCode`；accepted 不承诺跨进程存活，最终以权威数据（`sourceCommandId`）为准 | 同上 `commandAckSchema` 注释 |
| duplicate 回放缓存结果；failed 是终态，不能被 duplicate 覆盖 | `apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/command-inbox.ts` `retryAck` |
| createSession 与 sendText 是两条命令；create 的 result 带 `sessionId` 与可选 `input.delivery/inputId`；空创建不带 firstInput 时仍是成功创建 | `commandResultSchema`、`SessionPane.tsx` 的 create→send 分支 |
| 同 session 的 admission 由 CLI `CommandInbox` 按 FIFO 串行；同 `commandId` 重试在 key/session gate 内合并到同一 final ACK | `command-inbox.ts` `keyGates`/`sessionGates`/`inFlight` |
| busy 路由：compacting 或 goal verifier → enqueue；running/prewarming → followupMode 为 guide 时 guide，否则 enqueue；completed + queue>0 + autoDrain=false → choice；其余 startNow | `apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/projection-state.ts` `computeInputRouting` |
| held（choice）下 sendText/sendGoalCommand 缺 `heldQueueDisposition` → `heldQueueDispositionRequired`；带 `expectedHeldQueueItemIds` 时必须与当前队列**完全一致**（无重复、数量相等、每项仍存在），否则 `guard.heldQueueConfirmationStale`；先校验再清空 | `commands/handlers/session-flow.ts` `applyHeldQueueDisposition` |
| `requestedDelivery=startNow` 先拿前台 promotion lease 并抢占当前轮，但仍执行 held 队列裁决，不能绕过用户确认 | 同上 `sendText` 的 `forceStartNow` 分支 |
| 提交的 `modelSelection`/`mode`/`planEnabled` 随命令固定进 canonical intent；CLI 只为缺省旧客户端从会话补值，之后 queue/guide 不再读可变会话 | `session-flow.ts` `resolveSubmittedExecutionState`/`inputIntentMetadata` |
| 队列五项命令都走 CAS；`deleteQueueItem` 未命中回 noop `queue.itemMissing`；compact 项不可编辑（`guard.queueItemNotEditable`）；`beforeQueueItemId=null` 表示移到队尾；`sendQueuedNow` 仅 running 可用，先 reserve 再 stop+promote；`setAutoDrain(true)` 在 idle 时立即提升队首 | `commands/handlers/queue.ts`、`ConversationQueuePanel.tsx` |
| pending 账本 TTL 24h，锚定首次登记、reload 不续期；accepted/duplicate 只清 recovery 不删条目；rejected/stale/noop 删除；`fault.command.queryUnavailable` 保留；`inputDiscardedOnRestart` 的 queue/guide 由 runtime 本地丢弃直接收口，startNow 才进入用户可操作恢复；查询返回 unknown 静默收口 | `packages/ui/src/v4/pendingCommandRegistry.ts` |
| 投影中的 queue item `sourceCommandId` 与 userInput row `sourceCommandId`、compact timeline marker 都是“命令已被权威接收”的证据，可直接结算本地账本 | 同上 `reconcileSnapshot` |
| 只有用户点“重发”才消费 replay，并用**新** commandId 重新提交；`createSession` 无 firstInput 不进入可重放账本 | `pendingCommandRegistry.consumeReplay`、`pendingCommandReplay.ts` |
| 未知结果查询按 `{sessionId, commandId}` 键、1..64 条一批；sessionId 为 null 只属于 createSession 全局桶 | `command.ts` `commandsQueryParamsSchema` |
| 原生已具备 V4 物理帧/逻辑帧编解码、CRC、分片重组与 subscribe→ACK→activate 屏障 | `apps/zcode-native/internal/transport/v4wire_*.go` |
| 原生已有 `sendConversationCommandV4`/`queryConversationCommandsV4` 的 Host 服务面 | `packages/services/src/zcode-agent/zcodeAgentService.ts` 同名方法 |

## 2. 范围

### 本轮交付

- 命令纯合同（contracts）：
  - `CommandEnvelope` 编解码：sessionId null、CAS 必带 baseRevision、createSession 与 session 命令
    的 sessionId 约束、issuedAt/ID 校验；拒绝空 payload 与非法 JSON。
  - ND15 命令 payload：createSession（workspaceId/firstInput/config）、sendText（text/attachments/
    requestedDelivery/heldQueueDisposition/expectedHeldQueueItemIds/modelSelection/mode/planEnabled）、
    sendGoalCommand（同一 held 面）、deleteQueueItem/editQueueItem/reorderQueueItem/sendQueuedNow/
    setAutoDrain/setFollowupMode、stop（expectedForegroundExecutionId）。
  - ACK/result/query 解析：六种状态、reasonCode 必带规则、createSession/inputAccepted/
    inputDisposition 结果、`"unknown"` 字面量、查询批上限 64。
  - 提交意图：`SubmissionIntent` 的冻结、校验与 payload 映射；`ModelSelection` 的
    provider/model/options.reasoningLevel 形状。
  - busy 投递：`ResolveDelivery` 复刻 `computeInputRouting` + 单次覆盖；held 处置与
    `expectedHeldQueueItemIds` 的严格集合校验（重复、数量、缺项都拒绝）。
  - 队列模型：`QueueItem`/`QueueState`、`Held` 判定、拖拽锚点计算（`beforeQueueItemId=null` 为队尾）。
  - 待对账账本：`PendingCommand`/`PendingReplay`、TTL 锚定、ACK/查询状态转移、
    `inputDiscardedOnRestart` 分类、create→session 重映射、从投影 `sourceCommandId` 结算。
- 端口与传输：
  - `ports.CommandGateway`：`SubmitCommand`、`QueryCommands`。
  - `transport.CommandClient`：映射 `zcode-agent.sendConversationCommandV4` 与
    `queryConversationCommandsV4`，只做形状与错误包装。
  - `ports.PendingCommandStore` + `platform.FilePendingCommandStore`：隔离用户数据根下原子持久化。
- 控制器（app）：
  - `SessionCommandController` 是窗口内命令提交与待对账账本的唯一 owner；按 workspace identity +
    session 隔离；`clientId` 每窗口稳定。
  - `Submit`：按目标是否已有 session 决定 createSession+sendText 两段式或单条 sendText；每条 ACK
    单独处理，create 成功但 send 未知时保留 sessionId 与待对账条目，不丢弃草稿、不自动换命令重发。
  - `Submit` 冻结 `SubmissionIntent` 后才构造 envelope；`requestedDelivery` 只有显式覆盖才携带。
  - 队列命令：delete/edit/reorder/sendQueuedNow/setAutoDrain/setFollowupMode，全部带当前
    `baseRevision`；stale 只回报，不做本地重放。
  - `Reconcile`：按 64 条一批查询 pending，unknown 静默收口，`queryUnavailable` 保留，
    discarded 分类进入恢复面；`Resend` 只能由显式用户动作触发并生成新 commandId。
  - `IngestSessionState`：接收会话投影的 revision/logEpoch/inputRouting/followup/queue/canStop，
    revision 单调、logEpoch 变化即换代替换；投影 `sourceCommandId` 结算账本。
- 界面（ui）与装配（cmd）：
  - composer Enter/按钮发送接入控制器；附件走 ND14 `PrepareForSend`，发送成功后才 adopt/清空。
  - 发送状态条显示新会话 id、delivery、拒绝原因与未知结果；held 确认条提供
    “清空队列并发送 / 保留队列并发送”，确认时重新冻结队列 id 集合。
  - 恢复条展示 restart 丢弃的 startNow 输入，提供显式“重发/忽略”，不自动重放。
  - 创建 accepted 后把 session 绑定到当前 pane；退出时关闭控制器与持久化循环。

### 延期登记

- 会话投影订阅的完整解码（snapshot/delta 全字段、行渲染）随 ND16/ND17；本轮只定义
  `SessionCommandState` 的输入面与结算规则，不伪造消息内容。
- 队列面板的可视化（drag、编辑、立即发送按钮）随 ND16 会话视图；本轮命令层与锚点计算已完成，
  UI 入口在会话页出现后接线。
- 审批/问答/elicitation/Plan 审批与 hook 信任随 ND16；sensitive replay 摘要不在本轮账本内。
- 断线重连后的 resync、手机端并发确认与 remote 暂存随 ND45；本轮以 `expectedHeldQueueItemIds`
  和 CAS stale 保证不重复执行。
- 自动标题、任务索引 liveStatus 刷新随 ND09 后续/ND16；创建成功后只绑定会话。

## 3. 所有者与事件顺序

```mermaid
flowchart LR
  UI["workbench composer"]
  Ctl["app.SessionCommandController<br/>提交/队列/待对账唯一 owner"]
  Draft["DraftController<br/>冻结提交文本"]
  Att["AttachmentController<br/>PrepareForSend/AdoptSent"]
  St["SessionCommandState<br/>revision/logEpoch/routing/queue"]
  P["ports.PendingCommandStore"]
  G["ports.CommandGateway"]
  Host["zcode-agent<br/>sendConversationCommandV4 / queryConversationCommandsV4"]

  UI --> Ctl
  Draft --> Ctl
  Att --> Ctl
  St --> Ctl
  Ctl --> P
  Ctl --> G
  G --> Host
  Ctl --> UI
```

```mermaid
sequenceDiagram
  participant U as 用户
  participant V as workbench
  participant C as SessionCommandController
  participant H as CommandGateway

  U->>V: Enter（附件已 ready）
  V->>C: Submit(冻结正文/意图/held 决策)
  alt 无 session
    C->>C: record pending(createSession)
    C->>H: createSession(commandId A)
    H-->>C: ACK A（accepted + sessionId）
    C->>C: pending 重映射到 sessionId
    alt firstInput 随 create
      C-->>V: Created(sessionId, delivery)
    else 空创建 + 首发
      C->>H: sendText(commandId B, sessionId)
      H-->>C: ACK B
      alt ACK 丢失/传输错误
        C->>C: 保留 B 为未知，禁止自动重发
        C-->>V: Unknown(commandId B)；草稿保留
      else accepted
        C-->>V: Accepted(delivery)
      end
    end
  else 已有 session
    C->>C: record pending(sendText)
    C->>H: sendText(commandId)
    H-->>C: ACK
    C-->>V: Accepted / Rejected / ConfirmationRequired / Unknown
  end
  Note over C,H: 重启后 Reconcile 按 commandId 查询；unknown 静默收口，<br/>startNow discarded 才显示恢复条；重发使用新 commandId
```

规则：

- 控制器是命令提交与 pending 账本的唯一 owner；UI 不持有 ACK、不自行生成 commandId、不在本地
  接纳 accepted 输入。
- 每次提交先落 pending 再发请求；传输错误与解析失败一律按“结果未知”处理，不推断成功或失败。
- createSession 与 sendText 的 ACK 分开处理；create 被拒绝时首发没有发生，草稿与附件保留。
- held 确认只校验用户看到的队列快照；投影变化后旧确认必须重新确认（stale）。
- 队列命令只用投影 revision；stale 不回退、不重试，等权威投影刷新。
- 重放边界：只有用户显式重发才消费 replay；自动路径永远不重发、不新建 session。

## 4. 分层与文件

| 层 | 文件 | 职责 |
| --- | --- | --- |
| contracts | `session_command.go` | 信封、ND15 payload、命令类型与 CAS 约束 |
| contracts | `command_ack.go` | ACK/result/commands query 解析与状态判定 |
| contracts | `command_intent.go` | 提交意图、delivery 路由、held 队列校验、队列模型/锚点 |
| contracts | `pending_command.go` | 待对账条目、重放策略、TTL、ACK/查询/投影结算 |
| ports | `command.go` | `CommandGateway`、`PendingCommandStore` |
| transport | `command_client.go` | `zcode-agent` V4 命令与查询方法映射 |
| platform | `pending_command_store.go` | 隔离根下原子持久化账本 |
| app | `session_command.go` | 控制器骨架、提交、create/send 两段式、状态摄入 |
| app | `session_command_queue.go` | 队列命令与 held 确认 |
| app | `session_command_reconcile.go` | pending 查询对账、恢复与显式重发 |
| ui | `workbench/draft.go` / `view.go` | 发送接线、状态条、held 确认条、恢复条 |
| cmd | `workbench.go` / `main.go` | 控制器、端口与退出装配 |

## 5. 验收

| 场景 | 期望 |
| --- | --- |
| 新会话首发 | create 与 send 分别 ACK；create accepted 后 sessionId 进入 pane；send 未知时草稿与附件保留 |
| 空创建 | 无 firstInput 的 createSession 成功，不误报首发成功；pending 条目不可重放 |
| 重复点击 | 同一提交只生成一个 commandId；重复调用不产生第二条命令 |
| busy queue/guide | 未覆盖投递时不携带 requestedDelivery；guide 由 CLI 决定，回退原因按 ACK 呈现 |
| 单次覆盖 | 仅显式 startNow 携带 requestedDelivery；held 队列裁决仍必须执行 |
| held 缺决策 | 拒绝并返回 confirmationRequired，不发送、不清队列 |
| held 过期确认 | expected ids 与当前队列不一致（增删、重复、数量变化）全部 stale，不发送 |
| held 清空/保留 | clear 只在集合校验通过后发送；keep 不动队列 |
| 队列命令 | delete/edit/reorder/sendQueuedNow/setAutoDrain/setFollowupMode 均带 baseRevision；stale 只回报 |
| 队列编辑冲突 | composer 非空/发送中时 UI 不发起撤回编辑；compact 项服务端拒绝 |
| 未知结果 | 传输错误/无法解析的 ACK 记为 unknown，禁止按 timeout 新建 session 或丢草稿 |
| 对账 | 查询按 64 条分批；unknown 静默收口；queryUnavailable 保留；discarded startNow 进入恢复面 |
| 重启恢复 | 账本从磁盘恢复且 TTL 不续期；只有用户重发才用新 commandId 重提 |
| 投影结算 | queue item/userInput row 的 sourceCommandId 与 create 重映射都会结算条目 |
| 并发确认 | 另一端增删队列后发送得到 stale，不把未确认项清空或执行 |
| 身份隔离 | 同路径不同 identity、不同 session 的 pending 与队列状态互不串线 |

## 6. 验证命令

```bash
pnpm native:test
pnpm native:vet
pnpm native:fmt-check
pnpm architecture:check --changed
pnpm typecheck
pnpm lint
```

## 7. 验证结果（2026-12-01）

- `pnpm native:test`：contracts/app/platform/transport（含既有 suites）全部通过。新增覆盖：
  - `contracts/session_command_test.go`：信封 null sessionId、CAS 缺失拒绝、命令/session 约束、
    payload 形状、ACK 必带 reasonCode、result/query unknown 解码、查询键与 64 条上限。
  - `contracts/command_intent_test.go`：intent 冻结与归一、routing→delivery、覆盖优先级、held 决策
    重复/缺项/数量不符、队列 anchor（含队尾）与不可变输入。
  - `contracts/pending_command_test.go`：TTL 锚定与过期、replay 判定（空创建不可重放）、
    accepted/rejected/failed/duplicate 转移、discarded 分类、create 重映射、查询 unknown 结算。
  - `app/session_command_test.go` / `session_command_submit_test.go`：create+send 两段式、空创建、
    send 未知保留草稿与 pending、重复提交、身份隔离、held 确认与 stale、队列 CAS 参数、stale ACK
    不重试、显式重发新 id、对账分批与状态摄入结算、单次 `requestedDelivery` 覆盖且不绕过 held。
  - `app/session_command_watch_test.go`：订阅帧摄入 revision/routing、无订阅端口静默降级。
  - `transport/command_client_test.go` / `projection_client_test.go`：方法名/参数形状、ACK/查询结果
    解析、非法信封不发起调用、订阅/退订参数、完整帧解码与 topic 过滤。
  - `transport/command_client_test.go`：方法名/参数形状、ACK/查询结果解析、非法信封不发起调用。
  - `platform/pending_command_store_test.go`：原子写入、不存在返回空、损坏文件报错。
  - `ui/workbench/session_command_test.go`：异步发送成功清空、未知结果保留草稿、held 确认条按钮、
    恢复条重发/忽略入口、Cmd/Ctrl+Enter 单次覆盖（由 sendText payload 测试覆盖）。
- `pnpm native:vet`、`pnpm native:fmt-check`：通过（gofmt: OK）。
- `pnpm architecture:check --changed`：0 violations；新增文件均在 400 行内
  （`session_command.go` 364、`session_command_submit.go` 290、`session_command_reconcile.go` 311、
  `session_command_queue.go` 129、`session_command_watch.go` 145、`command_ack.go`、`command_intent.go`、
  `conversation_projection.go`、`pending_command.go`、`workbench/session_command.go` 296、
  `workbench/session_command_panel.go` 168）。
- `pnpm typecheck`：通过；`pnpm lint`：0 errors，69 warnings（与既有基线一致）。
- 未执行：真实 Host 的 `sendConversationCommandV4` / `subscribeConversationV4` 端到端。本环境没有可用
  账户与真实会话 fixture，本轮以 Host 服务实现取证 + transport 参数/解码单测覆盖；真实链路证据需在
  ND16 会话页或 ND48 交互矩阵中补齐，不能用“主要功能完成”替代。
- 已交付：命令信封/ACK/查询合同、提交意图冻结、busy delivery 与 held 队列处置、队列命令组、
  pending 账本（TTL/对账/恢复/显式重发）、create/send 分阶段 ACK、会话投影最小帧订阅与结算、
  composer 发送接线、状态条/确认条/恢复条、首发 pane 绑定。
- 未交付：会话投影的完整 snapshot/delta 解码与消息渲染（ND16/ND17）；队列面板可视化（ND16）；
  审批与 sensitive replay（ND16）；远端/手机并发 resync 与暂存（ND45）；自动标题与 liveStatus
  刷新（ND09 后续/ND16）。
