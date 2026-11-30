# ND00 能力账本：Plugin

返回[能力总账](capabilities.md)。本册动作共用 `G-CAP` 与下述 `G-PLUG`；原生 `planned`，验证 `source-reviewed`，正式场景一律 `planned`。本轮未执行插件领域 UI/E2E/native；主会话已运行的局部 logic/服务断言见 [validation](validation.md)，不延伸到本册未断言的 UI/native。

## G-PLUG：真实链路、owner 与结果

- UI：[`PluginStorePage`](../../../packages/ui/src/settings/PluginStorePage.tsx) 的 `handleInstall / handleUpdatePlugin / handleCheckForUpdates / handleAddMarketplace / handleUsePrompt`；[`PluginsSection.PluginList`](../../../packages/ui/src/settings/PluginsSection.tsx) 的 `handleSetEnabled / handleResetPluginConfig / savePluginOptions`。
- 投影：[`usePluginManagementStore`](../../../packages/ui/src/store/pluginManagementStore.ts)；[`runWorkspaceOperation / loadInto`](../../../packages/ui/src/store/pluginManagementStoreLoading.ts) 以 identity + `configScope` 合并加载、阻止旧上下文写回；`operationVersion` 不让旧操作清新 busy。overview 失败的 list fallback 设置 `marketplaceAvailabilityKnown=false`，**不能据空 markets 判断 orphan**。
- 公开提交：[`IPluginManagementService`](../../../packages/services/src/plugins/pluginManagement.ts) → [`createPluginManagementService`](../../../packages/services/src/plugins/pluginManagementService.ts) → [`zcodeAgentService.getPluginManagementClient` 与插件方法](../../../packages/services/src/zcode-agent/zcodeAgentService.ts)。管理独立控制面，不把安装/status 等长请求塞入聊天 admission。
- 严格 handler：[`plugins.ts`](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol/plugins.ts) 的同名 `listPlugins / getPluginsOverview / addPluginMarketplace / removePluginMarketplace / updatePluginMarketplace / installPlugin / uninstallPlugin / updatePlugin / restoreBuiltinPlugin / configurePlugin / resetPluginConfig / validatePlugin / describePlugin / setPluginEnabled`；使用 shared schema `parseParams`。CLI 证据阅读遵守 [CLI AGENTS](../../../apps/zcode-cli/AGENTS.md)。
- 权威 owner：[`bootstrap/plugins.ts`](../../../apps/zcode-cli/packages/bootstrap/src/plugins.ts) 与 [`marketplace adapter`](../../../apps/zcode-cli/packages/adapters/src/plugins/marketplace.ts)。按 plugin storage root 加锁；目录 staging/activation 与安装记录提交失败回滚；网络/hash/依赖闭包错误作为 diagnostics 或 RPC reject 返回，UI 不得把成功 envelope 当成功安装。
- 库存位置：解析 storage → CLI root → plugin root；`known_marketplaces.json`、`installed_plugins.json`、`marketplaces/**`、`cache/<marketplace>/<name>/<version>`、`data/<sanitized-plugin-id>` 是不同 owner 数据；不凭单目录缺失推导卸载。
- 配置：User 写 CLI `configResult.sources.user.path`；Workspace 写 **当前** `<workspace>/.zcode/config.json`（`resolvePluginConfigPath`，不写 outermost 项目）。实际键 `plugins.enabledPlugins[pluginId]`、`plugins.options[pluginId][key]`、`plugins.suppressedBuiltins`；inline 根来自 `plugins.dirs`。
- 成功后 reload list/overview；商店 package 变更另失效 deferred draft 并刷新 shared skill catalog。启停返回权威 `plugin + enabled` 后 reload；失败恢复 optimistic 原快照，不据旧请求清当前 pending。设置管理页与商店收尾代码不完全相同，不能声称每条路径都取消 resident session。

```text
确认目标 Host + pluginId + configScope
 → UI operation/pending → IPluginManagementService → 独立 plugin client
 → schema → plugin root 锁 → 文件配置/安装事务
 → 结果/diagnostics → reload overview/list → catalog 与新草稿重读
                    └─ 已运行 Session 的冻结引用 catalog 不由 UI 擅自改写
```

## CAP 条目 heading 索引

