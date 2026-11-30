# ND00 能力账本：Hooks、声明与workspace信任

返回[能力总账](capabilities.md)。任务ND36/ND16，plugin声明ND34，设置定义ND35；`G-CAP/G-HOOK`，所有场景`planned`。**保存/启用不等于授权执行；Trust也不自动打开disabled声明。**本轮未执行 Hooks 领域 UI/E2E/native；本分册暂无已核实的专属 Hook 测试，邻近 logic 断言 scope 见 [validation](validation.md)。

## G-HOOK：三条不同的写入/执行链

1. 声明UI [`HooksSection`](../../../packages/ui/src/settings/HooksSection.tsx) → [`hooksStore.applyHookMutation`](../../../packages/ui/src/store/hooksStore.ts) → [`IHooksService.saveHooks/loadHooks`](../../../packages/services/src/hooks/hooks.ts) → [`createHooksService`](../../../packages/services/src/hooks/hooksService.ts) → [`atomicWriteWorkspaceHookConfig`](../../../packages/services/src/hooks/workspaceHookConfigMutation.ts)。save更新User及当前Workspace文件events、保其它配置/root字段，再load权威投影；optimistic失败按原workspace键回滚，不能把旧列表回新scope。
2. 信任UI [`useWorkspaceHookInlineTrust`](../../../packages/ui/src/settings/useWorkspaceHookInlineTrust.ts) → [`trustWorkspaceHookWithReview / sendWorkspaceHookCommand`](../../../packages/ui/src/settings/workspaceHookReviewCommands.ts) → 精确session/review binding（V4）或可选公开`IHooksService.grantWorkspaceHookTrust` → agent authority重新discover。UI不能直接写security store，静态Settings snapshot只提供exact目标；无authority保持disabled，不能自动造隐藏task。
3. 执行owner [`WorkspaceHookRuntimeAdmission.evaluateDispatch`](../../../apps/zcode-cli/packages/core/src/hooks/workspace-hook-runtime-admission.ts) → [`configured-runner`](../../../apps/zcode-cli/packages/core/src/hooks/configured-runner.ts) → [`createConfiguredHookCallback`](../../../apps/zcode-cli/packages/core/src/hooks/configured-runner-callback.ts) → `executionPort.run`（shell/argv、cwd、signal、trace、timeout/output限额、stdin finallycleanup）。本轮不执行Hook/工具；GUI已授权不是实际执行证据。

```text
HookForm草稿 → saveHooks → User/current Workspace声明文件（配置owner）
 → discover canonical entries + declarationDigest/bundleDigest → Settings投影
Trust单项 → exact review/session命令 或 workspace trustGrant
 → schema + policy +重新发现 +精确digest → trust store（安全owner）
 → securityRevision更新 / admission重评 → runner逐次evaluateDispatch → executionPort
编辑/同步/配置变化 → 新digest或bundle → 旧review拒绝/新generation；不自动补信任
```

### 来源、配置和清理

- User `<home>/.zcode/cli/config.json:hooks`；Workspace当前`<workspace>/.zcode/config.json`可写；项目discovery还读ancestor `zcode.json/.zcode/config.json/explicit`，它们`editable=false`是Installed只读上游声明，不误列Legacy。Legacy `<home|workspace>/.agents/settings.json`和`.claude/settings.json`只读inactive，提供单项import复制到同scope ZCode，不原地改兼容文件。
- 当前`saveHooksImpl`只写editable ZCode User及currentWorkspace，保上游原文件；按matcher分组序列化。`configuredState`拆`sourceRootEnabled,declarationEnabled,runtimeHooksEnabled,configuredEnabled,sourcePath`，未改effective值不把root gate错误写成declaration disable；root`hooks.enabled/timeoutMs/maxOutputBytes`兼容保留，但**没有独立总开关UI**。
- `hooksStore`加载/refresh target有key guard；mutation保存后`loadCurrentHooks`再从store读currenttarget，存在service/path捕获差异风险，不把Trust的原子三元组refresh保证扩大到所有mutation。Settings没有表单single-flight saving控件；重复添加/跨scope操作还需正式fixture。
- 变更声明后失效未发送draft；删除Hook只改events，不撤销已存trust记录、不停止在途用户工具。关闭Settings/切scope是UI cleanup；review channel disconnect只移除自身sendCommand绑定，不能清新连接review。

