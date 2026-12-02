# ND21 文件树、搜索、外部编辑器和代码评审

**状态：已完成（2026-12-02，文件树/搜索/只读代码预览/行评论/外部打开竖切）。**
本记录对应 [reconstruction-tasks.md](../reconstruction-tasks.md) 的 ND21。依赖 ND09–ND10、ND13、ND17。

## 1. 取证结论

| 事实 | 证据 |
| --- | --- |
| 文件树是**左侧 workspace 侧栏的一种视图**（与任务列表切换），不是右侧辅助标签 | `WorkspaceSidebar.tsx` 渲染 `WorkspaceFileTree` 并保存 sidebar file-tree 打开请求 |
| 目录按需 `file.readdir` 懒加载；展开集合、已加载/加载中/错误按目录分别记录 | `useWorkspaceFileTreeData.ts` `childrenByDirectory/expandedPaths/loadedDirectoryPaths/loadingDirectoryPaths/errorByDirectory` |
| 同一目录可能有手动刷新与 watcher 并发读取，**目录级请求序号 + workspace 代** 丢弃迟到快照 | `useWorkspaceFileTreeData.ts` `directoryRequestVersionRef`、`workspaceGenerationRef` |
| 空目录链沿普通单级子目录自动展开；**软链接目录不参与**自动展开，避免自引用循环 | `model.ts` `isWorkspaceFileTreeAutoFlattenableDirectory` |
| 排序为目录在前、名称本地化升序；文件树展示隐藏文件（`includeHidden: true`），但目录选择器等旧入口默认隐藏 | `fileService.ts` `readdir` 排序与 `includeHidden` 注释 |
| 搜索走 Host 有界索引 `file.searchWorkspaceFiles`（默认上限 1000），结果按相对路径平铺展示，点击可定位到树/打开预览 | `workspaceFileSearch.ts`、`WorkspaceFileTree.tsx` `searchRows` |
| 目录 watcher 是 `file-watcher.watch({path,recursive:false})` → 订阅 `onDynamicChange(id)`；服务端 150ms 防抖，事件只承载 `dirPath`/可选 `changedPath`，用于失效重读 | `fileWatcherService.ts`、`transport/integration_test.go` |
| 预览以 `code-viewer` 辅助标签打开，按路径复用标签（sourceKey 不含行号）；消息文件链接带 `#L263` 只做滚动定位 | `codeViewer.ts` `FileCodeViewerLineAnchor`、`workspaceSidePane.ts` |
| 文本预览上限 256KB，二进制文件返回空 `content` 且 `isBinary=true`；超出显示 truncated，不假装完整 | `FILE_VIEWER_MAX_TEXT_BYTES`、`fileService.readTextFile` |
| 行评论是**代码评论引用**：`## Comment N / File / Lines / Selected text / Comment`，加入 composer 后随四类上下文尾块发送 | `codeCommentContext.ts`、`reference_context.go` |
| 外部编辑器列表来自平台 `getInstalledEditors()`，打开走 `openInEditor(editorId, path)`；文件管理器是单独的 reveal 动作 | `platform.ts` `getInstalledEditors/openInEditor`、`useInstalledFileTreeEditors.ts` |
| Git 变更装饰（M/A/D/U）、删除文件行和“仅看变更”过滤依赖 Git 事实源；文件树本身不拥有 Git 状态 | `model.ts` `buildWorkspaceFileGitStatusByPath`、`isWorkspaceFileTreeDeletedFile` |

## 2. 交付范围

### 契约（`internal/contracts`）

- `file_browser.go`：`FileNode`、`FileStat`、`FileTextSlice`、`WorkspaceRelativePath`、`IsPathInside`、`NormalizePathKey`、`PathLeaf`、`Breadcrumbs`、`InferFileLanguage`；文本读取 256KiB 上限与行切分。
- `file_tree.go`：`FileTreeRow`（path/name/type/depth/expanded/loaded/loading/error）、目录优先+名称升序排序、单级目录自动合并、按展开集合投影可见行、搜索结果显示行构造。
- `code_comment.go`：`CodeComment` 校验、markdown 构造、`NewCodeCommentReference`（复用 `ReferenceKindCodeComment` 与既有尾块序列化）。

