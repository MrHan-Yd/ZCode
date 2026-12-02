# ND16 权限、提问、elicitation、Plan 审批与 Hook 信任

**状态：已完成（2026-12-02，交互投影、应答命令、权限/问答/elicitation/Plan 弹层与 Hook 软门禁/审查竖切）。**
本记录对应 [reconstruction-tasks.md](../reconstruction-tasks.md) 的 ND16。依赖 ND03/ND05/ND15；权威在
CLI broker，原生端只负责按原始 schema 展示请求、提交一次应答，并以会话投影的
`pendingInteractions` 作为唯一事实。

## 1. 取证结论

| 事实 | 证据 |
| --- | --- |
| 阻塞交互是会话投影的一等状态：`pendingInteractions: PendingInteraction[]`，`state.updated` 的 `patch.pendingInteractions` 为整键替换（非深合并） | `packages/shared/src/zcode-protocol-v4/snapshot.ts`、`delta.ts` |
| 三类交互：`permission`、`userInput`、`workspaceHookReview`；`kind` 必须等于 `payload.kind`；`workspaceHookReview` 禁止 `autoResolution`，且 interactionId 必须等于不可变 payload 的 interactionId | `snapshot.ts` `pendingInteractionSchema.superRefine` |
| permission 载荷携带 `toolCallId/toolName/summary/detail`、可选 `freeText/origin/display`、`options[]`（`allowOnce/allowAlways/deny/custom`）与独立 `fullAccessOption`（`optionId=fullAccess`） | `snapshot.ts` `permissionRequestPayloadSchema`、`PERMISSION_FULL_ACCESS_OPTION_ID` |
| userInput 载荷承载简单问答（`prompt/options/freeText/sensitive`）与 elicitation/AskUserQuestion（`questions[]/currentQuestionIndex/answerDrafts/schema`）；`toolName=ExitPlanMode` 即 Plan 审批，`toolName=AskUserQuestion` 或带 `autoResolution` 即问答 | `snapshot.ts` `userInputRequestPayloadSchema`、`ElicitationDialog.tsx`、`V4InteractionDialogs.tsx` |
| 应答只有一条前向命令 `resolveInteraction { interactionId, answer }`；answer 为 `optionId/freeText` 旧路径或 `action(accept/decline/cancel)+content` 的 elicitation 路径 | `command.ts` `resolveInteraction` |
| 先到先得：broker 未命中或已被应答时返回幂等成功（`delivered=false` 不抛错），客户端按 `accepted/duplicate/noop` 视为成功 | `interaction-registry.ts` `resolve`、`handlers/interaction-background.ts` |
| `fullAccess` 有权限副作用：只对同 session 已登记能力开放，失败保留请求供重试；普通应答不得本地推断成功 | `interaction-registry.ts` `resolveFullAccess` |
| AskUserQuestion 自动结束：先在 hiddenGrace 隐藏、再 visibleCountdown 显示倒计时，deadline 由服务端以 `{action:"accept",content:{answers:{}}}` 自动收口；首次有效操作发 `snoozeInteractionAutoResolution` 永久暂停本次倒计时，重复/迟到为 noop | `interaction-registry.ts`、`interactionAutoResolutionCommand.ts` |
| elicitation 提交内容固定为 `{ answers: { [question]: "a, b" }, answer_i: string|string[], answer: string|string[] }`，只提交用户真实提供的答案，不用空串伪造偏好 | `ElicitationDialog.tsx` `buildElicitationResponseContent` |
| PermissionDialog 将前缀范围（如 `npm test:*`）、workflow/saveWorkflow 专属块、拒绝附反馈与 fullAccess 分开渲染；`freeText` 只对拒绝/自定义选项开放反馈 | `PermissionDialog.tsx` |
| workspaceHookReview 只能由 Settings/Hooks 行级信任处理，不能降级成通用 Dialog；`workspaceHookAdmission { pendingCount, bundleDigest }` 驱动软门禁提示条 | `V4InteractionDialogs.tsx`、`WorkspaceHookPendingBanner.tsx` |
| Hook 审查请求带 `reviewFlowId/generation/interactionId` 与不可变 items；信任只接受 `{action:"trust_selected", reviewItemIds[]}`（非空且唯一）；同 flow 下 generation 单调，跨 flow 以 canonical snapshot 最新投递为准 | `workspace-hook-review.ts`、`workspace-hook-review-monotonicity.ts` |
| Hook 命令组：`respondWorkspaceHookReview`、`toggleWorkspaceHookReviewItem`、`revokeWorkspaceHookTrust`（flow+reviewItemIds 或 non-flow+hookDeclarationDigests）、`requestWorkspaceHookReview`（软门禁按需开审核 flow） | `command.ts`、`handlers/interaction-background.ts` |
| 信任状态闭集：`not_applicable/pending_trust/trusted_persistent/blocked_untrusted/blocked_policy/revoked/stale_digest`；可授权状态为 `pending_trust/revoked/stale_digest` | `workspace-hook-review.ts`、`workspaceHookReviewStore.ts` |
| ND15 已有 V4 信封/ACK、会话帧订阅与最小投影；交互字段尚未解码 | `apps/zcode-native/internal/contracts/conversation_projection.go` |

