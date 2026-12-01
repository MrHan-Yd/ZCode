# ND09 workspace、任务列表、导航与全局搜索

**状态：已完成（2026-12-01，数据面与模型竖切；界面为最小可用，长尾项见延期）。**

本记录对应 [reconstruction-tasks.md](../reconstruction-tasks.md) 的 ND09。目标是把原版工作台的
workspace 选择、任务列表、前后导航和 Command Center 搜索在原生侧打通，同时保持
`workspaceIdentity` 隔离、服务端任务事实与 UI 选中分离、旧查询结果不污染当前查询。

## 1. 取证结论

| 事实 | 证据 |
| --- | --- |
| 原生 stdio Host 暴露 `zcode-task`（`IZCodeTaskService`）、`file`、`setting`，但不暴露 Electron 专属的 `window-controller` | `packages/server/src/stdio.ts`、`packages/services/src/node.ts:2531` |
| `listTaskList(kind, workspaceScopes, sortBy, search, limit)` 在 Host 侧按 kind 过滤 membership，并按 title/正文做 LIKE 搜索、返回 `searchSnippets` | `packages/services/src/session/taskIndexRepo.ts:1893` |
| 任务事实唯一持久来源是 `tasks-index.sqlite`；原生只读投影，不新增写入路径 | `packages/services/src/session/taskIndexRepo.ts` |
| `searchWorkspaceFiles(rootPath, workspaceIdentity, query, limit)` 由 Host 做有界候选匹配并自带 latest-token 中止 | `packages/services/src/file/fileService.ts:618` |
| `recentProjects` 属于 `AppSettings`，最多 10 条，由 setting service 持久化 | `packages/shared/src/protocol.ts:241`、`packages/ui/src/hooks/useSettingService.ts:194` |
| 原版 Command Center 无 provider 抽象、无防抖；靠请求 serial 丢弃迟到结果，失败保留上次列表 | `packages/ui/src/hooks/useGlobalTaskList.ts:110-213`、`packages/ui/src/command-center/CommandCenterDialog.tsx:162-193` |
| 原版前后导航是 cursor 栈（task/automations/plugin-store，上限 50），删除目标后跳过并从历史移除 | `packages/ui/src/lib/taskNavigationHistory.ts` |
| `sessions-index` 的 liveStatus/activity 需要真实会话，不在 ND09 数据面内 | ND15 |

## 2. 范围

### 本轮交付

- 任务列表：按打开 workspace scopes 聚合查询 `pinned / timeline / active / archived`，支持搜索与
  `created/updated` 排序；`pin`、`unread`、`archive`、`unarchive`、`rename`、软删除；workspace 事件失效。
- workspace：打开标签集合、当前选中、`recentProjects` 读取与写回、目录可用性（存在/不可读）、
  打开文件夹（原生目录选择器）。
- 导航：task 条目的前后导航，删除目标从历史移除后继续。
- 全局搜索：命令（内存注册表）、会话（Host `listTaskList` 搜索）、文件（Host
  `searchWorkspaceFiles`）；`>`/`#`/`@` 前缀、scope tab、分区预览 3 条、上限 80、每 workspace 的
  搜索历史（最多 20、大小写不敏感去重、裸前缀忽略）。
- 界面：左侧栏（项目/普通聊天分区、置顶、归档视图）与 Command Center 覆盖层；键盘打开/关闭与上下选择。

### 延期登记

- 真实会话的 `liveStatus/activity/pending`、任务内会话内容查找：ND15（不得用历史结果伪造运行状态）。
- 自定义分组（task groups）与拖拽排序、布局：ND10/ND15。
- Changes 范围的任务内查找：ND22（Git 事实）。
- 远端 workspace 与 `remoteSessionId` 路由：ND35/ND45；本轮的 scope 合同已保留 identity 字段。
- 打开标签持久化、快捷键全集与设置页：ND31；新建 draft/session：ND15。
- 自动化/插件商店导航条目与命令：ND40/ND33/ND34；本轮只保留 entry kind 与禁用命令。

## 3. 所有者与事件顺序

```mermaid
flowchart LR
  Host["Host: tasks-index.sqlite<br/>IZCodeTaskService / IFileService / ISettingService"]
  Client["transport.WorkbenchClient<br/>zcode-task · file · setting"]
  Tasks["app.TaskListController<br/>查询结果 + serial + 失效代"]
  Workspaces["app.WorkspaceController<br/>打开 scope / 选中 / recentProjects"]
  Nav["contracts.NavigationHistory<br/>cursor 栈"]
  Center["app.CommandCenterController<br/>scope/query/结果/历史"]
  View["ui/workbench 视图<br/>只读投影"]

  Host --> Client --> Tasks
  Host --> Client --> Center
  Client --> Workspaces
  Tasks --> View
  Tasks --> Center
  Center --> View
  Nav --> View
  Workspaces --> View
```

