# ND00 辅助与条件功能账本

## 范围、来源与共享合同

本账本以当前 `native/mygo` 检出源码为准，按 [ND00 共享合同](README.md) 记录内部业务入口。导航菜单、快捷键注册与 pane 布局由 [navigation.md](navigation.md) 与 [panes.md](panes.md) 负责；本文件只记录这些入口最终调用的业务 callback、条件 gate、owner、持久化与清理。范围包括 ND07 窗口平台动作、ND39 引导/OAuth/账户/subscription/quota/升级、ND40 自动化/闲时/已保存工作流中枢与 scheduler、ND41 Bots、ND42 导入迁移/帮助/About/更新/反馈、ND43 Treemapping、ND44 SSH/WSL/Docker/远端、ND45 手机 remote/relay/attachment 边界。

仅做只读源码审计与文档交付：不启动应用，不运行测试、浏览器、网络、登录、购买、部署，不读用户数据，不改产品/CLI/根工具链。`source-reviewed` 不等于 `passed`；所有正式场景执行状态均为 `planned`，原生实现保持 `planned` / `missing-native-evidence`。B01/B05 等阻断不因 ND00 放行。文内路径相对本文件所在目录，`../../../` 指向仓库根；链接后符号是当前实际源码符号。

每个动作至少回答：入口与动作、参数与可信 scope、实际 callback→hook/service/platform owner、成功结果、失败/取消/迟到/重复、持久化与清理、主 ND 与正式场景、现有测试实际断言。组内共享 owner、提交顺序、异常和清理由 `G-*` 合同补齐，条目显式引用。

隔离 key 统一为 `workspaceIdentity?.trim() || workspacePath`；文件操作、命令 cwd、Git 用 `workspacePath`；远端同时贯穿 `remoteSessionId`。UI 草稿、布局和投影与权威业务状态分开；隐藏/关闭视图、停止运行、断连和 quit 不是同一动作。

```text
用户入口 / 平台 gate
  └─ UI 草稿 / 在途意图 / pending（客户端所有）
       └─ hook/store 投影
            └─ service 公开端口 / 协议命令（带 identity/remoteSessionId）
                 └─ Host 路由、owner/lease、可信来源校验
                      └─ CLI admission / 服务事务（权威 owner）
                           └─ 事件、持久化、只读投影
                                └─ UI 对账、失败恢复、资源清理
```

### 事件顺序图 A：scheduler claim → main 路由 → Host 执行 → settle

```text
scheduler 进程（唯一 claim/settle owner，只读写 tasks-index）
  └─ AutomationRepo.claimDue / claimManualRuns / OffPeakTaskRepo.claimDue
       └─ upsertRunClaimed（runId = automationId:scheduledAt）
            └─ parentPort.postMessage(cron-dispatch-request | offpeak-dispatch-request)
                 └─ Desktop main 仅路由：resolveDispatchHost()，无 Host 则 transient 回执
                      └─ Host 执行 CronRun / OffPeakRun（createTask + sendPrompt，业务 owner）
                           └─ Host 回报 → main 转回 scheduler
                                └─ settleDispatchResult / settleOffPeakDispatchResult
                                     └─ 更新 automation_runs / next_run_at / retry 或 offpeak 状态
```

- Main 不保存 accepted queue、业务快照或第二套调度状态；窗口全关/Host 死亡时按 transient 退避，不另建定时器。
- `misfire` 宽限 5 分钟、轮询 20 秒、一次性任务错过即终态；`runAutomationNow` 的 store 同步锁只防 React 渲染延迟，服务端 single-flight 继续返回 `duplicate`。

### 事件顺序图 B：OAuth state 注册 → 外部授权 → 深链接/轮询 → 交换 → 登录态

```text
UI startLogin(provider)
  └─ oauthService.startOAuthWithPolling: 生成 generation/state/pollToken
       ├─ 同窗口新登录 → clearPendingState + 旧 flow generation 失效（旧回调返回 null/duplicate）
       ├─ platform.openExternal(authorizeUrl)
       └─ 两条互斥完成路径共用 runPendingSessionCompletion：
            ├─ platform.onOAuthCallback(deep link) → handleCallback(state 校验 → 交换)
            └─ setInterval 1s → pollPendingOAuth（过期/4xx 终止；5xx/断网保留下次轮询）
                 └─ 首胜者设置 user、providerFamilyDomain、刷新 provider/权益
                      └─ 迟到/重复 callback → duplicate/attribution，不覆盖已成功登录
  └─ cancel → oauthService.cancelPending → 清 pending/定时器/轮询标记；不伪造失败
```

- 取消、切换 flow、state 不匹配、过期都 fail-closed；登录成功由首个完成者拥有，迟到回调不得回滚。
- 本地 cached session 恢复只按缓存展示，避免短 token 把已登录用户打回未登录；启动仍刷新 provider facts。

### 事件顺序图 C：桌面 continuous 与手机 replayable 单业务 owner

```text
Desktop 窗口 Host（业务 owner / CLI admission）
  ├─ desktop-continuous：renderer attachment（窗口内 Local Host，同 workspace 共享）
  └─ web-remote-replayable：手机/Web attachment → 同一 Host/同一业务 session
       ├─ server/zcode-server-cli：/ws = terminal-client(replayable)
       ├─ /ws/host = trusted-host-relay，仅一次性 30s capability 首次消费
       └─ /ws/remote/:id = web 远程工作区桥接(replayable)
  └─ 恢复语义分开：continuous 重连不重放；replayable 按 seq/epoch/快照对账
       └─ 不新增客户端 accepted queue；owner/lease 与 stale run 防护保留
```

- 手机只复用已有 Host attachment，不另启 Host/Agent/remote session；relay/Main 只鉴权、配对、心跳、转发与 attachment 调度。
- 当前产品 UI 没有手机二维码/配对/连接状态控件；`WebRemoteControlDialog` 是 Bot Channel 配置入口，不是手机配对界面。底层 server capability、Host attachment registry 和 bot remote workspace 桥接仍在，不能因弹窗变化宣称远控全部删除。

## G-AUX 通用 owner、scope、错误与清理

- **身份与路由**：去重、绑定、缓存、队列、持久化和请求关联用 `workspaceIdentity?.trim() || workspacePath`；远端请求同时带 `remoteSessionId`。不按单一 `workspacePath` 匹配远端。
- **owner**：设置/偏好归 `settingService`；引导记录归 `onboardingRecordService`；OAuth 凭据归 `oauthService` + `credentialService`；自动化和闲时任务归 CLI/Host 事务与 tasks-index sqlite，scheduler 只 claim/settle；Bots 配置归 `botsService`，secret 只走 `credentialService` 引用；已保存工作流以磁盘/命令为权威，store 只是读缓存；反馈归本机 base `feedbackService`；远端连接归 Main 的 remote session registry 与窗口 Host attachment。
- **异步边界**：请求带 generation/requestId；迟到的旧 scope 结果丢弃，不写新 scope。取消是显式动作（`cancelPending`、`disposeRemoteSession`、`cancelFeedbackCreateSubmissionJob`、取消确认对话框），不能用 timeout 冒充同步。
- **错误**：可恢复错误保留当前事实并提示；不可恢复（OAuth 失效、credential 解密失败、remote session 丢失）fail-closed。权限/凭据错误不回退到更宽 scope。
- **持久化/清理**：关闭视图不等于删除；删除/解绑/登出/退出必须按各条目的真实存储清理；临时产物只留系统临时目录并在 finally 清理。

## ND39 首次引导、OAuth、账户、subscription/quota 与升级

### AUX-ON-01 onboarding trigger and record prefill

- Entry/action: 首次启动或用户/身份变化后判定 `shouldOnboard`；`OnboardingDialog` 是独立迁移向导，不由本路径自动打开。
- Gate/status: conditional；`settings` 已加载，`requested || (needsOnboarding === true && !dismissed)`；匿名记录先认领。
- Params/scope: `getDeviceId()`、当前 `userId`、settings 偏好；无 `remoteSessionId`。
- Callback → hook/service → owner: [useOnboardingTrigger.ts](../../../packages/ui/src/onboarding/useOnboardingTrigger.ts) `claimAnonymousRecord` → `shouldOnboard` → `getLatestEntry`/`applyLatestEntry`；owner 为 [onboardingRecordService.ts](../../../packages/services/src/onboarding/onboardingRecordService.ts) `createOnboardingRecordService`（`enqueueWrite` 串行、`atomicWriteText` 到 `getAppConfigDir()/onboarding-record.json`）。
- Result: 已有该用户记录则不展示；新用户/匿名转登录可触发；迟到预填不覆盖已编辑选择。
- Failure/cancel: 3 秒判定超时退回 `!hasStoredOccupation`；认领失败只 warn；`dismissOnboarding` 写 dismissed；服务缺失走旧 settings 判定。settings 与 record 不是同一事务。
- Task: ND39、ND06；scenario: SC-AUX-01；evidence: source-reviewed，logic/view/native planned.

### AUX-ON-02 occupation selection, continue and skip

- Entry/action: `OnboardingOccupationGrid.onSelect`、继续、职业页 skip。
- Gate/status: implemented；step=0；`OccupationValue` 或 null。
- Params/scope: 本地草稿；`markUserEdited` 后 setOccupation；skip 写 null 并进 step=1，不立即写服务。
- Callback → hook/service → owner: [OccupationOnboarding.tsx](../../../packages/ui/src/onboarding/OccupationOnboarding.tsx)；完成时才 `update({ onboardingOccupation })`。
- Result: 继续不写权威偏好；skip 是显式 null，保存完成时 settings 落 `other`、record 保留 null。
- Failure/cancel: saving 时禁用；关闭丢弃草稿，不提交。
- Task: ND39；scenario: SC-AUX-01；evidence: source-reviewed，view/native planned.

### AUX-ON-03 interface mode selection, skip and back

- Entry/action: `OnboardingModeSelector.onSelect`、模式页 skip、`OnboardingHeader.onBack`。
- Gate/status: implemented；step=1/2；`office | coding | null`。
- Params/scope: 本地草稿；office 选择重置 memory 默认；mode 仅保存时 `setInterfaceMode`。
- Callback → hook/service → owner: `OccupationOnboarding` → `useZCodeStore.setInterfaceMode`（运行时 UI 模式）与 settings 偏好分开。
- Result: 返回只改 step；skip 写 null 后 step=2。
- Failure/cancel: saving 时禁止重复动作；关闭不提交。
- Task: ND39、ND20；scenario: SC-AUX-01；evidence: source-reviewed，view/native planned.

### AUX-ON-04 memory and migration checkboxes

- Entry/action: 偏好页两个 checkbox。
- Gate/status: implemented；step=2；本地 boolean。
- Params/scope: memory 与 migration 都是草稿；`migration=true` 只在完成（非 skip）时 `requestOnboardingDialog("migration")`。
- Callback → hook/service → owner: [OccupationOnboarding.tsx](../../../packages/ui/src/onboarding/OccupationOnboarding.tsx) → `useZCodeStore.requestOnboardingDialog`。
- Result: memory 落 settings/record；migration 是独立 UI 请求，不写 record；主动任务推荐已下线，`proactiveSuggestionsEnabled` 固定 null。
- Failure/cancel: skip 不打开迁移；关闭不提交。
- Task: ND39、ND42；scenario: SC-AUX-01、SC-AUX-11；evidence: source-reviewed，view/file planned.

### AUX-ON-05 finish and preferences skip

- Entry/action: 最后页 `save(false/true)`。
- Gate/status: implemented；`savingRef` 单飞；`onboardingOccupation/memoryEnabled/interfaceMode/deviceMid/completedAt`。
- Params/scope: settings + record 两个写路径；record userId 由 Host 按登录态补全。
- Callback → hook/service → owner: `save` → 可选 `setInterfaceMode` → `update(...)` → 关闭/收起 → 可选 migration 请求 → `appendOnboardingRecord`（5 秒超时）→ `appendRecord` → `markOnboarded`。
- Result: settings 成功即结束本次引导；record 成功标记 onboarded。
- Failure/cancel: settings 拒绝显示 error 并释放 saving；record 拒绝只 warn，不回滚已保存偏好、不再次上报；`appendRecord` 不阻塞关页但保留记录重试语义。
- Task: ND39；scenario: SC-AUX-01；evidence: source-reviewed，service/file/native planned.