## 全部事件、字段、review键与gate

| 注册对象             | 实际成员 / 行为                                                                                                                                                                                                                                                                                              |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | --- | ------------------------------------------------------------------------ |
| `HOOK_EVENTS`完整7键 | `SessionStart,UserPromptSubmit,PreToolUse,PermissionRequest,PostToolUse,PostToolUseFailure,Stop`；每事件需参数化，不以“tool hooks”概述代替                                                                                                                                                                   |
| runner注册           | `process/command`；form默认process；process`command,args[]`（逐行trim剔空），command`command,shell=true\|string?,async?`                                                                                                                                                                                     |
| Hook/Form可写        | `event,matcher,type,command,args,async,shell,statusMessage,timeout,enabled,custom,storageLevel=user\|project`；UI`customJson`必须object，command必填，timeout`parseInt(...)                                                                                                                                  |     | 60`；enabled来自原Hook/New true，**表单没有enabled控件**，行Switch另外写 |
| native声明schema     | `hooks.enabled?,timeoutMs?,maxOutputBytes?,events[event][]:{matcher?,hooks:[process\|command]}`；process`timeoutMs`、command`timeout/timeoutMs`，statusMessage，passthrough自定义runner字段；表单timeout秒→process落`timeoutMs=timeout*1000`、command秒timeout                                               |
| Hook projection      | `id,event,matcher,type,command,args?,async?,shell?,statusMessage?,timeout?,enabled,editable?,configuredState?,workspaceHook?,custom?,location?`；project id `workspace-hook-<sourceFileIndex>-<event>-<matcherIndex>-<hookIndex>`；User loaded id按index；新草稿UUID不是授权ID                               |
| workspaceHook成员    | 配置gate5字段+`reviewItemId,workspaceIdentity,bundleDigest,hookDeclarationDigest,sourceFileIndex,trustState?`；**trustState不是写入authority**                                                                                                                                                               |
| trustState全集       | `not_applicable,pending_trust,trusted_persistent,blocked_untrusted,blocked_policy,revoked,stale_digest`；Settings静态读目前只映射trusted_persistent/pending_trust，runtime保持详细状态                                                                                                                       |
| row gate             | editable优先，否则source=zcode/无location；untrustedworkspace Switch强制false且禁用，引导Trust；ancestorreadonly Switch始终禁用但可Trust；Legacy仅Import；Plugin行无单项Switch/Edit/Delete/Trust                                                                                                             |
| Plugin hook字段      | `pluginId,pluginName,pluginEnabled,pluginScope?`+detail字段`event,type,command,args?,matcher?,sourcePath,runnable,async?,shell?,timeout?,timeoutMs?,statusMessage?`；scope未知两视图保留并标unknown，不能伪User；属于plugin生命周期                                                                          |
| review exact target  | `sessionId,taskId,runId,remoteSessionId?,workspaceIdentity,bundleDigest,reviewFlowId,generation,interactionId`；decision只有`action=trust_selected,reviewItemIds[]`，非空/unique；toggle加`reviewItemId,enabled`                                                                                             |
| request/revoke目标   | request`sessionId,remoteSessionId?,workspaceIdentity,bundleDigest`；revoke flow加`reviewItemIds[]`，nonflow`sessionId,remoteSessionId?,workspaceIdentity,bundleDigest,hookDeclarationDigests[]`；空数组拒绝                                                                                                  |
| request展示字段      | `kind=workspaceHookReview,reviewFlowId,generation,interactionId,sessionId,taskId,runId,workspaceIdentity,workspaceLabel,remoteSessionId?,bundleDigest,createdAt,deadlineAt,sourceFiles(path,displayPath,editable),summary(eventCount,hookCount,pendingCount),items,warningCode=workspace_hooks_execute_code` |
| request item字段     | `reviewItemId,event,matcher?,type,displayName,displayCommand,sourcePath,resolvedTimeoutMs,resolvedMaxOutputBytes,executionMode=foreground\|background,configuredEnabled,editable,trustState`；当前UI没有独立全项审查checkboxDialog，不假造这些展示控件                                                       |

