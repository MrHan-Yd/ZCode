# ND00 工作台、侧栏、内容与浏览器方法账本

## 范围与证据口径

本账本以当前 `native/mygo`（`38014a7a`，产品源码同 4.1.3 / `f78689fd`）为准，覆盖：

- 工作台 pane 树、workbench group、左侧栏、会话 frame、底部终端 frame、右侧 side-pane 的布局、隐藏、切 scope、关闭与退出生命周期。
- `WorkspaceSidePaneTab` 全部 19 个 discriminant（[workspaceSidePane.ts](../../../packages/ui/src/lib/workspaceSidePane.ts)）。
- `CodeViewerSource` 全部 9 个 discriminant（[codeViewer.ts](../../../packages/ui/src/lib/codeViewer.ts)）。
- `browserCommandMethodSchema` 全部 49 个 method（[command-metadata.ts](../../../packages/shared/src/browser-use/command-metadata.ts)），记录真实 payload、执行/错误/取消/finalize owner，而不是只抄 enum。
- Preview 的全部格式、工具栏与显示交互，以及 plan/subagent/browser/workflow 等专业 pane。

只做只读源码审计与合同文档，不启动应用、不跑测试、不开浏览器、不访问网络、不读用户数据。源码与测试路径相对本文件目录，`../../../` 指向仓库根。**源码接线存在不等于本轮实测通过；本轮未逐体核实所有邻近测试的断言与覆盖，测试文件存在也不得写成 `passed`，实际已核实/未验证范围统一见 [validation.md](validation.md)。** 原生实现均为 `planned` / `missing-native-evidence` / `blocked:B01`（浏览器）/`blocked:B02`（Office、PDF、PPTX）/`blocked:B03`（Mermaid/公式）。B01–B03 未解决前，不得用截图、纯文本或源码视图替代浏览器/Office/PDF/PPTX 的原生等价能力。

状态按 [README](README.md) 四维记录：原版实现 `implemented` / `conditional` / `hidden` / `unavailable`；原生 `planned` / `missing-native-evidence` / `blocked:Bxx`；验证 `source-reviewed` / `planned` / `passed` / `failed` / `blocked`；场景裁剪 `accepted` / `undefined` / `pruned`。本文件所有场景状态为 `planned`，即合同设计经过源码核对，不表示已执行。

## 唯一所有者与事件顺序

```text
用户菜单/快捷键/消息链接
  └─ useAppPanels / workbenchGroupStore / paneLayoutStore（客户端布局、tab 壳、焦点、折叠态）
       └─ services / platform 公开端口
            └─ 单窗口 Host attachment
                 ├─ Main：BrowserGuestManager（逻辑 tab、guest、CDP、录制、tab 生命周期）
                 ├─ services.terminalService（PTY 真 owner）
                 └─ file/media/pdf 服务（真实字节读取）
       └─ CLI/runtime：session、work、workflow run/journal（业务权威）
            └─ 只读投影 → pane 渲染 → 关闭/取消/清理
```

- 隔离 key 恒为 `workspaceIdentity?.trim() || workspacePath`；路径只用于文件、cwd、Git 与展示。
- 桌面 `desktop-continuous` 与手机 `web-remote-replayable` 共用业务 owner；workbench group guard 是 `clientMode !== web-remote-replayable`，Desktop及普通Web continuous可启用，不能误写所有Web禁用。
- `close pane`、`hide pane`、`stop run`、`quit` 分别建模：普通readonly/detail关view只释放lease；**selection-side-chat关tab会closeSession，side terminal关tab会release PTY，bottom最后tab手关只收起**；隐藏/切scope不等于stop。Automations/Plugin Store卸载bottom Terminal是另外当前资源终点。
- side-pane tab壳与Main logical tab是两层：`browser-use` renderer id=`browser-use:${tabId}`，human renderer id直接作Main attach key（不是两者一概不同）。×/批量关闭须Main authority；`handleToggleBrowser`直接helper删除是单独接线差异。迟到visibility不得重建closed shell，不能把ready重复幂等外推为所有迟到ready无复活。
- 本轮开工已执行freshness，native/mygo与origin/native/mygo同步，ahead main 1 / behind 0；按[根AGENTS](../../../AGENTS.md)和[DESIGN](../../../DESIGN.md)静态调查。所有原生与ND01资格仍`planned/blocked`，B01–B03不放行；typecheck/lint和测试由主agent集中验证，本文件不代报passed。

## G-WB 工作台 pane、group、侧栏与底部终端布局

来源：[WorkspaceShellLayout.tsx](../../../packages/ui/src/app-shell/WorkspaceShellLayout.tsx)、[paneLayoutTree.ts](../../../packages/ui/src/v4/paneLayoutTree.ts)、[paneLayoutStore.ts](../../../packages/ui/src/v4/paneLayoutStore.ts)、[paneLayoutPersistence.ts](../../../packages/ui/src/v4/paneLayoutPersistence.ts)、[workbenchGroupStore.ts](../../../packages/ui/src/v4/workbenchGroupStore.ts)、[workbenchSessionPlacement.ts](../../../packages/ui/src/v4/workbenchSessionPlacement.ts)、[WorkbenchSplitDivider.tsx](../../../packages/ui/src/v4/WorkbenchSplitDivider.tsx)、[AnimatedTerminalPanel.tsx](../../../packages/ui/src/app-shell/AnimatedTerminalPanel.tsx)。

```text
DesktopWindowFrame
└─ workspace shell（CSS 变量驱动，非外层 RRP）
   ├─ sidebar panel 264px 起，min 264 / max 50%，4px 拖动热区
   └─ content（min-w 320）
      ├─ header（draft/task variant）
      └─ body panel group（conversation-column | browser）
         ├─ conversation column（min 35%，右侧 pane 打开时默认 52%）
         │  ├─ conversation panel（min 35%，独立 frame + WorkspaceHeader）
         │  └─ terminal panel（仅 chat 视图；min 140 / max 50%，默认收起）
         └─ side pane panel（min 240 / max 65%，默认 45%，默认收起）
```

| 行为                 | 当前合同                                                                                                                                                                                                                                                    | 证据 / 任务      |
| -------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------- |
| pane 树              | 二叉分割，叶子上限 `MAX_WORKBENCH_PANES = 4`；`primary` 固定 `workspace-main` 且不可关；split ratio clamp `[0.25, 0.75]`；关闭叶子后父节点塌缩为兄弟；焦点 pane 不存在时回 primary。                                                                        | ND10             |
| pane 绑定            | `{ workspaceScope, sessionId }`，draft 为 `sessionId: null`，首发 createSession 后原地绑定；`readOnly` 用于子代理 child；关 pane 不停止 session，只是退订视图。                                                                                             | ND10、ND20       |
| workbench group      | `group-<n>`；`activeGroupId` 单值、`sessionIndex` 按 `workspaceKey::sessionId`；桌面持久化到 `zcode-v4-session-workbench-groups:v1`；`web-remote-replayable` 禁用并清空内存，不读写 localStorage；旧 readonly/invalid binding 在 sanitize 时丢弃。          | ND10、ND45       |
| 分屏落点             | context-menu 与 drag 共用解析：同 session 已分组→聚焦 group；已在 pane→聚焦；达 4 pane→blocked；有 active group→split group；draft owns layout→split draft；否则 create/promote group。drag 模式禁止 `focus-*` 结果，不能把已开 session 拖成重复 pane。     | ND10             |
| 拖拽语义             | session/tab drag cancel 不提交；`WorkbenchSplitDivider` 的 `onPointerUp` 与 `onPointerCancel` 都走 `endDrag → onCommitRatio`，即 split 分隔条 cancel 仍提交最终 ratio。左侧栏 resize 有独立 cancel 分支。原生需保留实际差异，不能把所有 cancel 都写成回滚。 | ND10             |
| 布局恢复             | `zcode-v4-pane-layout:v2`；仅 renderer reload 恢复（`isRendererReloadNavigation`），冷启动回单 primary；v1 仅当 workspaceKey 是可信本地绝对路径时迁移；损坏整体丢弃；恢复出的 session 绑定带 `restoredUnvalidated`，经 sessions-index 确认后清除或塌缩。    | ND10、ND46       |
| 左侧栏               | 默认 264px，min 264，max 容器 50%；宽度写 `zcode:workspace-shell:sidebar-width-px`；键盘 Left/Right 16px、Home/End；旧 RRP 比例只读迁移。                                                                                                                   | ND09             |
| 底部终端 frame       | 只在 `workspaceMainView === "chat"` 渲染；Automations / Plugin Store 视图不渲染该 frame（对应 Terminal 组件卸载，PTY 随 `TerminalSession` 普通 cleanup dispose）。终端首次打开后才挂载，之后收起只隐藏不卸载。                                              | ND10、ND23       |
| 右侧 side pane frame | 与 Browser Guest Host 解耦；收起/宽度过渡期间保持挂载；截图 surface 可临时展开承载层；resize handle 仅在可见时存在，4px 透明热区 + 2px `foreground-subtlest/50` 指示线。                                                                                    | ND10、ND28       |
| 自动收起             | 用户改变窗口尺寸后，conversation < 480px 自动收起右侧 pane，< 360px 自动收起左侧栏；resize idle 300ms 后执行，不监听 conversation 自身 ResizeObserver。                                                                                                     | ND10             |
| 工作台视图           | `chat` / `automations` / `plugin-store` 三态；后两者复用主区，不卸载 Side Pane Guest Host；header 仅 chat 视图渲染 task/draft header。                                                                                                                      | ND30、ND40、ND34 |
| 取消/收尾            | 关闭 pane/group 只释放视图 lease；被关闭的 focused pane 落有效目标；group 解散和 primary 关闭不擅自提升 child；stop/quit 走各自 runtime 生命周期。                                                                                                          | ND10、ND46       |

## G-SP side-pane tab 壳、显隐与 scope

来源：[workspaceSidePane.ts](../../../packages/ui/src/lib/workspaceSidePane.ts)、[useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts)、[taskSidePaneMemory.ts](../../../packages/ui/src/lib/taskSidePaneMemory.ts)、[AnimatedSidePanePanel.tsx](../../../packages/ui/src/app-shell/AnimatedSidePanePanel.tsx)、[SidePaneTabOverview.tsx](../../../packages/ui/src/app-shell/SidePaneTabOverview.tsx)、[SidePaneTabTrigger.tsx](../../../packages/ui/src/app-shell/SidePaneTabTrigger.tsx)、[sidePaneLayout.ts](../../../packages/ui/src/app-shell/sidePaneLayout.ts)。

| 行为            | 当前合同                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| --------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 存储            | 模块级 `Map`，按 workspace key 隔离，最多 50 个 key（LRU）；**不写 localStorage**，只跨 task/workspace 切换与 renderer HMR 存活，应用重启丢失。`activeGitSourceId`、`browserUrls`、折叠偏好同表；`browserUrl` 仅旧状态读取。                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| 折叠偏好        | 按 `ownerTaskId ?? "__draft__"` 记录；没有偏好时“有可见 tab 就展开、无 tab 就收起”；只有关闭后无可见 tab 才强制收起，不覆盖用户主动收起。                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| 可见范围        | `getVisibleSidePaneTabs(tabs, {workspaceKey, ownerTaskId})`：`git` / `developer-tools` / `treemapping` 为 workspace 全局；`browser-use` 按 `sessionId`；`subagent-*` / `bash-output` 按 `rootSessionId`；`selection-side-chat` / `plan-detail` / `workflow-run` / `workflow-actor-session` / `workflow-workspace` / `workflow-artifact` 按 `parentSessionId`。**`workflow-directory` 不在这份 parent 列表**，该 overload 落到 `ownerTaskId` 分支；另一个 `(state, parentSessionId)` overload 则明确按 parent。两套判据不能写成完全相同（bug-candidate）。                                                                                                                                                                                                                                             |
| 打开            | 普通入口 `revealSidePaneForCurrentOwner()` 记当前owner展开偏好；workflow run/directory/actor/workspace/artifact正常开只 `setIsSidePaneCollapsed(false)`，replaceRunId不改折叠，HTML直开显式parent owner不记旧当前owner偏好。`stampSidePaneTabsOwnership`只给未带owner的tab冻结scope；`commitSidePaneState`先canonical ref再setState避免batch IPC丢更新。                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| 激活            | 点击 tab → `setActiveSidePaneTab`；suspended browser/browser-use 先调 `browserViewEnsureResident`（human 的 remote 兜底与 attach 同源，browser-use 不兜底）；从外部打开会滚到可视区；scope 切换按 preferred tab → 原 active → 最后一个可见 tab 解析。                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| tab 排序/溢出   | tab 最小宽 60px、gap 4px、可横滚；156px→60px 收缩后仍溢出才显示横向滚动与两侧 mask；新增 `+` 按钮在未溢出时跟随末尾，溢出后固定右侧。                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| 关闭当前        | browser/browser-use 必须先 `browserViewCloseTab` 成功，失败保留壳；selection side chat 先关闭 runtime；terminal 释放 registry；其余仅删壳。**`handleToggleBrowser` 走 `toggleBrowserSidePane`，不经过 authority 批量关闭路径**；tab × 与关闭其他/全部才走 authority，这是当前接线差异。                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| 关闭其他 / 全部 | `handleCloseOtherSidePaneTabs` / `handleCloseAllSidePaneTabs` 实际用 `isSidePaneTabVisibleForParent`（parent overload）：parent 类型按 parent、`browser-use` 按 session、`subagent-*`/`bash-output` 按 root；**普通 tab（browser/code-viewer/terminal/git/developer-tools/whiteboard/model-trajectory/treemapping）在该 helper 恒为 true**，不筛 owner/workspace，因此弱于 strip 的 `getVisibleSidePaneTabs({workspaceKey,ownerTaskId})`；内部 `closeVisibleOtherSidePaneTabs`/`closeVisibleSidePaneTabs` 也复用 parent overload，可能关闭其它 owner 普通 tab，记录 bug-candidate，不能说只关 strip 可见项。browser Promise.all任一失败不提交后续批量UI删除，但Main已成功关闭的个别tab可能已发权威通知，所以不是全批原子回滚。terminal/selection逐项cleanup，仍有隐藏其它parent tabs时state不必null。 |
| 最近关闭 / 总览 | 最近关闭最多 8 条，**排除 `selection-side-chat` 与 `browser-use`**；总览 Popover 支持搜索（标题、类型、各 tab 的搜索 hint、会话/run/artifact id），可激活/关闭打开 tab、重开最近关闭；相对时间每分钟刷新。                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| 重开            | `restoreSidePaneTab` 复用原 tab 结构；browser 重开生成新 `id` 并剥离 `residency` / `residencyGeneration`；Office 模式下 terminal/git 不可重开；browser-use/selection 不会进入最近关闭，因此不可重开。                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| 隐藏 ≠ 关闭     | 折叠只隐藏 frame；`shouldMountSidePaneContent` 在存在 `browser` / `browser-use` / `bash-output` 时保持内容挂载；不收 guest、不杀 PTY、不删 tab；没有可见 tab 时渲染 Open Tab launcher。                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| scope 转移      | 切 workspace 前把旧 key 写入内存再恢复新 key；同 workspace 切 task 共用同一份 side pane 状态；active tab 按 owner 记忆。                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| 陈旧事件        | browser-use visibility 只选择已存在且 scope/generation 完全一致的壳；main 已关闭的 tab 不被迟到 visible 事件复活；Main close 通知按 workspaceKey 路由，即使已切走也清理对应内存壳。                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |

## G-TERM 终端资源、自然退出与 quit

来源：[terminalPanelState.ts](../../../packages/ui/src/terminal/terminalPanelState.ts)、[Terminal.tsx](../../../packages/ui/src/Terminal.tsx)、[AnimatedTerminalPanel.tsx](../../../packages/ui/src/app-shell/AnimatedTerminalPanel.tsx)、[SidePaneTerminalPane.tsx](../../../packages/ui/src/SidePaneTerminalPane.tsx)、[sidePaneTerminalSessionRegistry.ts](../../../packages/ui/src/terminal/sidePaneTerminalSessionRegistry.ts)、[TerminalSession.tsx](../../../packages/ui/src/terminal/TerminalSession.tsx)、[terminalService.ts](../../../packages/services/src/terminal/terminalService.ts)。

```text
底部终端（per workspace shell）
  open/首次展开 → createWorkspaceTerminalState（懒创建 PTY）
  + / close tab → 多 tab 时 closeTerminalSession（释放该 PTY）
  最后一个 tab 的关闭按钮 → onClose()：只收起面板并保活 session
  workspace tab 从 openWorkspaceKeys 移除 → 回收该 workspace 的所有 PTY
  PTY 自然 exit（多 tab）→ 删除对应 session/tab
  PTY 自然 exit（最后 tab）→ 删 session+workspace；仅当前 workspace 才收起面板
  quit → 拒绝新输入 → attachment 解除 → terminalService.disposeAll / Host 子进程退出

side-pane terminal（模块级 registry，key = tab.id）
  挂载 → persistentKey 创建 xterm+PTY 并入 registry
  组件卸载（切 task/workspace）→ detachDom，仅移出 DOM，不 dispose
  显式关闭 tab / 关闭其他 / 全部 → registry.release：杀 PTY、dispose xterm、释放订阅、移除 hostEl
  workspace tab 真正关闭 → releaseByPredicate(workspaceKey 不在 openWorkspaceKeys)
  PTY 自然 exit → 无 onExit，只写 “terminal exited” 提示，tab 保留到用户关闭
  quit → Host disposeAll 兜底
```