### AUX-ON-06 close and reopen

- Entry/action: `closeOnboarding`、Open Onboarding 快捷键、Escape、再次请求。
- Gate/status: implemented；`savingRef` 时拒绝关闭；显式 `requested` 与首次判定独立。
- Params/scope: `dismissed`、`newUserOnboardingOpen`、`dismissOnboarding(deviceMid)`。
- Callback → hook/service → owner: [OccupationOnboarding.tsx](../../../packages/ui/src/onboarding/OccupationOnboarding.tsx) → `useOnboardingTrigger`；record owner 同 G-AUX。
- Result: 关闭不改变职业/memory；再次请求只打开 UI，不清 record；已答用户再次打开按 record 最近作答预填。
- Failure/cancel: record 失败只 warn；移除键盘监听/预填与判定回写；Escape 与关闭同语义。
- Task: ND39、ND07；scenario: SC-AUX-01；evidence: source-reviewed，logic/native planned.

### AUX-OAUTH-01 unified login entry and providers

- Entry/action: 设置页 Model Provider 的 Connect/登录、配额/购买处的登录恢复、`WelcomeScreen` 的 LoginPanel；`requestLoginEntry(providerId?)` 打开登录入口。
- Gate/status: implemented；当前没有独立“应用登录”命令入口；账号菜单的升级/登录项已下线（只保留用量与登出）。
- Params/scope: `OAuthProviderId`、`purpose`、登录 attempt id；无 workspace/remoteSessionId。
- Callback → hook/service → owner: [WelcomeScreen.tsx](../../../packages/ui/src/WelcomeScreen.tsx) `startTrackedLogin` → [useOAuth.ts](../../../packages/ui/src/hooks/useOAuth.ts) `startLogin` → [oauthService.ts](../../../packages/services/src/oauth/oauthService.ts) `startOAuthWithPolling`；owner 为 `oauthService` + `credentialService`。
- Result: `platform.openExternal(authorizeUrl)`；等待/取消/错误由统一登录入口展示；成功后 `useRootOAuthEffects` 设置 user、providerFamilyDomain 并刷新。
- Failure/cancel: 取消 `oauthService.cancelPending`；provider 列表失败可重试；同 provider 已登录时 Connect 走刷新而非重复 OAuth。
- Persist/cleanup: pending state/定时器/轮询标记在取消/过期/成功后清理；凭据由 credential 端口持久化，不在 UI 明文保存。
- Task: ND39、ND31–ND33；scenario: SC-AUX-02；evidence: source-reviewed（`loginEntryRetirement.test.ts` 仅断言命令面板无 login、logout 保留），logic/native planned.

### AUX-OAUTH-02 deep-link callback and first-success ownership

- Entry/action: `platform.onOAuthCallback(url)`；`state`/flow 校验后交换凭据。
- Gate/status: implemented；state 必须匹配当前 pending；取消/切换 flow 后旧回调返回 null。
- Params/scope: URL `state`、provider、flowId；无 workspace/remoteSessionId。
- Callback → hook/service → owner: [useRootOAuthEffects.ts](../../../packages/ui/src/root/useRootOAuthEffects.ts) → `oauthService.handleCallback`；owner 同 AUX-OAUTH-01。
- Result: 成功设置 user/domain、刷新 provider 与权益、`markOAuthSuccess`；归因回调只缓存归因，不结束登录。
- Failure/cancel: state 不匹配/过期抛错；`duplicate`（轮询已胜）直接忽略；迟到 deep-link 失败不覆盖已成功登录（`shouldApplyOAuthPollingFailure` 守卫）。
- Persist/cleanup: `runPendingSessionCompletion` 串行化；首个完成者拥有；失败清 pending；不残留僵尸登录态。
- Task: ND39；scenario: SC-AUX-02；evidence: source-reviewed，logic/native planned.

### AUX-OAUTH-03 polling completion, expiry and cancel

- Entry/action: `oauthPollingActive` 时 1 秒间隔 `pollPendingOAuth`；取消按钮。
- Gate/status: conditional；仅 zai/bigmodel 使用 polling；其他 provider 走内部 start。
- Params/scope: flowId、pollToken、expiresAt/pollInterval；无 workspace 参数。
- Callback → hook/service → owner: [useRootOAuthEffects.ts](../../../packages/ui/src/root/useRootOAuthEffects.ts) → `oauthService.pollPendingOAuth`；owner 同 AUX-OAUTH-01。
- Result: pending 保持；success 与 deep-link 共用成功处理；过期/4xx 终止并提示；5xx/断网保留 flow 下轮重试。
- Failure/cancel: `cancelPending` 清定时器与 pending；成功后的轮询失败不再把 UI 打回失败；`status === "error"` 结束登录 attempt。
- Persist/cleanup: 轮询 timer 在组件卸载/成功后清理；不缓存原始 token 到 UI store。
- Task: ND39；scenario: SC-AUX-02；evidence: source-reviewed，logic/native planned.

### AUX-OAUTH-04 cached restore, logout and legacy cleanup

- Entry/action: 启动 `restoreCachedSessionState`；账户菜单 Logout；迁移用户 legacy 账号清理。
- Gate/status: implemented；`retireLegacyAccountStateOnce` 先清理官方版残留；登出须用户确认（运行中会话有额外文案）。
- Params/scope: active provider、user；无 workspace/remoteSessionId。
- Callback → hook/service → owner: [useRootOAuthEffects.ts](../../../packages/ui/src/root/useRootOAuthEffects.ts)、[useRootWorkspaceActions.ts](../../../packages/ui/src/root/useRootWorkspaceActions.ts) `handleLogout` → `oauthService.logout` → `ClearCodingPlanWebviewStorage` → `RelaunchApp`。
- Result: 缓存会话只决定展示态；登出清凭据、provider domain、webview storage；重启收敛所有窗口。
- Failure/cancel: 取消确认不登出；logout 失败保留错误并停止后续 command；legacy 清理失败只 warn，不阻断启动。
- Persist/cleanup: 凭据/cache、Coding Plan webview partition、provider family domain 一起清理；现测试 `legacyAccountRetirement.test.ts` 断言之决策与 command，不覆盖真实登出 UI。
- Task: ND39、ND33；scenario: SC-AUX-02；evidence: source-reviewed（`legacyAccountRetirement.test.ts`、`loginEntryRetirement.test.ts`），native planned.

### AUX-ACCT-01 account menu, usage and logout

- Entry/action: 侧栏底部账户菜单；用量摘要点击；Logout。
- Gate/status: implemented；当前菜单只保留用量与登出，升级/登录入口已下线。
- Params/scope: 当前 user、workspacePath；点击用量进入设置用量/额度视图。
- Callback → hook/service → owner: [WorkspaceSidebarFooter.tsx](../../../packages/ui/src/WorkspaceSidebarFooter.tsx) `WorkspaceSidebarFooterUsageSummaryContent` / `useWorkspaceSidebarFooterUsageSummaryState`；菜单项 `TID_SIDEBAR_CODING_PLAN_USAGE_BUTTON` 先 `setPendingSettingsUsageIntent()`，再 `onUsageClick`（打开 Settings）；owner 为 usage/settings services。
- Result: 用量摘要展示服务事实；点击打开 Settings 用量统计；登出走 AUX-OAUTH-04。
- Failure/cancel: 未登录显示恢复 loading 而不是伪造已登录；无 user 时登出项不渲染。
- Persist/cleanup: 无本地升级状态；不把 UI 预算/价格当服务事实。
- Task: ND39、ND38；scenario: SC-AUX-03；evidence: source-reviewed，view/native planned.

### AUX-ACCT-02 quota banner, context meter and upgrade entry

- Entry/action: `ConversationQuotaBanner` 的升级按钮、`StartPlanContextBalance` 的升级按钮、Session token 用量处的升级入口。
- Gate/status: conditional；仅服务给出 visible/kind 与可升级目标时显示；`CodingPlanEntryButton` 受统一 inventory gate 控制。
- Params/scope: providerId、quota state/model、funnelContext；无 workspace/remoteSessionId。
- Callback → hook/service → owner: [CodingPlanEntryButton.tsx](../../../packages/ui/src/settings/CodingPlanEntryButton.tsx) `useCodingPlanEntryGate` → [CodingPlanUpgradeDialogProvider.tsx](../../../packages/ui/src/settings/CodingPlanUpgradeDialogProvider.tsx) `openCodingPlanUpgrade`；owner 为 purchase inventory + provider settings。
- Result: inventory `ready` 才打开升级 webview；`loading` 禁用；`error` 点击只 retry，不继续购买。
- Failure/cancel: inventory 查询完成不自动重放被拦截点击；abort/unmount 不打开；不改写服务额度。
- Persist/cleanup: 升级 target/funnel 快照在打开时冻结；webview 每次打开隔离旧事件；关闭清 target。
- Task: ND39、ND20；scenario: SC-AUX-03；evidence: source-reviewed，service/view/native planned.

### AUX-ACCT-03 upgrade webview, purchase completion and login recovery

- Entry/action: `CodingPlanUpgradeDialog` → `CodingPlanEmbeddedWebviewDialog`；购买完成回传；未登录先登录后重开。
- Gate/status: conditional；`providerId`/products provider 可解析且 inventory ready；macOS 未签名等分支按平台决定安装/下载页。
- Params/scope: providerId、audience、teamPlanKey、funnelContext；账号边界由 `oauthService` 与 credential partition 决定。
- Callback → hook/service → owner: [CodingPlanUpgradeDialog.tsx](../../../packages/ui/src/settings/CodingPlanUpgradeDialog.tsx) → webview `onPurchaseComplete` → 关闭 → `providerSettingsService.refresh("coding-plan-purchase-complete")`；[codingPlanUpgradeLoginRecovery.ts](../../../packages/ui/src/settings/codingPlanUpgradeLoginRecovery.ts) 用 loginAttemptId 决定 reopen/discard。
- Result: 购买完成后关闭弹窗并刷新 provider/权益；登录成功且 attempt 匹配才重开；旧 attempt/失败/cancel 丢弃。
- Failure/cancel: 不伪造价格/额度/自动购买；webview 弱网不阻塞关闭；关闭即取消当前购买流程的 UI 状态。
- Persist/cleanup: 购买结果以服务端为准；webview storage 是独立持久 partition，登出/Unlink 时清理 `ClearCodingPlanWebviewStorage`。
- Task: ND39；scenario: SC-AUX-03；evidence: source-reviewed，service/native planned.

## ND40 自动化、闲时任务、已保存工作流与 scheduler

入口是 workspace 主视图 `WorkspaceShellLayout` 的 automations 主视图（非 Settings 侧栏）。`AutomationsSection` 同时承载“自动化 / 工作流”两个页签：`scheduled`、灰度命中或已有闲时任务时的 `idle`，以及 `dynamicWorkflowEnabled` 时的 `workflow`。Scheduler owner、Host 执行和 settle 见事件顺序图 A。

### AUX-AUTO-01 hub entry, tabs, filter and refresh