每个 heading 是一个语义动作；同一动作的多个 UI 入口保留在下方逐项明细表。所有条目主归属 ND34（运行发现/来源联动另注 ND13/ND35），状态均为 `planned`、源码 `source-reviewed`、本领域 UI/E2E/native 本轮未执行；主会话已运行的局部断言 scope 见 [validation](validation.md)。

### CAP-PLUG-ROUTE-AND-SCOPE Plugin entries, target scope, and section tabs

- 主归属：ND34。场景：SC-CAP-01、SC-CAP-02。
- 语义：商店独立页、Settings `plugin` section、`plugins/mcps/skills` 三 tab、User/Workspace scope 与 target service；不含安装/卸载副作用。
- 入口明细：CAP-PLUG-01、02、03、04、14、18。

### CAP-PLUG-STORE-DISCOVERY Store segments, grouping, search, and detail

- 主归属：ND34。场景：SC-CAP-02、SC-CAP-08。
- 语义：Public/Personal 分段、Featured/分类、搜索、详情/advanced、示例提示词与 Try now 的只预填行为。
- 入口明细：CAP-PLUG-05、06、07、08、09、10、11、12、13。

### CAP-PLUG-SOURCES Marketplace source add, refresh, remove

- 主归属：ND34。场景：SC-CAP-03。
- 语义：添加/刷新/移除来源；删除来源不卸载；自动刷新只覆盖 official 且节流。
- 入口明细：CAP-PLUG-16、17、19、20、21、22、23。

### CAP-PLUG-INSTALL-AND-UPDATE Install, restore-builtin, and update

- 主归属：ND34。场景：SC-CAP-04、SC-CAP-05。
- 语义：CDN/普通安装、被抑制内置恢复、按目录重装；命中 diagnostics 的失败不刷新成功投影。
- 入口明细：CAP-PLUG-24、25、26、40。

### CAP-PLUG-UNINSTALL-ORPHAN Uninstall, builtin suppression, and orphan retention

- 主归属：ND34。场景：SC-CAP-05。
- 语义：CDN 彻底清除 vs 内置 suppression 保留官方 cache；删来源只产生 orphan；orphan 可管理不可更新。
- 入口明细：CAP-PLUG-21、25、33、34；orphan 合同见“抑制、orphan、只读及同步的关键差异”。

### CAP-PLUG-CONFIG-AND-ENABLE Enable/disable, workspace override reset, and userConfig

- 主归属：ND34/ND35。场景：SC-CAP-06。
- 语义：乐观启停、Workspace reset user default、逐 `userConfig` key、secret 清除、保存 patch；不包含安装。
- 入口明细：CAP-PLUG-27、28、29、30、31、32。

### CAP-PLUG-REMOTE-SYNC Remote plugin sync and cancellation

- 主归属：ND34/ND33。场景：SC-CAP-07。
- 语义：只新增 User inventory、逐项停止、target 失效收尾；与 MCP/Skill 同步合同不同。
- 入口明细：CAP-PLUG-35、36、37、38、39。

### CAP-PLUG-CREATE-AND-TRY Plugin creator and canonical try prefill

- 主归属：ND34。场景：SC-CAP-08。
- 语义：创建插件委托 `skill-creator` 草稿；Try now/示例提示词只预填、不发送。
- 入口明细：CAP-PLUG-12、13、15。

### CAP-PLUG-DIAGNOSTICS Describe retry, missing package, and warnings

- 主归属：ND34。场景：SC-CAP-02、SC-CAP-04。
- 语义：按需 describe、零组件+error 可重试、missing 投影、插件 warning；不等于安装成功。
- 入口明细：CAP-PLUG-09、10、18。

### CAP-PLUG-COMPUTER-USE Computer Use plugin availability gate

- 主归属：ND34/ND06。场景：SC-CAP-05（可用性 gate 另见 SC-CAP-05 第 2 条与主账本）。
- 语义：CUA 插件只在支持平台注册可操作；内部 feature gate 关闭时恢复零写入；设置 section 隐藏。当前原版结论是 **unavailable / fail-closed**，原生资格为 `planned`/`missing-native-evidence`；注册存在不等于能力可用，不能用 `undefined` 代替“当前不可用”。
- 入口明细：见“抑制、orphan、只读及同步的关键差异”第 2 条与主账本 CAP-ROUTE。

## 实际参数、schema 与展示字段

