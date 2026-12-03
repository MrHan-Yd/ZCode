# ZCode Native（MyGo）

## 当前状态

这是原生重构版的入口。ND02 已建立正式 Go module、最小入口、正式测试与架构纳管；ND03 已完成设计 token、主题色板与高对比适配、核心控件/覆盖层，并通过自动化与真实窗口 UIA 矩阵；ND04 已打通 Go↔Node 服务兼容桥竖切（独立 Node Host 打包、握手、最小 Channel 编解码、`system.info` 调用、`file-watcher` 事件流、取消/关闭/错误保真与开销记录）；ND05 已完成 V4 物理帧（wire3）与逻辑帧的严格编解码、CRC32/base64、分片/重组、限额与失败原子性、序列水位/epoch 与 `subscribe → ACK → activate` 屏障原语，并用真实 TS codec 生成的 golden vectors 做跨语言对账（真实 Host 端到端订阅随 ND15）；ND06 已完成原生身份/根布局/单实例锁/原版根只读盘点与记忆、技能、子代理显式导入（历史库与凭据/设置导入延期）；ND07 已完成窗口生命周期竖切（MyGo `StateKey` 窗口状态、启动阶段与写门禁、关闭到托盘判定、规范退出顺序、单实例参数转发与 workspace/open 深链解析；托盘需显式 `--tray-icon`）。ND08 已完成窗口级 Host 生命周期、attachment 路由与控制面隔离（真实会话订阅随 ND15）；ND09 已完成工作台数据面与最小界面（`zcode-task`/`file`/`setting`、任务列表查询缓存与失效、前后导航、Command Center 命令/会话/文件分区与搜索历史；liveStatus 与任务内会话查找随 ND15）；ND10–ND22 已完成分屏/布局恢复、草稿与快捷键、mentions、附件、会话创建/发送/队列/对账、交互审批、消息与 Markdown、时间线、选区侧聊/分享、模型/状态面板、文件树与只读预览、Git 工作区/提交/图谱、底部/侧栏终端与后台 Bash 输出的竖切；全部格式预览、设置、自动化、远端与发行安装包仍未实现。

- 技术方向：MyGo / Go 原生 UI，工作台不使用 WebView。
- 当前分支：`native/mygo`。
- 当前工作目录：`F:/Han/demo/test01/ZCode`。
- 原版 worktree：`F:/Han/demo/test01/ZCode-classic`，分支 `main`；原版提交、源码与发行流程保持不变。
- 基线：ZCode 4.1.3，`f78689fd243dc02be37e38d6b34afa2137bdb4ac`。
- 本目录现含正式模块 `go.mod`（`module zcode-native`）、入口 `cmd/zcode-native`、分层 `internal/{contracts,app,ui,platform}`、正式测试与 `architecture-policy.yaml` 中的 `kind: go` 登记。ND01 的试验模块仍在 [`qualification/`](qualification/README.md)，不参与正式模块扫描。

## ND02 应用模块与架构纳管（已完成）

正式模块只做构建、启动、退出和边界验证，不含产品 UI：

```bash
pnpm native:build      # go build ./cmd/zcode-native
pnpm native:test       # go test ./...
pnpm native:vet        # go vet ./...
pnpm native:fmt-check  # gofmt -l cmd internal
pnpm architecture:check --changed
```

工具链固定 Go 1.27.3，`scripts/native/go-native.sh` 优先用 `apps/zcode-native/.toolchain`，回退到 ND01 qualification 的固定工具链；不改全局 `go`。架构策略新增 `native` Go 模块与 `layerOrder: [contracts, ports, app, ui, platform, cmd]`，contracts 层只允许标准库，跨层/深层导入会被 `architecture:check` 拒绝。详见 [ND02 记录](../../specs/native-desktop/nd02/README.md)。

## ND03 设计体系与控件（已完成）