| 行为              | 当前合同                                                                                                                                                                |
| ----------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 底部终端 tab 编号 | 每个 workspace 现有 session 的 `index` 最小空位；关闭 2 后新建回到 2，不单调递增。                                                                                      |
| 最后 tab 关闭例外 | `getTerminalSessionCloseAction` 返回 `close-panel`：只收面板，不 dispose；这是源码事实，不能被统一“关闭即 kill”替代。                                                   |
| 多 tab 关闭       | `close-session`：移除 descriptor、杀该 PTY、焦点落到前一个/首个剩余 tab。                                                                                               |
| 自然 exit         | 多 tab → 自动删 tab；当前 workspace 最后 tab → 删记录并收面板；非当前 workspace 最后 tab → 只删记录，不关当前面板。                                                     |
| side registry     | module `Map` 无容量淘汰；每个 tab 一个独立 PTY；`release` 抛错只 warn，不阻断批量关闭，残留由 Host `disposeAll` 兜底；不用 side pane 的 LRU UI memory 推断 PTY 已回收。 |
| 后台 Bash         | `bash-output` 是普通 side-pane tab，渲染 work 输出并可刷新/打开 code viewer；关闭只关闭视图，不终止后台 work；停止由 runtime `cancelBackgroundWork` 独立入口执行。      |
| 停止 run          | 与关闭 pane/终端无关；stop 通过会话命令按 expected execution 精确停止。                                                                                                 |
| quit              | 真正退出才释放 PTY/guest；关闭窗口到托盘、重载 renderer、切 workspace 都不应执行该分支。                                                                                |

## G-BROWSER browser-use 命令执行、取消与 finalize

来源：[command-metadata.ts](../../../packages/shared/src/browser-use/command-metadata.ts)、[commands.ts](../../../packages/shared/src/browser-use/commands.ts)、[result.ts](../../../packages/shared/src/browser-use/result.ts)、[backend.ts](../../../packages/shared/src/browser-use/backend.ts)、[browserGuestManager.ts](../../../packages/desktop/src/main/browserView/browserGuestManager.ts)、[browserCommandExecutor.ts](../../../packages/desktop/src/main/browserView/browserCommandExecutor.ts)、[browserCommandInteractionHandlers.ts](../../../packages/desktop/src/main/browserView/browserCommandInteractionHandlers.ts)、[browserCommandPageHandlers.ts](../../../packages/desktop/src/main/browserView/browserCommandPageHandlers.ts)、[browserPlaywrightExecutor.ts](../../../packages/desktop/src/main/browserView/browserPlaywrightExecutor.ts)、[browserPlaywrightLocatorExecutor.ts](../../../packages/desktop/src/main/browserView/browserPlaywrightLocatorExecutor.ts)。

```text
agent browser tool
  → BrowserControlPort.execute(BrowserCommand, context)
      context: { workspaceKey, sessionId, tabId?, requestId, clientMode,
                 browserId, browserGeneration, windowId, turnId? }
  → Host → main BrowserGuestManager.execute
      ├─ 同 requestId 已在执行 → duplicate_request_id（不重入）
      ├─ cancelRequest / turnEnded / closeSession：生命周期控制，先于普通命令
      ├─ list / listUserTabs / nameSession / visibility / viewport / recording /
      │  activateTab / claimTab / newTab / finalizeTabs / getDialog / close /
      │  finalize / mark* / playwrightWaitForTimeout / handleDialog / download
      ├─ screenshot：透明 surface prepare + renderer ACK + in-flight/abandoned 上限
      ├─ playwright：action executor 或 locator executor
      └─ page executor executeBrowserCommandOnView（CDP Input/Runtime）
  → BrowserCommandResult { ok, state|snapshot|image|tabs|userTabs|tab|value|element|
                            dialog|recording|error, meta, elapsedMs }
  → main ready/visibility/residency 事件 → renderer 壳（background 只挂载不抢焦点）
```

- 逻辑 tab 由 main 按 `windowId + workspaceKey + remoteSessionId + sessionId + browserId + browserGeneration` 隔离；`tabId` 缺省表示该 scope 的活动 tab。陈旧 generation 不会自动漂移到新连接。
- 错误码固定为 `backend_unavailable` / `capability_unsupported` / `duplicate_request_id` / `ref_not_found` / `navigation_blocked` / `timeout` / `renderer_unreachable` / `cancelled` / `execution_error`。可产生副作用的命令带 `sideEffect: none|uncertain`。
- 取消：`cancelRequest`按requestId+sameScope abort，未知返回cancelled=false；`turnEnded`取消同scope/turn请求及录制，**保active/handoff tab，deliverable/user-origin release控制，CDP idle detach**；`closeSession`取消同scope请求/录制、releaseToUser但view仍绑原session、清active/default/name/visibility，**不是销毁guest/所有tab**。AbortSignal/AbortError→cancelled，timeout→timeout；已dispatch副作用uncertain，不能因本地Promise取消宣称页面未动作。
- finalize：`finalize` / `finalizeTabs` / `markDeliverable` / `markHandoff` 只改 tab lifecycle（`active|deliverable|handoff`），不是清理白名单；未列出的 tab 不会被关闭。`close` 才真正关闭并留 tombstone。
- tab ownership：human tab 初始 `origin=user`、`claimable=true`；`listUserTabs` 只返回可认领且有真实 URL（非空、非 `about:blank`）的用户 tab；`claimTab` 要求同 window/workspace/remote/session，claim 后归当前 scope 并激活；`releaseToUser` 可回到用户 tab。
- 录制：main 持异步 job，`recordingStart` 同 tab 只能一个运行中；`recordingStatus` / `recordingCancel` 按 recordingId + scope + tab 匹配；输出路径必须 workspace 相对、以 `.webm` 结尾、不得含 `..`/绝对路径；Host materialize 后改写为 workspace path。
- 执行器可用性按 backend（源码事实）：Desktop IAB guest 的 `executeBrowserCommandOnView` 未实现 `fill` / `waitFor` / `capabilities`，落到 `capability_unsupported`；该路径的 `fill` 可用 `playwright` locator `fill`，等待可用 `playwright` wait/locator 或 `playwrightWaitForTimeout`。CLI managed headless CDP adapter（[index.ts](../../../apps/zcode-cli/packages/adapters/src/browser/index.ts)、[page-command.ts](../../../apps/zcode-cli/packages/adapters/src/browser/page-command.ts)）实现了 `fill` / `waitFor`，但显式把 `capabilities` 归为 unsupported；backend 能力描述来自 runtime discovery。不得把某一 backend 的支持或不支持写成全部桌面/native 已支持。
- 浏览器在原生版整体`planned; blocked:B01`；ND01未放行。HTML直开、DOM picker、截图/录制不得静态图/纯文本替代；recording start/status/cancel与tab finalize/close/session/quit分开，UI隐藏不终止录制需正式fixture。

### G-BROWSER-HOST 实际宿主接线与 residency gate

来源：[Main index](../../../packages/desktop/src/main/index.ts) `runBrowserCommandOnView`（348–456构造与462–537执行）、[desktopHostProcess](../../../packages/desktop/src/main/desktopHostProcess.ts) `BrowserExecuteRequest`分派、[host bridge](../../../packages/desktop/src/host/browserControlMainBridge.ts)、[renderer bridge](../../../packages/desktop/src/renderer/src/desktopBrowserPlatformBridge.ts)、[desktopBrowserViewIpc](../../../packages/desktop/src/main/desktopBrowserViewIpc.ts)、[policy](../../../packages/desktop/src/main/browserView/browserTabResidencyPolicy.ts)、[coordinator](../../../packages/desktop/src/main/browserView/browserTabResidencyCoordinator.ts)。所有49method继承本节owner/persist/cleanup及SC-PANE-04，Browser pane继承SC-PANE-02/03/21。

```text
Agent command → scoped Host bridge.execute → BrowserExecuteRequest
 → desktopHostProcess.handler（缺失→backend_unavailable）
 → Main runBrowserCommandOnView → BrowserGuestManager.execute/executeInScope
 → manager分支 或 executeBrowserCommandOnView → interaction/page/Playwright
 → BrowserExecuteResult(requestId) → Host promise（entry identity guard）
Renderer attach/close/report/ensure/restore → IPlatformService → IPC sender Window
 → manager校验window/workspace/remote/session/generation（不接受renderer猜owner）
```

- Host与Main分别拒正在运行的duplicate requestId，旧timer/finally只删自己的entry；bridge默认30s，Playwright按budget+2s、fixed wait按timeout+2s；超时发同scope反向cancel，副作用可能uncertain。handleResult迟到丢弃、dispose结算所有pending不悬空。录制completed仅recordingStatus.outputPath请求才经[materializer](../../../packages/desktop/src/host/browserRecordingArtifactMaterializer.ts)copy到workspace/remote；无outputPath剥临时artifact，不把Main临时路径泄给用户。
- Main `registerPlatformIpcHandlers → registerDesktopBrowserIpcHandlers`接attach/detach/updateViewport/close/report/suspendReady/ensureResident/restore/screenshotReady；BrowserWindow由event.sender决定，guestId正safe整数、viewport/schema严格校验，zoom读真实window。Main ready/close/visibility/viewport/operation回调带origin workspace/remote/session/browser generation/tab；设置覆盖不取消订阅，UI匹配才reveal。
- **当前constructor明确不注入recoveryStore**，完整退出清空browser shell/pageState；BrowserTabRecoveryStore/pageState API存在是兼容源码，不是当前跨进程恢复可达。restoreTabs无store返回空；renderer-memory URL和guest替换cachedURL恢复与磁盘pageState不是同owner。
- **数量策略为每window 32 logical tab超限真关闭**：`selectBrowserTabLimitVictim → closeTabForLimit → closeTabDurably`，不是旧idle suspend仅卸guest保shell。visible/selected/restoring/suspend-pending/operation/capture/audible/media/loading/download受保护；preferred/currentTask本身不豁免，最老activity/selection/open顺序选择eligible。正常hide只live-background，不制造新suspended。
- suspended/restoring/suspend-ready/ready ACK的旧兼容分支仍记录，用合成已有状态测generation递增、bootstrap Main独占、failRestore回suspended并拒迟到attach；**不得恢复旧auto-suspend/pageState功能**。current real close在可选store remove完成后留tombstone、abort录制、清download waiters、detach/disposeguest、通知UI；没有store时没有磁盘恢复写删副作用。Main真正window closed调`closeWindow(win.id)`；cookie/cache仍属于`persist:zcode-embedded-browser` partition，与tab壳清空不同。
- human导航是UnifiedBrowserView直接webview load/back/forward/reload，Agent才上述Host命令；human viewport via settingService update（resize200ms合IO、mode/zoom立即、unmount flush），Agent固定1280×720/API/popup不写人类偏好。plugin启停`browser-use@zcode-plugins-official`是Agent catalog gate，shell embedded capability是人类入口gate；`fill/waitFor/capabilities`自身unsupported不由可用Playwright子action/discovery descriptor补成implemented。
- screenshot prepared surface ACK只为合成/尺寸，不改focus；cancel可留未物理完成CDP capture，逻辑屏障释放与abandoned硬上限分别核验，不能说立即取消Chromium全部工作。recording注入[createElectronBrowserWebmRecorder](../../../packages/desktop/src/main/browserView/electronBrowserWebmRecorder.ts)，不是PNG序列；隐藏保录制，turn/session/tab/window终点abort+cleanup。

## G-PREVIEW Preview source 路由与共享读取

来源：[PreviewPane.tsx](../../../packages/ui/src/PreviewPane.tsx)、[previewPaneContent.tsx](../../../packages/ui/src/previewPaneContent.tsx)、[previewPaneImageContent.tsx](../../../packages/ui/src/previewPaneImageContent.tsx)、[previewPaneMediaContent.tsx](../../../packages/ui/src/previewPaneMediaContent.tsx)、[previewPanePdfContent.tsx](../../../packages/ui/src/previewPanePdfContent.tsx)、[previewPanePptxContent.tsx](../../../packages/ui/src/previewPanePptxContent.tsx)、[previewPaneOfficeContent.tsx](../../../packages/ui/src/previewPaneOfficeContent.tsx)、[officeFilePreview.ts](../../../packages/ui/src/lib/officeFilePreview.ts)、[codeViewer.ts](../../../packages/ui/src/lib/codeViewer.ts)、[animatedSidePanePanelModel.ts](../../../packages/ui/src/app-shell/animatedSidePanePanelModel.ts)。

| 行为          | 当前合同                                                                                                                                                                                                                                                                                                                                                                                                 |
| ------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| tab 复用 key  | `sourceKey` 含 workspace scope（identity 或 path）；`file`+`.pptx` 与 `pptx` 归一为 `pptx`；`file`+媒体扩展名与 `media` 归一为 `media`；`patch`/`multi-file-diff` 把内容 hash 纳入 key；`text` 仅在有 `path` 时生成 key；无 key 每次新 tab。                                                                                                                                                             |
| 路由优先级    | `patch` → `multi-file-diff` → `text`（markdown/svg/code）→ `image` → `media` → `pdf` → `file` 且 Office kind → `pptx` → 普通文件文本；`file` 会先探测 image/pdf/office/pptx/media 变体。                                                                                                                                                                                                                 |
| 真实 producer | 文件树只产 `image` / `media` / `file`；助手代码评论产 `code-review`；工具调用产 `text` / `patch` / `image` / `file`；`pdf` / `pptx` 主要由 `file` 在 Preview 内部 resolve；`multi-file-diff` 当前只有 union/renderer/key 消费，**没有找到构造入口**（compat，不新增入口）。9 个渲染分支 ≠ 9 个外部入口。                                                                                                 |
| 文件读取      | 文本一次 `readTextFile`，上限 `FILE_VIEWER_MAX_TEXT_BYTES = 256 KiB`；`truncated` → “文件过大”且不拼接分块；binary/empty/missing 各有独立文案；remote 走对应 workspace service，不按活动 workspace 盲读。                                                                                                                                                                                                |
| diff          | `patch` 用 `PatchFallbackContent`；`multi-file-diff` 用共享 `DiffViewer`（before/after，并非 N 文件列表）；能从 diff 定位原文件时显示“打开源文件预览”，保留 workspace identity/remote scope。                                                                                                                                                                                                            |
| code review   | `code-review` 把 review anchor 作为顶部评论卡 + 行区间 focus；禁用行选择/gutter 评论入口；review 内不读 composer 评论 store。                                                                                                                                                                                                                                                                            |
| 图片          | `fileService.readMediaPreview` → base64 data URL；棋盘背景；`@2x/@3x` 文件名按物理倍率折算 CSS 像素；`max-w/max-h full`；SVG 预览 `fit-to-container`。当前没有缩放/全屏控件，不能写成已有缩放能力。                                                                                                                                                                                                      |
| 媒体          | `mediaPreviewService.prepare({path,expectedKind})` 返回授权 URL/previewId 或 bytes；原生 `<video controls playsInline>` / `<audio controls>`；preload metadata；错误码 3/4 → unsupported，其余 load failed；重试只续租一次（500ms 节拍非 ACK）；metadata/播放态恢复；关闭 revoke URL、release previewId、按 generation 丢弃旧结果。`renderHeavyContent=false` 不保证折叠后持续播放或跨 body 保播放位置。 |
| PDF           | `pdf`/`.pdf` → `react-pdf` + pdf.js worker；≤2 MiB 全量读，否则按 256 KiB `readFileRange`；页码输入/前后页/缩放锚点/text layer/链接；无全文查找/保存导出入口，不新增。unmount 会 `abort` rangeTransport，但底层已发 RPC 没有 AbortSignal 取消证明。B02 阻断，不能降为文本。                                                                                                                              |
| PPTX          | `pptx`/`.pptx` → `readPptxPreviewData`，上限 64 MiB；`usePptxFileWatch` watch 父目录并按 changedPath 过滤（Windows drive/UNC 归一大小写），`reloadGeneration` 触发重读；slide 缩略图/页码/缩放/链接/元素引用导航（fingerprint + requestId）；只读无编辑；B02 阻断。                                                                                                                                      |
| Office        | `.xlsx/.xlsm/.xls` → excel；`.docx` → docx；`.doc` → legacy doc；通过 `PreviewPaneOfficeContent` 与浏览器/JS 排版；DOCX 保留 section/page/header/footer/footnote，Excel 多 sheet 键盘导航且只读；外部/危险 link 净化；B02 阻断。                                                                                                                                                                         |
| 工具栏        | 面包屑（workspace 根相对路径，长路径滚到末尾，左右 mask）；diff 的“打开源文件预览”；更多菜单：markdown 预览/源码、SVG 预览/源码、自动换行、复制绝对/相对路径；打开编辑器（无可用编辑器或远端无目标时 disabled）。                                                                                                                                                                                        |
| 重内容 gate   | 只有可见、active tab 且可见内联宽度 ≥96px 才渲染重内容；窗口 resize settling 期间媒体保持挂载（避免退出原生全屏）；隐藏/窄条时保留滚动高度占位，不丢 source/file/tab state。                                                                                                                                                                                                                             |
| 格式特例      | `.md` 与 `text.language=markdown` 有 Markdown 预览；`.markdown` 顶部会显示可切换，但 `EXTENSION_TO_LANGUAGE` 无该键（落到 log），正文仍是代码视图（bug-candidate，不据此宣称 Markdown 渲染已支持）。`.svg` 的 file source 不走 image，而读 text 走 SVG 预览/源码。                                                                                                                                       |
| 只读边界      | PreviewPane 不提供编辑/保存；MyGo 有编辑器不等于原版文件预览可写。                                                                                                                                                                                                                                                                                                                                       |