- Entry/action: `WorkspaceSidebar` 的 Automations 按钮（`TID_AUTOMATIONS_OPEN`，`automationsActive` 高亮）→ `handleOpenAutomationsMain` → `WorkspaceShellLayout` 的 automations 主视图；主视图 breadcrumb/页签、`Scheduled/Idle` tab、状态筛选、Refresh、模板。旧 Settings 侧栏 automations 分区不存在，不能回收。
- Gate/status: implemented；`idle` 仅在 `offPeakVisible`（非 remote 且灰度开启或已有任务）出现；`workflow` 受动态工作流灰度控制。
- Params/scope: `workspacePath`/`workspaceIdentity`；automation 列表跨项目展示，创建/编辑仍带目标项目。
- Callback → hook/service → owner: [WorkspaceShellLayout.tsx](../../../packages/ui/src/app-shell/WorkspaceShellLayout.tsx) → [AutomationsSection.tsx](../../../packages/ui/src/settings/AutomationsSection.tsx) `handleRefresh` → [automationManagementStore.ts](../../../packages/ui/src/store/automationManagementStore.ts) `refresh` → `agentService.listAllAutomations`；owner 为 Host/CLI 事务，store 只投影。
- Result: 切 tab 重置筛选；切 workspace 有缓存则后台刷新、无缓存显示 loading；运行历史 cache 清空。
- Failure/cancel: 旧 workspace/旧 requestId 的迟到结果丢弃；未连接 remote workspace 时运行历史跳转提示失败、保留当前页。
- Persist/cleanup: 页面页签偏好写 `automationsPageTabMemory`；不把列表缓存当服务端事实。
- Task: ND40；scenario: SC-AUX-05；evidence: source-reviewed，view/native planned.

### AUX-AUTO-02 create via manual, chat and template

- Entry/action: `AutomationCreateDropdown` 的 Via chat / Manually、空态模板、Offpeak 模板。
- Gate/status: implemented；创建数量受 `AUTOMATION_CREATE_LIMIT` 限制；remote/无项目时不误建到错 scope。
- Params/scope: title/cronExpr/prompt/modelSelection/mode/recurring/maxRuns/endAt/scheduleRule/目标 workspace；生成后由 Host 固定真实 schedule。
- Callback → hook/service → owner: `handleCreateManually` / `handleCreateViaChat` / `handleUseTemplate` → `createAutomation` → `agentService.createAutomation`；owner 为 Host/CLI。
- Result: 成功后重新拉全量列表；聊天创建使用当前协议，不合成绕过协议的文案。
- Failure/cancel: store 先以全量列表快速拒绝上限，服务层最终一致性兜底；失败保留表单/错误，不乐观插入假 automation。
- Persist/cleanup: 创建失败不改 operationId 之外的业务状态；模板预填是一次性草稿。
- Task: ND40、ND29–ND30；scenario: SC-AUX-05；evidence: source-reviewed，service/view/native planned.

### AUX-AUTO-03 edit, toggle, restart, run now and delete

- Entry/action: 列表/编辑页 actions menu、`setEnabled`、`restart`、`run now`、删除确认。
- Gate/status: implemented；`lifecycleStatus` 决定 restart/toggle 可用；run now 对活动 run 由 host single-flight 返回 duplicate。
- Params/scope: `automationId` 与 automation 自身 `workspacePath/workspaceIdentity`，不与视图当前 scope 混用。
- Callback → hook/service → owner: `handleEditSubmit`/`handleToggle`/`handleRestart`/`handleRunNow`/`handleDelete` → [automationManagementStore.ts](../../../packages/ui/src/store/automationManagementStore.ts) → `agentService.updateAutomation/setAutomationEnabled/restartAutomation/runAutomationNow/deleteAutomation`。
- Result: update/delete/toggle/restart 后回源列表；run now 返回 queued/duplicate/failed 并 toast；删除必须二次确认。
- Failure/cancel: 取消删除无服务调用；store 同步内存锁防连点，但不能代替 host 权威判重；失败保留列表事实。
- Persist/cleanup: `operationId` 按动作/id 标记禁用；runs 缓存按 automationId 记，切 workspace 清空。
- Task: ND40、ND15；scenario: SC-AUX-05；evidence: source-reviewed，service/view/native planned.

### AUX-AUTO-04 run history, session jump and delete run

- Entry/action: 编辑页/卡片运行历史、打开会话、删除 run。
- Gate/status: implemented；需要有效 automation 与目标 workspace。
- Params/scope: automationId/runId/sessionId + 目标 workspace identity；remote 目标未连接时不假装跳转成功。
- Callback → hook/service → owner: `loadRuns`/`deleteRun` → `agentService.listAutomationRuns/deleteAutomationRun`；`onOpenSession` 由上层导航打开目标会话。
- Result: runs cache 按 automationId 加载/force 刷新；删除 run 后强制 reload。
- Failure/cancel: 旧 workspace 结果丢弃；load 失败记 error 不覆盖列表；删除失败保留原历史。
- Persist/cleanup: 缓存只读；run 明细以 tasks-index/journal 为准；不因关闭 pane 删除历史。
- Task: ND40、ND46；scenario: SC-AUX-05；evidence: source-reviewed，service/native planned.

### AUX-OFFPEAK-01 gray eligibility, templates and new-task banner

- Entry/action: Automations `idle` tab、Offpeak 模板、New Task 页横幅、创建按钮。
- Gate/status: conditional；`offPeakVisible` 需非 remote 且（灰度 enabled 或已有任务）；`offPeakCreationEnabled` 还要求灰度 enabled；无 Coding Plan/额度/可用性不足时按钮置灰并给出原因。
- Params/scope: 当前 selected provider/connection、`codingPlanSupport`、`takeNumberAvailability`；remote workspace 不出创建入口。
- Callback → hook/service → owner: [AutomationsSection.tsx](../../../packages/ui/src/settings/AutomationsSection.tsx) `offPeakCreateGrey`、`OffPeakCreateButton`；owner 为 `codingPlanSubscriptionService.getOffPeakClientConfig` 与 `offPeakTaskService`。
- Result: 命中灰度且资格/取号 ready 才可创建；模板是预填草稿（一次性）。
- Failure/cancel: 初始化 single-flight 合并并发；资格/额度串行 drain，旧成功/旧失败都不发布；`loading/idle/error` 均禁入。
- Persist/cleanup: 横幅 dismissed 是本会话 UI 状态；跨重启重新判定；不缓存原始额度文本。
- Task: ND40、ND39；scenario: SC-AUX-06；evidence: source-reviewed，service/view/native planned.

### AUX-OFFPEAK-02 create, edit, pause, continue, cancel, delete and history

- Entry/action: `OffPeakEditView` 创建/编辑；卡片操作暂停/继续/取消/删除/清历史；打开 session。
- Gate/status: implemented（服务可用时）；创建仍需资格/取号；操作受 `operationId` 互斥。
- Params/scope: title/prompt/permissionMode/modelSelection/workspacePath/workspaceIdentity；id 为 `offpeak-*`；不写 automation 表。
- Callback → hook/service → owner: [offPeakTaskStore.ts](../../../packages/ui/src/store/offPeakTaskStore.ts) `createTask/updateTask/pauseTask/continueTask/cancelTask/deleteTask/deleteHistory` → `IOffPeakTaskService`；owner 为 Host offPeak 服务与 sqlite。
- Result: 成功 refresh 列表；失败按结构化 errorCategory（quota_3103/network/invalid_response/unknown）映射提示，不解析跨 RPC 文本。
- Failure/cancel: 传输失败收敛为 network；取消/删除是显式服务调用；不把“关视图”当取消。
- Persist/cleanup: Host `offPeakTaskSync` 写 sqlite，renderer 只读；scheduler 认领/派发/结算独立于 automation。
- Task: ND40、ND46；scenario: SC-AUX-06；evidence: source-reviewed，service/native planned.

### AUX-OFFPEAK-03 offpeak scheduling, recovery and backoff

- Entry/action: scheduler 20s tick 调 `OffPeakTaskRepo.claimDue`；Host 回报后结算。
- Gate/status: implemented；无 misfire-skip，退避/顺延不丢弃；进程内退避表重启重置。
- Params/scope: `offPeakTaskId`、prompt、permissionMode、modelSelection、conversationId；无第二套 accepted queue。
- Callback → hook/service → owner: [scheduler/index.ts](../../../packages/desktop/src/scheduler/index.ts) `handleOffPeakClaimed` → `parentPort.postMessage(offpeak-dispatch-request)` → [desktopCronScheduler.ts](../../../packages/desktop/src/main/desktopCronScheduler.ts) `resolveDispatchHost()` → `HostMessageTypes.OffPeakRun` → `settleOffPeakDispatchResult`。
- Result: 认领→Host 执行→回执→结算；无 Host 时 transient 退避；keep-awake 按执行中计数。
- Failure/cancel: 退出时释放认领；迟到结果按 offPeakTaskId 结算；Host 不可用不伪造完成。
- Persist/cleanup: 只读写 tasks-index；启动回收中断任务；renderer 不直接写 sqlite。
- Task: ND40、ND46、ND08；scenario: SC-AUX-04、SC-AUX-06；evidence: source-reviewed，native/scheduler planned.

### AUX-WF-01 saved workflow list, scope, args, run and history

- Entry/action: Automations 顶级“工作流”页签、项目/全局组、详情、Launch、运行历史、产物、移动/提升。
- Gate/status: conditional；`dynamicWorkflowEnabled` 才挂载中枢；项目档按 workspaceKey，全局档固定 `"global"`。
- Params/scope: `ZCodeAgentSavedWorkflowTarget`（scope、workspacePath/identity、name）、args、runId；磁盘是权威。
- Callback → hook/service → owner: [savedWorkflowStore.ts](../../../packages/ui/src/store/savedWorkflowStore.ts) `load` → `agentService.listSavedWorkflows/listSavedWorkflowRuns`；Launch 经 [useSavedWorkflowLauncher.ts](../../../packages/ui/src/settings/saved-workflows/useSavedWorkflowLauncher.ts) 在目标项目建空会话后发 `startSavedWorkflow` 命令（name/scope/args）。
- Result: 列表/运行历史并行；运行历史失败不拖垮列表；launch 只走协议，不合成聊天文案；产物 chips 打开 workflow-artifact tab。
- Failure/cancel: 旧 JSON-RPC `-32602` 区分“旧 agent 不支持”；缓存 bypass/force 刷新；无 args 不带 args 键；无效条目保留 invalid 展示。
- Persist/cleanup: in-flight Promise 按 workspaceKey 复用；写入仍由命令/磁盘完成；关闭中枢不删除工作流或运行记录。
- Task: ND40、ND29–ND30；scenario: SC-AUX-07；evidence: source-reviewed，service/native planned.

### AUX-SCHED-01 automation claim, misfire, manual run and settle

- Entry/action: 常驻 scheduler（Electron utilityProcess）20s 轮询；用户 run now 触发 manual run。
- Gate/status: implemented；自动化只能由 scheduler claim/settle；Main 仅路由；Host 执行业务。
- Params/scope: automationId、workspaceKey、runId、trigger（schedule/manual）、nextRunAt/retryAt；`modelSelection` 意图由 Host 首次有效固定。
- Callback → hook/service → owner: scheduler `repo.claimDue`/`claimManualRuns`/`upsertRunClaimed` → `cron-dispatch-request` → main `HostMessageTypes.CronRun` → Host `createTask+sendPrompt` → `cron-dispatch-result` → `settleDispatchResult`；owner 为 scheduler + tasks-index 事务。
- Result: 到点/手动成功累计 run、推进 next_run_at；misfire 记 skipped 并重算（一次性任务 finalize 为 null）；无 Host transient 退避。
- Failure/cancel: 进程重启靠 claimDue 僵尸回收；`settle` 失败只记日志不双写；不另建原生定时器重复 dispatch。
- Persist/cleanup: `runId=automationId:scheduledAt` 稳定；`dispatchAttempts/retryAt` 落库；退出等待真实子进程终点。
- Task: ND40、ND46、ND08；scenario: SC-AUX-04；evidence: source-reviewed，scheduler/native planned.

## ND41 Bots：provider 静态全集与渠道运行