- `internal/ui/tokens`：字号、4px 间距、圆角、控件高度与语义颜色角色。
- `internal/ui/theme`：Zai Light/Dark 色板与 `Adapt` 高对比适配。
- `internal/ui/controls`：Button/Input/Toggle/Tabs/Select 与 Menu/Popover/Dialog/Alert/Toast/Tooltip。
- 验证：`pnpm native:test` 覆盖 token、可访问状态、Tab 焦点顺序、Tabs/Select 方向键、覆盖层焦点回收、焦点环像素、色板绘制、高对比与 live region；Windows x64 真实窗口通过 Windows UI Automation（Narrator/NVDA 同一接口）读取角色/名称/状态并执行 Toggle/Selection/Expand。
- 例外：150%/200% DPI 与多显示器按 ND01 暂缓；Alert/Toast/Tooltip 外壳颜色由 ND07 全局主题统一。详见 [ND03 记录](../../specs/native-desktop/nd03/README.md)。

## ND04 Go↔Node 服务兼容桥（已完成）

ND04 固定「原生 Go 客户端 ↔ 保留的 Node services/Host/Agent」边界：Go 以 stdio 拉起独立 `@zcode/server` Host（非 Electron），先 `zcode-hello`/`zcode-hello-ack` 行握手，再切 `@zcode/rpc` Channel 二进制帧；Host 继续以 NDJSON 拉起 CLI Agent。

已交付：

- `internal/contracts/bridge.go`：握手消息与校验、Channel 帧头/类型码、错误分类、关闭原因、跨语言上限。
- `internal/ports/bridge.go`：`HostProcess`、`ChannelConn`、`EventStream`、`ServiceClient` 端口接口。
- `internal/transport/`：VQL/JSON/frame 编解码、握手、Channel 客户端、Host 进程监管、允许清单、取消/关闭/错误分类。
- `scripts/native/host-build/`：Node Host bundle、固定 Node runtime、SBOM/许可与检查；`scripts/native/gen-rpc-golden.mjs` 生成 golden vectors。
- `architecture-policy.yaml` 登记 `ports` 与 `transport` 层。

验证命令：

```bash
pnpm native:host:bundle      # esbuild CJS bundle
pnpm native:host:prepare     # 复制 Node 24.14.0 + node-pty + 许可/SBOM
pnpm native:host:check       # --version 与 node-pty 加载冒烟
pnpm native:test:integration # 真实 Host：握手/调用/事件/取消/关闭
```

ND04 竖切实测（Windows x64）：Host 启动 495–592 ms、空闲 RSS 135.7–139.0 MiB、100 次 `system.info` 108–178 ms、正常退出码 0。单机单次观察，不作为「更省内存」的结论。窗口级 desktop 语义留 ND07，V4/snapshot/恢复留 ND05。详见 [ND04 记录](../../specs/native-desktop/nd04/README.md)。

## ND05 V4 wire 与订阅屏障（实施中：wire 层完成）

ND05 实现会话投影的 V4 传输层原生侧，消费真实 Host 产出的帧：

- `internal/contracts/v4wire.go`：V4 wire/snapshot 版本与分片/组装限额常量。
- `internal/transport/v4wire_binary.go`：IEEE CRC32（8 位小写十六进制）与严格 base64。
- `internal/transport/v4wire_frame.go`：`TopicWireFrame`（complete/fragment）严格 JSON 解码与边界/校验和/限额校验。
- `internal/transport/v4wire_encode.go`：先尝试单片 complete，超物理上限才按 UTF-8 字节二分分片。
- `internal/transport/v4wire_assembly.go`：按 `logicalFrameId` 暂存、乱序/重复/超限/损坏/超时处理，CRC 校验后原子交付，失败丢弃整帧分片。
- `internal/transport/v4wire_watermark.go`：`(fromSeq,toSeq]` 水位判定 Apply/Ignore/Resync，epoch 或 runtime generation 变化强制重快照。
- `internal/transport/v4wire_barrier.go`：保证 `subscribe → ACK → activate`，ACK 前通知按到达顺序缓冲、激活后保序释放。
- `scripts/native/gen-v4-golden.mjs`：由真实 TS `wire-binary.ts`/`wire-codec.ts` 生成 golden vectors。

```bash
pnpm native:golden:gen   # RPC + V4 golden vectors（真实 TS 产出）
pnpm native:test         # 含 V4 编解码/分片/重组/水位/屏障与 golden 测试
```

**未在本轮执行（诚实登记）**：真实 Host `v4/conversation/subscribe` 的 ACK→首帧端到端、resync/unsubscribe、runtime 换代依赖 ND08 的窗口级 Host 与 ND15 的真实会话，随其联调；`desktop-continuous` 与 `web-remote-replayable` 实链路随 ND15/ND45 验证。详见 [ND05 记录](../../specs/native-desktop/nd05/README.md)。

