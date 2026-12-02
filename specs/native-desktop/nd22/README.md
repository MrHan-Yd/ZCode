# ND22 Git 工作区、提交/网络和历史图谱

**状态：已完成（2026-12-02，Git 工作区/提交网络/历史图谱竖切；含合成仓库真实 Host 与 headless 界面验证）。** 对应 [任务书](../reconstruction-tasks.md) ND22，依赖 ND04、ND10、ND20–ND21。全部实现留在 `native/mygo`；原版、生产数据及现有 Git 服务不改写。

## 1. 当前源码合同与任务文字校正

- Git 事实和副作用由 Node `IGitService` 唯一拥有，公开 channel 为 `git`，调用参数为位置数组 `[params]`。来源：`packages/services/src/git/git.ts`、`packages/shared/src/git.ts`。
- 公开能力为 summary/workspace-kind、refresh、changes/diff/ignored-paths/branch-comparison、local-branches/switch/create、commit-graph/filter-options、stage/unstage/discard、generate-commit-message/commit/push/pull/identity。没有 fetch、amend、stash、reset、任意 commit diff 或 Git 事件接口；不为原生化新增这些动作。
- 更改源分 `unstaged`、`staged`、`branch`、`last-turn`。`branch`、`last-turn` 为只读；原版 `useGitRepository.ts` 的 last-turn 目前为空，不恢复已移除的轮次写入链路。
- 提交信息当前是 `generateCommitMessage` 的一次性 Promise 结果；`workspace/generateText` 没有流式 ID/事件。任务文字的“流式结果”不代表现有 Git 已提供流式协议。本项忠实保留生成中、完成、错误和取消/旧结果守卫，不伪造流式进度。
- AI 模型选择优先级为设置 `gitCommitMessageModelSelection`、当前 composer 选择、Host preferred selection；独立设置不修改会话模型。模型目录由 `model-selection.getView/onDidChange` 提供，设置的完整编辑入口仍属 ND31。
- Git 更改列表受 workspace 路径边界约束；普通提交弹窗另按当前会话 change summary 非空文件集裁剪。没有 summary/文件集为空时与原版一致，表示无会话限定，不把它误判成“限定零文件”。原生端不能自己扫描整个仓库替代已知会话文件范围。
- 普通提交清单按路径去重，staged 优先；同时存在未暂存余量的行只提交索引内容。提交预览与 AI 消息必须使用同一勾选集、`excludePaths` 和 `stagedPaths`。生成后改变勾选会清掉未人工编辑的生成消息；人工文本保留。空消息点击提交时按原版顺序先生成一次再继续；生成失败不写 Git。分支受阻辅助使用默认 checkpoint 消息，不隐式调用模型。
- discard 当前可见动作是一条文件行的显式破坏性确认；不新增“全部丢弃”、强制切分支或绕过保护。只读源的动作保留但禁用。分支切换使用既有服务保护，结构化 issues 真实显示；受阻后的“先提交再切换”是独立的全 workspace/index 流程，暂存集合包含结构化问题路径，不冒充普通提交的会话子集流程；再次受阻必须保留失败状态。
- 历史详情是现有图谱 DTO 中的 hash、parents、refs、subject、author、时间；没有正文/任意历史文件 diff 服务，不能伪造详情或直接执行 shell 补数据。

## 2. 实现边界与唯一所有者

| 状态/行为 | 唯一所有者 |
| --- | --- |
| Git 索引、工作树、网络代理/认证、提交、分支、历史查询 | Node `IGitService` |
| workspace 身份、任务、pane/tab | 既有 Workspace/Layout/Session 控制器 |
| Git 查询快照、每 source revision/diff 缓存、请求代际、历史过滤/分页、操作状态、提交草稿/勾选和生成请求 | `app.GitController` |
| 文件目录缓存、展开/选中/搜索和仅看变更过滤 | `app.FileTreeController` |
| 文件树 Git 标记/已删除行 | 读取 GitController 的派生快照，不保存第二份 Git 基线 |
| 弹层可见性、滚动位置、输入控件 buffer | `ui/workbench` 局部状态 |
| Git/模型/设置 RPC 编解码、连接解析 | `transport.GitClient`，只经公开 channel |