## G-WF 工作流 pane 的 journal/投影规则

来源：[workspaceSidePane.ts](../../../packages/ui/src/lib/workspaceSidePane.ts)、[WorkflowRunSidePane.tsx](../../../packages/ui/src/app-shell/WorkflowRunSidePane.tsx)、[WorkflowRunDirectorySidePane.tsx](../../../packages/ui/src/app-shell/WorkflowRunDirectorySidePane.tsx)、[WorkflowActorSessionSidePane.tsx](../../../packages/ui/src/app-shell/WorkflowActorSessionSidePane.tsx)、[WorkflowWorkspaceSidePane.tsx](../../../packages/ui/src/app-shell/WorkflowWorkspaceSidePane.tsx)、[WorkflowArtifactSidePane.tsx](../../../packages/ui/src/app-shell/WorkflowArtifactSidePane.tsx)、[workflow-runs.ts](../../../packages/shared/src/zcode-protocol-v4/workflow-runs.ts)。

| 规则              | 当前合同                                                                                                                                                                                                                                                                                                                                                                   |
| ----------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 身份              | run = `(workspace, parentSessionId, runId)`；目录 = `(workspace, parentSessionId)`；actor = 再加 `siteId@ordinal`；脚本 transcript = `(workspace, parentSessionId, runId)`；artifact = 再加 `artifactId`（**不含 version**）。重复点击幂等聚焦。                                                                                                                           |
| 无 GC             | `workflow-run` / `workflow-directory` / `workflow-actor-session` / `workflow-workspace` / `workflow-artifact` 都**没有**自动回收，不要添加。                                                                                                                                                                                                                               |
| 8-run 淘汰        | `WORKFLOW_RUNS_LIMITS.maxRuns = 8` 只淘汰实时投影；详情读 **journal**，已淘汰 run 的日志仍完整。淘汰只让实时叠加态消失并显示“已不在实时跟踪范围”，不得关 tab。                                                                                                                                                                                                             |
| 父对话 edit/retry | 不关闭已打开详情；最多导致工具调用行离窗、静态图不可画，降级空态即可。                                                                                                                                                                                                                                                                                                     |
| 目录              | 页脚行打开一条对话的 run 目录；tab 不冻结名单，目录每次挂载按 `parentSessionId` 重读一页 journal；当前一页无 cursor，不能写成无限翻页。                                                                                                                                                                                                                                    |
| actor             | 一个 actor 实例一条真实持久会话；未启动时 `actorSessionId` 可缺席，面板按槽位自愈；`notStarted` 时整棵嵌套 SessionPane 不挂载，不产生失败订阅。独立类型，不能并入 subagent 的 child 回收。                                                                                                                                                                                 |
| 脚本 transcript   | 每次打开重算 `focusPhaseId`；同一 run 从不同站点开都是同一 tab；卡片来自 journal 回放，不是重新执行脚本。                                                                                                                                                                                                                                                                  |
| 产物              | 用户面artifact.\*不等于RunSettlement.artifact顶层return。发布字节钉store，run淘汰/父edit不删；version不进key、用户content旧版不被新发抢回。strict text/html+local embedded直browser，失败fallback。非preset按version读byte，preset item API不带version，不能据stepper宣称旧版条目回放（见G-ARTIFACT）。                                                                    |
| 动作              | `handleCancel → cancelBackgroundWork {workId:runId}`；`handleResume → resumeWorkflowRun`须resumable+dynamicWorkflowEnabled，配置`amendWorkflowRunSettings`还须isWorkflowRunConfigurable；灰度关只藏执行动作、既有详情保留。ACK rejection由reasonCode展示、runStatus变化清旧拒绝；accepted等successor进投影才replaceRunId，已关noop/same-run不删自身/已开合并，保折叠偏好。 |
| 问题行            | pending question 在 run 详情/阶段中展示；回答仍走父会话 interaction 合同，不在 pane 里自造回答通道。                                                                                                                                                                                                                                                                       |

## G-SUB 子代理、选择侧聊与计划 pane

来源：[SubagentSessionSidePane.tsx](../../../packages/ui/src/app-shell/SubagentSessionSidePane.tsx)、[SubagentDirectorySidePane.tsx](../../../packages/ui/src/app-shell/SubagentDirectorySidePane.tsx)、[SelectionSideChatPane.tsx](../../../packages/ui/src/app-shell/SelectionSideChatPane.tsx)、[PlanDetailSidePane.tsx](../../../packages/ui/src/app-shell/PlanDetailSidePane.tsx)、[selectionSideChatRuntime.ts](../../../packages/ui/src/lib/selectionSideChatRuntime.ts)、[SessionPane.tsx](../../../packages/ui/src/v4/SessionPane.tsx)。

| 规则                | 当前合同                                                                                                                                                                                                                                                              |
| ------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| subagent-session    | 复用 `SessionPane`（`readOnly`）打开 child session；按 `(workspace, rootSessionId, childSessionId)` 稳定 id；`lastActiveSubagentTabByRootRef` 记忆每个 root 的活动 tab。                                                                                              |
| subagent 回收       | `syncSubagentSessionSidePaneTabs` 只删除当前 root+parent 下 child 不在 valid 集合的 `subagent-session`；这是投影清理，不进入最近关闭；活动 tab 被删时优先落到同 root 的目录，否则前一/最后一个。                                                                      |
| subagent-directory  | 按 `(workspace, root, parent)` 一个目录 tab；列出 running + ended 子代理；行内打开 child（只读）。                                                                                                                                                                    |
| actor 隔离          | `workflow-actor-session` 不在此回收集合；复用它会被每次 subagent 投影更新误删。                                                                                                                                                                                       |
| selection-side-chat | `(workspace, parent, child)` 稳定 id；`ordinal` 按同 workspace+parent 最小空位；`replacesChildSessionId` 由宿主先原子删旧 tab 再开新；关闭时调 `closeSelectionSideChatRuntime` 并 `closeSession`（不是 purge 历史）；父 session 删除/归档时关闭其所有 selection tab。 |
| 启动入口            | 选择工具提示/运行时请求桥；`+` 菜单只在有 `activeTaskId` 时提供侧聊；没有主 SessionPane 控制器时只 warn，不自行拼远程身份；裸 launcher 每次新建 child，带 reference 且非 forceNew 才复用当前 active child。                                                           |
| plan-detail         | 按 `(workspace, parent, toolCallId)` 一个 tab；`markdown` 只是打开时 fallback，实时正文从父 conversation projection 的 plan row 读；再次点击刷新 fallback；打开详情不是接受 plan/ExitPlanMode。                                                                       |

## Side-pane 注册项（19）

### PANE-bash-output Background bash output

- Registry: sidePaneTypes; key: bash-output; task: ND23; scenario: SC-PANE-20.
- Key: `bash-output`.
- 入口/动作与参数: 后台 Bash 工具行/徽标打开输出；参数 `workspacePath`、`workspaceIdentity?`、`remoteSessionId?`、`rootSessionId`、`sessionId`、`workId`、`title`；id 由 workspace+remote+root+session+work 组成。
- callback→owner: `handleOpenBackgroundBash` → `openBackgroundBashSidePane` → `BackgroundBashOutputSidePane`（visible 时 handshake + 完成后 1s 轮询，暂停跟随不停止轮询，全文开 code viewer）；owner 是 CLI work 事件。
- scope/guard: 可见性按 `rootSessionId`；id 幂等复用；关闭 pane 不终止 work；停止走 `cancelBackgroundWork`。
- 结果/异常: 输出缺失/查询失败显示 pane 内状态；不改变 work 状态；上滚暂停只冻结显示。
- persist/cleanup: tab 在 workspace 内存；关闭只删壳并 disposed/clearTimer，不取消已发 IO。
- Evidence/status: [BackgroundBashOutputSidePane.tsx](../../../packages/ui/src/app-shell/BackgroundBashOutputSidePane.tsx)、[useBackgroundBashOutput.ts](../../../packages/ui/src/hooks/useBackgroundBashOutput.ts)；fixture 需合成 work 事件。原版 implemented；原生 planned；验证 source-reviewed；场景 accepted。

### PANE-browser Human browser

- Registry: sidePaneTypes; key: browser; task: ND28; scenario: SC-PANE-02.
- Key: `browser`.
- 入口/动作与参数: `+` 菜单 Browser、header 浏览器切换、消息/分享/HTML 产物 URL、webview popup；参数 `tabId`（`browser:<uuid>`）、`initialUrl`、`ownerTaskId`、`workspaceKey`、`remoteSessionId`（创建时冻结）、`agentOpened`、`residency*`。工具栏：后退/前进/刷新/地址栏/响应式 viewport/zoom/元素选择器/更多（外部打开、DevTools）。
- callback→owner: `handleOpenBrowserTab` / `handleOpenBrowserUrl` / `handleToggleBrowser` → `openBrowserSidePane` / `openOrActivateBrowserSidePaneByUrl` / `toggleBrowserSidePane` → `HumanBrowserView` → `UnifiedBrowserView`（webview）+ main guest。人类 viewport 偏好写 settings；agent 固定 1280×720 不读该偏好。
- scope/guard: `supportsEmbeddedBrowser`（Desktop）才提供入口；Web 退化为 `window.open`；同 URL share/HTML 产物复用已有 tab；非当前 owner 只后台挂载；`agentOpened` popup 不继承人类显示偏好；blank tab 可延迟 guest，restoring 不抢先 `initialUrl` 导航。
- 结果/异常: 新 tab/复用并激活；导航被 main 校验；关闭 desktop 必须先 `browserViewCloseTab`，失败保留壳；suspend 只卸载 webview，tab 保留；迟到 visibility 不得复活已关 tab；toggle 路径当前不经过 authority（见 G-SP）。
- persist/cleanup: URL/favicon 写 workspace 内存 `browserUrls`；tab 不写 localStorage；重开最近关闭产生新 id 并丢弃 residency；residency suspend/restore/ready ACK 由 main 与 renderer 协同；设置覆盖不取消 Main lifecycle 订阅。
- Evidence/status: [useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts)、[AnimatedSidePanePanel.tsx](../../../packages/ui/src/app-shell/AnimatedSidePanePanel.tsx)、[EmbeddedBrowserPaneParts.tsx](../../../packages/ui/src/EmbeddedBrowserPaneParts.tsx)、[UnifiedBrowserView.tsx](../../../packages/ui/src/browser-use/UnifiedBrowserView.tsx)、[browserGuestManager.ts](../../../packages/desktop/src/main/browserView/browserGuestManager.ts)；fixture 需本地合成 URL/弹窗/下载。原版 conditional（Desktop）；原生 blocked:B01；验证 source-reviewed；场景 accepted。

### PANE-browser-use Agent browser view

- Registry: sidePaneTypes; key: browser-use; task: ND28; scenario: SC-PANE-03.
- Key: `browser-use`.
- 入口/动作与参数: 无人类菜单；main 对 agent IAB tab 发 ready 事件时创建；参数 `sessionId`、main `tabId`、`browserId`、`browserGeneration`、`residencyGeneration`、`remoteSessionId`、`title/favicon`。视图可被用户接管浏览。
- callback→owner: `platform.onBrowserViewReady` → `applyBrowserUseSidePaneEvent` → `openBrowserUseSidePane`；visibility 走 `applyBrowserUseSidePaneVisibilityEvent`（只选择已有壳）；operation 走 `markBrowserUseSidePaneTabOperation`（5s UI 指示 + resize baseline 版本）；suspend/restore 走 `applyBrowserTabResidencyEvent`。owner 是 main guest。
- scope/guard: `tab.sessionId === sidePaneOwnerId` 才前台展示；workspace+remote+session 全匹配才 reveal；后台事件只挂载不抢焦点；`browserId/generation` 不匹配不写。
- 结果/异常: ready 幂等按 `tabId`；`residency = suspended/suspend-pending` 时不挂 guest，suspended 壳在卸载后回 `browserViewSuspendReady`；迟到 visible 不重建已关 tab；不是 recent closed 可重开项。
- persist/cleanup: tab 在 workspace 内存；关闭只经 main authority（不兜底 remote）；guest 销毁由 main，renderer 只跟 residency 事件。
- Evidence/status: [workspaceSidePane.ts](../../../packages/ui/src/lib/workspaceSidePane.ts)、[AnimatedSidePanePanel.tsx](../../../packages/ui/src/app-shell/AnimatedSidePanePanel.tsx)、[BrowserUseSidePaneContent.tsx](../../../packages/ui/src/browser-use/BrowserUseSidePaneContent.tsx)；fixture 需 agent 命令序列。原版 conditional；原生 blocked:B01；验证 source-reviewed；场景 accepted。

### PANE-code-viewer Code and file viewer

- Registry: sidePaneTypes; key: code-viewer; task: ND24; scenario: SC-PANE-07.
- Key: `code-viewer`.
- 入口/动作与参数: 消息文件链接、文件树、工具预览、diff 源文件、评论定位、批量生成产物；参数 `source: CodeViewerSource`、`sourceKey`、`ownerTaskId`。工具栏见 G-PREVIEW。
- callback→owner: `handleOpenCodeViewer` → `openCodeViewerSidePane`（同 `sourceKey`+owner 复用并换最新 source）；批量 `openCodeViewerSidePanes` 去重后按 `activeIndex` 激活；owner 是 UI 只读 source + file/media/pdf 服务的字节。
- scope/guard: sourceKey workspace-scoped；远端按 `workspaceIdentity/remoteSessionId` 选文件服务；无 path 的 text 每次新 tab；Preview 只读。
- 结果/异常: 重复点击刷新 source 不丢其它 pane；文件缺失/过大/二进制/空/图片/媒体/pdf/pptx 错误各有状态；diff 的“打开源文件预览”需可推导路径。
- persist/cleanup: source 保存在内存 tab；不写盘；隐藏/窄条不渲染重内容但保留 source/滚动；关闭/workspace tab 关闭只删壳或随内存淘汰。
- Evidence/status: [workspaceSidePane.ts](../../../packages/ui/src/lib/workspaceSidePane.ts)、[PreviewPane.tsx](../../../packages/ui/src/PreviewPane.tsx)、[previewPaneContent.tsx](../../../packages/ui/src/previewPaneContent.tsx)；fixture 需各类型合成文件。原版 implemented；原生 planned（pdf/pptx/office 受 B02）；验证 source-reviewed；场景 accepted。

### PANE-developer-tools Developer tools

- Registry: sidePaneTypes; key: developer-tools; task: ND43; scenario: SC-PANE-19.
- Key: `developer-tools`.
- 入口/动作与参数: `+` 菜单与空态 launcher 在 `useDeveloperToolsVisibility()` 为真时显示；固定 id `developer-tools`，无参数。
- callback→owner: `handleOpenDeveloperTools` → `activateDeveloperToolsSidePane` → `DeveloperToolsPane`（`enabled = 面板可见且为 active tab`）；数据来自现有请求/诊断服务，pane 不写业务。
- scope/guard: workspace全局；visibility偏好读localStorage `zcode:developer-tools:enabled` / `zcode:token-debug:enabled`；**null无项与`0/false/off/no`禁用，空字符串仍启用**，SSR/无storage false。visibility hook轮询+focus/storage更新；数据enabled=active+visible且task非空，`useSessionDebug.readSessionDebug`完成后1s poll不重叠，两个开关不是同一事实。
- 结果/异常: 单 tab；关闭只删壳；非 active 时不抓取/刷新敏感数据；网络逆序显示，raw details 不默认曝光。
- persist/cleanup: 偏好为本地设置；tab 内存；关闭不删除历史日志。
- Evidence/status: [developerToolsPreference.ts](../../../packages/ui/src/lib/developerToolsPreference.ts)、[AnimatedSidePanePanel.tsx](../../../packages/ui/src/app-shell/AnimatedSidePanePanel.tsx)、[DeveloperToolsPane.tsx](../../../packages/ui/src/DeveloperToolsPane.tsx)；原版 conditional；原生 planned；验证 source-reviewed；场景 accepted。

