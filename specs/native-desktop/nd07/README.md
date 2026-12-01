# ND07：原生窗口、启动、系统行为与退出

**状态：已完成（生命周期竖切，2026-12-01；含延期项）。** 依赖 ND03–ND06。本轮交付窗口规格与几何、启动阶段与写入门禁、关闭/退出判定、单实例参数转发与原版深链语法（workspace/open）。托盘、Host 解绑、系统集成等按证据延期，见「未完成与延期」。

验证结果（Windows x64）：`pnpm native:test` / `native:vet` / `native:fmt-check` / `architecture:check --changed` 通过；`--identity-check` 隔离根冒烟通过，退出后无锁残留。真实窗口/托盘矩阵需人工执行（见「验证」）。

## 目标

1. 用 MyGo 原生窗口替换 Electron 窗口：默认 1200×800、最小 480×640，窗口位置/尺寸/最大化/全屏由 MyGo `StateKey` 保存并只恢复到当前显示器可见区域。
2. 启动阶段显式化（Booting → Loading → WorkspacePending → Ready），工作区未就绪前禁止写操作；单个阶段失败不污染后续判定，失败原因可诊断。
3. 关闭语义对齐原版：Windows 开启关闭到托盘时隐藏窗口并保留任务；macOS 关闭窗口不退出进程；最后一个窗口关闭（非 macOS）请求退出；强制退出/显式退出跳过托盘。
4. 退出按固定顺序执行：阻止新工作 → 解除 attachment → 持久化 → 停止子进程；幂等，单步失败不跳过后续步骤。
5. 单实例由 ND06 身份锁判定；后启动实例把命令行与深链转发给首个实例后退出。深链语法支持 `zcode-native://workspace/open?path=` 与 `--open-workspace <path>`，拒绝原版 `zcode:` scheme。

## 非目标

- 不实现 Host 解绑、子进程退出与 lease 回收（ND08）：退出序列保留步骤与钩子，实际动作随窗口级 Host 接入。
- 不实现 workspace/任务打开的产品界面（ND09）：深链路由到启动队列并聚焦窗口，打开动作由 workbench 消费。
- 不实现多窗口布局恢复（ND10）；当前单主窗口。
- 不实现系统菜单全量命令、通知/声音、全局键、文件对话框、剪贴板、编辑器检测、防休眠与辅助权限（无调用方，随 ND08/ND31/ND39/ND49）。
- 不实现更新、深链协议注册与安装包图标（ND49）。本轮 `RegisterURLScheme` 仅在显式 `--register-deep-link` 时执行。

## 已核对事实

| 事实                                                                | 原版证据                                                                                                                                                                     |
| ------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 默认 1200×800、最小 480×640，按工作区裁剪并持久化 maximized         | [desktopWindowSize.ts](../../../packages/desktop/src/main/desktopWindowSize.ts)                                                                                              |
| Windows/Linux 自绘窗口（`frame:false`），macOS 隐藏标题栏保留红绿灯 | [desktopWindowChrome.ts](../../../packages/desktop/src/main/desktopWindowChrome.ts)                                                                                          |
| Windows 关闭到托盘默认开启；隐藏时不触发退出                        | [validationAppSettings.ts](../../../packages/shared/src/validationAppSettings.ts)、[desktopWindowLifecycle.ts](../../../packages/desktop/src/main/desktopWindowLifecycle.ts) |
| 非 macOS 最后窗口关闭走确认/退出；macOS 仅关窗                      | [desktopWindowLifecycle.ts](../../../packages/desktop/src/main/desktopWindowLifecycle.ts)                                                                                    |
| 托盘菜单提供「显示当前窗口」「退出」                                | [index.ts](../../../packages/desktop/src/main/index.ts)                                                                                                                      |
| second-instance 优先读预解析深链，再取 `--open-workspace`           | [desktopSecondInstanceDeepLink.ts](../../../packages/desktop/src/main/desktopSecondInstanceDeepLink.ts)                                                                      |
| 深链 host：workspace `/open?path=`；oauth/payment/share 另有回调    | [desktopDeepLinkUrl.ts](../../../packages/desktop/src/main/desktopDeepLinkUrl.ts)                                                                                            |
| 退出前阻止新工作并完成清理（before-quit）                           | [index.ts](../../../packages/desktop/src/main/index.ts)                                                                                                                      |

MyGo v0.10.0 提供所需原语：`WindowOptions.StateKey`（窗口状态持久化与显示器可见性校验）、`Window.OnClose/PreventDefault`、`App.SetPath`（用户数据/缓存根隔离）、`App.OnBeforeQuit`、`Tray`、`TitleBarStyleHidden` + `ui.Context.TitleBar`/`DragWindow`、`App.Relaunch`。

## 身份与窗口

| 项                  | 值                                                        |
| ------------------- | --------------------------------------------------------- |
| 窗口标题            | `ZCode Native`                                            |
| 窗口状态 key        | `main`                                                    |
| 默认尺寸 / 最小尺寸 | 1200×800 / 480×640                                        |
| 窗口壳              | 隐藏系统标题栏，视图绘制拖动区并让出系统窗口控件空间      |
| 关闭到托盘          | Windows 且托盘可用时默认开启；显式退出/强制退出跳过       |
| 用户数据 / 缓存根   | ND06 的 `<userData>` / `<cacheRoot>`，MyGo `SetPath` 覆盖 |

## 启动与写入门禁

