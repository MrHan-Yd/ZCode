# ND17 消息、工具块、Markdown 与特殊内容呈现

**状态：已完成（2026-12-02，原生消息/工具行投影、Markdown、跨块选区/复制与特殊内容受控 renderer 全部落地）。**
第一项（行投影与消息/工具渲染）见第 1–7 节；第二至四项见第 8–11 节。
本记录对应 [reconstruction-tasks.md](../reconstruction-tasks.md) 的 ND17。依赖 ND03/ND05/ND14–ND16 与 B03。
权威仍是 CLI 下发的 conversation 投影；原生端只解码、分组和绘制，不修改权威内容。

本轮只完成 ND17 第一项：

- 用户/助手、推理、工具输入/输出、并行工具、后台 Bash、子代理、错误/retry、
  耗时、折叠与分组、文件摘要。
- Markdown 覆盖、跨块选区/链接/右键复制、Mermaid/公式/HTML 独立 renderer 属于同任务后续项，
  本轮不标记完成。

## 1. 取证结论

| 事实 | 证据 |
| --- | --- |
| 行是自包含的判别联合：`turnHeader`、`userInput`、`assistantText`、`reasoning`、`toolCall`、`artifact`、`subagent`、`hookInvocation`、`timelineMarker`；渲染任一行不需要看别的行 | `packages/shared/src/zcode-protocol-v4/rows.ts` `conversationRowSchema` |
| 行身份：`rowId` 会话内单调、永不复用；`turnId` 是行上的标签不是容器；`entityId/productTurnId` 由 CLI 给出，UI 不重猜 | `rows.ts` `rowBaseFields` 注释 |
| 快照 `rows.window` 是尾部窗口（rowId 升序）+ `totalCount` + `firstRowId`；`row.upserted` 未加载行按 no-op，`row.removed` 删除 `>= fromRowId` 的所有已加载行 | `snapshot.ts` `rowsWindowSchema`、`apply.ts` `applyConversationDelta` |
| `row.delta` 只允许四条流式路径：`text`（assistantText/reasoning）、`inputText`（toolCall）、`output.text`（toolCall）、`summaryText`（subagent）；路径或行不匹配时 no-op | `core.ts` `streamablePathSchema`、`apply.ts` `appendToRow` |
| toolCall 状态闭集：`inputStreaming/pendingApproval/running/success/error/cancelled`；`error` 带 `{code,message}`；`progress`、`outputPreview` 只在运行中出现；`backgrounded/workId` 表示后台移交；`approvalInteractionId` 指向阻塞交互 | `rows.ts` `toolCallRowSchema` |
| 工具 display 是装饰载荷：`display` 解析失败只丢该卡载荷，不拒绝整条 row/帧；终态 `output` 为 `{text, display?, truncated?}` | `toolDisplay.ts` `toolOutputSchema` 注释 |
| 终态输出统一 head+tail 截断，超出部分通过 `truncated.ref` 按需拉取；客户端不得因显示限额丢失执行事实 | `toolDisplay.ts`、`toolCallRowSchema.outputPreview` |
| reasoning 流式/完成态默认收起；空 reasoning 行在 render-unit 边界裁掉；`EnterPlanMode` 工具行不进入工作组 | `ConversationRowView.tsx`、`conversationTurnRenderUnits.ts` |
| 轮次按 `turnId` 聚合；工作行（reasoning/tool/中间 assistant 文本）折叠为「已工作 X」；最终 assistant 文本与轮尾 marker 留在折叠之外 | `conversationTurnRenderUnits.ts`、`ConversationTurnGroup.tsx` |
| 运行时显示「工作中 N 秒」；终态使用 `turnHeader.activeMs`（排除等待）；工具耗时用 `startedAt/endedAt` | `ConversationTimeline.tsx` 注释、`turnHeaderRowSchema`、`conversationWorkDuration.ts` |
| 文件摘要以 `turnHeader.fileChanges {additions,deletions,files,state}` 为轮级权威；工具 `file_diff` display 提供可展开的文件明细 | `ConversationFileSummaryPanel.tsx`、`fileSummaries.ts` |
| 后台工具/子代理不阻塞主轮完成；turnHeader 在场时轮运行态以 header 为准 | `conversationTurnRenderUnits.ts` `resolveTurnRunning` |
| conversation 行不携带 token/速度；token 用量来自 `v4/conversation/usage` 查询与 telemetry `usage.delta`，速度/状态属于会话状态面板（ND20） | `transport.ts` `conversationUsage`、`telemetry.ts` `usage.delta` |
| ND15 投影只解码 revision/routing/queue/settled id；ND16 增加交互状态，行窗口仍未进入原生投影 | `apps/zcode-native/internal/contracts/conversation_projection.go` |