[`zcode-protocol/index.ts`](../../../packages/shared/src/zcode-protocol/index.ts) 的 `zcodePluginInfoSchema / zcodePluginUserConfigOptionSchema / zcodePlugins*ParamsSchema` 是运行时合同；不复制成另一份 DTO。

| 对象              | 实际成员及边界                                                                                                                                                                                                                                                                                                                                                                            |
| ----------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 目标/标识         | service `workspacePath, workspaceIdentity?, remoteSessionId?`；wire `workspace`；`pluginId=<manifest.name>@<marketplace>`；`configScope / scope=user\|workspace`。商店安装即使兼容调用传 workspace 也强制 Host User inventory，并只对没有显式开关的 ID 补默认启用                                                                                                                         |
| Plugin info       | `id,name,description?,version?,enabled,source,marketplace,author?,authorUrl?,homepage?,skillCount?,skillRootCount,commandRootCount,components?,declaredMcpServerNames?,hostMcpServerNames?,mcpServerNames,hookDetails?,rootPath,userConfig?,configuredOptions?,packageStatus?,rootSource?,enabledSource?,optionSources?`；`source` 真实发现值 `inline/official/cache`，缺包占位 `missing` |
| 组件分组          | schema `agent/command/skill/hook/mcp`；详情展示顺序 `mcp,skill,command,agent,hook`；每项 `name,description?`，与 enabled 无关的权威枚举，不在 UI 凑一个数量                                                                                                                                                                                                                               |
| Hook 明细         | `event,type,command,sourcePath,runnable,args?,async?,shell?,timeout?,timeoutMs?,statusMessage?,matcher?`；只读声明不代表授权或已执行                                                                                                                                                                                                                                                      |
| `userConfig[key]` | 任意 manifest 注册 key，实际 schema 成员 `type=string\|number\|boolean\|directory\|file`、`title,description,default,required,sensitive`；**没有固定通用配置 key 名单**，每个动态 key 从 `Object.entries(plugin.userConfig)` 注册 `data-config-key`，场景必须逐 key 参数化                                                                                                                |
| 值及 patch        | `options` 只提交显式草稿；`clearOptionKeys[]` 提交显式清除；number 用有限数转化；secret 空串表示不改，`null` 草稿表示清除，不能误擦既有 secret。UI `required` 只是标记；`configureZCodePlugin` 规范化 primitive，不额外证明完整 manifest required 校验                                                                                                                                    |
| secret 投影       | handler `toPluginInfo` 从 `configuredOptions` 去掉 `sensitive=true` 值，保留 `optionSources`；本轮不得读真实配置补值。显示/隐藏只作用当前输入草稿，不能取回已存 secret                                                                                                                                                                                                                    |
| 商店信息          | `listing` 的展示名/描述及 i18n、icon/category/author/homepage/privacyPolicy/termsOfService/heroImage/examplePrompts/requiresPaidPlan 由目录提供；`requiresPaidPlan` **提示徽标，不是安装 gate**。信息区 `developer/category/version/website/privacyPolicy/termsOfService` 无值省略；外链仅 `https://` 并经 platform `openExternal`                                                        |
| 市场 summary      | `id,name,source,description?,lastUpdated?,pluginCount,isOfficial?,featured?,refreshFailure?`；刷新失败含时间/消息，不能写成目录成功                                                                                                                                                                                                                                                       |
| 安装结果          | `installedPlugins[],dependencyClosure[],diagnostics[]`；市场变更 `marketplace?/marketplaces?/diagnostics?`；describe `components[],metadata?,diagnostics?`；卸载 `removedPlugin?,diagnostics[]`；取消 `operationId,cancelled`                                                                                                                                                             |

## 动作逐项注册与 gate

表内每行是一个 `CAP-PLUG-*` 条目；`G-PLUG` 定义公共结果/持久化/异常/cleanup，行内补差异。任务除注明外为 ND34；运行发现另依 ND13/ND35。