静态全集是 [botsUi.ts](../../../packages/ui/src/botsUi.ts) `BOT_PROVIDERS: BotProviderEntry[]`，8 项；`implemented=true` 5 项。新建 Bot 网格在 [BotsDialog.tsx](../../../packages/ui/src/BotsDialog.tsx) 用 `BOT_PROVIDERS.filter(provider => provider.id !== "webhook")` 显示 7 个按钮：4 个可用 + 3 个 disabled/comingSoon。webhook 不出现在新建网格，但已有 config 仍可列出、选择、编辑、启停、secret、范围、reply、删除。允许命令编辑 UI 当前注释隐藏，不能恢复。QR 是第三方渠道接入 QR，不是手机 Host attachment。

### AUX-BOT-weixin Weixin

- Registry: botProviders; key: weixin; task: ND41; scenario: SC-AUX-08.
- Registry: remoteControlBotEntries; key: weixin; task: ND41; scenario: SC-AUX-09.
- provider id `weixin`；implemented=true；新建网格可用；四渠道远控入口 `handleOpenBotEntry("weixin")` → `resolveBotProviderEntry`（已有则 select，否则一次 create）；详情 `handleStartWeixinRegistration` → `botsService.beginWeixinRegistration`，串行 `pollWeixinRegistration`（长等待，不用 setInterval 堆叠）。
- 成功：`saveBot(..., { credentialValue: botToken })` 写 secret 引用，`providerUserId/displayName` 取 botId；清理 QR 临时状态；已有 credential 但未激活时用 `getBotStates`。
- 失败：过期/失败保留终态并允许重启；QR 与 `/bind` 是两阶段；UI 清掉过期 QR 不删除 bot。
- Task: ND41；scenario: SC-AUX-08、SC-AUX-09；evidence: source-reviewed，native planned.

### AUX-BOT-feishu Feishu

- Registry: botProviders; key: feishu; task: ND41; scenario: SC-AUX-08.
- Registry: remoteControlBotEntries; key: feishu; task: ND41; scenario: SC-AUX-09.
- provider id `feishu`；implemented=true；新建可用；四渠道入口 `handleOpenBotEntry("feishu")` → select/create；`beginFeishuRegistration({domain:"feishu"})` → `pollFeishuRegistration({deviceCode,domain,pollDomain})`。
- 成功：保存 `feishuAppId` 与 credential 引用；接入凭据与私聊绑定分开；有 credential 无 `providerUserId` 时自动续 `/bind`（30 秒）。
- 失败：QR 轮询 error 保留状态；保存失败 toast；不把 App Secret 写明文配置。
- Task: ND41；scenario: SC-AUX-08、SC-AUX-09；evidence: source-reviewed，native planned.

### AUX-BOT-lark Lark

- Registry: botProviders; key: lark; task: ND41; scenario: SC-AUX-08.
- Registry: remoteControlBotEntries; key: lark; task: ND41; scenario: SC-AUX-09.
- provider id `lark`；implemented=true；新建可用；四渠道入口 `handleOpenBotEntry("lark")` → select/create；复用 `isFeishuBotProvider` 接入，但 begin domain=lark（地区/授权域不与 feishu 混同）。
- 成功：QR → `saveBot` → 独立 `/bind`；`getBotProviderRegionTagLabelId` 给 Lark 标 zai 区域。
- 失败：domain/凭据错误 fail-closed；QR 与 bind 阶段不合并。
- Task: ND41；scenario: SC-AUX-08、SC-AUX-09；evidence: source-reviewed，native planned.

### AUX-BOT-telegram Telegram

- Registry: botProviders; key: telegram; task: ND41; scenario: SC-AUX-08.
- Registry: remoteControlBotEntries; key: telegram; task: ND41; scenario: SC-AUX-09.
- provider id `telegram`；implemented=true；新建可用；四渠道入口 `handleOpenBotEntry("telegram")` → select/create；`handleSaveSecret` 保存 token；无绑定用户时自动 `/bind`；BotFather 外链只经 `platform.openExternal`。
- 失败：secret 失败 toast；bind 过期/重复由状态机处理；不是 QR 注册 provider。
- Task: ND41；scenario: SC-AUX-08、SC-AUX-09；evidence: source-reviewed，native planned.

### AUX-BOT-dingding DingTalk

- Registry: botProviders; key: dingding; task: ND41; scenario: SC-AUX-08.
- provider id `dingding`；implemented=false；精确 key 为 **dingding**（不是 dingtalk）；新建网格可见 disabled/comingSoon，`onClick` 不调用 `handleAddBot`；四渠道远控数组无此项。
- UI 类型 `BotProviderEntryId = BotProvider | "dingding"` 的占位不证明运行 adapter 可用；不执行创建/登录。
- Task: ND41；scenario: SC-AUX-08；evidence: source-reviewed，原版 unavailable，native planned（保持拒绝）.

### AUX-BOT-discord Discord

- Registry: botProviders; key: discord; task: ND41; scenario: SC-AUX-08.
- provider id `discord`；implemented=false；新建网格可见 disabled/comingSoon；四渠道远控无此项；兼容类型存在不证明运行时可用。
- Task: ND41；scenario: SC-AUX-08；evidence: source-reviewed，原版 unavailable，native planned（保持拒绝）.

### AUX-BOT-wecom WeCom

- Registry: botProviders; key: wecom; task: ND41; scenario: SC-AUX-08.
- provider id `wecom`；implemented=false；新建网格可见 disabled/comingSoon；四渠道远控无此项；不恢复企业微信接线。
- Task: ND41；scenario: SC-AUX-08；evidence: source-reviewed，原版 unavailable，native planned（保持拒绝）.

### AUX-BOT-webhook Webhook

- Registry: botProviders; key: webhook; task: ND41; scenario: SC-AUX-08.
- provider id `webhook`；implemented=true 但 **新建入口 hidden**：被上述 filter 排除；不在四渠道远控数组。
- `handleAddBot` 对 webhook 有默认 auth header `x-zcode-bot-secret` 分支，但当前无可见新建按钮证据；已有 config 仍可列出、详情/rename/启停/secret/范围/reply/删除。
- 服务端 `POST /api/bots/:provider[/:botId]` 只接受 webhook HTTP callback；无 `IBotsService` 返回 503，400/401/503 透传。
- Task: ND41；scenario: SC-AUX-08；evidence: source-reviewed，native planned.

### AUX-BOT-REPLY-MODES reply granularities

- Registry: botReplyModes; key: assistant_changes; task: ND41; scenario: SC-AUX-08.
- Registry: botReplyModes; key: assistant_toolcalls_changes; task: ND41; scenario: SC-AUX-08.
- Registry: botReplyModes; key: summary_changes; task: ND41; scenario: SC-AUX-08.
- Registry: botReplyModes; key: streaming_card; task: ND41; scenario: SC-AUX-08.
- 源数组为 [botsUi.ts](../../../packages/ui/src/botsUi.ts) `BOT_REPLY_GRANULARITIES`；每项 metadata：`assistant_changes` → `bots.replyGranularity.assistantChanges` / `.description`；`assistant_toolcalls_changes` → `bots.replyGranularity.assistantToolcallsChanges` / `.description`；`summary_changes` → `bots.replyGranularity.summaryChanges` / `.description`；`streaming_card` → `bots.replyGranularity.streamingCard` / `.description`。默认项固定为数组第一项 `assistant_changes`。
- Entry/action: Bot 详情 `SettingsGroupCard` 内的 `BotReplyGranularityCard`；`patchSelectedBot` → `saveBot({ replyMode })`。
- Gate/params: 候选由 `getBotReplyGranularitiesForProvider(provider)` 通过 shared `getSupportedBotReplyGranularities` 过滤；当前值不受支持时 `getBotReplyGranularityEntryForProvider` 回落该 provider 首项或 `DEFAULT_BOT_REPLY_GRANULARITY_ENTRY`。
- Callback → hook/service → owner: [BotsDialog.tsx](../../../packages/ui/src/BotsDialog.tsx) `BotReplyGranularityCard` → `saveBot` → `botsService.saveBot`；owner 为 bots 配置服务，不是渠道运行态。
- Result/failure: 保存后刷新 config；不支持的 provider/值不显示为可选；保存失败保留旧 replyMode 并 toast；关闭/切 scope 不写迟到结果。
- Task: ND41；scenario: SC-AUX-08；evidence: source-reviewed（`botsUi.ts` 符号），native planned.

### AUX-REMOTE-ENTRIES WebRemoteControlDialog boundary

- 覆盖来源：`remoteControlBotEntries` 的 4 个真实 key `weixin`、`feishu`、`lark`、`telegram` 已分别在对应 provider entry 的 Registry 行声明；本汇总不重复声明 Registry，避免覆盖读取重复计数。
- 唯一直接 UI caller：`WorkspaceWebRemoteControlTrigger`，由 `WorkspaceSidebarFooter` 在 `isDesktop && workspacePath` 渲染；实际挂载点是 `WorkspaceSidebar`（`SettingsPage` 的 footer 不传 `workspacePath`，故不渲染该 trigger）。App.tsx、titlebar/WorkspaceHeader、SettingsPage 均无其他手机 remote caller。
- 行为：`handleOpenBotEntry(provider)` 设 `entryProvider` 打开 `BotsDialog`；`handleOpenBotsDialog` 不指定 provider 打开总配置；两者都只打开 Bot 配置，不创建 phone pairing/attachment。
- 边界：弹窗没有手机 QR、配对码、连接状态或 attachment 控件；底层 server `/api/rpc-host-capability`、`/ws/host`、`/ws/remote/:id` 与 Host attachment registry 仍存在（见 ND45）。
- Task: ND41、ND45；scenario: SC-AUX-09；evidence: source-reviewed，native planned.

## ND45 手机 remote、relay、认证与 replayable 恢复

### AUX-PHONE-01 web client reachability and entry

- Entry/action: Web client 通过 `?remote=<id>` 连接 `/ws/remote/:id`，普通 `/ws` 连接 server 本地工作区；server 提供 `/api/server-info` 与 `/api/connect-remote`。
- Gate/status: implemented 于 server/web 层；当前 Desktop renderer 没有手机配对/二维码/连接状态产品 UI。
- Params/scope: `remoteId`、`ServerRemoteInfo.workspaces`、WebSocket origin；`workspaceIdentity` 由 server 返回。
- Callback → hook/service → owner: [web/main.tsx](../../../packages/web/src/main.tsx) `resolveWebBootstrap`；[server/http.ts](../../../packages/server/src/http.ts) `setupChannelServer`；owner 为 server services 与 Host attachment。
- Result: `web-remote-replayable` 客户端可读/执行 server 暴露的服务；普通 `/ws` 永远是 terminal-client，旧 mode header 不能提权。
- Failure/cancel: 无 remote id 时 `/ws` 本地模式；remote 连接不存在 `4004`，缺 id `4000`；一个 `remoteId` 只消费一次。
- Persist/cleanup: server 内存 `remoteConnections` 取出即删；不保存业务 queue/snapshot。
- Task: ND45、ND44、ND08；scenario: SC-AUX-15；evidence: source-reviewed，native/server planned.

### AUX-PHONE-02 trusted-host capability and relay role

- Entry/action: `POST /api/rpc-host-capability` 签发一次性 capability；`/ws/host` 握手时消费。
- Gate/status: implemented；TTL 30 秒、一次性；不可重放。
- Params/scope: header `x-zcode-rpc-host-capability`；`clientMode=desktop-continuous` → `trusted-host-relay`，其他 → `terminal-client`。
- Callback → hook/service → owner: [hostCapability.ts](../../../packages/server/src/hostCapability.ts) `createHostCapabilityStore`；[server/http.ts](../../../packages/server/src/http.ts) `/ws/host`；`ProviderProvisioningTargetService` 仅 trusted host 可用。
- Result: 首次且 TTL 内的 capability 获得 trusted-host role；desktop 侧 “relay” 只搬运下游 clientHello 与 topic，不复制业务事实。
- Failure/cancel: 过期/重放/缺 header 返回 401；`terminal-client` 不能写 provisioning target。
- Persist/cleanup: capability 仅 server 进程内存，消费/过期即删；不写用户数据。
- Task: ND45、ND08；scenario: SC-AUX-15；evidence: source-reviewed，native planned.

