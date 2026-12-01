# ND04：Go 与 Node 服务兼容桥、公开端口

**状态：完成（2026-12-01）。** 依赖 ND02。边界/端口/跨语言合同、独立 Node Host 打包、握手、最小 Channel 编解码、`system.info` 服务调用、`file-watcher` 事件流、取消/关闭/错误保真竖切与开销记录均已完成。第一阶段复用 `entry-stdio.ts`；窗口级 `desktop_local_host` 语义留 ND07，V4 逻辑帧/snapshot/恢复留 ND05。ND04 不实现产品 UI，也不全盘重写 Node 业务。

## 目标

1. 明确纯原生客户端与保留 Node 服务/Host/Agent 的边界和唯一所有者，不让 Go 复制已存在的业务实现。
2. 复用公开 `@zcode/services`、`@zcode/client`、`@zcode/server`、`@zcode/rpc` 与 CLI Agent 端口，定义调用/事件/取消/错误/版本握手/关闭合同。
3. 只暴露当前公开且授权的能力，不透出 Repo、凭据对象、Host 内部控制器或任意求值接口。
4. Go 与 Node 的模型、数组、nullable/optional、二进制、整数与长度、错误码、订阅行为跨语言一致。
5. 给出独立 Node runtime/bundle 的打包方案，不继续依赖 Electron 内置 Node 冒充「去 Electron」。
6. 用一条服务调用 + 一条事件流的竖切验收取消、关闭、错误保真、无重复写 owner 与 Node 开销计量。

## 非目标

- 不实现 Go 侧完整 RPC/V4 编解码、golden vectors 与订阅恢复（ND05）。
- 不实现窗口、工作台、聊天、文件/Git/终端产品 UI（ND07+）。
- 不把 Node 服务、Agent、CommandInbox、权限或持久化搬进 Go。
- 不新增远端协议、不改 `@zcode/shared` 现有版本号，不为「简化」删减服务能力。
- 不改原版 `main`/`ZCode-classic`，不覆盖生产数据。

## 一、已核实的事实（写此规格的依据）

| # | 事实 | 证据 |
| --- | --- | --- |
| 1 | 服务层有两个入口：`@zcode/services`（browser-safe descriptor）与 `@zcode/services/node`（Node 实现 + 工厂） | `packages/services/package.json:8-14`；`packages/services/src/index.ts:1`；`packages/services/src/node.ts:1-6` |
| 2 | 服务以 `channelName` 注册，`ServiceCollection.exposeOnChannelServer` 用 `ProxyChannel.fromService` 自动导出方法/事件 | `packages/services/src/descriptors.ts:8-16`；`packages/services/src/collection.ts:30-41`；`packages/rpc/src/proxy-channel.ts:46-51` |
| 3 | Desktop Host 是 `utilityProcess.fork(out/host/index.js)`，服务数据面走 MessagePort，控制面走 `process.parentPort` | `packages/desktop/src/main/desktopHostProcess.ts:278-300,746-758`；`packages/desktop/src/host/index.ts:185,2012-2019` |
| 4 | 存在**非 Electron** 的独立 Host：`@zcode/server` 的 stdio 入口与 HTTP/WS 入口，均用 `createLocalServices`/`createStdioServices` + `ChannelServer` | `packages/server/src/entry-stdio.ts:39-88`；`packages/server/src/stdio.ts:14-59`；`packages/server/src/entry-http.ts:19-35` |
| 5 | stdio Host 的版本握手是 `zcode-hello` / `zcode-hello-ack`（JSON 换行帧，10s 超时），之后同一 stdin/stdout 切为 RPC 二进制帧 | `packages/shared/src/handshake.ts:1-13`；`packages/server/src/entry-stdio.ts:41-51,90-128` |
| 6 | `@zcode/rpc` Channel 帧是 13 字节大端头 + 自定义序列化，与 V4 NDJSON 不是同一套 | `packages/rpc/src/protocol.ts:184-207,267-271`；`packages/rpc/src/serialization.ts:109-116`；`packages/shared/src/zcode-protocol-v4/wire-codec.ts:12-13,38-51` |
| 7 | Agent 是 host 以 `node <entry> app-server --stdio` 拉起的子进程，NDJSON JSON-RPC，按 `workspaceKey` 幂等、单请求 3 分钟、空闲回收、代际防串 | `packages/services/src/zcode-agent/zcodeAgentProcessManager.ts:361,852-899,1032-1050`；`packages/services/src/zcode-agent/zcodeProtocolClient.ts:48`；`packages/services/src/zcode-agent/zcodeStdioTransport.ts:85,231-242` |
| 8 | Agent 在 V4 上以 `v4/command`、`v4/conversation/subscribe|resync|unsubscribe` 与 `v4/conversation/frame` 通知工作；ACK 先于首帧 | `packages/shared/src/zcode-protocol-v4/transport.ts:343-345,396,420-428`；`apps/zcode-cli/packages/bootstrap/src/zcode-protocol/server.ts:478-507` |
| 9 | 仓库没有 Go 侧 V4/stdio 实现，也没有 V4 wire golden vector；ND05 才要求建立 | `apps/zcode-native/README.md`；`specs/native-desktop/reconstruction-tasks.md:210-215` |

