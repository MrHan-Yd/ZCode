# ZCode 原生桌面版：双轨产品与迁移规格

## 状态与范围

- 决策日期：2026-11-27。
- 用户已同意准备独立原生重构版；原版继续保留，不能修改 `main` 来迁就原生版。
- 技术方向：MyGo 的 Go 原生 UI，禁止用 WebView 承载工作台或以 Web 前端冒充原生版。
- 当前阶段：已在 `native/mygo` 建立原生 Go 窗口、Host 兼容桥、V4 wire 层、工作台、分屏、侧栏标签、composer 草稿、原生编辑器/快捷键基座、mentions/结构化引用、附件采集/上传/发送门禁，以及会话创建/发送/队列/held 确认/未知结果对账、最小会话投影订阅、权限/问答/elicitation/Plan 审批与 Hook 软门禁（ND00–ND16），以及消息/工具行投影与渲染、Markdown/流式语法/代码高亮复制、跨块选区与链接安全、Mermaid/公式/HTML 受控 renderer（ND17），以及可变行高虚拟化/滚动锚定/历史分页/任务内查找/分叉/编辑/重试/文件回滚（ND18），以及跨段选区引用/选区侧聊/分享预检发布/只读预览/导入复用与 handover context_refs（ND19），以及模型/思考/模式/Plan/followup 意图、目标命令与状态面板、子代理查看/停止（ND20）、文件树/搜索/只读代码预览/行评论/外部打开（ND21）、Git 更改/分支/图谱/提交与推送/拉取及文件树 Git 装饰（ND22）、底部/侧栏终端与后台 Bash 输出（ND23）、PreviewPane 文本/Markdown/SVG/图片/媒体路由与缩放/播放（ND24）、PDF 原生渲染/分页/缩放/选择/链接与 range 读取（ND25）、Word DOCX/DOC 与 Excel XLSX/XLSM/XLS 只读预览/选择/复制/工作表与冻结行列（ND26）；PPTX 预览与引用联动（ND27）、内置浏览器 A+B（ND28，B01 边界内）以及编排/动态工作流命令面与投影（ND29）已完成，工作流目录/详情/Actor/Workspace/产物 UI（ND30）已完成，设置导航/常规/外观/快捷键（ND31）已完成单窗口竖切并登记多窗口、数据库迁移与平台边界；ND32 已完成模型供应商设置竖切，其余后续任务仍未开始，尚无完整功能迁移或已验证的性能收益。
- 执行入口：[完整重构任务书](reconstruction-tasks.md)，包含 50 项任务的范围、依赖、状态所有者、实现细节和验收条件；ND00–ND27 已完成竖切并登记延期项，ND28 已完成（B01 边界内；Chrome localStorage 与逐站点权限为已登记边界），ND29 已完成（编排/工作流命令面与投影），ND30 已完成工作流 UI，ND31 已完成设置单窗口竖切，ND32 已完成模型供应商设置竖切，ND33–ND49 未开始。
- 对齐基线：ZCode 4.1.3，提交 `f78689fd243dc02be37e38d6b34afa2137bdb4ac`。后续以实际检出的源码继续校验，不把这个提交视为永久冻结的协议。

## 工作与发布隔离

| 事项           | 原版                                | 原生版                                         |
| -------------- | ----------------------------------- | ---------------------------------------------- |
| 当前分支       | `main`                              | `native/mygo`                                  |
| 当前本地目录   | `F:/Han/demo/test01/ZCode-classic`  | `F:/Han/demo/test01/ZCode`                     |
| 产品路线       | 现有 Electron、React、Host 与 Agent | 计划 MyGo 原生工作台，分阶段适配 Host 与 Agent |
| 本轮允许的变更 | 无                                  | 原生规格、ND00 账本/快照与只读验证基础设施     |
| 发布状态       | 保持既有发行流程                    | 尚无发行流程或安装包                           |

两个目录是同一仓库的 Git worktree，不是复制粘贴的独立仓库。它们共享对象与分支引用，但有独立工作树和索引；一个目录的修改不会自动出现在另一个目录。未来的操作必须先核对分支和 cwd，不能从原目录启动脚本写入原生版，或反过来。