### AUX-PHONE-03 host attachment, owner/lease and recovery split

- Entry/action: Desktop 窗口 Host attachment registry；手机/remote attachment 通过 `AttachServicePort`/`attachRemoteWorkspaceSessionHost`。
- Gate/status: implemented 于 Host/Main；UI 只暴露 Bot 渠道，不提供手机 attachment 控件。
- Params/scope: `attachmentId`、`requestId`、`scope`（local/remote，含 remoteSessionId/workspacePath/workspaceIdentity）、`clientMode`、`generation`。
- Callback → hook/service → owner: [windowHostAttachmentRegistry.ts](../../../packages/desktop/src/host/windowHostAttachmentRegistry.ts) `attach/detach/detachRemoteSessionAttachments/detachStaleRemoteSessionAttachments`；[desktopRemoteSessions.ts](../../../packages/desktop/src/main/desktopRemoteSessions.ts) `attachRemoteWorkspaceSessionHost`；owner 为窗口 Host。
- Result: 同 attachmentId 新端口替换旧端口并释放旧 handle；remoteSessionId 精确 detach；remote + desktop-continuous 走 attachable/closed 校验。
- Failure/cancel: scope 校验失败不影响同 attachmentId 现有端口；窗口不匹配/离线/identity 不匹配 fail-closed；stale run/迟到回报保留 guard。
- Persist/cleanup: attachment 是内存/端口生命周期，窗口关闭/换 remote/dispose 时释放；不把 pending optimistic 恢复成 accepted。
- Task: ND45、ND08、ND46；scenario: SC-AUX-15；evidence: source-reviewed，native planned.

### AUX-PHONE-04 bot remote workspace bridge

- Entry/action: Bot 渠道在目标 remote workspace 上创建/重连 logical session，并把它 attach 给 Host。
- Gate/status: conditional；由 Bot 调用，不是手机配对入口。
- Params/scope: `target`、`workspacePath/identity`、requestId；`clientMode="web-remote-replayable"`；`workspaceKey=workspaceIdentity`。
- Callback → hook/service → owner: [desktopRemoteSessions.ts](../../../packages/desktop/src/main/desktopRemoteSessions.ts) `reconnectBotRemoteWorkspaceSession`/`createBotRemoteWorkspaceRuntimePort` → [main/index.ts](../../../packages/desktop/src/main/index.ts) 调用；[botRemoteWorkspaceBridge.ts](../../../packages/services/src/bots/botRemoteWorkspaceBridge.ts) 注册到 bots service。
- Result: 已有匹配 session 复用；没有则创建一次；bot 回复走 workspace 级事件，避免只监听本地 taskId relay。
- Failure/cancel: 无 attachable session 时抛错；remote 断线 → route `attachmentState=closed`；不另起 Agent/Host。
- Persist/cleanup: route 随窗口/remote dispose 清理；不保存 bot 业务 queue。
- Task: ND45、ND41、ND08；scenario: SC-AUX-15、SC-AUX-09；evidence: source-reviewed，native planned.

## ND42 导入/迁移、帮助/About/更新/反馈

### AUX-MIG-01 onboarding session migration and external agent import

- Entry/action: 引导偏好页勾选 migration 后 `requestOnboardingDialog("migration")` → `OnboardingDialog`；wizard 步骤：session → skills-import → mcp-import → commands-import → agents-file → migration（plugins-import 未启用）。
- Gate/status: conditional；`isDesktop` 才支持 Claude 会话扫描/导入；无 Settings 侧栏 migration 项，但 handler/引导路径保留。
- Params/scope: `workspacePath/workspaceIdentity`、range 7d/30d/90d/all、limit 1–500、workspaceFilter all/current；导入目标为当前上下文 workspace。
- Callback → hook/service → owner: [OnboardingDialog.tsx](../../../packages/ui/src/onboarding/OnboardingDialog.tsx) → [useClaudeSessionMigration.ts](../../../packages/ui/src/hooks/useClaudeSessionMigration.ts) `scan` → `zcodeTaskService.scanImportableClaudeSessions`、`importSelectedSessions` → `zcodeTaskService` 导入事务；外部 Agent 文件走 `useOnboardingAgentsFileMigration` / settingsSyncService。
- Result: 预检候选、选择/全选/清空、导入结果；成功写入会话/配置；迁移步骤可跳过。
- Failure/cancel: 扫描/导入错误在步骤内展示；取消/关闭不提交未确认导入；不支持平台显示 desktopOnly，不伪造成功。
- Persist/cleanup: 导入以真实任务/配置存储为准；目标路径不覆盖错文件；临时选择状态随关闭清除。
- Task: ND42、ND39；scenario: SC-AUX-11；evidence: source-reviewed，service/file/native planned.

### AUX-MIG-02 settings migration section retained handler

- Entry/action: `MigrationSection` 组件（settings migration handler）；当前 Settings 导航无 migration 侧栏项。
- Gate/status: conditional；`supportState.supported`（Desktop）才可 scan/import；否则 alert。
- Params/scope: 同 AUX-MIG-01；`workspaceIdentity` 用于 current 过滤。
- Callback → hook/service → owner: [MigrationSection.tsx](../../../packages/ui/src/settings/MigrationSection.tsx) → `useClaudeSessionMigration`；owner 同 AUX-MIG-01。
- Result: 扫描候选、选择、导入、结果/错误卡。
- Failure/cancel: scan/import 期间禁用筛选/导入；失败不清空已有候选；关闭不执行导入。
- Persist/cleanup: 不写 UI 选择到服务端；导入后按服务事实刷新。
- Task: ND42；scenario: SC-AUX-11；evidence: source-reviewed，view/file planned.

### AUX-HELP-01 help menu, product docs, resource manager, update and about

- Entry/action: `WorkspaceHelpMenuButton` 下拉：Product Docs、Resource Manager（Desktop）、Check for Updates/Downloaded（Desktop）、About（Desktop）。
- Gate/status: implemented；Web 不渲染 resource manager/About/update；`isDesktop` 由挂载处注入而非嗅探。
- Params/scope: 无 workspace 业务参数；只调用平台端口。
- Callback → hook/service → owner: [WorkspaceHelpMenuButton.tsx](../../../packages/ui/src/WorkspaceHelpMenuButton.tsx) `createHelpMenuActionHandlers` → `platform.openExternal(ZCODE_PRODUCT_DOCS_URL)`；`platform.executeDesktopCommand(OpenResourceManager | ShowAbout | CheckForUpdates)`；[useDesktopUpdateMenu.ts](../../../packages/ui/src/hooks/useDesktopUpdateMenu.ts) 订阅 `onUpdateStateChanged`/`getUpdateState`。
- Result: 外链走安全平台端口；资源管理器/About 由 Main 原生窗口/对话框；更新项按 main 状态显示 disabled/label。
- Failure/cancel: 菜单关闭不丢焦点；About 打开前先释放菜单焦点（`onCloseAutoFocus`）；无 update state 不伪造可用。
- Persist/cleanup: 菜单 pendingAboutRef 一次性；update 订阅随 menu 卸载释放。
- Task: ND42、ND07；scenario: SC-AUX-12；evidence: source-reviewed，native planned.

### AUX-HELP-02 about dialog

- Entry/action: Help menu About → `DesktopCommandIds.ShowAbout` → Main 发 `onOpenAboutDialog(payload)`。
- Gate/status: implemented；Web/无 platform 订阅能力时默认不展示且 SSR 不订阅。
- Params/scope: `DesktopAboutDialogPayload { appVersion, optimizedForAppleSilicon }`；无业务数据。
- Callback → hook/service → owner: [AboutDialogHost.tsx](../../../packages/ui/src/AboutDialogHost.tsx) `platform.onOpenAboutDialog`；owner 为 Main 原生对话框 payload，renderer 只展示。
- Result: 品牌、真实版本、版权年份、Apple Silicon 条件文案、唯一 OK 按钮；Enter 关闭（避开 IME）。
- Failure/cancel: 无订阅能力不渲染；payload 版本按文本转义，不执行 HTML；关闭恢复前焦点。
- Persist/cleanup: 无持久化；焦点引用只保留到关闭动画。
- Task: ND42、ND07；scenario: SC-AUX-12；evidence: source-reviewed（`packages/ui/test/aboutDialogHost.test.ts` 断言文案/单 SVG/单按钮/转义/SSR 不订阅；`packages/desktop/test/aboutDialog*.test.ts` 为 desktop 测试，native About 需显式 `--native`），native planned.

### AUX-UPD-01 update check, download, cancel, skip and restart

- Entry/action: Help 菜单更新项、`UpdateStatusDialogController` 下载/取消/跳过/重启、自动下载偏好。
- Gate/status: conditional；`isDesktop` 且 `shouldShowDesktopUpdateEntry`；macOS 未签名主操作降级为打开下载页。
- Params/scope: `UpdateStatePayload`（kind/displayVersion/progress/releaseNotes/skippable）、autoDownload 偏好；无 workspace 业务状态。
- Callback → hook/service → owner: [UpdateStatusDialogController.tsx](../../../packages/ui/src/UpdateStatusDialogController.tsx) → `platform.downloadUpdate/cancelUpdateDownload/skipUpdateVersion/quitAndInstallUpdate/setAutoDownloadAndInstallUpdates/openUpdateDownloadPage`；owner 为 Main/electron-updater。
- Result: 真实阶段跟随 main 广播；重启前若 `runningAgentSessionCount > 0` 必须确认；跳过版本关闭弹窗。
- Failure/cancel: IPC 失败释放 in-flight；取消下载只发命令；下载/取消 1.5 秒超时释放按钮但不伪造完成；restart 成功后保持 pending 直到应用退出。
- Persist/cleanup: release notes 仅内存缓存 8 条；自动下载偏好由 Main 持久化；`onPostUpdateReleaseNotes` 在 Root 静默 ack，不强制弹窗。
- Task: ND42、ND07、ND49；scenario: SC-AUX-12；evidence: source-reviewed，native planned.

### AUX-FB-01 feedback center submit, tickets, screenshots and upload

- Entry/action: 应用级 `platform.openFeedback()`、`onOpenFeedbackDialog`（提交页）、`onOpenTicketsPanel`（工单页）；Quick Pick 的 Feedback。
- Gate/status: implemented；反馈固定走本机 base `feedbackService`，不随 remote workspace 断连代理失效。
- Params/scope: 描述、contact 偏好、截图（上限）、includeLogs、modelContext（当前模型上下文）；无 workspace identity 强制上传。
- Callback → hook/service → owner: [App.tsx](../../../packages/ui/src/App.tsx) `handleOpenFeedback`/`platform.onOpenFeedbackDialog`/`onOpenTicketsPanel` → [feedbackStore.ts](../../../packages/ui/src/feedback/feedbackStore.ts) `openSubmit/openTickets`；[FeedbackCenter.tsx](../../../packages/ui/src/feedback/FeedbackCenter.tsx) → `feedbackService` 创建 submission job；截图来自本地文件选择/拖入草稿（`FeedbackScreenshotPicker`），模型 context 来自当前 config options（`readCurrentAgentModelContext`）。
- Result: 提交进度、后台上传 indicator、成功转工单、失败可重试；工单列表只读服务事实。
- Failure/cancel: 取消 job 调 `cancelFeedbackCreateSubmissionJob`；关闭对话框不伪造中止已开始上传；未确认不上传截图/日志；敏感数据过滤按表单提示与预览。
- Persist/cleanup: contact 偏好本地保存；screenshots 是本地草稿，提交后清理；job 状态不跨 scope 混用。
- Task: ND42、ND38；scenario: SC-AUX-12；evidence: source-reviewed，service/view/native planned.

## ND44 SSH/WSL/Docker/远端服务与 ND07 窗口平台动作

### AUX-REMOTE-01 remote connection entries, kind and platform gate

