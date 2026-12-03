# ND28 内置浏览器、人类与 Agent 浏览器及数据设置

**状态：A+B 已实现并验证（2026-12-03）。** Chrome 导入仅覆盖 Cookie（localStorage 未导入，Chrome app-bound 加密可能不可读）；权限保持策略型边界，不提供逐站点弹窗。 对应 [任务书](../reconstruction-tasks.md) ND28，依赖 ND05、ND07–ND10、ND13 与 B01。用户已确认 B01 边界与“先 A 后 B”的交付顺序；A 阶段已建立端口、合同、内容引擎、Host 回传桥与原生界面，验证记录见第 14 节。全部改动留在 `native/mygo`，`packages/**` 行为未修改。

## 1. 现状与目标

原版浏览器不是 BrowserView，而是 renderer 中的 Electron `<webview>` guest：

- 人类输入（鼠标、键盘、滚轮、IME、缩放）由 guest 的 Chromium 输入管线直接处理；宿主只负责布局、焦点与缩放补偿。
- Agent 输入、截图、DOM 快照与 Playwright 能力由 Electron main 通过 `webContents.debugger`（CDP 1.3）执行；命令面共 49 个方法，定义在 `packages/shared/src/browser-use/commands.ts` 与 `command-metadata.ts`。
- 每个 tab 是 main 侧 `ManagedTab`，带 `origin(user|agent)`、`lifecycle(active|deliverable|handoff|closed)`、`claimable`、`viewportOverride`、`guestGeneration` 与 scope 七元组；上限 32，residency 五态由 `BrowserTabResidencyCoordinator` 维护。
- 截图依赖 renderer 合成 surface 的 prepare/ready/release 握手；录制依赖隐藏 `BrowserWindow` + `getDisplayMedia` + `MediaRecorder`。
- 所有能力都建立在 Electron 专有对象上，原生版必须整体替换，但不能删除页面语义与 Agent 能力。

ND26/ND27 已经证明“受控 Chromium 内容进程 + 原生像素/几何 + 严格 stdio 合同”可用：Word 用真实排版返回字符/链接/锚点几何，PPTX 返回元素几何并在同一进程导出 PDF。ND28 把这条路线从只读内容扩展到**有网络、可交互、人类与 Agent 共用**的浏览器。

目标不是“能看网页”，而是：

1. 同一个页面同时接受人类导航与 Agent 操作；
2. 保留 tab 归属、claim/handoff、双 viewport owner、权限/下载/弹窗/Cookie、数据清理与录制；
3. 元素选择、快照和动作基于 DOM 语义，不用像素点击替代；
4. 不引入 WebView 承载工作台，不把浏览器降级成截图查看器。

## 2. B01 边界结论（待用户确认）

B01 的事实冲突是“任意网页 + DOM 选取 + CDP 需要真实浏览器引擎”与“整个应用完全没有浏览器引擎”不能同时成立。ND26/ND27 已经用受控 Chromium 承担文档排版。ND28 提议把边界固定为：

1. **应用外壳与工作台仍是 MyGo 原生**，不使用 WebView、不把 HTML/React 页面作为产品 UI；`ui.WebView` 不得出现在工作台。
2. **浏览器标签页是唯一的网页表面**：由每窗口一个独立的受控 Chromium 内容进程渲染，页面像素经帧流回传，由 MyGo 原生窗口合成；不使用 Electron，不共享 Office 内容进程的沙箱。
3. **帧流只承担显示**：点击、填表、滚动、选取、快照一律通过 DOM/CDP 语义执行；坐标由元素几何或 `DOM.getNodeForLocation` 决定，禁止用截图坐标替代元素身份。
4. **网络、Cookie、下载、弹窗、dialog、书签式导航与 Agent 能力按浏览器产品语义实现**；不采用外置系统浏览器顶替内置浏览器，不删除 Agent 浏览器工具。
5. 与 ND26/ND27 的区别是风险等级：文档预览只加载打包资源且禁网；浏览器必须访问任意 http/https 页面，因此需要独立的进程、网络策略、持久化 profile、下载与崩溃恢复边界。

**该边界下无法等价复刻、需要用户明确接受的取舍：**