## ND06 双版本身份、数据隔离与兼容（已完成：含延期项）

ND06 固定原生版身份与根布局，原版目录全程只读：

- `internal/contracts/identity.go`：`dev.zcode.native` / `ZCode Native` / `zcode-native` / `native` 更新通道与根布局合同；与原版 `dev.zcode.app` / `ZCode` / `zcode` 完全隔离，并校验数据根、用户数据根、缓存根互不嵌套。
- `internal/contracts/import.go`、`legacy.go`：导入产物表、源/目标越界校验、原版只读盘点类型。
- `internal/platform/roots_resolve.go`：只读原生自己的 `~/.zcode-native/v2/setting.json` 取 `dataBaseDir`，不读取原版 `ZCODE_DATA_BASE_DIR` 或 `~/.zcode` 指针。
- `internal/platform/legacy_probe.go`：原版家目录根与自定义数据根只读盘点，含内容规模、SQLite 头部与 `user_version`，不打开数据库连接。
- `internal/platform/import_plan.go`、`import_exec.go`：记忆/技能/子代理显式导入；暂存 + SHA-256 复核 + 独占创建不覆盖 + 失败/取消回滚 + 批次清单。
- `internal/platform/instance_lock.go`：`<userData>/instance.lock` 单实例锁；Windows 用 `syscall.OpenProcess`/`GetExitCodeProcess` 清理陈旧锁。
- `cmd/zcode-native --identity-check`：打印身份与四类根路径后退出，便于诊断。

| 根         | 默认位置                                   | 所有者                |
| ---------- | ------------------------------------------ | --------------------- |
| 固定启动根 | `~/.zcode-native`（仅 `dataBaseDir` 指针） | native bootstrap      |
| 数据根     | `<dataBaseDir>/.zcode-native`              | native services       |
| 用户数据根 | `%APPDATA%/ZCode Native`（平台对应）       | UI 布局/草稿/单实例锁 |
| 缓存根     | `%LOCALAPPDATA%/ZCode Native/Cache`        | 缓存，不作为业务事实  |

延期（如实登记）：原版历史库导入随 ND15；凭据、`v2/setting.json` 与 `cli/config.json` 随 ND31；更新通道 feed 与深链注册随 ND07/ND49。详见 [ND06 记录](../../specs/native-desktop/nd06/README.md)。

## ND07 原生窗口、启动与退出（已完成：生命周期竖切，含延期项）

ND07 把窗口与进程生命周期从入口脚手架变为可测试状态机：

- `internal/contracts/window.go`：默认 1200×800 / 最小 480×640、`main` StateKey、隐藏系统标题栏；关闭判定对齐原版（Windows 托盘可用隐藏、macOS 隐藏窗口、最后窗口退出、强制/显式退出跳过托盘）。
- `internal/contracts/startup.go`、`internal/app/startup.go`：Booting → Loading → WorkspacePending → Ready 迁移，只有 `Ready` 允许写入；阶段错误与 panic 被隔离并保持写门禁关闭；就绪前收到的深链按序排队。
- `internal/contracts/exit.go`、`internal/app/exit.go`：退出步骤固定为 阻止新工作 → 解除 attachment → 持久化 → 停止子进程；幂等、单步 5s 超时、失败不跳过后续步骤。
- `internal/contracts/launch.go`、`internal/platform/launch_args.go`：`zcode-native://workspace/open?path=`、`--open-workspace <path>` 与目录参数解析；拒绝原版 `zcode:` scheme 与延期回调。
- `internal/platform/instance_relay.go`：首个实例在 `instance.lock` 发布回环中继地址与一次性令牌；后启动实例校验锁并转发参数后退出。
- `cmd/zcode-native`：MyGo `SetPath` 把用户数据/缓存/日志根落到 ND06 隔离根；窗口/托盘/关闭/退出/深链接线，`--tray-icon` 启用托盘，`--register-deep-link` 显式注册 scheme。

```bash
pnpm native:test         # 覆盖关闭矩阵、启动门禁、退出顺序、深链解析与单实例转发
bash ../../scripts/native/go-native.sh run ./cmd/zcode-native --identity-check
```

