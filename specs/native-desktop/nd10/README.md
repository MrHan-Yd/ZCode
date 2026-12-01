# ND10 多 pane、group、side-pane 及布局恢复

**状态：已完成（2026-12-01，数据面与最小界面竖切；多窗口、真实会话拖拽见延期）。**

本记录对应 [reconstruction-tasks.md](../reconstruction-tasks.md) 的 ND10。目标是在原生侧复刻
原版的分屏 pane 树、session workbench group、右侧辅助面板标签，以及布局的保存与恢复；不建立
第二套任务/session 事实，也不因关闭视图而停止运行中的会话。

## 1. 取证结论

| 事实 | 证据 |
| --- | --- |
| pane 布局是二叉分割树：叶子为 pane，分割节点带 direction 与 first 占比；叶子上限 4，占比 clamp 到 25%–75% | `packages/ui/src/v4/paneLayoutTree.ts` |
| primary pane id 固定为 `workspace-main`；primary 不可关闭，关闭后焦点回落 primary；关闭 pane 只退订视图，不停止 session | 同上 `closePane` / `effectiveFocusedPaneId` |
| 同路径不同 identity 的 pane 必须分开：判等用 `workspaceIdentity?.trim() \|\| workspacePath` | `paneWorkspaceKey`、`paneBindingMatchesSession` |
| workbench group 是 2 个及以上 session 的外壳：primary binding 固定，非 primary pane 存 session binding，`sessionIndex` 为 `workspaceKey::sessionId → groupId` 唯一索引 | `packages/ui/src/v4/workbenchGroupStore.ts` |
| group 在关闭 primary、或剩余 pane 少于 2 个时解散；会话已存在于其他 group 时不再重复放入 | 同上 `closeWorkbenchGroupPane`、`splitSessionIntoSnapshot` |
| 布局恢复要求树结构合法、叶子 id 唯一、恰含一个 primary、叶子数 ≤ 4、非 primary 叶子都有绑定；任一不满足整体丢弃，不部分救回 | `paneLayoutPersistence.ts`、`workbenchGroupStore.ts` 的 sanitize 段 |
| 恢复的 session binding 进入 `restoredUnvalidated`，必须经 sessions-index 验证后才确认；该标记只存在于内存，不写回持久化 | `paneLayoutPersistence.ts:152`、`workbenchGroupStore.ts:543` |
| 侧栏标签按 workspace 隔离；`git`/`developer-tools`/`treemapping` 为 workspace 全局标签，browser-use 按 sessionId、子代理/bash 按 rootSessionId、selection/plan/workflow 按 parentSessionId、其余按 ownerTaskId 可见 | `packages/ui/src/lib/workspaceSidePane.ts:1054-1133` |
| 标签关闭后 active 回退到原下标最近的标签；重新打开来自最近关闭列表，上限 8，排除 selection-side-chat 与 browser-use | `workspaceSidePane.ts:2018-2048`、`useAppPanels.ts:1321-1348` |
| 标签溢出阈值为最小宽度 60px + 间距 4px；treemapping 在状态边界被过滤，selection-side-chat 恢复时回填 ordinal | `app-shell/sidePaneLayout.ts`、`workspaceSidePane.ts:564-621` |

## 2. 范围

### 本轮交付

- pane 布局：二叉分割树、`row`/`column` 拆分、`left/right/up/down` 方位拆分、占比 clamp、
  4 pane 上限、焦点、关闭塌缩、draft/session 绑定替换、按 session 打开且已存在时聚焦。
- workbench group：从两个 session 或现有 pane 布局提升、加入/拆分、关闭、焦点、绑定、确认恢复、
  active group、session 唯一索引、<2 pane 解散。
- 会话放置解析：context-menu 与 drag 两种模式；已在本 group 聚焦、已在本布局聚焦、已属其他 group、
  达到上限、primary 被占用等分支按原版区分，drag 不允许“已存在就聚焦”。
- 布局恢复：`<userDataRoot>/layout/workbench.json` 原子读写；损坏或结构不合法时整体回初始布局；
  恢复的 binding 标注 `RestoredUnvalidated`，确认/丢弃接口留给 ND15 的真实 session 校验。
- 右侧面板：19 种标签类型的状态模型、按 workspace 与 owner 的可见性、激活、关闭当前/其他/全部、
  重排、最近关闭与重新打开、横向溢出判定；按 workspace 的内存态与 LRU 上限。
- 最小界面：分割树渲染、焦点边框、拆分/关闭按钮、4px 比例拖动条（提交制，取消不改布局）、
  右侧标签条、溢出总览、标签关闭与重开、占位内容。

### 延期登记

- 真实 session 的创建、拖入分屏、readOnly 子会话 pane：ND15/ND20；本轮只提供 binding 合同与
  模型/控制器接口，界面入口在有真实会话后接上。
- 恢复 binding 的存在性校验：ND15（sessions-index 就绪后调用 `ConfirmRestoredPane` / 丢弃）；
  ND10 不会用历史结果伪造在线状态。
- 各标签的正文实现：终端 ND23、预览 ND24–ND27、浏览器 ND28、编排/工作流 ND29–ND30、
  子代理目录 ND20；本轮统一占位，不把占位当功能完成。
- 多窗口宿主拆分（ND07/ND08 登记的延期）：ND10 本轮只做单窗口布局；多窗口需要每个窗口独立
  `HostManager` 与 runtime 装配，单独跟进，不在本轮伪装为已完成。
- 跨 group 拖拽的指针命中判定与动画：模型已提供放置解析和取消语义；界面接线待真实 session 后补。
- 布局持久化不包含侧栏标签：与原版一致，标签是 workspace 内存态；持久化只覆盖 pane 树与 group。