| 条目        | 真实入口 / callback 或 action 键                                    | 参数、结果、显隐/异常与清理                                                                                                                                          | 场景          |
| ----------- | ------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------- |
| CAP-PLUG-01 | Settings `plugin` / 商店 `onManageInstalled → plugin`               | User/Workspace target；实际管理已安装视图，非旧 Installed tab；无 workspace 空态                                                                                     | SC-CAP-01、02 |
| CAP-PLUG-02 | `PluginScopeMenu.onScopeKeyChange`                                  | `user` 或 connected workspace identity；目标服务一起切换；断连 scope 提示退 User；不重写库存                                                                         | SC-CAP-01     |
| CAP-PLUG-03 | `Tabs.onValueChange`                                                | 实际 `plugins/mcps/skills`；`commands` 兼容归 plugins，独立命令 section 不恢复第四 tab；隐藏 forceMount 不停止 runtime                                               | SC-CAP-01     |
| CAP-PLUG-04 | settings search `onChange / onClear`                                | 键 `plugins/mcps/skills/commands`；客户端筛选；不写配置或卸载未匹配能力                                                                                              | SC-CAP-01、02 |
| CAP-PLUG-05 | 商店 `segment → public / personal`                                  | Public 仅 `zcode-plugins-official`（内置+CDN）；Personal 全部个人来源；搜索时统一结果流                                                                              | SC-CAP-02     |
| CAP-PLUG-06 | 商店 search `onQueryChange`                                         | 展示名/描述/稳定 ID 等当前匹配；跨公开/个人；无结果空态；不恢复 retired ID                                                                                           | SC-CAP-02     |
| CAP-PLUG-07 | `plugin-store-group-toggle → toggleGroup`                           | 键 `category:<category>`、`marketplace:<id>`；默认全展开，手动收起只显前6；UI-only                                                                                   | SC-CAP-02     |
| CAP-PLUG-08 | 卡片 click/Enter/Space、Installed Strip、settings 行 `onOpenDetail` | `pluginId`；进入详情存列表 scroll，返回恢复；条目消失退出详情                                                                                                        | SC-CAP-02     |
| CAP-PLUG-09 | 详情 `onRetryDescribe → describePlugin(force=true)`                 | `pluginName,marketplace`；未安装按需；cache `loading/loaded/error`；零组件+error diagnostic 可重试；无实际“编辑 manifest”UI                                          | SC-CAP-02、04 |
| CAP-PLUG-10 | 详情 `<details>` 更多详情开合                                       | `rootPath,hookDetails,warnings`；只读；Settings 注入配置，商店不注入可写配置                                                                                         | SC-CAP-02、06 |
| CAP-PLUG-11 | 详情 `website/privacyPolicy/termsOfService`                         | 经 `platform.openExternal`；只渲染 HTTPS 候选，非 HTTPS 无入口；本轮不触发                                                                                           | SC-CAP-02     |
| CAP-PLUG-12 | 已安装 `plugin-store-try-now`                                       | **当前代码仍有立即试用按钮**，`onUsePrompt(item,"")` 只填 canonical Plugin mention；与 CONTEXT“唯一入口”文字不一致，以 callback 保留                                 | SC-CAP-08     |
| CAP-PLUG-13 | `plugin-store-example-prompt → onUsePrompt`                         | 未安装只启动安装，不创建任务；已安装 `onCreateTask(initialPrompt,initialPromptMention)`，不自动发送；无 workspace/callback noop                                      | SC-CAP-08     |
| CAP-PLUG-14 | 设置 browse / New `add-marketplace`                                 | 仅 User scope；`requestPluginStoreOpen` 先离开 Settings；Workspace 无商店 package/cache 入口                                                                         | SC-CAP-01、03 |
| CAP-PLUG-15 | New `plugin-create-menu-item → usePluginCreator.create`             | `skillsService.list` 解析创建技能预填；需 target + `onCreateTask`；RPC ready、scope active/read-only guard；只新建草稿，不执行 scaffold                              | SC-CAP-08     |
| CAP-PLUG-16 | `plugin-store-refresh → handleRefresh → handleCheckForUpdates`      | `updateMarketplace(null)` 全市场手动刷新 + store order 强刷；不受自动节流；error diagnostics 保留 partial-success并报告失败                                          | SC-CAP-03、04 |
| CAP-PLUG-17 | 页 effect `claimMarketplaceAutoRefresh`                             | 仅 official；10分钟，`max(lastUpdated,lastAttemptAt)`；发起占位抑重复，尝试内存/成功时间落盘；不自动更新 package                                                     | SC-CAP-03     |
| CAP-PLUG-18 | settings `SettingsResourceHeaderActions.onRefresh`                  | initialize list/overview **本地重读**，不同于手动联网刷新；无 ready 目标不发请求                                                                                     | SC-CAP-01、03 |
| CAP-PLUG-19 | `plugin-store-sources-open / onOpenChange`                          | Sources Dialog 只列表/刷新/移除，新增独立 Dialog；关闭 UI 不删来源                                                                                                   | SC-CAP-03     |
| CAP-PLUG-20 | Sources `onUpdateMarketplace`                                       | 单 `marketplace`；`marketplace:update:<id>` busy；失败记录显示，官方也可刷新                                                                                         | SC-CAP-03     |
| CAP-PLUG-21 | Sources `onRemoveMarketplace`                                       | 非 official 才有按钮，**没有额外确认 callback**；只移除 known record，不删安装/cache/data；已有插件变 orphan                                                         | SC-CAP-05     |
| CAP-PLUG-22 | Add source input / Enter / submit `handleAdd`                       | `source.trim()`；支持 Git/GitHub/URL/本地来源；空禁用，pendingRef 防重，IME确认不提交；失败留输入/弹层，成功清草稿、转 personal                                      | SC-CAP-03     |
| CAP-PLUG-23 | Add source `selectDirectory / handleDrop`                           | `canSelectFilePath` gate，Web 隐藏；首个 File → platform `getPathForFile`；取消选择留输入，不复制用户文件                                                            | SC-CAP-03     |
| CAP-PLUG-24 | 卡片/详情 install `handleInstall`                                   | `pluginName,marketplace,scope=user`；op `plugin:install:<name>@<market>`；hash/manifest/闭包错误不换掉旧记录，成功刷新能力                                           | SC-CAP-04     |
| CAP-PLUG-25 | Restorable install `restoreBuiltin`                                 | op `plugin:restore:<id>`；清 suppression + 重读 +立即播种；干净 User config/data；不是 CDN下载                                                                       | SC-CAP-05     |
| CAP-PLUG-26 | 行内/角标/详情 update 与 menu update `handleUpdatePlugin`           | op `plugin:update:<id>`；`update-available/version-changed` 且非 orphan；不强制变 enabled；失败保旧版/角标。wire update 是按现有目录重装，不等同 CLI先刷新目录的命令 | SC-CAP-04、05 |
| CAP-PLUG-27 | settings Switch / detail menu enabled `handleSetEnabled`            | `pluginId,enabled,scope`；optimistic + pending；store按 target/scope/request归属恢复失败；商店自身 actions 没有 `onSetEnabled`，因此商店卡片不显示启停项             | SC-CAP-06     |
| CAP-PLUG-28 | settings row restoreUserDefault / detail menu resetConfig           | `resetPluginConfig(id,"workspace")`；row仅 `enabledSource=workspace` 显示，详情注入 reset callback后可见；**只删 enabled override，保留 options/secret**             | SC-CAP-06     |
| CAP-PLUG-29 | `plugin-store-config-input → onSetDraft`                            | 每个 `userConfig[key]`；boolean Switch / number / text/file/directory；敏感 password；未编辑字段不落盘                                                               | SC-CAP-06     |
| CAP-PLUG-30 | secret Eye/EyeOff                                                   | `revealedSecrets[key]`；只显示当前草稿；保存 busy禁用；不重新获取服务端 secret                                                                                       | SC-CAP-06     |
| CAP-PLUG-31 | `plugin-store-config-clear → onClearOption` / undo                  | 有本 scope 来源或clear pending；敏感或Workspace才可清；toggle `null`/移除草稿，**须 Save才提交**                                                                     | SC-CAP-06     |
| CAP-PLUG-32 | `plugin-store-config-save → savePluginOptions`                      | op `plugin:configure:<id>`，`options,clearOptionKeys`；空patch noop；失败保草稿；成功仅清该plugin草稿并reload                                                        | SC-CAP-06     |
| CAP-PLUG-33 | row / detail / store menu uninstall `requestUninstall`              | `pendingId`；missing package Settings行隐藏菜单/advanced，商店仍允许清安装记录；不立即删                                                                             | SC-CAP-05     |
| CAP-PLUG-34 | uninstall `onCancel / onConfirm`                                    | cancel只清pending；confirm默认 `removeCache=true`，无UI `keep-data`；store失败仍会走收尾并清dialog，错误必须读store，不宣称弹层一定留存                              | SC-CAP-05     |
| CAP-PLUG-35 | remote Upload `setRemotePluginSyncOpen`                             | ready + remote target + `desktop-continuous` + local service + path；跟所选 scope target，不用激活A服务处理B                                                         | SC-CAP-07     |
| CAP-PLUG-36 | remote existing filter / row checkbox / selectAll / clearAll        | `showExistingRemotePlugins,selectedIds`；仅missing可选，默认选missing；既有插件不可覆盖                                                                              | SC-CAP-07     |
| CAP-PLUG-37 | remote `syncSelected`                                               | single-flight + no-selection + remote write preflight；inline archive / market source+install，之后 portable options + enable；scope固定 User                        | SC-CAP-07     |
| CAP-PLUG-38 | remote per-item `stopPluginSync`                                    | 本run生成operationId取消支持的 add/install；其余已开始RPC可仍完成；queued/active有stopped，不能等同rollback                                                          | SC-CAP-07     |
| CAP-PLUG-39 | remote `handleOpenChange` / unmount cleanup                         | preflighting/syncing禁止用户关闭；target失效unmount abort、旧结果不回UI；服务临时archive finally清理                                                                 | SC-CAP-07     |
| CAP-PLUG-40 | 兼容 `validateSource → validatePlugin`                              | store方法/公开端口仍在，**当前商店无 validate UI callback**；op `marketplace:validate:<source>`，source/pluginName/marketplace 可用；不恢复隐藏按钮                  | SC-CAP-04     |

