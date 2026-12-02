# ND20 模型意图、模式、目标、状态与子代理

**状态：已完成（2026-12-02，模型/思考/模式/Plan/followup 意图、目标命令与状态面板、子代理查看/停止竖切）。**
本记录对应 [reconstruction-tasks.md](../reconstruction-tasks.md) 的 ND20。依赖 ND15–ND19。

## 1. 取证结论

| 事实 | 证据 |
| --- | --- |
| provider/model/thought 属于**下一次提交意图**；点击只改 renderer 草稿，真正开跑时由 CLI/Core 更新 Session Selection | `SessionPane.handleSelectModel`（“Composer 选择表达下一次提交”）、`composerSubmissionConfig.ts` |
| 模式与 Plan 是两个维度：mode ∈ build/edit/yolo/auto；`plan` 只在旧格式读取边界出现，提交时归一为 `build + planEnabled=true` | `execution-state.ts` `resolveExecutionState`、`composerSubmissionConfig.ts` |
| followupMode（queue/guide）是会话行为设置，走 `setFollowupMode` CAS，不随单次提交覆盖 | `SessionPane` followup 同步、`command.ts` `setFollowupMode` |
| Office/Coding 界面模式是全局展示维度，不改变 permission/submission mode | `hooks/useInterfaceMode.ts`、`store/index.ts` `interfaceMode` |
| 目标用 `sendGoalCommand`；`/goal|/target` 解析出 objective，`/goal resume` 走 `resumeGoal`；`pause`/`clear`/`show` 当前不支持 | `v4/slashCommands.ts`、`SessionPane.dispatchSlashCommand` |
| `pauseGoal`/`resumeGoal` 是 CAS 命令，受 `availability.pauseGoal/resumeGoal` 约束 | `command.ts` `COMMANDS_REQUIRING_BASE_REVISION`、`snapshot.ts` `sessionActionAvailabilitySchema` |
| goal 状态闭集：active/paused/verifying/verified/notSatisfied/failed；含 objective/iteration/verifications/iterations/耗时起点 | `snapshot.ts` `goalStateSchema` |
| plan 状态是 `items[{id,content,status}]`，顺序由投影权威，不按状态重排 | `snapshot.ts` `planStateSchema`、`conversationStatusPanelModel.ts` |
| 停止只用投影 `control.activeWorks[].foregroundExecutionId` 作为 `expectedForegroundExecutionId`，迟到 Stop 不得误杀后续 run | `SessionPane.handleStop`、`command.ts` `stop` |
| 子代理运行态属于 conversation 权威投影：running 行带 childSessionId/agentId/status；ended 只给总数 | `snapshot.ts` `subagentProjectionStateSchema` |
| 子代理 Stop 句柄：优先匹配唯一 childSessionId 的 running background work，否则回退该行 `agentId`；身份缺失/重复时不显示 Stop | `conversationStatusPanelModel.ts`、`ConversationStatusPanel.tsx` |
| 子代理 child 面板是只读时间线，不提供用户 composer；SendMessage 是 agent 工具（`tool-identity.ts`），不是 UI 命令 | `SubagentSessionSidePane.tsx`、`tool-identity.ts` |
| 状态面板只在“已接纳发送 + 目标会话投影出现任一自动分区”时自动打开；关闭面板不停止任务 | `statusPanelSendAutoOpen.ts` |
| 上下文用量来自 `usage.contextWindow.usedTokens/maxTokens`；速度/余额/配额提示依赖设置与计费数据，不属于会话投影 | `snapshot.ts` `sessionUsageStateSchema` |

## 2. 交付范围

### 模型、思考、模式与 Plan

- `contracts/session_status.go`：会话配置/目标/计划/子代理/用量/可用性的严格解码模型。
- `contracts/command_intent.go`：提交意图新增 `ResolveSubmissionIntent` 规则：
  - `mode=plan` → `build` 且 `planEnabled=true`；
  - build/edit/yolo 且未显式 plan → `planEnabled=false`；
  - 不读取运行中配置。
- `contracts/session_control_command.go`：`sendGoalCommand`、`switchModelConfig`、`switchCollaborationMode`、`pauseGoal`、`resumeGoal`、`cancelBackgroundWork` 的 payload 与命令类型注册。
- `app/session_controls.go`：
  - `SendGoal`、`Stop`、`PauseGoal`、`ResumeGoal`、`SwitchModelConfig`、`SwitchCollaborationMode`、`CancelBackgroundWork`；
  - `Stop` 从当前投影 `ActiveWorks` 取 foregroundExecutionId；`CanStop` 为 false 时本地拒绝；
  - `pauseGoal`/`resumeGoal`/`switchModelConfig`/`switchCollaborationMode` 走 CAS；可用性不允许时本地拒绝。