规则：

1. 按用户 2026-11-27 的切换要求，当前项目目录检出 `native/mygo`；`main` 在独立 `ZCode-classic` worktree 保留，分支引用和基线提交不变。不重写标签，不合并、提交或推送。
2. 现有 `packages/desktop`、`packages/ui`、CLI、协议、版本号、根工具链、根脚本与发行配置在准备阶段保持不变。
3. 原生应用的预留位置为 `apps/zcode-native/`，目前只放入口说明；后续 Go 模块、测试和资源必须在规格明确并通过架构门禁后添加。
4. 双版本不是原应用内的模式开关；不新增全局设置来切换框架，不把原生 UI 注入原版启动路径。
5. 原生版未来需要独立的应用身份、安装目录、更新通道、协议注册和测试数据根。具体值尚未写入配置；不得覆盖原版安装或向原版更新通道发布。
6. 默认隔离实验数据和凭据；兼容阶段也不能让两套进程直接并发写原版生产数据库。历史导入、共享历史与并发使用的策略要另立规格，不自动迁移或删除用户数据。
7. 接收主线更新时在原生分支中审阅和验证；不能自动把原生实现合回 `main`。

## 产品规则

### 必须保持

- 沿用当前设计体系的布局、密度、主题、字体语义和国际化，不改成框架默认外观。阅读基线为 [DESIGN.md](../../DESIGN.md)；插件商店术语以 [CONTEXT.md](../../CONTEXT.md) 为准。
- 相同用户动作应得到相同业务结果，包括输入、引用、发送、排队、停止、审批、计划、子代理、工作流、终端、分屏与恢复。
- 不能用新增专用输入框、额外发送入口、模式选择器或删除快捷键降低迁移难度。
- 原生版本的交互通过 [交互对等清单](interaction-parity.md) 验收；框架示例或一个计数器不能代表 ZCode 交互通过。
- 原生化与运行时优化是两项不同工作。兼容阶段允许保留独立 Node 侧车，必须明确进程与成本，不能因此声称已去除所有 JavaScript 运行时。
- 降低内存不能靠停止仍在运行的任务、减少约定并行度、丢失历史、去掉恢复保障或忽略隐藏终端来实现。

### 禁止默认降级的边界

当前内置浏览器直接依赖 Electron `<webview>`、页面 DOM 与 debugger/CDP。完全无浏览器引擎与任意网页的嵌入式交互不能同时满足。用户没有批准外置浏览器、截图流、删除该能力或改变元素选取方式。

PDF、DOCX、PPTX、Mermaid、公式和媒体预览也不能从 MyGo 基础组件推断为等价支持。任何替代引擎必须证明搜索、选择、复制、引用、导航、主题及权限语义；把内容转成图片不等于完整复刻。

这些项目记为产品与实现待决，不阻止准备规格，但在未明确并验证前，原生版不能标记为完整替代版。

## 状态所有者与事件顺序

目标边界如下，兼容阶段的具体进程适配需要在实现规格中确定：

```text
MyGo 原生工作台
  ├─ 唯一拥有：未提交草稿、焦点、布局、选区、局部展开状态
  └─ 只读投影：会话、队列、权限、任务与工作流状态
                    │ 用户动作形成有身份和幂等键的命令
                    ▼
原生传输 / 平台适配端口
  ├─ wire 校验、分片组装、ACK / 下行帧顺序、失效清理
  └─ 窗口、剪贴板、菜单、通知等原生能力
                    │
                    ▼
窗口级 Host 边界
  ├─ 本地 workspace 路由与进程生命周期
  ├─ 远端连接注册表、attachment、owner / lease
  └─ 本地 CLI 或远端已有 Host / runtime
                    │
                    ▼
CLI / Agent runtime
  ├─ CommandInbox 串行 admission、权限与 accepted queue
  ├─ 会话、任务、子代理、工作流及持久化的权威事实
  └─ 事件投影 / snapshot / delta
                    │
                    └─ 原生工作台只读投影，不再建立第二条业务写入路径
```