## 2. 范围

### 本轮交付

- `contracts/interaction.go`
  - 三类 `PendingInteraction` 严格解码：kind/payload 一致、时间戳、autoResolution 判别联合、
    hook review 的 summary 计数、item id 唯一、deadline 不早于 createdAt、interactionId 一致。
  - `InteractionAnswer` 校验与 `resolveInteraction`/`snoozeInteractionAutoResolution` payload。
  - elicitation 内容构造复刻 `{answers, answer_i, answer}`，空答案不伪造。
  - Hook 信任命令 payload：respond/toggle/revoke（两种 target）/request；只接受 review 中存在的
    itemId，去重与非空校验。
  - `WorkspaceHookAdmission`（`pendingCount/bundleDigest/workspaceIdentity`）。
- `contracts/conversation_projection.go`
  - snapshot 与 `state.updated.patch` 解码 `pendingInteractions` 与 `workspaceHookAdmission`；
    两者都是键级整体替换，`null` 清空 admission；损坏帧不改变状态。
- `contracts/session_command.go`
  - 新增六条命令类型：`resolveInteraction`、`snoozeInteractionAutoResolution`、
    `respondWorkspaceHookReview`、`toggleWorkspaceHookReviewItem`、`revokeWorkspaceHookTrust`、
    `requestWorkspaceHookReview`（均非 CAS）。
- `app/session_interaction.go`
  - `SessionCommandController` 继续是唯一命令 owner：`ResolveInteraction`、
    `SnoozeInteractionAutoResolution`、`RespondWorkspaceHookReview`、`ToggleWorkspaceHookReviewItem`、
    `RevokeWorkspaceHookTrust`、`RequestWorkspaceHookReview`。
  - ACK 映射：accepted/duplicate/noop 成功；rejected/stale/failed 失败并保留 reasonCode；
    传输/解析错误为未知（UI 提示，不自动重试，等待投影刷新）。
  - 交互命令不进入可重放 pending 账本：应答可能含权限/敏感文本，不落盘；权威仍是投影。
  - `PendingInteractions(sessionID)` / `HookAdmission(sessionID)` 只读快照。
- `ui/workbench/interaction.go` + `interaction_panel.go`
  - 聚焦 pane 会话上的阻塞交互弹层：permission、简单 userInput、elicitation/AskUserQuestion、
    Plan 审批分别按各自 schema 渲染。
  - permission：summary/detail、子代理来源、options 顺序按钮、`fullAccess` 独立按钮、
    `freeText` 反馈框；拒绝/自定义选项才携带反馈。
  - userInput 简单面：prompt、options、freeText（sensitive 不落草稿/账本）。
  - elicitation：逐题展示 header/question/options、多选切换、自定义答案、上一题/下一题/提交、
    拒绝/取消；提交时构造原始 content。
  - 自动结束：visibleCountdown 显示截止提示；首次有效操作发送一次 snooze，重复动作不再发送。
  - Hook 软门禁提示条（pendingCount>0，按 session+bundle 本地忽略）与内联信任审查面板：
    展示 items/trustState，支持“信任所选”“撤销所选信任”，并发送对应命令。
- 测试与门禁：新增 contracts/app/ui 用例并跑 ND15 记录中的全部命令。

### 延期登记