- 新纯 DTO/选择/图谱投影放 `internal/contracts/git*.go`；端口放 `internal/ports/git.go`；适配器只执行 RPC；UI 不运行 Git、读 Repo 或自行写设置。
- key 使用 `workspaceIdentity.trim() || workspacePath`；Git 文件参数仍使用真实 `workspacePath`/绝对路径。公开方法只接收它支持的字段；需要 identity 的 graph/generation 请求贯穿 identity。
- 远端未建立相应 Host 路由时 fail-closed，不把同名远端路径交给本地 Git/编辑器；实际远端矩阵随 ND44–ND45。
- 无 Host、非仓库、Git 缺失、不可写/索引锁、二进制/截断/不可用 diff 各显示真实状态，不伪造成功/空仓。服务错误保留 message/code；写操作不自动重放或重试。

## 3. 时序与并发规则

```mermaid
flowchart LR
  U[Git浮层/侧栏/提交弹窗] --> C[GitController 唯一查询/意图 owner]
  C -->|公开端口| T[GitClient]
  T --> H[窗口 Host git / model-selection / setting]
  H --> G[Node Git事实与副作用]
  G -->|结果| C
  C -->|派生变更快照| F[FileTreeController]
  C -->|只读快照| U
```

```mermaid
sequenceDiagram
  participant U as UI
  participant C as GitController
  participant H as Node Git service
  U->>C: refresh(workspace identity)
  C->>C: 请求序号+workspace代际
  C->>H: refresh(includeIdentity,includeBranchComparison)
  H-->>C: 原子 summary/staged/unstaged/branch
  C->>C: 校验代际后更新 source revision、失效旧 diff
  U->>C: stage/unstage 或确认单文件 discard
  C->>C: 串行写门禁、作废早先查询
  C->>H: 冻结 scope+source+path 的命令（不自动重试）
  H-->>C: 成功或真实错误
  C->>H: refresh 对账
  H-->>C: 新事实
  U->>C: 打开提交、勾选、生成信息
  C->>H: generateCommitMessage(同一文件范围/模型)
  H-->>C: 一次性结果
  C->>C: scope/勾选/文本版本仍一致才写入
  U->>C: 确认提交
  C->>H: stagePaths(仅 worktreePaths)
  C->>H: commit(paths,stagedOnly)
  H-->>C: commitHash 或错误
  C->>H: refresh
```

- refresh、diff、branches、graph/filter-options、AI 生成各有独立请求序号；同身份改路径、关闭、重连/换代、filter 修改时旧响应不得写入。
- diff 缓存 key 为 `source + path + dataset revision`，同一路径 staged/unstaged 不能共用。刷新后旧请求不能把旧 patch 写回新 revision。
- 每 workspace 同时至多一个写操作。写期间更改事实标记待刷新；刷新不能把写前快照当成写后成功。操作完成后必须对账。
- discard 确认冻结 source/path/revision，取消不发命令；文件/源/revision 已变时要求重新确认。
- 历史 query 使用完整 filters 指纹与 cursor，分页只追加同一 filter 的结果并按 hash 去重；改变 filter 立即作废旧分页和选中详情。
- 自动刷新消费既有 `file-watcher` 的 metadata watch paths 和 workspace watch；watcher 只做失效。手动刷新/聚焦/重连走同一刷新入口；隐藏/关闭视图解除订阅但不取消已经提交的 Git 操作。

## 4. 用户面

- 工作区 Header 的 Git 入口提供更改、分支、图谱、提交或推送与独立拉取；无有效仓库时保留真实不可用状态。
- Git 侧栏以四种 source 展示文件、M/A/D/U/冲突标记、统计、搜索、展开 diff、复制路径/patch、定位文件；stage/unstage 和单文件 discard 仅作用于可写 source 当前行。
- Diff 原生绘制 unified patch，使用独立代码字号和 diff added/removed 语义色，保留二进制/截断/不可用说明。不能用普通可写编辑器代替只读差异。
- 分支列表/创建/切换、结构化保护错误与受阻提交辅助；网络操作显示真实结果及错误，不 force push。
- 普通提交弹窗总是显示文件清单，含部分暂存余量提示、勾选/全选/全不选、消息输入、AI 生成状态与实际模型、显式提交/提交并推送。未选文件不允许提交；关闭不丢人工草稿。
- 图谱原生绘制节点/父边/分支 refs，固定行高虚拟列表，支持搜索 literal/regex/大小写、分支、作者、日期和分页；详情只显示已取得的 metadata。
- ND21 文件树接入真实 Git 装饰、目录聚合、删除文件行和“仅看变更”；缺 provider/非仓库隐藏无意义开关，Git 失败显示错误而非“0 个变更”。