提交顺序必须保持：草稿校验 → 身份绑定 → 提交命令 → CLI admission / ACK → 权威事件与持久化 → UI 对账。ACK 之前到达的通知按既有订阅屏障排序，不能靠延时猜测正确次序。

- `workspaceIdentity?.trim() || workspacePath` 是身份 key；`workspacePath` 用于文件操作、cwd、Git 和展示。
- 远端链路贯穿 `workspaceIdentity` 与 `remoteSessionId`，不按路径代替身份，不在 Go 业务代码中手写另一套远端 identity 格式。
- 每个窗口的本地 workspace 共用窗口级 Host 边界；UI 和窗口调度层不拥有任务/session 业务状态。
- 手机 attachment 继续复用已有 Host/runtime，不为原生版或手机另起远程会话来绕过 owner/lease。
- `desktop-continuous` 与 `web-remote-replayable` 保持不同传输语义。纯原生桌面不是理由去改变手机恢复协议或删除 stale run 防护。
- 视图关闭、连接解除、运行时终止是不同动作；隐藏视图不能默认终止任务或 PTY。

## 协议与依赖规则

- 现有公开协议与服务接口是兼容来源：[V4 core](../../packages/shared/src/zcode-protocol-v4/core.ts)、[平台端口](../../packages/shared/src/platform.ts)、[现有 conversation transport](../../packages/ui/src/v4/transport.ts)。
- 基线 `V4_WIRE_PROTOCOL_VERSION` 为 3，不能把产品名“V4”当作 wire 版本 4；snapshot 的版本与物理 wire 版本分别处理。
- Go DTO、运行时校验和跨语言 fixture 必须源自同一合同。准备阶段不复制一套手写、宽松、无人维护的协议类型。
- 兼容适配需覆盖订阅、activate、命令 ACK、query 对账、分片、resync、取消和生命周期；只收发文本不算协议兼容。
- 复用 TypeScript services/CLI 时从公开入口和协议端口访问。原生 UI 不直接操作 Repo，不让业务 Service 依赖具体 Runtime。
- 新的 Go 层必须有平台适配和异步 IO 边界，不把网络、文件或模型调用放在 UI 线程。
- 实现阶段使用 architecture-governance，先检查既有边界并为 Go 模块明确纳管方式；现有 TypeScript 检查通过不能宣称新 Go 模块也已受控。

## 准备阶段验收

1. 原版 worktree `ZCode-classic` 检出 `main`，HEAD 与准备前一致，tracked/untracked 状态不出现本轮修改。
2. 当前项目目录 `ZCode` 检出 `native/mygo`，准备文件只出现在该目录。
3. 本规格明确两种产品、唯一状态所有者、协议边界、数据隔离和禁止默认降级项。
4. [交互清单](interaction-parity.md) 与 [性能基线](performance-baseline.md) 区分规划、源码证据、执行结果及缺口。
5. [原生版入口](../../apps/zcode-native/README.md) 记录实际环境、阶段清单和没有实现的事项；不提供不存在的 Go 启动、测试或构建脚本。
6. 实际执行 `pnpm typecheck` 和 `pnpm lint`，只在隔离 worktree 运行。依赖或构建限制、已有失败如实写入准备记录；不为把门禁变绿而修改原版代码。
7. 不升级全局 Go，不运行 `mygo init`、不启动 Electron/MyGo、不安装原生插件、不发布内容。本机 Go 1.26.4 与 MyGo v0.10.0 的 Go 1.27.3 要求不匹配，作为后续工具链前置条件。
8. 不遗留诊断脚本、截图、日志、临时配置或构建产物。独立安装的开发依赖属于后续复用环境，不复制原目录构建物冒充新基线。

## 迁移阶段与放行条件

产品实现按 [重构任务书](reconstruction-tasks.md) 统一编号推进：

