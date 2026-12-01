# ND08：窗口级 Host、CLI 与控制面进程

**状态：已完成（2026-12-01，窗口级 Host 竖切；含延期项）。** 依赖 ND04–ND07。本轮交付原生侧的「窗口级 Host」竖切：每窗口唯一 Node Host 子进程的生命周期管理、attachment 路由 registry、控制面/交互面并发隔离，以及把 ND07 预留的退出步骤（attachment 解绑、子进程退出）接实。会话创建/发送/排队与真实 `v4/conversation/subscribe` 端到端属 ND15，随其闭合；scheduler 实装属 ND40，本轮只留 seam。

## 目标

1. 窗口级 Host 由原生侧唯一拥有：一个窗口一个 Node Host 子进程，本地 workspace 复用同一 Host，不按 session/pane 起第二份进程。
2. attachment 路由 registry：保留 `scope`（local/remote）、`requestId`、`attachmentId`、`clientMode`、`generation`；同路径不同 identity 不串线，同 `attachmentId` 重挂先释放旧端口。
3. 控制面（plugin / mcp-status）慢请求不阻塞 chat 交互面调用。
4. 退出接线：阻止新工作 → 解除 attachment → 持久化 → 停止子进程，顺序与幂等沿用 ND07；`reconnect` 只解绑不停 Host。
5. 不重复业务实现：会话、CommandInbox、权限、持久化、CLI 复用仍归 Node 侧。

## 非目标

- 不实现会话创建/发送/排队/审批（ND15），因此真实 `v4/conversation/subscribe` 往返不在本轮闭环（ND05 剩余项随 ND15）。
- 不实现 scheduler 的事务 claim → main 路由 → Host 执行 → 回报 → settle 实装（ND40）；本轮只提供 Host + 通道 seam。
- 不实现多窗口与布局恢复（ND10）、远程 attachment 全链路（ND35/ND45）、plugin/mcp 控制面业务（ND33/ND34）、安装包内 runtime 路径与图标（ND49）。
- 不改 `main`/`ZCode-classic`，不改 Node 业务实现与 `@zcode/shared` 版本。

## 一、已核实的事实

| # | 事实 | 证据 |
| --- | --- | --- |
| 1 | Desktop 窗口 Host 是 `utilityProcess.fork(out/host/index.js)`，每窗口一个；attachment 经 MessagePort 挂载 | `packages/desktop/src/main/desktopHostProcess.ts:278-300`；`packages/desktop/src/host/index.ts` |
| 2 | attachment registry 以 `attachmentId` 为 key；`resolveScope` 先校验再挂载，失败不影响同 id 现有端口；同 id 重挂会 dispose 旧 handle | `packages/desktop/src/host/windowHostAttachmentRegistry.ts:1-130` |
| 3 | scope 为 `local {kind}` 或 `remote {kind, remoteSessionId, workspacePath, workspaceIdentity}` | `packages/shared/src/validation.ts:210-222` |
| 4 | `clientMode` 取 `desktop-continuous` / `web-remote-replayable`；远程媒体按 clientMode 选数据面 | `packages/desktop/src/host/index.ts:2007-2035` |
| 5 | 远程 attachment 在 session 换代或关闭时按 `remoteSessionId` / `generation` 清理 | `windowHostAttachmentRegistry.ts` 的 `detachRemoteSessionAttachments` / `detachStaleRemoteSessionAttachments` |
| 6 | CLI 按 `workspaceKey` 复用；`startingByWorkspaceKey` Promise 串行启动、`restartGenerationByWorkspaceKey` 记录换代、空闲回收与 watchdog recycle | `packages/services/src/zcode-agent/zcodeAgentProcessManager.ts:554-595,641-751` |
| 7 | 身份 key 统一为 `workspaceIdentity?.trim() || workspacePath` | `packages/desktop/src/host/index.ts:1766-1773`；`AGENTS.md` Workspace Identity |
| 8 | ND04 已提供 Host 进程监管：`StartHost`、`Handshake`（建 Channel）、`Close`（EOF→5s→终止→3s→强杀）、`Call`/`Listen` | `apps/zcode-native/internal/transport/host_process.go`；`channel.go` |
| 9 | 原生入口目前**未**拉起 Host，`ExitDetachAttachments`/`ExitStopChildren` 为空 stub | `apps/zcode-native/cmd/zcode-native/main.go`（`StartHost` 仅被集成测试使用） |
| 10 | Channel 按 `requestId` 多路复用，一个 reader goroutine 分发响应/事件，调用之间无共享串行点 | `apps/zcode-native/internal/transport/channel.go` |

## 二、边界与唯一所有者

```mermaid
flowchart TB
  subgraph Go[原生窗口进程（Go）]
    STARTUP[app.Startup<br/>启动阶段/写门禁]
    HM[app.HostManager<br/>每窗口唯一 Host owner]
    REG[app.AttachmentRegistry<br/>attachment 路由 owner]
    EXIT[app.ExitCoordinator<br/>退出步骤 owner]
    LANE[app.LaneGate<br/>控制面/交互面隔离]
  end
  subgraph Node[Node Host 子进程（entry-stdio）]
    SVC[services / agent / CLI<br/>workspaceKey 复用]
  end
  STARTUP --> HM
  HM -->|stdio ChannelConn| SVC
  HM --> LANE
  REG -.route.-> HM
  EXIT -->|detach| REG
  EXIT -->|stop-children| HM
```

