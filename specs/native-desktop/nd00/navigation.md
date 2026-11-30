# ND00：导航、菜单、Command Center 与快捷键合同

本文件是 ND00 导航域的当前原版合同（ZCode 4.1.3 / `f78689fd243dc02be37e38d6b34afa2137bdb4ac`，原生分支起点 `38014a7a737005f14773879741a3bec84c8ded2f`）。范围只包含：应用入口、workspace 侧栏、workspace shell、桌面菜单/托盘、Command Center、task find、24 个快捷键注册项和 17 个 quickpick 命令。设置字段、side-pane 内容、协议命令、能力与辅助面分别由 [settings.md](settings.md)、[panes.md](panes.md)、[commands.md](commands.md)、[capabilities.md](capabilities.md)、[auxiliary.md](auxiliary.md) 负责；本文件只描述这些入口如何被导航到、由谁接收以及结果如何回到 UI。

本文是功能/交互合同，不是实现报告。所有条目都是 `source-reviewed`（已读源码与测试断言）或 `planned`（需要原生/运行时证据），没有任何条目因为“文件存在”而标为 `passed`，本轮也没有启动应用、浏览器、真实键盘或原生窗口。

## 机器索引格式

- 每个固定注册键单独一个 ASCII `###` heading，heading 只含稳定 ASCII 身份，例如 `### NAV-SHORTCUT-openCommandCenter`（锚点即 `nav-shortcut-opencommandcenter`）；中文只放在紧随其后的 `- 标签：…` 行，不影响锚点。
- 注册项 heading 下必须有一行固定格式的映射行；`key` 使用源码实际 key，registry 名只允许 `shortcutCommands` 与 `quickPickCommands`。格式为 `- Registry: <registry>; key: <sourceKey>; task: NDXX; scenario: SC-NAV-xx.`（每个条目 section 内是真实值，不使用示例行）。
- 每个注册项 section 内另有 `- Source key: \`openCommandCenter\``，供静态覆盖校验在 section 内定位带反引号的 key。
- 非注册入口也使用 `NAV-*` heading，但不写 `Registry` 行；它们仍包含入口、callback、owner、结果、异常、持久化和 ND 任务映射。
- 场景使用独立 `### SC-NAV-xx <English title>` heading，内部固定包含 `Setup:`、`Action:`、`Assertions:`、`Required evidence:`、`Status:`；`Status` 只允许 `planned` / `source-reviewed`（本轮不产生 `passed`）。

## 状态与证据口径

- **原版实现**：`implemented`（入口与接线存在）、`conditional`（依赖平台/模式/登录/仓库等 gate）、`hidden`（注册或兼容仍在但当前无可见入口）、`unavailable`（当前明确未实现或 fail-closed）。
- **原生实现**：本域全部 `planned`；没有 MyGo 导航测试或原生窗口证据。
- **验证**：源码行号是已读证据；现存测试只有 [loginEntryRetirement.test.ts](../../../packages/ui/test/loginEntryRetirement.test.ts) 覆盖 quickpick 的登录/登出项删除，快捷键、Command Center、task find、侧栏没有任何正式单测。不要从路径存在推导通过。
- 设计核对以 [DESIGN.md](../../../DESIGN.md) 为准：UI 字号只允许 `text-ui-*`（L9-L18、L188-L234），菜单/浮层用 `bg-menu`/`rounded-lg`、选项 `rounded-md`（L327-L334、L417-L446），省略与密度按 4px 节奏（L263-L282）。本域发现的实现与设计差异记录在“已核实差异”一节，不在本文修复。

## 唯一 owner 与事件顺序

```text
用户入口：菜单 / 托盘 / 快捷键 / quickpick / 侧栏按钮 / 顶部浮层 / 设置页 intent
  └─ renderer 视图状态：App 的 isQuickPickOpen、isTaskFindOpen、isSidebarVisible、
     isTerminalOpen、isSidePaneCollapsed；CommandCenter 本地 query/scope/history
       └─ 导航动作：tabStore（activeTabId / expandedWorkspacePaths）、
          zcodeSessionStore（activeTaskId / taskNavHistory / draftFocusVersion）、
          useAppPanels（sidePaneState / 最近关闭）
            └─ 服务公开端口：zcodeTaskService.setTaskUnread/archiveTask/renameTask/...、
               fileService.listWorkspaceFiles*、settingService.update、platform.selectDirectory
                 └─ Host/session 权威事实与持久化（任务索引、setting.json、localStorage）
                      └─ Read-only projection → 侧栏/command center 对账
```

- identity key 统一为 `workspaceIdentity?.trim() || workspacePath`（例如 [CommandCenterDialog.tsx](../../../packages/ui/src/command-center/CommandCenterDialog.tsx) L432、[WorkspaceShellLayout.tsx](../../../packages/ui/src/app-shell/WorkspaceShellLayout.tsx) L368、[useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts) L166）。
- 路径只用于 cwd/文件/Git/展示；任务选择同时传 `workspacePath`、`workspaceIdentity`，远程路由由激活 tab 的 `remoteSessionId` 补齐，不做路径猜测。
- 视图显隐不是业务状态：隐藏侧栏/终端/侧面板不会停止 session；关闭 Command Center 不清历史；关闭设置层不卸载 workspace（[RootWorkspaceContent.tsx](../../../packages/ui/src/root/RootWorkspaceContent.tsx) L104-L160）。

## 共享合同

### S1 快捷键注册、生效表与分发

- 唯一数据源：[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) `SHORTCUT_COMMANDS`（L61-L100）与 `ShortcutCommandId`（L14-L38）。默认绑定以规范串保存：修饰键固定顺序 `CmdOrCtrl/Ctrl/Alt/Shift/AltGr`，键名小写或命名键白名单（`Enter`、方向键、F1–F12 等，L121-L164）。
- `channel`：`window` = renderer 键盘分发（三端一致）；`menu` = 桌面应用菜单 accelerator，renderer 不分发（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L10-L11、L41-L45）。
- `scope`：`global` 缺省；`composer` 只由聊天输入框的 Lexical 插件消费，`useAppKeyboard` 与菜单零感知（L40-L45、L89-L97）。
- 生效表：默认绑定 + `setting.json.shortcutBindings` 整组替换。显式空数组表示“未设置”，不回退默认；覆盖全部非法时回退默认并记录 warn（[bindings.ts](../../../packages/ui/src/shortcuts/bindings.ts) L346-L382）。
- window 分发：[useAppKeyboard.ts](../../../packages/ui/src/hooks/useAppKeyboard.ts) L27-L75 在 `window` capture 阶段按注册表顺序匹配；只跳过 `channel !== "window"`、`scope === "composer"`、`handler` 为 null、生效绑定为空。命中后 `preventDefault()` 并只执行一个 handler。IME 组合、`Process`/`Dead`/keyCode 229、长按 repeat 一律不匹配（[bindings.ts](../../../packages/ui/src/shortcuts/bindings.ts) L39-L52）；纯 `Shift+可打印键` 绑定在可编辑目标内跳过，避免吞掉大写输入（L169-L203）。
- 当前 window 分发**没有** `event.defaultPrevented` 或“对话框/菜单打开”抑制：全局命令在弹层打开时仍可能触发（Input/Menu 既不 preventDefault 也不 stopPropagation）。这是当前行为，原生版不得顺手改成“弹窗内全部禁用”；要按场景逐项对齐。
- composer 分发：[LexicalChatInput.tsx](../../../packages/ui/src/LexicalChatInput.tsx) `KeyboardPlugin` L510-L672。换行优先于发送（[composerShortcuts.ts](../../../packages/ui/src/shortcuts/composerShortcuts.ts) L21-L44）；`composerSend` 被改绑走（不含裸 `Enter`）后裸 Enter 回落为换行（L46-L53）。
- 工具条热键：`openModelMenu`/`cycleSessionMode`/`cycleThoughtLevel` 不经过 `useAppKeyboard`，由 composer 内的 window capture 监听消费（[toolbarShortcuts.ts](../../../packages/ui/src/v4/composer/toolbarShortcuts.ts) L78-L160），并且仅在对应 config option 存在且工具条可用时生效。
- 录制态：设置页录制或按键搜索时 `setShortcutRecordingActive(true)`，window 分发短路；主进程同时摘除可配置菜单 accelerator（[ShortcutSettingsSection.tsx](../../../packages/ui/src/settings/ShortcutSettingsSection.tsx) L183-L210，[desktopApplicationMenu.ts](../../../packages/desktop/src/main/desktopApplicationMenu.ts) L51-L81）。
- 改键持久化：设置页只写 `shortcutBindings`（[ShortcutSettingsSection.tsx](../../../packages/ui/src/settings/ShortcutSettingsSection.tsx) L76-L134）；`settingService.update` 后主进程重建菜单并广播 `SettingsChanged` 给所有窗口（[main/index.ts](../../../packages/desktop/src/main/index.ts) L976-L995）。
- 冲突策略：保留键（编辑/刷新/DevTools/F1-F12/方向键/裸 Enter）只拦 `global` 作用域；macOS `CmdOrCtrl+m` 系统最小化保留；跨作用域同键不算冲突；Web 端 `menu` 通道默认键按保留键处理（[conflicts.ts](../../../packages/ui/src/shortcuts/conflicts.ts) L139-L201）。抢绑只从同作用域其他命令的生效表移除该物理等价键（L208-L275）。
- 展示：label 从生效表首条绑定格式化，空数组显示空串，不回落默认（[useShortcutBindings.ts](../../../packages/ui/src/shortcuts/useShortcutBindings.ts) L20-L30，[label.ts](../../../packages/ui/src/shortcuts/label.ts) L13-L80）。

### S2 桌面菜单 accelerator 合同

- 主进程菜单只消费 `menu` 通道命令；accelerator 由 `resolveMenuAccelerator` 从 `setting.json.shortcutBindings` 解析：未覆盖用硬编码默认；覆盖存在时取首条合法绑定；显式空数组 = 无 accelerator；录制态全部摘除（[desktopApplicationMenu.ts](../../../packages/desktop/src/main/desktopApplicationMenu.ts) L62-L81、L83-L109）。
- `zoomIn` 可见项使用 `Plus`，同时保留不可见 `=` 兜底项（L105-L108、L212-L222）。
- 菜单项点击统一进入 `executeDesktopCommand`（main），只在 main 做窗口/原生动作或向目标窗口发 IPC；`targetWindow` 不存在时安全 no-op（[desktopCommandHandlers.ts](../../../packages/desktop/src/main/desktopCommandHandlers.ts) L508-L530 起）。
- 菜单 channel 命令在 Web 不可配置（设置页行被禁用），因为 Web 只有固定的 `Cmd/Ctrl+N`、`Cmd/Ctrl+O` 兜底监听（[ShortcutSettingsSection.tsx](../../../packages/ui/src/settings/ShortcutSettingsSection.tsx) L251、[useRootPlatformEffects.ts](../../../packages/ui/src/root/useRootPlatformEffects.ts) L508-L543）。

### S3 Command Center / quickpick 合同

- 命令集合是纯工厂 `createQuickPickCommands`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L84-L287），App 只在依赖变化时重建（[App.tsx](../../../packages/ui/src/App.tsx) L995-L1068）。最大集合 17 项；conditional 项见各条。
- 分区顺序固定 `suggested, chat, navigation, panels, configure, app`（L19-L34）。当前工厂没有任何 `chat` 或 `navigation` 分区的命令，Command Center 会过滤空分组（[CommandCenterDialog.tsx](../../../packages/ui/src/command-center/CommandCenterDialog.tsx) L510-L517）。这是当前状态，不恢复历史命令。
- 打开/关闭由 App 的 `isQuickPickOpen` 单点持有；快捷键 `CmdOrCtrl+K` / `CmdOrCtrl+Shift+P` 与侧栏按钮共用 `handleOpenQuickPick`（[App.tsx](../../../packages/ui/src/App.tsx) L659-L661、L953-L972；[WorkspaceSidebar.tsx](../../../packages/ui/src/WorkspaceSidebar.tsx) L1270-L1284）。
- 关闭时重置 query、手动 scope、展开 section、历史展开；打开时按 `workspaceKey` 读取 localStorage 搜索历史（[CommandCenterDialog.tsx](../../../packages/ui/src/command-center/CommandCenterDialog.tsx) L542-L552；[commandCenterSearchHistory.ts](../../../packages/ui/src/command-center/commandCenterSearchHistory.ts) L1-L80，key 前缀 `zcode-command-center-search-history:`，上限 20）。
- 查询前缀：`>` commands、`#` conversations、`@` files；前缀优先于手动 scope tab（L162-L180、L449-L451）。命令匹配标题+keywords；任务/文件匹配大小写不敏感的包含式多词 AND；文件结果上限 80、任务结果上限 80、默认每分区 3 条并可“More”（L60-L63、L99-L116、L182-L193）。
- 执行命令：先 `rememberSearch("commands")`、关闭 dialog，再 `Promise.resolve(command.run())`；失败 `toast(quickPick.commandFailed)` 并记录日志（L621-L641）。选择任务：发 find 高亮请求 → `onSelectTask` → 关闭（L643-L658）；选择文件：`onOpenCodeViewer({type:"file"})` → 关闭（L660-L671）；最近变更：`onOpenCodeViewer`，不切 workspace（L673-L684）。
- 文件索引：`fetchWorkspaceFileEntriesPacked` 通过 `fileService.listWorkspaceFilesLength` / `Range` 分块拉取（[fetchWorkspaceFileEntries.ts](../../../packages/ui/src/workspace-file-search/fetchWorkspaceFileEntries.ts) L1-L30），关闭 dialog 仍由 `open` 短路，workspaceKey 改变时清空已加载列表（L558-L598）。
- 仅 4 个命令显示快捷键 pill：`new-task`、`open-workspace`、`toggle-sidebar`、`toggle-terminal`；其余命令即使有快捷键也不显示（工厂 `shortcuts` 入参）。这是当前展示合同。

### S4 task find 合同

- `CmdOrCtrl+F`（window）→ `App.handleOpenTaskFind`：先 `runVisibleWorkspaceCommand`（若设置页覆盖则先返回 workspace），递增 `focusRequestId` 并打开（[App.tsx](../../../packages/ui/src/App.tsx) L602-L609、[workspaceVisibleCommand.ts](../../../packages/ui/src/lib/workspaceVisibleCommand.ts) L1-L18）。
- 控件：[TaskFindDialog.tsx](../../../packages/ui/src/quickpick/TaskFindDialog.tsx) 无蒙层、不自动关闭；输入自动聚焦，重复 `Cmd+F` 通过 `focusRequestId` 重新聚焦（L85-L113）。范围 `conversation` / `changes`；`changes` 会调用 `onOpenFileChanges`（App 注入 `handleOpenGitIfWritable`），Office 模式隐藏范围切换按钮，但 `changes` 范围仍保留（L107-L113、L307-L313）。
- 键位：`ArrowUp` 上一条、`ArrowDown` 下一条、`Enter` 下一条、`Shift+Enter` 上一条；零命中拒绝导航；命中环绕（[conversationFindSearch.ts](../../../packages/ui/src/quickpick/conversationFindSearch.ts) L1-L59）。
- 导航身份：`navigateTaskFindSelection` 每次递增 `navigationRequestId`，单命中重复导航也重新滚动（[taskFindNavigationState.ts](../../../packages/ui/src/quickpick/taskFindNavigationState.ts) L20-L38）。关闭时清空 query、两个范围的 activeIndex 和 matchCount（[App.tsx](../../../packages/ui/src/App.tsx) L610-L618；[TaskFindDialog.tsx](../../../packages/ui/src/quickpick/TaskFindDialog.tsx) L85-L95）。
- placement=`chat` 时由 workspace chat 区域承载，Esc 监听只处理尚未被浮层消费的事件；placement=`window` 使用非 modal Dialog（TaskFindDialog L115-L133、L340-L388，[WorkspaceShellLayout.tsx](../../../packages/ui/src/app-shell/WorkspaceShellLayout.tsx) L740）。
- 匹配正文与命中数由 V4 会话视图上报（`onConversationFindMatchStateChange`），本域只拥有查询/索引状态，不复制正文（[V4WorkspaceChatArea.tsx](../../../packages/ui/src/v4/V4WorkspaceChatArea.tsx) L277-L313）。

### S5 任务历史导航（back / forward）

- owner：`zcodeSessionStore.taskNavHistory` 条目（task / automations / plugin-store），UI 只调用 push/goBack/goForward（[useWorkspaceTaskNavigation.ts](../../../packages/ui/src/app-shell/useWorkspaceTaskNavigation.ts) L59-L64、L200-L225）。
- 后退/前进遇到不存在的 task 会从历史移除并继续；耗尽时 toast `taskNav.noMoreBack` / `noMoreForward`（L247-L312、L334-L397）。Automations / plugin-store 条目恢复对应主视图并激活 tab（L253-L279、L339-L364）。
- 选择 task：先按 identity 激活 tab，再 `setTaskUnread({unread:false, expectedUnreadAt})`（compare-and-clear），失败回滚 overlay 并标 stale；远程断连时禁止按同路径回退到本地 base services（L66-L198）。
- 远程 workspace 的补开规则：`ensureTaskNavigationWorkspace` 只在本地路径补开 tab；有 identity 但窗口没有 attachment 时 fail-closed（[taskNavigationWorkspace.ts](../../../packages/ui/src/app-shell/taskNavigationWorkspace.ts) L1-L31）。
- 模型供应商重建期间禁止选择 task 与前进/后退，toast `taskList.switchBlockedByModelRestart`；can\* 同样置 false（L77-L90、L227-L245、L314-L332、L399-L407）。
- plugin-store 视图下后退按钮特化为“管理已安装插件”：`handleManageInstalledPlugins` 写 `plugins` intent 并打开设置（[App.tsx](../../../packages/ui/src/App.tsx) L941-L950）。

### S6 侧栏、workspace shell 与桌面菜单的显隐 gate