### 1.1 必须区分的两套协议

| 层 | 编码 | 用途 | ND 归属 |
| --- | --- | --- | --- |
| Go ↔ Node Host | `@zcode/rpc` Channel：13 字节大端头、`RequestType 100–103`/`ResponseType 200–204`、VQL 标签序列化 | 服务方法调用、服务事件 | ND04 定边界，ND05 实现编解码 |
| Host ↔ CLI Agent | NDJSON JSON-RPC：`{id,method,params}` / `{id,result}` / `{id,error}`、按 `\n` 分帧 | `v4/*` 命令与订阅 | 保留在 Node Host 内，Go 不直连 |
| V4 逻辑帧 | `wireVersion=3`、`kind=complete|fragment`、CRC32、base64、`maxFrameBytes=1MiB` | 会话投影快照/增量 | ND05 |

**规则：不能把两套编码混成一套，也不把 Channel 帧当作通用 JSON-RPC。**

## 二、边界与唯一所有者

```text
┌────────────────────────────── 原生进程（Go）──────────────────────────────┐
│ 原生窗口 / 工作台                                                            │
│   唯一拥有：未提交草稿、焦点、布局、选区、pending optimistic overlay          │
│   不拥有：accepted 队列、任务/会话业务状态、权限与持久化                      │
│        │ 调用 / 订阅 / 本地取消                                              │
│        ▼                                                                     │
│ 原生桥 internal/{contracts,ports,transport}                                 │
│   拥有：Host 子进程监管、Channel 帧编解码、请求关联、连接生命周期、错误分类    │
└───────────────┬──────────────────────────────────────────────────────────────┘
                │ stdio：zcode-hello/ack（JSON 行）→ @zcode/rpc 二进制帧
                ▼
┌──────────────────── 独立 Node Host（@zcode/server，非 Electron）──────────┐
│ ServiceCollection：file/git/terminal/setting/credential/zcode-session/...    │
│   - 服务方法与事件的唯一 owner                                                │
│   - 组装并持有 Agent 进程管理器，按 workspaceKey 幂等                          │
└───────────────┬──────────────────────────────────────────────────────────────┘
                │ NDJSON JSON-RPC（app-server --stdio）
                ▼
┌────────────────────────── CLI Agent / 服务（Node）──────────────────────────┐
│ CommandInbox admission、accepted queue、执行、权限、工具、持久化、投影权威     │
└──────────────────────────────────────────────────────────────────────────────┘
```