```mermaid
sequenceDiagram
  participant V as View
  participant T as TaskListController
  participant C as WorkbenchClient
  participant H as Host
  V->>T: QueryAsync(query)
  T->>T: serial[key]++ ; 记录 in-flight key
  T->>C: ListTaskList(ctx, query)
  C->>H: zcode-task.listTaskList(scope…)
  H-->>C: 结果或错误
  C-->>T: 结果或错误
  T->>T: serial 仍是当前值才写 latest-good；失败保留上次结果
  T-->>V: Update(重绘)
  H-->>C: onDynamicWorkspaceEvent(scope)
  C-->>T: Invalidate(scope)
  T->>T: 删除覆盖该 workspace 的缓存并 bump version
```

规则：

- `TaskListController` 是列表查询结果的唯一所有者；视图和 Command Center 只读取，不各自缓存。
- 身份 key 统一 `workspaceIdentity?.trim() || workspacePath`；同路径不同 identity 的 scope 分开缓存。
- 失败不清空上次成功结果；迟到结果按 serial 丢弃。
- 失效只按 workspaceKey 覆盖；不得因一个 workspace 的事件清掉其他 scope 的结果。

## 4. 分层与文件

| 层 | 文件 | 职责 |
| --- | --- | --- |
| contracts | `workbench.go` | scope、query/result、task meta/address/mutation、文件条目、设置投影 |
| contracts | `navigation.go` | cursor 栈、去重、截断、删除目标跳过 |
| contracts | `command.go` | 命令模型、scope 前缀解析、匹配规则 |
| contracts | `search_history.go` | 历史条目归一化、去重、上限 |
| ports | `workbench.go`、`search_history.go` | Host 数据面与历史存储接口 |
| transport | `workbench_client.go`、`allowlist.go` | `zcode-task`/`file`/`setting` 调用与 workspace 事件 |
| app | `task_list.go`、`workspace.go`、`navigation.go`、`command_center.go` | 单一所有者与查询/失效编排 |
| platform | `search_history_store.go`、`directory_check.go` | 隔离根下的 JSON 历史文件、目录可用性 |
| ui | `workbench/*.go` | 侧栏、任务行、Command Center 覆盖层 |
| cmd | `main.go` | Host ready 后装配，Host 不可用降级 |

## 5. 验收

| 场景 | 期望 |
| --- | --- |
| 真实 Host 列表 | `listTaskList` 返回 pinned/timeline/archived 分区正确，搜索命中标题与正文 |
| 旧查询迟到 | 新查询先返回后，旧查询结果不得覆盖；失败保留上次列表并记录错误 |
| workspace 事件 | 只失效事件覆盖的 workspace；其他 scope 缓存保留 |
| 同路径不同 identity | 两个 scope 的结果与选中互不串线 |
| 变更操作 | pin/unread/archive/unarchive/rename/软删除后列表刷新；失败不改写已提交结果 |
| 导航 | back/forward 顺序正确；目标已删除时移除并继续；无历史时禁用 |
| Command Center | `>`/`#`/`@` 覆盖手工 tab；空查询显示历史；>3 条才出现“更多”；禁用命令可见不可选 |
| 文件搜索 | 仅当前 workspace；迟到/失败不污染会话结果 |
| 目录不可用 | 标记不可用并禁用新建任务，不替换 identity |

## 6. 验证命令

```bash
pnpm native:test
pnpm native:vet
pnpm native:fmt-check
pnpm architecture:check --changed
pnpm typecheck
pnpm lint
pnpm native:test:integration   # 需要先准备 host runtime/bundle
```

## 7. 验证结果（2026-12-01）

- `pnpm native:test`：contracts/app/platform/transport/ui 全部通过（纯单测；真实 Host 由集成测试覆盖）。
- `pnpm native:test:integration`：`TestWorkbenchRealHost` 通过（0.98s），真实 Host 上 `listTaskList`、
  `searchWorkspaceFiles`、`setting.get/update` 与 `onDynamicWorkspaceEvent` 订阅/关闭均成功。
- `pnpm native:vet`、`pnpm native:fmt-check`：通过。
- `pnpm architecture:check --changed`：0 violations（main.go 拆出 `cmd/zcode-native/workbench.go`）。
- `pnpm typecheck`：通过；`pnpm lint`：0 errors，69 warnings（与既有基线一致）。
- 已交付界面：左侧栏（置顶/项目/最近/workspace 行/任务行/归档视图）与 Command Center 覆盖层
  （输入、四个 scope tab、分区预览与“更多”、禁用命令可见、搜索结果列表键盘选择、搜索历史）。
- 未交付：任务内会话内容查找（ND15）、自定义分组与拖拽（ND10）、文件/会话内容跳转高亮（ND21/ND15）、
  真实运行状态（ND15）、远端 workspace（ND35/ND45）。