| 原版能力 | 原生方案 | 差异 |
| --- | --- | --- |
| 站点权限请求弹窗（摄像头/麦克风/定位/通知） | Chromium 内容进程没有可注入的 permission request 事件；按设置中的策略预授权或拒绝 | 不能逐站点弹原生确认框；属于引擎边界而非实现遗漏 |
| 关闭后恢复完整前进/后退历史 | Electron `navigationHistory.restore` 无 CDP 等价物 | 同一进程内保留历史；跨进程只恢复当前 URL（原版生产装配本就不注入 recoveryStore） |
| 录制 | 同进程隐藏 recorder 页面 + `MediaRecorder` 生成 WebM | 可等价，但依赖额外页面与编码预算 |
| 证书例外 | 会话级 `--ignore-certificate-errors-spki-list` 或整体忽略 | 与原版 session 级语义一致，不支持逐站点临时例外 |
| Chrome 数据导入 | 脱离 Electron `session.cookies.set`，需自建 cookie 写入与 LevelDB 读取 | 高风险子项，排入后续阶段并保留真实缺口 |

若用户不接受第 1–4 条或上述取舍，ND28 保持 blocked，不以截图流、外置浏览器或删除权限/录制来换取“完成”。

## 3. 唯一所有者与层边界

| 状态/行为 | 唯一所有者 |
| --- | --- |
| 浏览器标签壳：tabId、url、title、favicon、origin、lifecycle、claimable、scope、可见性、pane/标签位置 | `app.BrowserController`（新建），只读投影给 UI |
| 人类 viewport 偏好（normal/responsive、宽高、zoom） | `app.BrowserController` 的 per-window 偏好，持久化到原生用户数据根 |
| Agent viewport override、页面运行态、CDP、Cookie、dialog、下载、弹窗、residency、页面代际 | `internal/platform/browser` 内容引擎；每个 tab 一个租约 |
| 人类输入映射、地址栏草稿、toolbar 局部态、tab 内滚动 | `ui/workbench` 按 tab 的局部状态 |
| Agent 命令的路由、scope 校验、claim/handoff 授权 | Host `browserControlExecutor` + 原生回环控制桥；执行落 `app.BrowserController` |
| Agent 会话/turn/权限事实 | 仍归 CLI/Host，浏览器引擎只执行命令，不写会话事实 |
| 下载落盘位置与危险确认 | `app.BrowserController`（默认下载目录） |
| 浏览器设置、清缓存/清全部、证书策略 | `app.BrowserController` + 原生设置入口（ND31 接入完整设置导航） |

依赖方向：`ui/workbench → app.BrowserController → ports.BrowserEngine → platform/browser → Node 内容引擎`。UI 不直接调用内容引擎或 Host，`packages/**` 不感知原生浏览器。

```text
MyGo 原生窗口 / 工作台
  │ 人类输入：指针 / 键 / IME / 滚轮 / 缩放
  ▼
app.BrowserController ── 唯一 tab 壳与偏好 owner
  │ 命令 + 代际
  ▼
ports.BrowserEngine
  │ NDJSON：请求 / 响应 / frame 事件
  ▼
受控 Chromium 内容进程（每窗口一个）
  │ Playwright + CDP
  ▼
页面（DOM / 网络 / Cookie / 下载 / dialog）
```

## 4. 进程、通道与帧

### 4.1 每窗口一个 BrowserEngine

- 新增 `scripts/native/browser/` Node 边车，由 Go 以 `node main.mjs` 拉起；进程属性沿用 `platform/office` 的隐藏窗口与 `CREATE_NO_WINDOW`。
- 引擎按需启动；关闭标签不必停进程，窗口退出时 `shutdown` 关闭 Chromium 与 profile。
- Chromium 使用持久 profile：`<CacheRoot>/browser/profile`，对应原版 `persist:zcode-embedded-browser` 的单分区行为；Cookie/登录态跨重启保留。
- 浏览器进程独立于 Office 内容进程，不复用 Office 的“仅打包资源、禁网”上下文；避免把禁网沙箱降级成可导航实例。
- 引擎崩溃：Go 侧检测 EOF/退出，pending 请求以 `browser_unavailable` 结算，下一次命令重建进程并推进 generation；旧 tab 租约、帧与迟到结果按代际丢弃，tab 壳保留为 suspended，激活时按最后 URL 重建页面。

### 4.2 NDJSON 协议

沿用 ND26/ND27 的严格帧格式与大小上限，新增事件帧：

```text
请求  {"id":"browser-12","method":"navigate","tabId":"t1","url":"https://example.com"}
成功  {"id":"browser-12","result":{...}}
失败  {"id":"browser-12","error":{"code":"navigation_blocked","message":"...","sideEffect":"none"}}
事件  {"event":"frame","tabId":"t1","seq":42,"width":1280,"height":720,"dpr":1,"format":"jpeg","data":"<base64>"}
```