| Gate                                              | 来源                                                                                                              | 作用                                                                                                    |
| ------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| `isWorkspaceVisible = !isSettingsTabActive`       | [RootWorkspaceContent.tsx](../../../packages/ui/src/root/RootWorkspaceContent.tsx) L167                           | 设置页覆盖时 `runVisibleWorkspaceCommand` 先返回 workspace；底层 workspace 仍挂载但 `inert`/`opacity-0` |
| `workspaceReadOnly`                               | [tabStore.ts](../../../packages/ui/src/store/tabStore.ts) `isWorkspaceReadOnly`；App L195-L200、Sidebar L348-L355 | 禁止 new task、terminal、Git、preview、file tree、task rename/pin/archive/unread 等写入口               |
| `isOfficeMode`                                    | `useIsOfficeMode`（interface mode）                                                                               | 隐藏终端入口、terminal/review quickpick、编辑器/浏览器入口按各域；Git 入口由 `gitTools` 模型裁掉        |
| `isDesktop` / `isMacDesktop` / `isWindowsDesktop` | Root props                                                                                                        | 顶部浮层、窗口按钮、缩放、菜单/托盘、内嵌浏览器可用性                                                   |
| `supportsEmbeddedBrowser = explicit ?? isDesktop` | App L137                                                                                                          | Web 不创建 browser side pane；`open URL` 退回 `window.open`                                             |
| `allowOpenWorkspace`                              | Root/App props，默认 true                                                                                         | 菜单、quickpick、空态菜单、deep link 打开文件夹的统一闸门                                               |
| `allowRemoteWorkspace`                            | Root/App props                                                                                                    | 空态菜单/项目菜单的远端入口                                                                             |
| `isLoggedIn = Boolean(user)` + `handlers.logout`  | App L664、L1030                                                                                                   | quickpick 登出项                                                                                        |
| `canOpenCommunity`                                | `platform.canOpenCommunity(locale)`（异步；失败=false）                                                           | quickpick community 项                                                                                  |
| `supportsTerminal/supportsReview = !isOfficeMode` | App L998-L999                                                                                                     | quickpick 终端/审查项                                                                                   |
| `modelSwitchPending`                              | session store                                                                                                     | 阻断 task 选择、前进/后退                                                                               |
| `platform.onCloseActiveContextRequest` 存在       | [Root.tsx](../../../packages/ui/src/Root.tsx) L626-L642                                                           | 桌面 Cmd/Ctrl+W 请求链路；Web 为 no-op stub                                                             |
| `shortcutRecordingActive`                         | shortcuts 内核                                                                                                    | window 分发短路、菜单 accelerator 摘除                                                                  |
| IME / repeat / editable Shift-printable           | [bindings.ts](../../../packages/ui/src/shortcuts/bindings.ts) L39-L52、L169-L203                                  | 不触发全局命令                                                                                          |
| 菜单 channel                                      | `SHORTCUT_COMMANDS`                                                                                               | renderer 不分发；桌面由 main accelerator 执行，Web 仅 N/O 固定兜底                                      |

## 注册项：shortcutCommands（24）

总表只用于盘点；每个 key 的合同在下方独立 section。`channel/scope` 与默认绑定均取自 `SHORTCUT_COMMANDS`，不另立副本。

| Key                     | Channel | Scope    | 默认绑定                           | Task | Scenario  |
| ----------------------- | ------- | -------- | ---------------------------------- | ---- | --------- |
| `openCommandCenter`     | window  | global   | `CmdOrCtrl+k`, `CmdOrCtrl+Shift+p` | ND09 | SC-NAV-01 |
| `openSettings`          | window  | global   | `CmdOrCtrl+,`                      | ND31 | SC-NAV-12 |
| `findInTask`            | window  | global   | `CmdOrCtrl+f`                      | ND18 | SC-NAV-04 |
| `toggleSidebar`         | window  | global   | `CmdOrCtrl+b`                      | ND10 | SC-NAV-07 |
| `switchTheme`           | window  | global   | `CmdOrCtrl+Shift+l`                | ND31 | SC-NAV-11 |
| `toggleTerminal`        | window  | global   | `CmdOrCtrl+j`                      | ND23 | SC-NAV-09 |
| `toggleSidePane`        | window  | global   | `CmdOrCtrl+Alt+b`                  | ND10 | SC-NAV-08 |
| `previousConversation`  | window  | global   | `CmdOrCtrl+Shift+[`                | ND09 | SC-NAV-05 |
| `nextConversation`      | window  | global   | `CmdOrCtrl+Shift+]`                | ND09 | SC-NAV-05 |
| `navigateBack`          | window  | global   | `CmdOrCtrl+[`                      | ND09 | SC-NAV-06 |
| `navigateForward`       | window  | global   | `CmdOrCtrl+]`                      | ND09 | SC-NAV-06 |
| `openModelMenu`         | window  | global   | `Ctrl+m`                           | ND20 | SC-NAV-17 |
| `cycleSessionMode`      | window  | global   | `Ctrl+Shift+m`                     | ND20 | SC-NAV-17 |
| `cycleThoughtLevel`     | window  | global   | `Ctrl+t`                           | ND20 | SC-NAV-17 |
| `newTask`               | menu    | global   | `CmdOrCtrl+n`                      | ND09 | SC-NAV-14 |
| `openWorkspace`         | menu    | global   | `CmdOrCtrl+o`                      | ND09 | SC-NAV-13 |
| `closeActiveContext`    | menu    | global   | `CmdOrCtrl+w`                      | ND10 | SC-NAV-08 |
| `zoomIn`                | menu    | global   | `CmdOrCtrl+=`                      | ND07 | SC-NAV-15 |
| `zoomOut`               | menu    | global   | `CmdOrCtrl+-`                      | ND07 | SC-NAV-15 |
| `resetZoom`             | menu    | global   | `CmdOrCtrl+0`                      | ND07 | SC-NAV-15 |
| `composerSend`          | window  | composer | `Enter`                            | ND12 | SC-NAV-16 |
| `composerInsertNewline` | window  | composer | `Shift+Enter`                      | ND12 | SC-NAV-16 |
| `toggleInterfaceMode`   | window  | global   | `CmdOrCtrl+Shift+u`                | ND20 | SC-NAV-18 |
| `openOnboarding`        | window  | global   | `CmdOrCtrl+Shift+o`                | ND39 | SC-NAV-18 |

### NAV-SHORTCUT-openCommandCenter `openCommandCenter`

- Registry: shortcutCommands; key: openCommandCenter; task: ND09; scenario: SC-NAV-01.
- 标签：命令中心。
- Source key: `openCommandCenter`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L62-L66）。
- Key: `openCommandCenter`.
- 入口/参数：window keydown capture；无菜单项；侧栏 “Command Center” 按钮只展示同一 label。无 workspace/row 参数，查询与 scope 在 dialog 内输入。
- Callback：`useAppKeyboard` → `App.handleOpenQuickPick` → `setIsQuickPickOpen(open => !open)`（[App.tsx](../../../packages/ui/src/App.tsx) L659-L661、L953-L954）。
- 唯一 owner：App 的 `isQuickPickOpen`；Command Center 自己拥有 query/scope/history 展开态。
- 结果：关闭→打开、打开→关闭；打开时聚焦搜索输入；关闭时清空 query/scope/section 展开。打开不切换 workspace、不创建 session。
- 异常：录制态短路；IME/长按忽略；设置页覆盖时状态仍会切换，但 dialog 位于 `inert`/`opacity-0` 的 workspace 子树内，用户看不到也点不到（当前行为，见“已核实差异”）。
- 持久化：无打开态持久化；搜索历史按 workspaceKey 写 localStorage（S3）。
- cleanup：关闭清空 query/scope/展开；workspaceKey 改变清空已加载文件索引；无事件订阅残留。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-SHORTCUT-openSettings `openSettings`

- Registry: shortcutCommands; key: openSettings; task: ND31; scenario: SC-NAV-12.
- 标签：打开设置。
- Source key: `openSettings`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L67-L68）。
- Key: `openSettings`.
- 入口/参数：window keydown capture；无桌面菜单 “Settings…” 项（mac App 菜单也没有）；侧栏 footer 设置按钮、quickpick、账户菜单的 usage 入口复用 `openSettingsTab`。
- Callback：`useAppKeyboard` → `openSettingsTab`（[App.tsx](../../../packages/ui/src/App.tsx) L956-L957；[tabStore.ts](../../../packages/ui/src/store/tabStore.ts) L492-L504）。
- 唯一 owner：`tabStore` 的 settings tab（固定 `SETTINGS_TAB_ID = "__settings__"`）；设置页分区状态归 settings 域。
- 结果：已有 settings tab 则只激活；否则追加并激活。打开使用上次分区或 pending intent（[settingsNavigation.ts](../../../packages/ui/src/lib/settingsNavigation.ts) L170-L220）。
- 异常：无 workspace 时 Root 可仅渲染设置页；有 workspace 时设置层覆盖且 workspace inert。重复按只激活同一 tab，不叠加。
- 持久化：settings tab 随 tab 恢复机制；最后分区 `zcode-settings-last-section`（L19-L21、L160-L178）。
- cleanup：返回 workspace 不卸载 App；不改 session。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-SHORTCUT-findInTask `findInTask`

- Registry: shortcutCommands; key: findInTask; task: ND18; scenario: SC-NAV-04.
- 标签：任务内查找。
- Source key: `findInTask`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L69）。
- Key: `findInTask`.
- 入口/参数：window keydown capture；查询词与范围在 TaskFindDialog 内，不携带 taskId。
- Callback：`useAppKeyboard` → `handleOpenTaskFind` → `runVisibleWorkspaceCommand(() => setIsTaskFindOpen(true))`（[App.tsx](../../../packages/ui/src/App.tsx) L602-L609）。
- 唯一 owner：App `isTaskFindOpen`、`conversationFindState`、`fileChangeFindState`；命中正文匹配由 V4 会话视图拥有。
- 结果：打开并聚焦；重复快捷键通过 `focusRequestId` 重新聚焦；`changes` 范围确保 Git 面板打开。
- 异常：设置页覆盖时先返回 workspace 再打开；零命中导航无效；Esc 关闭（placement 依赖）；Office 隐藏范围切换但 changes 可用。
- 持久化：无；关闭清空查询/索引/计数。
- cleanup：关闭清理两个范围的 activeIndex/matchCount；无 listener 泄漏（dialog 卸载）。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-SHORTCUT-toggleSidebar `toggleSidebar`

- Registry: shortcutCommands; key: toggleSidebar; task: ND10; scenario: SC-NAV-07.
- 标签：切换侧栏。
- Source key: `toggleSidebar`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L70）。
- Key: `toggleSidebar`.
- 入口/参数：window keydown；桌面顶部浮层按钮（mac 图标按钮、Windows/Linux 应用图标按钮）；quickpick `toggle-sidebar`；侧栏折叠态 rail 当前未挂载。
- Callback：`useAppKeyboard` → `runVisibleWorkspaceCommand(handleToggleSidebar)` → `setIsSidebarVisible(v => !v)`（[App.tsx](../../../packages/ui/src/App.tsx) L958；[useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts) L1240-L1242）。
- 唯一 owner：App/useAppPanels 的局部 `isSidebarVisible`。
- 结果：即时切换宽度/透明度；展开时重新渲染 `aside` 与 resize handle；收起时顶部浮层露出 new task；不创建/关闭任何 tab。
- 异常：设置页覆盖时先返回 workspace；Web 收起后没有可见的展开按钮（顶部浮层在 Web 不渲染 sidebar toggle，侧栏内按钮也未接线），只能再用快捷键展开（当前行为）。
- 持久化：侧栏宽度写 localStorage `zcode:workspace-shell:sidebar-width-px`；显隐本身不持久化。
- cleanup：宽度拖拽结束写存储；卸载时复位 resizing 标记；无 session 影响。
- Classic/Native/Verification：implemented（Web 重开入口 conditional）/ planned / source-reviewed。

### NAV-SHORTCUT-switchTheme `switchTheme`

- Registry: shortcutCommands; key: switchTheme; task: ND31; scenario: SC-NAV-11.
- 标签：切换主题。
- Source key: `switchTheme`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L71）。
- Key: `switchTheme`.
- 入口/参数：window keydown；quickpick `switch-theme`；侧栏 footer 主题子菜单（`system`/`zai-dark`/`zai-light`）；设置页 Appearance。
- Callback：`useAppKeyboard` → `handleSwitchTheme`：`themeTarget = resolveTheme(theme) === "dark" ? "light" : "dark"` → `setTheme`（[App.tsx](../../../packages/ui/src/App.tsx) L687-L690；[useTheme.ts](../../../packages/ui/src/useTheme.ts) L17-L31、L85-L110）。
- 唯一 owner：ZCode store `theme`；DOM class/meta 由 `applyTheme` 应用。
- 结果：在解析后的 light/dark 间切换；写入前规范化为 `zai-light`/`zai-dark`；`system` 下切换会固定成具体 Zai 主题。
- 异常：localStorage 不可用仍更新内存状态（写入失败被安全封装）；跨窗口广播失败只影响同步，不回滚本地。
- 持久化：localStorage `zcode-theme`；跨窗口 `broadcastService` 字段 `theme`，应用广播时 `applyingBroadcast` 防回环（[store/index.ts](../../../packages/ui/src/store/index.ts) L236-L260、L433-L490）。
- cleanup：system 模式监听 matchMedia 的清理由 `useTheme`/store 生命周期负责。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-SHORTCUT-toggleTerminal `toggleTerminal`

- Registry: shortcutCommands; key: toggleTerminal; task: ND23; scenario: SC-NAV-09.
- 标签：切换底部终端。
- Source key: `toggleTerminal`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L72）。
- Key: `toggleTerminal`.
- 入口/参数：window keydown；header 终端按钮（Office 模式不渲染）；quickpick `toggle-terminal`。
- Callback：`useAppKeyboard` → `runVisibleWorkspaceCommand(handleToggleTerminalIfWritable)` → `handleToggleTerminal` → `setIsTerminalOpen`（[App.tsx](../../../packages/ui/src/App.tsx) L556-L560、L960；[useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts) L1228-L1238）。
- 唯一 owner：App/useAppPanels 的局部 `isTerminalOpen`；终端 session/PTY 归 ND23 终端服务与 registry。
- 结果：打开/收起底部面板；关闭面板不等于终止进程（保活规则见 [panes.md](panes.md) 与 ND23）；Office 模式忽略打开请求。
- 异常：workspace 只读时不执行（按钮 disabled + handler gate）；设置页覆盖时先返回 workspace。
- 持久化：无（当前不记忆开关）；终端 tab/session 由终端域管理。
- cleanup：面板卸载/workspace tab 关闭时由 `sidePaneTerminalSessionRegistry`/Terminal 域回收；本入口只改可见性。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-SHORTCUT-toggleSidePane `toggleSidePane`

- Registry: shortcutCommands; key: toggleSidePane; task: ND10; scenario: SC-NAV-08.
- 标签：切换右侧面板。
- Source key: `toggleSidePane`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L73）。
- Key: `toggleSidePane`.
- 入口/参数：window keydown；header 侧面板按钮（侧面板已展开时该按钮不渲染）；无 quickpick 项。
- Callback：`useAppKeyboard` → `runVisibleWorkspaceCommand(handleToggleSidePane)` → `handleToggleSidePaneCollapse` → `setIsSidePaneCollapsed` + owner 偏好（[App.tsx](../../../packages/ui/src/App.tsx) L532-L537、L963；[useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts) L1244-L1274）。
- 唯一 owner：useAppPanels `isSidePaneCollapsed`，偏好按 owner（taskId/`__draft__`）记入模块级 LRU memory。
- 结果：只切换容器显隐，不创建/激活 tab；空内容由 side pane 的 Open tab 空态承接（[App.tsx](../../../packages/ui/src/App.tsx) L532-L537）。
- 异常：设置页覆盖时先返回；窗口变窄自动收起（S6/SC-NAV-07）；关闭最后一个 tab 时 `syncSidePaneCollapsedWithTabs` 也会收起。
- 持久化：仅当前 renderer 生命周期内的 `taskSidePaneMemory`（上限 50 个 key）；不跨重启持久化。
- cleanup：切换 workspace 前保存旧 key 状态，切回恢复；tab 内容清理归 side-pane 域。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-SHORTCUT-previousConversation `previousConversation`

- Registry: shortcutCommands; key: previousConversation; task: ND09; scenario: SC-NAV-05.
- 标签：上一个任务。
- Source key: `previousConversation`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L74）。
- Key: `previousConversation`.
- 入口/参数：window keydown；无按钮（与 `navigateBack` 的历史后退不同）。
- Callback：`useAppKeyboard` → `handleSelectPreviousConversation` → `handleSelectAdjacentConversation("previous")`（[App.tsx](../../../packages/ui/src/App.tsx) L897-L940）。
- 唯一 owner：当前 workspace 的可见任务顺序（task query cache 的 workspace 查询 + `getVisibleTaskMetas` 兜底）；选择落点归 `handleSelectTask`。
- 结果：按顺序取上一个；当前 task 不在列表时 previous 取最后一条；无目标不动作。
- 异常：设置页覆盖先返回 workspace；模型重建期间选择被阻断并 toast；远端 identity 由 `handleSelectTask` 按激活 tab 解析；无循环。
- 持久化：不新增；选择会清 unread（service compare-and-clear）并写 activeTaskId。
- cleanup：无订阅；query cache 只读快照。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-SHORTCUT-nextConversation `nextConversation`

- Registry: shortcutCommands; key: nextConversation; task: ND09; scenario: SC-NAV-05.
- 标签：下一个任务。
- Source key: `nextConversation`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L75）。
- Key: `nextConversation`.
- 入口/参数：window keydown；无按钮。
- Callback：`handleSelectNextConversation` → `handleSelectAdjacentConversation("next")`（[App.tsx](../../../packages/ui/src/App.tsx) L938-L940）。
- 唯一 owner：同 `previousConversation`（[quickPickConversationNavigation.ts](../../../packages/ui/src/lib/quickPickConversationNavigation.ts) L14-L37）。
- 结果：按顺序取下一个；当前 task 不在列表时 next 为 null（不动作）。
- 异常：同 `previousConversation`；无循环。
- 持久化/cleanup：同 `previousConversation`。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-SHORTCUT-navigateBack `navigateBack`

- Registry: shortcutCommands; key: navigateBack; task: ND09; scenario: SC-NAV-06.
- 标签：后退。
- Source key: `navigateBack`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L76；注释 L56-L60 明确它是历史前进/后退）。
- Key: `navigateBack`.
- 入口/参数：window keydown；顶部浮层左箭头（disabled 由 `canTaskNavBack`）；plugin-store 视图特化为“管理已安装插件”。
- Callback：App 只在 `canPrimaryNavigationBack` 时注册 handler，否则传 `null`；handler = `handlePrimaryNavigationBack`（plugin-store 时 `handleManageInstalledPlugins`，否则 `handleTaskNavBack`）→ `runVisibleWorkspaceCommand`（[App.tsx](../../../packages/ui/src/App.tsx) L948-L950、L966-L968）。
- 唯一 owner：`zcodeSessionStore.taskNavHistory`；视图落点由 App 的 `workspaceMainView` 与 `zodeSessionStore.activeTaskId` 协调。
- 结果：恢复上一条历史（task / automations / plugin-store），删除已不存在的 task 后继续。
- 异常：无历史时 toast `taskNav.noMoreBack`；模型重建期间阻断并 toast；handler 为 null 时不 `preventDefault`，让浏览器/平台默认行为通过（Web 上即浏览器后退）。
- 持久化：taskNavHistory 随 session store（非跨重启的权威业务状态）。
- cleanup：已删除 task 从历史移除；无事件订阅。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-SHORTCUT-navigateForward `navigateForward`

