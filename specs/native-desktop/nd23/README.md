# ND23 底部/侧栏终端、后台 Bash 与 PTY

**状态：已完成（2026-12-02，底部/侧栏终端、后台 Bash 与 PTY 适配竖切）。** 对应 [任务书](../reconstruction-tasks.md) ND23，依赖 ND01、ND07–ND10、ND12。全部实现留在 `native/mygo`；原版、生产数据与现有 terminal 服务不改写。

## 1. 源码合同与任务文字校正

- PTY 的事实与副作用由 Node `ITerminalService` 唯一拥有，公开 channel 为 `terminal`。来源：`packages/services/src/terminal/terminal.ts`、`terminalService.ts`。
- 公开能力仅限 `create` / `write` / `resize` / `dispose`，以及 `onDynamicData(id)` / `onDynamicExit(id)` 两个动态事件。没有终端列表、搜索、回放或第二套 shell 协议；不为原生化新增服务端方法。
- 原生端不自己启动 shell。MyGo `plugins/terminal` 只作为 VT 渲染端，通过 `Options.Conn` 消费服务下发的原始 PTY 字节，并把键输入、resize 写回服务；`Command` / `Dir` / `Env` 不使用。
- `create` 返回的 shell、字体、字号、profile theme、`fontFamilySource`、`windowsPty` 只用于显示。MyGo 没有等价的 `windowsPty` 选项，该字段仅严格解码保存，不伪造渲染差异。
- 任务文字的“后台 Bash 输出复用既有 work/session 事件”按当前公开合同落实为 `zcode-agent.backgroundBashOutputV4({sessionId, workId})` 的一次性快照查询；不新增 work 事件流，也不在 UI 里另起 shell 读取输出文件。
- 后台任务取消沿用现有 `cancelBackgroundWork {workId}` 命令；关闭输出面板不取消 work。

## 2. 唯一所有者

| 状态/行为 | 唯一所有者 |
| --- | --- |
| PTY 进程、终端的真实生命周期、shell/profile | Node `ITerminalService` |
| 原生终端会话记录（host session id、事件订阅、待写尺寸、退出码）、底部/侧栏 tab 与面板可见性 | `app.TerminalController` |
| 底部终端与会话的对应关系 | `TerminalController` 的 bottom registry（按 workspace key） |
| 侧栏终端与会话的对应关系 | `TerminalController` 的 side registry（按 side-pane tab id），与 bottom 不共享 |
| VT 屏幕、滚动缓冲、选区和输入 | `ui/workbench` 的 terminal runtime，按原生 session id 常驻 |
| 后台输出快照、轮询代际、暂停/跟随 | `app.BackgroundBashController`（单 tab 一份） |
| 后台 work 的取消 | `app.SessionCommandController.CancelBackgroundWork` |
| 侧栏标签本身（增删/激活/恢复） | 既有 `LayoutController` |

- 原生 session id 是本地派生键；Host 返回的 id 只由 `TerminalController` 保存并用于 RPC，不进入 UI 状态。
- `workspaceIdentity.trim() || workspacePath` 作为 workspace key；终端 cwd 使用真实 workspace 路径。远端未建立 terminal Host 路由时 fail-closed，不把远端路径交给本地 shell。

## 3. 时序与并发规则

```mermaid
sequenceDiagram
  participant U as 底部/侧栏 UI
  participant C as TerminalController
  participant T as terminal channel
  participant H as Node ITerminalService
  U->>C: EnsureBottom/EnsureSide(workspace, cwd, cols, rows)
  C->>C: 建立本地 session + Conn + 请求代际
  C->>T: create(cols, rows, cwd)
  T->>H: create
  H-->>T: id/shell/font/theme
  T-->>C: profile
  C->>T: onDynamicData(id) / onDynamicExit(id)
  H-->>T: 原始输出 / 退出码
  T-->>C: data / exit
  C-->>U: 快照 + notify
  U->>C: Conn.Write / Conn.Resize
  C->>T: write / resize（串行，不阻塞渲染）
```

- 每个 session 的 create、data、exit 都有请求代际；关闭、workspace 换代、重连后的迟到 profile/data/exit 一律丢弃。
- `resize` 只保留最后一次待发送尺寸；上一次 RPC 完成后发送最新值，不并发堆积。create 尚未返回时保存 pending size，返回后补发。
- `write` 按输入顺序提交；单次失败只记录真实错误，不自动重放。退出后的输入直接拒绝。
- data 事件先进入有界缓冲，再由 VT 端读取；exit 先标记退出，缓冲排空后 Read 返回 EOF，避免最后一段输出丢失。
- 面板隐藏、切换 workspace、切侧栏标签只 detach 显示，不 dispose PTY；显式关闭 session、关闭 workspace、窗口退出才 dispose。
- Host 重连后旧的 host session id 全部失效：本地清空两个 registry 并释放 VT，之后按需重建，不把旧 id 当作可继续写入的会话。