- 请求 id 由 Go 生成并校验 `^[a-z0-9-]{1,80}$`；重复 id 拒绝。
- 方法表：`openTab/closeTab/activateTab/listTabs/navigate/history/getState/input/setViewport/setZoom/startFrames/stopFrames/screenshot/snapshot/domAction/evaluate/waitFor/getDialog/handleDialog/listDownloads/openFilePicker/claimTab/finalize/close/shutdown/cancel`；Agent 的 Playwright 动作在引擎内由同一方法族分发。
- 事件帧：`frame`、`state`、`title`、`favicon`、`dialog`、`download`、`popup`、`permissionDenied`、`crashed`、`closed`。事件不带 `id`，Go 的通用内容引擎必须区分响应与事件；Office 传输层的迁移安排见第 12 节。
- 协议上限复用 160 MiB/帧；单帧 JPEG base64 上限 8 MiB，超过则丢弃并降级为低质量帧；字符串/嵌套校验沿用 `protocol.mjs` 的线性计数。
- 取消：`{"method":"cancel","targetId":...}` 中止对应 Playwright/导航动作；导航类取消返回 `cancelled`，副作用不确定时 `sideEffect:"uncertain"`。

### 4.3 帧流与背压

- 可见 tab 使用 CDP `Page.startScreencast`，`format:"jpeg"`、质量 65–75、`everyNthFrame:1`，由引擎按 15 fps 合并（上限 30 fps）；只保留最新一帧，上一帧未写完时替换而不排队。
- 不可见 tab 停止 screencast，但页面继续运行，保持后台任务、定时器与音频；恢复可见时重新开始并立即送一帧。
- Go 侧每 tab 只保留最新 JPEG 序号；旧序号丢弃，不把积压帧逐帧解码。解码在独立 goroutine 完成，生成 `image.RGBA` 后包装 `ui.NewBitmap`，UI 帧只做绘制；关闭 tab 立即释放位图。
- `deviceScaleFactor` 取 `clamp(显示缩放 × 系统缩放, 1, 2)`；帧的最大边 4096、最大像素 24M，超出时先降 dpr 再降 CSS 视口。
- 首帧、输入到下一帧的延迟、丢帧率进入性能记录；真实 Chromium 内存计入 ND47 总量，不能以停止后台 tab 换取指标。

### 4.4 人类输入映射

`ui.InputEvent` 已覆盖所需事件，浏览器表面用 `HandleInput` 接收：

| MyGo 事件 | CDP |
| --- | --- |
| `InputPointerDown/Up/Move` | `Input.dispatchMouseEvent`（按下/抬起/移动、按钮、点击计数、修饰键） |
| `InputScroll` | `Input.dispatchMouseEvent` 的 `mouseWheel`；DIP 按当前显示缩放换成 CSS px |
| `InputKeyDown/Up` | `Input.dispatchKeyEvent`；`Code`/`Key`/`Mods` 映射修饰位与 `windowsVirtualKeyCode` |
| `InputText` | `Input.insertText` |
| `InputCompose` | `Input.imeSetComposition`；空 `Text` 结束组合 |
| `InputZoom` | `Input.dispatchMouseEvent` + Ctrl 的滚轮，或 `Emulation.setPageScaleFactor`（按页面语义选择） |

- 指针坐标先由表面 DIP 换算为 CSS 视口坐标，再交给 CDP；缩放/响应式模式下换算必须使用同一套几何，不能出现命中偏移。
- 焦点：点击页面表面时让表面获得键盘焦点并开启文本输入；失去焦点时结束组合输入。IME 组合通过 `HandleTextInput` 的最小客户端转发到 CDP。
- 人类输入与 Agent 输入共用同一个页面序列化边界：引擎按到达顺序应用，指针移动可合并，按下/抬起/键事件不可重排。

### 4.5 viewport、zoom 与 DPI 的双 owner

- **人类偏好**：`{mode:"normal"|"responsive", width, height, zoom:"fit"|50|75|100|125|150|200}`，默认 `normal / 393×852 / fit`，只由人类界面读写，持久化在原生用户数据根。
- **Agent 运行态**：每个 tab 的 `viewportOverride`，Agent 新建 tab 默认 1280×720；`browserViewportSet/Reset` 只改当前 tab，不写人类偏好。
- `normal`：CSS 视口等于可见 pane 的 DIP 尺寸；`responsive`：CSS 视口为偏好宽高，显示时按 `fit` 或百分比缩放。
- Agent tab 即使是 human 打开后被 claim，仍使用 Agent viewport override；handoff 后回到人类偏好。两者不合并成一个对象。