- Registry: shortcutCommands; key: navigateForward; task: ND09; scenario: SC-NAV-06.
- 标签：前进。
- Source key: `navigateForward`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L77）。
- Key: `navigateForward`.
- 入口/参数：window keydown；顶部浮层右箭头（disabled 由 `canTaskNavForward`）。
- Callback：仅 `canTaskNavForward` 时注册 `handleTaskNavForward`（App L969-L971）。
- 唯一 owner：`zcodeSessionStore.taskNavHistory`。
- 结果：恢复下一条历史；跳过已删除 task；Automations/plugin-store 条目恢复对应视图。
- 异常：无历史 toast `taskNav.noMoreForward`；模型重建阻断；handler null 时放行默认。
- 持久化/cleanup：同 `navigateBack`。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-SHORTCUT-openModelMenu `openModelMenu`

- Registry: shortcutCommands; key: openModelMenu; task: ND20; scenario: SC-NAV-17.
- 标签：打开模型菜单。
- Source key: `openModelMenu`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L78-L80）。
- Key: `openModelMenu`.
- 入口/参数：window capture 监听在 composer 工具条内；显式 `Ctrl` 修饰（mac 也是 Ctrl）。
- Callback：`resolveToolbarShortcutAction` → `onOpenModelMenu` → V4 工具条打开模型菜单（[toolbarShortcuts.ts](../../../packages/ui/src/v4/composer/toolbarShortcuts.ts) L78-L160；[V4ComposerToolbar.tsx](../../../packages/ui/src/v4/composer/V4ComposerToolbar.tsx) L986-L995）。
- 唯一 owner：composer 的模型选择意图（draft/model selection）；运行中配置不由此改写。
- 结果：打开模型菜单；不直接切换模型。
- 异常：无 model option、`disabled`、`recoveryPending`、`modelMenuVisible=false`、`defaultPrevented`、repeat、IME 时 no-op；`useAppKeyboard` 不处理该 id（composer 独立监听）；无焦点在输入框也仍由工具条监听按 window capture 判定（作用域由工具条挂载决定）。
- 持久化：打开动作不写设置；选择模型走 composer/服务。
- cleanup：监听随工具条卸载；无全局 listener 残留。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-SHORTCUT-cycleSessionMode `cycleSessionMode`

- Registry: shortcutCommands; key: cycleSessionMode; task: ND20; scenario: SC-NAV-17.
- 标签：切换会话模式。
- Source key: `cycleSessionMode`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L81）。
- Key: `cycleSessionMode`.
- 入口/参数：composer 模式控件内的 window capture 监听（`modelMenuDisabled: true`，只消费模式）。
- Callback：`useToolbarShortcutBindings` → `cycle` → `getNextConfigSelectValue(modeOption)` → `onSwitchMode`（[V4ComposerModeControls.tsx](../../../packages/ui/src/v4/composer/V4ComposerModeControls.tsx) L88-L101；[toolbarShortcuts.ts](../../../packages/ui/src/v4/composer/toolbarShortcuts.ts) L40-L55）。
- 唯一 owner：composer 的 draft mode 选择；Plan 是独立勾选项，不参与循环。
- 结果：按 `getZCodeAgentAvailableModes()`（排除 plan）顺序循环下一权限模式。
- 异常：无选中模式、`disabled`、事件已被消费、repeat/IME → no-op；`plan` 不在循环集合。
- 持久化：只改 draft 意图，不向 runtime 发切换命令（源码注释 L40）；提交时随消息生效。
- cleanup：监听随控件卸载。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-SHORTCUT-cycleThoughtLevel `cycleThoughtLevel`

- Registry: shortcutCommands; key: cycleThoughtLevel; task: ND20; scenario: SC-NAV-17.
- 标签：切换思考深度。
- Source key: `cycleThoughtLevel`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L82）。
- Key: `cycleThoughtLevel`.
- 入口/参数：composer 工具条 window capture（`thoughtOption` 必须存在）。
- Callback：`useToolbarShortcutBindings` → `onCycleThoughtLevel`（[V4ComposerToolbar.tsx](../../../packages/ui/src/v4/composer/V4ComposerToolbar.tsx) L986-L995）。
- 唯一 owner：composer 的 thought level draft 选择。
- 结果：循环下一思考深度并更新草稿配置。
- 异常：无 thought option、工具条 disabled/recoveryPending、事件已消费、repeat/IME → no-op。
- 持久化：draft 意图；提交时捕获（ND15/ND20）。
- cleanup：监听随工具条卸载。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-SHORTCUT-newTask `newTask`

- Registry: shortcutCommands; key: newTask; task: ND09; scenario: SC-NAV-14.
- 标签：新建任务。
- Source key: `newTask`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L83）。
- Key: `newTask`.
- 入口/参数：`menu` channel；桌面 File 菜单 accelerator（默认覆盖可改）与 Windows 托盘 “New task”；侧栏 `task-new-button`、workspace 行 “新对话” 按钮、顶部浮层按钮（侧栏收起或文件树打开时）、quickpick `new-task`。参数在侧栏/quickpick 入口可带 `createSource`/`groupedDraftPlacement`。
- Callback：main `DesktopCommandIds.NewTask` → `PlatformChannels.NewTask` → preload `onNewTask` → Root `startNewTaskFromActiveWorkspace("onNewTask")`（[desktopCommandHandlers.ts](../../../packages/desktop/src/main/desktopCommandHandlers.ts) L511-L514；[useRootPlatformEffects.ts](../../../packages/ui/src/root/useRootPlatformEffects.ts) L153-L155；[useRootWorkspaceActions.ts](../../../packages/ui/src/root/useRootWorkspaceActions.ts) L161-L287）。侧栏/quickpick 走 `onCreateTask` → `handleCreateTaskInChat` → `onCreateTask`（App L548-L555、L1015）。
- 唯一 owner：draft 归 `zcodeSessionStore.startDraft`；App 的 `draftFocusVersion` 触发侧面板收起（App L293-L336）。
- 结果：切到目标 workspace 草稿；桌面 continuous 下先 `deactivateActiveGroup` 并 `resetToPrimaryPane`；可选 initialPrompt/mention 写入 draft 后再发插入请求；新建入口会收起右侧面板。
- 异常：workspace 只读 → 静默不执行（按钮 disabled + 动作边界再次校验）；无活动 workspace → 错误 message `workspace.noActiveForNewTask`；`expectedWorkspaceKey` 不匹配 → 忽略；模型重建只阻断任务选择，不阻断新建草稿。
- 持久化：草稿归 composer draft store（ND11）；菜单 accelerator 覆盖在 setting.json。
- cleanup：替换 group/pane 布局是显式动作；不停止其他 session。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-SHORTCUT-openWorkspace `openWorkspace`

- Registry: shortcutCommands; key: openWorkspace; task: ND09; scenario: SC-NAV-13.
- 标签：打开工作区。
- Source key: `openWorkspace`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L84）。
- Key: `openWorkspace`.
- 入口/参数：`menu` channel；File 菜单 + Windows 托盘；quickpick `open-workspace`（`allowOpenWorkspace` 为 false 时 disabled）；空态 workspace 菜单 “Open folder”；deep link `onOpenWorkspacePath`（desktop）。
- Callback：main → `PlatformChannels.OpenWorkspace` → preload `onOpenWorkspace` → Root `openWorkspace` = `handleOpenWorkspace`（[useRootPlatformEffects.ts](../../../packages/ui/src/root/useRootPlatformEffects.ts) L156-L159；[useRootWorkspaceActions.ts](../../../packages/ui/src/root/useRootWorkspaceActions.ts) L439-L486）。
- 唯一 owner：`tabStore.addTab/activateTabByPath` + root 的目录选择流程。
- 结果：打开系统目录选择（或目录浏览器，取决于 `preferDirectoryBrowser`），选中后建/激活 workspace tab；不支持系统选择时兜底 `ensureConversationWorkspace`。
- 异常：`allowOpenWorkspace=false` → 记录日志并忽略；取消选择 → 无副作用；重复打开同路径 → 激活已有 tab 并置展开；远端通道由 `handleOpenRemoteConnection` 另管（ND44）。
- 持久化：tab 列表与 `zcode-workspace-expansion` 展开偏好；不自动切会话。
- cleanup：不关闭已有 tab；取消无 listener 残留。
- Classic/Native/Verification：conditional（root 能力）/ planned / source-reviewed。

### NAV-SHORTCUT-closeActiveContext `closeActiveContext`

- Registry: shortcutCommands; key: closeActiveContext; task: ND10; scenario: SC-NAV-08.
- 标签：关闭当前上下文。
- Source key: `closeActiveContext`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L85）。
- Key: `closeActiveContext`.
- 入口/参数：`menu` channel；File 菜单 “Close Window” 项改接为业务命令（注释 L173-L178）。
- Callback：main → `PlatformChannels.CloseActiveContextRequest` → preload `onCloseActiveContextRequest` → Root 派发可取消的 `zcode:close-active-context-request` → App 监听并 `preventDefault` + 关闭 active side-pane tab；未被取消则 main 执行 `CloseWindow`（[desktopCommandHandlers.ts](../../../packages/desktop/src/main/desktopCommandHandlers.ts) L514-L516；[Root.tsx](../../../packages/ui/src/Root.tsx) L626-L642；[App.tsx](../../../packages/ui/src/App.tsx) L506-L531）。
- 唯一 owner：App 的 side-pane 关闭事务（`handleCloseSidePaneTab`）；窗口关闭归 main。
- 结果：可见 workspace + 面板未收起 + 有 active tab → 关闭该 tab；否则关闭窗口。
- 异常：设置页覆盖时 `isWorkspaceVisible=false`，因此直接落到关闭窗口；Web 无 `onCloseActiveContextRequest`（stub）→ 快捷键不生效；录制态菜单 accelerator 被摘除；Office 下 selection-side-chat/terminal 等 close 规则仍由 side-pane 域处理。
- 持久化：最近关闭 tab 仅内存（上限 8，[useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts) L100-L125、L1506-L1558）；terminal tab 显式关闭会释放 PTY。
- cleanup：关闭 browser tab 需 main authority；失败保持原状；selection side chat runtime 同步关闭。
- Classic/Native/Verification：implemented（平台依赖）/ planned / source-reviewed。

### NAV-SHORTCUT-zoomIn `zoomIn`

- Registry: shortcutCommands; key: zoomIn; task: ND07; scenario: SC-NAV-15.
- 标签：放大。
- Source key: `zoomIn`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L86）。
- Key: `zoomIn`.
- 入口/参数：`menu` channel；View 菜单（可见 `Plus` + 隐藏 `=` 双项）；侧栏账户菜单缩放子菜单（desktop only）调用同一 desktop command。
- Callback：main `executeDesktopCommand(ZoomIn)` → `updateDesktopZoomLevel("in")` → `persistDesktopZoomLevel({desktopZoomLevel})` → `onDesktopZoomChanged`（[desktopCommandHandlers.ts](../../../packages/desktop/src/main/desktopCommandHandlers.ts) L529-L545；[desktopZoom.ts](../../../packages/desktop/src/main/desktopZoom.ts) L1-L18）。
- 唯一 owner：main 的 zoom level + `setting.json.desktopZoomLevel`；renderer 只读广播值。
- 结果：窗口 zoom factor 提升一档（1.1^level，level -3..5），菜单 enabled 随当前 level。
- 异常：达到 max 时菜单项 disabled，handler clamp；无目标窗口 no-op；录制态菜单 accelerator 摘除；Web 无菜单/无 zoom 分发（menu channel 不进入 `useAppKeyboard`）。
- 持久化：`desktopZoomLevel` 经 settingService 更新；窗口 focus 时按当前 factor 重建菜单（[main/index.ts](../../../packages/desktop/src/main/index.ts) L1489-L1520、L770-L782）。
- cleanup：无。
- Classic/Native/Verification：implemented（桌面）/ planned / source-reviewed。

### NAV-SHORTCUT-zoomOut `zoomOut`

- Registry: shortcutCommands; key: zoomOut; task: ND07; scenario: SC-NAV-15.
- 标签：缩小。
- Source key: `zoomOut`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L87）。
- Key: `zoomOut`.
- 入口/Callback/owner：同 `zoomIn`，方向相反（[desktopApplicationMenu.ts](../../../packages/desktop/src/main/desktopApplicationMenu.ts) L223-L228）。
- 结果：level 递减；低于 min 时 disabled/clamp。
- 异常/持久化/cleanup：同 `zoomIn`。
- Classic/Native/Verification：implemented（桌面）/ planned / source-reviewed。

### NAV-SHORTCUT-resetZoom `resetZoom`

- Registry: shortcutCommands; key: resetZoom; task: ND07; scenario: SC-NAV-15.
- 标签：重置缩放。
- Source key: `resetZoom`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L88）。
- Key: `resetZoom`.
- 入口：View 菜单 “Actual Size”；侧栏缩放子菜单。
- Callback：main `ResetZoom` → 重置 level 0 并持久化（[desktopApplicationMenu.ts](../../../packages/desktop/src/main/desktopApplicationMenu.ts) L229-L234）。
- 唯一 owner：同 `zoomIn`。
- 结果：level=0；仅当当前非 0 时菜单 enabled。
- 异常/持久化/cleanup：同 `zoomIn`。
- Classic/Native/Verification：implemented（桌面）/ planned / source-reviewed。

### NAV-SHORTCUT-composerSend `composerSend`

- Registry: shortcutCommands; key: composerSend; task: ND12; scenario: SC-NAV-16.
- 标签：发送消息。
- Source key: `composerSend`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L89-L91）。
- Key: `composerSend`.
- 入口/参数：composer 作用域；由输入框 Lexical `KEY_ENTER_COMMAND` 插件消费，`useAppKeyboard`/菜单/Web 兜底零感知。键位可改成非 Enter。
- Callback：`resolveComposerKeyAction`（先查 newline）→ `onSubmit(text)`；主链再执行空输入/`submitDisabled`/`enterSubmits`/反向投递门禁（[LexicalChatInput.tsx](../../../packages/ui/src/LexicalChatInput.tsx) L510-L672；[composerShortcuts.ts](../../../packages/ui/src/shortcuts/composerShortcuts.ts) L1-L53）。
- 唯一 owner：composer 的提交意图；accepted 输入与队列归 CLI（ND15）。
- 结果：满足门禁时 `preventDefault`，按业务返回值决定是否清空编辑器；业务拒绝时保留草稿。
- 异常：`event.isComposing` 直接放行（IME 选词）；`disabled` 时 preventDefault 但不提交；`submitDisabled` 或 `!enterSubmits` 时 Enter 退回换行；`composerSend` 改绑后裸 Enter 回落换行；带修饰 Enter 在反向投递开启时让位 `onModifiedSubmit`。
- 持久化：草稿归 composer draft store；发送成功后的命令对账归 ND15。
- cleanup：编辑器 reset 只在业务确认后；无全局 listener。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-SHORTCUT-composerInsertNewline `composerInsertNewline`

- Registry: shortcutCommands; key: composerInsertNewline; task: ND12; scenario: SC-NAV-16.
- 标签：输入框换行。
- Source key: `composerInsertNewline`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L92-L97）。
- Key: `composerInsertNewline`.
- 入口/参数：composer 作用域；默认 `Shift+Enter`，可改绑任意合法键。
- Callback：`resolveComposerKeyAction` 命中 `newline` → 返回 `false` 放行 Lexical 默认换行（[LexicalChatInput.tsx](../../../packages/ui/src/LexicalChatInput.tsx) L556-L560）。
- 唯一 owner：Lexical 编辑器自身。
- 结果：插入换行，不提交。
- 异常：换行判断优先于发送；IME 组合中不拦截；`disabled` 时仍 preventDefault（无法编辑）。
- 持久化/cleanup：无。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-SHORTCUT-toggleInterfaceMode `toggleInterfaceMode`

- Registry: shortcutCommands; key: toggleInterfaceMode; task: ND20; scenario: SC-NAV-18.
- 标签：切换编程/办公模式。
- Source key: `toggleInterfaceMode`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L98）。
- Key: `toggleInterfaceMode`.
- 入口/参数：全局 window capture，但**唯一消费方是 `OccupationOnboarding`** 的 keydown 监听（Root 始终挂载该引导组件，即使弹层不可见）（[OccupationOnboarding.tsx](../../../packages/ui/src/onboarding/OccupationOnboarding.tsx) L97-L160）。
- Callback：匹配生效表 → `preventDefault` + `stopImmediatePropagation` → `setInterfaceMode(next)`，并同步引导内部 mode/memory；保存中不执行。
- 唯一 owner：ZCode store `interfaceMode`（localStorage + 广播）；引导内部 mode 是同一次动作的镜像。
- 结果：coding ↔ office 切换；界面按模式隐藏终端/编辑器/Git 等入口（各域 gate）。
- 异常：设置页快捷键列表**不显示**该命令（[ShortcutSettingsSection.tsx](../../../packages/ui/src/settings/ShortcutSettingsSection.tsx) L61-L63），但冲突检测仍保留；无 onboarding 组件挂载时不会生效（当前 Root 始终挂载）；保存中忽略。
- 持久化：localStorage `interfaceMode`（[store/index.ts](../../../packages/ui/src/store/index.ts) L245-L256）；跨窗口广播；引导迁移记录走平台服务（ND39）。
- cleanup：listener 随组件卸载；stopImmediatePropagation 阻止 App 同键分发。
- Classic/Native/Verification：implemented（隐藏于设置列表）/ planned / source-reviewed。

### NAV-SHORTCUT-openOnboarding `openOnboarding`