### PANE-git Git review

- Registry: sidePaneTypes; key: git; task: ND22; scenario: SC-PANE-06.
- Key: `git`.
- 入口/动作与参数: header Git 切换、`+` 菜单 Review（非 Office 且没有 git tab）、Git 浮层/文件变更查找；固定 id `git`；`activeGitSourceId`（如 unstaged）。pane 支持 source 切换、diff 展开、stage/unstage/discard、AI commit、graph。
- callback→owner: `handleToggleGit` / `handleOpenGit` → `toggleGitSidePane` / `activateGitSidePane` → `GitPane`；Git 事实由 `useGitRepository`/Git 服务，UI 不写仓库。文件变更 Find 用 `handleOpenGit` 确保打开，不复用 toggle 误关。
- scope/guard: workspace 全局 tab；Office 不能新开但既有 git tab 保留；只读 workspace 时相关动作由 Git 服务拒绝；last-turn/staged/unstaged 是不同数据集。
- 结果/异常: 打开/聚焦/关闭；刷新失败、不可写、discard 取消、空仓等由现有 Git 状态呈现，不伪造成功；discard 需显式确认。
- persist/cleanup: `activeGitSourceId` 写 workspace 内存；tab 不落盘；关闭只删壳，不重启 Git 进程。
- Evidence/status: [useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts)、[AnimatedSidePanePanel.tsx](../../../packages/ui/src/app-shell/AnimatedSidePanePanel.tsx)、[GitPane.tsx](../../../packages/ui/src/GitPane.tsx)、[gitPaneFileActions.test.ts](../../../packages/ui/test/gitPaneFileActions.test.ts)（本轮已执行文件动作 guard 的局部断言，范围见 validation）；fixture 需合成 Git 仓库。原版 implemented；原生 planned；验证 source-reviewed；场景 accepted。

### PANE-model-trajectory Model trajectory

- Registry: sidePaneTypes; key: model-trajectory; task: ND43; scenario: SC-PANE-18.
- Key: `model-trajectory`.
- 入口/动作与参数: 任务右键菜单 / header 任务菜单“查看模型轨迹”；`requestOpen({taskId, workspaceKey, title})` 经单例桥；tab id `model-trajectory:<taskId>`；pane 支持分类/全部展开、搜索与命中导航、刷新、打开源目录。
- callback→owner: `useModelTrajectoryStore.requestOpen` → `useModelTrajectoryOpenBridge`（按 workspaceKey 匹配）→ `handleOpenModelTrajectory` → `openModelTrajectorySidePane` → `ModelTrajectoryPane`；数据 owner 是 model-io/trajectory 服务。
- scope/guard: 每 task 一个 tab；请求按发起 workspace 消费，不串到其它 workspace；无 task 不打开；`handleOpenModelTrajectory` 本身不校验 taskId 以外 gate。
- 结果/异常: 重复请求幂等聚焦；缺失/错误轨迹显示空/错误态；刷新有 requestVersion/stale guard；不混同请求日志。
- persist/cleanup: tab 在 workspace 内存；pane 关闭回调删 tab；不改轨迹数据；expanded/search 仅 UI。
- Evidence/status: [modelTrajectoryStore.ts](../../../packages/ui/src/store/modelTrajectoryStore.ts)、[useModelTrajectoryOpenBridge.ts](../../../packages/ui/src/hooks/useModelTrajectoryOpenBridge.ts)、[ModelTrajectoryPane.tsx](../../../packages/ui/src/ModelTrajectoryPane.tsx)；原版 implemented；原生 planned；验证 source-reviewed；场景 accepted。

### PANE-plan-detail Plan detail

- Registry: sidePaneTypes; key: plan-detail; task: ND16; scenario: SC-PANE-14.
- Key: `plan-detail`.
- 入口/动作与参数: 计划工具/ExitPlanMode 卡片打开（非空 Markdown + callback）；参数 `parentSessionId`、`toolCallId`、`markdown` fallback、`planFilePath?`；tab id 含 workspace/parent/toolCall。
- callback→owner: `handleOpenPlanDetail` → `openPlanDetailSidePane` → `PlanDetailSidePane`（acquire 父 lease，只订目标 tool row；liveMarkdown 优先，frozen markdown 兜底）；可打开 markdown/文件链接。
- scope/guard: 按 parent 收窄；同一 toolCall 幂等；再次点击刷新 fallback；打开详情不是接受 plan。
- 结果/异常: plan row 缺失且行离窗时显示 last/fallback；链接打开仍走 workspace scope；unmount 释放 lease。
- persist/cleanup: tab 内存；关闭删壳并 release lease。
- Evidence/status: [workspaceSidePane.ts](../../../packages/ui/src/lib/workspaceSidePane.ts)、[PlanDetailSidePane.tsx](../../../packages/ui/src/app-shell/PlanDetailSidePane.tsx)；原版 implemented；原生 planned；验证 source-reviewed；场景 accepted。

### PANE-selection-side-chat Selection side chat

- Registry: sidePaneTypes; key: selection-side-chat; task: ND19; scenario: SC-PANE-13.
- Key: `selection-side-chat`.
- 入口/动作与参数: 选择工具提示加入侧聊、`+` 菜单侧聊（需 activeTaskId）、运行时请求；参数 `parentSessionId`、`childSessionId`、`ordinal`、`replacesChildSessionId?`、workspace/identity/remote。
- callback→owner: `requestSelectionSideChatOpen` / `SessionPane` controller → `handleOpenSelectionSideChat` → `openSelectionSideChatPane` → `SelectionSideChatPane`（可写嵌套 SessionPane）；child 由 `createSelectionSideSession` 创建并复用父配置。
- scope/guard: 按 workspace+parent+child 幂等；ordinal 取最小空位；跨 workspace 不串；pending 只在途去重；关闭 runtime + `closeSession`；父 session 删除/归档时清理其 selection tabs。
- 结果/异常: stale child 仅在确认不存在时由宿主原子替换；child 不存在时 `onUnavailable` 关闭 tab；无 controller 只 warn，不手拼协议。
- persist/cleanup: tab 内存；关闭 runtime + 删壳；不是物理 purge。
- Evidence/status: [workspaceSidePane.ts](../../../packages/ui/src/lib/workspaceSidePane.ts)、[selectionSideChatRuntime.ts](../../../packages/ui/src/lib/selectionSideChatRuntime.ts)、[SelectionSideChatPane.tsx](../../../packages/ui/src/app-shell/SelectionSideChatPane.tsx)、[SessionPane.tsx](../../../packages/ui/src/v4/SessionPane.tsx)；原版 implemented；原生 planned；验证 source-reviewed；场景 accepted。

### PANE-subagent-directory Subagent directory

- Registry: sidePaneTypes; key: subagent-directory; task: ND20; scenario: SC-PANE-12.
- Key: `subagent-directory`.
- 入口/动作与参数: 父会话子代理目录入口；参数 `rootSessionId`、`parentSessionId`、workspace/identity/remote；tab id 含 workspace/root/parent。
- callback→owner: `handleOpenSubagentDirectory` → `openSubagentDirectorySidePane` → `SubagentDirectorySidePane`（running + ended 列表）；行内打开 child。
- scope/guard: 按 rootSessionId 可见；每 root+parent 一个目录；打开 child 走 `onOpenSubagentSession`；目录数据由会话投影/query 持有。
- 结果/异常: 投影未就绪显示加载/空态；结束 child 仍可读；不伪造历史。
- persist/cleanup: tab 内存；关闭删壳；不参与 subagent child 回收。
- Evidence/status: [workspaceSidePane.ts](../../../packages/ui/src/lib/workspaceSidePane.ts)、[SubagentDirectorySidePane.tsx](../../../packages/ui/src/app-shell/SubagentDirectorySidePane.tsx)；原版 implemented；原生 planned；验证 source-reviewed；场景 accepted。

### PANE-subagent-session Subagent session

- Registry: sidePaneTypes; key: subagent-session; task: ND20; scenario: SC-PANE-12.
- Key: `subagent-session`.
- 入口/动作与参数: 子代理行/目录/主会话侧开；参数 `rootSessionId`、`parentSessionId`、`childSessionId`、`subagentType`、`title`；id 含 workspace/root/child。
- callback→owner: `handleOpenSubagentSession` → `openSubagentSessionSidePane`（复用 title）→ `SubagentSessionSidePane` → 只读 `SessionPane`；`lastActiveSubagentTabByRootRef` 记活动 tab。
- scope/guard: 按 root 可见；child 应为当前有效子会话；`syncSubagentSessionSidePaneTabs` 删除不在 validChild 集合的 tab（不记最近关闭）。
- 结果/异常: 重复打开幂等；无效 child 被投影清理；活动 tab 消失时回目录/相邻 tab。
- persist/cleanup: tab 内存；关闭删壳；child 运行归 CLI，不因关 pane 停止。
- Evidence/status: [workspaceSidePane.ts](../../../packages/ui/src/lib/workspaceSidePane.ts)、[SubagentSessionSidePane.tsx](../../../packages/ui/src/app-shell/SubagentSessionSidePane.tsx)；原版 implemented；原生 planned；验证 source-reviewed；场景 accepted。

### PANE-terminal Side terminal

- Registry: sidePaneTypes; key: terminal; task: ND23; scenario: SC-PANE-10.
- Key: `terminal`.
- 入口/动作与参数: `+` 菜单/空态 launcher Terminal（非 Office）；每次新建 `terminal:<uuid>`，参数 `title`、`cwd`（workspaceAbsPath）、`remoteSessionId`。
- callback→owner: `handleOpenTerminalTab` → `openTerminalSidePane` → `SidePaneTerminalPane` → `TerminalSession persistentKey=tab.id`；PTY owner 是 `terminalService`，xterm+PTY+订阅常驻模块 registry。
- scope/guard: 非 Office；side terminal 不进底部 terminal registry；切 workspace 仅 detach；自然 exit 不自动关 tab，只写退出提示。
- 结果/异常: 新建不复用；PTY create 失败写入失败提示并释放半成品 entry；无 onExit。
- persist/cleanup: registry 模块内存（无容量淘汰）；显式关闭/关闭其他/全部 `release`（杀 PTY+dispose xterm+释放订阅+移除 hostEl）；workspace tab 关闭按 workspaceKey 批量回收；重启丢失。
- Evidence/status: [SidePaneTerminalPane.tsx](../../../packages/ui/src/SidePaneTerminalPane.tsx)、[sidePaneTerminalSessionRegistry.ts](../../../packages/ui/src/terminal/sidePaneTerminalSessionRegistry.ts)、[TerminalSession.tsx](../../../packages/ui/src/terminal/TerminalSession.tsx)、[WorkspaceShellLayout.tsx](../../../packages/ui/src/app-shell/WorkspaceShellLayout.tsx)；fixture 需合成 PTY。原版 implemented；原生 planned；验证 source-reviewed；场景 accepted。

### PANE-treemapping Treemapping

- Registry: sidePaneTypes; key: treemapping; task: ND43; scenario: SC-PANE-16.
- Key: `treemapping`.
- 入口/动作与参数: **当前无可见入口**。`handleOpenTreemapping` 只打 debug 日志、不创建 tab；`normalizeWorkspaceSidePaneState` 在状态边界过滤旧 `treemapping` tab。类型/renderer 仍存在（`TreemappingPane`）不代表可达；`current/message` 两种 source 都不可新开。
- callback→owner: 无活跃 opener；旧内存状态被 normalize 移除；`TreemappingPane` 仍按当前会话最后 assistant 轮取数据，旧 messageId 入口随旧 ChatView 删除。
- 交互范围: 点击树块只更新 pane 内 `selectedPath`/选中态，不打开内嵌或独立 Preview，也没有 preview 联动；不得把它记成文件预览入口。
- scope/guard: hidden；不恢复菜单、不创建 tab。
- 结果/异常: 入口调用为 no-op；旧状态被过滤后再保存；空集归 null、失效 active 落有效 tab。
- persist/cleanup: 不产生新持久化；旧记录被清洗。
- Evidence/status: [workspaceSidePane.ts](../../../packages/ui/src/lib/workspaceSidePane.ts)、[useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts)、[AnimatedSidePanePanel.tsx](../../../packages/ui/src/app-shell/AnimatedSidePanePanel.tsx)；原版 hidden；原生 planned（保持隐藏）；验证 source-reviewed；场景 pruned（不变量：无 tab 创建 + normalize 过滤）。

### PANE-whiteboard Whiteboard

- Registry: sidePaneTypes; key: whiteboard; task: ND43; scenario: SC-PANE-17.
- Key: `whiteboard`.
- 入口/动作与参数: `+` 菜单中的画板项被注释（“画板入口未启用”）；`handleOpenWhiteboard` 仍会创建 board 并打开 tab，但没有可见 UI 调用；mention 选择只把 board PNG 加入 composer 附件，不打开 pane。参数 `boardId`、`title`。
- callback→owner: 旧接线 `handleOpenWhiteboard` → `useWhiteboardStore.createBoard` → `openWhiteboardSidePane` → `WhiteboardPane`；当前无 UI 触发。
- scope/guard: hidden；不恢复已注释入口。
- 结果/异常: 无可见入口；如果未来恢复需另立验收，不能宣称已支持；`onPointerCancel` 当前也提交已有笔画（source/spec 差异，不冒称已符合“取消不提交”）。
- persist/cleanup: board store 为内存 Zustand（identity 优先 workspace 分桶，无持久化）；tab 内存；关 tab 不删 board。
- Evidence/status: [AnimatedSidePanePanel.tsx](../../../packages/ui/src/app-shell/AnimatedSidePanePanel.tsx)、[useAppPanels.ts](../../../packages/ui/src/hooks/useAppPanels.ts)、[WhiteboardPane.tsx](../../../packages/ui/src/WhiteboardPane.tsx)；原版 hidden；原生 planned（保持隐藏）；验证 source-reviewed；场景 pruned（不变量：入口注释 + 无其它 opener）。

### PANE-workflow-actor-session Workflow actor session

- Registry: sidePaneTypes; key: workflow-actor-session; task: ND30; scenario: SC-PANE-15.
- Key: `workflow-actor-session`.
- 入口/动作与参数: run 详情中的 ask 节点/actor 药丸；参数 `runId`、`siteId`、`ordinal`、`actorName?`、`actorSessionId?`、workspace/parent/remote；id 含 `siteId@ordinal`。
- callback→owner: `handleOpenWorkflowActorSession` → `openWorkflowActorSessionSidePane` → `WorkflowActorSessionSidePane`（未启动不挂 SessionPane，启动后嵌套只读会话）。
- scope/guard: 按 parent 收窄；同一槽位幂等；先无会话后有会话打开仍同一 tab。
- 结果/异常: 未启动显示 pill 状态；投影缺失时自愈；独立于 subagent 回收。
- persist/cleanup: tab 内存；无 GC，run 结束/淘汰/父 edit 都不关；仅显式关闭。
- Evidence/status: [workspaceSidePane.ts](../../../packages/ui/src/lib/workspaceSidePane.ts)、[WorkflowActorSessionSidePane.tsx](../../../packages/ui/src/app-shell/WorkflowActorSessionSidePane.tsx)；原版 implemented；原生 planned；验证 source-reviewed；场景 accepted。

### PANE-workflow-artifact Workflow artifact

- Registry: sidePaneTypes; key: workflow-artifact; task: ND30; scenario: SC-PANE-15.
- Key: `workflow-artifact`.
- 入口/动作与参数: 通知 chip、工作流中枢 chip、run 侧板产物卡；参数 `runId`、`artifactId`、`version?`（初始落点）、`title?`、`contentType?`、`sourcePath?`；id 不含 version。
- callback→owner: `handleOpenWorkflowArtifact` → artifact或browser分流；**strict `contentType==='text/html'`**（不包括charset后缀）+embedded+local无trimmed identity/remoteSessionId才直开；known sourcePath或`conversationWorkflowRunArtifactsV4`补查，无出处/失败/remote回artifact，不点击落空。local URL workspacePath+relative sourcePath，显式owner=parent，URL复用但仍发新navigation request刷新v2，不记旧当前owner偏好。
- scope/guard: 按 parent 收窄；同 (run, artifact) 幂等；再次打开不带版号回最新版（显式删除旧 version）；用户旧版本不被新版本抢回；remote/失败 fallback 到 artifact tab。
- 结果/异常: 未知 artifact/版本缺失显示 unavailable/missing/invalid；`sourcePath` 缺席时由 handler 查 journal；preset 仅 chart/table/metrics/board，不把它当浏览器 HTML。
- persist/cleanup: 产物字节发布时钉住；tab 内存；无 GC，8-run 淘汰/父 edit 不关；源文件后续修改不改变历史版本。
- Evidence/status: [workspaceSidePane.ts](../../../packages/ui/src/lib/workspaceSidePane.ts)、[WorkflowArtifactSidePane.tsx](../../../packages/ui/src/app-shell/WorkflowArtifactSidePane.tsx)、[ArtifactPresetBody.tsx](../../../packages/ui/src/app-shell/workflow-artifacts/ArtifactPresetBody.tsx)；原版 implemented；原生 planned；验证 source-reviewed；场景 accepted。