### 端口与传输

- `ports/file_browser.go`：`FileBrowserSource`（`ReadDir`/`StatFile`/`ReadTextFile`/`SearchWorkspaceFiles`）、`FileTreeWatcher`（watch/unwatch/订阅）、`FileOpener`（已安装编辑器/编辑器打开/资源管理器 reveal）。
- `transport/file_client.go`：映射 Host `file.readdir`/`stat`/`readTextFile`/`searchWorkspaceFiles`，只做严格解码。
- `transport/file_watcher_client.go`：映射 `file-watcher.watch`/`unwatch`/`onDynamicChange`；服务不可用时降级为手动刷新。

### 控制器（`internal/app`）

- `FileTreeController`：按 workspace identity 隔离；根目录懒加载；展开/折叠；目录级请求序号 + 代际丢弃迟到结果；单级目录自动加载；reveal 祖先目录；强制刷新已加载目录；目录 watcher 失效重读；搜索 serial 版本（只保留最新查询）与空查询清空；选中路径。
- `FilePreviewController`：按 workspace + 路径隔离；打开即读文本切片；记录 line anchor、行选区、评论列表；截断/二进制/读取失败分别建模；新增/删除行评论；关闭释放。

### 平台（`internal/platform`）

- `FileOpener`：探测 PATH 上的已知编辑器命令（code/cursor/code-insiders/zed/sublime/webstorm/idea…），默认提供资源管理器/finder/xdg-open；Windows 用 `explorer /select,`、macOS 用 `open -R`、Linux 用 `xdg-open` 所在目录；外部进程异步启动，不阻塞 UI。

### 界面（`internal/ui/workbench`）

- 左侧栏“任务 / 文件”切换；文件视图包含搜索框、刷新、打开方式、reveal。
- 文件树固定行高虚拟列表：目录/文件图标、缩进、展开箭头、已加载/加载中/错误态；点击目录展开/折叠，双击或 Enter 打开文件；搜索时按相对路径平铺结果。
- `code-viewer` 标签：面包屑、行数/大小/截断/二进制提示、只读行列表与行号 gutter；行点击/Shift 点击选择范围；选中后写评论并“加入聊天”（写入当前 pane 的草稿代码评论引用）；复制选中代码/路径；在编辑器中打开/reveal。
- 打开文件按 `workspaceKey + path` 复用同一标签并支持 `#Lnnn` 定位。

## 3. 所有者与事件顺序

```mermaid
flowchart LR
  Sidebar["workbench sidebar<br/>任务/文件视图"]
  Tree["app.FileTreeController<br/>目录缓存/展开/请求序号"]
  Preview["app.FilePreviewController<br/>文本切片/行选区/评论"]
  Draft["app.DraftController<br/>代码评论引用"]
  Host["窗口 Host<br/>file / file-watcher"]
  Layout["app.LayoutController<br/>code-viewer 标签"]

  Sidebar -->|展开/刷新/搜索| Tree
  Tree -->|readdir/search| Host
  Host -->|目录条目/搜索结果| Tree
  Host -->|onDynamicChange| Tree
  Sidebar -->|打开文件| Preview
  Sidebar -->|打开标签| Layout
  Preview -->|readTextFile| Host
  Preview -->|加入聊天| Draft
  Draft -->|发送时尾块| Host
```

```mermaid
sequenceDiagram
  participant U as 用户
  participant S as Sidebar
  participant T as FileTreeController
  participant P as FilePreviewController
  participant H as Host
  participant L as LayoutController

  U->>S: 展开目录
  S->>T: Expand(workspace, path)
  T->>H: file.readdir(includeHidden)
  H-->>T: entries
  T->>H: file-watcher.watch(path)
  U->>S: 点击文件
  S->>L: OpenSidePaneTab(code-viewer, path)
  S->>P: Open(workspace, path, lineAnchor)
  P->>H: file.readTextFile(offset=0, 256KiB)
  H-->>P: slice(isBinary/truncated/totalBytes)
  U->>P: 选择行 + 写评论
  U->>P: 加入聊天
  P->>Draft: AddReference(code-comment)
  H-->>T: onDynamicChange(dir)
  T->>H: file.readdir(dir)（迟到结果按序号丢弃）
```