- Registry: shortcutCommands; key: openOnboarding; task: ND39; scenario: SC-NAV-18.
- 标签：显示/隐藏新用户引导。
- Source key: `openOnboarding`（[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L99）。
- Key: `openOnboarding`.
- 入口/参数：同 `toggleInterfaceMode`，仅 `OccupationOnboarding` 消费。
- Callback：匹配 → `preventDefault` + `stopImmediatePropagation`；可见时 `closeOnboarding()`，不可见时 `setRequested(true)`（[OccupationOnboarding.tsx](../../../packages/ui/src/onboarding/OccupationOnboarding.tsx) L126-L158）。
- 唯一 owner：OccupationOnboarding 的可见性/`requested`；完成为直接的 `dismissed` 与 onboarding record（ND39）。
- 结果：手动打开或关闭引导。源码注释声称“关闭调试引导不保存偏好”，但快捷键路径与关闭按钮共用 `closeOnboarding`，其内部在 `onboardingRecord` 存在时会写 `dismissOnboarding`（[OccupationOnboarding.tsx](../../../packages/ui/src/onboarding/OccupationOnboarding.tsx) L101-L115、L140-L158）；本轮按“可能持久化 dismissed”记录，实际行为需运行时断言。
- 异常：保存中忽略；设置页列表不显示但保留注册；Esc 另行关闭。
- 持久化：onboarding record（平台 deviceId）、SharedSettings memory 偏好由 ND39/ND37 负责。
- cleanup：listener 卸载；无 session 影响。
- Classic/Native/Verification：implemented（隐藏于设置列表）/ planned / source-reviewed。

## 注册项：quickPickCommands（17）

工厂最大集合 17 项；实际可见性是“成员是否被 push + 末尾 filter”的交集。共享行为（关闭后执行、失败 toast、搜索历史、section 顺序）见 S3，各条只写差异。命令条目均为 `implemented`，条件由本 section 的 gate 列说明。

| id                   | Section   | Task | Scenario  | Gate                                      |
| -------------------- | --------- | ---- | --------- | ----------------------------------------- |
| `new-task`           | suggested | ND09 | SC-NAV-14 | 始终注册；只读时 handler 内拒绝           |
| `open-workspace`     | suggested | ND09 | SC-NAV-13 | `allowOpenWorkspace`（false 时 disabled） |
| `suggested-settings` | suggested | ND31 | SC-NAV-12 | 始终                                      |
| `toggle-sidebar`     | panels    | ND10 | SC-NAV-07 | 始终；图标随可见性                        |
| `toggle-terminal`    | panels    | ND23 | SC-NAV-09 | `supportsTerminal = !isOfficeMode`        |
| `toggle-preview`     | panels    | ND28 | SC-NAV-10 | `supportsEmbeddedBrowser`                 |
| `add-terminal-tab`   | panels    | ND23 | SC-NAV-09 | `supportsTerminal = !isOfficeMode`        |
| `add-browser-tab`    | panels    | ND28 | SC-NAV-10 | `supportsEmbeddedBrowser`                 |
| `add-review-tab`     | panels    | ND22 | SC-NAV-22 | `supportsReview = !isOfficeMode`          |
| `settings`           | configure | ND31 | SC-NAV-12 | 始终                                      |
| `switch-theme`       | configure | ND31 | SC-NAV-11 | 始终；label/icon 随当前解析主题           |
| `skills-settings`    | configure | ND35 | SC-NAV-12 | 始终                                      |
| `mcp-settings`       | configure | ND35 | SC-NAV-12 | 始终                                      |
| `feedback`           | app       | ND42 | SC-NAV-23 | 始终                                      |
| `community`          | app       | ND42 | SC-NAV-23 | `canOpenCommunity`                        |
| `product-docs`       | app       | ND42 | SC-NAV-23 | 始终                                      |
| `logout`             | app       | ND42 | SC-NAV-23 | `isLoggedIn && handlers.logout`           |

### NAV-QUICKPICK-new-task

- Registry: quickPickCommands; key: new-task; task: ND09; scenario: SC-NAV-14.
- 标签：新建任务。
- Source key: `new-task`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L97-L105）。
- Key: `new-task`.
- 入口/参数：Command Center `suggested` 分区；快捷键 label 来自 `shortcuts.newTask`（生效表）。无 row 参数。
- Callback：`runCommand` → App `handlers.createTask` → `runVisibleWorkspaceCommand(() => handleCreateTaskIfWritable())` → `onCreateTask`（[App.tsx](../../../packages/ui/src/App.tsx) L1015）。
- Owner/结果：draft owner（ND11）；结果同 `NAV-SHORTCUT-newTask`，从当前可见 workspace 进入草稿，收起右侧面板。
- 异常：只读 workspace 时 handler 静默返回；`allowOpenWorkspace` 不影响本项。
- 持久化/cleanup：无新增；命令先关闭 dialog 再执行。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-QUICKPICK-open-workspace

- Registry: quickPickCommands; key: open-workspace; task: ND09; scenario: SC-NAV-13.
- 标签：打开工作区。
- Source key: `open-workspace`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L106-L115）。
- Key: `open-workspace`.
- 入口/参数：`suggested`；`disabled: !allowOpenWorkspace`，cmdk 阻止选择。
- Callback：`runVisibleWorkspaceCommand(onOpenWorkspace)`（App L1016）→ Root `handleOpenWorkspace`。
- Owner/结果：同 `NAV-SHORTCUT-openWorkspace`。
- 异常：disabled 时不执行也不弹错；允许但选择取消 → 无副作用。
- 持久化/cleanup：同 S3/root。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-QUICKPICK-suggested-settings

- Registry: quickPickCommands; key: suggested-settings; task: ND31; scenario: SC-NAV-12.
- 标签：建议区设置。
- Source key: `suggested-settings`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L116-L123）。
- Key: `suggested-settings`.
- 入口/参数：`suggested` 分区，无快捷键 pill。
- Callback：`handlers.openSettings` = `openSettingsTab`（App L1017）。
- Owner/结果：激活/创建设置 tab；不写 section intent，进入上次分区。
- 异常：与 `settings` 项功能重复但 id/分区不同；同时存在是当前注册事实，不合并、不删除。
- 持久化/cleanup：同 `NAV-SHORTCUT-openSettings`。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-QUICKPICK-toggle-sidebar

- Registry: quickPickCommands; key: toggle-sidebar; task: ND10; scenario: SC-NAV-07.
- 标签：切换侧栏。
- Source key: `toggle-sidebar`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L124-L132）。
- Key: `toggle-sidebar`.
- 入口/参数：`panels`；icon 随 `isSidebarVisible`（`sidebarClose`/`sidebarOpen`）；shortcut pill = 生效表 `toggleSidebar`。
- Callback：`runVisibleWorkspaceCommand(handleToggleSidebar)`（App L1031）。
- Owner/结果/异常/持久化：同 `NAV-SHORTCUT-toggleSidebar`。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-QUICKPICK-toggle-terminal

- Registry: quickPickCommands; key: toggle-terminal; task: ND23; scenario: SC-NAV-09.
- 标签：切换终端。
- Source key: `toggle-terminal`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L133-L141）。
- Key: `toggle-terminal`.
- 入口/参数：`panels`；shortcut pill = 生效表 `toggleTerminal`；`supportsTerminal=false` 时从集合过滤。
- Callback：`runVisibleWorkspaceCommand(handleToggleTerminalIfWritable)`（App L1032）。
- Owner/结果/异常：同 `NAV-SHORTCUT-toggleTerminal`；Office 模式下条目不存在（不是 disabled）。
- 持久化/cleanup：同 `NAV-SHORTCUT-toggleTerminal`。
- Classic/Native/Verification：implemented（Office conditional）/ planned / source-reviewed。

### NAV-QUICKPICK-toggle-preview

- Registry: quickPickCommands; key: toggle-preview; task: ND28; scenario: SC-NAV-10.
- 标签：切换浏览器预览。
- Source key: `toggle-preview`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L142-L164）。
- Key: `toggle-preview`.
- 入口/参数：`panels`；仅 `supportsEmbeddedBrowser` 时 push；keywords 含 preview/browser/show/hide 中英文。
- Callback：`runVisibleWorkspaceCommand(handleToggleBrowser)`（App L1033）。
- Owner/结果：useAppPanels `handleToggleBrowser`，toggle 当前 owner 的 browser side pane；关闭 active browser 时同步收起面板，否则展开。
- 异常：`supportsEmbeddedBrowser=false` → 条目不存在；伪造调用时 handler 记录日志并 no-op（不 `window.open`）。
- 持久化/cleanup：side-pane memory（内存）；browser residency 由 browser 域处理；关闭需 main authority。
- Classic/Native/Verification：implemented（desktop conditional）/ planned / source-reviewed。

### NAV-QUICKPICK-add-terminal-tab

- Registry: quickPickCommands; key: add-terminal-tab; task: ND23; scenario: SC-NAV-09.
- 标签：新建终端标签。
- Source key: `add-terminal-tab`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L165-L172）。
- Key: `add-terminal-tab`.
- 入口/参数：`panels`；`supportsTerminal=false` 时过滤。
- Callback：`runVisibleWorkspaceCommand(handleOpenTerminalTabIfWritable)` → `handleOpenTerminalTab`（[useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts) L789-L820）。
- Owner/结果：创建/激活 side-pane terminal tab，标题基於 workspace leaf 名（冲突时追加序号）；Office 模式 no-op。
- 异常：只读 workspace 拒绝；无 workspace? 仍可能创建空标题 tab（用 workspace 名/`Terminal`）。
- 持久化：内存 side-pane 状态；PTY 由 terminal 域。
- cleanup：关闭 tab 真实释放 PTY/xterm（ND23）。
- Classic/Native/Verification：implemented（Office conditional）/ planned / source-reviewed。

### NAV-QUICKPICK-add-browser-tab

- Registry: quickPickCommands; key: add-browser-tab; task: ND28; scenario: SC-NAV-10.
- 标签：新建浏览器标签。
- Source key: `add-browser-tab`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L173-L184）。
- Key: `add-browser-tab`.
- 入口/参数：`panels`；仅 `supportsEmbeddedBrowser`。
- Callback：`handleOpenBrowserTab`（App L1035；useAppPanels L486-L512）。
- Owner/结果：展开 panel 并新建 browser tab；不导航 URL（新空白页）。
- 异常：不支持内嵌浏览器时 handler no-op；Web 无此项。
- 持久化/cleanup：同 browser 域。
- Classic/Native/Verification：implemented（desktop conditional）/ planned / source-reviewed。

### NAV-QUICKPICK-add-review-tab

- Registry: quickPickCommands; key: add-review-tab; task: ND22; scenario: SC-NAV-22.
- 标签：新建审查标签。
- Source key: `add-review-tab`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L185-L192）。
- Key: `add-review-tab`.
- 入口/参数：`panels`；`supportsReview=false`（Office）时过滤。
- Callback：`runVisibleWorkspaceCommand(handleOpenGitIfWritable)` → `handleOpenGit` → `activateGitSidePane`（[useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts) L728-L738）。
- Owner/结果：打开/激活 Git side pane；不做 toggle，因此在 Git 已打开时不会关闭。
- 异常：只读拒绝；Office 无条目；无仓库时仍可能打开 Git 面板并显示空/非仓库状态（Git 域）。
- 持久化/cleanup：side-pane memory 的 `activeGitSourceId`/tabs。
- Classic/Native/Verification：implemented（Office conditional）/ planned / source-reviewed。

### NAV-QUICKPICK-settings

- Registry: quickPickCommands; key: settings; task: ND31; scenario: SC-NAV-12.
- 标签：设置。
- Source key: `settings`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L193-L200）。
- Key: `settings`.
- 入口/参数：`configure` 分区；无快捷键 pill（尽管存在 `openSettings` 快捷键）。
- Callback：`handlers.openSettings` = `openSettingsTab`。
- Owner/结果/异常/持久化：同 `NAV-QUICKPICK-suggested-settings`；两个 section 都出现。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-QUICKPICK-switch-theme

- Registry: quickPickCommands; key: switch-theme; task: ND31; scenario: SC-NAV-11.
- 标签：切换主题。
- Source key: `switch-theme`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L201-L211）。
- Key: `switch-theme`.
- 入口/参数：`configure`；`themeTarget = resolveTheme(theme)==="dark" ? "light" : "dark"`，label `switchThemeToDark`/`switchThemeToLight`，icon 同步。
- Callback：`handleSwitchTheme`（App L1026）。
- Owner/结果/异常/持久化：同 `NAV-SHORTCUT-switchTheme`；条目永不禁用。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-QUICKPICK-skills-settings

- Registry: quickPickCommands; key: skills-settings; task: ND35; scenario: SC-NAV-12.
- 标签：Skills 设置。
- Source key: `skills-settings`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L212-L219）。
- Key: `skills-settings`.
- 入口/参数：`configure`；无参数。
- Callback：`setPendingSettingsPluginIntent("skills")` → `openSettingsTab`（App L1018-L1021）。
- Owner/结果：设置 tab + 一次性 sessionStorage intent（section `skill`，pluginTab 不写）；已打开设置页时用同窗口自定义事件即时跳转（[settingsNavigation.ts](../../../packages/ui/src/lib/settingsNavigation.ts) L216-L295）。
- 异常：intent 在设置页消费时清除；Storage 异常被吞掉；不影响主流程。
- 持久化：sessionStorage intent，一次性；最后分区 localStorage。
- cleanup：消费即删除 intent；无 listener（事件一次性）。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-QUICKPICK-mcp-settings

- Registry: quickPickCommands; key: mcp-settings; task: ND35; scenario: SC-NAV-12.
- 标签：MCP 设置。
- Source key: `mcp-settings`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L220-L227）。
- Key: `mcp-settings`.
- 入口/参数：`configure`。
- Callback：`setPendingSettingsPluginIntent("mcps")` → section `mcp` → `openSettingsTab`（App L1022-L1025）。
- Owner/结果/异常/持久化/cleanup：同 `skills-settings`，section 为 `mcp`。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-QUICKPICK-feedback

- Registry: quickPickCommands; key: feedback; task: ND42; scenario: SC-NAV-23.
- 标签：反馈。
- Source key: `feedback`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L230-L247）。
- Key: `feedback`.
- 入口/参数：`app`；keywords 含 ticket/工单。
- Callback：`handlers.openFeedback` = `handleOpenFeedback` → `platform.openFeedback()`（App L665-L667、L1027）。
- Owner/结果：桌面走 `DesktopCommandIds.OpenFeedback`（main 打开/聚焦反馈窗口）；Web 解析反馈 URL 后打开新页（[web/main.tsx](../../../packages/web/src/main.tsx) L237-L243）。
- 异常：未登录也可打开；Web 无 URL 时静默返回。
- 持久化：反馈草稿/工单归 feedback 域（ND42）。
- cleanup：dialog 关闭归 FeedbackHost（App L1121-L1123）。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-QUICKPICK-community

- Registry: quickPickCommands; key: community; task: ND42; scenario: SC-NAV-23.
- 标签：用户社群。
- Source key: `community`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L249-L258）。
- Key: `community`.
- 入口/参数：`app`；仅在 `canOpenCommunity` 时 push。App 异步调用 `platform.canOpenCommunity(locale)`，失败时置 false（App L974-L993）。
- Callback：`handlers.openCommunity` → `platform.openCommunity()`（App L683、L1028）。
- Owner/结果：桌面 `DesktopCommandIds.OpenCommunity`（main 打开外链）；Web 解析 locale community URL 后 `window.open`。
- 异常：canOpenCommunity 失败/未配置 → 条目不存在（不是 disabled）；打开失败由平台日志记录。
- 持久化/cleanup：无。
- Classic/Native/Verification：implemented（conditional）/ planned / source-reviewed。

### NAV-QUICKPICK-product-docs

- Registry: quickPickCommands; key: product-docs; task: ND42; scenario: SC-NAV-23.
- 标签：产品文档。
- Source key: `product-docs`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L260-L267）。
- Key: `product-docs`.
- 入口/参数：`app`；始终注册。
- Callback：`handleOpenProductDocs` → `platform.openExternal(ZCODE_PRODUCT_DOCS_URL)`，URL 固定为 `https://zcode.z.ai/docs`（App L684-L686；[productDocs.ts](../../../packages/ui/src/lib/productDocs.ts) L1-L3）。
- Owner/结果：平台外部打开；不在应用内内置浏览器。
- 异常：平台拒绝/浏览器失败由 platform 处理；无 UI 回滚。
- 持久化/cleanup：无。
- Classic/Native/Verification：implemented / planned / source-reviewed。

### NAV-QUICKPICK-logout

- Registry: quickPickCommands; key: logout; task: ND42; scenario: SC-NAV-23.
- 标签：断开连接/登出。
- Source key: `logout`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L269-L279）。
- Key: `logout`.
- 入口/参数：`app`；`isLoggedIn && handlers.logout` 才 push。注释明确二开版本已下线 App 级登录入口，未登录不出现 “连接” 项。
- Callback：`onLogout`（App L664、L1030）；Root 的 `handleLogout` 先查运行中桌面 session 数并二次确认（[useRootWorkspaceActions.ts](../../../packages/ui/src/root/useRootWorkspaceActions.ts) L287-L360）。
- Owner/结果：账号/凭据归 ND42/ND33；确认后退出登录，未确认取消。
- 异常：查询 session 失败用保守文案仍继续；`onLogout` 未传则条目不出现。
- 持久化/cleanup：凭据清理与广播归 account 域；UI 不写本地“已登出”事实。
- 现存断言：[loginEntryRetirement.test.ts](../../../packages/ui/test/loginEntryRetirement.test.ts) L49-L69 断言未登录无 `login`、已登录有 `logout`（该文件当前不在 `scripts/test-desktop-regressions.mjs` 的 suite，也不在 `packages/ui/tsconfig.test.json` include）。
- Classic/Native/Verification：implemented（conditional）/ planned / source-reviewed。

## 附加注册维度（覆盖校验用）

这些 section 不新增产品入口，只为 `shortcut-command-ids`（与 `shortcutCommands` 同一组 entry，heading 已带反引号 key）、`quick-pick-sections` 与 `workspace-main-views` 提供可解析正文 heading、主 ND 与正式场景；不写 `Registry` 行，也不复制业务状态。

### NAV-QUICKPICK-SECTION-suggested `suggested`

- Task: ND09; scenario: SC-NAV-02.
- 成员：`new-task`、`open-workspace`、`suggested-settings`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L96-L123）。
- owner/结果：与具体命令 section 相同；Command Center 按 `QUICK_PICK_SECTION_ORDER` 渲染分组，空分组被过滤（[CommandCenterDialog.tsx](../../../packages/ui/src/command-center/CommandCenterDialog.tsx) L510-L517、L806-L842）。
- 异常：`open-workspace` disabled 时该行仍显示但不可选；无持久化/cleanup 新增。

### NAV-QUICKPICK-SECTION-chat `chat`

- Task: ND09; scenario: SC-NAV-02.
- 当前事实：section 已在 `QUICK_PICK_SECTION_ORDER` 声明，但工厂没有任何 `sectionId: "chat"` 的命令（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L19-L34、L84-L287）。
- 结果：Command Center 不渲染该分组；不得因空分组删除注册顺序或恢复历史聊天快捷项。
- 持久化/cleanup：无。

### NAV-QUICKPICK-SECTION-navigation `navigation`

- Task: ND09; scenario: SC-NAV-02.
- 当前事实：同 `chat`，声明的分区没有命令（工厂只使用 suggested/panels/configure/app）；导航动作实际由 sidebar、快捷键和 Command Center 的 conversations/files 结果承担。
- 结果：空分组被过滤；不应把快捷键项塞进该分区来“填满”顺序。
- 持久化/cleanup：无。

### NAV-QUICKPICK-SECTION-panels `panels`

- Task: ND10; scenario: SC-NAV-02.
- 成员：`toggle-sidebar`、`toggle-terminal`、`toggle-preview`、`add-terminal-tab`、`add-browser-tab`、`add-review-tab`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L124-L192）。
- owner：useAppPanels 的 side-pane/terminal/browser 状态；各成员 gate（Office/Web）见对应 section。
- 异常：被 filter 的成员不渲染；执行失败由 dialog 统一 toast。

### NAV-QUICKPICK-SECTION-configure `configure`

- Task: ND31; scenario: SC-NAV-12.
- 成员：`settings`、`switch-theme`、`skills-settings`、`mcp-settings`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L193-L227）。
- owner：settings tab + store 主题/设置 intent；主题持久化和广播见 `NAV-SHORTCUT-switchTheme`。
- 异常：无成员级 disabled；intent 为一次性 sessionStorage。

### NAV-QUICKPICK-SECTION-app `app`

- Task: ND42; scenario: SC-NAV-23.
- 成员：`feedback`、`community`、`product-docs`、`logout`（[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L230-L279）。
- owner/gate：反馈/文档/社群走平台外部端口；`community` 与 `logout` 条件 push。
- 异常：条件不满足时成员不存在；登出需确认。

### NAV-MAINVIEW-chat `chat`

- Task: ND09; scenario: SC-NAV-14.
- 定义：`WorkspaceMainView = "chat" | "automations" | "plugin-store"`（[types.ts](../../../packages/ui/src/app-shell/types.ts) L119）。`workspaceMainView` 由 App 单点持有（[App.tsx](../../../packages/ui/src/App.tsx) L827），初始 `chat`。
- 入口：任务选择/新建任务/设置返回均通过 `handleNavigateToTaskMain` 或 `handleSelectTask` 回到 chat（App L834-L836、L902-L960；[WorkspaceShellLayout.tsx](../../../packages/ui/src/app-shell/WorkspaceShellLayout.tsx) L853-L857）。
- owner/结果：App 的 `workspaceMainView`；chat 视图渲染 WorkspaceHeader + V4WorkspaceChatArea + bottom terminal（L1787-L1928）。切走再回来不重建 workspace 壳层，chat 内部 pane 布局由 pane store 保持。
- 异常：模型重建只阻挡 task 选择，不改变视图值；设置页覆盖由 `isWorkspaceVisible` 表达，不写 `workspaceMainView`。

### NAV-MAINVIEW-automations `automations`

- Task: ND40; scenario: SC-NAV-06.
- 入口：侧栏 Automations 按钮（`TID_AUTOMATIONS_OPEN`）→ `handleOpenAutomations`；历史前进/后退也可恢复（[useWorkspaceTaskNavigation.ts](../../../packages/ui/src/app-shell/useWorkspaceTaskNavigation.ts) L200-L220、L253-L279）。
- owner/结果：`workspaceMainView="automations"` + `openAutomationId`/`openAutomationTab`；进入时 push 历史；主区用 breadcrumb frame + AutomationsSection（[WorkspaceShellLayout.tsx](../../../packages/ui/src/app-shell/WorkspaceShellLayout.tsx) L1788-L1840）。
- 异常/cleanup：`onOpenAutomationConsumed` 清空一次性目标；切回 chat 不停止运行中的自动化；无额外持久化（automation 数据归 ND40）。

### NAV-MAINVIEW-plugin-store `plugin-store`

- Task: ND34; scenario: SC-NAV-06.
- 入口：侧栏 Plugin Store 按钮 → `handleOpenPluginStoreForScope`（归一 `user` scope，递增 `pluginStoreOpenVersion`）→ `taskNavPushPluginStore`（[App.tsx](../../../packages/ui/src/App.tsx) L847-L896）。
- owner/结果：`workspaceMainView="plugin-store"`；主区渲染 `PluginStorePage` 且 `key` 含 openVersion 以重置内部页（[WorkspaceShellLayout.tsx](../../../packages/ui/src/app-shell/WorkspaceShellLayout.tsx) L1841-L1864）。
- 异常/cleanup：plugin-store 视图的后退特化为 manage-installed 插件设置；切走不卸载商店数据（商店状态归 ND34），无本域持久化。

## 非注册导航入口

### NAV-MENU-file-new-task File 菜单：New task

- 入口：桌面 File 菜单（[desktopApplicationMenu.ts](../../../packages/desktop/src/main/desktopApplicationMenu.ts) L158-L166），accelerator 由 `newTask` 覆盖解析。
- 结果：`executeDesktopCommand(NewTask)` → 发给目标窗口 `PlatformChannels.NewTask`；renderer 处理见 `NAV-SHORTCUT-newTask`。
- 异常：窗口不存在时 no-op；录制态无 accelerator；Web 无该菜单。
- 任务/场景：ND09 / SC-NAV-19。

### NAV-MENU-file-open-workspace File 菜单：Open workspace

- 入口：File 菜单（L167-L170），accelerator 来自 `openWorkspace`。
- 结果：`OpenWorkspace` → `PlatformChannels.OpenWorkspace`；renderer `handleOpenWorkspace`。
- 异常：`allowOpenWorkspace=false` 时 renderer 忽略；目录选择取消无副作用。
- 任务/场景：ND09 / SC-NAV-19、SC-NAV-13。

### NAV-MENU-file-close-context File 菜单：Close Window

- 入口：File 菜单项标签为 “Close Window”，实际命令为 `CloseActiveContext`（L171-L179）；不使用 Electron `close` role，以便 renderer 先处理 side-pane active tab。
- 结果/异常：见 `NAV-SHORTCUT-closeActiveContext`。
- 任务/场景：ND10 / SC-NAV-08。

### NAV-MENU-view-full-screen View 菜单：Toggle Full Screen

- 入口：`role: togglefullscreen` + `executeDesktopCommand(ToggleFullScreen)`（L198-L203）。
- 结果：main 切换目标窗口全屏；菜单/标题栏状态由窗口 chrome 状态回流。
- 异常：无目标窗口 no-op。
- 任务/场景：ND07 / SC-NAV-19。

### NAV-MENU-view-zoom-in View 菜单：Zoom In

- 入口：两个菜单项（可见 `Plus`、隐藏 `=`），accelerator 由 `zoomIn` 覆盖解析，`enabled = level < max`（L204-L222）。
- 结果/异常/持久化：见 `NAV-SHORTCUT-zoomIn`；两菜单项指向同一命令。
- 任务/场景：ND07 / SC-NAV-15、SC-NAV-19。

### NAV-MENU-view-zoom-out View 菜单：Zoom Out

- 入口：L223-L228，`enabled = level > min`。
- 结果/异常/持久化：同 `NAV-SHORTCUT-zoomOut`。
- 任务/场景：ND07 / SC-NAV-15。

### NAV-MENU-view-actual-size View 菜单：Actual Size

- 入口：L229-L234，`enabled = level !== 0`。
- 结果：重置缩放。
- 任务/场景：ND07 / SC-NAV-15。

### NAV-MENU-help-about Help/App 菜单：About

- 入口：mac App 菜单与 Windows/Linux Help 菜单（L116-L119、L256-L261，产品身份 gating 之外始终存在）。
- 结果：`executeDesktopCommand(ShowAbout)` 打开 About；标题栏 Help 菜单通过先关菜单再发命令避免焦点竞争（[WorkspaceHelpMenuButton.tsx](../../../packages/ui/src/WorkspaceHelpMenuButton.tsx) L79-L124）。
- 任务/场景：ND42 / SC-NAV-19；本轮已运行 [aboutDialogHost.test.ts](../../../packages/ui/test/aboutDialogHost.test.ts) 及 desktop runner 的非 native `about` suite，静态渲染/Main mock/bridge 的实际范围见 [validation.md](validation.md)；它们不是 About 原生 E2E。

### NAV-MENU-help-check-for-updates Help/App 菜单：Check for updates

- 入口：仅 `ZCODE_PRODUCT_FLAVOR === "production"` 时出现（mac App 菜单 L120-L130，非 mac Help L262-L272），固定 id `CHECK_FOR_UPDATE_MENU_ID` 供更新状态更新标签/禁用。
- 结果：`CheckForUpdates` 走更新域；更新下载完成状态由 `useDesktopUpdateMenu`/更新按钮展示。
- 异常：Preview 身份不出现；开发态点击由更新器返回 dev-skipped toast（[useRootPlatformEffects.ts](../../../packages/ui/src/root/useRootPlatformEffects.ts) L229-L273）。
- 任务/场景：ND42/ND49 / SC-NAV-19；详细更新通道见 [auxiliary.md](auxiliary.md)。

### NAV-MENU-help-whats-new Help 菜单：What's New

- 入口：Help 菜单（L275-L278）。
- 结果：`OpenChangelog` → main 用当前 locale/endpoint 打开 changelog。
- 异常：无法解析 endpoint/URL 时由 main 记录；renderer 无回滚。
- 任务/场景：ND42 / SC-NAV-19。

### NAV-MENU-help-resource-manager Help/标题栏：Resource Manager

- 入口：Help 菜单（L330-L334）；标题栏 Help 菜单（`TID_WORKSPACE_HELP_MENU_RESOURCE_MANAGER`）仅在 `isDesktop` 渲染。
- 结果：`OpenResourceManager` 打开资源管理器窗口/接口（资源域）。
- 异常：Web Help 菜单不渲染该入口。
- 任务/场景：ND07/ND47 / SC-NAV-19。

### NAV-MENU-help-dev-tools Help 菜单：Toggle Developer Tools

- 入口：Help 菜单，`role: toggleDevTools` + `ToggleDevTools` 命令（L324-L329）。
- 结果：main 切换目标窗口 devtools；该入口属于诊断能力，不因原生化默认暴露 raw 数据。
- 异常：目标窗口不存在 no-op。
- 任务/场景：ND43/ND42 / SC-NAV-19。

### NAV-MENU-help-feedback Help 菜单：Feedback

- 入口：Help 菜单（L336-L339）。
- 结果：`OpenFeedback` → main 打开反馈入口；与 quickpick feedback 同一业务域。
- 任务/场景：ND42 / SC-NAV-19。

### NAV-MENU-help-export-logs Help 菜单：Export logs

- 入口：Help 菜单（L340-L343）。
- 结果：`ExportLogs` 走日志导出/脱敏域；不把凭据或真实用户数据打入包。
- 任务/场景：ND42/ND46 / SC-NAV-19。

### NAV-MENU-help-clear-all-data Help/托盘：Clear all data

- 入口：Help 菜单（L345-L348）与 Windows 托盘（[desktopTray.ts](../../../packages/desktop/src/main/desktopTray.ts) L88-L91）。
- 结果：`ClearAllData` 走数据清理确认/失败恢复（auxiliary 域）。
- 异常：清理失败回调 `onClearAllDataFailed`；不自动迁移原版数据（ND06）。
- 任务/场景：ND06/ND42 / SC-NAV-19。

### NAV-MENU-help-zcode-endpoint-test Help 菜单：测试环境 endpoint 子菜单

- 入口：仅 `ZCODE_ENV === "test"` 时渲染生产/自定义/重置子菜单（L293-L322）。
- 结果：`SetZCodeEndpointProduction/Custom/ResetZCodeEndpoint`；变更后重建菜单。
- 异常：非 test 环境不存在；不写生产默认。
- 任务/场景：ND07/ND42 / SC-NAV-19（条件分支必须保留）。

### NAV-MENU-help-stdio-tap-dev Help 菜单：stdio tap 开发开关

- 入口：仅 `!app.isPackaged && stdioTapState.visible` 时渲染 checkbox（L280-L292）。
- 结果：`ToggleZCodeStdioTapDevProxy`，勾选状态来自 `readZCodeStdioTapDevState`。
- 异常：打包后不存在；不进入 release 合同。
- 任务/场景：ND46/ND49 / SC-NAV-19。

### NAV-MENU-edit-and-window-roles Edit/Window 菜单固定 role

- 入口：Edit 的 undo/redo/cut/copy/paste/selectAll 使用 Electron role（L181-L195）；Window 的 minimize/zoom/front（L237-L252）。
- 结果：由 Electron 原生角色执行，不受应用快捷键覆盖；macOS `Cmd+M` 最小化是系统保留键（[conflicts.ts](../../../packages/ui/src/shortcuts/conflicts.ts) L55-L62）。
- 异常：无 renderer 回调；Web 无菜单。
- 任务/场景：ND03/ND07 / SC-NAV-19、SC-NAV-24。

### NAV-TRAY-windows-menu Windows 托盘菜单

- 入口：仅 `process.platform === "win32"` 创建（[desktopTray.ts](../../../packages/desktop/src/main/desktopTray.ts) L15-L32）；单击/双击显示窗口（L118-L129）。
- 项：Open ZCode、New task（`NewTask`）、Open workspace（`OpenWorkspace`）、Check for updates（production only）、About、Clear all data、Quit。
- 结果：先 `showCurrentWindow()` 再执行命令；Quit 走应用退出（ND07）。
- 异常：托盘创建失败只 warn 不阻断；非 Windows 不存在。
- 任务/场景：ND07/ND42 / SC-NAV-19。

### NAV-WEB-new-task-open-workspace Web 兜底键

- 入口：仅 `!isDesktop` 时挂 window capture（[useRootPlatformEffects.ts](../../../packages/ui/src/root/useRootPlatformEffects.ts) L508-L543）；使用固定平台主修饰键 + `n`/`o`，不读生效表，注释明确与“Web 端 menu 通道不可配置”配套。
- 结果：`Ctrl/Cmd+N` → `startNewTaskFromActiveWorkspace("web CmdOrCtrl+N")`；`Ctrl/Cmd+O` → `openWorkspace()`。
- 异常：录制态短路；其他修饰键/Shift/Alt 不命中；在输入框内仍触发（与桌面菜单 accelerator 语义不同）。
- 任务/场景：ND09/ND12 / SC-NAV-24。

### NAV-WEB-unavailable-menu-commands Web 不可用的 menu 通道命令

- 事实：`closeActiveContext`、`zoomIn`、`zoomOut`、`resetZoom` 没有 Web 分发；Web `onCloseActiveContextRequest` 是 no-op stub（[web/main.tsx](../../../packages/web/src/main.tsx) L295），`executeDesktopCommand` 是 resolve stub（L335）。缩放不进入 `useAppKeyboard`，浏览器自身 Ctrl+/- 行为不受应用控制。
- 设置页：menu 通道行在 Web 禁用录制/清除（`menuChannelUnavailable = entry.channel === "menu" && !isDesktop`，[ShortcutSettingsSection.tsx](../../../packages/ui/src/settings/ShortcutSettingsSection.tsx) L251）；冲突检测把 menu 命令默认键按保留键处理（[conflicts.ts](../../../packages/ui/src/shortcuts/conflicts.ts) L170-L189）。
- 任务/场景：ND07/ND10/ND12 / SC-NAV-24。

### NAV-SIDEBAR-new-task 侧栏新建任务

- 入口：侧栏顶部 `NewTaskButtonGroup`（`data-testid=task-new-button`，[WorkspaceSidebar.tsx](../../../packages/ui/src/WorkspaceSidebar.tsx) L1250-L1269；[NewTaskButtonGroup.tsx](../../../packages/ui/src/NewTaskButtonGroup.tsx) L8-L46）。
- Callback：`onCreateTask`；grouped 视图优先 `createGroupedTaskDraftAction`，否则 `{groupedDraftPlacement:{type:"top"}}`；普通视图 `{createSource:"project"}` → `handleCreateTaskInChat`。
- 结果：返回 chat 主视图并从当前 workspace 开草稿；收起右侧面板（draftFocusVersion）。禁用时 tooltip 显示 `workspaceReadOnlyReason`。
- 异常：只读 disabled，onClick 也再次检查；校验/遥测 `runUserAction` 失败只记录，不阻塞。
- 任务/场景：ND09/ND11 / SC-NAV-14。

### NAV-SIDEBAR-command-center 侧栏 Command Center 按钮

- 入口：搜索图标 + “Command Center” + 生效表快捷键 label（[WorkspaceSidebar.tsx](../../../packages/ui/src/WorkspaceSidebar.tsx) L1270-L1284）。
- Callback：`onOpenCommandCenter` → App `handleOpenQuickPick`（toggle）。
- 结果/异常：同 `NAV-SHORTCUT-openCommandCenter`；按钮本身不受 workspace 可见性 gate（但位于 workspace shell 内）。
- 任务/场景：ND09 / SC-NAV-01。

### NAV-SIDEBAR-automations 侧栏定时任务入口

- 入口：`data-testid=automations-open` 按钮（L1303-L1317），`aria-pressed` 表示当前 active。
- Callback：`handleOpenAutomationsMain` → App `handleOpenAutomations` → `taskNavPushAutomations` + `workspaceMainView="automations"`（[useWorkspaceTaskNavigation.ts](../../../packages/ui/src/app-shell/useWorkspaceTaskNavigation.ts) L200-L220）。
- 结果：主视图切换到 Automations；进入历史导航；`taskNavPushAutomations` 由 ND09/ND40 共用。
- 异常：无 gate；视图切换不停止会话。
- 任务/场景：ND40/ND09 / SC-NAV-06。

### NAV-SIDEBAR-plugin-store 侧栏插件商店入口

- 入口：`data-testid=plugin-store-sidebar-open`（L1318-L1332）；`aria-pressed=pluginStoreActive`。
- Callback：`handleOpenPluginStoreMain` → `onOpenPluginStore` → App `handleOpenPluginStoreForScope`（统一归一 `user` scope，递增 openVersion，写 `workspaceMainView="plugin-store"`）→ `taskNavPushPluginStore`（[App.tsx](../../../packages/ui/src/App.tsx) L847-L896）。
- 结果：主视图切到 Plugin Store；进入历史；同视图再次打开只递增 version（重置内部页）。
- 异常：无 gate；scope 旧值被归一，不恢复 workspace marketplace。
- 任务/场景：ND34/ND09 / SC-NAV-06；商店生命周期见 [capabilities.md](capabilities.md)。

### NAV-SIDEBAR-task-view-tabs 任务一级视图（Grouped / Workspace）

- 入口：`Tabs` 两个 trigger（[WorkspaceSidebar.tsx](../../../packages/ui/src/WorkspaceSidebar.tsx) L1002-L1054）；`handlePrimaryTaskModeChange`。
- 结果：`grouped` → hydrate 等待 + `taskOrganizeBy="grouped"`；`workspace` → 回到上次 `workspaceTaskOrganizeBy`（project/chronological）。切换会清空 grouped sticky header。
- 异常：grouped 未 hydrate 时显示乐观 toggle 态但点击仍按当前 state guard（L825-L936）。
- 持久化：`zcode-sidebar-task-preferences` 的 `organizeBy`（[sidebarTaskPreferences.ts](../../../packages/ui/src/lib/sidebarTaskPreferences.ts) L12、L64-L70）。
- 任务/场景：ND09 / SC-NAV-21。

### NAV-SIDEBAR-toggle-all-groups 全部展开/收起

- 入口：toggle-all 按钮（L1055-L1079），图标/文案来自 `resolveSidebarTaskGroupTogglePresentation`。
- Callback：`handleToggleAllTaskGroups`：grouped 下操作 `collapsedGroupedTaskGroupIds`；project 下同时写 `projectsExpanded` 与 `expandAllWorkspaceTabs/collapseAllWorkspaceTabs`。
- 异常：不可切换时 disabled；grouped 无 group 时 no-op。
- 持久化：`zcode-grouped-task-collapsed-groups`（[groupedTaskExpansionPreference.ts](../../../packages/ui/src/lib/groupedTaskExpansionPreference.ts) L4-L60）与 purpose-section 偏好。
- 任务/场景：ND09 / SC-NAV-21。

### NAV-SIDEBAR-new-group 新建分组

- 入口：grouped 视图的 `#` 按钮（L1082-L1104），tooltip 在只读时显示原因。
- Callback：`createGroupedTaskGroupAction`（由 `WorkspaceGroupedTasksSection` 注入）；无 action 或只读时 disabled。
- 结果：进入分组创建流程（分组内容归 ND09/ND20）。
- 异常：只读或 action 未就绪不执行。
- 任务/场景：ND09 / SC-NAV-21。

### NAV-SIDEBAR-view-options 视图与排序选项

- 入口：`ListFilter` 菜单（L1105-L1188）。
- 内容：organize 单选 project/chronological；sort 单选 updated/created；仅对应模式显示。
- Callback：`handleWorkspaceTaskViewChange`、`setTaskSortBy`。
- 持久化：`organizeBy`/`sortBy` → `zcode-sidebar-task-preferences`。
- 异常：归档视图隐藏 organize，只保留排序。
- 任务/场景：ND09 / SC-NAV-21。

### NAV-SIDEBAR-archive-toggle 归档视图开关

- 入口：Archive/X 图标按钮（L1189-L1210），`data-state` 表示开/关。
- Callback：`setShowArchivedTasks(v=>!v)`；开启渲染 `WorkspaceArchivedTasksFlatSection`，并把 bulk actions 挂到 toolbar 容器（L1189-L1195、L1363-L1372）。
- 结果：归档列表仍显示 pinned 区；恢复/删除动作归 ND38。
- 异常：无 gate；不改变任务状态直到显式动作。
- 持久化：无（UI 即时开关）。
- 任务/场景：ND38/ND09 / SC-NAV-21。

### NAV-SIDEBAR-projects-add 项目区 “+”

- 入口：`data-testid=project-add`（L1434-L1471）。
- 内容：Open folder → `onOpenFolderFromWorkspaceMenu`；Remote → 仅在 `onOpenRemoteWorkspace` 存在时（Root 按 `allowRemoteWorkspace` 注入）。
- 异常：`allowOpenWorkspace=false` 时 handler 记录并忽略；远程入口不存在时不渲染。
- 任务/场景：ND09/ND44 / SC-NAV-13。

### NAV-SIDEBAR-conversations-section Conversations 区

- 入口：`WorkspacePurposeSection` + `data-testid=conversation-new-task`（L1564-L1618）。
- Callback：`onCreateConversationTask`；区域展开/收起写 purpose-section 偏好；拖拽排序 `handlePurposeSectionDragEnd`。
- 结果：Conversation workspace 任务列表（`WorkspaceTimelineTasksSection`）；新对话创建 convo workspace/草稿。
- 异常：无会话时显示空文案；拖拽取消不改顺序。
- 持久化：`zcode-sidebar-purpose-section-preferences`（[sidebarPurposeSectionPreferences.ts](../../../packages/ui/src/lib/sidebarPurposeSectionPreferences.ts) L16、L85-L126）。
- 任务/场景：ND09/ND11 / SC-NAV-20。

### NAV-SIDEBAR-workspace-row 项目行

- 入口：`CollapsibleTrigger`（`TID_WORKSPACE_ITEM`）点击/键盘 Enter（[WorkspaceSidebarItem.tsx](../../../packages/ui/src/WorkspaceSidebarItem.tsx) L817-L900）。
- Callback：展开 → `onStartDraftInWorkspace(path, identity)`（回 chat 主视图、清 group/pane）；收起 → `toggleWorkspaceExpanded`；断连远端禁止展开；`TaskList` 行选择 → `onSelectTask`。
- 结果：打开目标 workspace 的草稿，不是恢复其上次 session；任务行选择走 task 导航。
- 异常：只读项目仍有草稿入口但写操作 disabled；remote 断连只能重连。
- 持久化：`zcode-workspace-expansion`（[workspaceExpansionPreference.ts](../../../packages/ui/src/lib/workspaceExpansionPreference.ts) L1-L60）。
- 任务/场景：ND09/ND10 / SC-NAV-20。

### NAV-SIDEBAR-workspace-row-menu 项目行操作菜单

- 入口：行尾 `…` 菜单 + hover 快捷按钮（L905-L950、L956-L1130）。
- 内容：Remote sync（skills/mcp/plugins，视远端能力）、Remove workspace、File tree、Reconnect（断连时替换普通 action）、New thread、远程错误提示/复制。
- Callback：`handleRemoveWorkspace`：运行中会话先 `confirmDialog`，`closeTab` + `releaseWorkspaceRuntimeAfterProjectRemoval` + 失效 query cache（但保留 sqlite 任务索引）；本地路径额外扫描 Windows 保留设备名并 toast（L344-L432）。
- 异常：取消确认保持原状；remote 重连进行中按钮为 loading/disabled；只读时 file tree/new thread disabled。
- 持久化：tab 删除；展开偏好更新；任务历史保留。
- 任务/场景：ND09/ND44 / SC-NAV-20。

### NAV-SIDEBAR-task-rows 任务行与上下文动作

- 入口：`TaskList` 行选择与行菜单（重命名/置顶/归档/标记未读/在文件树显示/分叉等，见 [TaskList.tsx](../../../packages/ui/src/TaskList.tsx) L45-L70、L360-L470）。
- Callback：选择 → `handleTaskRowSelect`（显式留空 remoteSessionId，传 `expectedUnreadAt`）→ shell `handleSelectTask`；重命名/置顶/归档/未读 → `WorkspaceSidebarItem` 的乐观更新 + `zcodeTaskService` 调用，失败回滚（L476-L700）。
- 异常：只读时上述写动作 `readOnlyReason` 拒绝；归档会从列表移除并 `removeTaskState`；未读 compare-and-clear 失败回滚。
- 持久化：服务端任务索引为权威；本地只是 query cache/optimistic overlay。
- cleanup：归档/删除的本地投影清理；不自动重启任务。
- 任务/场景：ND09/ND38 / SC-NAV-21。

### NAV-SIDEBAR-section-reorder 项目/对话分区拖拽排序

- 入口：purpose-section 列表 DragHandle（L1403-L1424），键盘 sensor 支持。
- Callback：`handlePurposeSectionDragEnd` → `reorderSidebarPurposeSections` → 仅顺序变化时写偏好。
- 结果：项目区与对话区顺序改变；不移动 tab 顺序。
- 异常：无 over / 相同位置不改；受限垂直拖拽。
- 持久化：`zcode-sidebar-purpose-section-preferences` 的 `sectionOrder`。
- 任务/场景：ND09 / SC-NAV-20。

### NAV-SIDEBAR-footer-profile 侧栏 footer 偏好/账户菜单

- 入口：footer 头像/偏好按钮（`TID_LOGIN_TRIGGER`，[WorkspaceSidebarFooter.tsx](../../../packages/ui/src/WorkspaceSidebarFooter.tsx) L207-L227）。
- 内容顺序固定：语言（system/en-US/zh-CN）→ 主题（system/zai-dark/zai-light）→ 界面模式（coding/office）→ 缩放（desktop only，三个 desktop command）→ 用量摘要 → 登出（有 `onLogout` 时）。
- Callback：`onLocaleChange`→`setLocalePreference`；主题→`onThemeChange`；模式→`setInterfaceMode`；缩放→`platform.executeDesktopCommand`；用量→`openSettingsTab`（或 `onUsageClick`）；登出→`onLogout`。
- 异常：Dream 缩放按钮按 level disabled；未登录不渲染头像/姓名，改显示偏好图标；OAuth 恢复中显示 spinner 且禁止登录入口。
- 持久化：locale/theme/interfaceMode 各自 localStorage + 广播；用量摘要由 usage 域。
- cleanup：菜单关闭动画与 footer 解耦；不停止会话。
- 任务/场景：ND31/ND39/ND07 / SC-NAV-11、SC-NAV-12、SC-NAV-15。

### NAV-SIDEBAR-footer-settings 侧栏 footer 设置按钮

- 入口：`TID_TASK_SETTINGS_BUTTON`（L358-L370）；Settings 复用 footer 时可切到 “back” 文案。
- Callback：`openSettingsTab`；不可用时 disabled。
- 任务/场景：ND31 / SC-NAV-12。

### NAV-SIDEBAR-web-remote-trigger 侧栏手机远控入口

- 入口：仅 `isDesktop && workspacePath` 时渲染 `WorkspaceWebRemoteControlTrigger`（L350-L357）。
- 结果：打开配对/二维码 dialog（ND41/ND45）；不另起 Host。
- 异常：非桌面/无路径不渲染。
- 任务/场景：ND41/ND45 / SC-NAV-24（Web 不出现）。

### NAV-SIDEBAR-file-tree 侧栏文件树覆盖层

- 入口：项目行 file-tree 按钮（L956-L990）或 shell 的文件链接/reveal 请求；`WorkspaceSidebar` 用水平滑动切换（L1646-L1678）。
- Callback：`WorkspaceFileTree` 关闭按钮 `setIsFileTreeOpen(false)`；打开预览携带目标 workspace identity/remoteSessionId，但不切当前 workspace；`onFileTreeOpenChange` 让顶部浮层临时露出 new task。
- 异常：断连/只读/无 `onOpenFileTree` 时不打开；Esc 不关闭（当前无监听）。
- 持久化：无（瞬时覆盖层）。
- 任务/场景：ND21/ND09 / SC-NAV-20。

### NAV-SIDEBAR-collapsed-rail 折叠侧栏 rail（unavailable）

- 事实：`WorkspaceSidebarCollapsedRail` 与 `applyWorkspaceTriggerSelection` 仅有导出，没有任何调用点（grep 只命中 [WorkspaceSidebar.tsx](../../../packages/ui/src/WorkspaceSidebar.tsx) L154-L155 与定义文件）。
- 结论：当前无可见折叠 rail；不要为原生版恢复它。侧栏收起后的桌面入口在顶部浮层，Web 只能再用快捷键展开。
- 任务/场景：ND10 / SC-NAV-07。

### NAV-SIDEBAR-remote-trigger-hidden 侧栏 SSH 入口（hidden）

- 事实：`WorkspaceSidebar` 内的 `SSHDialog` 触发块整段被注释（L1285-L1302）；远程入口只在空态 workspace 菜单和项目 “+” 菜单（有 `onOpenRemoteWorkspace` 时）出现。
- 结论：保留隐藏状态，不在侧栏恢复 SSH 按钮；远端业务由 ND44 负责。
- 任务/场景：ND44 / SC-NAV-13。

### NAV-TOPO-toggle-sidebar 顶部浮层切换侧栏

- 入口：mac 顶部浮层图标按钮；Windows/Linux 用应用图标按钮（hover 切图标）（[DesktopTopOverlay.tsx](../../../packages/ui/src/DesktopTopOverlay.tsx) L134-L161）。
- Callback：`onToggleSidebar` → App `handleToggleSidebar`；同时展示生效表快捷键。
- 结果/异常：同 `NAV-SHORTCUT-toggleSidebar`；Web 不渲染（`usesCustomCaptionArea`/`isMacDesktop` 都 false）。
- 任务/场景：ND10/ND07 / SC-NAV-07。

### NAV-TOPO-new-task 顶部浮层新建任务

- 入口：侧栏收起或文件树打开时显示；`disabled = Boolean(newTaskDisabledReason)`（[DesktopTopOverlay.tsx](../../../packages/ui/src/DesktopTopOverlay.tsx) L188-L204）。
- Callback：`onCreateTask` → shell `handleCreateTaskInChat`（回 chat、只读 gate）。
- 结果：新建草稿；只读时 tooltip 显示原因且 disabled。
- 任务/场景：ND09 / SC-NAV-14。

### NAV-TOPO-back-forward 顶部浮层任务前进/后退

- 入口：两个箭头按钮（`desktop-top-nav-back` 及正向按钮），`disabled` 用 `canTaskNavBack/canTaskNavForward`（L163-L186）；`hideTaskNavigationButtons` 供窄屏远端隐藏。
- Callback：`onGoBack` = primary navigation back（plugin-store 特化）；`onGoForward` = `handleTaskNavForward`。
- 异常：can 为 false 时 disabled；无历史 toast。
- 任务/场景：ND09 / SC-NAV-06。

### NAV-HEADER-terminal-toggle 标题栏终端按钮

- 入口：`TID_TERMINAL_TOGGLE`（[WorkspaceTerminalToggleButton.tsx](../../../packages/ui/src/WorkspaceTerminalToggleButton.tsx) L14-L66）；Office 模式返回 null；`disabledReason` = 只读原因。
- Callback：`onToggleTerminal`（App 注入 `handleToggleTerminalIfWritable`），遥测 featureId `workbench.terminal`。
- 异常：只读 disabled；Office 无入口；显示状态用 `isTerminalOpen`。
- 任务/场景：ND23 / SC-NAV-09。

### NAV-HEADER-side-pane-toggle 标题栏侧面板按钮

- 入口：`TID_SIDE_PANE_TOGGLE`，仅 `!isSidePaneOpen` 时渲染（[WorkspaceSidePaneToggleButton.tsx](../../../packages/ui/src/WorkspaceSidePaneToggleButton.tsx) L14-L48；ActionSection L117-L124）。
- Callback：`onToggleSidePane` → App `handleToggleSidePane`（只切显隐）。
- 异常：面板已展开时不显示该按钮（由 side-pane tab bar 的关闭入口负责）；Web header 仅在 desktop 渲染，移动远端 `simplifyForNarrowRemote` 保留该按钮。
- 任务/场景：ND10 / SC-NAV-08。

### NAV-HEADER-help-menu 标题栏 Help 菜单

- 入口：`TID_WORKSPACE_HELP_MENU_TRIGGER`，`isDesktop` 时包含 docs/resource manager/update/About；Web 仅有 product docs（[WorkspaceHelpMenuButton.tsx](../../../packages/ui/src/WorkspaceHelpMenuButton.tsx) L40-L124）。
- Callback：`createHelpMenuActionHandlers`、`platform.executeDesktopCommand`；About 先记录 pending，菜单关闭后 focus 触发按钮再发命令。
- 异常：Web 不渲染 resource manager（避免 no-op 入口）；更新项按 `useDesktopUpdateMenu` 可见/禁用。
- 任务/场景：ND42/ND07 / SC-NAV-19。

### NAV-HEADER-editor-group 标题栏编辑器入口

- 入口：task variant 的 `WorkspaceEditorButtonGroup`（[WorkspaceHeaderActionSection.tsx](../../../packages/ui/src/WorkspaceHeaderSections/WorkspaceHeaderActionSection.tsx) L59-L67），只读原因透传。
- 结果：打开已安装编辑器/文件管理器（ND21）；本文件只登记入口位置。
- 任务/场景：ND21 / SC-NAV-19（头部入口存在性）。

### NAV-HEADER-git-entry 标题栏 Git 工具入口

- 入口：`gitTools` 模型非空且存在 `onGitToolsPanelOpenChange/onRefreshGit` 时渲染（L76-L93）。
- 结果：打开 Git 浮层并互斥收起状态面板；review chip 走 `onOpenGitReview`（ND22）。
- 异常：Office/非仓库时 `gitTools=null` 不渲染。
- 任务/场景：ND22 / SC-NAV-19。

### NAV-HEADER-status-entry 标题栏会话状态入口

- 入口：有 `activeSessionId` 时渲染（L96-L103）。
- 结果：唤醒/收起会话状态面板（ND20）；与 Git 浮层互斥由 `subscribeStatusPanelOpened` 协调（[WorkspaceShellLayout.tsx](../../../packages/ui/src/app-shell/WorkspaceShellLayout.tsx) L758-L773）。
- 任务/场景：ND20 / SC-NAV-19。

### NAV-HEADER-share-menu 标题栏分享入口

- 入口：`activeTaskId && user && isDesktop !== false` 时渲染（L68-L74）；未登录隐藏。
- 结果：会话分享发布/预检/复制链接（ND19）。
- 异常：未登录不出现，避免只能得到鉴权失败。
- 任务/场景：ND19 / SC-NAV-19。

### NAV-HEADER-browser-toggle 标题栏浏览器按钮（unavailable）

- 事实：`WorkspaceHeader` 声明并在 shell 传入 `onToggleBrowser`（[WorkspaceHeader.tsx](../../../packages/ui/src/WorkspaceHeader.tsx) L119、L1775），但 `WorkspaceHeaderActionSection` 没有使用它；当前标题栏没有浏览器 toggle 按钮。
- 结论：不要恢复旧标题栏浏览器按钮；浏览器入口仅 quickpick `toggle-preview`、消息链接/工具链和 side-pane Open tab。
- 任务/场景：ND28 / SC-NAV-10。

### NAV-SHELL-close-active-context-request 关闭当前上下文事件

- 入口：main 的 `CloseActiveContextRequest` → Root 派发可取消 DOM 事件（[Root.tsx](../../../packages/ui/src/Root.tsx) L626-L642）。
- Callback：App 监听，`preventDefault` 后调 `handleCloseSidePaneTab(activeTab.id)`；`getCloseActiveContextSidePaneTab` 只在 workspace 可见且面板未收起时返回 active tab（[closeActiveContext.ts](../../../packages/ui/src/lib/closeActiveContext.ts) L1-L16；App L506-L531）。
- 结果/异常：未取消 → `CloseWindow`；Web stub → 不派发；关闭 active tab 的副作用见 `NAV-SHORTCUT-closeActiveContext`。
- 任务/场景：ND10/ND07 / SC-NAV-08。

### NAV-SHELL-sidebar-resize 侧栏宽度拖拽与键盘调整

- 入口：`role=separator` resize handle（`data-testid=resizable-handle`），仅侧栏可见时渲染（[WorkspaceShellLayout.tsx](../../../packages/ui/src/app-shell/WorkspaceShellLayout.tsx) L1645-L1667）。
- 行为：指针拖拽写 CSS 变量、释放时提交 state 并持久化；键盘 Left/Right ±16px、Home=min、End=max；最小 264px，最大容器 50%；无双击重置。
- 持久化：`zcode:workspace-shell:sidebar-width-px`；旧百分比 key 一次性迁移（L109-L195、L565-L591）。
- 异常：容器宽度不可用时不迁移；拖拽取消不持久化。
- 任务/场景：ND10/ND03 / SC-NAV-07。

### NAV-SHELL-auto-collapse 窗口变窄自动收起

- 行为：仅在 chat 主视图监听 window resize，300ms idle 后执行；conversation < 480px 先收起 side pane，再检查 < 360px 收起 sidebar；不监听 conversation 自身 ResizeObserver（[WorkspaceShellLayout.tsx](../../../packages/ui/src/app-shell/WorkspaceShellLayout.tsx) L453-L539）。
- 结果/异常：自动收起不写侧栏显隐持久化（本来也不持久化）；用户手动打开后窗口继续变窄会再次收起。
- 任务/场景：ND10 / SC-NAV-07。

### NAV-WORKSPACE-EMPTY-menu 空态 workspace 菜单

- 入口：draft composer header 的 workspace chip（[ChatEmptyState.tsx](../../../packages/ui/src/ChatEmptyState.tsx) L169-L264；[WorkspaceShellLayout.tsx](../../../packages/ui/src/app-shell/WorkspaceShellLayout.tsx) L1202-L1225）。
- 内容：项目搜索、当前项目/home、Open folder、Remote（`allowRemoteWorkspace && useRemoteConnectionEntryVisibility()`，后者恒 true）、Work outside project/detach、创建 scratch workspace。
- Callback：`onSelectWorkspace` → `handleStartDraftInWorkspaceInChat`；`onSelectConversationWorkspace` 先 resolve 目标并迁移草稿；`onOpenFolder` → `onOpenFolderFromWorkspaceMenu`；远程 → `onConnectRemote/onSelectRemoteProject/onCancelRemoteProject`。
- 异常：`allowOpenWorkspace=false` 隐藏/忽略打开入口；远端 dialog 失败显示真实错误。
- 任务/场景：ND09/ND11/ND44 / SC-NAV-13。

### NAV-HIDDEN-treemapping Treemapping 入口（hidden）

- 事实：`handleOpenTreemapping` 保留回调形状但只打 debug 日志，明确不创建 side-pane tab，避免 header 或旧入口绕过菜单隐藏（[useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts) L733-L750）。
- 结论：当前没有 Treemapping 侧栏入口；不要恢复。消息链路若仍调用该回调，结果是无 tab（当前行为）。
- 任务/场景：ND43 / SC-NAV-24（不可用分支）。

## 正式场景

场景是验收设计，不是现有测试。所有 `Status` 均为 `source-reviewed` 或 `planned`；本轮没有执行任何 UI/原生动作。

### SC-NAV-01 Command Center open, focus and close

- Keys covered: `openCommandCenter`。

- Setup: 已打开一个 workspace 且无设置覆盖；窗口可接收键盘；无录制态。
- Action:
  - `CmdOrCtrl+K`（mac 为 `⌘K`，Windows/Linux 为 `Ctrl+K`）：期望打开。
  - 再按一次同一键：期望关闭（toggle）。
  - `CmdOrCtrl+Shift+P`：打开；输入任意文本后按 `Esc`：关闭。
  - 点击侧栏 Command Center 按钮：打开（与快捷键共用状态）。
  - 在设置页覆盖时按 `CmdOrCtrl+K`：记录当前“状态切换但不可见”的行为，作为已知差异断言。
- Assertions: `isQuickPickOpen` 单点切换；打开后输入框获得焦点；关闭后 query/手动 scope/section 展开清空；搜索历史不清；打开不改变 activeTaskId/workspace；重复快捷键不叠加两个 dialog。
- Required evidence: [App.tsx](../../../packages/ui/src/App.tsx) L659-L661、L953-L972；[CommandCenterDialog.tsx](../../../packages/ui/src/command-center/CommandCenterDialog.tsx) L433-L552；[WorkspaceSidebar.tsx](../../../packages/ui/src/WorkspaceSidebar.tsx) L1270-L1284；[RootWorkspaceContent.tsx](../../../packages/ui/src/root/RootWorkspaceContent.tsx) L104-L160。
- Status: source-reviewed.

### SC-NAV-02 Command scope routing and quickpick command execution

- Keys covered: 无注册键直接映射；本场景覆盖非注册入口/共享行为。

- Setup: workspace 可见；准备 `allowOpenWorkspace` true/false、Office 开/关、Web/desktop 四种壳层；登录/未登录。
- Action: 逐项执行并参数化 17 个命令（见下方步骤）。
  - 打开 command center，切到 Commands tab，逐个执行：`new-task`, `open-workspace`, `suggested-settings`, `toggle-sidebar`, `toggle-terminal`, `toggle-preview`, `add-terminal-tab`, `add-browser-tab`, `add-review-tab`, `settings`, `switch-theme`, `skills-settings`, `mcp-settings`, `feedback`, `community`, `product-docs`, `logout`。
  - 对每项记录：是否存在（成员 push/filter）、是否 disabled、执行后 dialog 是否先关闭、调用到的 handler。
  - `allowOpenWorkspace=false` 时检查 `open-workspace` disabled 且不可执行。
  - Office 下检查 terminal/review 三项不存在；Web 下检查 browser 两项不存在。
  - 未登录检查 `logout` 不存在；`canOpenCommunity=false` 检查 `community` 不存在。
  - 制造 handler 抛错，检查 toast `quickPick.commandFailed`。
- Assertions: 每项只调用其 source 中的 handler；失败不恢复 dialog；不存在项不能通过键盘/搜索执行；搜索匹配标题+keywords；快捷 pill 只出现在 4 个命令。
- Required evidence: [quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L84-L287；[App.tsx](../../../packages/ui/src/App.tsx) L995-L1068；[CommandCenterDialog.tsx](../../../packages/ui/src/command-center/CommandCenterDialog.tsx) L182-L193、L500-L517、L621-L641、L806-L842。
- Status: source-reviewed.

### SC-NAV-03 Command Center conversation, file and history search

- Keys covered: 无注册键直接映射；本场景覆盖非注册入口/共享行为。

- Setup: 当前 workspace 有任务与文件；准备一个同路径不同 identity 的远端 workspace；文件索引可慢/可失败。
- Action:
  - 无查询时观察 recent changes（当前 task changeSummary，最多 3）、recent tasks（排除当前 task）、commands。
  - 输入 `#` 前缀查询会话；选择带 snippet 的行；再输入 `@` 前缀查询文件；选择文件。
  - 使用 scope tab 切换到 conversations/files；触发 “More”。
  - 清空 query 查看历史 chip、清除历史、展开/收起历史。
  - 让文件索引返回错误，观察 error 文案。
- Assertions: `#`/`@` 强制 scope；任务行去重 key = `identity||path:taskId`；snippet 去重保留多命中；任务选择发 highlight request 且 `onSelectTask` 传入原 workspace identity；文件选择只开 code viewer；查询上限 80/分区 3；历史按 workspaceKey 隔离、上限 20、空前缀不进历史；关闭后重新打开 history 仍在；失败不污染其他分区。
- Required evidence: [CommandCenterDialog.tsx](../../../packages/ui/src/command-center/CommandCenterDialog.tsx) L162-L238、L446-L598、L643-L707、L844-L950、L1034-L1068；[commandCenterSearchHistory.ts](../../../packages/ui/src/command-center/commandCenterSearchHistory.ts) L1-L80；[fetchWorkspaceFileEntries.ts](../../../packages/ui/src/workspace-file-search/fetchWorkspaceFileEntries.ts) L1-L30。
- Status: source-reviewed.

### SC-NAV-04 In-task find across conversation and file changes

- Keys covered: `findInTask`。

- Setup: 有长会话；存在 Git 变更；Office 开/关两套；设置页覆盖一次。
- Action:
  - `CmdOrCtrl+F` 打开；再次按检查焦点回到输入框；输入关键词；`ArrowUp/Down`、`Enter`、`Shift+Enter`。
  - 零命中时按键与按钮；切换 changes 范围；确认 Git 面板打开且 conversation 高亮清空；再切回。
  - Office 下检查范围切换按钮隐藏；`Esc`（chat placement）与关闭按钮。
  - 在设置页按 `CmdOrCtrl+F`：应先返回 workspace 再打开。
- Assertions: 打开不会自动关闭；命中计数来自会话视图；每次导航递增 requestId；单命中重复导航仍滚动；关闭清空两范围；changes 不覆盖 conversation 的高亮；只读时 changes 的 Git 打开被拒绝。
- Required evidence: [TaskFindDialog.tsx](../../../packages/ui/src/quickpick/TaskFindDialog.tsx) L49-L237、L340-L388；[conversationFindSearch.ts](../../../packages/ui/src/quickpick/conversationFindSearch.ts) L1-L59；[taskFindNavigationState.ts](../../../packages/ui/src/quickpick/taskFindNavigationState.ts) L1-L38；[App.tsx](../../../packages/ui/src/App.tsx) L602-L657、L1069-L1104；[workspaceVisibleCommand.ts](../../../packages/ui/src/lib/workspaceVisibleCommand.ts) L1-L18。
- Status: source-reviewed.

### SC-NAV-05 Adjacent conversation navigation boundaries

- Keys covered: `previousConversation`、`nextConversation`。

- Setup: 当前 workspace 至少 3 个可见任务；active 在中间/第一个/不在列表；设置页覆盖一次；模型重建一次。
- Action: 依次按 `CmdOrCtrl+Shift+[` 与 `CmdOrCtrl+Shift+]`，覆盖上述 active 位置与 gate。
- Assertions: previous/next 基于可见任务顺序（非历史栈）；active 不在列表时 previous=最后、next=null；首尾不环绕；无目标 no-op；设置覆盖时先返回 workspace；模型重建时 toast 且不切换；选择成功会清 unread 并更新 activeTaskId；远端任务按 identity 激活。
- Required evidence: [App.tsx](../../../packages/ui/src/App.tsx) L897-L940；[quickPickConversationNavigation.ts](../../../packages/ui/src/lib/quickPickConversationNavigation.ts) L14-L82；[useWorkspaceTaskNavigation.ts](../../../packages/ui/src/app-shell/useWorkspaceTaskNavigation.ts) L66-L198、L399-L407。
- Status: source-reviewed.

### SC-NAV-06 Task history back and forward with dynamic targets

- Keys covered: `navigateBack`、`navigateForward`。

- Setup: 依次访问 task A → Automations → task B → Plugin Store；删除 task A；打开设置页；触发模型重建。
- Action: `CmdOrCtrl+[` / `CmdOrCtrl+]` 多次；点击顶部浮层箭头；在 plugin-store 视图按后退。
- Assertions: 历史覆盖 task/automations/plugin-store；被删除 task 自动跳过并移除；耗尽 toast；Automations 恢复自动打开目标 tab；plugin-store 后退进入 manage-installed 插件设置；设置覆盖时先返回 workspace；模型重建期间按钮 disabled 且快捷键 toast；无历史时 handler 为 null 不 preventDefault。
- Required evidence: [useWorkspaceTaskNavigation.ts](../../../packages/ui/src/app-shell/useWorkspaceTaskNavigation.ts) L200-L407；[App.tsx](../../../packages/ui/src/App.tsx) L941-L972；[taskNavigationWorkspace.ts](../../../packages/ui/src/app-shell/taskNavigationWorkspace.ts) L1-L31；[DesktopTopOverlay.tsx](../../../packages/ui/src/DesktopTopOverlay.tsx) L163-L186。
- Status: source-reviewed.

### SC-NAV-07 Sidebar visibility, resize persistence and auto-collapse

- Keys covered: `toggleSidebar`、`toggle-sidebar`。

- Setup: desktop mac、Windows、Linux、Web 各一次；窗口可缩放；文件树可打开。
- Action:
  - `CmdOrCtrl+B` 收起/展开；点击顶部浮层按钮；quickpick `toggle-sidebar`；滚动条隐藏后检查 new task 入口。
  - 拖拽 resize handle、键盘 Left/Right/Home/End；重启 renderer 检查宽度；删除旧百分比 key 后检查迁移。
  - 窗口宽度缩到 conversation < 480 与 < 360；在设置页按快捷键。
  - Web 收起侧栏后寻找可见展开入口。
- Assertions: 显隐不持久化；宽度持久化并 clamp 264–50%；键盘步长 16；自动收起只在 window resize idle 后、chat 视图；Web 收起后无可见按钮（当前行为，需登记而不是修复）；设置覆盖时先返回 workspace。
- Required evidence: [useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts) L1240-L1242；[WorkspaceShellLayout.tsx](../../../packages/ui/src/app-shell/WorkspaceShellLayout.tsx) L104-L195、L453-L539、L609-L726、L1645-L1667；[DesktopTopOverlay.tsx](../../../packages/ui/src/DesktopTopOverlay.tsx) L78-L161。
- Status: source-reviewed.

### SC-NAV-08 Side pane toggle and close-active-context arbitration

- Keys covered: `toggleSidePane`、`closeActiveContext`。

- Setup: side pane 有多个不同 owner 的 tab；活动 workspace/session 与后台 owner 共存；设置页覆盖；Web 壳层。
- Action:
  - `CmdOrCtrl+Alt+B` 开关；header side-pane 按钮；`CmdOrCtrl+W`；在无可见 tab/面板已收起/设置页覆盖时按 `CmdOrCtrl+W`。
  - 关闭 terminal/browser/selection-side-chat tab；检查 recent closed 与重新打开。
- Assertions: toggle 不创建 tab；关闭优先关 active side-pane tab；否则关窗口；设置页按下落到关窗口；Web 的 Cmd+W 不进入应用链路；browser 关闭需 main 授权，失败保持；terminal 关闭释放 PTY；最近关闭仅内存上限 8；侧面板收起偏好按 owner（不跨重启）。
- Required evidence: [App.tsx](../../../packages/ui/src/App.tsx) L506-L537；[closeActiveContext.ts](../../../packages/ui/src/lib/closeActiveContext.ts) L1-L16；[Root.tsx](../../../packages/ui/src/Root.tsx) L626-L642；[useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts) L100-L125、L1244-L1274、L1395-L1558；[desktopCommandHandlers.ts](../../../packages/desktop/src/main/desktopCommandHandlers.ts) L514-L516。
- Status: source-reviewed.

### SC-NAV-09 Terminal toggles and quickpick terminal entries

- Keys covered: `toggleTerminal`、`toggle-terminal`、`add-terminal-tab`。

- Setup: workspace 可写/只读；Office 开/关；终端已打开多个 tab。
- Action: `CmdOrCtrl+J`；header 终端按钮；quickpick `toggle-terminal` 与 `add-terminal-tab`；Office 下重复全部动作。
- Assertions: 三个入口共用同一开关；只读 disabled/拒绝；Office 无 header 按钮/无 quickpick 项/快捷键打开被忽略（已打开不强制关闭）；关闭面板不杀 PTY；新建 tab 标题去重；显式关闭 tab 才释放 PTY。
- Required evidence: [WorkspaceTerminalToggleButton.tsx](../../../packages/ui/src/WorkspaceTerminalToggleButton.tsx) L14-L66；[useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts) L789-L820、L1228-L1238、L1395-L1425；[quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L133-L172、L281-L286。
- Status: source-reviewed.

### SC-NAV-10 Browser side pane entry points and unsupported shells

- Keys covered: `toggle-preview`、`add-browser-tab`。

- Setup: desktop 与 Web；supportsEmbeddedBrowser true/false；browser tab 已打开/被 suspend；Office 模式。
- Action: quickpick `toggle-preview`、`add-browser-tab`；消息中的链接 `open URL`；header 检查不存在浏览器按钮；Web 下试同名搜索。
- Assertions: desktop 创建/切换 browser tab 且展开面板；关闭 active browser 时收起；Web 两项不可见且 handler 不创建 side pane（`open URL` 走 `window.open`）；无 header 浏览器按钮；Office 不禁用 browser（当前行为）；suspended tab 激活会 `browserViewEnsureResident`。
- Required evidence: [quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L142-L184、L281-L286；[useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts) L381-L512、L1283-L1320；[WorkspaceHeaderActionSection.tsx](../../../packages/ui/src/WorkspaceHeaderSections/WorkspaceHeaderActionSection.tsx) L104-L124。
- Status: source-reviewed.

### SC-NAV-11 Theme switch across shortcut, quickpick and footer menu

- Keys covered: `switchTheme`、`switch-theme`。

- Setup: theme 依次为 system、zai-dark、zai-light；两个窗口；localStorage 可用/不可用。
- Action: `CmdOrCtrl+Shift+L`；quickpick `switch-theme`；footer 主题子菜单；重启 renderer；观察另一窗口。
- Assertions: 快捷键在解析后的 dark/light 间切换并规范化为 zai 变体；quickpick label/icon 与目标一致；footer 三选项；写 `zcode-theme`；跨窗口广播且无回环；设置页 Appearance 与入口一致；DESIGN 的 System/Light/Dark 语义被映射到 zai 主题。
- Required evidence: [App.tsx](../../../packages/ui/src/App.tsx) L687-L690；[useTheme.ts](../../../packages/ui/src/useTheme.ts) L17-L31、L85-L110；[store/index.ts](../../../packages/ui/src/store/index.ts) L236-L260、L433-L490；[WorkspaceSidebarFooter.tsx](../../../packages/ui/src/WorkspaceSidebarFooter.tsx) L254-L278；[settingsPageConfig.ts](../../../packages/ui/src/settings/settingsPageConfig.ts) L29-L36。
- Status: source-reviewed.

### SC-NAV-12 Settings entry channels and section intents

- Keys covered: `openSettings`、`suggested-settings`、`settings`、`skills-settings`、`mcp-settings`。

- Setup: 无设置 tab / 已有设置 tab / 设置页已打开；无 workspace / 有 workspace。
- Action: `CmdOrCtrl+,`；quickpick `settings` 与 `suggested-settings`；`skills-settings`；`mcp-settings`；footer 设置按钮；账户菜单用量项。
- Assertions: 只存在一个 settings tab；无 intent 时进上次分区；skills/mcp 写一次性 sessionStorage intent 并即时通知已打开设置页；settings 层覆盖时 workspace inert 但不卸载；返回 workspace 不重建 App；最后分区写 localStorage。
- Required evidence: [tabStore.ts](../../../packages/ui/src/store/tabStore.ts) L492-L504；[settingsNavigation.ts](../../../packages/ui/src/lib/settingsNavigation.ts) L1-L300；[App.tsx](../../../packages/ui/src/App.tsx) L1017-L1025；[RootWorkspaceContent.tsx](../../../packages/ui/src/root/RootWorkspaceContent.tsx) L104-L200。
- Status: source-reviewed.

### SC-NAV-13 Workspace open channels and fallback

- Keys covered: `openWorkspace`、`open-workspace`。

- Setup: allowOpenWorkspace true/false；supportsSettings true/false；preferDirectoryBrowser true/false；已知最近项目。
- Action: File 菜单 `CmdOrCtrl+O`；托盘；quickpick；空态 Open folder；项目 “+” → Open folder；deep link path；取消目录选择。
- Assertions: false 时所有入口忽略/disabled；系统选择或目录浏览器按壳层选择；取消无 tab；同路径激活已有 tab 并展开；不支持系统选择时落对话 workspace；不改 task/草稿；`onOpenWorkspacePath` 复用 handleSelectProject 语义。
- Required evidence: [useRootPlatformEffects.ts](../../../packages/ui/src/root/useRootPlatformEffects.ts) L156-L173；[useRootWorkspaceActions.ts](../../../packages/ui/src/root/useRootWorkspaceActions.ts) L439-L533；[WorkspaceSidebar.tsx](../../../packages/ui/src/WorkspaceSidebar.tsx) L1455-L1471；[ChatEmptyState.tsx](../../../packages/ui/src/ChatEmptyState.tsx) L169-L264。
- Status: source-reviewed.

### SC-NAV-14 New task channels and read-only gates

- Keys covered: `newTask`、`new-task`。

- Setup: 可写/只读 workspace；侧栏可见/收起；文件树打开；grouped/普通视图；无活动 workspace。
- Action: `CmdOrCtrl+N`（菜单）；托盘；侧栏 New task；workspace 行 New thread；顶部浮层；quickpick；read-only 下重复全部动作。
- Assertions: 所有入口落到草稿；read-only 全部拒绝且 tooltip/日志一致；无活动 workspace 显示错误；连续新建收起 side pane；桌面 continuous 重置 group/pane；grouped 使用对应 placement；不误停其他会话。
- Required evidence: [useRootWorkspaceActions.ts](../../../packages/ui/src/root/useRootWorkspaceActions.ts) L161-L287；[App.tsx](../../../packages/ui/src/App.tsx) L293-L336、L548-L555；[WorkspaceSidebar.tsx](../../../packages/ui/src/WorkspaceSidebar.tsx) L1250-L1269、L1100-L1120；[WorkspaceSidebarItem.tsx](../../../packages/ui/src/WorkspaceSidebarItem.tsx) L1095-L1110。
- Status: source-reviewed.

### SC-NAV-15 Desktop zoom channels and persistence

- Keys covered: `zoomIn`、`zoomOut`、`resetZoom`。

- Setup: 桌面三平台；level 在 -3、0、5；录制态；两个窗口。
- Action: View 菜单 Zoom In/Out/Actual Size；`CmdOrCtrl+=`、`-`、`0`；footer 缩放子菜单；切窗口焦点；重启应用。
- Assertions: enabled 状态与 level 边界一致；每次 ±1 档（1.1 因子）；持久化 `desktopZoomLevel`；广播到 renderer；Plus/`=` 双菜单项行为一致；录制态无 accelerator；Web 无此链路。
- Required evidence: [desktopApplicationMenu.ts](../../../packages/desktop/src/main/desktopApplicationMenu.ts) L101-L108、L204-L235；[desktopZoom.ts](../../../packages/desktop/src/main/desktopZoom.ts) L1-L18；[desktopCommandHandlers.ts](../../../packages/desktop/src/main/desktopCommandHandlers.ts) L529-L570；[main/index.ts](../../../packages/desktop/src/main/index.ts) L1489-L1520；[WorkspaceSidebarFooter.tsx](../../../packages/ui/src/WorkspaceSidebarFooter.tsx) L166-L200、L302-L335。
- Status: source-reviewed.

### SC-NAV-16 Composer send and newline under rebind and IME

- Keys covered: `composerSend`、`composerInsertNewline`。

- Setup: 中文 IME；空/非空输入；busy（submitDisabled）；反向投递开/关；`composerSend` 默认/改绑/清空；Shift+Enter 改绑。
- Action: 逐键执行 `Enter`、`Shift+Enter`、`Ctrl+Enter`、`Meta+Enter`、IME 组合中的 Enter、长按 Enter；再改绑后重复。
- Assertions: IME 组合不发送；newline 优先；`submitDisabled` 不提交；空输入规则不发送；改绑走后裸 Enter 换行；带修饰 Enter 在反向投递时交付（不被 scopedAction 抢先）；未命中时走原主链；发送成功才清编辑器。
- Required evidence: [LexicalChatInput.tsx](../../../packages/ui/src/LexicalChatInput.tsx) L510-L672；[composerShortcuts.ts](../../../packages/ui/src/shortcuts/composerShortcuts.ts) L1-L53；[bindings.ts](../../../packages/ui/src/shortcuts/bindings.ts) L39-L52。
- Status: source-reviewed.

### SC-NAV-17 Model, mode and thought shortcuts inside the composer

- Keys covered: `openModelMenu`、`cycleSessionMode`、`cycleThoughtLevel`。

- Setup: 有模型/模式/思考 options；无模型；工具栏 disabled/recoveryPending；焦点在输入框/在页面其他区域。
- Action: `Ctrl+M`、`Ctrl+Shift+M`、`Ctrl+T`；改绑后重复；触发 `defaultPrevented`、repeat、IME。
- Assertions: 三条命令只在 composer 工具条监听内消费；打开模型菜单不切换模型；模式循环排除 plan；thought 循环按 option 顺序；无 option/disabled 时 no-op；不影响发送键；mac 的系统 `Cmd+M` 保留。
- Required evidence: [toolbarShortcuts.ts](../../../packages/ui/src/v4/composer/toolbarShortcuts.ts) L40-L160；[V4ComposerToolbar.tsx](../../../packages/ui/src/v4/composer/V4ComposerToolbar.tsx) L980-L995；[V4ComposerModeControls.tsx](../../../packages/ui/src/v4/composer/V4ComposerModeControls.tsx) L60-L101；[conflicts.ts](../../../packages/ui/src/shortcuts/conflicts.ts) L55-L62。
- Status: source-reviewed.

### SC-NAV-18 Interface mode and onboarding shortcuts

- Keys covered: `toggleInterfaceMode`、`openOnboarding`。

- Setup: onboarding 可见/不可见；保存中/空闲；设置页快捷键列表；coding/office。
- Action: `CmdOrCtrl+Shift+U`；`CmdOrCtrl+Shift+O`；在输入框内重复；检查设置列表。
- Assertions: 模式切换阻止同一事件继续分发；界面入口按模式变化；onboarding 打开/关闭不错误标记首次完成；两条命令不在设置列表但保留冲突检测；保存中忽略。
- Required evidence: [OccupationOnboarding.tsx](../../../packages/ui/src/onboarding/OccupationOnboarding.tsx) L80-L160；[ShortcutSettingsSection.tsx](../../../packages/ui/src/settings/ShortcutSettingsSection.tsx) L56-L74；[store/index.ts](../../../packages/ui/src/store/index.ts) L245-L256；[shortcutCommands.ts](../../../packages/shared/src/shortcutCommands.ts) L98-L99。
- Status: source-reviewed.

### SC-NAV-19 Desktop application menu and tray routing

- Keys covered: 无注册键直接映射；本场景覆盖非注册入口/共享行为。

- Setup: macOS / Windows / Linux；production/Preview/test/development；焦点窗口存在/不存在；录制态。
- Action: 遍历 File/Edit/View/Window/Help/App 与 Windows 托盘全部可见项；改绑 menu 命令后重复；录制时检查 accelerator。
- Assertions: 平台/环境条件项正确出现；菜单项指向声明的 desktop command；无窗口 no-op；accelerator 来自覆盖表；显式空数组无 accelerator；录制态全部摘除；mac `Cmd+M` 不被覆盖；tray 先 show window 再执行。
- Required evidence: [desktopApplicationMenu.ts](../../../packages/desktop/src/main/desktopApplicationMenu.ts) L83-L382；[desktopTray.ts](../../../packages/desktop/src/main/desktopTray.ts) L15-L140；[desktopCommandHandlers.ts](../../../packages/desktop/src/main/desktopCommandHandlers.ts) L508-L620；[main/index.ts](../../../packages/desktop/src/main/index.ts) L1450-L1520、L2170-L2200。
- Status: source-reviewed.

### SC-NAV-20 Sidebar workspace rows, menus and section preferences

- Keys covered: 无注册键直接映射；本场景覆盖非注册入口/共享行为。

- Setup: 两个项目 + 一个 conversation workspace + 一个断连远端；运行中会话；Windows 保留设备名目录。
- Action: 展开/收起项目；点击行开草稿；行菜单 remove/reconnect/file tree/new thread/remote sync；项目 “+” 菜单；Conversations 区新对话；拖拽分区顺序；重启 renderer。
- Assertions: 展开走草稿而不是恢复历史；断连远端不能展开；remove 在运行中先确认，取消保持；closeTab 后释放 runtime 并失效 cache 但保留任务索引；重连中按钮 loading；分区顺序/展开偏好持久化；文件树覆盖不切 workspace。
- Required evidence: [WorkspaceSidebarItem.tsx](../../../packages/ui/src/WorkspaceSidebarItem.tsx) L288-L432、L476-L700、L740-L1130；[WorkspaceSidebar.tsx](../../../packages/ui/src/WorkspaceSidebar.tsx) L419-L458、L1356-L1624、L1629-L1678；[workspaceExpansionPreference.ts](../../../packages/ui/src/lib/workspaceExpansionPreference.ts) L1-L60；[sidebarPurposeSectionPreferences.ts](../../../packages/ui/src/lib/sidebarPurposeSectionPreferences.ts) L16-L126。
- Status: source-reviewed.

### SC-NAV-21 Sidebar task view, task rows and archived mode

- Keys covered: 无注册键直接映射；本场景覆盖非注册入口/共享行为。

- Setup: grouped/project/chronological 各有任务；pinned/archived/unread；只读 workspace；grouped 初次 hydrate。
- Action: 切一级视图；toggle-all；新建 group；视图选项排序；归档开关；任务行选择/重命名/置顶/归档/未读/Show more；重启 renderer。
- Assertions: 视图与排序持久化；hydrate 前不 prune 收起偏好；选择传 `expectedUnreadAt` 且清未读失败回滚；写动作只读拒绝；归档移出列表但保留历史；pin 乐观更新失败回滚；Show more 只增可见上限且随收起清理。
- Required evidence: [WorkspaceSidebar.tsx](../../../packages/ui/src/WorkspaceSidebar.tsx) L537-L633、L818-L936、L1002-L1213、L1363-L1401；[WorkspaceSidebarItem.tsx](../../../packages/ui/src/WorkspaceSidebarItem.tsx) L476-L700；[TaskList.tsx](../../../packages/ui/src/TaskList.tsx) L45-L70、L360-L470；[sidebarTaskPreferences.ts](../../../packages/ui/src/lib/sidebarTaskPreferences.ts) L12-L70。
- Status: source-reviewed.

### SC-NAV-22 Review tab quickpick command and Office gate

- Keys covered: `add-review-tab`。

- Setup: 有 Git 仓库；Git 已打开/未打开；Office/coding；只读。
- Action: quickpick `add-review-tab`；重复执行；Office 下搜索同名命令；只读下执行。
- Assertions: coding 下打开/激活而非 toggle；Office 下条目不存在；只读拒绝；不改变当前 task；Git 面板数据由 ND22 验证。
- Required evidence: [quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L185-L192、L281-L286；[useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts) L704-L738；[App.tsx](../../../packages/ui/src/App.tsx) L1036。
- Status: source-reviewed.

### SC-NAV-23 Auxiliary quickpick entries

- Keys covered: `feedback`、`community`、`product-docs`、`logout`。

- Setup: 登录/未登录；社区可开/不可开；desktop/Web；反馈 URL 可用/不可用。
- Action: quickpick `feedback`、`community`、`product-docs`、`logout`；未登录/未配置社区时搜索；登出确认/取消。
- Assertions: 条件项不存在而不是 disabled；feedback/community/docs 走平台公开端口（external/tab/desktop command），不在应用内伪造页面；logout 需确认，取消不退出；不发无关网络请求。
- Required evidence: [quickPickCommands.ts](../../../packages/ui/src/quickpick/quickPickCommands.ts) L230-L279；[App.tsx](../../../packages/ui/src/App.tsx) L662-L686、L974-L993、L1026-L1030；[WorkspaceSidebarFooter.tsx](../../../packages/ui/src/WorkspaceSidebarFooter.tsx) L336-L347；[loginEntryRetirement.test.ts](../../../packages/ui/test/loginEntryRetirement.test.ts) L49-L69；[productDocs.ts](../../../packages/ui/src/lib/productDocs.ts) L1-L3。
- Status: source-reviewed.

### SC-NAV-24 Web shell fallback and unavailable navigation commands

- Keys covered: 无注册键直接映射；本场景覆盖非注册入口/共享行为。

- Setup: Web（无桌面菜单/无 preload）；桌面 对照；录制态；可编辑焦点。
- Action: `Ctrl/Cmd+N`、`Ctrl/Cmd+O`、`Ctrl/Cmd+W`、`Ctrl/Cmd+=`、`Ctrl/Cmd+-`、`Ctrl/Cmd+0`；设置页尝试录制 menu 命令；搜索 treemapping/登录项；检查折叠 rail。
- Assertions: 仅 N/O 有固定兜底且不读生效表；W/缩放不进入应用命令（浏览器默认行为可能发生但不属于产品合同）；menu 命令不可录制；treemapping 回调不建 tab；无 login/quickpick 登录项；折叠 rail 不存在；冲突检测把 menu 默认键视为保留。
- Required evidence: [useRootPlatformEffects.ts](../../../packages/ui/src/root/useRootPlatformEffects.ts) L508-L543；[web/main.tsx](../../../packages/web/src/main.tsx) L295、L335；[ShortcutSettingsSection.tsx](../../../packages/ui/src/settings/ShortcutSettingsSection.tsx) L56-L63、L242-L269；[conflicts.ts](../../../packages/ui/src/shortcuts/conflicts.ts) L170-L189；[useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts) L733-L750；[loginEntryRetirement.test.ts](../../../packages/ui/test/loginEntryRetirement.test.ts) L49-L69。
- Status: source-reviewed.

## 已核实差异与缺口

1. **Settings 覆盖期间 Command Center 不可见但状态会切换**：`useAppKeyboard` 不检查 `isWorkspaceVisible`，`openCommandCenter`/`openSettings`/`switchTheme` 也没有 `runVisibleWorkspaceCommand`；底层 workspace 在设置页时是 `inert` + `opacity-0`（[RootWorkspaceContent.tsx](../../../packages/ui/src/root/RootWorkspaceContent.tsx) L104-L130）。只有 find/sidebar/terminal/side pane/prev/next/back/forward 经过 `runVisibleWorkspaceCommand`。
2. **全局快捷键不受弹层焦点抑制**：`useAppKeyboard` 只看 IME/repeat/recording 与可编辑目标上的纯 Shift 可打印键，没有 `defaultPrevented` 或 dialog/menu gate；原生版若要“弹窗内不触发”必须逐条作为新需求登记。
3. **Web 侧栏收起后无可见展开入口**：顶部浮层在 Web 不渲染 toggle，侧栏内的 `onToggleSidebar` 未使用，`WorkspaceSidebarCollapsedRail` 没有任何调用点；只剩 `Ctrl/Cmd+B`。
4. **侧栏 SSH 入口与 Treemapping 入口是隐藏/不可用状态**：SSH 触发块被注释，Treemapping 回调只打日志；quickpick `login` 已删除。不要恢复旧入口。
5. **`QUICK_PICK_SECTION_ORDER` 声明的 `chat` / `navigation` 分区当前没有命令**；Command Center 过滤空分组，这是当前有效状态。
6. **标题栏浏览器按钮不存在**：`onToggleBrowser` 只传到 `WorkspaceHeader` props，未接到 ActionSection；浏览器入口只有 quickpick/消息链路/side pane。
7. **task find 的“changes”范围会自动打开 Git**，即使当前 workspace 没有仓库风险；只读时被 `handleOpenGitIfWritable` 拒绝。
8. **快捷键/导航测试边界**：[loginEntryRetirement.test.ts](../../../packages/ui/test/loginEntryRetirement.test.ts) 覆盖 quickpick 登录/登出，本轮已通过直接 tsx 入口执行；它不在根 typecheck 的 UI include 或 desktop runner 的 suite 中。当前审阅范围未定位快捷键匹配/冲突/录制、Command Center、task find、侧栏的专属交互 fixture；触发符/注册集合/登录项测试不代替这些场景。
9. **Zoom 是 menu channel**：Web 没有分发且不可配置；`Ctrl/Cmd +/- / 0` 在 Web 上是否触发浏览器自身缩放不在产品合同内，不能把浏览器行为当作原版行为。
10. **主题**：DESIGN 的用户选择是 System/Light/Dark（Zai Light/Dark），实现在持久化前把 `light`/`dark` 规范化为 `zai-light`/`zai-dark`；快捷键/quickpick 与 footer 最终都落到相同的 store，不存在第二套主题 owner。

## 核实集合与数量

- **shortcutCommands：24**（`ShortcutCommandId` 类型 24 项与 `SHORTCUT_COMMANDS` 24 项一一对应；`window` 18、`menu` 6；`composer` 2 项均同时为 `window` 注册字段）。
  - window/global：openCommandCenter、openSettings、findInTask、toggleSidebar、switchTheme、toggleTerminal、toggleSidePane、previousConversation、nextConversation、navigateBack、navigateForward、openModelMenu、cycleSessionMode、cycleThoughtLevel、toggleInterfaceMode、openOnboarding。
  - window/composer：composerSend、composerInsertNewline。
  - menu：newTask、openWorkspace、closeActiveContext、zoomIn、zoomOut、resetZoom。
  - 每项独立 section 已给出入口、callback→handler、owner、结果/异常、持久化/cleanup、ND 任务与场景；`settings.shortcuts` 列表隐藏 `toggleInterfaceMode` 与 `openOnboarding` 但保留注册与冲突检测。
- **quickPickCommands：17**（`createQuickPickCommands` 的最大集合）。按分区：suggested 3、panels 6、configure 4、app 4；`chat`/`navigation` 0。条件项：`open-workspace`(allow)、`toggle-preview`(browser)、`add-browser-tab`(browser)、`toggle-terminal`/`add-terminal-tab`(supportsTerminal)、`add-review-tab`(supportsReview)、`community`(canOpenCommunity)、`logout`(login+handler)。
- **桌面菜单命令面板**：File 3 项、Edit 6 role、View 4 项（Zoom In 双 accelerator 项）、Window 1–3 项、Help 8–12 项（生产/测试/开发分支）、mac App 菜单约 7 项、Windows 托盘 8 项。
- **侧栏入口**：新建任务、Command Center、Automations、Plugin Store、一级视图 2、toggle-all、new group、视图选项、归档、项目 “+”、Conversations 区、项目行、项目行菜单、任务行动作、分区拖拽、footer 账户菜单、footer 设置、远控、文件树。
- **顶部浮层/标题栏/shell**：侧栏 toggle、new task、back/forward、Help 菜单、终端、侧面板、编辑器、Git、状态、分享、缺失的浏览器 toggle、resize handle、自动收起、close-active-context 事件。
- **场景：24**（SC-NAV-01…SC-NAV-24），全部带 Setup/Action/Assertions/Required evidence/Status；无 `passed`。

## 集中验证结果与未执行边界

本轮已执行 `pnpm typecheck`、`pnpm lint`、`node scripts/native-baseline/check.mjs`，以及通过正式 tsx 启动参数直接运行 `loginEntryRetirement.test.ts`。结果与完整断言范围见 [validation.md](validation.md)，不外推为 UI/原生导航通过。

- `pnpm knip` 未运行；未使用导出分析不属于 ND00 放行条件，本轮不删除 `WorkspaceSidebarCollapsedRail`、`applyWorkspaceTriggerSelection` 或 `onToggleBrowser` 等现存代码。
- 不得运行的伪命令：不存在的 `pnpm test:native`、不存在的统一 Go 测试脚本、不存在的导航 E2E runner。需要 UI 断言时应另建正式 fixture（ND48），并保持 `.mjs/.ps1` 临时脚本在系统临时目录、`finally` 清理。

## 本轮未执行

- 未运行应用、Electron/浏览器、真实键盘/IME、原生窗口、托盘、菜单 accelerator 或任何网络/用户数据操作。
- 未创建 Go 模块、MyGo view、原生测试或截图；未修改 `packages/**`、根工具链、Git 引用。
- 未新增/改变任何临时产物；本文以外的 ND00 文件由其他领域 owner 负责。
