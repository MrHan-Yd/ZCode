# ND13 mentions、能力发现与结构化引用

**状态：已完成（2026-12-01，触发词/候选/引用模型/持久化/发送序列化与 composer 插入竖切；目录接入与内容预览见延期）。**

本记录对应 [reconstruction-tasks.md](../reconstruction-tasks.md) 的 ND13。目标是在 ND11 草稿模型与
ND12 编辑器基座之上，建立触发词解析、候选发现、结构化引用模型与 composer 插入路径，使 `/`、`@`、
`$`、`#`、`;` 及其兼容别名在 IME、取消和正文边界下行为稳定，引用不会降级为普通文本。

## 1. 取证结论

| 事实 | 证据 |
| --- | --- |
| 触发符为 `/ @ $ # ;`；`¥`/`￥` 归一为 `$`，全角 `；` 归一为 `;`，但输入层不改写用户字符 | `packages/ui/src/lib/promptInputTriggers.ts` |
| `;` 必须位于行首或空白之后，中文正文与代码里的分号不触发；`@` 允许汉字紧邻，但拒绝 `x.y` 域名形态 query | 同上 `ACTIVE_TRIGGER_RE` / `ACTIVE_MENTION_TRIGGER_RE` |
| 选择候选只替换当前 token 与能对上候选后缀的尾部；空 query 不吞光标后的正文 | 同上 `getActivePromptInputTokenTailLength` |
| 光标只在 token 内移动时不重算 query；文本变化或移出 token 才重算 | `packages/ui/src/mentions/activePromptInputToken.ts` |
| `@` 分组为 plugins/files/whiteboards，`#` 为 sessions，`$` 为 skills；`/` 为 commands；`;` 为提示词库 | `packages/ui/src/mentions/mentionPanelRouting.ts`、`PromptLibraryPlugin.tsx` |
| 候选评分：前缀优先，其次子串，最后子序列；中文 query 只走前缀/子串 | `packages/ui/src/mentions/mentionSearch.ts` |
| 文件候选 label 为 basename、value 为 relativePath，canonical markdown 为 `[basename](relativePath)` | `packages/ui/src/mentions/providers/fileMentionProvider.ts`、`mentionMarkdown.ts` |
| 引用身份只在 destination：`plugin://<name@marketplace>`、`mcp://<server>`、`#sess_…` | `packages/ui/src/mentions/mentionMarkdown.ts`、`packages/shared/src/mcp.ts` |
| 四类上下文引用有独立尾块：`# Code comments:`、`# Web page elements:`、`# Presentation element comments:`（JSON）、`# userselect:`（JSON） | `packages/ui/src/v4/composer/composerPromptContexts.ts` 与四个 `lib/*Context*.ts` |
| 尾块序列化顺序与解析顺序相反：会话选区 → 代码评论 → Web 元素 → PPTX；解析逆序剥离 | 同上 `serializeComposerPromptContexts` / `parseComposerPromptContexts` |
| 当前已有 Host 有界文件搜索 `file.searchWorkspaceFiles` 与 ND09 任务列表，可直接作为 files/sessions 候选来源 | `apps/zcode-native/internal/transport/workbench_client.go` |

## 2. 范围

### 本轮交付

- 触发词纯合同（contracts）：
  - `ExtractActiveTrigger` 复刻 `/ @ $ # ;`、`¥ ￥ ；` 别名、`;` 行首/空白约束与 `@` 汉字域名拒绝。
  - 光标 token 快照、仅移动光标不重算、token 尾替换范围与候选后缀匹配。
- 候选纯合同（contracts）：
  - 9 类候选（files/skills/commands/subagents/whiteboards/sessions/plugins/mcp/prompts）与字段上限。
  - 触发词 → 分组顺序；前缀/子串/子序列评分；中文 query 不做子序列；最佳候选与分组裁剪。
  - mention markdown 构建/解析：file/directory、skill、subagent、session、plugin、mcp、command；
    链接与行内 token 都能还原类型与 destination，非法 plugin id、非法 mcp 名保持 display-only。