## 5. Agent 命令通路（Host → 原生）

原生 Host 是 stdio 模式的 `@zcode/server`，当前只暴露 `IZCodeAgentService` 等服务，没有 Electron 的 `parentPort`，也没有 `browserControlExecutor`。Agent 的 browser-use 工具由 `runtimeFeatures.browserUse === true` 且存在 `browserControlPort` 才注入（`apps/zcode-cli/packages/core/src/runtime/helpers/runtime-tools.ts`）；Host 侧的执行桥定义在 `packages/services/src/node.ts` 的 `createLocalServices` 选项。

采用**原生专用回传桥**，不改共享 RPC 协议：

1. Go 在窗口 Host 启动前创建一个仅监听 `127.0.0.1` 的临时控制服务，生成 256 位随机 token；token 与地址通过环境变量传给 Host，不写 argv、不进日志。
2. 原生 Host bundle 使用 `scripts/native/host-build/entry-native.ts` 作为入口：复用 `createStdioServer`、`registerStdioProcessLifecycle` 与 `createLocalServices`，注入一个 `browserControlExecutor`，把 `list/execute` 以 HTTP POST 转发到 Go；`packages/**` 不修改。
3. Go 校验 token、请求大小与 scope 后，转 `app.BrowserController`，再落 `ports.BrowserEngine`；结果按 `requestId` 原样返回，超时 30s，取消通过 `cancelRequest` 命令传播。
4. 未配置该环境变量时 executor 不注入，Host 行为与当前一致；原版与远端 stdio 不受影响。

```mermaid
sequenceDiagram
  participant A as CLI Agent (browser-use)
  participant S as 原生 Host (@zcode/server)
  participant B as 回环控制桥 (Go, 127.0.0.1+token)
  participant C as app.BrowserController
  participant E as BrowserEngine (Node+Chromium)
  A->>S: node_repl / agent.browsers.execute
  S->>B: POST /execute {requestId, scope, command}
  B->>B: 校验 token、requestId、workspace/session scope
  B->>C: Dispatch(command)
  C->>E: navigate/click/snapshot/...
  E-->>C: result + 事件（frame/state/dialog）
  C-->>B: browserCommandResult
  B-->>S: 200 result
  S-->>A: 同源结果
```

- 不采用“扩展 `@zcode/rpc` 支持 server→client 请求”：那会改变经典 Desktop、远端和手机共用的协议语义，且当前 Go 通道只处理响应与事件；回环桥把变化限制在原生 Host 装配层。
- 回环桥只做鉴权与转发，不保存 tab/命令状态；真正的 tab 事实在 `BrowserController` 与引擎。
- 手机/远端 `clientMode` 原样透传，不在原生侧另造恢复链路。

## 6. Tab 模型、归属与生命周期

```go
type BrowserTab struct {
    TabID        string
    WindowID     string
    WorkspaceKey string   // identity || path
    SessionID    string
    RemoteSession string
    Origin       string   // user | agent
    Lifecycle    string   // active | deliverable | handoff | closed
    Claimable    bool
    URL, Title, FaviconURL string
    Residency    string   // live-visible | live-background | suspended | restoring
    Generation   uint64
    Viewport     BrowserViewport // 运行态 CSS 视口 + dpr
    OpenedAt, LastSelectedAt time.Time
}
```

- `tabId` 由原生生成并跨引擎重建保持稳定，不交给 Chromium 的 targetId；页面重建只推进 generation。
- 同一窗口、同 workspaceKey、同 sessionId、同 remoteSessionId 且 `claimable` 的用户 tab 才能被 Agent `claimTab`；claim 即归属 Agent，handoff/deliverable 释放回用户。
- `turnEnded`、`closeSession` 只释放 Agent 控制权，不关闭 tab；用户手关才关闭页面。与原版一致。
- 上限 32/窗口；超出时按最后活动时间、最后选中、打开时间淘汰**非保护** tab。保护条件：可见、正在操作、正在抓帧/截图、正在下载、正在加载、正在播放音视频。淘汰先持久化壳与最后 URL，再关页面，标为 suspended。
- residency 五态保留；因为不再有 renderer 握手，`suspend-pending/restoring` 的 ACK 变成引擎内部完成点：`markRestoring → 重建页面 → 成功进入 live / 失败回 suspended`，所有迟到 attach、帧和结果按 generation 丢弃。
- 应用退出不自动恢复 tab（与原版生产装配一致，原版 recoveryStore 未注入）。崩溃或引擎重启后，已在内存的 tab 壳按最后 URL 重建。
- 关闭标签释放页面、帧位图、dialog/download 记录与 Agent 租约；幂等重复关闭返回成功。

