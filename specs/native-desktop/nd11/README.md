# ND11 本地草稿、编辑状态与 scope 转移

**状态：已完成（2026-12-01，草稿模型/持久化/scope 规则竖切；富文本与附件移交见延期）。**

本记录对应 [reconstruction-tasks.md](../reconstruction-tasks.md) 的 ND11。目标是在原生侧建立
composer 草稿的唯一事实源：草稿保留正文、编辑器状态、mention、模式、计划、模型、编排意图与
变更标记；按 workspace identity + session 隔离，并复刻新任务 `__draft__`、分享导入、新 session
交接与 workspace 转移的规则。

## 1. 取证结论

| 事实 | 证据 |
| --- | --- |
| 草稿不是单个字符串：保存 `text`、`editorStateJson`、`mention`、`mode`、`planEnabled`、`modelSelection`、编排意图、`lastPlanTransitionId`、`lastPermissionGrantId`、`updatedAt` | `packages/ui/src/v4/composer/composerDraftStore.ts` |
| 存储键是 workspace 身份 key（`identity?.trim() \|\| path`），scope id 为 `sessionId`，未首发为 `__draft__`；同路径不同 identity 分开 | 同上 `getV4ComposerDraftStorageKey` |
| `mode` 是“已初始化”标记；持久化 `plan` 读回为 `build` + `planEnabled=true`；模型选择坏了也尽量保留 provider/model 身份 | 同上 `readDraft` |
| 空草稿从 scope 中删除；`initializeFromNewTask` 只在没有 mode 时保留 | 同上 `persistV4ComposerDraft`、`readDraft` |
| 正文/配置更新属于当前 scope；旧 scope 的延迟编辑器回调直接丢弃 | `useDraftConfigControl.ts` 的 `updateComposerDraft` |
| 首发被接纳后先把完整 Root 草稿写入真实 session scope，再删除 Root；目标写失败则不删来源 | `useDraftConfigControl.ts` 的 `promoteComposerDraft` |
| 分享导入创建 session 后：复用会话或已有草稿不覆盖；否则从 Root 继承 mode/plan/model，或只标记 `initializeFromNewTask`，且不带正文 | `newTaskDraft.ts` 的 `seedImportedSessionDraft` |
| workspace 转移只对 Root 草稿、按 source/target identity key 匹配一次；转移后正文、编辑器状态与 mention 保留 | `composerDraftWorkspaceTransfer.ts`、`ConversationComposer.tsx` scope 切换段 |
| 附件不进入草稿持久化：objectUrl/File 不可序列化，localPath 附件重启后归属难校验 | `composerDraftStore.ts` 文件头裁决 |
| 提交时先占用并隐藏草稿，发送失败才恢复；用户在等待期间的新输入优先于失败回包 | `ConversationComposer.tsx` 的 `claimSubmittedDraft` / `restoreSubmittedDraft` |

## 2. 范围

### 本轮交付

- 草稿模型：正文、`editorStateJson`、mention、mode/plan、模型选择（provider/model/reasoning）、
  编排开关/团队/已触碰标记、计划与授权变更标记、`initializeFromNewTask`、`updatedAt`。
- scope：`workspaceIdentity?.trim() \|\| workspacePath` + `sessionId`（未首发归一为 `__draft__`）；
  同路径不同 identity 不串线。
- 严格 sanitize：长度上限、mode/mention category/模型身份校验、团队去重与上限、空草稿删除、
  `plan → build + planEnabled` 归一、`initializeFromNewTask` 仅在无 mode 时保留。
- 持久化：`<userDataRoot>/drafts/composer.json`，版本 1，按 workspace 分组保存多 scope；原子
  临时文件 + rename；损坏或版本不符整体回空文档，单条不合法只丢该条；启动异步加载一次，
  加载前已有本地变更时丢弃恢复结果。
- 唯一所有者 `app.DraftController`：读取、更新、按 revision 的迟到结果守卫、显式清空、
  新 session 原子提升、分享导入种子、workspace Root 转移、退出同步 Flush。
- 最小界面：草稿 pane 的多行输入区；按活动 workspace 恢复/保存 Root 草稿，切换工作区后
  恢复到对应草稿。

### 延期登记

- 富文本编辑器、mention 插入、IME 与完整快捷键：ND12；本轮 `editorStateJson` 只作为不透明
  字符串保留，原生编辑器状态格式在 ND12 定稿。
- 真实 session 创建、发送/失败回包、`promote` 的 UI 接线：ND15；本轮提供控制器命令与测试。
- 附件草稿与“新 session 附件移交”：附件不进入草稿；`AttachmentRegistry` 目前只有
  Attach/Detach，没有按新 session 重绑定的 API，移交随 ND15/ND45 补齐，本轮不伪造。
- 发送失败恢复的 UI 时序：ND15（提交占据/恢复属于发送链路）；本轮以 revision 守卫保证
  迟到结果不覆盖新输入。
- 远程 workspace 草稿的跨 Host 同步：ND35/ND45；本轮草稿是窗口本地事实。

## 3. 所有者与事件顺序

```mermaid
flowchart LR
  Store["platform.FileDraftStore<br/>drafts/composer.json 原子读写"]
  Drafts["app.DraftController<br/>草稿唯一所有者"]
  UI["ui/workbench 草稿输入"]
  Import["分享导入 / 新 session（ND15）"]

  Store -->|Load 一次| Drafts
  Drafts -->|每次变更 schedule| Store
  UI -->|Update/Clear| Drafts
  Drafts --> UI
  Import -.->|SeedImported / Promote| Drafts
```