延期（如实登记）：Host 解绑/子进程退出已随 ND08 接实；多窗口与布局恢复随 ND10；系统菜单/通知/全局键/对话框/剪贴板等系统集成随 ND31/ND39；内置托盘图标与深链注册随 ND49；macOS `open-url` 与多显示器人工矩阵随打包。详见 [ND07 记录](../../specs/native-desktop/nd07/README.md)。

## ND08 窗口级 Host、attachment 与控制面（已完成：竖切）

ND08 把“每窗口一个 Node Host + attachment 路由”从设计落为可测试的原生侧竖切：

- `internal/contracts/attachment.go`：`AttachmentScope`（local/remote）、`ClientMode`、`Attachment` 与 `IdentityKey`（`workspaceIdentity.trim() || workspacePath`），对齐 `windowHostAttachmentScopeSchema`。
- `internal/ports/host.go`、`internal/ports/bridge.go`：`HostLauncher`/`WindowHostManager` 端口；`HostProcess` 增补 `Channel()`/`Close()`。
- `internal/transport/host_launcher.go`：把 ND04 `Host` 适配为 `ports.HostProcess`；`ResolveHostPaths` 按 env → 可执行文件目录 → 工作目录 `bin/host` 解析 runtime/bundle。
- `internal/app/host_manager.go`：每窗口唯一 Host 的状态机（starting→handshaking→ready→restarting/closing→closed/failed）、握手失败诊断、意外退出按上限重启、幂等 Stop（复用 EOF→5s→终止→3s→强杀）。
- `internal/app/attachment_registry.go`：以 `attachmentId` 为 key 的登记/释放；同 id 重挂先释放旧端口、远程 session 与过期代清理、`RouteByIdentity` 保证同路径不同 identity 不串线。
- `internal/app/lane.go`：控制面（plugin/mcp-status）与交互面独立并发额度，慢控制请求不阻塞 chat。
- `cmd/zcode-native`：`Loading` 阶段启动 Host；`ExitDetachAttachments → registry.Dispose`、`ExitStopChildren → hostManager.Stop` 接实；缺 runtime/bundle 时降级运行。

```bash
pnpm native:test             # Host 状态机/重启、attachment 路由、lane 隔离、路径解析
pnpm native:test:integration # 真实 Host：拉起→握手→system.info→Stop 退出码 0
```

延期（如实登记）：会话创建/发送/排队与真实 `v4/conversation/subscribe` 端到端随 ND15（ND08 已提供窗口 Host 与通道）；scheduler 随 ND40；多窗口随 ND10；远程 attachment 全链路随 ND35/ND45；plugin/mcp 控制面业务随 ND33/ND34；安装包内 runtime 路径随 ND49。详见 [ND08 记录](../../specs/native-desktop/nd08/README.md)。

## ND09 workspace、任务列表、导航与 Command Center（已完成：数据面竖切）

ND09 把原版工作台的任务列表、workspace 选择、前后导航和全局搜索接到 Host，并给出最小可用界面：

- `internal/contracts/workbench.go`：`WorkspaceScope`、`TaskListQuery`/`TaskListResult`、`TaskAddress`/`TaskMutation`、文件条目与 `recentProjects` 投影；身份 key 统一 `workspaceIdentity?.trim() || workspacePath`。
- `internal/contracts/navigation.go`、`command.go`、`search_history.go`：cursor 栈（上限 50、相邻去重、删除目标跳过）、`>`/`#`/`@` scope 前缀与命令匹配、搜索历史归一化（上限 20、大小写不敏感去重）。
- `internal/transport/workbench_client.go`：`zcode-task.listTaskList`/任务变更、`file.searchWorkspaceFiles`、`setting.get/update` 与 `onDynamicWorkspaceEvent`；允许清单新增 `zcode-task`、`file`、`setting`。
- `internal/app/task_list.go`：查询结果唯一所有者；每查询 serial，迟到结果丢弃，失败保留上次列表，workspace 事件只失效覆盖 scope 的查询。
- `internal/app/workspace.go`、`navigation.go`：打开 scope/选中/最近项目与目录可用性；导航前进后退读取任务缓存判断目标是否仍存在。
- `internal/app/command_center.go`：命令、会话（复用任务列表查询）与文件三类结果；文件搜索按 workspace + query serial 丢弃迟到响应。
- `internal/platform`：`DirectoryChecker` 与隔离根下的搜索历史 JSON 存储（临时文件 + rename）。
- `internal/ui/workbench`：侧栏（置顶/项目/最近/任务行/归档）与 Command Center 覆盖层；`Ctrl/Cmd+K` 打开，列表支持键盘选择与回车执行。