## 3. 所有者与事件顺序

```mermaid
flowchart LR
  Store["platform.FileLayoutStore<br/>workbench.json 原子读写"]
  Layout["app.LayoutController<br/>paneLayout + groups + sidePane 内存态"]
  UI["ui/workbench 视图<br/>只读快照"]
  Host["ND15 session 校验<br/>（后续）"]

  Store -->|Load 一次| Layout
  Layout -->|每次变更 schedule| Store
  UI -->|split/focus/close/ratio/tab 命令| Layout
  Layout --> UI
  Host -.->|Confirm/Drop restored| Layout
```

```mermaid
sequenceDiagram
  participant V as View
  participant L as LayoutController
  participant S as FileLayoutStore
  V->>L: SplitPane/ClosePane/SetRatio/OpenSidePaneTab
  L->>L: 纯转移函数（无变化返回原引用）
  L-->>V: Update（重绘）
  L->>S: 异步保存最新文档（单写协程，丢弃过期中间态）
  Note over L,S: 启动时先 Load；Load 前已有用户变更则丢弃恢复文档
```

规则：

- `LayoutController` 是窗口内布局、group 外壳与侧栏标签的唯一所有者；视图不缓存第二份。
- 纯树/side-pane 转移在 `contracts`，无 IO；恢复校验与持久化由 `app` 通过 `ports.LayoutStore` 驱动。
- 关闭 pane/标签只影响视图归属；session 生命周期与任务事实仍归 CLI/runtime（ND15 接入）。
- 恢复标记只存在内存，任何持久化路径都不得写回；确认/丢弃必须由 session 事实驱动，不靠超时。
- 持久化是派生投影：保存失败保留内存态并在下次变更重试，不回滚用户操作。

## 4. 分层与文件

| 层 | 文件 | 职责 |
| --- | --- | --- |
| contracts | `pane_layout.go` | pane 树、拆分/关闭/焦点/占比/binding、session 查找 |
| contracts | `workbench_group.go` | group 外壳、session 索引、放置解析、提升与解散 |
| contracts | `layout_persist.go` | 布局文档 DTO、严格 sanitize、恢复标记、序列化 |
| contracts | `side_pane.go` | 19 类标签、可见性、激活/关闭/重排/最近关闭/溢出 |
| ports | `layout.go` | `LayoutStore` 读取/保存接口 |
| app | `layout.go` | 唯一所有者、命令、恢复、去重持久化、侧栏标签内存态 |
| platform | `layout_store.go` | 隔离用户数据根下的原子 JSON 文件 |
| ui | `workbench/layout.go` | 分割树渲染、比例拖动、pane 操作 |
| ui | `workbench/side_pane.go` | 标签条、溢出总览、关闭/重开 |
| cmd | `workbench.go` | 装配 layout store/controller 并注入视图 |

## 5. 验收

| 场景 | 期望 |
| --- | --- |
| 拆分与上限 | 任意叶子按四方位拆分；第 5 个 pane 被拒绝；占比始终 25%–75% |
| 关闭与焦点 | 关闭非 primary 塌缩兄弟子树；primary 不可关；焦点回退有效 pane |
| 拖拽取消 | 比例拖动只在结束后提交；取消或非拖动点击不改变布局 |
| 同路径不同 identity | 两个 scope 的 pane/session 判等不串线；group sessionIndex 分开 |
| group 生命周期 | 两 session 建组；重复 session 拒绝；关闭到 1 pane 解散；关闭 primary 解散 |
| 放置解析 | 已在本 group/本布局的 session 聚焦；其他 group 的 session 不改归属；drag 模式不聚焦已存在目标 |
| 恢复 | 合法文档恢复后 binding 为待验证；损坏、重复叶子、缺 primary、>4 pane、缺绑定整体丢弃 |
| 持久化失败 | 内存布局不回滚；保存失败不重试风暴；恢复标记不落盘 |
| 侧栏可见性 | 全局标签跨 owner 可见；owner 标签只在本会话可见；workspace 过滤不串线 |
| 标签操作 | 关闭 active 回退最近下标；关闭其他只影响可见标签；最近关闭上限 8；selection/browser-use 不可重开 |
| 溢出与总览 | 按 60px/4px 计算溢出；总览可激活任意标签 |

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

- `pnpm native:test`：contracts/app/platform/transport/ui 全部通过；新增
  `pane_layout_test.go`、`workbench_group_test.go`、`layout_persist_test.go`、`side_pane_test.go`
  与 `app/layout_test.go`，覆盖拆分/上限/塌缩/占比、group 生命周期、恢复标记、严格 sanitize、
  标签可见性与最近关闭、加载前本地变更优先。
- `pnpm native:vet`、`pnpm native:fmt-check`：通过。
- `pnpm architecture:check --changed`：0 violations（`native` Go 模块；拆分出
  `pane_layout_ops.go`、`workbench_group_snapshot.go`、`side_pane_state.go` 以满足 400 行上限）。
- `pnpm typecheck`：通过；`pnpm lint`：0 errors，69 warnings（与既有基线一致）。
- 已交付界面：分割树渲染与焦点、右拆/下拆、关闭面板、4px 比例拖动（结束提交、取消回滚）、
  右侧标签条与总览、关闭当前/其他/全部、重开最近关闭；标签正文为占位。
- 已接线：`ExitPersistState` 同步 Flush 布局；启动时异步恢复，恢复前本地变更优先。
- 未交付：真实 session 拖入分屏与 `restoredUnvalidated` 的存在性校验（ND15）、各标签正文
  （ND20–ND30/ND43）、多窗口宿主拆分（单独跟进；ND07/ND08 的延期项继续保持登记）。