- PermissionDialog 的完整前缀规则块、workflow/saveWorkflow 专用富预览、tool display 结构化预览
  随 ND17/ND24–ND26；本轮保留 detail 文本与 option 语义。
- Hooks 设置分区（启停、编辑、digest 损坏修复）随 ND31；本轮只做交互请求内的审查与信任/撤销，
  不自行持久“已授权”。
- 浮动通知、侧栏互动胶囊与手机端同时应答随 ND19/ND45；本轮以 first-wins + 投影权威保证不重复执行。
- 完整消息/工具行渲染随 ND17；本轮交互弹层不读取消息正文。

## 3. 所有者与事件顺序

```mermaid
flowchart LR
  Proj["ConversationProjection<br/>pendingInteractions / hookAdmission"]
  Ctl["app.SessionCommandController<br/>命令唯一 owner"]
  GW["ports.CommandGateway"]
  Host["zcode-cli<br/>V4InteractionRegistry / broker"]
  UI["workbench interaction overlay"]
  St["interactionViewState<br/>仅本地在途与草稿"]

  Proj --> Ctl
  Ctl --> UI
  UI --> St
  UI --> Ctl
  Ctl --> GW
  GW --> Host
  Host --> Proj
```

```mermaid
sequenceDiagram
  participant H as CLI broker
  participant P as 会话投影
  participant U as 原生 UI
  participant C as SessionCommandController
  participant G as CommandGateway

  H->>P: pendingInteractions 新增（快照/补丁）
  P->>U: 弹层出现
  U->>C: ResolveInteraction(answer)（用户只操作一次）
  C->>G: resolveInteraction（新 commandId）
  G-->>C: ACK accepted/duplicate/noop | rejected/stale/failed | 传输错误
  alt 成功
    C-->>U: 成功提示；等待投影移除
  else 失败
    C-->>U: reasonCode 提示；请求仍在，可重试
  else 未知
    C-->>U: 结果未知；不自动重试，以投影为准
  end
  H->>P: 移除 interaction / 换代
  P->>U: 弹层消失（权威）
```

规则：

- 交互事实只来自投影；UI 不因 ACK 成功而本地删除请求。
- 每个 interaction 的提交在 UI 层只允许一次在途；重复点击被忽略，服务端晚到应答为 noop。
- 交互命令不落 pending 账本、不自动重发；未知结果只提示并以投影收敛。
- Hook 信任只接受请求内存在的 reviewItemId；不凭 Settings 静态状态或路径自行授权。
- 同一 session 的 permission/userInput 按投影顺序只展示首个；workspaceHookReview 以提示条/面板
  呈现，不遮挡普通弹层。

## 4. 分层与文件

| 层 | 文件 | 职责 |
| --- | --- | --- |
| contracts | `interaction.go` | 交互载荷、答案、elicitation content、hook 命令 payload 与严格校验 |
| contracts | `conversation_projection.go` | `pendingInteractions` / `workspaceHookAdmission` 解码与整体替换 |
| contracts | `session_command.go` | 六条交互命令类型与信封约束 |
| app | `session_interaction.go` | 交互命令提交、ACK 映射、投影只读快照 |
| ui | `workbench/interaction.go` | 视图侧状态、异步提交、snooze、hook 动作 |
| ui | `workbench/interaction_panel.go` | permission/userInput/elicitation 弹层与 hook 提示/审查 |
| ui | `workbench/view.go` | 在活动会话上挂载交互层 |

## 5. 验收