### PANE-workflow-directory Workflow run directory

- Registry: sidePaneTypes; key: workflow-directory; task: ND30; scenario: SC-PANE-15.
- Key: `workflow-directory`.
- 入口/动作与参数: 父会话页脚/运行目录入口；参数 `parentSessionId`；id 含 workspace+parent。
- callback→owner: `handleOpenWorkflowRunDirectory` → `openWorkflowRunDirectorySidePane` → `WorkflowRunDirectorySidePane`；目录自己按 parent 读一页 journal，不在 tab 冻结名单。
- scope/guard: parent overload 按 parent 收窄；但 `getVisibleSidePaneTabsByScope` 未列该类型，落到 owner 分支（见 G-SP bug-candidate）；一条对话一个目录；重复点击幂等聚焦。
- 结果/异常: 冷恢复 tab 每次挂载重读，不显示过期名单；projection 缺失显示加载/空态；一页无 cursor。
- persist/cleanup: tab 内存；无 GC；unmount 释放 lease。
- Evidence/status: [workspaceSidePane.ts](../../../packages/ui/src/lib/workspaceSidePane.ts)、[WorkflowRunDirectorySidePane.tsx](../../../packages/ui/src/app-shell/WorkflowRunDirectorySidePane.tsx)；原版 implemented；原生 planned；验证 source-reviewed；场景 accepted。

### PANE-workflow-run Workflow run detail

- Registry: sidePaneTypes; key: workflow-run; task: ND30; scenario: SC-PANE-15.
- Key: `workflow-run`.
- 入口/动作与参数: run 卡、工具调用行、阶段/节点、通知、目录行、侧栏运行行；参数 `parentSessionId`、`toolCallId`、`runId`、`workflowName?`、`focusPhaseId?`、`replaceRunId?`。动作：cancel `cancelBackgroundWork`、resume `resumeWorkflowRun`、阶段/actor/脚本/产物下钻。
- callback→owner: `handleOpenWorkflowRun` → `openWorkflowRunSidePane` / `replaceWorkflowRunSidePane` → `WorkflowRunSidePane`；执行事实归 CLI run 引擎，UI 只提交命令并展示 rejection。
- scope/guard: 按 parent 收窄；同 run 幂等，`focusPhaseId` 每次打开重算；配置生效后 `replaceRunId` 原地替换、不重新展开已收起面板；旧 tab 不存在则 no-op；同 run 修订不删自身。
- 结果/异常: cancel/resume ack 拒绝显示原因；run 被 8-run 淘汰只 degrade 实时态，journal 仍完整；父 edit/retry 不关 tab；无 GC。
- persist/cleanup: tab 内存；无自动回收；仅显式关闭。
- Evidence/status: [workspaceSidePane.ts](../../../packages/ui/src/lib/workspaceSidePane.ts)、[WorkflowRunSidePane.tsx](../../../packages/ui/src/app-shell/WorkflowRunSidePane.tsx)、[workflowRunPanel.ts](../../../packages/ui/src/app-shell/workflowRunPanel.ts)、[workflow-runs.ts](../../../packages/shared/src/zcode-protocol-v4/workflow-runs.ts)；原版 implemented；原生 planned；验证 source-reviewed；场景 accepted。

### PANE-workflow-workspace Workflow script transcript

- Registry: sidePaneTypes; key: workflow-workspace; task: ND30; scenario: SC-PANE-15.
- Key: `workflow-workspace`.
- 入口/动作与参数: run 详情脚本行/阶段药丸；参数 `parentSessionId`、`toolCallId`、`runId`、`workflowName?`、`phaseId?`；id 为 (workspace, parent, run)，阶段不进身份。
- callback→owner: `handleOpenWorkflowWorkspace` → `openWorkflowWorkspaceSidePane` → `WorkflowWorkspaceSidePane`（journal 回放 `files.*`/`git.*`/`world.run` 卡片）。
- scope/guard: 按 parent 收窄；一个 run 一份 transcript；`focusPhaseId` 每次打开重算；同 phase 重复点击用 `openedAt` 重新滚动。
- 结果/异常: 未到站点落到末尾；缺失 projection 显示空态；不执行脚本。
- persist/cleanup: tab 内存；无 GC。
- Evidence/status: [workspaceSidePane.ts](../../../packages/ui/src/lib/workspaceSidePane.ts)、[WorkflowWorkspaceSidePane.tsx](../../../packages/ui/src/app-shell/WorkflowWorkspaceSidePane.tsx)；原版 implemented；原生 planned；验证 source-reviewed；场景 accepted。

## CodeViewerSource 注册项（9）

### PANE-content-code-review Code review

- Registry: codeViewerSources; key: code-review; task: ND24; scenario: SC-PANE-07.
- Key: `code-review`.
- 参数/入口: `title`、`path`、`review {requestId,title,body,priority?,startLine?,endLine?}`；来自代码评论“加入聊天/审查”。
- 路由/owner: 读文件内容 → `resolveCodeReviewContentProjection` → 顶部评论卡 + 行区间 focus；文件内容归 workspace file service。
- 结果/异常: 目标行越界显示 notice；不重复生成 gutter 评论；禁用行选择/评论提交；review 不读 composer 评论 store。
- persist/cleanup: source 内存；不写文件。
- Evidence/status: [previewPaneContent.tsx](../../../packages/ui/src/previewPaneContent.tsx)、[previewPaneCodeReview.ts](../../../packages/ui/src/previewPaneCodeReview.ts)、[AssistantCodeCommentCards.tsx](../../../packages/ui/src/AssistantCodeCommentCards.tsx)；原版 implemented；原生 planned；验证 source-reviewed；场景 accepted。

### PANE-content-file File

- Registry: codeViewerSources; key: file; task: ND24; scenario: SC-PANE-07.
- Key: `file`.
- 参数/入口: `title`、`path`、`lineAnchor?`、workspace scope；来自文件树/消息链接/工具/评论定位。
- 路由/owner: 先探测 image/media/pdf/office/pptx 变体；markdown 预览/源码、SVG 预览/源码、其它代码视图；`fileService.readTextFile`，上限 256 KiB；Office 分支交 ND26（B02）；`.markdown` 的 toggle 与 language registry 差异见 G-PREVIEW。
- 结果/异常: missing（弱化色）/too large/binary/empty；行锚点越界 notice；远端按 scope 读取。
- persist/cleanup: 只读；无写盘；隐藏/窄条保留 source 与滚动。
- Evidence/status: [PreviewPane.tsx](../../../packages/ui/src/PreviewPane.tsx)、[previewPaneContent.tsx](../../../packages/ui/src/previewPaneContent.tsx)、[codeViewer.ts](../../../packages/ui/src/lib/codeViewer.ts)、[WorkspaceFileTree.tsx](../../../packages/ui/src/workspace-file-tree/WorkspaceFileTree.tsx)；原版 implemented；原生 planned（Office blocked:B02）；验证 source-reviewed；场景 accepted。

### PANE-content-image Image

- Registry: codeViewerSources; key: image; task: ND24; scenario: SC-PANE-07.
- Key: `image`.
- 参数/入口: `title`、`path`、`mediaType`；来自图片文件/工具结果/`file` 扩展名探测。
- 路由/owner: `fileService.readMediaPreview` → data URL → `ImagePreviewContent`；棋盘背景、@2x/@3x 折算、自然尺寸、容器内最大适配。
- 结果/异常: 加载中/解码失败/file missing；无缩放、无全屏控件（当前事实）；`effect.disposed` 只拒绝迟到提交，不取消底层 IO。
- persist/cleanup: 内存；切换 source 丢弃旧 preview；无文件写；不新增图片编辑器。
- Evidence/status: [previewPaneImageContent.tsx](../../../packages/ui/src/previewPaneImageContent.tsx)、[PreviewPane.tsx](../../../packages/ui/src/PreviewPane.tsx)；原版 implemented；原生 planned；验证 source-reviewed；场景 accepted。

### PANE-content-media Media

- Registry: codeViewerSources; key: media; task: ND24; scenario: SC-PANE-07.
- Key: `media`.
- 参数/入口: `title`、`path`、`kind`（video/audio）、`mediaType`、`url?`；来自媒体文件/`file` 扩展名探测。
- 路由/owner: `mediaPreviewService.prepare` 授权 URL/previewId → `PreviewPaneMediaContent`；原生 video/audio controls；metadata/error 事件回 pane。
- 结果/异常: loading/unavailable/unsupported（错误码 3/4）/load failed；generation 丢弃旧 URL；重试只续租一次；resize settling 保持媒体节点避免退出全屏；折叠时 `renderHeavyContent=false` 不保证持续播放。
- persist/cleanup: 卸载/切换 revoke URL、release previewId、clear 重试 timer；播放态仅内存恢复；不写文件。
- Evidence/status: [previewPaneMediaContent.tsx](../../../packages/ui/src/previewPaneMediaContent.tsx)、[PreviewPane.tsx](../../../packages/ui/src/PreviewPane.tsx)、[media-preview.ts](../../../packages/shared/src/media-preview.ts)；原版 implemented；原生 planned；验证 source-reviewed；场景 accepted。

### PANE-content-multi-file-diff Multi file diff

- Registry: codeViewerSources; key: multi-file-diff; task: ND24; scenario: SC-PANE-07.
- Key: `multi-file-diff`.
- 参数/入口: `title`、`path?`、`beforeContent`、`afterContent`；**当前未找到 UI 构造入口**，只有 union、sourceKey 与 `DiffViewer` renderer 消费，属兼容项。
- 路由/owner: `DiffViewer`（before/after 两栏 diff）；sourceKey 把 path/title 与 before+after hash 纳入，保证不同 diff 并存。
- 结果/异常: 同内容重复点击复用；可从 path 打开源文件预览；无编辑/保存；不得因 renderer 存在而恢复入口。
- persist/cleanup: source 内存；无文件写。
- Evidence/status: [previewPaneContent.tsx](../../../packages/ui/src/previewPaneContent.tsx)、[workspaceSidePane.ts](../../../packages/ui/src/lib/workspaceSidePane.ts)、[codeViewer.ts](../../../packages/ui/src/lib/codeViewer.ts)；原版 hidden/compat（无 producer）；原生 planned（不得新增入口）；验证 source-reviewed；场景 undefined（开放边界，不裁剪出集合）。

### PANE-content-patch Patch

- Registry: codeViewerSources; key: patch; task: ND24; scenario: SC-PANE-07.
- Key: `patch`.
- 参数/入口: `title`、`path?`、`patch`；来自工具 diff/结构化变更（`getToolCallCodePreview`）。
- 路由/owner: `PatchFallbackContent`；structured diff 优先，其次 explicit patch，再 before/after；`sourceKey` 含 patch 内容 hash；可由 header 推导源文件并显示“打开源文件预览”。
- 结果/异常: `/dev/null` 不作为目标；不可解析 patch 仍显示原文；无换行/缩放菜单（非 plain code）。
- persist/cleanup: source 内存；无文件写。
- Evidence/status: [previewPaneContent.tsx](../../../packages/ui/src/previewPaneContent.tsx)、[codeViewer.ts](../../../packages/ui/src/lib/codeViewer.ts)、[previewPanePatchFallbackContent.tsx](../../../packages/ui/src/previewPanePatchFallbackContent.tsx)；原版 implemented；原生 planned；验证 source-reviewed；场景 accepted。

### PANE-content-pdf Pdf

- Registry: codeViewerSources; key: pdf; task: ND25; scenario: SC-PANE-08.
- Key: `pdf`.
- 参数/入口: `title`、`path`；来自 `.pdf` 文件/`file` 探测。
- 路由/owner: `fileService` 读取（≤2 MiB 全量；否则 256 KiB range）→ `PdfPreviewContent` → `react-pdf` Document/Page；页码输入（不劫方向键）/前后页/缩放锚点/text layer/链接。
- 结果/异常: 加载/失败错误；旧 render 不覆盖新倍率；unmount `rangeTransport.abort()` 停止等待，但底层已发 RPC 无 AbortSignal 取消证明。
- persist/cleanup: 关闭/切换rangeTransport.abort+UI disposed拒迟到，底层已发RPC不可取消的缺口明确；不写文件；原生planned/blocked:B02。
- Evidence/status: [pdf-viewer.tsx](../../../packages/ui/src/components/ui/pdf-viewer.tsx)、[previewPanePdfContent.tsx](../../../packages/ui/src/previewPanePdfContent.tsx)、[PreviewPane.tsx](../../../packages/ui/src/PreviewPane.tsx)；原版 implemented；原生 blocked:B02；验证 source-reviewed；场景 accepted（原生 blocked）。

### PANE-content-pptx Pptx

- Registry: codeViewerSources; key: pptx; task: ND27; scenario: SC-PANE-09.
- Key: `pptx`.
- 参数/入口: `title`、`path`、`referenceNavigation? {requestId,pageIndex,expectedSourceFingerprint}`；文件树显示为 `file`，`file` + `.pptx` 与 `pptx` 归一为同一 sourceKey。
- 路由/owner: `readPptxPreviewData`（≤64 MiB）→ `PptxPreviewContent` → `pptx-preview-viewer`；slide 缩略图/页码/缩放/链接/元素引用；`usePptxFileWatch` watch 父目录、按 changedPath 过滤并递增 reloadGeneration；元素引用校验 fingerprint+requestId。
- 结果/异常: 加载/过大/不完整文件/渲染错误；引用页不存在提示；只读无编辑；watch 关闭 dispose；迟到 watch 成功立刻 unwatch。
- persist/cleanup: preview ArrayBuffer 内存；关闭/换 source 丢弃；不写文件；B02 阻断原生。
- Evidence/status: [previewPanePptxContent.tsx](../../../packages/ui/src/previewPanePptxContent.tsx)、[pptx-preview-viewer.tsx](../../../packages/ui/src/components/ui/pptx-preview-viewer.tsx)、[presentation/types.ts](../../../packages/ui/src/presentation/types.ts)、[usePptxFileWatch.ts](../../../packages/ui/src/hooks/usePptxFileWatch.ts)；原版 implemented；原生 blocked:B02；验证 source-reviewed；场景 accepted（原生 blocked）。

### PANE-content-text Text

- Registry: codeViewerSources; key: text; task: ND24; scenario: SC-PANE-07.
- Key: `text`.
- 参数/入口: `title`、`path?`、`content`、`language`；来自工具输出/预览内容。
- 路由/owner: markdown 预览（有 path 参与 sourceKey）/SVG 预览/代码视图；无 path 时每次新 tab；plain code 才显示自动换行菜单；给定正文不被磁盘重读覆盖。
- 结果/异常: markdown 渲染链接走安全外部打开；代码只读；无文件读取（内容已在 source 中）。
- persist/cleanup: source 内存；无文件写。
- Evidence/status: [previewPaneContent.tsx](../../../packages/ui/src/previewPaneContent.tsx)、[PreviewPane.tsx](../../../packages/ui/src/PreviewPane.tsx)、[previewPaneCodeContent.tsx](../../../packages/ui/src/previewPaneCodeContent.tsx)；原版 implemented；原生 planned；验证 source-reviewed；场景 accepted。

## Preview 格式注册项（image / media / Office）

格式键不是额外的 `CodeViewerSource` discriminant，而是 `file`/`image`/`media` 路由的静态表与后缀谓词。以下每组共享一条场景，但每个 key 逐一列出并映射 ND/SC；源码精确取值如下。

### PANE-format-image-extensions Image extension keys

- Registry: previewFormats; group: imageExtensions; task: ND24; scenario: SC-PANE-07.
- 来源: [codeViewer.ts](../../../packages/ui/src/lib/codeViewer.ts) 的 `IMAGE_EXTENSION_TO_MEDIA_TYPE` 对象键；`PreviewPane` 的 `getFileImageMediaType` 会把 `svg` 排除出 file→image 探测，`inferImageMediaType` 仍将其映射为 `image/svg+xml`。
- 逐 key（`apng` / `avif` / `bmp` / `gif` / `ico` / `jpeg` / `jpg` / `png` / `svg` / `webp`）: `apng` → image/apng；`avif` → image/avif；`bmp` → image/bmp；`gif` → image/gif；`ico` → image/x-icon；`jpeg` → image/jpeg；`jpg` → image/jpeg；`png` → image/png；`svg` → image/svg+xml（file source 走 text/SVG 预览；显式 image source 才走 image）；`webp` → image/webp。全部 ND24 / SC-PANE-07；`svg` 的 file 分支同 SC-PANE-07，显式 image 仍本组。
- 路由/owner: file 后缀探测或显式 `image` source → `fileService.readMediaPreview` → base64 data URL → `ImagePreviewContent`；无缩放/全屏控件；棋盘背景与 @2x/@3x 折算。
- 结果/异常: 解码失败、file missing、加载中分别显示；SVG 预览只渲染 SVG，不执行任意 HTML。
- Evidence/status: 上述源码；fixture 需每 key 合成样本。原版 implemented；原生 planned；验证 source-reviewed；场景 accepted（源 `image`）。`svg` 的 file 分支归 SC-PANE-07，显式 image 归本组同场景。