## 4. 用户面语义

### 底部终端

- `Ctrl+J`（`toggleTerminal`）或工作区 Header 的“终端”入口切换底部面板。
- 每个 workspace 独立保存 tab 列表与 active tab；切换 workspace 只切换可见 tab，不卸载其他 workspace 的 PTY。
- 首次展开才创建 PTY；多 tab 可新建、切换、关闭。关闭非最后 tab 才 dispose 对应 session；关闭最后 tab 只收起面板并保活。
- PTY 自然退出删除对应 tab；当前 workspace 的最后一个 session 退出时收起面板。非当前 workspace 的退出只删除自己的 tab。
- 面板高度可拖动，限制在 160–600 DIP；拖动结束后只提交一次最终高度。

### 侧栏终端

- Header 或空态入口打开 `terminal` 侧栏标签；标签 id 即 side registry key。
- 切换 workspace 只 detach；tab 仍存在时重挂复用同一 VT/PTY/scrollback。
- 关闭侧栏标签（含关闭其他/全部）、关闭 workspace 时释放对应 PTY 与订阅；释放后重开是新的 shell。
- 底部与侧栏永远不共享 session，也不共享 registry。

### 后台 Bash 输出

- 后台工具行提供“查看后台输出”入口，按 workspace + session + workId 复用同一 `bash-output` 标签。
- 面板可见且状态为 running 时每 1 秒查询一次；隐藏立即停止轮询，迟到结果不写入。
- 展示真实 status、output、truncated、outputPath 或 unavailable/unsupported/read_failed 错误；失败可重试。
- 用户上翻后暂停跟随，回到底部恢复；关闭面板不取消 work。运行中可显式取消，取消走 `cancelBackgroundWork`。

## 5. 正式测试与验收

1. contracts：create/profile/theme/windowsPty 严格枚举与可选字段；data/exit 事件边界；底部 tab 编号最小空位；关闭/退出动作矩阵；background bash union 与 UTF-16 上限。
2. transport：准确 channel/method/位置参数、严格 decode、错误 DTO 拒绝、动态事件 arg、重连后重新解析连接、远端 fail-closed。
3. app：create/data/exit/resize 代际、pending size、write 顺序、退出后拒绝输入、关闭最后 tab 保活、PTY 退出删除 tab、workspace 隔离、侧栏标签释放、重连清理、后台轮询暂停/恢复与迟到结果。
4. UI：headless MyGo 事件驱动底部 tab 新建/切换/关闭、Ctrl+J、侧栏终端复用、后台输出状态与取消入口；不弹出无关系统窗口。
5. 真实隔离 Host（`-tags=integration`）：通过真实 `terminal` channel 创建 shell、写入命令、收到 data、resize、dispose；后台 Bash 用 fake agent 响应验证快照解码；不访问外部服务。
6. 全部临时 fixture 自动清理。实际执行 native build/test/vet/fmt-check、`architecture:check --changed`、根 `pnpm typecheck`/`pnpm lint`。

## 6. 验证记录（2026-12-02）

- `bash scripts/native/go-native.sh build ./...`、`vet ./...`、`test ./...`：通过。
- `bash scripts/native/fmt-check.sh`：gofmt OK。
- `pnpm architecture:check --changed`：0 violations。
- `pnpm typecheck`：0 errors；`pnpm lint`：0 errors / 69 个既有 warning。
- 真实隔离 Host（`-tags=integration -run TestTerminalRealHost`）：真实 `terminal` channel 创建 shell、订阅 data/exit、resize、写入命令并收到退出码；临时工作区/数据自动清理。
- 纯合同/控制器/界面测试覆盖：profile/theme/windowsPty 校验、tab 编号与关闭/退出动作、background bash union 与 UTF-16 上限、RPC 参数与严格 decode、事件流损坏拒绝、底部 tab 保活/非最后关闭释放/PTY 退出隐藏、resize 待发、侧栏与底部分离、create 失败重试、workspace 回收、后台轮询暂停/恢复、Ctrl+J 与侧栏关闭释放。
- 未在本轮取得证据：Windows 真实系统窗口手感与 DPI、macOS/Linux、远端终端、真实后台 work 输出。