## 5. 正式测试与验收

1. contracts：DTO 严格枚举/必填/null/非负数、过滤边界、graph lane/merge、每 source scope、Windows/子 workspace 路径、staged 优先、部分暂存、生成选择 key。
2. transport：准确 channel/method/位置参数/identity/模型 options、错误 code 保真、错误 DTO 拒绝、动态重连获取连接、远端 fail-closed。
3. app：refresh/diff/filter/分页迟到结果、source revision、写串行、discard 取消/确认/CAS、不可写失败、AI 结果与勾选/文本/模型竞态、关闭/重连与 watcher cleanup。
4. UI：Header/Git source/diff/搜索、行 stage/unstage/单文件 discard 弹层取消和确认、提交清单与范围、分支保护、graph filter/pagination/detail、文件树删除/过滤；使用真实 MyGo headless UI 事件，不弹出无关系统窗口。
5. 合成仓库：在系统临时目录建立仓库，通过真实隔离 Node Host 调用 GitClient 并驱动 UI，断言磁盘/index/commit 的 stage/unstage/discard、部分暂存与未选文件不被提交、空仓/非仓库、分支和历史分页；网络只用临时本地 bare remote，不访问外部服务、不上传源码或调用收费 AI。
6. 全部临时 fixture 自动清理。实际执行 `native build/test/vet/fmt-check`、`architecture:check --changed`、根 `pnpm typecheck`/`pnpm lint`；独立复核发现真实缺陷当场修复。

## 6. 验证记录（2026-12-02）

- `bash scripts/native/go-native.sh build ./...`、`vet ./...`、`test ./...`：通过。
- `bash scripts/native/fmt-check.sh`：gofmt OK。
- `pnpm architecture:check --changed`：0 violations。
- `pnpm typecheck`：0 errors；`pnpm lint`：0 errors / 69 个既有 warning。
- 纯合同/控制器/界面测试覆盖：DTO 校验、网络门控、图谱过滤/UTF-16/ref 命名空间、每 source diff、staged 优先与部分暂存、会话范围别名（`./`、Windows 大小写）、选中提交范围、AI 生成竞态与人工文本保留、refresh/diff/graph 迟到结果、丢弃确认冻结、不可写错误、文件树 M/A/D/U/冲突装饰与仅看变更、Git 失败不伪造空态。
- 真实隔离 Host 集成（`-tags=integration`，bundled Node 4.1.3，工作区/数据/HOME/远端全部位于临时目录，`GIT_ALLOW_PROTOCOL=file`，内置目录初始化指向 loopback 503）：
  - 传输：真实 index 的 stage/unstage/discard、binary/untracked/deleted 与 staged-vs-unstaged diff、部分暂存与未选文件不进入提交、空仓库/非仓库、创建/切换/结构化覆盖保护、图谱 regex/literal/分支/作者/日期过滤、HEAD 前进后的 pinned cursor 分页与非法 cursor、临时本地 bare remote 的 push/pull。
  - 界面：headless MyGo 视图驱动同一真实 Host 与 GitController，完成 stage/unstage、diff 复制、discard 取消/确认、手写提交信息下的选中部分暂存提交，并断言磁盘与索引；网络确认前的取消不产生 RPC，本地 bare remote 上确认后才推送/拉取；图谱首屏 50、加载更多、过滤与详情。
- 独立复核发现并修复：仓库失效后未停止 watcher、watcher 注册失败后不再重试、分支辅助遗漏结构化问题路径、辅助切换再次受阻被误报成功；同时补齐空消息提交的原版“先生成再提交”顺序。相应控制器与界面回归测试已加入。
- 未在本轮取得证据：Windows 真实系统窗口的人机交互手感与 DPI、macOS/Linux、远端 Git 路由/认证/断网、真实模型生成。它们分别需要对应环境，不能把 headless 或 fake 结果写成通过。
