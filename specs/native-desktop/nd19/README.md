# ND19 消息选区、侧聊、分享/导入与反馈

**状态：已完成（2026-12-02，跨段选区引用、选区侧聊、会话分享发布/预览/导入竖切）。**
本记录对应 [reconstruction-tasks.md](../reconstruction-tasks.md) 的 ND19。依赖 ND12–ND18。

## 1. 取证结论

| 事实 | 证据 |
| --- | --- |
| 选区动作只允许单行内的 user/assistant/reasoning/tool 内容；按钮/输入/浮层端点一律不入选 | 上游 `conversationSelectionGuard.ts`、`ConversationSelectionTooltip.tsx` |
| 单条选区上限 8000 字符，最多 8 条，总长 16000；重复选区按来源+正文去重 | 上游 `conversationSelectionReference.ts` |
| 「加入主聊」只写当前目标会话（或草稿）的引用 scope，不直接发送 | 上游 `dispatchConversationSelectionAdd` |
| 侧聊创建复用父会话运行配置；pending 期间同一父会话只创建一次，**完成后立即释放 key**，不退化成一个父会话永久一个 child | 上游 `selectionSideChatRuntime.ts` `createSelectionSideChat` |
| 侧聊 child 是真实会话：`createSelectionSideSession` 由 envelope.sessionId 指向父会话，可选 `firstInput` 首发 | 上游 `command.ts` `createSelectionSideSession` |
| 分享选择分为 all / productTurns / rowAnchors；发布前必须预检 | 上游 `conversationShare.ts` `ConversationShareSelection`、`preflight` |
| 访问模式闭集：private / public_readonly / public_importable；未知模式在能力发现时丢弃 | 上游 `conversation-share.ts` `conversationShareAccessModeSchema`、`narrowConversationShareCapabilities` |
| 发布必须带 disclosure confirmation；成功返回 share_code/share_url/access_mode/expires_at | 上游 `conversationShareConfirmRequestSchema`、`conversationShareConfirmDataSchema` |
| 发布失败载荷包含 requestId、reasonCode 与脱敏 issue，UI 必须可见 | 上游 `ConversationShareServiceError` |
| 导入按 shareCode + workspace 复用；返回 reused，不重复创建、不自动发送 | 上游 `importShare` 去重与 marker 复用 |
| 导入后会话快照携带 `sharedContextImport`（pending/reserved/attached/discarded），只有 pending 以外状态可附加；discarded 不再附加 | 上游 `shared-context-import.ts`、`resolveAttachableShareContext` |
| 发送 handover 只提交 `{kind:"shared_context_import", context_id}`，完整正文由 runtime provenance 解析 | 上游 `shared-context-ref.ts`、`sendText.context_refs` |
| 丢弃导入上下文是显式命令 `discardSharedContext {contextId}` | 上游 `command.ts` |
| 只读回放读本地/服务端公开投影 rows；认不出的行跳过并计数 | 上游 `decodeConversationShareRows` |

## 2. 交付范围

### 选区引用

- `contracts/selection_reference.go`
  - `SelectionContentType`（user/assistant/reasoning/tool）与 `NewSessionSelectionReference`。
  - 上限：单条 8000、最多 8 条、合计 16000；重复按 `sourceSessionId + sourceRowId + contentType + text` 去重。
  - `AppendSessionSelection` 返回明确原因（`single/count/total`），不做静默截断。
  - 引用写入既有 `DraftReference`，发送时复用 `BuildPromptWithContextReferences` 的 `# userselect:` 尾块。
- `ui/workbench/conversation_selection.go`
  - 从整轮 `Selectable` 容器读取 `SelectedTexts()`，按段落正文匹配到轮内行，得到正确的 `rowId` 与内容类型。
  - 右键菜单新增「引用选中内容（加入主聊）」「在侧聊中提问」「复制选中内容」；无选区时不出现在菜单。
  - 加入主聊只写目标 pane 的 session/root 草稿 scope；workspace path/identity/remote 由 scope 补齐。
  - 引用 chip 复用既有「移除 / 全部移除」，即 clear。

### 选区侧聊

- `contracts/session_command.go`：新增 `createSelectionSideSession`（非 CAS）与 `discardSharedContext`。
- `app/side_chat.go`：`SideChatController`
  - key = workspace identity + parent session；同一手势 pending 期间只发一次创建，完成后立即释放 key，下一次点击创建新的 child。
  - 成功后把 child 绑定到 `SidePaneSelectionSideChat` 标签（`SessionID=child, ParentSessionID=parent, Ordinal` 递增），并订阅 child 投影。
  - 选区作为 child 草稿引用写入，不随创建命令自动发送。