## 7. 人类交互面

- 侧栏新增 `browser` 与 `browser-use` 两种标签的正文（合同已存在 `SidePaneBrowser`/`SidePaneBrowserUse`）；`browser` 由用户入口创建，`browser-use` 由 Agent 命令创建并展示。
- Toolbar：后退/前进/刷新、地址栏（回车导航、可复制、加载中状态）、停止、标题/favicon、在外部浏览器打开、viewport 模式与宽高、zoom 选择。
- 页面区域：`ui.Image` 绘制最新帧，加载中/错误页/崩溃页有明确状态与“重试/外部打开”；链接不拦截，由 Chromium 导航。
- 人类 dialog：alert/confirm/prompt/beforeunload 显示原生模态，接受/取消/输入文本；不得自动 dismiss。
- 下载：默认保存到系统下载目录，重名自动避让；完成后 toast，可“在文件夹中显示”。危险扩展名在 ND28-B 增加确认。
- 弹窗：用户手势触发的 `window.open` 创建新的 `browser` 标签；Agent tab 的弹窗归属同一 Agent 会话；非用户手势或无 URL 的弹窗按 Chromium 默认阻断并记录事件。
- 文件上传：人类点击 `<input type=file>` 时打开原生文件选择框并 `setFiles`；Agent 侧保持原版 `capability_unsupported`。
- 快捷键：Ctrl/Cmd+L 聚焦地址栏、Ctrl/Cmd+R 刷新、Alt+Left/Right 前进后退，复用现有快捷键表，不新增专用输入框。

## 8. Agent 能力面

按 `packages/shared/src/browser-use/commands.ts` 的 49 个方法分组交付：

| 阶段 | 方法 |
| --- | --- |
| A（本轮竖切） | `navigate/back/forward/reload/getState/screenshot/snapshot/elementInfo/evaluate/waitFor`、`click/fill/type/press/cuaKeypress/scroll/cuaScroll/domCuaScroll/hover/select/check/drag/cuaDrag`、`getDialog/handleDialog`、`newTab/list/listUserTabs/claimTab/activateTab/finalizeTabs/markDeliverable/markHandoff/nameSession/finalize/turnEnded/closeSession/cancelRequest/close`、`browserVisibilityGet/Set`、`browserViewportSet/Reset`、`capabilities` |
| B（收口前） | `playwright` 的 `domSnapshot/elementInfo/elementScreenshot/evaluate/waitForLoadState/waitForURL/waitForEvent/locator`（17 种 locator 操作按 Playwright 原生 API 映射）、`playwrightWaitForTimeout`、`recordingStart/Status/Cancel` |
| C / 记录缺口 | `locator.fileChooserSetFiles` 与原版一致返回 `capability_unsupported`；完整 history restore、逐站点权限确认、`downloadMedia` 之外的边角操作 |

实现要点：

- **snapshot/DOM ref**：保留原版结构（`ref/tag/role/name/text/value/disabled/checked/selector/xpath/rect/inViewport/parentRef/framePath/attributes`），按 DOM 序分配 `e1...`；导航、重绑或截断后旧 ref 返回 `ref_not_found`。frame 穿透与 OOPIF 用 Playwright frame locator/DOM 描述实现。
- **动作定位**：`ref` 解析到中心点并 `scrollIntoView`；坐标动作按视口 CSS px；文本输入用页面内 `DataTransfer`/`ClipboardEvent` 虚拟粘贴（不写系统剪贴板），保留焦点 token 防止被 composer 抢走。
- **Playwright**：内容引擎直接持有 Playwright `Page`，`locator` 使用其原生 actionability/超时；默认 3s、轮询 50ms，与 `browserPlaywrightTimeout` 对齐。`downloadMedia` 走下载事件。
- **element picker**：人类在浏览器 tab 进入“选择元素”后，点击位置由 `document.elementFromPoint` 解析 DOM 身份、可选文本与几何，生成 composer chip；不使用像素矩形冒充元素。
- **环境上下文**：回环 `list` 返回 backend 描述与开放 tab；`collectBrowserAmbientContext` 继续由 Host 调用，原生只提供事实。
- **Agent viewport**：Agent tab 固定 1280×720，`browserViewportSet/Reset` 只改该 tab；人类 zoom 偏好不参与 Agent 执行尺寸。
- **结果与错误**：严格复用 `browserErrorCodeSchema` 的九个错误码；`ok/error/elapsedMs/meta`、`openTabIds/browserId/browserGeneration/lifecycle` 与共享合同一致；取消返回 `cancelled`，不确定副作用标 `sideEffect:"uncertain"`。