## 2. 范围（第一项）

### 本轮交付

- `contracts/conversation_rows.go`
  - **完整行模型**：九类行与行级字段（rowId/turnId/entityId/productTurnId/createdAt/visibility/actions），
    turnHeader 的 origin/executionKind/state/activeMs/workSegments/fileChanges，userInput 的
    origin/epilogueStart/guided/attachments，assistantText/reasoning 的 state/model/duration，
    toolCall 的 input/output/display/error/progress/outputPreview/backgrounded/workId，
    subagent 的 parent/type/status/summary/childSessionId，timelineMarker 的 marker 载荷。
  - **display 子集**：`file_diff` 的 filePath/additions/deletions、bash 输出、task_output、
    mcp_tool、node_repl_images 的 kind 元数据；未知 kind 只保留 kind 字符串，不报错。
- `contracts/conversation_rows_decode.go`
  - 严格解码：`kind` 必须属于闭集，`rowId >= 0`、`turnId` 非空；未知 kind/缺身份拒绝整帧。
  - 装饰载荷容错：`display`、`output.display`、`progress`、`outputPreview` 解析失败时清空该子载荷，
    保留行本身与执行事实。
- `contracts/conversation_rows_state.go`
  - snapshot 行窗口整体替换；`row.appended/upserted/removed/delta` 按 `apply.ts` 语义应用；
    `upserted` 未加载为 no-op；`delta` 只按四条 path 追加。
  - 行变化同时重建 userInput/compact 的 sourceCommandId 列表，供 ND15 待对账结算使用。
- `app/session_conversation.go`
  - `SessionCommandController.ConversationRows(sessionID)` 返回只读行快照（含 totalCount/firstRowId）。
  - 行帧变化沿用既有 controller → `notify` 重绘；视图不订阅 Host、不自己拼帧。
- `ui/workbench/conversation.go` + `conversation_view.go` + `conversation_format.go`
  - 聚焦 pane 绑定的会话按 `turnId` 聚合为轮：轮头状态/耗时/文件摘要、用户输入、工作折叠组、
    最终 assistant 文本、轮尾 marker。
  - 用户输入：来源标签、正文、`epilogueStart` 尾注披露、附件 chip；不把附件当正文修改。
  - 推理：默认收起，显示「思考 · X 秒」；空推理不渲染。
  - 工具：状态词、工具名、输入主文本（command/file_path/prompt 等）、展开后的输入/输出、
    错误、进度字节/预览行、后台标记、`outputPreview`；连续同 `assistantResponseId` 的工具行
    显示为「并行工具 · N」组标题。
  - 子代理：类型/状态/摘要/childSessionId 与后台标记；不内嵌 child rows。
  - 错误/重试：`status=error` 显示 `code: message`；`retryNotice` marker 显示重试次数与原因。
  - 折叠：运行中最后一轮或异常终态默认展开工作历史；终态正常轮默认折叠为「已工作 X」；
    用户手动展开/收起只存本地视图状态，不写投影。
  - 文件摘要：轮级 `fileChanges` 为权威计数；工具 `file_diff` display 去重后列出文件名与 ±行数；
    `state=reverted` 显示已回滚。
  - 显示限额：工具输出按 head+tail 截断（64 行 / 8 KiB），显示「已省略 N 行」；
    状态、错误码与截断事实始终保留。
  - 大文本不阻塞渲染：行内容直接来自已解码投影；不在视图内重新请求或解析 Host 帧。
- 测试与门禁：新增 contracts/app/workbench 用例，并跑 ND16 记录中的全部命令。

### 延期登记

- **Markdown**（标题/列表/引用/表格/任务/代码/文件链接/媒体/特殊块、流式未闭合语法、
  代码高亮与复制）属于 ND17 第二项；本轮按纯文本渲染并保留换行。
- **跨块选区、链接安全、右键与一键复制**属于第三项。本轮只给文本块加 `Selectable`，
  不声称跨块选择通过。