| 状态 / 能力 | 唯一所有者 | Go 侧允许 | Go 侧禁止 |
| --- | --- | --- | --- |
| 草稿、焦点、布局、选区 | Go 原生工作台 | 读写自己的本地状态 | 把 accepted 结果写回成第二份队列 |
| Host 子进程、Channel 连接 | Go 原生桥 | spawn、握手、关闭、崩溃回收 | 直接解析/改写 Agent 业务状态 |
| 服务方法结果、服务事件 | Node Host | 只读消费、投影、对账 | 缓存成第二份权威副本 |
| accepted 队列、admission、run | CLI Agent | 通过 Host 转发命令 | 新建第二条 accepted queue |
| 权限、工具、持久化 | CLI Agent | 展示与审批结果 | 在 Go 内伪造权限或跳过 sandbox |

身份与路径规则沿用总规格：`workspaceIdentity?.trim() || workspacePath` 作为去重/绑定/队列 key；`workspacePath` 只用于 cwd、文件、Git 与展示；`remoteSessionId` 贯穿请求与恢复。

## 三、传输选型

### 3.1 选定：Go 以 stdio 拉起独立 Node Host

**选择 `@zcode/server` 的 stdio 路径**，而不是：

| 备选 | 不选的原因 |
| --- | --- |
| Electron `utilityProcess.fork` + MessagePort | 需要 Electron 内置 Node，正是 ND04 要摆脱的；`MessagePortMain`/`process.parentPort` 仅 Electron 有 |
| Go 直连 CLI Agent 的 NDJSON | 会丢掉 Host 的 file/git/terminal/session 等服务层，迫使 Go 复制业务并产生重复写 owner |
| HTTP/WebSocket | 多一个监听端口、鉴权面与端口冲突；本地单客户端无需网络栈；留给远端/手机（ND45+） |
| MessagePort/Worker | 不能跨进程；Go 无法持有 Node 的 MessagePort |
| 通用 JSON-RPC | 现有 Channel RPC 不是通用 JSON-RPC，改写会破坏既有客户端 |

**stdio 的优点**：生命周期天然绑定子进程；无端口分配/防火墙问题；写完 stdin EOF 即触发 Host 的优雅停止与 Agent 进程树清理（`packages/server/src/stdio-lifecycle.ts`）；stdout 纯协议、stderr 纯日志。

**约束**：stdout 在握手后只能出现 RPC 帧；Host 入口已把普通 `console.*` 重定向到 stderr（`entry-stdio.ts:20-25`），Go 侧仍需把「非帧 stdout」判为协议违规而不是忽略。

### 3.2 进程模型

- 一个原生窗口 = 一个 Host 子进程 = 一个 Channel 连接；同一窗口本地 workspace 共享该 Host。
- 多窗口各自独立 Host；跨窗口广播仍由服务层既有机制承担，不由 Go 自建。
- Go 不把 Host 当「远端 workspace」，也不另建远程会话。
- Host 内部再按 `workspaceKey` 管理 Agent 子进程（既有逻辑不变）。

## 四、公开端口面

### 4.1 暴露原则

- 只通过 `ServiceCollection.exposeOnChannelServer` 暴露已注册的 descriptor；Go 侧维护**显式允许清单**，未列入的 channel 一律拒绝。
- 不新增「万能调用」「任意求值」「读 Repo/凭据原对象」通道。
- Host 侧若对某服务做 override（如 `IZCodeAgentService` 的连接作用域），以 Host 实际注册为准，Go 不假设接口全集。

### 4.2 第一批竖切端口（范围最小化）

| 服务 | channelName | 用途 | 读/写 |
| --- | --- | --- | --- |
| `ISystemService` | `system` | 连接自检、版本/环境信息 | 读 |
| `IZCodeSessionService` | `zcode-session` | 会话列表/投影读取 | 读 |
| `IZCodeAgentService` | `zcode-agent` | 订阅一条真实 run 事件流 | 读（事件） |

后续按 ND07+ 实际页面逐项扩清单；每扩一项需在该服务文档与本文件记录 owner、读写性和授权来源。

## 五、合同

### 5.1 版本握手