```bash
pnpm native:test               # 查询缓存/失效、identity 隔离、导航、命令中心与界面标签
pnpm native:test:integration   # 真实 Host：listTaskList / searchWorkspaceFiles / setting / workspace 事件
```

延期（如实登记）：真实会话 `liveStatus`、任务内会话内容查找与跳转高亮随 ND15；自定义分组与拖拽、布局随 ND10；Changes 查找随 ND22；远端 workspace 随 ND35/ND45；打开标签持久化与快捷键全集随 ND31；新建 draft/session 随 ND15。详见 [ND09 记录](../../specs/native-desktop/nd09/README.md)。

## ND01 资格验证（已完成：用户实测，DPI 书面例外）

2026-11-30 在 Windows x64 完成首轮实测，2026-12-01 由用户完成人工矩阵：项目内 Go 1.27.3、MyGo v0.10.0、D3D11 原生窗口、headless 输入法/快捷键/虚拟列表/可访问性/缩放/拖放、Ghostty/ConPTY 与 OSC 52。真实 IME、屏幕阅读器、系统剪贴板/拖放、终端选区/OSC 52 按用户实测记通过；150%/200% DPI 与多显示器书面暂缓。B01–B03 内容实物保真仍 blocked。

```bash
cd apps/zcode-native/qualification
./.toolchain/go-nd01.sh test ./...
```

工具链固定在 `apps/zcode-native/qualification/.toolchain/`（忽略，不入库），完整命令、版本、hash 和结果见 [ND01 记录](../../specs/native-desktop/nd01/README.md)。

## 规格与阶段

- [完整重构任务书：50 项功能与交互还原任务](../../specs/native-desktop/reconstruction-tasks.md)。
- [双版本、数据隔离与状态所有者](../../specs/native-desktop/README.md)。
- [交互对等清单](../../specs/native-desktop/interaction-parity.md)。
- [同场景性能基线](../../specs/native-desktop/performance-baseline.md)。
- [已完成 ND00：原版基线、六域账本与注册覆盖校验](../../specs/native-desktop/nd00/README.md)。
- [ND00 实际验证记录与未验证范围](../../specs/native-desktop/nd00/validation.md)。

准备完成后，按总规格的阶段推进：框架资格验证、协议兼容薄片、交互迁移、生命周期/内存优化、独立双版本发行。当前没有承诺浏览器/复杂预览的替代方案，也没有实测内存收益。

## 工具链准备

2026-11-27 核对本机：

| 工具 | 实际版本             | 结论                                    |
| ---- | -------------------- | --------------------------------------- |
| Node | 24.14.0              | 与根 `mise.toml` 一致                   |
| pnpm | 10.33.2              | 与根 `mise.toml` 一致                   |
| Go   | 1.26.4 windows/amd64 | 低于候选 MyGo v0.10.0 的 Go 1.27.3 要求 |

后续 Go 模块固定 MyGo 版本，并通过独立、受控工具链验证；不升级全局 Go 来影响原项目。原生终端需要 Ghostty native library，版本、hash、许可和 Windows ConPTY/关闭行为必须一并核验。“无 cgo”不等于没有 native 依赖。

本轮不运行 `mygo init`，不下载 MyGo/Go 工具链，不创建原生运行命令。官方能力目前只作为资格验证候选，不能当作本项目已实现的功能。

## ND25 PDF 引擎依赖（PDFium）

PDF 预览不再依赖浏览器/pdf.js，而是运行时加载 PDFium（BSD-3）。动态库不入库：

```sh
# 固定版本 chromium/8193（PDFium 160.0），下载到 apps/zcode-native/.deps/pdfium/
bash scripts/native/fetch-pdfium.sh
```

查找顺序：`ZCODE_PDFIUM_PATH`（文件或目录）→ 可执行文件同目录 → 当前目录向上查找
`.deps/pdfium/<版本>/bin/pdfium.dll`（Linux/macOS 为 `.so`/`.dylib`）。找不到时预览显示
“PDF 引擎未安装”，不回退为文本或截图。系统字体会传给 PDFium，用于未嵌入的中文等字体；
发行打包需把动态库与许可文本放进安装产物，由 ND49 处理。