## 持久信任fail-closed合同

- shared [`workspace-hook-trust-store-file`](../../../packages/shared/src/workspace-hook-trust-store-file.ts)严格schema唯一源：`schemaVersion=1,records[]`，record`workspaceIdentity,hookDeclarationDigest,digestAlgorithm=sha256,decision=trusted,grantedAt,lastUsedAt?,bundleDigestAtGrant?,eventAtGrant,displayCommandAtGrant,sourcePathAtGrant,sourceDiscoveryOrderAtGrant?,matcherAtGrant?,matcherIndexAtGrant?,hookIndexAtGrant?,appVersionAtGrant?`；identity+declarationDigest唯一。任何JSON/schema错误不返回部分trusted。
- [`FileWorkspaceHookTrustStore`](../../../apps/zcode-cli/packages/adapters/src/storage/workspace-hook-trust-store.ts)路径`storage.dir/security/workspace-hook-trust-v1.json`，由可信UserCLI设置解析，不来自UI任意path；mutation queue+文件lock（pid/startTime/token）、temp原子rename、目录0700/file0600、失败finally清temp与仅owner锁。corrupt尝试隔离`.corrupt-*`，无论隔离失败仍records=[]。
- [`evaluateWorkspaceHookEntry`](../../../apps/zcode-cli/packages/core/src/hooks/workspace-hook-trust-evaluation.ts)：policy deny→blocked_policy；storecorrupt→blocked_untrusted；allow_trusted_only无记录→blocked_policy；user_decides才允许review。Runtime dispatch必须snapshot/identity/digest匹配、activated、featureenabled、非bootstrapfail、securityRevision有效、item.effectiveRunnable；otherwise拒绝，不因UI绘制“信任”放行。
- authority无Session路径 [`grantWorkspaceHookTrustForProtocol`](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol/workspace-hook-trust.ts) → [`grantWorkspaceHookTrust`](../../../apps/zcode-cli/packages/bootstrap/src/workspace-hook-trust-cli.ts)：先policy及重新discover exactsnapshot、store load corrupt拒，不能把恢复副作用伪装授权；仅当前声明digest。wire`workspace/hooks/trustGrant`，不是新建task。
- digest [`createWorkspaceHookDeclarationDigest`](../../../packages/shared/src/workspace-hook-digest.ts)包含source相对path/discoveryOrder、event/matcher/index/runner command/args/async/shell、resolvedtimeout/output上限；**不含enabled/statusMessage**。bundle另含配置gates/root。因此换执行内容必须重审；只切enabled改变bundle/reviewgeneration但可保原declarationtrust，不写“任何编辑必然清所有信任”。
- review controller [`WorkspaceHookReviewController`](../../../apps/zcode-cli/packages/bootstrap/src/app/workspace-hook-review-controller.ts)：request无pending安全noop、同flow复用；respond串行校验immutabletarget、policy、grant，settle后剩余pending发布新generation；超时/跨flow/重复/stale不得拿旧ID授新声明。toggle重新discover、写当前config后重建snapshot；写已commit但重建失败invalidate admission，不用旧执行快照。
- featuregate [`createWorkspaceHookTrustRuntime`](../../../apps/zcode-cli/packages/bootstrap/src/app/workspace-hook-trust.ts)仅`workspaceHookTrustEnabled===true`读store；protocol会话路径当前注入true，缺可信host/controller保持`workspace_hooks_require_trust_capable_host`或`workspace_hooks_feature_disabled`。**Plugin Hook currently canRunPluginHooks=true**，不属于workspace trust admission；不能把fail-closed范围扩大到所有plugin/User Hook。

## CAP 条目 heading 索引