- Entry/action: 当前可达 entry 是 ① `ChatEmptyState` 的 workspace preview 菜单项（`TID_COMPOSER_REMOTE_CONNECTION`，`remote.trigger`）；② `WorkspaceSidebar` 项目 “+” 下拉的 `onOpenRemoteWorkspace`；③ Root 对 WSL UNC 路径等显式 `handleOpenRemoteConnection`。`SSHDialog`（导出别名 `RemoteConnectionDialog`）由这些 entry 打开，`hideTriggerWhenClosed`。**旧 sidebar 的独立 SSH 按钮已整段注释隐藏**（[WorkspaceSidebar.tsx](../../../packages/ui/src/WorkspaceSidebar.tsx) 的 `showRemoteConnectionEntry` 注释块），不能当作仍可见入口。
- Gate/status: conditional；`allowRemoteWorkspace` 且 `useRemoteConnectionEntryVisibility()` 当前恒 true；kind 固定 ssh，Windows Desktop 额外 wsl，docker 始终展示（懒探测）。
- Params/scope: `RemoteTarget.kind/host/port/username/auth/assetInstallMode/password/privateKey/wslDistro/wslUser/dockerContainer/sshConfigAlias`；`localWorkspacePath` 仅用于同步本地技能/MCP/插件。
- Callback → hook/service → owner: [SSHDialog.tsx](../../../packages/ui/src/SSHDialog.tsx) `buildRemoteTarget` → `useRemoteConnectionForm`；`handleConnectRemote` → `platform.connectRemote`；owner 为 Main remote session registry 与 server remote backend。
- Result: 进入 connecting 步骤，成功得到 `sessionId` 并进入目录选择；无必填项只在 settings 步骤 warning，不进入错误态。
- Failure/cancel: 重复点击在事件入口再判 loading；关闭 connecting 调 `cancelPendingRemoteConnection`；已连接未选目录关闭需确认并 `disposeRemoteSession`。
- Persist/cleanup: 表单密码/私钥是内存草稿；连接日志随 requestId；关闭重置 step/session/logs；不把未确认 session 留在 registry。
- Task: ND44、ND09；scenario: SC-AUX-13；evidence: source-reviewed，native planned.

### AUX-REMOTE-02 SSH auth, host verification, asset deploy and cancel

- Entry/action: settings 步骤 Connect；deployment logs；cancel/retry/back。
- Gate/status: implemented；SSH password/privateKey（可选 passphrase）、SSH config alias；资产安装模式；主机密钥校验由 server backend。
- Params/scope: target + asset package；requestId；无 workspace identity（连接后才有）。
- Callback → hook/service → owner: [server/remote/ssh-backend.ts](../../../packages/server/src/remote/ssh-backend.ts)、`sshAuth.ts`、`remoteAssetInstaller.ts`、`remoteDeployLock.ts`、`handshake.ts`；Main `desktopRemoteSessions.ts` 管理 pending/route。
- Result: 远端 zcode server/agent 资产部署并握手；成功后 route attachable。
- Failure/cancel: 认证/主机失败/版本不匹配/部署失败回 error step；取消 requestId 中断 pending；部署锁避免同目标重复；证书/TLS 失败 fail-closed。
- Persist/cleanup: 连接凭据仍由 credential/平台输入处理，不写日志；pending connect 清理；失败释放子进程/端口。
- Task: ND44；scenario: SC-AUX-13；evidence: source-reviewed，native/remote planned.

### AUX-REMOTE-03 WSL/Docker detection, selection and remote directory

- Entry/action: kind=wsl/docker 的表单；WSL distro/user、Docker container/manual container；refresh；目录选择。
- Gate/status: conditional；WSL 仅 Windows Desktop；Docker 始终展示但探测可失败；`desktopRuntimeEnv.ts` 动态导入 `@zcode/server/remote` 探测。
- Params/scope: distro/user、container、manual container、`isWindowsDesktop`；目录经 remote `fileService.resolvePath` realpath 归一。
- Callback → hook/service → owner: [useRemoteConnectionForm.ts](../../../packages/ui/src/hooks/useRemoteConnectionForm.ts) `loadRemoteConnectionDockerOptions` → `platform.listSSHConfigAliases/listWSLDistros/isDockerAvailable/listDockerContainers`；[RemoteConnectionDialogContent.tsx](../../../packages/ui/src/RemoteConnectionDialogContent.tsx) DirectoryStep → `onSelectProject` → `bindRemoteWorkspacePath`。
- Result: 候选加载/空态/错误分别展示；选择目录后绑定 identity 并激活 workspace tab。
- Failure/cancel: 探测失败不清空入口；旧 load id 的迟到结果丢弃；目录失败按 session 是否仍注册决定回退 step；退出/关闭释放未确认 session。
- Persist/cleanup: 探测结果短缓存仅 UI；连接历史由远程历史 store 持久化；不缓存容器凭据。
- Task: ND44；scenario: SC-AUX-13；evidence: source-reviewed，native planned.

### AUX-REMOTE-04 connection registry, workspace select, reconnect and dispose

- Entry/action: 连接成功后的目录选择；历史远程 workspace 打开/重连；关闭 tab/窗口；取消。
- Gate/status: implemented；`canUseRemoteWorkspace`；remote session 必须属于当前窗口。
- Params/scope: `remoteSessionId`、workspacePath/identity、requestId；`workspaceKey=identity`；同路径不同 host 不串线。
- Callback → hook/service → owner: [useRemoteWorkspaceHistory.ts](../../../packages/ui/src/root/useRemoteWorkspaceHistory.ts) `handleConnectRemote/handleSelectRemoteProject/handleReconnectRemoteWorkspace/handleCancelRemoteProject` → `platform.connectRemote/disposeRemoteSession`、`bindRemoteWorkspaceContextAndGetSession`；owner 为 Main registry + Host attachment + remote backend。
- Result: 成功回填 tab 的 remoteSessionId 并激活；`resolvePath` realpath 归一；重连静默回填后激活。
- Failure/cancel: 旧 requestId/旧 session 结果丢弃；`disposeRemoteSession` 失败也清本地映射；remote 未连接时运行历史跳转不假装成功；窗口不匹配 fail-closed。
- Persist/cleanup: 历史记录持久化只含连接描述与 workspace identity，不含凭据；关闭 tabs/窗口释放 session、端口与子进程；手机/远端不借 desktop restore 创建独立 runtime。
- Task: ND44、ND45、ND08；scenario: SC-AUX-13、SC-AUX-15；evidence: source-reviewed，native planned.

### AUX-WIN-01 window platform actions

- Entry/action: `DesktopWindowControls` 的最小化/最大化/关闭；标题栏/账户菜单 zoom in/out/reset；关于、资源管理器、更新；关闭活动上下文回落到关窗。
- Gate/status: implemented；`isDesktop` 注入；Windows/Linux 自绘窗控，macOS 原生控件；Web 不渲染。
- Params/scope: 无业务 scope；`CloseWindow`/`MinimizeWindow`/`ToggleMaximizeWindow`/`ZoomIn`/`ZoomOut`/`ResetZoom`/`ShowAbout`/`OpenResourceManager`/`CheckForUpdates`/`RelaunchApp`/`GetCuaOsSupport` 由 commands 账本定义。
- Callback → hook/service → owner: [DesktopWindowControls.tsx](../../../packages/ui/src/DesktopWindowControls.tsx)、[WorkspaceSidebarFooter.tsx](../../../packages/ui/src/WorkspaceSidebarFooter.tsx) `runDesktopZoomCommand`、[Root.tsx](../../../packages/ui/src/Root.tsx) `onCloseActiveContextRequest`；owner 为 Main/window lifecycle。
- Result: 动作转发给 Main；缩放通过 `onDesktopZoomLevelChanged` 回读；关闭活动上下文先由 workspace 层处理 side pane，再回落关窗。
- Failure/cancel: Web/无 platform 方法时不渲染或 no-op；`[app-region:no-drag]` 保证按钮可点；关闭窗口与 quit/托盘语义分开（见 ND07）。
- Persist/cleanup: 窗口尺寸/缩放由 Main/platform 持久化；renderer 不自行持久“已关闭”。完整菜单/命令/快捷键参数引用 [commands.md](commands.md) 与 [navigation.md](navigation.md)。
- Task: ND07、ND42；scenario: SC-AUX-14；evidence: source-reviewed，native planned.

## ND43 Treemapping（当前隐藏入口）

### AUX-TREEMAP-01 data source, event tree, selection and hidden state

- Entry/action: `AnimatedSidePanePanel` 仍有 `TreemappingPane` renderer；但 `handleOpenTreemapping` 只打 debug、**不创建 side pane tab**；`normalizeWorkspaceSidePaneState` 在状态边界过滤旧 `treemapping` tab；`useAppPanels` 记录“已隐藏 treemapping 侧边栏入口”。
- Gate/status: hidden；没有当前可见 opener，`current`/`message` 两种 source 都不能新开；旧持久 tab 被 normalize 清洗后再保存，不能宣称可恢复；renderer/type 存在不等于可达。
- Params/scope: `activeTaskId`、`workspacePath/identity`、`source.kind="current" | "message"`；`message` source 仍带 `messageId/turnIndex`，但 `TreemappingPane` 不再按 messageId 取数，旧 messageId 入口随旧 ChatView 删除。
- Callback → hook/service → owner: [TreemappingPane.tsx](../../../packages/ui/src/TreemappingPane.tsx) `useTreemappingConversationMessage` → [useTreemappingConversationMessage.ts](../../../packages/ui/src/v4/useTreemappingConversationMessage.ts) 自持 `SessionDataLayer` 订阅 v4 conversation 投影，**无论 source.kind 都取当前会话最后一个 assistant 轮**的 toolCalls；owner 为 conversation projection，不是请求日志。
- Result: 目录/文件矩形、added/removed/views、pending tool call 脉冲；点击 `handleSelectPath` 仅 `setSelectedPath` 更新本地选中高亮，并在底部 summary strip 展示该节点的路径/diff/views/kind/最近事件，**不嵌入文件 preview、不打开 CodeViewer、不导航 owner**；`source.kind === "current"` 或 message.streaming 才标 live。
- Failure/cancel: 无 sessionId 不订阅；rows 迟到/换 assistant 轮只重算本地模型；pane 卸载 dispose layer；不把空/错误态持久化成工作流事实。
- Persist/cleanup: 无业务持久化；normalize 清洗旧 tab；隐藏 tab 不等于删除历史。
- Task: ND43、ND10、ND17；scenario: SC-AUX-16；evidence: source-reviewed，view/native planned.

## 正式验收场景

每个场景的 `Status` 都是 `planned`；`source-reviewed` 只表示本轮读过源码/现有测试，不代表执行通过。所有登录、购买、外部上传、部署、真实手机连接等外向动作必须在用户明确确认后单独执行。

### SC-AUX-01 onboarding answers and persistence

- setup：隔离 settings/record 根；匿名、已有本地任务、用户 A/B、缺失/损坏 record、延迟 record service；覆盖 AUX-ON-01–06。
- action：逐页选择/继续/返回/skip、偏好完成/关闭、再次打开；双击保存、迟到预填、record 写失败、A→B/登出；gates：`settings` 加载完成、savingRef、`requested/needsOnboarding/dismissed`。
- assertions：职业/模式 skip 保留 null；settings `other/false` 与 record 回答分开；memory 仅 Office 默认开；主动推荐不恢复；保存单飞；settings 成功即收起；record 失败不回滚、不回退上报；匿名认领先于判定；已答用户写决策；migration 仅完成勾选后发独立请求；迟到预填不覆盖用户选择；清理监听/超时。
- required evidence：G-ON 符号 source-reviewed；正式 logic/service 合成断言、view 与真实原生输入/关闭；record 文件损坏路径。
- status：planned；native missing-native-evidence；case accepted.

### SC-AUX-02 OAuth login, cancel, deep-link and restore