| 场景 | 期望 |
| --- | --- |
| permission 单次应答 | 按 optionId 提交；fullAccess 走 optionId=fullAccess；拒绝/自定义可带 freeText |
| 多次点击 | 同一 interaction 只产生一条在途命令；成功后弹层等待投影消失 |
| 重复/迟到应答 | 服务端 noop 视为成功；不会出现第二份本地请求 |
| elicitation 多题 | 逐题 answers/answer_i/answer 与原版一致；空题不写空串 |
| Plan 审批 | ExitPlanMode 走 elicitation 提交路径；accept/decline/cancel 精确映射 |
| AskUserQuestion 自动结束 | visibleCountdown 显示截止；首次操作只 snooze 一次；snoozed 不再倒计时 |
| schema 无效 | 不崩溃；退化为 prompt/freeText 路径，不构造非法 content |
| 请求消失/换代 | 投影移除后弹层消失；旧 interaction 的迟到 ACK 只更新提示，不复活弹层 |
| 多 pane | 只对聚焦 pane 会话的交互弹层生效；其他 pane 的请求不串线 |
| 窗口关闭 | 弹层随视图销毁；不因关闭窗口提交应答 |
| Hook 软门禁 | pendingCount>0 显示提示条；忽略按 session+bundle 幂等；去审核发送 request |
| Hook 信任 | 只提交选中的 reviewItemId；重复 id 拒绝；成功等待投影刷新 |
| Hook 撤销 | flow target+reviewItemIds 或 non-flow+digests 两种形状严格校验 |
| 身份隔离 | 同路径不同 identity、不同 session 的交互与 hook 状态互不串线 |

## 6. 验证命令

```bash
pnpm native:test
pnpm native:vet
pnpm native:fmt-check
pnpm architecture:check --changed
pnpm typecheck
pnpm lint
```

## 7. 验证结果（2026-12-02）

- `pnpm native:test`：全部通过。新增覆盖：
  - `contracts/interaction_test.go`：permission 载荷与 fullAccess/子代理来源、userInput 多题与
    autoResolution 解码、非法 kind/计时/选项拒绝、应答动作与 content 校验、elicitation
    `{answers, answer_i, answer}` 形状与空答案不伪造、nullable admission。
  - `contracts/interaction_hook_test.go`：Hook 审查 summary 计数、item 唯一性与 trustState、
    deadline/warningCode 校验、respond 的未知/重复/空选择拒绝、toggle 目标校验、flow/non-flow
    撤销互斥、request 摘要校验。
  - `contracts/conversation_interaction_projection_test.go`：snapshot/delta 的
    `pendingInteractions` 整键替换、`workspaceHookAdmission` null 清空、损坏交互帧拒绝且不改状态。
  - `app/session_interaction_test.go`：resolve 信封无 baseRevision、accepted/duplicate/noop/
    rejected/stale/failed/传输未知映射、空应答与无网关错误、信任/启停/撤销/请求命令 payload、
    会话不一致拒绝、投影快照读取与补丁清空。
  - `ui/workbench/interaction_test.go`：权限弹层文本与单次提交、拒绝提示且请求保留、多题多选
    与末题直接提交的 content、Hook 提示条→审查面板→信任命令、snooze 只发送一次。
  - `ui/workbench/interaction_scope_test.go`：只对聚焦 pane 会话生效、投影移除后弹层消失、
    无审查请求时“去审核”发送 request 命令、无效 schema 退化为题面、多个请求按投影顺序展示。
- `pnpm native:vet`、`pnpm native:fmt-check`：通过（gofmt: OK）。
- `pnpm architecture:check --changed`：0 violations；新增文件均在 400 行内
  （`interaction.go` 346、`interaction_input.go` 241、`interaction_hook.go` 273、
  `interaction_hook_command.go` 236、`app/session_interaction.go` 215、
  `workbench/interaction.go` 约 220、`interaction_panel.go` 约 380、
  `interaction_hook_panel.go` 约 240）。
- `pnpm typecheck`：通过；`pnpm lint`：0 errors，69 warnings（与既有基线一致）。
- 未执行：真实 Host 端到端（真实账户/会话产生 permission、AskUserQuestion、ExitPlanMode 与
  workspace Hook review）。本环境仍无可用 fixture；本轮以协议解码、命令 payload、ACK 映射与
  UI 测试覆盖，真实链路证据在 ND48 交互矩阵补齐，不以“主要功能完成”替代。
- 已交付：pendingInteractions/workspaceHookAdmission 解码、六条交互命令、resolve/snooze/Hook
  信任命令与 ACK 映射、permission/简单 userInput/elicitation/Plan 弹层、自动结束提示与单次
  snooze、Hook 软门禁提示条与内联信任/撤销面板、聚焦 pane 隔离与投影权威。
- 未交付：PermissionDialog 的完整前缀规则块、workflow/saveWorkflow 专属富预览与结构化 tool
  display（ND17/ND24–ND26）；Hooks 设置分区（ND31）；手机同时应答与远端 resync（ND45）。