1. Host 启动后先向 stdout 写一行 `zcode-hello`（JSON + `\n`）：`{type,version,platform,arch,pid}`。
2. Go 在 10s 内读取并严格校验 `type`、字段类型；随后写一行 `zcode-hello-ack`：`{type:"zcode-hello-ack",version,clientId}`。
3. 握手成功后，stdin/stdout 切换为 Channel 二进制帧；Go 不得再写入 JSON 行。
4. **版本策略（第一阶段）**：原生版与 Host 随安装包一起发布，要求 `version` 完全一致；不一致直接以类型化错误终止并上报，不静默降级、不尝试兼容未知字段。
5. `platform`/`arch` 必须与当前进程一致；`pid` 只用于日志与进程回收核对。
6. 握手超时、字段非法、多余输出均归类为 `ErrHandshake`，并带上原始行（截断）用于诊断，但不写入凭据或用户数据。

### 5.2 调用合同

- 帧头：`type(1) | id(4, BE) | ack(4, BE) | length(4, BE)`；只接受已定义 `RequestType`/`ResponseType`，未知类型即协议错误。
- 请求 id 由 Go 侧单调递增的 `uint32` 分配，连接内唯一；不得复用未完成 id。
- 待决表按 id 关联；收到响应必须匹配 id，否则判协议错误并关闭连接。
- 单请求默认超时 3 分钟（对齐 `DEFAULT_ZCODE_PROTOCOL_REQUEST_TIMEOUT_MS`），可按服务覆盖；超时是**本地**失败，不伪造服务端已取消。
- 取消语义分两类，不能混写：
  - **本地取消**：丢弃待决请求并返回 `ErrCanceled`；连接仍可用。
  - **服务端取消**：通过领域命令（如 `stop`、`cancelBackgroundWork`、`cancelOrchestrationRun`）表达，由 Agent/服务执行。
- 连接关闭时所有待决请求以 `ErrClosed` 失败，不静默丢弃。

### 5.3 事件合同

- `subscribe` 请求返回 ACK（`mode: snapshot|resume`、`logEpoch`），随后才允许发送事件帧；Go 必须容忍「ACK 与首帧同批到达」但按「先 ACK 后帧」处理。
- 事件水位由 `logEpoch + seq` 表达，投影另加 `revision`；Go 侧检查单调性与缺口。
- 重复帧丢弃；乱序/缺口触发 resync（ND05 实现），不得把缺口当成新快照直接覆盖。
- 隐藏视图、切换 workspace、连接关闭时显式 `unsubscribe`；同一订阅不得重复监听。
- 事件分发到 UI 时只做投影，不写入业务权威状态。

### 5.4 错误保真

| 类别 | 触发 | Go 侧表示 | 要求 |
| --- | --- | --- | --- |
| 传输错误 | IO、短帧、帧头非法、长度超限 | `ErrTransport` + 原始 errno/位置 | 不重试到无限；记录后关闭连接 |
| 协议错误 | schema/类型/未知消息/未知 channel | `ErrProtocol` + 原始字节摘要 | 关闭连接，不猜测语义 |
| 服务错误 | Host 返回的 `error{code,message,data}` | `ServiceError{Code,Message,Data,Source}` | 原样保留 code/message/data，不改写、不吞 |
| 超时 | 本地待决超时 | `ErrTimeout` | 与「服务端返回超时」区分 |
| 取消 | 本地取消 | `ErrCanceled` | 与「服务端已取消」区分 |
| 关闭 | 连接/进程关闭 | `ErrClosed` + 退出码 | 幂等，可查询 |

- 未知错误码原样透传，外层保留原始数字；禁止把服务错误统一改成字符串。
- 日志只记录 code、消息摘要与关联 id；不记录凭据、消息正文或用户数据。

### 5.5 关闭合同

1. **正常关闭**：Go 关闭 stdin（EOF）→ Host 停止接收新 RPC、等待服务与 Agent 进程树清理 → 退出。
2. **宽限期**：默认 5s；超时后发送终止信号；再超时强杀进程树。Windows 使用 Job Object/`taskkill /T` 语义，不假设 POSIX 信号。
3. **异常退出**：所有待决请求以 `ErrClosed{ExitCode}` 失败；记录最后阶段；按代际防止旧子进程结果写回新连接。
4. **幂等**：重复 `Close` 返回同一结果；关闭后新调用立即 `ErrClosed`，不排队。
5. **不自动无限重启**：崩溃恢复由上层按显式策略决定；进程管理器必须记录 generation，旧 generation 的迟到消息丢弃。