- 结构化引用模型（contracts）：
  - 引用类型、destination、label、可见 token、canonical markdown、元数据（workspace 路径/身份、
    remoteSessionId、来源、详情）、stale 与 detached 标记。
  - 引用归一：去空、去重、上限、字段长度；按草稿正文重新定位 token，删除后标 detached，
    撤销恢复正文后可重新挂回。
  - 四类上下文引用的独立序列化/解析，尾块顺序与解析顺序严格相反；非法块整体不解析。
  - `BuildSendPrompt`：先用引用把正文 token 替换为 canonical markdown，再按原顺序追加上下文尾块。
- 草稿集成：
  - `ComposerDraft.References` 持久化与严格 sanitize；空引用不构成草稿；revision/scope 规则不变。
  - `DraftController` 增加引用增删、按类型清空与正文 token 对账；发送草稿走 `BuildSendPrompt`。
- 候选发现（app）：
  - `MentionController` 按 workspace identity + scope + trigger + query 隔离，serial/generation 丢弃
    迟到结果，失败保留上次候选；`@` 走 Host 有界文件搜索，`#` 走任务列表，`/` 走内置命令表。
  - 其余目录（plugins/skills/subagents/whiteboards/mcp/prompts）保留公开 catalog 端口；当前无数据源
    时返回空候选并提示接入任务，不伪造条目。
- composer 界面：
  - 输入下方内联候选面板：分组标题、加载/错误/空状态、选中高亮、点击与 Up/Down/Enter/Tab/Escape。
  - 触发词按光标前缀解析，组合态不打开/不拦截；选择只替换 token 与匹配尾部，并在前方按需补空格。
  - 引用 chip：显示 label、类型、stale/detached 状态，支持单项移除与全部移除。
  - `+` 入口打开引用分组菜单（文件/Skills/会话/命令/提示词），选择后插入对应触发符并聚焦输入。

### 延期登记

- 真实发送、创建 session、草稿提升：ND15。本轮 `SubmitDraft` 仍只接收 `BuildSendPrompt` 结果。
- 附件、粘贴图片与 `+` 的文件选择：ND14。
- 浮动候选窗与锚点定位、插件图标、虚拟列表与逐键查询防抖：界面/性能抛光随 ND23；本轮内联面板
  已覆盖键盘与候选语义，文件搜索由 Host 限额。
- plugins/skills/subagents/whiteboards/mcp/prompts 的真实目录：随 ND31（设置/插件）、ND33/ND34
  （skills/subagents/mcp）、ND29/ND30（workflow/whiteboard）、ND43（提示词库）接入；本轮只保留端口。
- 四类上下文引用的产生入口（代码评论、Web 元素、PPTX 元素、会话选区）随 ND17/ND20–ND29/ND45；
  本轮完成模型、持久化、尾块序列化、chip 移除与 stale/detached 语义。
- 远端 workspace 的文件候选：Host 搜索当前只覆盖本地连接；远程按 identity 隔离但不伪造结果，
  随 ND45。
- 引用预览定位（打开文件/网页/PPTX 页/会话消息）：随对应内容视图任务；本轮只保存 destination 与元数据。
- 结构化剪贴板往返：复制 chip 再粘贴目前只保留可见 token 文本；删除/撤销通过 detached 对账恢复，
  剪贴板携带引用元数据随 ND23 编辑器端口。
- `/` 当前映射命令中心条目（`/id`），真实 slash 命令目录与 `$`/`@` 插件/Skills 目录随 ND29–ND34/ND43。

## 3. 所有者与事件顺序

```mermaid
flowchart LR
  Trigger["contracts<br/>触发词 + token 快照"]
  Catalog["contracts<br/>候选评分/分组/markdown"]
  Ref["contracts<br/>结构化引用 + 尾块"]
  Mention["app.MentionController<br/>候选查询唯一所有者"]
  Draft["app.DraftController<br/>草稿与引用唯一所有者"]
  Host["Host file.searchWorkspaceFiles"]
  Tasks["TaskListController"]
  UI["workbench draft 面板/chip"]

  Trigger --> UI
  Catalog --> Mention
  Mention --> Host
  Mention --> Tasks
  Mention --> UI
  Ref --> Draft
  Draft --> UI
  UI -->|接受候选/移除 chip| Draft
```