## wire 键全集（本册范围）

真实注册在 [`zcodeProtocolMethods`](../../../packages/shared/src/zcode-protocol/index.ts)。各动作通过 G-PLUG 的同名公开方法与 handler，不能把旧 `IPluginsService/pluginStore` 当现行写入路径。

| wire 键                            | CAP 条目 / 参数                                                        |
| ---------------------------------- | ---------------------------------------------------------------------- |
| `plugins/list`、`plugins/overview` | 01–04、08、18；`workspace,configScope?`                                |
| `plugins/describe`                 | 09；`workspace,marketplace,pluginName`                                 |
| `plugins/marketplace/add`          | 22、37；`workspace,source,dryRun?,operationId?`                        |
| `plugins/marketplace/remove`       | 21；`workspace,marketplace`                                            |
| `plugins/marketplace/update`       | 16、17、20；`workspace,marketplace?,operationId?`                      |
| `plugins/install`                  | 24、37；`workspace,pluginName,marketplace,scope?,dryRun?,operationId?` |
| `plugins/update`                   | 26；`workspace,pluginId?,marketplace?`                                 |
| `plugins/uninstall`                | 33、34；`workspace,pluginId?/pluginName?/marketplace?,removeCache?`    |
| `plugins/restoreBuiltin`           | 25；`workspace,pluginId`                                               |
| `plugins/setEnabled`               | 27、37；`workspace,pluginId,enabled,scope?,operationId?`               |
| `plugins/configure`                | 32、37；`workspace,pluginId,options,clearOptionKeys?,scope?,dryRun?`   |
| `plugins/resetConfig`              | 28；`workspace,pluginId,scope?`                                        |
| `plugins/cancelOperation`          | 38；`operationId`，仅本同步run拥有的远端操作                           |
| `plugins/validate`                 | 40；`workspace,source?/pluginName?/marketplace?`                       |