- **P0，资格与合同（ND00 已完成；ND01 自动资格与人工矩阵完成、DPI 书面例外；ND02 模块与架构纳管已完成；ND03 已完成（token、核心控件、覆盖层、Zai 色板与高对比适配；自动化视觉/键盘/辅助树与真实窗口 UIA 矩阵通过）；ND04 已完成（独立 Node Host 打包、握手、最小 Channel 编解码、`system.info` 调用与 `file-watcher` 事件流竖切、取消/关闭/错误保真与开销记录；窗口级 desktop 语义留 ND07，V4/snapshot/恢复留 ND05）；ND05 已完成（V4 wire3 编解码/CRC/base64/分片重组/水位/ACK 屏障与真实 TS golden；真实 Host 端到端订阅已随 ND15 落地最小命令投影面）；ND06 已完成（身份/AppID/深链/更新通道隔离、根布局分层、单实例与只读盘点、记忆/技能/子代理显式导入与回滚；历史库延 ND15，凭据与设置延 ND31）；ND07 已完成（窗口 StateKey 状态、启动阶段与写门禁、关闭到托盘判定、规范退出顺序、单实例参数转发与 workspace/open 深链；托盘需显式图标，Host 解绑已随 ND08，多窗口/系统集成延期））**：[ND00 基线账本与注册校验](nd00/README.md) 已完成，实际证据见 [validation](nd00/validation.md)；[ND01 资格记录](nd01/README.md) 已覆盖工具链、窗口、输入、列表、终端、可访问性、内容引擎探针、最小性能和人工矩阵（用户实测 2026-12-01）；[ND02 记录](nd02/README.md) 已建立正式 Go module、入口、正式测试与 Go 架构纳管；[ND03 记录](nd03/README.md) 已建立原生设计 token 层；[ND04 记录](nd04/README.md) 已打通 Go↔Node 服务兼容桥竖切；[ND05 记录](nd05/README.md) 已完成 V4 wire3 编解码/CRC/base64/分片重组/水位/ACK 屏障与真实 TS golden；[ND06 记录](nd06/README.md) 已完成身份/根布局/单实例/原版根只读盘点与内容导入（历史库与凭据/设置导入延期）；[ND07 记录](nd07/README.md) 已完成窗口生命周期竖切（启动门禁、关闭/退出判定、单实例转发与深链解析）；[ND08 记录](nd08/README.md) 已完成窗口级 Host、attachment 路由与退出接线（真实会话订阅随 ND15）；[ND09 记录](nd09/README.md) 已完成 workspace/任务列表/导航/Command Center 数据面与最小界面（liveStatus 与任务内会话查找随 ND15）；[ND10 记录](nd10/README.md) 已完成 pane/group/侧栏标签与布局持久化/恢复（真实会话拖入与恢复存在性校验随 ND15，多窗口另行跟进）；[ND11 记录](nd11/README.md) 已完成草稿模型、workspace/session 隔离、持久化与 Root 提升/导入种子/workspace 转移（富文本与发送随 ND12/ND15，附件移交随 ND15/ND45）；[ND12 记录](nd12/README.md) 已完成快捷键绑定/生效表/IME 噪声、composer 键位改绑与裸 Enter 回落、自动高度编辑器基座与窗口命令生效表（mention 随 ND13，发送随 ND15，菜单加速键/录制随 ND31/ND49）；[ND13 记录](nd13/README.md) 已完成触发词/候选评分分组、mention markdown、结构化引用与草稿持久化、四类上下文尾块与 composer 内联候选/引用 chip（真实发送随 ND15，目录接入随 ND29–ND34/ND43，浮动面板随 ND23，远端文件候选随 ND45）；[ND14 记录](nd14/README.md) 已完成附件采集、上传事务、发送门禁与恢复；[ND15 记录](nd15/README.md) 已完成命令合同、两段式 create/send、队列/held/对账与最小会话投影订阅；[ND16 记录](nd16/README.md) 已完成交互投影、应答命令、权限/问答/elicitation/Plan 弹层与 Hook 软门禁/信任审查；[ND17 记录](nd17/README.md) 已完成消息/工具行投影与渲染、Markdown/流式语法/代码高亮复制、跨块选区/链接安全与 Mermaid/公式/HTML 受控 renderer；[ND18 记录](nd18/README.md) 已完成可变行高虚拟化/滚动锚定/历史分页/任务内查找/分叉/编辑/重试/文件回滚预检（真实 Host 链路随 ND48，Mermaid 图形/公式排版受 B03 阻断）；[ND19 记录](nd19/README.md) 已完成跨段选区引用/选区侧聊/分享预检发布/只读预览/导入复用与 handover context_refs（真实登录态发布与深链随 ND31/ND48）；[ND20 记录](nd20/README.md) 已完成模型/思考/模式/Plan/followup 意图、目标命令、状态面板与子代理查看/停止；[ND21 记录](nd21/README.md) 已完成文件树/搜索/只读代码预览/行评论/外部打开（富内容预览与远端矩阵延期）；[ND22 记录](nd22/README.md) 已完成 Git 更改/分支/图谱/提交与推送/拉取、部分暂存、单文件丢弃确认与文件树 Git 装饰（真实系统窗口、远端认证与真实模型生成另记）；[ND23 记录](nd23/README.md) 已完成底部/侧栏终端、后台 Bash 与 PTY（真实隔离 Host 已验证）；[ND24 记录](nd24/README.md) 已完成 PreviewPane 文本/Markdown/SVG/图片/媒体路由（真实隔离 Host 的 `file.readMediaPreview` 与 `media-preview.prepare` 已验证）；[ND25 记录](nd25/README.md) 已完成 PDFium 原生渲染/分页/缩放/选择/链接与 range 读取（真实隔离 Host、中文系统字体与嵌入 TrueType 已验证）；[ND26 记录](nd26/README.md) 已完成 Word DOCX/DOC 与 Excel XLSX/XLSM/XLS 只读预览、真实分页/选择/复制/链接、多表导航与冻结行列（真实 Chromium、WASM 与隔离 Host 已验证；图表工作表、CFB 扩展与远端另有边界）。150%/200% DPI 与多显示器书面暂缓；框架与内容引擎的正式放行、独立工具链、设计/服务/协议及数据隔离仍待实施；浏览器和复杂预览保真阻断不因此放行。
- **P1，原生宿主、工作台与聊天（ND07 生命周期竖切、ND08 窗口级 Host、ND09 工作台数据面与命令中心、ND10 分屏/group/侧栏标签与布局恢复、ND11 草稿/编辑状态/scope 转移、ND12 编辑器基座与快捷键合同、ND13 mentions/结构化引用、ND14 附件采集/上传/发送门禁、ND15 会话创建/发送/队列/held 确认/对账、ND16 交互投影/审批/问答/Hook 信任、ND17 消息/Markdown/选区与特殊 renderer、ND18 时间线/分页/查找/分叉/文件回滚、ND19 选区引用/侧聊/分享发布与导入、ND20 模型/模式/目标/状态与子代理已完成）**：先打通真实 session 的创建、发送、排队、审批、停止和重连，再完成工作台、输入/引用、历史、分享、侧聊与状态。
- **P2，专业内容与工作流（ND21 文件树/代码评审、ND22 Git、ND23 终端、ND24 PreviewPane 文本/图片/媒体、ND25 PDF、ND26 Word/Excel、ND27 PPTX 已完成；ND28 浏览器已完成（B01 边界内）、ND29 编排/工作流命令面与投影已完成，ND30 工作流目录/详情/Actor/Workspace/产物已完成）**：全部格式预览、浏览器、编排/动态工作流及详情/产物。
- **P3，设置、自动化与辅助面（ND31 单窗口竖切完成；ND32 已完成，ND33–ND43 未开始）**：17 个可见设置分区、引导/账户、自动化与闲时、Bots、导入、反馈及辅助视图。
- **P4，全面恢复和优化（ND44–ND48，未开始）**：远端/手机、scheduler/崩溃恢复、正式原生验证及同场景内存/延迟优化。
- **P5，双版本发行（ND49，未开始）**：全部功能账本放行、独立安装/更新通道、数据兼容和回滚；不得替换原版发行。

阶段名称是集成交付边界，不是已执行任务或耗时承诺。高风险内容资格和验证贯穿全过程，不能拖到最后才发现缺失。每项实现都先补相应 spec 和测试，再写代码。