- `app.HostManager` 唯一拥有 Host 子进程与握手后的 `ChannelConn`；其他层只拿只读通道，不自行 `exec`。
- `app.AttachmentRegistry` 唯一拥有 attachment 登记与释放；不得出现第二条路由写路径。
- 会话/队列/权限/持久化/CLI 复用归 Node Host，Go 不复制。
- 身份 key 统一 `workspaceIdentity?.trim() || workspacePath`，用于远程 attachment 路由与日志关联。

## 三、实现分层（不新增层）

沿用 `layerOrder: [contracts, ports, transport, app, ui, platform, cmd]`：

```text
internal/contracts/attachment.go       scope/clientMode/attachment/IdentityKey 纯类型与校验
internal/ports/host.go                 HostLauncher、WindowHostManager 端口
internal/ports/bridge.go               HostProcess 增补 Channel()/Close()（原有 Start/Handshake/Wait/Terminate/Kill）
internal/transport/host_launcher.go    把 ND04 Host 适配为 ports.HostProcess；runtime/bundle 路径解析
internal/app/host_manager.go           状态机、watchdog/重启、幂等 Stop、lane 门控的 Call/Listen
internal/app/attachment_registry.go    attachment 登记/释放/路由
internal/app/lane.go                   控制面/交互面并发门
```

`app` 依赖 `ports`（注入 launcher）与 `contracts`，不直接 `exec`；进程实现留在 `transport`，可被 fake 替换测试。

## 四、行为合同

### 4.1 Host 生命周期

```mermaid
stateDiagram-v2
  [*] --> starting
  starting --> handshaking: launcher.Launch
  handshaking --> ready: handshake ok
  handshaking --> failed: handshake error
  ready --> closing: Stop/退出
  closing --> closed: 子进程退出
  ready --> restarting: 意外退出(<=上限)
  restarting --> ready: 重启握手 ok
  restarting --> failed: 超出上限/握手失败
  failed --> closing: Stop
```

- 握手版本不一致按 `ValidateHandshakeVersions` 失败，进 `failed` 并保留诊断。
- `ready` 后子进程意外退出：在重启上限内重启一次并记录；超限进 `failed`。
- `Stop` 幂等：复用 `Host.Close`（EOF→5s→终止→3s→强杀），重复调用返回同一结果。
- 启动失败（缺 runtime/bundle 或拉起失败）不 panic：进 `failed` 并返回可诊断错误，由入口决定降级运行。

### 4.2 attachment 路由

- `Attach`：先 `scope.Validate()` 与 `clientMode` 校验，失败不改变同 `attachmentId` 现有登记。
- 同 `attachmentId` 重挂：原子替换并 dispose 旧 handle，旧 handle 只释放一次。
- `Detach`/`Dispose` 幂等；重复调用不重复释放。
- `DetachRemoteSession(id)` 清该远程 session 全部 attachment；`DetachStaleRemoteSession(id, gen)` 只清 `generation != gen`。
- `RouteByIdentity(identityKey)` 只返回 identity 匹配的远程 attachment；同路径不同 identity 不串线。
- 本地 scope 共享窗口 Host，不单独建第二份数据源。

### 4.3 控制面隔离

- `LaneGate` 为控制面与交互面各设独立并发额度；`Call` 按 channel 归入 lane。
- 慢控制调用只占控制额度，不阻塞交互调用（独立信号量）。

### 4.4 退出接线

- `quit`/`restart`：`block-new-work → detach → persist → stop-children`。
- `reconnect`：`block-new-work → detach`，不停 Host。
- detach 调 `registry.Dispose()`，stop-children 调 `hostManager.Stop(ctx)`；单步失败不跳过后续（沿用 ND07）。

## 五、验收与验证

| 命令 | 覆盖 |
| --- | --- |
| `pnpm native:test` | Host 状态机（ready/握手失败/意外退出重启/超限失败/Stop 幂等）；attachment（scope 校验、同 id 重挂、remote/stale、identity 不串线、dispose 幂等）；lane（控制慢不阻塞交互）；路径解析 |
| `pnpm native:test:integration` | 真实 Host：经 `HostLauncher` 启动 → 握手 → `system.info` → `Stop` 退出码 0 |
| `pnpm native:vet` | 静态检查 |
| `pnpm native:fmt-check` | gofmt |
| `pnpm architecture:check --changed` | 层边界与 contracts 纯度 |
| `pnpm typecheck` / `pnpm lint` | 跨包门禁不回归 |

## 六、延期与去向

| 项 | 去向 |
| --- | --- |
| 会话创建/发送/排队/审批、真实 `v4/conversation/subscribe` 往返 | ND15（ND05 剩余 e2e 随其闭合） |
| scheduler claim→route→execute→settle | ND40（本轮仅 seam） |
| 多窗口、布局恢复、Dock activate | ND10 |
| 远程 attachment 全链路、手机 `web-remote-replayable` | ND35/ND45 |
| plugin/mcp-status 控制面业务 | ND33/ND34 |
| 安装包内 runtime/bundle 路径、托盘图标、深链注册 | ND49（本轮 env/相对路径解析 + 降级） |