- `ui/workbench/composer_controls.go`：
  - 展示运行中配置（provider/model/thought）与草稿意图（模型/思考/模式/Plan）；
  - 思考档位来自 `config.thoughtLevels`；模型选择只写草稿；
  - 模式选择 build/edit/yolo + Plan 开关，提交时归一；
  - followupMode 选择发 `setFollowupMode` CAS；
  - stop 按钮只在 `canStop` 时出现，Esc/按钮同一条路径。
- 侧聊后续发送：草稿未绑定模型时回退到 child 投影的 `config.provider/model/thought`，仍无则如实提示，不伪造默认模型。

### 目标与状态面板

- `/goal`、`/target`、`/goal resume`、`/goal replace <text>` 解析；空目标与不支持动作本地提示。
- `ui/workbench/status_panel.go`：
  - 分区：目标（状态、迭代、用时、验证结果、暂停/恢复）、计划（Todo 列表）、智能体（running 子代理）、用量（上下文 token）。
  - 分区可折叠；自动打开由“接纳发送 + 首次出现自动分区”触发，关闭只影响视图。
  - 打开/关闭状态按 pane+session 隔离，不写回业务状态。

### 子代理

- 时间线子代理行展示运行/终态与摘要；新增「查看子会话」「停止」。
- 右侧 `subagent-session` 标签渲染只读 child 时间线；`subagent-directory` 标签展示 running 列表、ended 总数与打开入口。
- 打开/关闭侧栏不停止子代理；停止只发 `cancelBackgroundWork {workId}`。

### 界面模式与提交模式

- 原生暂不提供 Office 界面；`contracts/interface_mode.go` 只固定“界面模式不进入命令 payload”的归一规则。
- 插件/Git 等入口在对应任务（ND22/ND31）接线前保持隐藏，不因提交模式或 Plan 开关改变显隐。

## 3. 所有者与事件顺序

```mermaid
flowchart LR
  Draft["app.DraftController<br/>下一次提交意图"]
  Cmd["app.SessionCommandController<br/>命令/账本/CAS"]
  Proj["ConversationProjection<br/>config/goal/plan/subagents/usage"]
  Panel["workbench status panel<br/>只读 + 本地折叠态"]
  Host["窗口 Host"]

  Draft -->|sendText/sendGoal 冻结意图| Cmd
  Cmd -->|命令| Host
  Host -->|snapshot/delta| Proj
  Proj -->|config/goal/plan/subagents/usage| Panel
  Cmd -->|CAS pause/resume/switch/followup| Host
  Panel -->|stop expectedForegroundExecutionId| Cmd
```

```mermaid
sequenceDiagram
  participant U as 用户
  participant C as Composer
  participant D as DraftController
  participant S as SessionCommandController
  participant H as Host
  participant P as ConversationProjection

  U->>C: 选择模型/思考/模式/Plan
  C->>D: 只写草稿意图
  U->>C: 发送
  C->>D: 冻结本次 Submission（plan→build+planEnabled）
  C->>S: sendText / sendGoalCommand
  S->>H: 命令（模型/模式随 payload）
  H-->>S: ACK accepted
  H-->>P: snapshot/delta
  P-->>C: 自动分区非空时打开状态面板
  U->>C: 停止
  C->>S: stop(expectedForegroundExecutionId)
  S->>H: stop
```

## 4. 验收

- 选择模型/思考/模式/Plan 不改写运行中会话配置；发送 payload 使用点击时冻结的值。
- `mode=plan` 提交为 `build + planEnabled=true`；build/edit/yolo 未开 Plan 时 `planEnabled=false`。
- followupMode 变更走 CAS；stale 时保留旧显示并提示重试。
- `/goal` 发起目标；`/goal resume`、暂停/恢复按钮按 availability 启用；关闭状态面板不停止任务。
- stop 携带当前 `foregroundExecutionId`；投影换代后迟到 stop 不携带旧执行 id。
- 子代理 Stop 只在身份唯一时出现；查看 child 只读；目录的 ended 数来自投影。
- 上下文用量只显示真实 `usage`；缺失时隐藏，不写 0。
- 模型/模式意图与 Git 提交模型（ND22）无共享状态。

## 5. 已知边界

- 速度、余额、配额提示依赖 ND31 设置/账户与计费数据，本任务不伪造。
- 模型目录（provider/model 列表）随 ND31/ND39；本任务允许编辑 provider/model 与思考档位，但不提供目录校验。
- ExitPlanMode 历史计划、会话计划分区与计划详情页随 ND29；本任务只展示当前 TodoWrite 计划。
- 子代理 ended 明细查询、SendMessage 消息面板随远端/详情任务；本任务只呈现投影事实。
- 真实 Host 端到端目标/停止/子代理证据随 ND48。