每个 heading 是一个语义动作；逐项表保留同语义入口。主归属 ND36（plugin 声明 ND34、设置定义 ND35）；全部 `planned`、源码 `source-reviewed`、本领域 UI/E2E/native 本轮未执行；主会话已运行的局部断言 scope 见 [validation](validation.md)。

### CAP-HOOK-ENTRY-SCOPE Hook section, target scope, and review-driven scope switch

- 主归属：ND36。场景：SC-CAP-24、SC-CAP-26。
- 语义：`hooks` section、User/Project scope、connected target service、刷新、新 review 自动切 scope 一次。
- 入口明细：CAP-HOOK-01、02、03。

### CAP-HOOK-DECLARATION-CRUD Hook declaration create, edit, save, cancel, and delete

- 主归属：ND36。场景：SC-CAP-25。
- 语义：7 事件/2 runner/字段；只写 editable zcode user/current project；删除不撤销 trust。
- 入口明细：CAP-HOOK-04、05、06、07、08、09。

### CAP-HOOK-ENABLE Enable/disable and read-only gates

- 主归属：ND36。场景：SC-CAP-25、SC-CAP-26。
- 语义：未信任 workspace Hook 强制关闭；祖先只读行禁用 Switch；plugin 无单项开关。
- 入口明细：CAP-HOOK-10、20。

### CAP-HOOK-COMPAT-IMPORT Import legacy `.agents`/`.claude` declarations

- 主归属：ND36。场景：SC-CAP-25。
- 语义：复制到同 scope zcode、保留原文件、默认 enabled、不授信。
- 入口明细：CAP-HOOK-11。

### CAP-HOOK-TRUST-REVIEW Single-item trust, request/respond, and no-session pretrust

- 主归属：ND36。场景：SC-CAP-26、SC-CAP-27。
- 语义：精确 session/review binding 或 workspace trustGrant；静态 snapshot 非 authority；失败 reason 本地化。
- 入口明细：CAP-HOOK-12、13、14、15、19。

### CAP-HOOK-PROTOCOL-ONLY Registered but not currently reachable

- 主归属：ND36。场景：SC-CAP-27。
- 语义：`toggleWorkspaceHookReviewItem`/`revokeWorkspaceHookTrust` 协议仍在，Settings 无对应按钮；不恢复隐藏 UI。
- 入口明细：CAP-HOOK-16、17。

### CAP-HOOK-DISMISS Conversation pending ignore

- 主归属：ND36。场景：SC-CAP-26。
- 语义：仅 UI dismiss，不授权/禁用/删除；新 bundle 可再次提示。
- 入口明细：CAP-HOOK-18。

### CAP-HOOK-EXECUTION-GATE Digest change, corrupt store, and execution fail-closed

- 主归属：ND36。场景：SC-CAP-27。
- 语义：严格 store schema、digest/execution 内容重审、root/policy/feature gate、runner 逐次 admission；Plugin Hook 不在 workspace trust 范围。
- 入口明细：CAP-HOOK-19、20 与“持久信任 fail-closed 合同”。

## 逐动作账本