- `ui/workbench/side_chat.go`：右侧面板渲染 child 时间线、引用 chip、输入框与发送按钮；发送走既有命令控制器（模型绑定仍随 ND20）。

### 会话分享

- `contracts/share.go` + `contracts/share_decode.go`
  - 访问模式/选择/能力发现/预检/发布/进度/导入/预览的严格解码；错误 issue 只保留脱敏白名单字段。
  - 预览 rows 逐行解码，未知 kind 跳过并计数。
- `ports/share.go` + `transport/share_client.go`
  - 新增 `conversation-share` channel（allowlist）。
  - `GetCapabilities / Preflight / Publish / ImportShare / GetPreview`。
  - `onDynamicPublishProgress`、`onDynamicImportProgress` 作为动态事件按 operationId 订阅。
- `app/share.go`：`ShareController`
  - 单一 owner：能力缓存、预检结果、发布进度/失败 requestId、成功链接、导入结果与在途去重。
  - 发布/导入都生成 `clientRequestId` 与 `operationId`；同一请求在途不重复发起。
  - 失败保留 `requestId + reasonCode + message`，不显示为成功。
- `ui/workbench/conversation_share.go`
  - 「分享」入口：访问模式、选择整段/按轮选择、预检阻断项与警告、披露确认、发布进度、成功链接复制。
  - 未确认披露、存在阻断项、预检未完成时不能发布。
- `ui/workbench/conversation_share_import.go` / `conversation_share_imported.go`
  - 分享码导入、复用提示、失败原因、成功后打开导入会话。
  - 会话工具栏展示 `sharedContextImport` 状态（pending/reserved/attached/discarded）、标题与「丢弃」。
  - 只读预览：输入分享码读取公开投影并用只读时间线渲染。
  - 导入会话顶部读取本地 `getImportedConversation` 副本并按需展开只读时间线；未知行只计数提示。

### 共享上下文 handover

- `contracts/shared_context.go`：`SharedContextImportState`（V2 + legacy）与 `SharedContextRef` 严格校验。
- `contracts/conversation_projection.go`：snapshot 与 state delta 解码 `sharedContextImport`。
- `contracts/session_command.go`：`SendTextPayload.context_refs`（最多 1 条）。
- 发送时仅在状态非 discarded 且存在 contextId 时附加 context ref；正文永远不发完整分享内容。

## 3. 所有者与事件顺序

```mermaid
flowchart LR
  Sel["workbench 选区<br/>SelectedTexts + row 匹配"]
  Draft["app.DraftController<br/>引用唯一 owner"]
  Side["app.SideChatController<br/>pending key 去重"]
  Cmd["app.SessionCommandController<br/>CAS/命令账本"]
  Share["app.ShareController<br/>能力/预检/发布/导入"]
  Host["窗口 Host<br/>zcode-agent / conversation-share"]
  Proj["ConversationProjection<br/>rows + sharedContextImport"]

  Sel -->|加入主聊| Draft
  Sel -->|在侧聊中提问| Side
  Side -->|createSelectionSideSession| Cmd
  Cmd --> Host
  Draft -->|发送尾块 / context_refs| Cmd
  Share -->|preflight/publish/import| Host
  Host -->|conversation 帧| Proj
  Proj -->|sharedContextImport| Share
```

```mermaid
sequenceDiagram
  participant U as 用户
  participant L as 时间线
  participant D as DraftController
  participant S as SideChatController
  participant H as Host
  participant P as ConversationProjection

  U->>L: 跨段选中并右键
  L->>D: 追加 session-selection 引用（8 条/8000/16000）
  U->>L: 在侧聊中提问
  L->>S: Create(parent, reference)
  S->>H: createSelectionSideSession（pending 去重）
  H-->>S: ACK child sessionId
  S->>S: 打开 SidePaneSelectionSideChat + 订阅 child
  U->>L: 分享并确认披露
  L->>H: preflight → publish(operationId)
  H-->>L: progress 事件
  H-->>L: share_url 或 requestId+reasonCode
  U->>L: 导入分享码
  L->>H: importShare（shareCode 去重）
  H-->>P: 新会话 snapshot(sharedContextImport=pending)
  P-->>L: 只读块 + pending 状态
```

规则：

- **唯一所有者**：选区引用归 `DraftController`；侧聊 child 与 pending key 归 `SideChatController`；分享发布/导入状态归 `ShareController`；投影事实归 `ConversationProjection`。
- **不自动外发**：选区和分享选择只写本地意图；发布、导入必须显式确认。
- **去重边界**：侧聊按父会话在手势期间去重；分享导入按 shareCode+workspace 去重；发布按 clientRequestId 幂等。
- **多 scope 隔离**：引用键包含 workspace identity + session；侧聊 child 的引用写入 child scope，不写回父会话。
- **失败可见**：requestId、reasonCode、阻断 issue 原样展示，不降级为本地假成功。