- setup：oauthService/platform double、pending state、deep-link + polling 双通道、过期/4xx/5xx、取消、切换 flow、cached session、legacy 账号残留；覆盖 AUX-OAUTH-01–04。
- action：从统一登录入口登录、取消、外部授权；同窗口连续点不同 provider；轮询成功前/后 deep-link；state 不匹配；登出并清理 webview storage；启动恢复。
- assertions：state/generation 隔离；取消不伪造失败；首个成功者拥有登录态；迟到/重复回调 result `duplicate`/`attribution` 不覆盖；过期/4xx 终止，5xx/断网保留下轮；cached session 不打回未登录；legacy 清理先于 provider migration；登出清凭据/domain/webview。
- required evidence：`loginEntryRetirement.test.ts`、`legacyAccountRetirement.test.ts` 实际断言已存在；其余需 oauthService 合成/协议与原生 deep-link 证据。
- status：planned；native missing-native-evidence；case accepted.

### SC-AUX-03 account quotas, upgrade gate and completion

- setup：inventory loading/error/ready；provider/entitlement/team products 合成；quota banner/meter；登录中/未登录；购买完成回传；macOS 未签名分支。
- action：点击升级、inventory 失败重试、abort/unmount、登录后重开、购买完成、取消 webview、自动下载偏好。
- assertions：gate 未 ready 不打开；失败只 retry 不购买；abort 不打开；target/funnel 冻结；购买完成先关后刷新；旧 loginAttempt discard；不伪造价格/额度；webview partition 在登出/Unlink 清理。
- required evidence：`useCodingPlanEntryPlanList`/`CodingPlanUpgradeDialog`/`codingPlanUpgradeLoginRecovery` 合成断言与 view；真实购买需用户确认，默认不执行。
- status：planned；native missing-native-evidence；case accepted；外向动作需用户确认.

### SC-AUX-04 scheduler claim, dispatch, settle and recovery

- setup：隔离 tasks-index sqlite、AutomationRepo/OffPeakTaskRepo fixture、main Host router double、无 Host/多窗口/退出、misfire/一次性/退避、scheduler 重启/僵尸 claim。
- action：到期 tick、manual run、无 Host、Host 成功/失败/迟到、scheduler dispose、窗口全关、重启再登记；gates：claim 事务、transient 回执、settle runId。
- assertions：scheduler 唯一 claim/settle；main 只路由；Host 执行 createTask+sendPrompt；misfire 跳过并重算，一次性 finalize null；manual 不推进 next_run_at；runId 稳定；无重复 dispatch；迟到结果按 runId 结算；退出释放认领。
- required evidence：scheduler/main/Host 合成或本地 sqlite 集成断言；真实进程/断电恢复留 ND46/ND48。
- status：planned；native missing-native-evidence；case accepted.

### SC-AUX-05 automation CRUD, run now and history

- setup：合成 automation 列表、跨项目 action scope、remote/本地、limit、活动 run、history cache、删除确认。
- action：创建（手动/聊天/模板）、编辑、启停、重启、run now 连点、删除取消/确认、历史加载/删除 run、切 workspace。
- assertions：action 用 automation 自身 workspace 而非视图 scope；remote 不串线；limit store 快速拒绝+服务兜底；run now `duplicate` 不重复执行；update/toggle 局部状态与回源一致；取消删除无服务调用；旧 requestId 结果丢弃；runs cache 按 automationId 清理。
- required evidence：automation store 合成断言、view、Host 服务契约；现有仓库未发现专属自动化测试。
- status：planned；native missing-native-evidence；case accepted.

### SC-AUX-06 offpeak eligibility, create and lifecycle

- setup：灰度 enabled/disabled/未加载；Coding Plan support 对应/过期；take-number ready/quota/error；remote workspace；既有任务；operationId。
- action：打开 idle、创建/预填、保存、暂停/继续/取消/删除/清历史、并发 initialize、切 provider、关闭横幅。
- assertions：remote 不显示创建；无灰度/资格/取号禁入；initialize single-flight；eligibility 串行 drain，旧结果不发布；quota_3103/network 分类只展示稳定文案；成功 refresh；操作互斥；`offpeak-*` 与 automation 分离；不新建 accepted queue。
- required evidence：offPeak store/service 合成断言、scheduler 结算、view；现有仓库未发现专属 offpeak 测试。
- status：planned；native missing-native-evidence；case accepted.

### SC-AUX-07 saved workflow hub, args, launch and history

- setup：项目/全局 workflow 目录、invalid 条目、runs 缺失、旧 agent `-32602`、artifact chips、无 args/有 args。
- action：打开“工作流”页签、搜索/详情、Launch（创建空会话→`startSavedWorkflow`）、打开 run/artifact、移动/提升、历史刷新。
- assertions：磁盘权威、store 只读；全局 key `"global"`；列表/历史并行，历史失败不拖垮列表；launch 不合成聊天文案；无实参不带 args；旧 agent 错误区分；关闭中枢不删工作流。
- required evidence：savedWorkflowStore/launcher 合成断言、view、协议命令 golden；现有仓库未发现专属测试。
- status：planned；native missing-native-evidence；case accepted.

### SC-AUX-08 bots provider gates and lifecycle

- setup：合成 version3 config、credential double、channel runtime double、隔离 workspace identity；静态参数化 `BOT_PROVIDERS` 8 key、新建网格 7 按钮、`BOT_REPLY_GRANULARITIES` 4 key 及 `labelId/descriptionId` metadata；已有/无 webhook、credentialRef、providerUserId、bind TTL。
- action：新建网格逐 key；四渠道入口 select/create；rename/取消、启停、secret 保存/删除、QR 注册/重试、bind 复制/过期/解绑、reply mode 逐 key（provider 支持时）/范围修改、删除确认/取消、关闭并切 scope；禁止真实渠道网络/登录。
- assertions：8=5 implemented+3 unavailable；可用新建 4，webhook 隐藏；三 disabled 不调用创建；dingding 精确 key；同 provider 选择已有且 configLoaded 后只 create 一次；微信串行长轮询、飞书/Lark domain 分开；QR 与 bind 两阶段；secret 只存引用；reply modes 恰为 `assistant_changes`、`assistant_toolcalls_changes`、`summary_changes`、`streaming_card` 且 metadata 与 `botsUi.ts` 一致，默认 `assistant_changes`，不支持值按 provider 首项/默认回落；allowedCommands 编辑保持 hidden；旧/迟到/关闭结果不写新 scope；取消删除无服务调用。
- required evidence：[botsUi.ts](../../../packages/ui/src/botsUi.ts) `BOT_PROVIDERS`、[BotsDialog.tsx](../../../packages/ui/src/BotsDialog.tsx) handlers 为 source-reviewed；需 service/credential+channel 合成断言、view、native E2E；fixture 存在不代表通过。
- status：planned；native missing-native-evidence；case accepted（含 unavailable/hidden 拒绝分支）。

### SC-AUX-09 bots channels versus phone remote boundary

- setup：`REMOTE_CONTROL_BOT_ENTRIES` 4 key；`WorkspaceSidebarFooter` isDesktop/workspacePath gate；`WebRemoteControlDialog` props；bot remote workspace double；server capability/attachment double。
- action：点击每个渠道入口、Manage Bots；打开/关闭弹窗；模拟 bot remote workspace 创建/重连；检查是否存在手机 QR/配对控件。
- assertions：4 entries 真实 key=`weixin/feishu/lark/telegram`；唯一 UI caller 是 `WorkspaceWebRemoteControlTrigger`；入口只打开 BotsDialog，不创建 phone attachment；无 QR/pairing/connection 控件；bot remote workspace 使用 `web-remote-replayable` 并复用 Host；不声称底层远控全部删除。
- required evidence：`WebRemoteControlDialog`/`WorkspaceWebRemoteControlTrigger`/`WorkspaceSidebarFooter`/`desktopRemoteSessions` 为 source-reviewed；需 view 与 main/Host attachment 合成证据。
- status：planned；native missing-native-evidence；case accepted.

### SC-AUX-10 browser settings data and certificate scope

- setup：Desktop Windows/macOS/Linux 与 Web platform double、存在/缺失 Browser Use 插件、隔离 browser partition；原生 B01 未放行。
- action：Browser Use 开关、Chrome import、clear cache、clear all 取消/确认/重复；证书开关后重启/不重启；平台 reject、失败 result 和 scope 变化。
- assertions：Windows import hidden；Web 数据按钮 disabled；开关只写插件并刷新匹配 scope；数据动作互斥；cache 不确认、all 二次确认；finally 释放 pending；证书仅内置 Session 不影响其它 TLS；关闭 UI 不伪造 abort。
- required evidence：[BrowserSettingsSection.tsx](../../../packages/ui/src/settings/BrowserSettingsSection.tsx) source-reviewed；需要 plugin/service、平台分区/文件断言、view 与原生系统证据；完整原生浏览器不能仅以设置测试放行。
- status：planned；native blocked:B01；case accepted.

### SC-AUX-11 onboarding migration and external agent import

- setup：Desktop/Web、隔离 workspace、Claude 会话 fixture、外部 skills/mcp/commands/agents 文件、扫描 range/limit、当前/all workspace 过滤。
- action：偏好页勾选 migration → OnboardingDialog；扫描、选择/全选/清空、导入、跳过各步骤、关闭；MigrationSection 保留 handler。
- assertions：Web 不支持时 desktopOnly 且不扫描；扫描/导入作用域使用 workspaceIdentity；取消不提交；目标路径不覆盖错文件；错误/成功结果真实展示；关闭清理选择；不从 Settings 侧栏伪造 migration 入口。
- required evidence：migration hook/service 合成断言、temp 文件 fixture、view；真实用户历史禁止，只用合成数据。
- status：planned；native missing-native-evidence；case accepted.

### SC-AUX-12 help, about, update and feedback

- setup：Desktop/Web platform double；update states idle/checking/available/downloading/downloaded/error；About payload（含 HTML 样本）；feedbackService double；feedback dialog open/tickets；运行中会话。
- action：帮助菜单逐项、About 打开/Enter/点击外部、更新下载/取消/跳过/重启（运行中需确认）、自动下载偏好、反馈打开/提交/截图/取消/重试/工单。
- assertions：Web 不渲染 desktop items；外链只走 platform；About 版本转义、单按钮、无订阅时 SSR 空；更新真实阶段跟随 main、restart 运行中必须确认、失败释放 pending；反馈走 base service、不伪造上传/成功、取消 job、截图/日志未确认不上传；About/更新不伪造原生行为。
- required evidence：`packages/ui/test/aboutDialogHost.test.ts`、`packages/desktop/test/aboutDialog*.test.ts` 为现有断言；更新/反馈需 service/view/native 证据；native About 需 `--native` 显式运行。
- status：planned；About 部分 source-reviewed/test-planned；native planned；case accepted.

### SC-AUX-13 SSH/WSL/Docker remote lifecycle

- setup：SSH/WSL/Docker platform doubles；Windows/macOS/Linux；成功/认证失败/主机校验失败/资产版本不匹配/部署锁/无 Host；目录选择成功/失败；重连/dispose。
- action：选择 kind、填必填/缺项、Connect 连点、取消 connecting、已连接未选目录关闭、选择目录、重连、关闭 tab/窗口、手动 Docker container、SSH alias。
- assertions：入口只来自 `ChatEmptyState` 菜单、侧栏项目 “+” 菜单与显式 WSL UNC 请求；旧 sidebar 独立 SSH 按钮保持隐藏；remote 只用 `platform.connectRemote/disposeRemoteSession`；缺项只 warning；重复点击不启动多流；取消/关闭释放 pending/session；成功后 remoteSessionId 回填且 workspaceKey=identity；realpath 归一；同路径不同 host 不串线；失败保留可重试状态；无 Host 不伪造连接。
- required evidence：SSHDialog/useRemoteConnectionForm/useRemoteWorkspaceHistory 为 source-reviewed；需 main remote session 与 server backend 合成/本地 fixture；真实 SSH/WSL/Docker 需用户确认环境。
- status：planned；native missing-native-evidence；case accepted；真实环境动作需用户确认.

### SC-AUX-14 window platform actions