### PANE-format-media-extensions Media extension keys

- Registry: previewFormats; group: mediaExtensions; task: ND24; scenario: SC-PANE-07.
- 来源: [media-preview.ts](../../../packages/shared/src/media-preview.ts) 的 `MEDIA_PREVIEW_FORMATS`，由 `getMediaPreviewFormat` 归一 `\\`→`/` 并转小写后按 suffix 匹配。
- 逐 key（extension/kind/mediaType，全部 ND24 / SC-PANE-07）: `.mp4` / video / `video/mp4`；`.mov` / video / `video/quicktime`；`.webm` / video / `video/webm`；`.m4v` / video / `video/x-m4v`；`.mp3` / audio / `audio/mpeg`；`.wav` / audio / `audio/wav`；`.m4a` / audio / `audio/mp4`；`.ogg` / audio / `audio/ogg`；`.opus` / audio / `audio/opus`；`.flac` / audio / `audio/flac`；`.weba` / audio / `audio/webm`。
- 路由/owner: file 后缀探测或显式 `media` source → `mediaPreviewService.prepare({path,expectedKind})` → 授权 URL/previewId → `PreviewPaneMediaContent`；原生 video/audio controls。
- 结果/异常: loading/unavailable/unsupported（错误码 3/4）/load failed；generation 丢弃旧 URL；重试只续租一次；折叠时 `renderHeavyContent=false` 不保证持续播放。
- Evidence/status: 上述源码；fixture 需每 key 合成音视频。原版 implemented；原生 planned；验证 source-reviewed；场景 accepted（源 `media`）。

### PANE-format-office-extensions Office extension keys

- Registry: previewFormats; group: officeExtensions; task: ND26; scenario: SC-PANE-22.
- 来源: [officeFilePreview.ts](../../../packages/ui/src/lib/officeFilePreview.ts) 的 `EXCEL_FILE_EXTENSIONS`（`.xlsx`、`.xlsm`、`.xls`）、`DOCX_FILE_EXTENSIONS`（`.docx`）、`LEGACY_DOC_FILE_EXTENSIONS`（`.doc`），由 `getOfficeFilePreviewKind` 小写后缀匹配；这些数组未 export，仍按源码逐 key 记账。
- 逐 key（全部 ND26 / SC-PANE-22）: `.xlsx` / `.xlsm` / `.xls` → kind `excel`（多 sheet、只读、Home/End/左右键盘）；`.docx` → kind `docx`（section/page/margin/header/footer/footnote，链接净化）；`.doc` → kind `doc`（legacy 独立 renderer，完整分页，不用文本抽取替代）。
- 路由/owner: `file` source + Office kind → `PreviewPaneOfficeContent` → DOCX/legacy DOC/Excel renderer；`fileService.readBinaryPreview`；只读，无保存/编辑，宏不执行。
- 结果/异常: 缺失/过大/解析错误独立；旧 render 不覆盖新文档；外部/危险 link 拒绝。
- Evidence/status: 上述源码与 [previewPaneOfficeDocxContent.tsx](../../../packages/ui/src/previewPaneOfficeDocxContent.tsx)、[previewPaneOfficeLegacyDocContent.tsx](../../../packages/ui/src/previewPaneOfficeLegacyDocContent.tsx)、[previewPaneOfficeXlsxContent.tsx](../../../packages/ui/src/previewPaneOfficeXlsxContent.tsx)；fixture 需每 key 合成文档。原版 implemented；原生 blocked:B02；验证 source-reviewed；场景 accepted（原生 blocked）。

## Browser method 注册项（49）

以下每条共享 G-BROWSER 的 context、同 requestId 去重、错误码与取消语义。未写 `tabId` 的方法（或 `tabId?`）默认作用于该 scope 的活动受控 tab。原生实现统一 `blocked:B01`，验证层级 `source-reviewed`，场景 `SC-PANE-04`（逐键参数化）。

### PANE-browser-activateTab activateTab

- Registry: browserMethods; key: activateTab; task: ND28; scenario: SC-PANE-04.
- Key: `activateTab`.
- 参数/owner: `tabId` 必填；main manager 校验同 scope 且未关闭，ensureGuest 后 `selectTab(true)`；返回 tab summary。
- 结果/异常: 不存在/已关闭/generation 不符 → `backend_unavailable`；后台 scope 只记录激活，不抢当前会话焦点。

### PANE-browser-back back

- Registry: browserMethods; key: back; task: ND28; scenario: SC-PANE-04.
- Key: `back`.
- 参数/owner: `tabId?`；page executor `webContents.goBack()`；返回 state。
- 结果/异常: 不能后退时 Electron 自身 no-op，结果仍 ok+state；不依赖 canGoBack。

### PANE-browser-browserViewportReset browserViewportReset

- Registry: browserMethods; key: browserViewportReset; task: ND28; scenario: SC-PANE-04.
- Key: `browserViewportReset`.
- 参数/owner: `tabId?`；main `resetTabViewport`，回调 `onViewportChanged(null)`；返回 tab。
- 结果/异常: tab 不可用 → `backend_unavailable`；只影响该受控 tab，不改人类 viewport 偏好。

### PANE-browser-browserViewportSet browserViewportSet

- Registry: browserMethods; key: browserViewportSet; task: ND28; scenario: SC-PANE-04.
- Key: `browserViewportSet`.
- 参数/owner: `width` 320–3840、`height` 320–2160（整数）、`tabId?`；main `setTabViewport` + 选中 tab，回调 `onViewportChanged`。
- 结果/异常: 越界在 schema 拒绝；tab 不可用 → `backend_unavailable`；Agent viewport 与人类响应式偏好分开。

### PANE-browser-browserVisibilityGet browserVisibilityGet

- Registry: browserMethods; key: browserVisibilityGet; task: ND28; scenario: SC-PANE-04.
- Key: `browserVisibilityGet`.
- 参数/owner: 无参数；manager 按 scope 返回 `value: boolean`。
- 结果/异常: 不要求 tab/guest；scope 隔离。

### PANE-browser-browserVisibilitySet browserVisibilitySet

- Registry: browserMethods; key: browserVisibilitySet; task: ND28; scenario: SC-PANE-04.
- Key: `browserVisibilitySet`.
- 参数/owner: `visible: boolean`；manager 写 scope visibility 并 `onVisibilityChanged(visible, context, selectedTabId)`。
- 结果/异常: 无 tab 时 selectedTabId 可缺席；只影响 origin scope 的展示。

### PANE-browser-cancelRequest cancelRequest

- Registry: browserMethods; key: cancelRequest; task: ND28; scenario: SC-PANE-04.
- Key: `cancelRequest`.
- 参数/owner: `requestId`；manager `abortRequest` 按 requestId/scope 中止；返回 `value: {cancelled}`。
- 结果/异常: 不属于该 scope/已结束 → cancelled=false；正在执行的命令返回 `cancelled`，不得误报执行错误。

### PANE-browser-capabilities capabilities

- Registry: browserMethods; key: capabilities; task: ND28; scenario: SC-PANE-04.
- Key: `capabilities`.
- 参数/owner: `tabId?`；Desktop IAB guest executor 与 CLI managed headless CDP adapter 都显式返回 `capability_unsupported`。backend 能力描述来自 runtime discovery 的 `capabilities` 字段，不是此方法。
- 结果/异常: 不得把 schema 存在、discovery 列表或某一 backend 的声明当成该方法已执行成功。

### PANE-browser-check check

- Registry: browserMethods; key: check; task: ND28; scenario: SC-PANE-04.
- Key: `check`.
- 参数/owner: `ref` 必填、`checked?`（默认 true）、`tabId?`；`CHECK_SCRIPT` 设 checkbox/radio 并派发事件。
- 结果/异常: `ref_not_found`、`not_checkable`、其它执行错误；返回 state。

### PANE-browser-claimTab claimTab

- Registry: browserMethods; key: claimTab; task: ND28; scenario: SC-PANE-04.
- Key: `claimTab`.
- 参数/owner: `tabId` 必填；manager 校验 `origin=user && claimable && lifecycle!=closed && 同 window/workspace/remote/session`，claim 后归当前 scope 并 `selectTab(true)`；返回 tab summary。
- 结果/异常: 不可认领/已被认领/scope 不符 → `backend_unavailable`；claim 只改所有权，不新建页。

### PANE-browser-click click

- Registry: browserMethods; key: click; task: ND28; scenario: SC-PANE-04.
- Key: `click`.
- 参数/owner: `ref?` 或 `x,y`、`button?`、`doubleClick?`、`modifiers?`、`tabId?`；page executor `dispatchClickAt`。
- 结果/异常: 两者都缺 → `execution_error`；ref 失效 → `ref_not_found`；返回 state。

### PANE-browser-close close

- Registry: browserMethods; key: close; task: ND28; scenario: SC-PANE-04.
- Key: `close`.
- 参数/owner: `tabId?`；manager `closeTabDurably`：detach guest、通知 renderer 卸载、留 tombstone；返回 lifecycle=closed。
- 结果/异常: 关闭后同 tabId 的迟到 attach 被拒；tab 不存在 → `backend_unavailable`。

### PANE-browser-closeSession closeSession

- Registry: browserMethods; key: closeSession; task: ND28; scenario: SC-PANE-04.
- Key: `closeSession`.
- 参数/owner: 无参数；manager `closeSession` abort同scope requests/recordings，release控制并CDP idle detach；保view且仍绑原session，清active/default/name/visibility maps，返回ok。
- 结果/异常: 已结束session幂等；不跨scope、不销毁所有guest/tab、不改全局unclaimed；关闭页面是`close`/window-close另一终点，详G-BROWSER-HOST。

### PANE-browser-cuaDrag cuaDrag

- Registry: browserMethods; key: cuaDrag; task: ND28; scenario: SC-PANE-04.
- Key: `cuaDrag`.
- 参数/owner: `path` 至少 1 点、`modifiers?`、`tabId?`；`dispatchDragPath` 逐点发送，不允许只取首尾。
- 结果/异常: 执行错误结构化返回；返回 state。

### PANE-browser-cuaKeypress cuaKeypress

- Registry: browserMethods; key: cuaKeypress; task: ND28; scenario: SC-PANE-04.
- Key: `cuaKeypress`.
- 参数/owner: `keys` 至少 1 项、`tabId?`；`dispatchKeyPress` 保留逐键 down/up 顺序，不压成末键+bitmask。
- 结果/异常: 未知键交给 CDP/页面失败 → `execution_error`；返回 state。

### PANE-browser-cuaScroll cuaScroll

- Registry: browserMethods; key: cuaScroll; task: ND28; scenario: SC-PANE-04.
- Key: `cuaScroll`.
- 参数/owner: `x`、`y`（视口锚点）、`scrollX`、`scrollY`、`modifiers?`、`tabId?`；`dispatchScrollGesture`。
- 结果/异常: 锚点与 delta 是两组坐标，不能互换；返回 state。

### PANE-browser-domCuaScroll domCuaScroll

- Registry: browserMethods; key: domCuaScroll; task: ND28; scenario: SC-PANE-04.
- Key: `domCuaScroll`.
- 参数/owner: `nodeId?`、`scrollX`、`scrollY`、`tabId?`；有 nodeId 从其中心滚，否则从视口中心滚。
- 结果/异常: nodeId 失效 → `ref_not_found`；取不到 layout metrics → `execution_error`；返回 state。

### PANE-browser-drag drag

- Registry: browserMethods; key: drag; task: ND28; scenario: SC-PANE-04.
- Key: `drag`.
- 参数/owner: `fromRef?`/`from{x,y}`、`toRef?`/`to{x,y}`、`modifiers?`、`tabId?`；page executor 合成鼠标拖拽。
- 结果/异常: 任一端点缺失 → `execution_error`；ref 失效 → `ref_not_found`；返回 state。

### PANE-browser-elementInfo elementInfo

- Registry: browserMethods; key: elementInfo; task: ND28; scenario: SC-PANE-04.
- Key: `elementInfo`.
- 参数/owner: `x`、`y`、`tabId?`；`ELEMENT_AT_POINT_SCRIPT` → `document.elementFromPoint`，复用 snapshot element schema。
- 结果/异常: 未命中 → ok 且省略 element；形状非法 → `execution_error`。

### PANE-browser-evaluate evaluate

- Registry: browserMethods; key: evaluate; task: ND28; scenario: SC-PANE-04.
- Key: `evaluate`.
- 参数/owner: `expression` 非空、`tabId?`；page executor 在页面作用域执行 CDP Runtime；标记 side-effecting。
- 结果/异常: 返回 JSON 可序列化 `value`；异常/不可序列化 → `execution_error`；取消 → `cancelled`；只限已授权 guest。

### PANE-browser-fill fill

- Registry: browserMethods; key: fill; task: ND28; scenario: SC-PANE-04.
- Key: `fill`.
- 参数/owner: `ref` 必填、`value`、`tabId?`；Desktop IAB guest executor 无 fill 分支，返回 `capability_unsupported`；CLI managed headless CDP adapter 的 `executeManagedPageCommand` 有 `fill`（Playwright `element.fill`），`playwright` locator `operation: "fill"` 也可用。
- 结果/异常: 可用性依 backend；不得把 schema 接受或某一 backend 的 fill 写成全部桌面 IAB/native 已支持。

### PANE-browser-finalize finalize

- Registry: browserMethods; key: finalize; task: ND28; scenario: SC-PANE-04.
- Key: `finalize`.
- 参数/owner: `tabId?`、`deliverable?`；manager 设 lifecycle 为 deliverable（或 false→active）；返回 tab。
- 结果/异常: 不关闭tab/不结束录制；closeSession也保view、只释放控制，真正tab销毁由close/window-close，见G-BROWSER-HOST。

### PANE-browser-finalizeTabs finalizeTabs

- Registry: browserMethods; key: finalizeTabs; task: ND28; scenario: SC-PANE-04.
- Key: `finalizeTabs`.
- 参数/owner: `keep: [{tabId,status:"handoff"|"deliverable"}]`；manager只给列出tab打lifecycle，deliverable分支还releaseToUser；未列出的保原状态，不是清理白名单。
- 结果/异常: 任一 tabId 不在当前 scope → 整条 `backend_unavailable`；未列出的 tab 保持原生命周期，不能当临时页关闭。

### PANE-browser-forward forward

- Registry: browserMethods; key: forward; task: ND28; scenario: SC-PANE-04.
- Key: `forward`.
- 参数/owner: `tabId?`；page executor `webContents.goForward()`；返回 state。
- 结果/异常: 不能前进时 no-op，结果仍 ok+state。

### PANE-browser-getDialog getDialog

- Registry: browserMethods; key: getDialog; task: ND28; scenario: SC-PANE-04.
- Key: `getDialog`.
- 参数/owner: `tabId?`；manager 读 `pendingDialogs`；返回 `dialog` 或 null。
- 结果/异常: 不触发页面；tab 不可用 → `backend_unavailable`。

### PANE-browser-getState getState

- Registry: browserMethods; key: getState; task: ND28; scenario: SC-PANE-04.
- Key: `getState`.
- 参数/owner: `tabId?`；page executor `readState`；返回 url/title/canGoBack/canGoForward（可选 scroll/viewport）。
- 结果/异常: guest 不可达 → `backend_unavailable`/`renderer_unreachable`。

### PANE-browser-handleDialog handleDialog

- Registry: browserMethods; key: handleDialog; task: ND28; scenario: SC-PANE-04.
- Key: `handleDialog`.
- 参数/owner: `accept`、`promptText?`、`tabId?`；manager 先校验 guest generation，再 CDP `Page.handleJavaScriptDialog`；成功后清 pending dialog。
- 结果/异常: guest 换代 → `backend_unavailable`；CDP 失败 → `execution_error`；带 `sideEffect` 语义。

### PANE-browser-hover hover

- Registry: browserMethods; key: hover; task: ND28; scenario: SC-PANE-04.
- Key: `hover`.
- 参数/owner: `ref?` 或 `x,y`、`modifiers?`、`tabId?`；`Input.dispatchMouseEvent mouseMoved`。
- 结果/异常: 缺位置 → `execution_error`；ref 失效 → `ref_not_found`；返回 state。

### PANE-browser-list list

- Registry: browserMethods; key: list; task: ND28; scenario: SC-PANE-04.
- Key: `list`.
- 参数/owner: 无参数；manager 返回当前 window/scope/generation 的受控 tab summaries（含 viewport、active、lifecycle）。
- 结果/异常: 空列表是合法结果；不得混入其它 workspace/session。

### PANE-browser-listUserTabs listUserTabs