## 9. 安全、数据与设置

- **导航策略**：只允许 `http:`/`https:` 顶层导航；`file:`、`chrome:`、`javascript:`、`data:` 顶层导航阻断为 `navigation_blocked`；页面内资源由 Chromium 默认策略加载。外链打开走 `mygo` 的系统浏览器。
- **进程边界**：引擎只接受本窗口 token 的 Go 命令；不对外监听端口，不执行页面传入的原生内容，不把页面 cookie/凭据写入日志。
- **Cookie/session**：单持久 profile，跨 tab 共享，与人类/Agent 归属无关；关闭标签不清理 Cookie。
- **清缓存**：关闭页面后调用 CDP 清 `Network.clearBrowserCache` 与 shader/serviceworker/cachestorage，保留 Cookie/登录态。
- **清全部**：关闭引擎、删除 `browser/profile` 目录后重建；必须在确认框中选择，且不影响 Host、Office 或原版数据。
- **证书**：默认系统校验；设置开启“接受浏览器全部证书”时以启动参数作用于浏览器进程；设置可维护 SPKI 例外列表。scope 明确为内置浏览器，不改全局 TLS。
- **Browser Use 开关**：写入现有插件运行特性；关闭时不注入 executor，Agent 浏览器工具不可用，人类浏览器仍可用。设置正文在 ND28 提供最小面板，完整设置导航随 ND31。
- **Chrome 数据导入**：保留原版的 profile 发现、Cookie 与 localStorage 导入语义；脱离 Electron `session.cookies.set` 后需要自建写入（CDP `Network.setCookies`）与 LevelDB 只读解析。该子项风险最高，排入 C 阶段并单独给出验证记录，未完成前明确显示“导入不可用”，不伪造成功。

## 10. 分阶段交付与延期

| 阶段 | 范围 | 完成标志 |
| --- | --- | --- |
| A | 每窗口引擎、tab 壳、人类 UI（toolbar/地址栏/viewport/zoom/输入/IME）、导航、帧流、dialog/下载/弹窗/文件上传、Agent A 组命令、回环桥、持久 profile | 本地 fixture 与真实公开页面的人类浏览 + Agent 同页操作通过；`pnpm typecheck`、`pnpm lint`、`go test/vet`、`native:office:test` 与新增浏览器测试全绿 |
| B | Playwright 能力全组、元素 picker、录制、residency 淘汰/恢复、32 上限、危险下载确认、设置面板与清缓存/清全部、证书开关 | B01 验收中的选择、Agent 控制、截图/录制、关闭恢复全部可复现 |
| C | Chrome 数据导入、权限策略细化、跨重启 tab 恢复（若引擎可行）、macOS/Linux 验证 | 或明确记录为产品边界并交由 ND47/ND49 评价 |

延期但必须记录：多窗口浏览器（仍随 ND10 多窗口边界）、远端 workspace 浏览器（随 ND45）、手机远控（随 ND45）、系统级代理由 ND47/ND49 计账。

## 11. 验收场景与正式测试