## 抑制、orphan、只读及同步的关键差异

1. [`uninstallZCodeMarketplacePlugin`](../../../apps/zcode-cli/packages/bootstrap/src/plugins.ts) **先查 installed record**：official CDN也是marketplace安装，删除记录+可写cache/data+User config并清错误suppression。无记录的真正内置才写`suppressedBuiltins`，清User enabled/options和data，保留不可变catalog/cache供离线详情/恢复；不能把source="official"全部当builtin。
2. [`NodePluginAdapter.discoverPluginsSync`](../../../apps/zcode-cli/packages/adapters/src/plugins/index.ts) 在发现层过滤抑制official ID；默认重启不复活。恢复移除suppression并即时seed；`computer-use@zcode-plugins-official`另有 internal gate，gate关闭写盘前拒绝；当前 [`official-plugin-definitions`](../../../apps/zcode-cli/packages/bootstrap/src/app/official-plugin-definitions.ts) 明确CUA为不可用占位，不把OS availability helper的supported当真实能力。
3. [`removeMarketplace`](../../../apps/zcode-cli/packages/adapters/src/plugins/marketplace.ts) 仅写known集合；[`buildStoreItems / canUpdatePluginItem`](../../../packages/ui/src/settings/pluginStoreListing.ts) 仅在来源存在性已知且丢关联时判orphan，仍可详情/配置/启停/卸载，同源重新添加恢复关联；更新按钮受orphan guard禁止。
4. 缺包`packageStatus=missing`与orphan不是一回事；缺包占位保留配置投影，row菜单和advanced隐藏；不可伪造可执行组件。市场列表主动过滤`restore-legacy-sessions@zcode-plugins-official`，管理库存仍可处理已有安装。
5. [`RemotePluginSyncDialog`](../../../packages/ui/src/settings/RemotePluginSyncDialog.tsx) 与 [`createPluginSyncService`](../../../packages/services/src/plugin-sync/pluginSyncService.ts) 分别拥有UI run/远端import。inline来源读取User `plugins.dirs`，拷贝到远端User插件根，原子rename后追加远端绝对路径；config失败回滚新目录。market源Git/GitHub/URL远端重取；file/directory/settings source以归档镜像传递，只包含所选依赖闭包。
6. 同步不覆盖现有plugin ID/target；默认archive限50MiB，拒路径逃逸/不支持的overwrite；临时解包`finally rm`。portable options仅两端schema认同的非secret、非file/directory primitive；其余显示需要手动配置。不能从“synced”扩展到认证secret也同步。
7. 插件Hook当前 [`canRunPluginHooks`](../../../apps/zcode-cli/packages/adapters/src/plugins/index.ts) 返回true（第三方与内置一致）；workspace trust的fail-closed **不能扩大声称覆盖所有插件Hook**。`agents/lspServers/outputStyles/channels/settings`在validate compatibility是diagnosticOnly，详情agent枚举不证明runtime能执行plugin agents；ND35另核定义来源。