- Registry: browserMethods; key: listUserTabs; task: ND28; scenario: SC-PANE-04.
- Key: `listUserTabs`.
- 参数/owner: 无参数；manager 返回可认领的用户 tab（origin=user、claimable、未关闭、URL 非空且非 about:blank），active 优先。
- 结果/异常: 与受控 `list` 严格分离；`userTabs` 为空不表示没有页面。

### PANE-browser-markDeliverable markDeliverable

- Registry: browserMethods; key: markDeliverable; task: ND28; scenario: SC-PANE-04.
- Key: `markDeliverable`.
- 参数/owner: `tabId` 必填；manager 设 lifecycle=deliverable；返回 tab。
- 结果/异常: tab 不在 scope → `backend_unavailable`；不关闭 tab。

### PANE-browser-markHandoff markHandoff

- Registry: browserMethods; key: markHandoff; task: ND28; scenario: SC-PANE-04.
- Key: `markHandoff`.
- 参数/owner: `tabId` 必填；manager 设 lifecycle=handoff；返回 tab。
- 结果/异常: 同 markDeliverable；handoff 表示交给用户，不是删除。

### PANE-browser-nameSession nameSession

- Registry: browserMethods; key: nameSession; task: ND28; scenario: SC-PANE-04.
- Key: `nameSession`.
- 参数/owner: `name` trim 非空；manager 按 scope 记录 sessionNames。
- 结果/异常: 只影响命名/展示元数据，不建 tab。

### PANE-browser-navigate navigate

- Registry: browserMethods; key: navigate; task: ND28; scenario: SC-PANE-04.
- Key: `navigate`.
- 参数/owner: `url` 非空、`tabId?`；manager resolve tab/guest → page executor `handleNavigate`（URL 校验 + 等待 settle）。
- 结果/异常: 不允许的 scheme/地址 → `navigation_blocked`；加载失败/超时 → `execution_error`/`timeout`；返回 state。

### PANE-browser-newTab newTab

- Registry: browserMethods; key: newTab; task: ND28; scenario: SC-PANE-04.
- Key: `newTab`.
- 参数/owner: 无参数；manager 创建受控 tab + guest；返回 tab summary。
- 结果/异常: create 失败/取消时 `closeTabDurably` 删除 provisional tab，避免无 guest 僵尸；scope 隔离。

### PANE-browser-playwright playwright

- Registry: browserMethods; key: playwright; task: ND28; scenario: SC-PANE-04.
- Key: `playwright`.
- 参数/owner: `action` 判别联合：`domSnapshot`、`elementInfo`、`elementScreenshot`、`evaluate`、`waitForLoadState`、`waitForURL`、`waitForEvent(download|filechooser)`、`downloadPath`、`fileChooserSetFiles`、`locator`（16 种 operation + options）、`tabId?`；owner：manager（download/filechooser）、`browserPlaywrightExecutor`、`browserPlaywrightLocatorExecutor`。
- 结果/异常: filechooser/fileChooserSetFiles 在 IAB `capability_unsupported`；download 等待上限 120s；downloadPath 需完成或超时；elementScreenshot 走截图互锁；locator fill 是当前可用的 fill 语义。

### PANE-browser-playwrightWaitForTimeout playwrightWaitForTimeout

- Registry: browserMethods; key: playwrightWaitForTimeout; task: ND28; scenario: SC-PANE-04.
- Key: `playwrightWaitForTimeout`.
- 参数/owner: `timeoutMs >= 0`（0 表示让出一次 tick）、`tabId?`；manager 先校验 tab 再 `waitForDelay`，受 request/turn/session abort 控制。
- 结果/异常: 中止 → `cancelled`；不触碰页面，不要求 CDP attach。

### PANE-browser-press press

- Registry: browserMethods; key: press; task: ND28; scenario: SC-PANE-04.
- Key: `press`.
- 参数/owner: `key` 非空、`ref?`、`modifiers?`、`tabId?`；page executor 可选点击聚焦后 `dispatchKey`（down+up）。
- 结果/异常: ref 失效 → `ref_not_found`；未知键 → `execution_error`；返回 state。

### PANE-browser-recordingCancel recordingCancel

- Registry: browserMethods; key: recordingCancel; task: ND28; scenario: SC-PANE-04.
- Key: `recordingCancel`.
- 参数/owner: `recordingId` 非空、`tabId?`；manager 校验 scope/tab 后 abort controller，状态置 cancelled；返回 job。
- 结果/异常: 不存在/跨 scope/tab 不符 → `backend_unavailable`；已终态幂等。

### PANE-browser-recordingStart recordingStart

- Registry: browserMethods; key: recordingStart; task: ND28; scenario: SC-PANE-04.
- Key: `recordingStart`.
- 参数/owner: `options?`（viewport、fps 1–60、jpegQuality 1–100、maxDuration 1s–90s、settleMs、showCursor、actions ≤500 的受限 DSL）、`tabId?`；manager 创建异步 job，同 tab 只允许一个 running。
- 结果/异常: 已有录制 → `execution_error`；动作 DSL 不允许任意脚本；返回 recording job；产物由 Host materialize。

### PANE-browser-recordingStatus recordingStatus

- Registry: browserMethods; key: recordingStatus; task: ND28; scenario: SC-PANE-04.
- Key: `recordingStatus`.
- 参数/owner: `recordingId`、`outputPath?`（workspace相对、`.webm`、无`..`/`.`/空segment）、`tabId?`；manager仅返回job，**Host bridge.handleResult**在completed+outputPath时materialize到workspace，scope冻结不跟随当前UI。
- 结果/异常: 不存在/跨 scope/tab 不符 → `backend_unavailable`；绝对路径/穿越由 schema 拒绝。

### PANE-browser-reload reload

- Registry: browserMethods; key: reload; task: ND28; scenario: SC-PANE-04.
- Key: `reload`.
- 参数/owner: `tabId?`；page executor `webContents.reload()`；返回 state。
- 结果/异常: guest 不可达 → `backend_unavailable`/`renderer_unreachable`。

### PANE-browser-screenshot screenshot

- Registry: browserMethods; key: screenshot; task: ND28; scenario: SC-PANE-04.
- Key: `screenshot`.
- 参数/owner: `ref?`、`fullPage?`、`clip?{x,y,width>0,height>0}`（与 fullPage 互斥）、`tabId?`；manager 截图 surface prepare + renderer ACK，CDP capture。
- 结果/异常: 同 tab 上一张未完成 → `timeout`（含可用提示）；abandoned capture 达上限 → 快速失败并提示重开；返回 `image: {base64, mimeType:"image/png"}`。

### PANE-browser-scroll scroll

- Registry: browserMethods; key: scroll; task: ND28; scenario: SC-PANE-04.
- Key: `scroll`.
- 参数/owner: `ref?` 或 `x,y`、`tabId?`；带 ref 只滚到元素并返回 state；否则 `Input.dispatchMouseEvent mouseWheel`，deltaX=x、deltaY=y，位置固定 (0,0)。
- 结果/异常: ref 失效 → `ref_not_found`；返回 state。

### PANE-browser-select select

- Registry: browserMethods; key: select; task: ND28; scenario: SC-PANE-04.
- Key: `select`.
- 参数/owner: `ref` 必填、`values` 至少 1 项、`tabId?`；`SELECT_SCRIPT` 先 value 精确匹配再可见文本匹配，派发 input+change。
- 结果/异常: `ref_not_found`、`not_select`、`no_match`、其它执行错误；返回 state。

### PANE-browser-snapshot snapshot

- Registry: browserMethods; key: snapshot; task: ND28; scenario: SC-PANE-04.
- Key: `snapshot`.
- 参数/owner: `maxElements?`、`includeHidden?`、`tabId?`；page executor DOM 快照。
- 结果/异常: 返回 `snapshot {url,title,elements,truncated,dom?,domTruncated?}`；页面不可注入 → `execution_error`。

### PANE-browser-turnEnded turnEnded

- Registry: browserMethods; key: turnEnded; task: ND28; scenario: SC-PANE-04.
- Key: `turnEnded`.
- 参数/owner: `turnId?`；manager endTurn取消同scope/turn未完成requests和recordings；保active/handoff tab，deliverable/user-origin releaseToUser，CDP等待idle后detach，返回ok。
- 结果/异常: 无pending幂等；不自动关未finalize/未keep页面，下一command可lazy重新attach CDP，详G-BROWSER-HOST。

### PANE-browser-type type

- Registry: browserMethods; key: type; task: ND28; scenario: SC-PANE-04.
- Key: `type`.
- 参数/owner: `text`、`ref?`、`tabId?`；page executor 有 ref 先点击聚焦，再 `pasteTextIntoFocusedTarget`。
- 结果/异常: ref 失效 → `ref_not_found`；焦点被宿主抢回时仍在 guest 内解析 focused frame；返回 state。

### PANE-browser-waitFor waitFor

- Registry: browserMethods; key: waitFor; task: ND28; scenario: SC-PANE-04.
- Key: `waitFor`.
- 参数/owner: `selector?`、`text?`、`textGone?`、`timeoutMs?`、`tabId?`；Desktop IAB guest executor 无 waitFor 分支，返回 `capability_unsupported`；CLI managed headless CDP adapter 的 `executeManagedPageCommand` 有 selector/text/textGone wait（timeout clamp 3s），`playwright` wait 与 `playwrightWaitForTimeout` 也可用。
- 结果/异常: 可用性依 backend；不得把某一 backend 的条件等待写成全部桌面 IAB/native 已支持。

## 正式验收场景

所有场景 status 均为 `planned`；源码路径和符号已核对，但不代表执行或原生通过。断言必须同时覆盖 UI 壳、存储/owner 事实和资源清理；“文件存在/截图存在”不构成断言。

### SC-PANE-01 Workbench panes, groups, sidebar and layout persistence

- Setup: Desktop 窗口，本地项目 workspace，chat 视图；清空 pane/group localStorage 与 side pane 内存；准备两个已存在 session。
- Action: 依次操作 `+`/右键在不同方向拆 1–4 个 pane；拖 split 到 0/100；聚焦/关闭各 leaf；从侧栏“在分屏打开”同 session 与不同 session；在 draft 上分屏后首发；关闭 workspace tab；切 Automations/Plugin Store 再回 chat；缩放窗口至 conversation <480 与 <360；刷新 renderer 与冷启动。
- Parametric branches: `side ∈ {left,right,up,down}`、`mode ∈ {context-menu,drag}`、`count ∈ {1,2,3,4,5}`、`activeGroup ∈ {none,group}`、`clientMode ∈ {desktop-continuous,web-remote-replayable}`、`navigation ∈ {reload,cold-start}`。
- Assertions: 4 pane 上限与 blocked；ratio clamp 25–75；primary 不可关且焦点回退；关闭 pane 不停止 session；group 仅在 desktop 持久化，remote 不读不写；layout v2 只在 renderer reload 恢复且损坏整体丢弃；v1 只迁移可信本地路径；sidebar 264/50% 与键盘步长；自动收起阈值/300ms；split divider cancel 提交最终 ratio，而 session/tab drag cancel 不提交；底部终端与 side pane 是独立 frame；4px 热区不占内容半径。
- Required evidence: pane DOM/aria/testid、焦点、`zcode-v4-pane-layout:v2`、`zcode-v4-session-workbench-groups:v1`、`zcode:workspace-shell:sidebar-width-px`、CLI session 仍 running、无重复 pane 订阅。
- Status: planned（source-reviewed）。

### SC-PANE-02 Human browser pane, navigation and authority

- Setup: Desktop 且 `supportsEmbeddedBrowser`；本地 workspace；允许的 https 页面与分享链接；一个 tool 触发的 popup。
- Action: 从 `+`、header toggle、消息 URL、HTML 产物、分享链接、popup 打开；back/forward/reload/地址栏提交；响应式宽高/zoom、picker、外部打开、DevTools；折叠侧栏、切 task、切 workspace；关闭 active/other/all；重开最近关闭；模拟 main 关闭后迟到 visible。
- Parametric branches: `entry ∈ {add-menu,header,message,html-artifact,share,popup}`、`tab ∈ {new,reused-same-url}`、`scope ∈ {current-owner,background-owner,other-workspace}`、`close ∈ {single,other,all,reopen}`、`residency ∈ {live,suspended,restoring}`。
- Assertions: Web 仅 `window.open` 退化；同 URL 复用；`agentOpened` 不继承人类 viewport 偏好；折叠不销毁 guest/tab；关闭必须经 `browserViewCloseTab`，失败保留壳；toggle 路径不经过 authority 的差异被记录；重开生成新 id 并丢弃 residency；迟到 visible 不重建；suspended 只卸载 guest 并回 suspend-ready ACK；最近关闭不包含 browser-use/selection。
- Required evidence: tab 壳数量与 id、main logical tab/guest 生命周期日志、settings viewport 值未变、无僵尸壳。
- Status: planned（source-reviewed；原生 blocked:B01）。

### SC-PANE-03 Browser-use pane, residency and claim/handoff surface

- Setup: Desktop + agent 可执行的 browser-use 环境；同 workspace 两个 session；用户预开一个人工 tab；准备 suspend/restore 事件。
- Action: agent `newTab`/`navigate` 产生 ready；后台 session 的 tab ready；`browserVisibilitySet` 前后；`claimTab` 用户 tab；`finalize`/`markHandoff`；`close`；suspend → resume → ready；main 关闭后发迟到 visibility。
- Assertions: 只有 workspace+remote+session 全匹配才 reveal；后台只挂载；claim 要求同 scope 且激活；suspend 壳不挂 guest 且 ACK；restore 后不重复新建壳；迟到 visible 不复活；关闭只走 main authority。
- Required evidence: side pane tab `residency/residencyGeneration`、main tab generation、guest attach/suspend 日志、无重复 tab。
- Status: planned（source-reviewed；原生 blocked:B01）。

### SC-PANE-04 Browser methods, gates, errors, cancel and finalize

- Setup: 合成受控 tab + 人类可认领 tab；本地静态页面含 checkbox/select/drag/alert/prompt/download；mock recorder；agent 构造每个 method 的参数。
- Action（逐键参数化，49 个 key 全跑）: `navigate`、`back`、`forward`、`reload`、`snapshot`、`click`、`fill`、`type`、`press`、`cuaKeypress`、`scroll`、`cuaScroll`、`domCuaScroll`、`hover`、`select`、`check`、`drag`、`cuaDrag`、`screenshot`、`getState`、`elementInfo`、`evaluate`、`getDialog`、`handleDialog`、`waitFor`、`playwright`、`playwrightWaitForTimeout`、`capabilities`、`browserVisibilityGet`、`browserVisibilitySet`、`browserViewportSet`、`browserViewportReset`、`recordingStart`、`recordingStatus`、`recordingCancel`、`activateTab`、`newTab`、`finalize`、`finalizeTabs`、`listUserTabs`、`claimTab`、`markDeliverable`、`markHandoff`、`nameSession`、`turnEnded`、`closeSession`、`cancelRequest`、`close`、`list` 分别执行成功路径、非法参数、ref 失效、跨 scope/tab、重复 requestId、运行中 cancel、turnEnded/closeSession。
- Assertions: 按 backend 分支验证；manager-level 方法不进入 page executor；Desktop IAB page executor 的 `fill`/`waitFor`/`capabilities` → `capability_unsupported`；CLI managed headless CDP adapter 的 `fill`/`waitFor` 有 Playwright page 实现、`capabilities` 仍 unsupported；`playwright` 的 filechooser 不支持，download 有上限，locator fill 可用；screenshot 互锁与 abandoned 上限；`finalizeTabs` 未列 tab 不被关闭；`close` 留 tombstone；`listUserTabs/claimTab` 只操作 human tab；recording 输出路径必须 workspace 相对 `.webm`。
- Required evidence: 每个 key 的 `BrowserCommandResult`（ok/error.code/sideEffect/meta/elapsedMs）、main 日志的 requestId/method/scope、取消后的副作用确认、无重复执行。
- Status: planned（source-reviewed；原生 blocked:B01）。

### SC-PANE-05 Side-pane tab strip, close, reopen and scope

- Setup: 同 workspace 两个 task + 一个 draft；分别打开 git/code-viewer/terminal/browser/subagent/selection 等 tab；准备最近关闭 9 项。
- Action: 激活、拖拽排序、横向溢出、`+` 菜单各 gate、关闭当前/其他/全部、从总览搜索并重开、切 task、切 workspace 再回、折叠/展开、重载 renderer。
- Parametric branches: `type ∈ 19 sidePaneTypes`、`owner ∈ {task-a,task-b,draft}`、`workspace-global ∈ {git,developer-tools}`、`collapse ∈ {user,auto}`、`reopen ∈ {1..9}`、`office ∈ {on,off}`。
- Assertions: strip采用workspace+owner overload、批量关闭采用parent overload，**当前可能关闭其它owner普通tab**须单独bug-candidate fixture，不冒称仅关strip可见项；Promise.all非整批原子，Main已成功关闭通知仍须收敛；最近关闭≤8排除browser-use/selection；×需authority、toggle另路；terminal release、selection closeSession；browser重开新id；workspace-global跨task；collapse按owner、LRU50不持久重启；workflow-directory两overload差异分别断言。
- Required evidence: tab 顺序/active、折叠状态、内存 key 数与内容、无 PTY/guest 泄漏、无跨 workspace 串 tab。
- Status: planned（source-reviewed）。