- setup：Desktop Windows/Linux/macOS 与 Web；窗口/最大化/缩放状态；活动 side pane；About/Resource Manager/Update 可用性。
- action：最小化/最大化/关闭、zoom in/out/reset、Help 菜单 desktop 项、关闭活动上下文请求、Relaunch。
- assertions：Web 不渲染 desktop-only；动作经 Main 而非直接 `window.zcode`；缩放状态回读；关闭活动上下文先 side pane 再关窗；关闭/quit/托盘语义不混同；按钮不在 drag 区失效。
- required evidence：DesktopWindowControls/Root/WorkspaceHelpMenuButton source-reviewed；commands 参数见 [commands.md](commands.md)；真实窗口行为需 native 证据。
- status：planned；native missing-native-evidence；case accepted.

### SC-AUX-15 phone remote, relay and attachment boundary

- setup：server/zcode-server-cli HTTP+WS、capability 30s 一次性、`/ws` 与 `/ws/remote/:id`、desktop Host attachment registry、窗口/remote 断开、迟到回报、bot remote workspace。
- action：Web 本地连接、`?remote=<id>` 连接、重复消费 remote id、过期/重放 capability、手机/桌面同时 attachment、remote 断开/重连、bot 创建 remote workspace。
- assertions：普通 `/ws` 永远 terminal-client；仅首次 TTL 内 capability 获 trusted-host；provisioning 只 trusted host；一个 remote id 只消费一次；attachment scope/remoteSessionId 精确；新端口替换旧 handle；continuous/replayable 恢复语义分开；不保存 accepted queue/snapshot；不另起 Host/Agent；当前 UI 无手机配对控件。
- required evidence：server/http、hostCapability、windowHostAttachmentRegistry、desktopRemoteSessions 为 source-reviewed；需 WS/capability/attachment 合成与真实 Web 客户端证据；真实手机/网络需用户确认。
- status：planned；native missing-native-evidence；case accepted.

### SC-AUX-16 treemapping source, scope and hidden entry

- setup：v4 conversation rows（assistant text/reasoning/toolCall/subagent、streaming）、workspace file path fixture、selected node、旧持久化 treemapping tab、无 session、空/错误源。
- action：挂载/卸载 pane、`current`/`message` source（两者均不可新开）、点击文件/目录、流式更新、切换 session、恢复旧 tab、检查 sidebar 入口。
- assertions：数据无论 source.kind 都来自当前会话最后一个 assistant 轮，而非请求日志或 messageId；点击文件/目录只更新本地高亮与底部 summary strip，不嵌入 preview/CodeViewer、不导航；pending tool call 标记；`current`/streaming 才 live；`handleOpenTreemapping` no-op、normalize 过滤 treemapping、无当前新建入口；旧 tab 过滤；卸载 dispose layer；隐藏不删除历史。
- required evidence：TreemappingPane/useTreemappingConversationMessage/workspaceSidePane/useAppPanels source-reviewed；需 view 与真实大消息 fixture；现有仓库未发现 treemapping 专属测试。
- status：planned；native missing-native-evidence；case accepted.

## 注册项覆盖摘要与数量

- **Bots provider registry**：`BOT_PROVIDERS` 共 **8** 项；`implemented=true` **5**（weixin、feishu、lark、telegram、webhook）；`implemented=false` **3**（dingding、discord、wecom）。新建网格显示 **7** 个按钮（webhook 被 filter 隐藏）：4 个可用、3 个 disabled/comingSoon。webhook 配置仍可编辑；`allowedCommands` 编辑 UI 隐藏。
- **Remote control registry**：`REMOTE_CONTROL_BOT_ENTRIES` 共 **4** 项，真实 key 为 **weixin、feishu、lark、telegram**；唯一直接 UI caller 为 `WorkspaceWebRemoteControlTrigger`（`WorkspaceSidebarFooter`，`isDesktop && workspacePath`；实际挂载于 `WorkspaceSidebar`，SettingsPage footer 不传 workspacePath 故不渲染）。
- **Bot reply modes registry**：`BOT_REPLY_GRANULARITIES` 共 **4** 项，key 为 `assistant_changes`、`assistant_toolcalls_changes`、`summary_changes`、`streaming_card`，每项 `labelId`/`descriptionId` 见 AUX-BOT-REPLY-MODES；默认项 `assistant_changes`，候选按 provider 经 shared `getSupportedBotReplyGranularities` 过滤。
- **手机 remote UI caller 结论**：Desktop renderer 没有手机二维码/配对/连接状态 UI；`WebRemoteControlDialog` 仅 4 个 Bot Channel 入口。底层 server capability、`/ws/host`、`/ws/remote/:id`、Host attachment registry、bot remote workspace 桥接仍存在；不能因弹窗变化宣称远控全部删除。
- **直接 caller 精确 source（ND41/ND45 修订用，当前检出）**：
  - `packages/ui/src/WorkspaceWebRemoteControlTrigger.tsx:8` import、`:60` 渲染 `WebRemoteControlDialog`；无其他组件 import 该 dialog。
  - `packages/ui/src/WorkspaceSidebarFooter.tsx:45` import、`:351-357` 仅 `isDesktop && workspacePath` 渲染 trigger；`packages/ui/src/WorkspaceSidebar.tsx:1629-1643` 传入 `workspacePath/workspaceIdentity`；`packages/ui/src/SettingsPage.tsx:1504-1517` 的 footer 不传 `workspacePath`，因此该页不渲染 trigger。
  - `packages/ui/src/WebRemoteControlDialog.tsx:23-30` 4 项 `REMOTE_CONTROL_BOT_ENTRIES`；`:48-65` `handleOpenBotEntry`/`handleOpenBotsDialog`；`:123` 渲染渠道按钮；`:188-194` 只嵌 `BotsDialog`。对话框内无 QR/配对/attachment 状态。
  - `packages/ui/src/App.tsx`、`packages/ui/src/WorkspaceHeader*.tsx`、titlebar 组件均无 `WebRemoteControl`/`WorkspaceWebRemoteControl` 引用（grep 为空）；不存在第二处手机 remote UI 入口。
  - 底层能力：`packages/web/src/main.tsx:359-367` `?remote=<id>` → `/ws/remote/<id>`；`packages/server/src/http.ts:321` capability 签发、`:339-346` `/ws/host` 一次性消费、`:419-443` `/ws/remote/:id`；`packages/server/src/hostCapability.ts:18-52` 30s TTL；`packages/desktop/src/main/desktopRemoteSessions.ts:881-1008` Host attach/bot remote workspace；`packages/desktop/src/main/index.ts:1811,1855` 调用 bot remote reconnect/port。
  - SSH/远程入口：`packages/ui/src/WorkspaceSidebar.tsx:1285-1302` 旧独立 SSH 按钮整段注释；当前 entry 为 `ChatEmptyState.tsx:30,219,402,450` 与 `WorkspaceSidebar.tsx:1462-1469` 项目 “+” 菜单。
- **非有限注册项**：AUX-ON-01..06（6）、AUX-OAUTH-01..04（4）、AUX-ACCT-01..03（3）、AUX-AUTO-01..04（4）、AUX-OFFPEAK-01..03（3）、AUX-WF-01（1）、AUX-SCHED-01（1）、AUX-PHONE-01..04（4）、AUX-MIG-01..02（2）、AUX-HELP-01..02（2）、AUX-UPD-01（1）、AUX-FB-01（1）、AUX-REMOTE-01..04（4）、AUX-WIN-01（1）、AUX-TREEMAP-01（1）。
- **场景**：SC-AUX-01..16，共 16 个；全部 `planned`，不写成 `passed`。
- **机器索引 anchor（供 coverage.json 精确引用）**：所有 `### AUX-*` heading 已为 ASCII，anchor 可被 `localLedgerReference` 接受。`botProviders` 的 8 个 entry 分别为 `#aux-bot-weixin-weixin`、`#aux-bot-feishu-feishu`、`#aux-bot-lark-lark`、`#aux-bot-telegram-telegram`、`#aux-bot-dingding-dingtalk`、`#aux-bot-discord-discord`、`#aux-bot-wecom-wecom`、`#aux-bot-webhook-webhook`；`remoteControlBotEntries` 的 4 个真实 key 只复用同 key 的 provider entry（`#aux-bot-weixin-weixin`、`#aux-bot-feishu-feishu`、`#aux-bot-lark-lark`、`#aux-bot-telegram-telegram`），boundary 汇总不再声明 Registry；`botReplyModes` 4 个 key 共享 `#aux-bot-reply-modes-reply-granularities`，Registry 行 key 不带反引号，正文仍用反引号列出 key 以满足覆盖校验的存在性检查。

## 现有测试的实际断言与缺口

- `/packages/ui/test/aboutDialogHost.test.ts`：About 双语文案、品牌版本年份、唯一确定按钮、Apple Silicon 条件、版本文本转义不执行 HTML、无 platform 订阅时 SSR 空且不建立订阅。它不覆盖原生窗口、AboutBridge 或 Main payload 组装。
- `/packages/desktop/test/aboutDialog.test.ts`、`aboutDialogBridge.test.ts`：Desktop About 单元/桥接测试；`/packages/desktop/test/aboutDialog.browser.test.ts` 为 native 窗口/前台采样测试，只有显式 `--native` 才运行（`scripts/test-desktop-regressions.mjs` 会提示需保持窗口可见）。
- `/packages/ui/test/legacyAccountRetirement.test.ts`：legacy 账号清理决策、logout command、失败 warn；不覆盖真实凭据/Webview partition。
- `/packages/ui/test/loginEntryRetirement.test.ts`：命令面板不再有 login 命令、logout 保留、启动 gate 移除 login entry guard；不覆盖 OAuth 轮询/深链。
- **未发现**：Bots、WebRemoteControlDialog、automation/offpeak/saved workflow、scheduler dispatch/settle、SSH/WSL/Docker、迁移/反馈/更新、Treemapping 的专属测试文件。不得用“路径存在”或 About 测试派生这些功能通过。
- 安全只读测试建议（本轮不执行）：① 用合成 `BOT_PROVIDERS`/`REMOTE_CONTROL_BOT_ENTRIES` 断言 8/5/3 与 4 key，禁止真实渠道网络；② 用隔离 sqlite + fake Host router 跑 scheduler claim/misfire/manual/settle，不发真实 prompt；③ 用 platform double 跑 OAuth state/取消/迟到回调；④ 用 fake WS/capability 测 `/ws`、`/ws/host`、`/ws/remote/:id` 角色与一次性消费；⑤ 用临时 workspace fixture 测 migration/treemap/remote 表单，finally 清理；⑥ 所有外向登录/购买/部署/真实手机连接在用户确认前不执行。

## 未验证范围与阻断

- 本域真实 UI/native/网络场景未执行；`pnpm typecheck`、`pnpm lint`、非 native About 与相关账户纯逻辑断言的集中执行结果见 [validation.md](validation.md)。未运行 `pnpm verify:pre-push`、应用/浏览器、真实登录/购买/部署；不能由局部通过推导本域全场景 `passed`。
- 未验证真实 Electron 窗口、单实例/托盘/quit、Windows 关闭到托盘、DPI/多显示器、原生 About/更新、系统通知/快捷键。
- 未验证真实 OAuth provider、购买/订单/协议、quota reset、真实账号切换、真实 feedback 上传。
- 未验证真实 SSH/WSL/Docker/远端服务器、真实手机 Web 连接、relay/认证/配对、真实网络断线；手机 UI 配对结论仅基于当前产品入口源码。
- 未验证真实 Bots 渠道（微信/飞书/Lark/Telegram/webhook）网络、二维码有效性和凭据轮换；仅记录 gating 与生命周期接线。
- 未验证 Treemapping 大消息/高 DPI/隐藏 tab 恢复的真实视觉与性能；原生 B01/B02/B03 等阻断继续有效。
- 一次性诊断/测试产物必须放系统临时目录并 finally 清理；本文件交付未创建临时脚本、截图或日志。
