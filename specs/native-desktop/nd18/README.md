# ND18 时间线、分页、查找、分叉与文件回滚

**状态：已完成（2026-12-02，原生时间线虚拟化/滚动锚定、已加载历史分页、任务内查找、
行目标动作与文件回滚预检竖切）。**
本记录对应 [reconstruction-tasks.md](../reconstruction-tasks.md) 的 ND18。依赖 ND05、ND10、ND17。

## 1. 取证结论

| 事实 | 证据 |
| --- | --- |
| 时间线是可虚拟化的可变行高列表；按 key 保留阅读位置，行上方增删不把用户拉走 | 上游 `ConversationTimeline`；MyGo `ListState.Key/FollowEnd` |
| 新内容默认跟随尾部；用户上翻后停止跟随，回到底部恢复；折叠改变行高时保持点击行位置 | `list.go` `FollowEnd/following/HoldPlace/AtEnd` |
| 历史分页是游标制：`rowId < beforeRowId`，返回升序行、水位/纪元与 `hasMore` | `transport.ts` `v4ConversationRowsRange`、`conversationProjectionStore.loadOlder` |
| 首行已被 rewind/压缩/重连替换时不得把迟到分页拼到新窗口 | `conversationProjectionStore.loadOlder` 锚点比较 |
| 任务内查找只在已加载窗口统计，命中跨轮时滚动到轮；高亮复用同一 query | 上游 `ConversationTimeline` find 逻辑 |
| `forkAssistant`/`editUserQuery`/`retryTurn`/`applyFileRewind`/`setAssistantFeedback` 都是 CAS 行目标命令 | `command.ts` `COMMANDS_REQUIRING_BASE_REVISION`、`ROW_TARGETING_COMMANDS` |
| 行目标 = `rowId + entityId`；只带 rowId 不可提交 | `core.ts` `conversationRowTargetSchema` |
| 文件回滚先预检 `canApply/safeFiles/unsafeFiles/ignoredFiles`，再提交 `applyFileRewind` | `transport.ts` `fileRewindPreview`、`command.ts` ACK |
| `editUserQuery` 的 `attachments` 缺省表示保留原附件，显式空数组表示全部删除 | `command.ts` `editUserQuery` |

## 2. 交付范围

### 时间线与滚动

- `ui/workbench/conversation_view.go`
  - 时间线改用 `ui.List` 可变行高虚拟化；列表项为轮（`turnId`），只构建视口与 overscan。
  - `ListState.Key = turnId`：历史前插、rewind 删除后保持阅读位置；`FollowEnd=true`：
    默认跟随尾部，用户上翻后不再被流式内容拉回。
  - `AtEnd()` 驱动「跳到底部」；`ScrollToEnd()` 恢复跟随。
  - 折叠工作/推理/工具/子代理/文件明细时调用 `HoldPlace()`，点击行保持在指针下。
  - 分屏或字体/宽度变化时 MyGo 清除旧宽度测高缓存，重新按新宽度排版。
  - 按 session 隔离 `ListState`（`lists[sessionID]`），多 pane 不共用同一列表状态。
- `conversationSkeleton`：会话总行数 > 0 但窗口尚未到达时显示加载骨架，不空白。
- 工具栏：历史边界提示、加载更早、已加载/总数、跳到底部。

### 历史分页

- `contracts/conversation_queries.go`：`RowsRangeParams/Result` 严格解码；任一非法行拒绝整批。
- `contracts/conversation_rows_state.go`：`ApplyOlderRows(expectedAnchor, rows)` 只在当前首行仍等于
  游标时前插 `rowId < anchor` 的行；锚点变化整批丢弃，避免旧分支拼到新窗口。
- `ports.ConversationQueryGateway` + `transport.CommandClient.RowsRange`：
  调用 `conversationRowsRangeV4`，只读、幂等、超时重发安全。
- `app.SessionCommandController.LoadOlder`：以投影首行为游标拉一页（默认 50），锚点失效返回
  `Stale`；成功合并后触发重绘。
- UI：滚动到顶且内容超出视口时自动预取；显式「加载更早消息」按钮兜底；在途标记防重入。

### 任务内查找