## 正式场景

### SC-CAP-01 Capability scope, navigation, and stale responses

- Setup: 两个同路径不同identity的已连接目标、一个断连目标；User与Workspace配置不同；MCP/Command编辑器锁定目标；一级Settings已打开。
- Action: 参数化 CAP-PLUG-01–04、14、18；切`plugins/mcps/skills`、独立commands与兼容值；切scope、断连、再次一级跳转。
- Assertions: 每个目标服务与scope一致；User/Workspace不是两份安装；stale结果不写新target；编辑目标丢失置空并关闭不回落别项目；浏览无效scope明确退User；搜索不持久修改能力。
- Required evidence: PluginsSection、PluginScopeMenu、useWorkspaceServicesResolution、pluginManagementStoreLoading的已审callback；需要logic、组件、host契约及native E2E。未确认已有完整scope fixture，属测试缺口。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-02 Store listing, detail, and visibility

- Setup: 合成official内置/CDN、personal、orphan、缺包、retired安装；超过6条分类；多locale；可用/不可用链接及图片。
- Action: CAP-PLUG-05–11及04、08；public/personal/search、group开合、mouse/Enter/Space打开、返回、重试describe、advanced、信息链接。
- Assertions: 实际来源分组与Featured；retired不进browse；component名称/数量来源权威且停用仍列声明；无值隐藏、HTTPS外链经平台；loading/error不伪装空成功；返回滚动恢复；无manifest CRUD UI。
- Required evidence: PluginStoreListView、PluginStoreDetailView、pluginStoreListing、handler toPluginInfo；需要投影logic、组件、平台fake及native E2E。当前未核实可直接运行的插件详情专用测试。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-03 Source add, refresh, and auto-refresh throttle

- Setup: 合成local/Git/GitHub/URL来源、official；成功/失败的lastUpdated；fake平台目录与IME事件；受控无网络adapter。
- Action: CAP-PLUG-14、16–23；进入页面触发auto claim、手动全刷新/单源刷新、来源管理、目录取消/drop、Enter/按钮添加和失败重试。
- Assertions: 手动全源不受10分钟限制；auto仅official且发起即占位；失败partial成功仍告知；来源添加成功转personal并清草稿，失败保留；IME/重复只有一次提交；Web不出现本地选择；官方无remove UI。
- Required evidence: officialMarketplaceAutoRefresh、AddMarketplaceSourceDialog、store updateMarketplace、CLI marketplace adapter；需要logic/handler/文件事务与native E2E；不使用真实网络或凭据。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-04 Install, update, cancel compatibility, and failure atomicity