## 4. 分层与文件

| 层 | 文件 | 职责 |
| --- | --- | --- |
| contracts | `selection_reference.go` | 选区引用构造、上限、去重 |
| contracts | `shared_context.go` | sharedContextImport 与 context ref 严格模型 |
| contracts | `share.go` / `share_decode.go` / `share_imported.go` | 分享能力/预检/发布/导入/预览/本地副本模型 |
| contracts | `session_command.go` | createSelectionSideSession、discardSharedContext、context_refs |
| contracts | `conversation_projection.go` | sharedContextImport 快照/增量 |
| ports | `share.go` | 分享网关与动态进度订阅 |
| transport | `share_client.go` / `allowlist.go` | conversation-share 调用与事件 |
| app | `side_chat.go` | 选区侧聊创建与标签绑定 |
| app | `share.go` | 分享预检/发布/导入唯一 owner |
| ui | `conversation_selection.go` | 选区菜单、引用写入、复制 |
| ui | `conversation_share.go` | 分享入口、预检、披露、进度、链接 |
| ui | `conversation_share_import.go` | 导入、只读预览、handover 提示/丢弃 |
| ui | `side_chat.go` | 侧聊面板内容与 composer |

## 5. 验收

| 场景 | 期望 |
| --- | --- |
| 跨段选区 | 单个 Selectable 轮容器内跨段选区可复制、可加入主聊；按钮/输入端点的选区不出现动作 |
| 引用上限 | 单条 >8000 拒绝；第 9 条拒绝；合计 >16000 拒绝；重复选区只保留一条 |
| 多 scope | 父会话选区加入主聊只进父会话草稿；侧聊引用只进 child 草稿，互不串线 |
| 侧聊去重 | 同一父会话 pending 期间连点只创建一次；完成后再次点击创建新 child |
| 分享门禁 | 未预检/有阻断项/未确认披露时发布按钮不可用 |
| 发布失败 | 展示 requestId 与 reasonCode；不生成成功链接、不写成功态 |
| 发布成功 | 显示 share_url，复制按钮只写剪贴板，不再次上传 |
| 导入复用 | 同一分享码+workspace 返回 reused，不重复创建会话、不自动发送 |
| handover | 非 discarded 的 pending 会话发送携带 context_refs；discarded 不携带；正文不含完整分享内容 |
| 只读回放 | 预览 rows 逐行降级，未知行显示「部分内容需要更新」计数 |
| 多 pane | 选区引用与分享状态按 pane/session 隔离 |

## 6. 验证命令与结果（2026-12-02）

```bash
pnpm native:test
pnpm native:vet
pnpm native:fmt-check
pnpm architecture:check --changed
pnpm typecheck
pnpm lint
```

- `pnpm native:test`：全部通过。新增覆盖：
  - `contracts/selection_reference_test.go`：选区引用定位字段、重复去重、单条/条数/合计上限、
    `# userselect` 尾块。
  - `contracts/shared_context_test.go`：V2/legacy 解析、未知字段与非法 URL 拒绝、discarded 不可附加、
    context ref 形状校验。
  - `contracts/share_decode_test.go`：能力窄化、预检阻断项、分享记录、进度、导入结果、预览未知行降级、
    本地导入副本解析、失败 requestId/reasonCode。
  - `contracts/conversation_shared_context_test.go`：snapshot 与 state delta 的 sharedContextImport。
  - `app/share_test.go`：发布成功/失败 requestId/导入复用（fake gateway + 动态事件）。
  - `app/side_chat_test.go`：完成后重新创建 child、pending 期间并发只创建一次。
  - `ui/workbench/conversation_selection_test.go`：段落→行匹配、跨行拒绝、rune 截取、类型映射。
- `pnpm native:vet`：通过。
- `pnpm native:fmt-check`：通过。
- `pnpm architecture:check --changed`：0 violations；新增/拆分文件均 <400 行。
- `pnpm typecheck`：通过。
- `pnpm lint`：0 errors（69 个既有 warnings）。
- 未执行：真实登录态下的服务端发布/导入与真实 Host 事件流（本环境无凭据）；真实链路证据随 ND48。
- 未交付：行内点赞/点踩已在 ND18；反馈中心/工单/feature request/截图与日志上传随 ND42（ND19 只保证发布等外向动作
  必须显式确认，不把复制链接变成上传）；分享结果物上传细节由 Node service 承担，原生只呈现进度与错误；
  深链 `zcode://share/import` 随 ND31；侧聊后续发送的模型绑定随 ND20；远端/手机并发动作随 ND45。