## ND26 Word/Excel 内容引擎

Word/Excel 只读预览不使用工作台 WebView：DOCX/DOC 排版运行在一个按需启动、与其它 Office 标签共享的受控 Chromium 内容进程中，Excel 由本地 WASM 解析。第三方资源与固定版本不入库：

```sh
# 固定渲染器构建到 apps/zcode-native/.deps/office（被 .gitignore 排除）
pnpm native:office:build

# Node/WASM 协议、Excel、Word 真实 Chromium 与安全回归
pnpm native:office:test
```

- 查找顺序：`ZCODE_OFFICE_HELPER`（helper 入口）→ 仓库内 `scripts/native/office/main.mjs`；`ZCODE_OFFICE_NODE_PATH` → `PATH` 中的 `node`。
- Chromium 使用 `ZCODE_OFFICE_CHROMIUM_PATH`，或本机 `ms-playwright` 已安装的 headless shell/Chromium；资源目录可用 `ZCODE_OFFICE_ASSETS` 覆盖。
- 缺少引擎时预览显示“Office 内容引擎未安装”，不回退为文本或截图。内容进程拒绝外部网络/导航/下载，stdin/stdout 只传带租约和请求 ID 的严格协议。
- 发行打包需把 Chromium、`.deps/office` 资源与许可文本放进安装产物，由 ND49 处理；`pnpm native:test:integration` 已包含真实隔离 Host 的 Office 端到端。

## 原版与原生分支的操作边界

在任一目录执行写入前先检查：

```sh
git branch --show-current
git status --porcelain -uall
git worktree list
node scripts/check-workspace-freshness.mjs
```

这些是真实 Git 与仓库命令。现有根 `pnpm typecheck` 和 `pnpm lint` 检查 TypeScript 基线，不包含尚未建立的 Go 应用。后续原生构建/测试入口只有在实际实现并纳管后才添加，不能把 `pnpm dev:desktop` 标成 MyGo 启动命令。

- 不在 `main` 修改原生产品；也不自动合并、提交或推送。
- 不复制原版用户数据库、凭据、真实历史作为 fixture。
- 兼容阶段仍可能保留 Node Agent/Host 适配成本；不是一开始就全栈改为 Go。
- 不用简化输入、关闭后台任务、丢弃历史或去掉 owner/lease 来换低占用。

## 官方资料

- [MyGo](https://mygo.run/zh)。
- [v0.10.0 源码与发行说明](https://github.com/egoist/mygo/releases/tag/v0.10.0)。
- [原生 UI](https://github.com/egoist/mygo/blob/v0.10.0/docs/ui/README.md)。
- [流式 Markdown](https://github.com/egoist/mygo/blob/v0.10.0/docs/ui/markdown.md)。
- [终端](https://github.com/egoist/mygo/blob/v0.10.0/docs/plugins/terminal.md)。

示例、框架基准和本项目的交付结果分开记录。

## 准备验证记录（2026-11-27）

- 当前项目已切换到 `native/mygo`；`main` 保留在 `ZCode-classic`，分支引用仍为上述基线提交，原版工作树无 tracked/untracked 改动。
- 当前 `native/mygo` 工作目录执行 `pnpm typecheck` 通过。最初新建工作目录缺少 `@zcode/dynamic-workflow` 的 `dist` 声明，曾出现 TS2307 和连带类型错误；切回已有完整依赖/构建环境后通过，没有为此修改 TypeScript 源码。全新环境仍需按该包的实际 `build` 入口准备生成声明。
- `pnpm lint`：0 errors / 69 个既有 warnings。
- 初次准备的四份 Markdown 格式和 14 个本地链接已验证。完整任务书补齐后，五份 Markdown 的定向 `oxfmt --check` 通过；212 个本地源码/文档链接存在，50 个任务编号无重复或缺失，显式任务依赖无环。
- 移动工作目录后的 pnpm 链接已从本地缓存重新生成；只清理本轮新工作目录类型检查产生的 `dist`、`out` 和 `*.tsbuildinfo`，保留既有目录与开发依赖。
- 没有执行 MyGo 构建、原生交互、性能采样或完整发行回归；没有升级 Go、启动应用、提交或推送。原生交互与性能仍为 planned。