| 场景 | 设置与动作 | 断言 |
| --- | --- | --- |
| 人类导航 | 打开 fixture 页面，点击链接、后退、前进、刷新、改地址 | URL/标题/按钮可用态与页面帧一致；无命中偏移 |
| 响应式与缩放 | normal/responsive 切换，改宽高，50–200% | CSS 视口、显示尺寸、点击坐标三者一致；Agent tab 不受影响 |
| 表单与键盘 | 输入框聚焦、中文 IME 组合、Enter/Tab、右键菜单复制 | 页面收到正确文本与按键；组合态可取消；系统剪贴板不被污染 |
| Agent 同页操作 | 人类打开页面，Agent `listUserTabs→claimTab→snapshot→click/fill/press→screenshot` | claim 后 Agent 使用固定 viewport；结果与 DOM 一致；handoff 后人类可继续操作 |
| 元素引用 | 选择元素、复制文本、加入对话 | chip 保留 DOM 身份/文本/几何；导航后旧 ref 失效提示 |
| 弹窗与 dialog | `window.open`、alert/confirm/prompt、beforeunload | 用户手势开新 tab；dialog 在原生模态等待，不自动 dismiss |
| 下载与上传 | 点击下载链接、选择本地文件上传 | 文件落到下载目录并可 reveal；上传文件实际送达页面 |
| 崩溃与关闭 | 关闭 tab、杀掉引擎、窗口退出 | tab 壳/URL 与代际正确；迟到帧/结果不写新 scope；退出无孤儿 Chromium |
| 隔离 | 两个 workspace 同路径不同 identity、两个 session | tab 与 Agent 命令不串 scope；Cookie 共享但业务归属不串 |
| 安全 | `file:`/`javascript:` 导航、外链、清缓存/清全部 | 阻断码正确；外部链接走系统浏览器；清缓存保留登录、清全部只影响浏览器 profile |

测试分层：

- Node：协议严格性、事件/响应区分、帧合并与背压、导航策略、dialog/download/popup 事件、tab 上限与淘汰、generation 丢弃。
- Go：合同校验、引擎生命周期/崩溃重建、帧序号、输入批处理与坐标换算、scope/claim 授权、回环桥鉴权与超时。
- 集成：真实 Chromium + 本地 HTTP fixture（表单、链接、iframe、dialog、下载、上传），Agent 命令经 Host 回环桥端到端；`ui.NewTester` 覆盖 toolbar/地址栏/焦点/键盘/帧刷新。
- 原版对照：同一 fixture 在原版 Electron 浏览器与原生版各跑一遍，记录 URL/标题/快照元素数/动作结果/截图尺寸差异。

## 12. 计划中的文件

```text
internal/contracts/browser*.go             tab、viewport、frame、命令结果、校验与上限
internal/ports/browser.go                  BrowserEngine / BrowserTab 端口
internal/platform/contentengine/           从 office 抽出的进程 + NDJSON + 事件 + 代际通用层
internal/platform/browser/                 引擎、tab 租约、帧、输入、回环桥
internal/app/browser_controller.go         tab 壳、偏好、claim/handoff、下载与设置
internal/app/browser_agent_bridge.go       Host executor 请求的 scope 校验与转发
internal/ui/workbench/browser_*.go         toolbar、地址栏、帧表面、输入、状态
scripts/native/browser/                    main.mjs、引擎、导航、帧、输入、Agent 方法
scripts/native/host-build/entry-native.ts  原生 Host 入口（注入 browserControlExecutor）
cmd/zcode-native/                         引擎/桥/控制器装配
```

`platform/office` 迁移到 `platform/contentengine` 时保持现有测试通过；若迁移风险过大，允许先让浏览器使用新层、Office 暂不动，但需在验证记录中登记，不能形成两套长期并存的协议实现。

## 13. 已确认的边界

用户于 2026-12-03 确认按以下边界推进：

1. 接受第 2 节的 B01 边界与取舍，包括“权限为策略预授权而非逐站点弹窗”和“跨进程只恢复当前 URL”。
2. 先完成 A 阶段并验证，再继续 B；不在 A 内塞入录制、Chrome 导入等高风险子项。
3. 采用原生 Host 专用入口注入回环 executor，`packages/**` 保持不改。

## 14. A 阶段验证记录（2026-12-03）

已交付：

- Node 内容引擎 `scripts/native/browser/`：持久 Chromium profile、tab 页面租约、导航策略（只允许 http/https/about:blank）、CDP screencast 帧流（最新帧优先、背压丢弃）、人类输入（指针/键/文本/IME 组合/滚轮/缩放）、快照与 ref、点击/填表/按键/滚动/拖拽、截图、dialog 不自动 dismiss、下载落临时目录、popup 只接管受控 opener、`cancel` 与 `shutdown`。
- Go：`contracts/browser*.go`、`ports.BrowserEngine`、通用 `platform/contentengine`（进程 + NDJSON + 事件 + 代际）、`platform/browser` 引擎与 127.0.0.1 鉴权回环桥、`app.BrowserController` 的 tab 壳/人类偏好/claim-handoff/finalize/turnEnded/closeSession/viewport/visibility/下载复制/事件投影，以及 A 组 Agent 命令的 scope 校验与结果外壳。
- Host：`scripts/native/host-build/entry-native.ts` 复用 stdio 握手/生命周期，注入 `browserControlExecutor`；Go 在 Host 启动前生成回环桥地址与 256 位 token，经环境变量传入。
- UI：`browser`/`browser-use` 侧栏标签 reconcile、地址栏/前后刷新、normal/responsive viewport 与 zoom、帧表面与输入坐标换算、dialog 接受/取消、崩溃重试、下载 toast、打开失败提示。