| 条目        | 实际 callback / action 键                          | 参数、结果、异常/cleanup（G-HOOK）                                                                                                                          | 场景          |
| ----------- | -------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------- |
| CAP-HOOK-01 | section`hooks`/scope/search-clear                  | 选connectedtarget服务、User/project、deferredquery筛event/type/matcher/command/args/path；无RPCreadyloading                                                 | SC-CAP-24     |
| CAP-HOOK-02 | Refresh `handleRefresh`                            | 同target hooks load+plugin initialize，不执行；loadedWorkspaceKey对齐才显示trustNotice                                                                      | SC-CAP-24     |
| CAP-HOOK-03 | 新review自动scope `resolveLatestReviewScopeTarget` | 仅新interaction且目标tab存在切一次，identity精确匹配；用户之后手动切scope不被抢回                                                                           | SC-CAP-26     |
| CAP-HOOK-04 | New/emptyNew `handleCreateHook`                    | open草稿默认event PreToolUse/process；target有path才能持久，不隐式trust                                                                                     | SC-CAP-25     |
| CAP-HOOK-05 | editable row `onEdit`                              | readonly ancestor/Legacy/Plugin不进入form；busy禁用                                                                                                         | SC-CAP-24、25 |
| CAP-HOOK-06 | formScope / event / runner / fields                | 每7event、2type、matcher/command/args/shell/async/status/timeout/custom；Newscope可选，Edit禁用；advanced开合UI-only                                        | SC-CAP-25     |
| CAP-HOOK-07 | Save `handleSaveHook → addHook/updateHook`         | fullhooks声明save后reload；customobject/command校验；失败回滚同scope+toast，成功draft失效并返list；不会授信                                                 | SC-CAP-25     |
| CAP-HOOK-08 | formCancel/breadcrumb                              | 清edit/viewMode，无文件删除/信任撤销/工具stop                                                                                                               | SC-CAP-25     |
| CAP-HOOK-09 | formDelete `handleDelete`                          | confirm/cancel；editable guard；成功事件集合移除、draft失效；**trust records不随delete清**                                                                  | SC-CAP-25     |
| CAP-HOOK-10 | configured Switch `handleToggle`                   | writable且已persistenttrust（project）；source/action `enabled`独立声明；untrusted强制false/readonly禁用                                                    | SC-CAP-25、26 |
| CAP-HOOK-11 | Legacy Import `handleImport → importHook`          | `.agents/.claude`原声明仍留、copy到zcode同scope，newUUID/默认enabledtrue；source=zcode拒import，成功不是授权                                                | SC-CAP-25     |
| CAP-HOOK-12 | 单项Trust `trustHook`                              | requiresTrust + exactbinding或grantAuthority；`workspaceIdentity,bundleDigest,reviewItemId/declarationDigest`；失败reason本地化，stale且无livebinding可静默 | SC-CAP-26、27 |
| CAP-HOOK-13 | requestreview（行Trust前置/聊天banner去审核）      | V4 `requestWorkspaceHookReview`；banner先导航hooks，再按matchingcommandbinding发；request失败不阻导航；no pending noop                                      | SC-CAP-26     |
| CAP-HOOK-14 | respond单项/多项严格命令                           | V4 `respondWorkspaceHookReview` + `trust_selected,reviewItemIds`；当前行UI只单item，无全选checkboxDialog；registry/policy/storeauthority                    | SC-CAP-26、27 |
| CAP-HOOK-15 | 无Session pretrust public grant                    | `IHooksService.grantWorkspaceHookTrust? → workspace/hooks/trustGrant`；exacttarget，重新discover，缺方法禁用而非直接落盘                                    | SC-CAP-26、27 |
| CAP-HOOK-16 | protocol-only `toggleWorkspaceHookReviewItem`      | exactflow+reviewItemId+enabled；现行HooksList Switch走saveHooks而不是此命令；无独立reviewtoggleUI，保注册不补造                                             | SC-CAP-27     |
| CAP-HOOK-17 | protocol-only `revokeWorkspaceHookTrust`           | flow或nonflowtarget精确digests，policy/empty/stale拒；当前Settings没有revoke按钮callback，**有命令不等于当前菜单可达**                                      | SC-CAP-27     |
| CAP-HOOK-18 | 聊天pending Ignore `handleDismiss`                 | `sessionId+bundleDigest` UI-only dismiss（action `conversation.blocking.hook.dismiss`）；不授权/禁用/删除，newbundle可再提示                                | SC-CAP-26     |
| CAP-HOOK-19 | reviewsettled/断连/scopecleanup                    | store`connect/disconnect/upsert/clear`、sameflowmonotonic/crossflow接受新authority；trust refresh捕获service/path/identity三元组防旧UI                      | SC-CAP-26、27 |
| CAP-HOOK-20 | root gate / plugin readonly / runtime runner       | 无独立Root总开关/Run/PluginTrust UI；root/internalpolicy按runtimeguard；execution signal/timeout/output/stdincleanup另fixture证明                           | SC-CAP-24、27 |

## fixture与正式场景