- Setup: 合成manifest、依赖闭包、CDN archive/hash不匹配、旧安装记录；受控adapter；没有真实用户目录。
- Action: CAP-PLUG-09、16、24、26、40；安装/升级、describe错误重试、无UI validate端口、取消已拥有operation。
- Assertions: success envelope内error diagnostic不当成功；hash/manifest/事务失败保旧记录与cache；update保持显式enabled；User inventory与workspace override不混；临时目录/activation在失败取消后清理；旧UI响应不写新scope。validate兼容词表不把diagnosticOnly当可执行。
- Required evidence: plugins protocol handlers、marketplace installMarketplacePlugin、atomic-directory与zip-source；需要协议schema、adapter文件/hash故障fixture及native E2E。当前未定位完整生命周期正式测试，不能借目录/函数存在放行。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-05 Builtin suppression, orphan, and full uninstall

- Setup: 真正builtin无installed记录；同官方市场CDN有记录；个人已装资源；可恢复suppression；缺包；User/Workspace options并存。
- Action: CAP-PLUG-21、25、26、33、34；取消/确认卸载、重启发现、恢复、删源再同源添加、orphan update尝试。
- Assertions: builtin抑制跨重启、catalog/cache保留、User config/data清；CDN删record/cache/data不写builtin suppression；缺来源不卸载、orphan可配置启停卸载不可更新；同源重新关联；错误处理不把UI收尾当成功；不删其他Workspace配置；CUA内部gate关闭恢复零写入。
- Required evidence: uninstallZCodeMarketplacePlugin、restoreBuiltinPluginCore、NodePluginAdapter、removeMarketplace；需要handler+临时文件重启fixture、组件/native E2E；本轮未运行。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-06 Per-key config, enable/disable, and inherited reset

- Setup: 每种userConfig type、required/default/sensitive、本scope与继承值；失败RPC和旧返回；合成secret占位不读生产值。
- Action: CAP-PLUG-27–32；参数化每个manifest注册key，edit/reveal/clear/undo/save、开关、Workspace reset。
- Assertions: 只写显式patch；secret空串不改/显式clear才删；服务投影不包含secret；失败保草稿/回滚开关；reset只删Workspace enabled不清options；目录file字段是字符串控件不假造file picker；商店菜单无未注入启停；仅marker不足以宣称required服务验证。
- Required evidence: PluginConfigControls、buildPluginConfigPatch、setPluginEnabledOptimistically、configureZCodePlugin、resetZCodePluginConfig；需要logic/严格协议/磁盘结果/native E2E，当前专用fixture缺口。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-07 Remote plugin sync, per-item stop, and cleanup

- Setup: local inline/market来源、remote同ID/同目录已存在、不可写target、portable/secret/path配置；fake local/remote公开服务并控制迟到完成。
- Action: CAP-PLUG-35–39；打开/过滤/逐项或全选/清空/start、preflight拒绝、逐项stop、关闭尝试及target失效。
- Assertions: 仅missing同步、不覆盖；User配置归remote；归档上限/逃逸拒绝；config失败删新目录；非secret非路径同schema才同步；同步中不关闭；stop只取消本runoperation，可已落盘不假称回滚；abort旧UI结果、不再发后续步骤；finally临时资源清。
- Required evidence: RemotePluginSyncDialog.syncSelectedRemotePlugins、createPluginSyncService、RemoteSyncActions；需要服务mock、archive安全/临时文件fixture、handler取消与native E2E；未确认现有完整专用测试。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-08 Plugin creation and try-prefill without execution

- Setup: 创建技能存在/缺失、可写/只读/断连target；已装/未装plugin及示例prompt；task callback fake。
- Action: CAP-PLUG-12、13、15；立即试用、每个Example Prompt、新建插件；加载期间换scope。
- Assertions: 已装只创建草稿并传canonical mention，不send；未装先安装不创建；创建技能查找失败提示、只读或stale不新建；当前try-now存在，与CONTEXT唯一入口文字漂移明确保留。
- Required evidence: handleUsePrompt、PluginStoreDetailView、usePluginCreator、pluginCreatorPrefill；需要logic/组件/new-task公开边界/native E2E；本轮不运行或执行技能脚本。
- Status: planned（source-reviewed；未执行）。