## 六、跨语言数据一致性

| 维度 | 合同 | Go 侧实现要求 |
| --- | --- | --- |
| 整数 | 协议内 id 优先字符串；必须用数值时限制在 `int32`/安全整数范围 | 用 `json.Number` 解码后显式校验，不直接 `float64` 截断 |
| 长度/字节 | 帧长度 `uint32` BE；V4 `logicalBytes`、`maxFrameBytes=1MiB`、`maxFragments=1024` | 解析前校验，超限即协议错误 |
| nullable vs optional | TS `foo?: T` = 字段缺省；`foo: T \| null` = 显式 null | 可选用 `*T` + `omitempty`；显式 null 需区分，禁止用零值冒充 null |
| 数组 | `[]` 与 `null` 不同 | `nil` slice marshal 成 `null`，需要数组时必须初始化为空切片 |
| 二进制 | base64 标准编码；非法即错误 | 严格解码并校验长度 |
| 枚举 | 字符串字面量；未知值不强制归类 | 未知枚举返回协议/服务错误，不默认回落 |
| 时间 | 使用现有字段语义；性能计时用本机单调时钟 | 不用本机墙钟直接减协议时间戳 |
| 错误 | `{code:int32,message:string,data?:json}` | 原样保留，不重编码顺序依赖 |

这些规则以 `packages/shared` 的 zod schema 为唯一合同源；ND05 用 golden vectors 对 Go 实现做对账，禁止在 Go 手写宽松 `map[string]any` 作为长期合同。

## 七、独立 Node runtime 与打包

### 7.1 组成

```text
apps/zcode-native/bin/host/          # 构建产物（bin/ 已忽略，不入库）
  bundle/index.cjs                   # esbuild CJS bundle（@zcode/server stdio 入口 + 服务依赖）
  bundle/node_modules/node-pty/      # 唯一外置原生依赖（lib/ + prebuilds/<platform>）
  bundle/licenses/node-pty.LICENSE   # node-pty 许可
  bundle/THIRD-PARTY-NOTICES.md      # 内联第三方代码声明
  runtime/node[.exe]                 # 固定版本 Node 运行时（从 mise 固定 Node 复制）
  runtime/LICENSE.node.txt           # Node 许可
  runtime/NODE-SOURCES.json          # Node 许可来源
  sbom.json                          # bundle/runtime 哈希、外部依赖与版本
  metafile.json                      # esbuild 输入清单
```

- 入口复用 `packages/server/src/entry-stdio.ts`；esbuild 生成 CJS 单文件，`node-pty` 与 `.node` 外置，其余内联。
- Node 运行时使用构建脚本自身 `process.execPath`（校验为 `mise.toml` 的 24.14.0）离线复制，不复用 Electron 的 Node，不修改全局 Node。
- 启动命令为：`<runtime>/node <bundle>/index.cjs`，环境变量沿用 Host 需要的 `ZCODE_*`，不注入 Electron 专属变量。
- 许可与 SBOM 由 `native:host:check` 核对；第三方 native 库单独记录。

### 7.2 新增命令（不改原命令）

| 命令 | 作用 |
| --- | --- |
| `pnpm native:host:bundle` | 构建 Node Host bundle 与运行时清单 |
| `pnpm native:host:check` | 校验入口、外置依赖、版本、SBOM 与许可 |

打包是否纳入 `verify:pre-push` 按耗时评估，先保证可单独运行。

## 八、Go 模块与架构变更

### 8.1 新增分层

```text
internal/contracts/    # 纯类型/常量/校验：握手、帧常量、错误码、限制、生命周期（仅标准库）
internal/ports/        # 端口接口：HostProcess、ChannelConn、ServiceClient、EventStream
internal/transport/    # ND05 起实现：Channel 编解码、连接、取消、关闭
```