- `Ctrl/Cmd+F`（`ShortcutCommandFindInTask`）在聚焦 pane 打开 `ui.FindBar`；查找状态绑定 session。
- `conversationFindMatches` 只统计已加载轮的可复制文本；显示「在已加载消息中匹配 N 处（历史边界内）」。
- 上一个/下一个命中按轮 `ScrollTo(..., Center)`；当前轮/行号可见。
- Markdown 行内渲染读取同一 query，命中片段用 `ColorFindHighlight` 背景高亮；清空 query 立即失效。

### 行目标动作与文件回滚

- 契约：新增 `forkAssistant/editUserQuery/retryTurn/applyFileRewind/setAssistantFeedback`；
  行目标命令必须同时携带 `baseRevision` 与 `baseLogEpoch`。
- `app.SessionCommandController`：
  - `ForkAssistant` / `RetryTurn` / `ApplyFileRewind` / `EditUserQuery` / `SetAssistantFeedback`
    使用当前投影 revision+logEpoch 构造 CAS 信封；stale 原样返回，不自造重试。
  - `PreviewFileRewind` 调用 `conversationFileRewindPreviewV4` 并严格解码。
  - `LoadOlder` 见上。
- UI（`conversation_actions.go` / `conversation_action_panels.go`）：
  - 行 `actions` 标志决定按钮：分叉（assistant final）、编辑（user input）、重试/回滚（轮头/行）、
    点赞/点踩（assistant final）。
  - 分叉成功后原位切换 pane 到 child session（新增 `LayoutController.RebindPaneSession`，允许 primary）。
  - 编辑面板：目标 `rowId+entityId`，可保留文件或回滚文件两种 `workspaceMode`。
  - 回滚面板：先展示预检的 safe/unsafe/ignored 文件与 `canApply`；确认后才提交；
    应用结果显示 Host 的 `response`。
  - stale/拒绝/失败统一显示「已过期（会话已更新），请重新操作」或 Host reasonCode/message。
  - 目标 scope 优先取目标 pane 的 workspace 绑定，缺失才回落当前 active workspace。

### 布局修复

- 修复工作台根 Row、主区 Row/侧栏/分隔条把 `Fill()` 与固定 `Width` 混用导致三个 Fill 子项均分宽度
  的问题：侧栏/分隔条/侧面板改 `FillHeight()`，主内容与 pane 保持 `FillWidth()`。多 pane 与时间线
  现在获得实际可用宽度。

## 3. 所有者与事件顺序

```mermaid
flowchart LR
  Host["zcode-cli rowsRange / fileRewindPreview"]
  Proj["contracts.ConversationProjection<br/>rows 窗口 + 首行锚点"]
  Ctl["app.SessionCommandController<br/>CAS 信封 + 分页合并"]
  List["ui.ListState[session]<br/>滚动/测高/跟随"]
  UI["workbench 时间线"]

  Host -->|rowsRange| Ctl
  Ctl -->|ApplyOlderRows(anchor)| Proj
  Proj -->|行快照| UI
  UI -->|Key=turnId / FollowEnd| List
  UI -->|fork/edit/retry/rewind| Ctl
  Ctl -->|baseRevision+baseLogEpoch| Host
```

```mermaid
sequenceDiagram
  participant U as 用户
  participant L as ui.List
  participant C as SessionCommandController
  participant P as ConversationProjection
  participant H as Host

  U->>L: 上翻到顶
  L-->>C: LoadOlder(anchor=firstRowId)
  C->>H: conversationRowsRange(beforeRowId)
  H-->>C: rows + hasMore + atLogEpoch
  C->>P: ApplyOlderRows(anchor, rows)
  alt 锚点仍一致
    P-->>L: 前插历史行，Key 保持阅读位置
  else 锚点已变化
    C-->>U: 丢弃迟到分页
  end
  U->>C: 分叉/编辑/重试/回滚
  C->>H: 行目标 CAS 命令
  H-->>C: accepted / stale / rejected
  C-->>U: 成功 / 已过期提示
```

规则：

- **唯一所有者**：行窗口与首行锚点在 `ConversationProjection`；滚动/展开/查找是 UI 局部状态。
- **只读分页**：rowsRange 不改 revision，不进入账本；只有 CAS 行目标命令进入提交路径。
- **锚点守卫**：分页结果只在首行未变时合并；stale 不重试、不修补。
- **CAS 不降级**：行目标命令始终带 revision+logEpoch；stale 显示给用户，不伪装成功。
- **多 pane 隔离**：每个 session 独立 ListState；查找只作用于聚焦 pane 的 session。