```mermaid
stateDiagram-v2
  booting --> loading: 创建窗口
  loading --> workspace_pending: 等待工作区
  loading --> ready: 无待恢复工作区
  workspace_pending --> ready: 工作区就绪
  any --> failed: 阶段错误/panic
  ready --> shutting-down: 退出开始
  failed --> shutting-down: 退出开始
```

- 唯一 owner：`app.Startup`。任何写操作前必须 `CanWrite()`（仅 `ready` 为真）。
- 阶段函数 panic 被转换为失败，记录阶段名与原因；失败后写门禁保持关闭。
- 启动期间收到的深链/路径请求进入队列，`MarkReady` 后按到达顺序交付。

## 关闭与退出

```mermaid
sequenceDiagram
  participant OS as 窗口系统
  participant W as WindowManager
  participant E as ExitCoordinator
  participant S as Startup
  OS->>W: OnClose
  W->>W: DecideWindowClose(tray/force/explicit/last)
  alt windows+tray 可用且非强制
    W->>OS: Hide + PreventDefault
  else 最后窗口（非 macOS）
    W->>W: MarkForceQuit
    W->>OS: PreventDefault + App.Quit
  else macOS / 强制退出
    W->>OS: 允许关闭
  end
  OS->>E: OnBeforeQuit
  E->>S: block-new-work
  E->>E: detach-attachments → persist-state → stop-children
```

- `ExitPlan` 只接受合同定义的规范步骤顺序；`Begin` 幂等，二次调用等待并返回同一结果。
- 单步超时 5s，失败记录后继续后续步骤；`SessionEnding` 时同样同步执行，不弹窗、不等待。

## 单实例与深链

```mermaid
sequenceDiagram
  participant B as 后启动实例
  participant L as instance.lock
  participant A as 首个实例
  B->>B: 监听回环中继（127.0.0.1:0）
  B->>L: 原子获取身份锁
  L-->>B: 已存在（PID 存活）
  B->>L: 读取 holder.relayAddress/relayToken
  B->>A: JSON {token, args, cwd}
  A->>A: 校验 token → 解析参数 → 入队/交付 → 聚焦窗口
  A-->>B: {"ok":true}
  B->>B: 退出 0
```

- 锁持有者 JSON 增加 `relayAddress`/`relayToken`（仅本机回环、常量时间比较），仍由 ND06 身份锁唯一裁决归属。
- 解析规则对齐原版：`--open-workspace <path>` / `--open-workspace=<path>`、原生 scheme 深链、存在的目录参数；原版 `zcode:` scheme、oauth/payment/share 回调、未知 scheme 记录拒绝原因。

## 验收场景（自动化）

| 场景                                                                               | 覆盖                                                       |
| ---------------------------------------------------------------------------------- | ---------------------------------------------------------- |
| 关闭判定：Windows 托盘/强制/显式/最后窗口、macOS、非最后窗口                       | `contracts/window_test.go`                                 |
| 启动阶段合法迁移、写门禁、失败保持关闭、panic 隔离、就绪后按序交付队列             | `contracts/startup_test.go`、`app/startup_test.go`         |
| 退出步骤规范顺序、幂等并发、单步失败继续、取消与超时                               | `contracts/exit_test.go`、`app/exit_test.go`               |
| 深链 workspace/open、`--open-workspace`、引号/相对路径、拒绝原版 scheme 与延期回调 | `contracts/launch_test.go`、`platform/launch_args_test.go` |
| 第二实例转发：token 校验、地址缺失/不可达、首个实例收到参数                        | `platform/instance_relay_test.go`                          |
| 窗口管理器：隐藏/显示/聚焦、强制退出标记                                           | `app/window_test.go`                                       |

## 未完成与延期

| 项                                                                                                  | 原因与去向                                                                |
| --------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------- |
| Host attachment 解绑、子进程退出、lease 回收                                                        | 窗口级 Host 属 ND08；`ExitPlan` 已预留步骤，接入时填充                    |
| 多窗口与布局恢复、多显示器人工矩阵                                                                  | ND10；DPI 已有 ND01 书面例外                                              |
| 缩放档位持久化                                                                                      | 属设置服务（ND31）                                                        |
| 系统菜单全量、通知/声音、全局键、文件对话框、剪贴板、打开/Reveal、编辑器检测、防休眠、显示/辅助权限 | 当前无调用方；随 ND08/ND31/ND39 接入                                      |
| 深链协议注册与内置托盘图标                                                                          | 安装包/更新属 ND49；本轮仅 `--register-deep-link`、`--tray-icon` 显式开启 |
| macOS `open-url` 运行期事件、Linux 桌面环境 argv 重排                                               | 需打包与真机矩阵，随 ND49                                                 |
| macOS 隐藏窗口后的重新显示（Dock activate）                                                         | 随 ND10/ND49 的窗口重开策略                                               |
| 首个实例退出期间的第二实例转发                                                                      | 当前直接提示已有实例；等待锁释放后重启随后续补强                          |
| 真实窗口/托盘人工矩阵（关闭到托盘、全屏、多显示器）                                                 | 需人工执行；托盘依赖 `--tray-icon`，DPI 已有 ND01 书面例外                |

## 验证

```bash
pnpm native:test
pnpm native:vet
pnpm native:fmt-check
pnpm architecture:check --changed
```

手动冒烟（Windows，需显式传入托盘图标）：

```bash
cd apps/zcode-native
bash ../../scripts/native/go-native.sh run ./cmd/zcode-native --tray-icon ../../packages/desktop/build/icon.png
bash ../../scripts/native/go-native.sh run ./cmd/zcode-native --open-workspace .   # 第二实例应聚焦首窗并退出
```