`architecture-policy.yaml` 的 `native` 模块需新增 `ports` 层，`layerOrder` 调整为：

```text
[contracts, ports, app, ui, platform, cmd]
```

`internal/transport` 已随 ND04 的最小 Channel 客户端登记；V4 逻辑帧/snapshot/恢复仍在 ND05。

### 8.2 已落地（合同 + 竖切）

- `internal/contracts/bridge.go`：`HelloMessage`/`HelloAckMessage`、握手校验、Channel 请求/响应类型码、帧头常量、错误分类（含 `denied`）、关闭原因、资源上限、`NonNilSlice`。
- `internal/ports/bridge.go`：`HostProcess`、`ChannelConn`、`EventStream`、`ServiceClient` 接口；只依赖 `contracts`。
- `internal/transport/`：VQL/JSON/frame 编解码、握手、Channel 客户端（Initialize/调用/订阅/取消/关闭/允许清单）、Host 进程监管（进程组/树杀/RSS）。
- `scripts/native/host-build/`：bundle/prepare/check；`scripts/native/gen-rpc-golden.mjs` 生成 12 个值向量与 9 个消息向量。
- 单测覆盖：握手 JSON 字段名/类型、版本/平台不匹配拒绝、VQL 负整数、帧头与非 Regular 帧、Channel 分发/取消/关闭/允许清单、TS 生成的 golden vectors。
- 集成测试覆盖：真实 Host 握手、Initialize、`system.info`、错误保真、`file-watcher` 事件、取消、关闭与退出码。

## 九、验证结果（2026-12-01）

### 9.1 单元与 golden vectors

- VQL：0/127/128/16383/16384、负整数 int32 二补数、字符串 UTF-8 长度、数组/对象/二进制/undefined 往返。
- 帧：Regular 写出/读回、非 Regular 帧消费后丢弃、超限长度拒绝。
- Channel：`Initialize` 等待、调用成功/服务错误保真、本地取消发出 `[101,id]` + undefined、关闭时待决请求 `ErrClosed`、允许清单拒绝、动态事件订阅与 `EventDispose`。
- 握手：JSON 字段名、版本/平台不匹配拒绝、超长行拒绝。
- Golden：由真实 TS `serialize` 生成 12 个值向量与 9 个消息向量；Go 解码并按需重编码对账，帧头与 payload 一致。

### 9.2 真实竖切

`pnpm native:test:integration`（Windows x64，固定 Node 24.14.0）：

- Host 启动 → `zcode-hello`/`zcode-hello-ack` → `Initialize`。
- `system.info` 返回 `platform` 与 `homedir`。
- `system.doesNotExist` 返回服务错误，`message` 含 `Method not found`，原始 `data` 保留。
- `file-watcher.watch` → `onDynamicChange` → 写文件 → 收到事件 → `EventDispose` → `unwatch`。
- 关闭 Channel 后关闭 stdin，Host 打印 `stdio shutdown completed { exitCode: 0 }`，进程退出码 0。

### 9.3 打包

- `pnpm native:host:bundle`：esbuild CJS 单文件 10.9 MB，`node-pty` 与 `.node` 外置。
- `pnpm native:host:prepare`：复制 Node 24.14.0 运行时、Node 许可、完整 `node-pty` 包（含 `prebuilds/win32-x64`）、第三方声明与 SBOM。
- `pnpm native:host:check`：`--version` 输出 4.1.3、`require("node-pty")` 加载成功、prebuild 与许可/SBOM 存在。

### 9.4 开销（单机单次观察）

| 指标 | 观察值 |
| --- | --- |
| Host 启动到 Initialize | 495–592 ms |
| Host 空闲 RSS | 135.7–139.0 MiB |
| 100 次 `system.info` | 108–178 ms |
| 正常关闭退出码 | 0 |

这是 Windows x64 的单次观察，**不作为「比 Electron 更省内存」的结论**；ND44 需在真实工作区、真实会话与多窗口场景复测。

## 十、分阶段交付