## 4. 分层与文件

| 层 | 文件 | 职责 |
| --- | --- | --- |
| contracts | `conversation_queries.go` | rowsRange 与文件回滚预检严格解码、行目标模型 |
| contracts | `conversation_rows_state.go` | `ApplyOlderRows` 锚点守卫与前插 |
| contracts | `session_command.go` / `command_ack.go` | 行目标命令类型、baseLogEpoch 约束、ACK 结果 |
| contracts | `pane_layout_ops.go` | `RebindPaneSession`（分叉后原地切换，含 primary） |
| ports | `command.go` | `ConversationQueryGateway` |
| transport | `command_client.go` | `RowsRange` / `PreviewFileRewind` |
| app | `session_actions.go` | LoadOlder、CAS 行目标动作、回滚预检 |
| app | `layout_commands.go` | `RebindPaneSession` |
| ui | `conversation_view.go` | List 虚拟化、live tail、跳到底部、骨架、分页入口 |
| ui | `conversation_find.go` | 查找命中统计、导航、边界提示、历史预取 |
| ui | `conversation_actions.go` | 复制菜单、动作按钮、CAS 调用与 stale 显示 |
| ui | `conversation_action_panels.go` | 编辑提问与文件回滚预检面板 |

## 5. 验收

| 场景 | 期望 |
| --- | --- |
| 跟随尾部 | 新行/流式增长时列表跟随底部；用户上翻后不被拉回 |
| 跳到底部 | 上翻后出现「跳到底部」，点击恢复跟随 |
| 折叠保持位置 | 展开/收起工作、推理、工具时点击行保持在指针下 |
| 阅读位置 | 历史前插/分屏 resize 后 Key 保持阅读位置，不跳到顶部 |
| 冷开 | 已加载为空但总数 >0 时显示骨架，不空白 |
| 历史分页 | 到顶自动预取一页；显式按钮可用；失败/在途不重复请求 |
| 迟到分页 | 首行锚点变化时整批丢弃并提示，不拼旧分支 |
| 查找 | Ctrl/Cmd+F 打开；命中数/当前轮可见；上下移动滚动到轮并高亮 |
| 查找边界 | 只统计已加载消息；清空 query 后高亮和计数立即失效 |
| 分叉 | 目标 rowId+entityId；成功原地进入 child session；stale 显示已过期 |
| 编辑 | 保留文件/回滚文件两种模式；空内容拒绝；stale 不提交本地假成功 |
| 重试/反馈 | CAS 提交；stale/拒绝可见；不误杀后续 run |
| 文件回滚 | 先预检；unsafe 文件跳过并展示原因；canApply=false 不允许确认；应用结果来自 Host |
| 多 pane | 每个 session 独立滚动状态；查找只在聚焦 pane 生效 |
| 布局 | 侧栏/侧面板固定宽度，主区与 pane 占满剩余宽度 |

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
  - `contracts/conversation_queries_test.go`：rowsRange 严格解码与非法行拒绝；文件回滚预检
    safe/unsafe/ignored 与未知 reason 拒绝；行目标命令 baseLogEpoch 约束；applyFileRewind ACK
    预检解析；`ApplyOlderRows` 锚点守卫。
  - `ui/workbench/conversation_actions_test.go`：Markdown/任务/代码/文件链接/不安全链接渲染；
    复制 Markdown、复制代码；右键「复制整轮」；分叉 CAS 信封与 child pane 绑定；编辑提交
    preserve 模式；回滚预检与确认；stale 提示；查找命中数；历史分页合并。
  - `ui/workbench/markdown_test.go`：块/行内/流式/特殊块/高亮单元用例。
- `pnpm native:vet`：通过。
- `pnpm architecture:check --changed`：0 violations；新增文件均 <400 行。
- 未执行：真实 Host 端到端分页/分叉/回滚（本环境无可用会话 fixture）；真实链路证据随 ND48。
- 未交付：轮内逐行虚拟化（当前以轮为列表项，超长单轮一次构建）；会话目录完整性查询
  （plans/目录页只读查询）未接入，查找边界仍以已加载窗口为准；真实文件打开/编辑器跳转
  （ND21）；远端/手机并发动作（ND45）。