```mermaid
sequenceDiagram
  participant E as MyGo 编辑器
  participant V as workbench.View
  participant M as MentionController
  participant D as DraftController
  participant H as Host
  E->>V: 帧构建（文本 + 光标）
  V->>V: 解析 active token（组合态跳过）
  V->>M: QueryAsync(scope, trigger, query)
  M->>H: file.searchWorkspaceFiles（仅 @，有界）
  M->>M: 合并 catalog + 过滤/分组
  M-->>V: notify → 下一帧快照
  E->>V: Enter/Tab/Up/Down/Escape（OnTextKey）
  alt 面板打开
    V-->>E: 导航/接受/关闭，吞键
    V->>V: 记录 pending 替换（token+尾部）
  else 面板关闭
    V-->>E: 继续 ND12 快捷键路由
  end
  V->>E: 下一帧 ReplaceText + SetTextSelection
  V->>D: AddReference（canonical markdown/元数据）
  D->>D: 按正文重新定位 token，标 detached
```

规则：

- `MentionController` 是候选查询的唯一所有者；视图只读快照，不在每帧重新发请求。
- 查询 key 必须包含 workspace identity key、scope、trigger、query；同路径不同 identity 不共享结果。
- 迟到结果按 serial 丢弃；失败保留上次成功候选；关闭后不再回调。
- 选中候选只替换当前 token 与匹配尾部，空 query 不吞光标后正文。
- 组合态不打开面板、不拦截 Enter/Escape；组合提交后下一帧再解析。
- 引用身份只来自 destination；label 与路径显示可替换。发送文本中的 mention 由引用 span 决定，
  不靠 label 猜测。

## 4. 分层与文件

| 层 | 文件 | 职责 |
| --- | --- | --- |
| contracts | `mention_trigger.go` | 触发符/别名/边界、token 快照、尾替换 |
| contracts | `mention_markdown.go` | mention markdown 构建/解析与行内 token |
| contracts | `mention_catalog.go` | 候选模型、评分、分组、限制 |
| contracts | `reference.go` | 结构化引用、归一、对账、发送序列化 |
| contracts | `reference_context.go` | 四类上下文引用尾块序列化/解析 |
| contracts | `draft.go` / `draft_persist.go` | `References` 字段、sanitize、往返 |
| app | `mention.go` | `MentionController` 与 Host 文件搜索/catalog 组合 |
| app | `mention_catalog.go` | 命令/会话目录适配（其余空源） |
| app | `draft_reference.go` | 引用增删、按类型清空、发送草稿 |
| ui | `workbench/mention.go` | token 解析、面板状态、导航/接受、pending 替换 |
| ui | `workbench/draft.go` | 草稿输入、引用 chip、`+` 入口接线 |
| cmd | `workbench.go` | 装配 `MentionController` 与 catalog |

## 5. 验收

| 场景 | 期望 |
| --- | --- |
| 触发符 | `/ @ $ # ;` 在行首/空白后触发；`你好；世界`、`foo;bar`、`const a=1;` 不触发 |
| 别名 | `¥skill`、`￥skill` 归一为 `$`；`；rev` 归一为 `;`，正文保留原字符 |
| `@` 边界 | `@foo;bar` 是 mention query；`联系邮箱@example.com` 不触发；中文标点后 `看看，@foo` 触发 |
| 尾替换 | `;go|al` 选 `goal` 只删 `al`；空 query 不删光标后正文；已输入完整候选不删尾 |
| 光标 | 只在 token 内移动光标不重算 query；移出 token 或文本变化才重算 |
| IME | 组合中不打开面板、不拦截 Enter/Escape/方向键；提交后触发词按最终正文解析 |
| 候选 | 分组顺序正确；前缀/子串/子序列排序正确；中文只前缀/子串；空候选显示空提示 |
| 插入 | 选择文件插入 `@basename`，引用保存 relativePath 身份；plugin/mcp 身份来自 destination |
| 引用往返 | 草稿持久化后类型/destination/元数据不丢；token 重定位；删除标 detached，撤销恢复后重挂 |
| 发送 | `BuildSendPrompt` 把 mention token 替换为 canonical markdown，并按原顺序追加四类尾块 |
| 上下文尾块 | 代码评论/Web 元素/PPTX/会话选区分别往返；非法块不吞正文；单删/全删生效 |
| stale | 引用可标记 stale；远端同路径不同 identity 的元数据不串线 |
| 非法目的地 | 非法 plugin id、非法 mcp 名保留 display-only，不回落成文件；空 destination 丢弃 |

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