## 4. 验收

- 展开/折叠不重复加载同一目录；手动刷新与 watcher 并发时旧快照不覆盖新结果。
- 切换 workspace / 关闭 workspace 后，旧目录结果与 watcher 不再写入新 scope。
- 单级目录自动展开只沿普通目录；软链接目录保持手动展开，不出现自引用循环。
- 搜索只显示最新查询结果；空查询回到文件树；Host 失败显示错误，不保留伪造结果。
- 文件打开按路径复用同一 `code-viewer` 标签；`#Lnnn` 定位到行；关闭标签不删除文件树缓存。
- 文本 >256KiB 显示 truncated 提示；二进制显示不可预览并提供 reveal/open；读取失败显示真实错误。
- 行选区与评论范围一致；加入聊天写入当前 pane 草稿的 code-comment 引用，发送时尾块格式与 ND13 一致；重复加入不串 scope。
- 外部编辑器只使用平台探测结果；打开失败显示错误；远程 workspace 不把同名本地路径当作目标（本任务只做本地 scope，远端随 ND45）。

## 5. 已知边界

- Git 变更装饰、删除文件行与“仅看变更”过滤依赖 ND22 的 Git 事实源；本任务预留 `FileTreeChangeSource` 端口并在无 provider 时隐藏该开关，不伪造 0/空状态。
- 文本/图片/媒体/PDF/Office 的总路由与富内容随 ND24–ND27；本任务只提供只读文本代码预览与行评论。
- 远程 workspace 的文件读取、编辑器目标和 watcher 随 ND45；本任务拒绝把远程 identity 当本地路径打开。
- 真实 Host 的目录 watcher 端到端（Windows fs.watch）随 ND48 的交互矩阵验证；本任务以注入式 watcher 与协议映射测试为准。
- 文件拖拽/复制到 composer、上下文菜单完整项与 sticky 目录头随 ND23/ND24/ND43。

## 6. 验证记录（2026-12-02）

- `gofmt -l apps/zcode-native/internal apps/zcode-native/cmd`：无输出。
- `bash scripts/native/go-native.sh build ./...`：通过。
- `bash scripts/native/go-native.sh vet ./...`：通过。
- `bash scripts/native/go-native.sh test ./...`：全部包通过；新增覆盖：
  - `contracts`：行切分/路径与面包屑/语言推断、文件树排序/深度/单级目录合并/软链接不合并/祖先、搜索结果行、评论校验与尾块 markdown、引用作用域与 ID 隔离。
  - `app`：懒加载与展开、单级目录链预加载、旧目录快照丢弃、搜索只保留最新查询、watcher 失效重读、reveal 展开祖先、折叠停止 watcher、关闭 workspace 丢弃迟到结果；预览加载/二进制/截断、行选区裁剪、评论增删与去重、超长选段拒绝、重载丢弃旧读取、编辑器/reveal 委托。
  - `transport`：`file.readdir/stat/readTextFile/searchWorkspaceFiles` 方法名、参数形状与严格解码；`file-watcher.watch/unwatch/onDynamicChange` 事件订阅。
  - `platform`：编辑器探测、编辑器/文件管理器打开、Windows/macOS/Linux reveal 参数、批处理命令识别。
  - `ui/workbench`：侧栏任务/文件切换、目录展开、文件打开标签复用、搜索命中、行选择与评论加入草稿引用（含发送尾块断言）。
- `bash scripts/native/fmt-check.sh`：gofmt OK。
- `pnpm architecture:check --changed`：0 violations（新增文件均低于 400 行；`file_preview.go` 拆出 `file_preview_ops.go`）。
- `pnpm typecheck`：0 errors。
- `pnpm lint`：0 errors / 69 个既有 warning。