在本轮审计的 UI/services/CLI 正式 test 目录与源码 `.test` 检索范围内，**未定位 Hook/trust 的专属正式 test 文件**；源码纯 helper 注释提到“单测共用”不等于 fixture 存在。该结论仅限本审计检索范围，邻近 logic tests 可能存在但未被本账本当作证据。`SC-CAP-24–27` 均要求新增或由主 agent 定位纳管证据，不虚构现成 test 路径。

### SC-CAP-24 Hook list, all sources, and read-only gates

- Setup: User/currentWorkspace/ancestor-zcode/Legacy-agents/Legacy-claude/Plugin/unknownscope，7事件，ready/waiting两个identity；静态trusted/untrusted投影。
- Action: CAP-HOOK-01、02、05、20；scope/search/refresh、每source尝试edit/toggle/import/Trust。
- Assertions: Installed/Legacy/Plugin不混；ancestor仍Installed可Trust不可编辑toggle；Legacy仅import；Plugin没有单项CRUD/Trust；scope未知标记不伪User；loadedkey与authority符合；root没有总开关UI。
- Required evidence: HooksSection/HooksList、hooksService与workspaceHookSettingsModel；需正式logic/组件/Host及nativeE2E，现有专用fixture未定位。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-25 Hook field CRUD, compat import, and config/trust separation

- Setup: 临时User/current/ancestor配置、全部event/type/optional/custom/timeout、rootenabledfalse、已有trusted record、失败write和跨scope等待。
- Action: CAP-HOOK-04–11；New/Edit/fields/advanced/save/cancel/deleteconfirm/toggle/import。
- Assertions: process秒timeout→ms，command shell/async，customobject；New不授信，import保原source；root/effective/declaration gate不串；只改current/user、保ancestor；失败回滚仅原scope；delete不自动revoke；重复/跨scopecapture缺口不得假称已验证。
- Required evidence: HookForm/hooksStore/IHooksService/saveHooks/atomicmutation，需fixture目录+文件/故障+组件/nativeE2E；不执行真实Hook。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-26 Single-item trust, scope jump, and lifecycle

- Setup: pending/revoked/stale/disabled项目声明、active preciseflow与无Sessiongrant、旧runtime/断连samepathdifferentidentity、multiplepending、banner。
- Action: CAP-HOOK-03、10、12–15、18、19；Trust/request/respond、reviewtimeout、切scope、重复/手机响应、bannerignore。
- Assertions: 静态snapshot非authority；必须identity+bundle+item/flow/generation匹配；无authority禁用；disabled可预trust但仍不run；同flow复用/下一generation；新review仅自动切一次；Ignore仅UI；settled刷新target三元组/断连不清新binding；不额外建task/queue。
- Required evidence: workspaceHookReviewCommands/store、V4InteractionDialogs、reviewController/strictschema/grantProtocol；需formalprotocol+servicefake+nativeE2E，未运行。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-27 Corrupt trust, digest change, revoke, and pre-execution fail-closed

- Setup: 合成trustedstore、坏JSON/缺schema/unknownfield/重复key/不可读、policy deny/allowtrustedonly/providererror、执行内容/仅enabled变化、write后rebuild失败；fake执行port。
- Action: CAP-HOOK-12、14–17、19、20；grant/respond/toggle/revoke命令、runtime dispatch，迟到/重复/空数组；root/rollout关闭。
- Assertions: 所有读者严格schema、corrupt零部分信任，首次grant拒恢复伪成功；执行变化newdigest旧grant无效，enabled仅bundle变不抹声明trust；policy/feature/invalidsnapshot拒且不启动port；revoke精确target生效、Settings无revokeUI不恢复；temp/lockownercleanup、stdin/output/timeout/cancel；PluginHook不错误纳入workspace安全承诺。
- Required evidence: shared digest/storefile、FileWorkspaceHookTrustStore、evaluateDispatch/entry、review mutation/revoke、configured callback；需正式纯规则/文件fault/protocolfixture、nativeE2E。当前专用fixture缺口，未执行。
- Status: planned（source-reviewed；未执行）。