### SC-PANE-06 Git pane lifecycle and scope

- Setup: 合成 Git 仓库，含 staged/unstaged/untracked/删除文件；Office 与 Coding 两种 interface mode。
- Action: header 打开/关闭 Git、`+` Review、切 source、展开 diff、stage/unstage、取消/确认 discard、刷新、文件变更查找、切 task/workspace、Office 下尝试新开。
- Assertions: workspace 全局 tab；Office 不能新开但既有 tab 保留；关闭不重启 Git 进程；discard 必须显式确认；不可写/空仓/删除文件状态真实；文件范围不扩到当前 session 之外；AI commit 模型与会话模型独立。
- Required evidence: Git 服务结果与磁盘 diff、UI 状态、无重复 Git 调用。
- Status: planned（source-reviewed）。

### SC-PANE-07 Code viewer sources and toolbar interactions

- Setup: 合成 file/text/markdown/svg/patch/multi-file-diff/image/code-review 样本；同路径不同轮次 patch；@2x 图片；远端 workspace 同路径。
- Action: 从文件树/消息/工具/diff/评论打开；重复点击同 source；批量打开；切 markdown 预览/源码、SVG 预览/源码、自动换行、复制路径、打开源文件预览、打开编辑器；隐藏/窄条/resize；关闭。
- Parametric branches: `source ∈ {file,text,patch,multi-file-diff,image,media,code-review}`（pdf/pptx 见 SC-PANE-08/09）、`path ∈ {none,local,remote}`、`visibility ∈ {active,hidden,sliver}`。
- Assertions: sourceKey复用（pptx/media专门归一、diff hash），given text/patch不被磁盘覆盖；missing/truncated-tooLarge/binary/empty分态；Markdown/SVG切换与`.markdown`差异；code-review只读、普通file行anchor无伪评论；@2x只CSS折算无图片zoom控件；重内容96px/media resize fullscreen例外；media授权URL续租与body重挂不混、cleanup revoke/release；remote scope不本机同名fallback；multi-file-diff仅兼容无producer不恢复；文本/image effect disposed只拒迟到提交，不能断言所有已发IO取消或重复source从不重读。
- Required evidence: tab 数与 sourceKey、文件服务入参 scope、DOM 可见内容、无重复读取。
- Status: planned（source-reviewed）。

### SC-PANE-08 PDF preview interactions and range reads

- Setup: 小 PDF（≤2 MiB）、大 PDF（>2 MiB，多页/中文/链接）、损坏 PDF、远端 PDF。
- Action: 打开/关闭/切换；页码输入、前后页、缩放、链接、选择/复制、快速切文档、缩放中关闭。
- Assertions: 小文件≤2MiB全量、大file 256KiB range；旧remote stat无size回旧8MiB preview；页数/页码clamp、重复scale旧render拒绝；close rangeTransport.abort停止pdf.js等待，但底层已发RPC没有取消参数证明，不虚称立即停止全部IO；损坏/missing真实；不添全文搜索/保存导出，不文本抽取代排版。
- Required evidence: scoped file/range入参、页数/scale、range.abort与迟到RPC分层记录；native必须range停止/字节清理真实证据，原版本轮source-reviewed。
- Status: planned（source-reviewed；原生 blocked:B02）。

### SC-PANE-09 PPTX preview, element reference and watch

- Setup: 合成 pptx（多 slide、形状/图片/表格/中英字体、链接）、64 MiB 以上、被外部修改的文件、带 referenceNavigation 的引用。
- Action: 打开/切页/缩放/点链接；元素引用定位（正确/过期 fingerprint/不存在页）；外部修改触发 watch；关闭再打开；AI 元素引用往返。
- Assertions: slide 计数/页码/zoom；fingerprint+requestId 校验；watch 按 changedPath 重读且 stale generation 不覆盖；关闭 dispose render/watch；只读无编辑；不得用截图矩形替代元素语义。
- Required evidence: pptx 字节读取、引用导航状态、watch 触发次数、关闭后无 handle 残留。
- Status: planned（source-reviewed；原生 blocked:B02）。

### SC-PANE-10 Side terminal persistence and disposal

- Setup: Desktop PTY；同 workspace 多个 task；两个 side terminal tab；准备 `exit` 命令。
- Action: 新建/输入/resize/复制；切 task/workspace 再回；折叠面板；关闭一个、关闭其他、关闭全部；自然 exit；关闭 workspace tab；PTY create 失败（无效 cwd）。
- Assertions: tab 跨 task/workspace 保活（detach 不 dispose）；显式关闭 release PTY/xterm/订阅；workspace tab 关闭批量回收；自然 exit 只写提示不自动关 tab；失败释放半成品 entry；无跨 workspace 共享 registry。
- Required evidence: PTY id 生命周期、registry size、hostEl 归属、xterm 内存诊断计数。
- Status: planned（source-reviewed）。

### SC-PANE-11 Bottom terminal last-tab, natural exit and quit

- Setup: Desktop PTY；同 workspace 两个 tab、两个 workspace；准备 exit 与真正 quit。
- Action: 打开面板（懒创建）；多 tab 关闭一个；关闭最后 tab；在非当前 workspace 最后 tab 自然 exit；当前 workspace 最后 tab 自然 exit；关窗口到托盘；重载 renderer；切 Automations；真正 quit。
- Assertions: 最后 tab 关闭只收面板并保活；多 tab 关闭只杀该 PTY；当前 workspace 最后 exit 删记录并收面板；非当前 workspace 最后 exit 不关当前面板；托盘/重载不 kill；Automations 卸载底部 Terminal 时按当前源码 dispose 其 PTY（记录为当前行为，不改写）；quit 才 disposeAll 且无孤儿。
- Required evidence: PTY 进程树、面板显隐、tab 数、退出顺序日志。
- Status: planned（source-reviewed）。

### SC-PANE-12 Subagent session and directory panes

- Setup: 父会话运行两个子代理，其中一个结束；打开 session 与 directory tab。
- Action: 从行/目录打开 child；重复打开；子代理投影更新移除一个 child；关闭 active child；父会话切分支/edit；关闭 pane 后子代理继续运行。
- Assertions: 稳定 id 幂等；只读 SessionPane；invalid child 仅清理 subagent-session 并回目录/相邻；directory 列出 running+ended；actor tab 不受影响；关 pane 不停止 child。
- Required evidence: tab id、validChildSessionIds 同步、child 运行状态、最近关闭未受投影清理污染。
- Status: planned（source-reviewed）。

### SC-PANE-13 Selection side chat ordinals and cleanup

- Setup: 父会话 + 两处选区；同时打开两个 selection side chat；准备 stale child 与父 session 删除。
- Action: 从选区创建/打开侧聊；重复点击；关闭一个再开；`replacesChildSessionId` 原子替换；删除父 session；切 workspace。
- Assertions: `(workspace,parent,child)` 幂等；ordinal 最小空位；stale child 仅在确认不存在时替换；关闭调 `closeSelectionSideChatRuntime` + `closeSession`；父删除关闭全部 selection tab；跨 workspace 不串；pending 只在途去重。
- Required evidence: tab ordinal/child、runtime 关闭、CLI child session 状态。
- Status: planned（source-reviewed）。

### SC-PANE-14 Plan detail source and fallback

- Setup: 父会话含 ExitPlanMode plan row；准备 plan row 被后续消息更新的情况。
- Action: 从计划卡打开；重复打开同 toolCall；plan row 更新；关闭后重开；点击 markdown 链接/文件链接。
- Assertions: tab 按 (workspace,parent,toolCall) 幂等；实时正文来自 projection，frozen markdown 仅兜底；链接按 workspace scope 打开；关闭释放 lease 且不删 plan 数据；打开详情不是接受 plan。
- Required evidence: projection plan row、tab 内容更新、link scope。
- Status: planned（source-reviewed）。

### SC-PANE-15 Workflow run, directory, actor, script and artifact panes

- Setup: 父会话含一个已完成 run、一个运行中 run、9 个以上历史 run、一个 actor 会话、一个 html artifact 和一个二进制 artifact；打开对应 tab。
- Action: 打开 run/detail/directory/actor/script/artifact；点击阶段/actor/脚本/产物；cancel/resume；配置生效触发 replaceRunId；等待 8-run 淘汰；父会话 edit/retry；切换 artifact 版本；关闭各 tab。
- Assertions: 身份规则与幂等；8-run 淘汰后详情仍读 journal 且不自动关；父 edit 不关；actor notStarted 不挂 SessionPane；artifact 版本不进身份、再次打开回最新；replace 原地不重开；cancel/resume 走既有命令且 rejection 可见；html artifact 的 local gate 正确（B01）。
- Required evidence: run journal 长度、projection 8-run 边界、tab 集合未变、命令 ack、版本状态。
- Status: planned（source-reviewed）。

### SC-PANE-16 Treemapping hidden invariant

- Setup: 预置旧内存/持久 side pane 状态含 `treemapping` tab；检查所有菜单/快捷键。
- Action: 启动、读取旧状态、调用任何可能入口、切 workspace、重新保存。
- Assertions: 无可见入口；`handleOpenTreemapping` 不创建 tab；`normalizeWorkspaceSidePaneState` 过滤旧 tab；不恢复菜单/renderer 可达性；current/message 两种 source 都不可新开；点击树块仅更新 `selectedPath`，不打开内嵌/独立 Preview，也无 preview 联动。
- Required evidence: memory key 内容、菜单 DOM、日志 no-op。
- Status: source-reviewed; execution planned.
- Disposition: pruned（保持 hidden 不变量，不恢复入口；normalize 持续过滤旧 tab）。

### SC-PANE-17 Whiteboard hidden invariant

- Setup: 检查 `+` 菜单与所有 mention/画板入口。
- Action: 打开 `+` 菜单；选择白板 mention；搜索其它入口；调用 handler 测试路径（仅测试壳）。
- Assertions: `+` 菜单无画板项（源码注释）；mention 只加附件不打开 tab；handler 存在不等于可达；不宣称原生白板已支持。
- Required evidence: 菜单项列表、附件结果、无 whiteboard tab。
- Status: source-reviewed; execution planned.
- Disposition: pruned（保持 hidden 不变量，不恢复入口；入口注释 + 无其它 opener）。

### SC-PANE-18 Model trajectory pane bridge and content

- Setup: 两个 workspace 的 side pane 都挂载；task A 的菜单发起打开；准备大轨迹/搜索/错误。
- Action: 从任务右键/header 打开；重复点击；切到另一 workspace 再发请求；展开/全部展开、搜索命中导航、刷新、打开源目录、关闭。
- Assertions: 请求按 workspaceKey 到达目标 side pane；每 task 一个 tab；不串 workspace；空/错误真实；关闭不删轨迹数据。
- Required evidence: bridge requestId 消费、tab taskId、轨迹读取范围、搜索计数。
- Status: planned（source-reviewed）。

### SC-PANE-19 Developer tools gate and data isolation

- Setup: 分别清空/设置 `zcode:developer-tools:enabled` 与 `zcode:token-debug:enabled`；准备请求/网络事件。
- Action: 打开菜单/空态 launcher；切换偏好（同窗口/跨窗口 storage 事件）；切 tab 使 pane 非 active；关闭。
- Assertions: 偏好无项(null)/禁用值`0/false/off/no`无入口；空字符串等其它存值按当前规则启用；workspace全局单tab；非active/不可见/无task不poll；旧scope/service结果不盖新数据；关闭disposed+clearTimer不删日志，不默认曝raw。
- Required evidence: 菜单项、偏好键、pane 数据请求、日志脱敏。
- Status: planned（source-reviewed）。

### SC-PANE-20 Background bash output pane

- Setup: 一个长跑后台 Bash work；workspace 内另一个 work。
- Action: 从工具行打开输出；刷新；滚动暂停/恢复；打开 code viewer；关闭 pane；work 继续输出；work 结束后重开。
- Assertions: id 由 workspace/root/session/work 组成；同一 work 幂等；关闭不终止 work；输出读取按 root scope；结束后可重开读取。
- Required evidence: work 状态与输出、tab 幂等、关闭后 work 仍 running。
- Status: planned（source-reviewed）。

### SC-PANE-21 Quit, reload and hidden-resource boundaries

- Setup: 同时存在 side browser guest、side terminal、bottom terminal、运行中 session、workflow run；Desktop。
- Action: 折叠各面板；切 workspace；切 Automations/Plugin Store；关闭窗口到托盘；重载 renderer；真正 quit；quit 期间新输入。
- Assertions: 隐藏/切 scope 不杀 PTY/guest/run；重载 renderer 只重接已有 Host attachment；Automations 卸载底部 Terminal 时按当前源码 dispose 其 PTY（记录为当前行为）；quit 拒绝新输入 → 解 attachment → 结算/持久化 → disposeAll/子进程退出，无孤儿；不新增第二条 accepted queue。
- Required evidence: 进程树、Host attachment、PTY/guest 计数、退出顺序日志。
- Status: planned（source-reviewed）。

### SC-PANE-22 Office document previews (docx, doc, xlsx, xlsm, xls)

- Setup: 合成多 section DOCX（含 header/footer/footnote/表格/中文）、legacy DOC、多 sheet Excel（`.xlsx`/`.xlsm`/`.xls`，含公式显示）、损坏/超限文件、危险 link（`javascript:`/`file:`/控制字符）。
- Action: 从文件树/消息打开各后缀；DOCX 滚动/链接/选择；DOC 翻页；Excel 切 sheet、Home/End/左右键、滚动/选择；关闭再打开；切 source。
- Parametric branches: `ext ∈ {.docx,.doc,.xlsx,.xlsm,.xls}`、`state ∈ {normal,missing,tooLarge,parseError,dangerousLink}`、`remote ∈ {false,true}`。
- Assertions: 每个后缀走对应 kind；DOCX 保留 section/page/font/header/footer/footnote；Excel 只读、多 sheet 键盘导航、宏扩展不执行；legacy DOC 完整分页而非文本抽取；危险/外部 link 被净化或交给安全外部打开；旧 render 不覆盖新文档；关闭释放 render/observer。
- Required evidence: `getOfficeFilePreviewKind` 实际 kind、file service 读取 scope、文档 DOM/分页状态、link 动作与拒绝结果；原生需独立格式引擎证据。
- Status: planned（source-reviewed；原生 blocked:B02）。

## 未验证边界与回归入口

- 本域完整 UI/native/资源场景未执行；本轮已执行文件动作 guard、状态面板、行目标防护等局部纯逻辑断言，实际范围见 [validation.md](validation.md)。未逐体核实所有邻近测试，不把文件存在当 `passed`，也不反向断言这些模块没有逻辑测试；本账本场景继续 planned/source-reviewed。
- 现有相邻测试文件（`gitPaneFileActions` 的局部断言已执行；下列其余文件未在本轮执行，且都不构成本账本全链路证明）：[gitPaneFileActions.test.ts](../../../packages/ui/test/gitPaneFileActions.test.ts)、[gitGraphFilters.test.ts](../../../packages/ui/test/gitGraphFilters.test.ts)、[gitToolsEntryVisibility.test.ts](../../../packages/ui/test/gitToolsEntryVisibility.test.ts)、[fileLineAnchor.test.ts](../../../packages/ui/test/fileLineAnchor.test.ts)、[streamingMarkdownThrottle.test.ts](../../../packages/ui/test/streamingMarkdownThrottle.test.ts)、[conversationTurnRenderUnitsIncremental.test.ts](../../../packages/ui/test/conversationTurnRenderUnitsIncremental.test.ts)、[subagentHistoryDirectory.browser.test.ts](../../../packages/ui/test/subagentHistoryDirectory.browser.test.ts)。
- 主会话可安全执行的回归命令（仅 TypeScript 基线，不代表本账本通过）：`pnpm typecheck`、`pnpm lint`、`node scripts/test-desktop-regressions.mjs --list`。不要据 `--list` 声称执行了用例；默认 runner 含浏览器测试，`--native` 会开真实窗口，均不属于本任务。
- 原生阻断：浏览器全部 `blocked:B01`；PDF/Office/PPTX `blocked:B02`；Mermaid/公式特殊块 `blocked:B03`。隐藏项（treemapping、whiteboard）保持 hidden/pruned；`multi-file-diff` 是 hidden/compat/undefined，不恢复入口；旧类型或 renderer 存在不构成可达证据。
- 未验证的代表分支：真实 ConPTY 自然退出/quit 顺序、main guest 崩溃与 generation 换代、suspended/restoring ACK 时序、真实 IME/拖动/全屏媒体、远端同路径文件与浏览器 scope、4-pane 流式性能、所有浏览器 method 的真实副作用与取消竞态、`getVisibleSidePaneTabs` 两套 overload 的一致性与 `workflow-directory` 差异。