验证（全部实际执行）：

- `pnpm native:browser:test`：11/11；包含真实 Chromium 的导航/快照/点击/填表/视口、帧流/截图/导航策略、dialog 不自动 dismiss。
- `bash scripts/native/go-native.sh build ./...`、`vet ./...`：通过。
- `bash scripts/native/go-native.sh test ./...`：全部通过；新增 contracts 合同、回环桥鉴权、BrowserController 命令/事件/生命周期、headless 面板渲染、真实 Chromium 引擎与“回环桥 → 控制器 → 内容进程”端到端。
- `bash scripts/native/fmt-check.sh`：`gofmt: OK`。
- `pnpm architecture:check --changed`：0 violations。
- `pnpm typecheck`：通过；`pnpm lint`：0 errors / 69 pre-existing warnings。
- 原生 Host bundle 在携带 `ZCODE_NATIVE_BROWSER_BRIDGE` 时完成 hello/ack 并输出 `native stdio mode ready`。

已知边界（A 阶段）：

- Chrome localStorage 导入未实现（Cookie 已通过同身份 Chromium 读取 Chrome Cookie 数据库副本导入）；Chrome 127+ app-bound 加密可能导致 0 条 Cookie，返回 chrome_cookie_protection_unsupported。逐站点权限提示仍按 B01 边界使用策略预授权/拒绝。
- 浏览器面板位于固定 320px 侧栏；响应式 viewport 可用，但桌面站点在 normal 模式下可用宽度有限，随布局/多窗口任务再评估。
- dpr 固定为 1，缩放通过 CSS 视口与显示尺寸实现；帧在 UI 线程解码，后续按性能证据优化。
- Agent → Host → 原生浏览器的完整 Agent 会话链路未做真实模型触发验证；已验证 bridge/controller/engine 端到端与 Host 注入启动。
- 跨重启只保留当前 URL，不恢复前进/后退历史；macOS/Linux、远端和手机未验证。

### B 阶段追加（2026-12-03）

- Playwright 能力全组：domSnapshot、elementInfo、elementScreenshot、evaluate、waitForLoadState、waitForURL、waitForEvent(download)、downloadPath、17 种 locator 操作与 playwrightWaitForTimeout；fileChooserSetFiles 与 downloadMedia 保持 capability_unsupported。
- 元素 picker：toolbar 进入选取模式，点击命中 DOM 元素后生成 web-element 引用（URL/标题/tag/role/name/selector/text）写入草稿；用户消息尾块可剥离并渲染 chip，点击复用同 URL 标签或新开标签，并短暂高亮选择器。
- 32 标签上限：超出时淘汰最老的受保护外标签（关闭页面、保留壳与最后 URL、residency=suspended）；激活或 Agent 命令前按最后 URL 重建页面并推进代际。
- 危险扩展名下载先进入待确认列表，保留后才复制到下载目录，放弃则删除临时文件。
- 新增验证：Go 端到端覆盖 playwright locator/domSnapshot/waitForTimeout；app 测试覆盖 32 淘汰与危险扩展名判定。全部门禁保持 0 violations / 0 errors。

### B 收口（2026-12-03）

- 录制：recordingStart/Status/Cancel 已完成；截图循环驱动隐藏 recorder 页面 canvas，MediaRecorder 生成 WebM，支持 fps/质量/时长/actions(wait) 与取消；recordingStatus 支持 outputPath 复制到 workspace。真实 Chromium 测试验证产物非空。
- 设置面板：Agent 浏览器启停（写 <UserDataRoot>/browser/settings.json，重启后决定是否向 Host 注入 executor）、证书系统校验/接受全部（重启内容进程并挂起标签）、清缓存（保留 Cookie）、清全部（删 profile 并清空标签）、从 Chrome 导入 Cookie。
- 危险扩展名下载确认、32 标签淘汰与按 URL 恢复保持已交付状态。
- 验证：native:browser:test 12/12（含真实 Chromium 录制）；Go build/vet/test 全绿；fmt OK；architecture 0；lint 0 errors/69 warnings。