- **Mermaid/公式/HTML 独立 renderer** 属于第四项，受 B03 内容引擎放行约束；本轮显示源码/文本。
- **token 与速度**：conversation 行不携带用量；本轮只显示轮级/工具耗时。token 用量与
  速度随 `v4/conversation/usage` + `usage.delta` 在 ND20 会话状态面板接入。
- 历史分页/虚拟化/查找/分叉/文件回滚随 ND18；编辑/重试动作的目标与命令随 ND18。
- 工具卡片的完整专用 renderer（edit diff 全屏、CUA 截图、工作流卡片、MCP 额度提示等）
  随 ND24–ND26；本轮保留 kind、主文本、结构化摘要与原始文本入口。
- 子代理下钻打开 child 会话随 ND20（本轮到 childSessionId/后台标记为止）。

## 3. 所有者与事件顺序

```mermaid
flowchart LR
  Host["zcode-cli<br/>conversation 投影"]
  Wire["transport<br/>逻辑帧"]
  Proj["contracts.ConversationProjection<br/>rows 窗口唯一副本"]
  Ctl["app.SessionCommandController<br/>命令/投影唯一 owner"]
  UI["workbench 聚焦 pane"]
  Local["viewState.expanded<br/>仅本地展开态"]

  Host --> Wire --> Proj
  Proj --> Ctl
  Ctl --> UI
  UI --> Local
  UI -. 只读 .-> Ctl
```

```mermaid
sequenceDiagram
  participant H as CLI 投影
  participant P as ConversationProjection
  participant C as SessionCommandController
  participant V as 原生工作台

  H->>P: snapshot(rows.window) 或 deltas(row.appended/upserted/removed/delta)
  P->>P: 校验并应用；装饰载荷失败只清空子载荷
  P->>C: 行变化 → IngestSessionState + notify
  C->>V: ConversationRows(sessionId) 快照
  V->>V: 按 turnId 聚合；折叠状态取本地 expanded
  Note over V: 流式 row.delta 只增长文本，不重建轮或打断阅读
```

规则：

- **唯一所有者**：行窗口只存在于 `ConversationProjection`；app 只转发只读快照，视图不缓存第二份行事实。
- **只读**：视图不写行、不修改正文、不本地 ACK/失败；展开与尾注披露属于 UI 局部状态。
- **时序**：`row.removed` 先于同帧后续 append 生效；`row.upserted` 只替换已加载行；
  `row.delta` 只追加到流式行，终态行不会被 UI 重新打开。
- **聚焦隔离**：只有聚焦 pane 的 session 渲染消息；其他 pane 不因后台流式更新抢焦点。
- **限额不丢事实**：显示截断只影响文本长度；状态、错误、truncated 元数据与工具调用 id 始终保留。

## 4. 分层与文件

| 层 | 文件 | 职责 |
| --- | --- | --- |
| contracts | `conversation_rows.go` | 九类行与 display/attachment/marker 模型 |
| contracts | `conversation_rows_decode.go` | 行与装饰载荷解码、闭集与容错边界 |
| contracts | `conversation_rows_state.go` | 行窗口应用（snapshot/appended/upserted/removed/delta）与派生 id |
| contracts | `conversation_projection.go` | 在快照/增量流程中接入行窗口 |
| app | `session_conversation.go` | 只读行快照（rows/totalCount/firstRowId） |
| ui | `workbench/conversation.go` | 轮聚合、运行态、折叠默认值、文件摘要聚合 |
| ui | `workbench/conversation_view.go` | 轮头/输入/工作组/工具卡/子代理/轮尾渲染 |
| ui | `workbench/conversation_format.go` | 状态词、耗时、主文本、head+tail 截断、marker 文案 |
| ui | `workbench/layout.go` | pane 内改用会话时间线替代消息占位 |

## 5. 验收（第一项）