```mermaid
sequenceDiagram
  participant V as View
  participant D as DraftController
  participant S as FileDraftStore
  V->>D: Snapshot(scope) / Revision(scope)
  V->>D: Update(scope, apply) 或 UpdateIfRevision(scope, rev, apply)
  D->>D: 纯归一 + 空草稿删除 + revision++
  D-->>V: 新快照（下一次读取）
  D->>S: 异步保存完整文档（单写协程，丢弃过期中间态）
  Note over D,S: 启动先 Load；Load 前已有本地变更则丢弃恢复文档；Flush 供退出同步落盘
```

规则：

- `DraftController` 是窗口内草稿的唯一所有者；视图与导入流程不缓存第二份可写状态。
- scope key 在调用点捕获；迟到回调必须带捕获的 scope 与 revision，不能用完成时的当前 UI scope。
- `UpdateIfRevision` 在 revision 不匹配时返回 false 且不写入；这是迟到异步结果的唯一入口守卫。
- 提升（Root → session）在同一锁内先写目标再删来源，一次保存信号；目标与来源必须同 workspace
  且来源必须是 `__draft__`。
- workspace 转移先匹配并消费 pending 请求，再移动 Root 草稿；未匹配的请求不移动任何数据。
- 关闭会话/视图切换不删除草稿；只有显式 `Clear` 或发送成功链路的显式清空才移除 scope。
- 持久化是派生投影：保存失败保留内存态并在下次变更重试，不回滚用户输入。

## 4. 分层与文件

| 层 | 文件 | 职责 |
| --- | --- | --- |
| contracts | `draft.go` | 草稿模型、归一/空判断、深拷贝与等值比较 |
| contracts | `draft_scope.go` | scope key、workspace 转移请求匹配 |
| contracts | `draft_document.go` | 文档容器、写入/清空、clone 与 workspace 清理 |
| ports | `draft.go` | `DraftStore` 读取/保存接口 |
| app | `draft.go` | 唯一所有者、命令、revision 守卫、加载/保存、Flush |
| platform | `draft_store.go` | 隔离用户数据根下的原子 JSON 文件 |
| ui | `workbench/draft.go` | 草稿输入区、scope 切换恢复与输入同步 |
| cmd | `workbench.go`、`main.go` | 装配 store/controller、退出 Flush |

## 5. 验收

| 场景 | 期望 |
| --- | --- |
| scope 隔离 | 同 workspace 不同 session、不同 identity 的草稿互不影响 |
| 归一 | `plan` 存 `build` + `planEnabled`；坏模型 options 保留 provider/model；空草稿删除 |
| 重启 | 保存后重新加载得到相同正文/编辑器状态/mention/mode/模型/编排意图 |
| 本地优先 | 加载完成前已有 Update，恢复文档不覆盖本地输入 |
| 迟到结果 | 用旧 revision 的异步回包被拒绝，新输入保留 |
| 提升 | Root 提升到新 session 后 Root 删除、目标完整；跨 workspace 或非 Root 拒绝 |
| 分享导入 | 复用会话/已有草稿不覆盖；Root 有 mode 时继承配置不带正文；否则只标记初始化 |
| workspace 转移 | 仅匹配一次、只移动 Root；未匹配不移动 |
| 关闭与切换 | 切换 scope 只读取目标草稿；没有隐式删除路径 |
| 发送失败 | 发送链路随 ND15；控制器提供 Update 回滚与 revision 守卫，迟到失败回包不能覆盖等待期间的新输入 |
| 持久化失败 | 内存不回滚；保存错误不影响后续输入 |
| 损坏文档 | JSON 损坏/版本不符整体回空；单条非法只丢该条 |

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

- `pnpm native:test`：contracts/app/platform/ui/workbench 全部通过；新增
  `draft_test.go`、`draft_persist_test.go`、`draft_transfer_test.go`、`app/draft_test.go`、
  `platform/draft_store_test.go` 与 `ui/workbench/draft_view_test.go`，覆盖 scope 隔离、归一、
  roundtrip、损坏/版本回退、提升/导入种子/转移、加载前本地优先、revision 守卫、保存失败保留内存
  与界面按 workspace 恢复/保存。
- `pnpm native:vet`、`pnpm native:fmt-check`：通过。
- `pnpm architecture:check --changed`：0 violations（contracts 拆为
  `draft.go`/`draft_scope.go`/`draft_document.go`/`draft_persist.go`/`draft_transfer.go`，
  `app/draft.go` 与 `cmd/main.go` 保持在 400 行内）。
- `pnpm typecheck`：通过；`pnpm lint`：0 errors，69 warnings（与既有基线一致）。
- 已交付界面：草稿 pane 多行输入；切换工作区恢复对应 Root 草稿，输入即时写入控制器。
- 已接线：`ExitPersistState` 同步 Flush 布局与草稿；启动异步恢复，加载前本地输入优先。
- 未交付：富文本/mention/IME 与发送链路（ND12/ND15）；附件不进入草稿，新 session 附件移交
  需要 attachment registry 的重绑定能力（ND15/ND45）；远程 workspace 草稿同步（ND35/ND45）。