| 阶段 | 内容 | 状态 |
| --- | --- | --- |
| ND04.1 | 边界、端口与跨语言合同；Go contracts/ports + 架构登记 | 完成 |
| ND04.2 | Node Host bundle + 固定 Node runtime + SBOM/许可校验 | 完成 |
| ND04.3 | Go 进程监管与握手（spawn/hello/ack/stderr/退出/强杀/幂等） | 完成 |
| ND04.4 | Channel 连接与请求关联（最小编解码与 golden vectors） | 完成（V4/snapshot/恢复仍归 ND05） |
| ND04.5 | 一条只读服务调用竖切与错误保真 | 完成（`system.info`） |
| ND04.6 | 订阅/事件/取消/关闭矩阵 | 完成（`file-watcher` 动态事件） |
| ND04.7 | 开销计量与打包复核 | 完成 |

## 十一、风险与开放问题

1. **窗口级 Host 语义（已决定，留 ND07）**：ND04 复用 `entry-stdio`，Host 呈现面是 terminal，未注入 `agentRuntimeContext.runtimeSurface = "desktop_local_host"`。这不影响 ND04 的桥与竖切；ND07 需要新增桌面语义入口或注入点，不得为此改写远端语义。
2. **原生模块外置**：`node-pty` 的二进制与 Node ABI 必须与固定 Node 版本匹配；`native:host:check` 已包含加载冒烟，其他平台仍需分别验证。
3. **终端能力**：Host 侧终端依赖 ConPTY/node-pty，Windows 已做加载冒烟；macOS/Linux 需分别验证。
4. **凭据与授权**：Host 已注册的服务包含 credential/provider 管理；第一批允许清单为 `system`、`file-watcher`、`zcode-session`、`zcode-agent`，后续扩展需单独授权记录。
5. **Node 开销**：保留 Node Host 是第一阶段策略，不是「更省内存」的结论；必须在真实场景计量并计入 ND44 性能验收。
6. **版本对齐**：原生版与 Host 强一致意味着升级必须整包；不支持只升级一侧。
7. **V4 逻辑帧未覆盖**：ND04 只实现 `@zcode/rpc` Channel 帧与 VQL 序列化；V4 wire version 3、snapshot/delta、分片/CRC、订阅恢复仍属 ND05。

## 十二、执行记录（2026-12-01）

- 固定复用 `entry-stdio`，以 esbuild CJS 打包为 `apps/zcode-native/bin/host/bundle/index.cjs`；`node-pty` 与 `.node` 外置并随包复制。
- 离线复制固定 Node 24.14.0 运行时、Node 许可、第三方声明与 SBOM；`--version` 与 `node-pty` 加载冒烟通过。
- 实现 `internal/transport`：VQL/JSON/frame 编解码、握手、Channel 客户端、Host 进程监管、允许清单、取消/关闭/错误分类。
- 用真实 TS `serialize` 生成 golden vectors，Go 解码与重编码对账通过。
- 真实竖切：`system.info`、错误保真、`file-watcher` 动态事件、取消、关闭与退出码 0 全部通过。
- 未新增第三方 Go 依赖；`architecture-policy.yaml` 新增 `ports` 与 `transport` 层。
- 本轮改动未提交（仓库规则不自动提交/推送）。

## 验证（2026-12-01）

| 命令 | 结果 |
| --- | --- |
| `bash scripts/native/go-native.sh test ./...` | 通过（contracts + transport 全部用例） |
| `bash scripts/native/go-native.sh vet ./...` | 通过 |
| `bash scripts/native/fmt-check.sh` | `gofmt: OK` |
| `pnpm architecture:check --changed` | OK，0 违规（`ports`、`transport` 层已登记） |
| `node scripts/native-baseline/check.mjs` | 退出码 0 |
| `pnpm native:host:bundle` | 通过（10.9 MB CJS） |
| `pnpm native:host:prepare` | 通过（Node 24.14.0 + node-pty 1.1.0） |
| `pnpm native:host:check` | 通过（版本、node-pty、prebuild、许可、SBOM） |
| `pnpm native:test:integration` | 通过（握手、调用、事件、取消、关闭、错误保真） |