| 场景 | 期望 |
| --- | --- |
| 固定 snapshot | 九类行按 turnId 分组；用户气泡、工作组、最终答复、文件摘要、轮尾 marker 顺序稳定 |
| 流式文本 | `row.delta text` 只增长显示文本；轮结构、折叠状态、文件摘要不被重建 |
| 工具状态迁移 | `row.upserted` 把 running → success/error；错误显示 code/message；执行事实保留 |
| 并行工具 | 连续同 assistantResponseId 的多个 toolCall 显示「并行工具 · N」，各自保留状态与输出 |
| 后台 Bash | `backgrounded=true` 显示后台标记；不把已结束主轮重新判为运行中 |
| 子代理 | subagent 行显示类型/状态/摘要/childSessionId；不内嵌 child rows |
| 错误/重试 | status=error 与 retryNotice marker 同时可见；不隐藏失败轮上下文 |
| 耗时 | 轮级显示 activeMs/运行中秒数；工具显示 startedAt→endedAt 耗时 |
| 推理折叠 | 默认收起，展开后显示正文；空推理不渲染 |
| 工作折叠 | 正常终态默认「已工作 X」；运行中最后轮/异常终态默认展开；手动切换不改投影 |
| 文件摘要 | 轮级 files/additions/deletions 为权威；file_diff display 去重列出明细；reverted 显示已回滚 |
| 大输出 | 超过 64 行/8 KiB 时 head+tail 截断并提示省略行数；状态/错误/truncated 仍可见 |
| 损坏载荷 | 未知 display 只丢装饰；非法行/未知 kind 拒绝整帧且不改已有状态 |
| 重连/补帧 | 旧水位帧忽略；`row.upserted` 未加载行 no-op；`row.removed` 清掉该 rowId 及其后行 |
| 聚焦 pane | 只渲染聚焦 pane 会话；其他 pane 更新不串线、不抢焦点 |
| 身份隔离 | 同路径不同 workspaceIdentity、不同 session 的行窗口互不共享 |

## 6. 验证命令

```bash
pnpm native:test
pnpm native:vet
pnpm native:fmt-check
pnpm architecture:check --changed
pnpm typecheck
pnpm lint
```

## 7. 验证结果（2026-12-02，第一项）

- `pnpm native:test`：全部通过。新增覆盖：
  - `contracts/conversation_rows_test.go`：九类行完整解码（轮头 activeMs/fileChanges、附件、推理耗时、
    工具 error/progress、子代理 backgrounded/workId、marker、产物、Hook 状态）；损坏 `display`
    只清空子载荷而保留输出文本；未知 kind/缺 turnId/缺 state/失败工具缺 error/非法用户来源拒绝；
    snapshot 行窗口、四条流式路径、未加载行 upsert no-op、`row.removed` 部分/整支删除与锚点重置、
    删除后旧 commandId 不再结算、损坏行帧不改变已有状态。
  - `app/session_conversation_test.go`：`ConversationRows` 行/计数/首行快照、行变化触发重绘、
    未知会话返回 nil、不同 session 行窗口隔离、无 gateway 时仍可解码投影。
  - `ui/workbench/conversation_test.go`：正常终态默认折叠「已工作 1 分 5 秒」、用户/最终正文/
    文件摘要/retry marker 可见、折叠态不渲染工具行；展开后并行工具组、推理默认收起与展开、
    工具大输出 head+tail「已省略」、终态 truncated 事实、file_diff 明细、子代理 childSessionId；
    `row.delta` 流式追加不重置已展开工作组；失败轮默认展开且错误文本可见。
- `pnpm native:vet`、`pnpm native:fmt-check`：通过（gofmt: OK）。
- `pnpm architecture:check --changed`：0 violations；新增文件均在 400 行内
  （`conversation_rows.go` 338、`conversation_rows_decode.go` 387、
  `conversation_rows_payloads.go` 130、`conversation_rows_state.go` 212、
  `app/session_conversation.go` 30、`workbench/conversation.go` 251、
  `conversation_view.go` 393、`conversation_extras.go` 122、
  `conversation_format.go` 375、`conversation_tool_view.go` 221）。
- `pnpm typecheck`：通过；`pnpm lint`：0 errors，69 warnings（与既有基线一致）。
- 未执行：真实 Host 端到端消息流（本环境无可用会话 fixture）。本轮以协议解码、投影增量、
  控制器只读快照与 UI Tester 覆盖；真实链路证据在 ND48 交互矩阵补齐，不以「主要功能完成」
  替代。
- 未交付（第一项时点）：Markdown 渲染与代码高亮/复制（第二项）；跨块选区、链接安全与右键/一键复制（第三项）；
  Mermaid/公式/HTML 独立 renderer（第四项）；token/速度（ND20 状态面板）；历史分页/虚拟化/
  查找/分叉/文件回滚（ND18）；专用工具卡片 renderer（ND24–ND26）；子代理下钻（ND20）。
  以上第二至四项已在本文件后续节补齐，历史分页/查找/行目标动作随 ND18。

## 8. 第二项：Markdown 渲染（2026-12-02）

覆盖范围与边界：