- `pnpm native:test`：contracts/app/ui 全部通过。新增覆盖：
  - `mention_trigger_test.go`：`/ @ $ # ;`、`¥ ￥ ；` 别名、`;` 行首/空白约束、中文正文与代码分号、
    `@` 汉字域名拒绝、尾部替换、光标仅在 token 内移动不重算、文本变化重算。
  - `mention_markdown_test.go`：file/directory/skill/subagent/session/plugin/mcp/command markdown
    构建与解析、plugin stable id/mcp 名校验、非法 destination 保持 display-only、行内 token 类型。
  - `mention_catalog_test.go`：触发词到分组顺序、前缀/子串/子序列评分、中文只前缀/子串、空 query
    分组预览、扁平导航、文件 label/value/identity 与提示词正文插入。
  - `reference_test.go` / `reference_context_test.go` / `draft_reference_test.go`：token 定位与
    detached/撤销重挂、去重与上限、发送时 canonical markdown 替换、四类上下文尾块往返与顺序、
    非法块不吞正文、引用持久化与坏引用丢弃、仅上下文引用也算非空草稿。
  - `app/mention_test.go`：文件/会话分组路由、失败保留上次候选、迟到 serial 丢弃、远端文件不调
    本地 Host、同路径不同 identity 隔离、命令/会话 catalog 与未接入目录空候选。
  - `app/draft_reference_test.go`：引用增删/按类型清空/stale 标记、重复 mention 保留两条且发送
    全部替换、上下文尾块追加。
  - `ui/workbench/mention_test.go`：候选面板键盘/点击接受、Escape 关闭后 Enter 恢复发送、
    尾部替换与提示词正文插入、Up/Down 选择、代码分号不触发、`+` 入口插入触发符并交还焦点、
    组合态不打开/不接受。
- `pnpm native:vet`、`pnpm native:fmt-check`：通过（gofmt: OK）。
- `pnpm architecture:check --changed`：0 violations；新增 contracts 文件均在 400 行内
  （`mention_catalog.go` 286、`mention_scoring.go` 167、`reference.go` 311、`reference_send.go`
  126、`reference_context.go` 200、`reference_context_parse.go` 275），`app/mention.go` 309、
  `ui/workbench/mention.go` 386。
- `pnpm typecheck`：通过；`pnpm lint`：0 errors，69 warnings（与既有基线一致）。
- 已交付：触发词/别名/token 对账、9 类候选模型与评分分组、mention markdown 与解析、结构化引用
  模型/元数据/stale/detached/持久化、四类上下文尾块序列化与解析、发送文本生成、MentionController
  的 serial 守卫与 Host 有界文件搜索、任务列表/命令 catalog 适配、composer 内联候选面板与
  `+` 入口、引用 chip 单项/全部移除。
- 未交付：真实发送/创建会话/草稿提升（ND15）；附件与 `+` 文件选择（ND14）；plugins/skills/
  subagents/whiteboards/mcp/prompts 真实目录（ND29–ND34/ND43）；浮动候选窗/图标/虚拟列表与结构化
  剪贴板（ND23）；上下文引用的产生入口与预览定位（ND17/ND20–ND29/ND45）；远端文件候选（ND45）。