- 块级：ATX 标题、段落、引用、有序/无序列表、任务列表、GFM 表格（含对齐）、水平线、
  围栏代码、`$$` 公式块、块级 HTML、Mermaid 围栏。
- 行内：`**`/`__` 强调、`*`/`_` 斜体、`~~` 删除线、反引号代码、`[文本](url)` 链接、
  `![alt](url)` 图片、`<autolink>`、`$行内公式$`、反斜杠转义。
- 流式未闭合语法：未闭合围栏按“到结尾的代码块”渲染并标记「流式未闭合」；未闭合强调、
  链接、图片、表格分隔行按字面文本或已解析行显示，不重建轮结构、不闪错态。
- 代码块：语言标签、关键词/字符串/注释/数字受控高亮（diff 按增删着色）、一键复制；
  高亮只影响颜色，不改变文本或复制内容。
- 完成态行为：正文在 `streaming` 与 `complete` 使用同一渲染路径；复制按钮与行目标动作只在
  可用的稳定行上出现（`state != streaming` / `actions` 标志）。
- 文件位置：`markdown.go`（块解析）、`markdown_blocks.go`（列表/表格/HTML 块）、
  `markdown_inline.go`（行内）、`markdown_view.go`（渲染）、`markdown_code.go`（高亮）。

## 9. 第三项：跨块选区、链接安全与复制（2026-12-02）

- **跨块选区**：整轮内容作为一个 `Selectable` 容器；Markdown 段落、列表、引用、表格、代码、
  工具输出与文件摘要的文本共享同一选区（内嵌按钮保持控件交互）。多 pane 的滚动/选区状态按
  session 隔离，不共用 `ListState`。
- **右键菜单**：轮级 `ContextMenu` 提供「复制整轮」「复制 Markdown」与 `EditItems`
  （选区复制/全选）；菜单选择通过本地 pending copy 在下一帧写入剪贴板，不把 UI 局部状态写回投影。
- **一键复制**：助手正文提供「复制 Markdown」「复制纯文本」；代码块提供「复制代码」；
  特殊块提供「复制源码」。复制只读权威文本，不重新请求 Host。
- **链接安全**：`http/https/mailto` 走 `ui.SafeToOpen` 并可点击打开；无 scheme 的路径显示为
  文件链接（打开随 ND21）；`javascript:/data:/file:` 等带 scheme 链接显示为
  「不安全的链接已禁用」，不注册点击目标。图片不自动加载外部资源。

## 10. 第四项：Mermaid/公式/HTML 独立受控 renderer（2026-12-02）

- **Mermaid**：解析 `flowchart/graph` 的节点标签与 `-->`/`---`/`==>`/`-.->` 边，输出
  「开始 → 判断」「判断 → 结束（是）」文本结构预览；可展开源码、复制源码。图形绘制受 B03
  内容引擎放行约束，本次不声称等价于原版画面。
- **公式**：块级公式以独立卡片显示 `受控渲染 · 源码`，保留原始 TeX；行内公式用强调色斜体显示。
  排版引擎未接入前不声称公式外观等价。
- **HTML**：块级 HTML 只显示源码并标记 `沙箱未启用 · 源码`，绝不执行脚本、加载外部资源或
  注册链接跳转。未知特殊块回退为代码/纯文本。

## 11. 第二至四项验证（2026-12-02）

- `pnpm native:test`：通过。新增覆盖：
  - `markdown_test.go`：九类块解析、任务/表格对齐、未闭合围栏与强调、流式表格、行内标记与
    自动链接、纯文本与查找高亮切分、Mermaid 节点/边、代码高亮不改变文本。
  - `conversation_actions_test.go`：Markdown 正文/任务/代码/文件链接渲染、复制 Markdown/代码、
    右键「复制整轮」、分叉/编辑/重试/回滚/反馈按钮、CAS 信封 revision+logEpoch、stale 提示、
    编辑保留/回滚模式、回滚预检+确认、查找命中数、历史分页合并。
- `pnpm native:vet`、`pnpm native:fmt-check`：通过。
- `pnpm architecture:check --changed`：0 violations；新增文件均 <400 行。
- 未执行：真实 Host 端到端 Markdown/流式链路；证据随 ND48。
- 未交付：专用工具卡片 renderer（ND24–ND26）、子代理下钻（ND20）、Mermaid/公式/HTML 的
  图形/排版等价（受 B03 阻断）。
