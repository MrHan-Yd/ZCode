# ND00 能力账本：Subagents 与 commands 定义

返回[能力总账](capabilities.md)。本册是配置定义，运行child/工具发送/停止归ND20与命令账本；不把文件CRUD当子代理执行。任务ND35，plugin来源ND34，模型意图ND20，同步ND33；场景全`planned`。本轮未执行本领域 UI/E2E/native；主会话已运行的局部 logic/服务断言见 [validation](validation.md)。

## G-SUB：Local Settings与runtime配置分离

- [`SubagentsSection`](../../../packages/ui/src/settings/SubagentsSection.tsx) **忽略传入workspace props，scope只列本机已连接tabs**（排`remoteTarget/remoteSessionId/workspaceIdentity`），`useBaseWorkspaceServices`提供`subagentsService/modelSelectionService`。远端subagent设置不是当前可达能力。
- UI组件局部`agents,selectedScopeKey,requestId,editingAgent,saving,operatingAgentId`；`projectSettingsSubagents`以`result.pluginAgents`一文件一条代替runtime canonical+bare alias。变更后`refreshMentionStore`刷新已loaded [`subagentsStore`](../../../packages/ui/src/store/subagentsStore.ts)，不是第二个写入owner。
- 公开 [`ISubagentsService`](../../../packages/services/src/subagents/subagents.ts) → [`createSubagentsService`](../../../packages/services/src/subagents/subagentsService.ts)文件/state写入与配置sync共用`enqueueWrite`。User根由[`resolveZCodeStorageRoot`](../../../packages/services/src/subagents/subagentStorage.ts)读取User CLI `storage.dir`，`<storageRoot>/agents`；Workspace `<workspace>/.zcode/agents`；state `<storageRoot>/v2/agents-state.json`。不能把user根固定写成dataBaseDir或home。
- create/update校验name3–50字符字母数字连字符、description/systemPrompt必填、保留builtin names拒绝；serialize→parse即将写文件再提交，create `wx`防覆盖；update新文件后迁移disabledID、删旧路径；delete `rm(filePath)`清`disabledAgentIds`对应ID。**UI有readonly gate，但服务delete/update oldFilePath没有Skill式受控root校验，不扩展成任意路径安全保证。**
- 三个state真实键`disabledAgentIds,builtInModelSelectionOverrides,pluginAgentModelSelectionOverrides`。builtin完整名单`general-purpose,Explore,architect,frontend,backend,ui-designer,tester,reviewer,bug-fixer`；每个独立模型覆盖；通用两名不进入专业团队勾选（团队设置不在本册）。
- User定义默认启用，禁用写稳定`user:user:<lower-name>`；Workspace始终enabled，**无enabled Switch**，plugin/builtin无Switch。builtin+plugin配置文件readonly仍允许model/effort override，不代表角色运行工具不可写。
- runtime证据 [`loadZCodeAgentProfiles / loadPluginAgentProfiles`](../../../apps/zcode-cli/packages/bootstrap/src/subagents.ts)：User+Workspace文件、state迁移和解析；停用仅过滤source=user；project permissionMode被sanitize，不能靠仓库profile升级权限；enabledplugin规范名`<plugin>:<agent>`，bare alias仅唯一且无保留名冲突。Plugin stable override ID `plugin:<pluginId>:<bare lower>`不含版本，升级沿用；当前CLI确有plugin profile加载，不能把plugin validate旧diagnosticOnly词表当无实现结论。
- runtime同名优先与Settings列资源不同：service allRuntime按后者name覆盖、停用User不遮enabled builtin；settingsUserOnly不读取Workspace，同名user仍列资产。`agents`本轮不是task/child运行事实。
- 保存/启停/override后reload Settings+mention；未见本组通用“强停现有Session”路径。失效模型有选择提示/保存拒绝，model view非ready保原意图不误认删除；override写入成功之后refresh失败只提示，不回滚磁盘。

```text
Local scope + form草稿 → localHostServices.subagentsService
 → enqueueWrite → agent Markdown / agents-state（权威配置）
 → result → Settings/mention重读 → 下一runtime加载profile
Builtin/plugin inline model+effort → 即改即存完整ModelSelection → state（不改readonly md）
```

### 字段与菜单注册全集

| 对象                    | 当前实际字段 / 动作key                                                                                                                                                                                                                                                                                                                          |
| ----------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| AgentSummary            | `id,name,description,systemPrompt,color?,modelSelection?,defaultModelSelection?,modelSelectionOverride?,tools?,disallowedTools?,injectAgentsMd?,skills?,permissionMode?,maxTurns?,background?,mcpServers?,path,scope=built-in\|workspace\|user,source=built-in\|user\|plugin,enabled,readOnly?,projectPath?,pluginId?,pluginName?,diagnostics?` |
| 可见表单                | `name,description,systemPrompt,color,model,thoughtLevel,injectAgentsMd,inheritAllTools,selectedTools`；New `scopeKey`可切本机User/Workspace，Edit scope禁用但name可rename；`saving`锁save/cancel/delete                                                                                                                                         |
| 保留但不提供新控件      | `preservedTools`（未知工具），`disallowedTools,skills,permissionMode,maxTurns,background,mcpServers`从initial随保存；不能假造这些字段有可编辑页面                                                                                                                                                                                               |
| ModelSelection / UI菜单 | `providerId,modelId,options.reasoningLevel`；UI sentinel`inherit`；footer key `subagent-model:inherit`（User form）、`subagent-model:built-in-default`（builtin/plugin inline）；候选由local modelSelectionService，`onManageModels`只form提供，inline明确不提供                                                                                |
| reasoning               | metadata支持选档才显示；`not-applicable/unknown/loading/unsupported/supported`；显式档位非法校验；换型号取新registry默认档位；StartPlan推荐取消不写，不假称直接执行provider                                                                                                                                                                     |
| 颜色16键                | `red,blue,green,yellow,purple,orange,pink,cyan,teal,indigo,fuchsia,lime,deepRed,deepGreen,deepBlue,deepPurple`；usedColorCounts仅当前scope自建profile、不受search影响，重复颜色可选不是gate                                                                                                                                                     |
| tools注册9键            | `Read,Grep,Glob,Bash,Edit,Write,WebFetch,WebSearch,TodoWrite`；mode `all/custom`；undefined/空/`*`按全部展示；未知工具保留；不能在账本执行这些工具                                                                                                                                                                                              |
| Markdown                | [`serializeSubagentMarkdown`](../../../packages/services/src/subagents/subagentMarkdown.ts)实际frontmatter`name,description,color,model,thoughtLevel,tools,disallowedTools,skills,permissionMode,maxTurns,background,mcpServers,injectAgentsMd`与body；Structured selection只存一份，兼容旧model迁移不在UI写两份map                             |
| capability/list         | `userScopeAvailable,userScopeReason=desktop_only?`；`mode=settingsUserOnly/allRuntimeScopes`；diagnostics`code,message,path?`；新建User gate与本机workspace路径gate分别判断                                                                                                                                                                     |

## CAP 条目 heading 索引（Subagents）

每个 heading 是一个语义动作；逐项表保留同语义入口。主归属 ND35/ND20（来源 ND34、同步 ND33）；全部 `planned`、源码 `source-reviewed`、本领域 UI/E2E/native 本轮未执行；主会话已运行的局部断言 scope 见 [validation](validation.md)。

### CAP-SUB-ROUTE-SCOPE Local-only scope, builtin list, and Settings config root

- 主归属：ND35/ND20。场景：SC-CAP-17。
- 语义：仅本机已连接 workspace；远端不可达；9 个 builtin 全列；plugin 定义只读；User/Workspace 配置根与 state。
- 入口明细：CAP-SUB-01、02、03、04、13、22。

### CAP-SUB-CRUD Self-created subagent create, edit, delete, and rename

- 主归属：ND35/ND20。场景：SC-CAP-18。
- 语义：只编辑 self-created；字段/颜色/tools/inject；保存迁移 disabledID、删旧文件；不停止运行 child。
- 入口明细：CAP-SUB-06、07、08、09、10、11、12。

### CAP-SUB-MODEL-OVERRIDE Builtin/plugin model and effort override

- 主归属：ND35/ND20。场景：SC-CAP-19。
- 语义：readonly markdown 不写；完整 ModelSelection 即改即存；恢复继承；plugin stable ID 跨版本。
- 入口明细：CAP-SUB-05、09、14、15、16。

### CAP-SUB-GITHUB-SYNC Subagent config sync and scope backup

- 主归属：ND35/ND33。场景：SC-CAP-20。
- 语义：User 顶层 md + 三 state 键；Workspace 无 state；merge/replace；secret warning；备份。
- 入口明细：CAP-SUB-17、18、19、20、21。

## Subagents动作逐项账本

| 条目       | callback / 实际动作                              | 参数、提交结果及例外（G-SUB）                                                                                                                     | 场景          |
| ---------- | ------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------- | ------------- |
| CAP-SUB-01 | section`subagents` / `loadAgents`                | base/local服务；User mode settingsUserOnly、Workspace allRuntimeScopes；readonlyplugin一文件一条，全部9builtin仍列                                | SC-CAP-17     |
| CAP-SUB-02 | scope `setSelectedScopeKey`                      | User或本机connectedworkspace；remote完全排除；New form能切scope，Edit禁用；不迁移已有文件                                                         | SC-CAP-17、18 |
| CAP-SUB-03 | search `setQuery / clear`                        | name/description/model/path/scope/source/tools/disallowedTools/skills；UI-only，颜色占用不随search改变                                            | SC-CAP-17     |
| CAP-SUB-04 | header `refreshWithSyncStatus`                   | list+local同步meta并发重读；plugin初始化后再refresh，不poll制造重复目录                                                                           | SC-CAP-17     |
| CAP-SUB-05 | model读取error Retry `modelSelectionRead.reload` | retry local modelSelectionService view；不清invalid草稿/不造候选                                                                                  | SC-CAP-19     |
| CAP-SUB-06 | New / 空态New `handleAddNew`                     | User capability或Workspace路径才提供；只开草稿                                                                                                    | SC-CAP-18     |
| CAP-SUB-07 | self-created row edit `handleEdit`               | `scope=user/workspace,source=user,readOnly!=true`；builtin/plugin不能编辑md；click/键盘共享row interaction                                        | SC-CAP-18     |
| CAP-SUB-08 | form字段/颜色/tools/inject controls              | 每字段及16颜色/9tools见上表；all/custom与保留工具合并；无新disallowed/maxTurns等控件                                                              | SC-CAP-18     |
| CAP-SUB-09 | form model/footer/reasoning/manageModels         | footer keys精确见上表，inherit删显式selection；选非ready保意图、确定失效拒save；管理跳模型设置                                                    | SC-CAP-18、19 |
| CAP-SUB-10 | form Save `handleSave`                           | create`config,provider,scope,workspacePath,workspaceIdentity`；update另`agentId,oldFilePath`；成功reload两projection、关闭editor，失败toast留草稿 | SC-CAP-18     |
| CAP-SUB-11 | form Cancel/breadcrumb `handleCancelForm`        | 清editing/showForm；不删除持久profile、不停止child                                                                                                | SC-CAP-18     |
| CAP-SUB-12 | row/form delete `handleDelete`                   | selfcreated gate；confirm取消无写；确认`agentId,filePath`；清file+disabledID，失败toast/pending finally                                           | SC-CAP-18     |
| CAP-SUB-13 | User self-created Switch `handleToggle`          | `agentId,enabled` → state，Workspace/plugin/builtin无Switch；成功reload；不直接kill运行child                                                      | SC-CAP-17、18 |
| CAP-SUB-14 | inline builtin/plugin Model change               | `handleModelOverrideChange` → builtin`agentName`或plugin`agentId`+完整selection；即改即存、失败控件回旧projection                                 | SC-CAP-19     |
| CAP-SUB-15 | inline effort `onValueCommit`                    | 保model identity只改reasoning；支持metadata档位且pending锁；写完整selection防旧map分裂                                                            | SC-CAP-19     |
| CAP-SUB-16 | inline footer`subagent-model:built-in-default`   | 清该ID/name覆盖，恢复继承main模型，不改其他builtin/plugin；Readonly md不写                                                                        | SC-CAP-19     |
| CAP-SUB-17 | sync status/goLogin                              | base local `getConfigSyncStatus(workspacePath?)`；goLogin→modelSmartConfig；无userCapability不提供User同步                                        | SC-CAP-20     |
| CAP-SUB-18 | sync Upload `handleUploadConfig`                 | `confirmSecretUpload?,workspacePath?`；busy/error/unchanged；不默认上传全部runtime state                                                          | SC-CAP-20     |
| CAP-SUB-19 | secret warning confirm/cancel                    | 显式confirm重发，取消丢warning不外发；只列文件/行/规则                                                                                            | SC-CAP-20     |
| CAP-SUB-20 | download preview/checkbox/confirm/cancel         | `expectedRemoteRevision,strategy,confirmReplace`，含stateChange摘要；merge/replace不同，cancel不写                                                | SC-CAP-20     |
| CAP-SUB-21 | backup open/radio/restore/cancel                 | `backupDir,workspacePath?`；已知backup、先备当前；恢复完整配置，不覆盖其它scope；reload+meta                                                      | SC-CAP-20     |
| CAP-SUB-22 | 兼容 `getPrimaryUserAgentsDirectory`             | 公共service仍在，会mkdir返回path；**当前SubagentsSection没有“打开目录”callback**，不恢复旧按钮                                                    | SC-CAP-17     |

## G-CMD：可执行命令定义，不是提示词库

- [`CommandsSection`](../../../packages/ui/src/settings/CommandsSection.tsx) → [`useCommands`](../../../packages/ui/src/hooks/useCommands.ts) → [`commandsStore`](../../../packages/ui/src/store/commandsStore.ts) → [`ICommandsService`](../../../packages/services/src/commands/commands.ts) → [`createCommandsService`](../../../packages/services/src/commands/commandsService.ts)。Save当前**直接调用表单目标公开service**，不是store的create/update快捷路径；delete/toggle经过hook/store。列表与表单服务都随选中scope target解析。
- 真实来源`user/plugin`，`agentSource=zcodeAgent`；每scope`.zcode/commands`有有效命令则整根抑制`.agents/commands`fallback；Workspace先于User，按name first-wins，plugin规范来源单列；不因文件格式类型曾有toml字样恢复其它provider。
- User/Workspace Markdown分别`<home|workspace>/.zcode/commands/<name>.md`；兼容`.agents/commands`内容不可Edit/Delete，但user source仍有Switch，写该HostUserCLI `command[filePath].enable=false`，启用删override。plugin无单独Switch/CRUD。
- [`CommandFileParser`](../../../packages/services/src/commands/commandFileParser.ts)解析`description / argument-hint`及body；更新保留其它frontmatter（例如工具/model），不是把它们自动变成可见控件。既有nested command允许展示，New表单name只1–50字母数字下划线连字符；Edit name/scope禁用，UI无rename。
- serviceCreate先exists再writeFile不是atomic `wx`；update若oldPath改变在冲突检查前删旧file（当前UI不允许rename，但公共兼容方法仍有此异常路径）；delete ENOENT成功且清path override；setEnabled写User CLI config，没有和Plugin/Subagent同一写队列或Skill根guard。明确现行缺口，不宣称事务/安全root全覆盖。
- [`SlashCommandPlugin.applySuggestion`](../../../packages/ui/src/SlashCommandPlugin.tsx) 对可用CLI command插入structured mention、**不立即执行/不发消息**；App command才选中即run。Settings没有执行/试用按钮，CLI广播`slashCommands`按workspace identity读取；实际发送/执行语义由ND13/ND15命令账本承接，不把PromptLibrary文本插入当command执行。

### CAP 条目 heading 索引（Commands）

每个 heading 是一个语义动作；逐项表保留同语义入口。主归属 ND35；全部 `planned`、源码 `source-reviewed`、本领域 UI/E2E/native 本轮未执行；主会话已运行的局部断言 scope 见 [validation](validation.md)。

### CAP-CMD-ROUTE-SCOPE Command section, scope, and readonly sources

- 主归属：ND35。场景：SC-CAP-21。
- 语义：独立 `commands` section、target service、scope、`.agents` 只读但可 toggle、plugin 无单项 CRUD。
- 入口明细：CAP-CMD-01、02、04、14。

### CAP-CMD-CRUD Command create, edit, save, delete, and enable

- 主归属：ND35。场景：SC-CAP-22。
- 语义：Markdown 字段、文件冲突、scope 锁定、路径 override；Save 直调 formServices。
- 入口明细：CAP-CMD-03、05、06、07、08、09、10、15。

### CAP-CMD-IMPORT Import commands from external agents

- 主归属：ND35。场景：SC-CAP-23。
- 语义：来源/选择/target scope/copy-symlink；结果不是执行成功。
- 入口明细：CAP-CMD-11、12、13。

### CAP-CMD-EXECUTION Command reference vs execution boundary

- 主归属：ND35/ND37。场景：SC-CAP-21。
- 语义：App slash command 可执行；Settings 没有 Run；与 prompt library 文本插入不同。
- 入口明细：CAP-CMD-16。

### 命令字段及全部动作

| 对象               | 实际成员                                                                                                                                                                                                                        |
| ------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| CommandInfo/Config | `name,prompt,content,filePath,description?,argumentHint?`；可写表单`name,description,argumentHint,prompt`，Config还有`filePath?`非表单字段                                                                                      |
| UserCommand        | `id,source=user,agentSource=zcodeAgent,location(source,scope,directoryPath,projectPath?),enabled,scope=global\|project,projectPath?`；ID`zcodeAgent:<location.source>:<scope>:<name>`                                           |
| PluginCommand      | `id,source=plugin,enabled,pluginName,pluginMarketplace,pluginEnabled,scope=global,filePath`+CommandInfo；pluginId关联必须market+name，旧无market只有name唯一兼容                                                                |
| 写入参数           | create`config,agentSource?,storageLevel=user\|project?,workspacePath?`；update加`commandId,oldFilePath?`；delete/toggle`commandId,filePath,agentSource?`且toggle`enabled`；**写入DTO没有workspaceIdentity，靠所选Host服务隔离** |

| 条目       | callback / 动作键                         | 参数、结果、例外（G-CMD）                                                                                                              | 场景          |
| ---------- | ----------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- | ------------- |
| CAP-CMD-01 | section`commands`/scope/search-clear      | 独立PluginsSection mode=command，不是plugin第四tab；identity键对齐才渲染，remote-waiting不RPC                                          | SC-CAP-21     |
| CAP-CMD-02 | header Refresh `refresh`                  | `commandsService.list`读当前target及来源；loading/error；stale list不覆另一host                                                        | SC-CAP-21     |
| CAP-CMD-03 | New/emptyNew `handleAddNew`               | 打开草稿parentScope；New可切User/connectedWorkspace                                                                                    | SC-CAP-22     |
| CAP-CMD-04 | row edit `handleEdit`                     | `source=user && location.source=zcode`才可；operating禁用；agents/plugin无编辑表单                                                     | SC-CAP-21、22 |
| CAP-CMD-05 | form scope `handleFormScopeKeyChange`     | New可切、Edit禁用；父锁scope/目标，失效Workspace不写错host（New回User、Edit关闭）                                                      | SC-CAP-22     |
| CAP-CMD-06 | form字段/验证                             | `name`New1–50 `/^[a-zA-Z0-9_-]+$/`，`prompt`必填；description/argumentHint optional；无model/tools控件                                 | SC-CAP-22     |
| CAP-CMD-07 | Save `handleSave`                         | `writeCommandFile / updateCommandFile`于formServices；项目path必有；成功按scope刷新list并关form；文件冲突toast、失败留form             | SC-CAP-22     |
| CAP-CMD-08 | Cancel/breadcrumb `handleCancelForm`      | 清editing/showForm/scope；不删文件、无Session停止                                                                                      | SC-CAP-22     |
| CAP-CMD-09 | form delete `handleDelete`                | zcodeUser gate及confirm；`deleteCommandFile(commandId,filePath,agentSource)`，成功filter store、关form，失败toast                      | SC-CAP-22     |
| CAP-CMD-10 | User（含agents）Switch `handleToggle`     | `setCommandEnabled`写路径override；plugin无Switch；store成功才投影、operating finally与错误                                            | SC-CAP-21、22 |
| CAP-CMD-11 | Import open/close                         | `CommandsImportDialog(category=commands)`、capability.userScopeAvailable（当前service为true）及RPCready；没有GitHub配置同步/backup菜单 | SC-CAP-23     |
| CAP-CMD-12 | Import source/row/bulk/expand/mode/target | source`global/project`、`copy/symlink`、target`global/project`；selectkey实际agent/category/sourceScope/resourcePath                   | SC-CAP-23     |
| CAP-CMD-13 | Import confirm `importSelected`           | selections`commandPaths,targetScope,sourceScope,importMode`+workspace identity；结果imported/skipped/failed，onImported只refresh       | SC-CAP-23     |
| CAP-CMD-14 | 兼容 `getPrimaryUserCommandsDirectory`    | mkdirUser root并returnpath；**当前CommandsSection没有目录按钮callback**，不新造菜单                                                    | SC-CAP-21     |
| CAP-CMD-15 | 兼容store`createCommand/updateCommand`    | 公共store仍可接result合并，但当前表单Save直service；scope变只不回投影不回滚已写file                                                    | SC-CAP-22     |
| CAP-CMD-16 | Slash选择 / Settings无Run                 | 当前CLI广播可用command→structured mention；不调用promptLibrary、不从Settings自动执行；App slash另合同                                  | SC-CAP-21     |

## 同步持久化、fixture及缺口

- Subagent User同步仅顶层可解析`agent.<name>.md` + `manifest.json` + `state.json`（三个精选state键）；Workspace profile没有state通道。meta`subagents-config-sync.json`、backup`subagents-config-sync-backup/<scope>`跟dataRoot v2；config本体仍遵守storage.dir。merge state为disabled集合并及远端同key覆盖，replace镜像清本地独有；backup/restore来源范围明确。
- 已读[`builtinSubagents.test.ts`](../../../packages/services/test/builtinSubagents.test.ts)：isolated home/finally，9名目录、readonly/inherit、停用同名User不遮builtin及仍列自建、architect覆盖/清除不影响frontend。
- 已读[`subagentConfigSyncModel.test.ts`](../../../packages/services/test/subagentConfigSyncModel.test.ts)：agent安全命名、三state键过滤、parser、缺state拒绝、state diff/merge/等价。
- [`subagentConfigSync.test.ts`](../../../packages/services/test/subagentConfigSync.test.ts)已核fake GitHub及`homeDir + setDataBaseDir`/finally隔离；其既有测试含未登录、upload/unchanged/merge/replace、revision/schema非法拒绝、busy、secret不回值、备份/Workspace无state，需主agent集中跑并按实际assert限定。不把这些service测试当表单/原生E2E。
- 当前未确认command设置CRUD/readonly专用正式fixture；[`promptInputTriggers.test.ts`](../../../packages/ui/test/promptInputTriggers.test.ts)是输入触发层，本轮已运行并通过（scope 见 validation），但不替代 command 文件结果；需增正式logic/handler临时文件及nativeE2E。readonly UI guard与公开service路径校验缺口保持待验证，不修改产品。

## 正式场景

### SC-CAP-17 Subagent local scope, full roster, and config roots

- Setup: local User+Workspace、自建enabled/disabled同名builtin、plugin canonical+alias、remote tabs、无User capability、customstorage.dir。
- Action: CAP-SUB-01–04、13、22；切scope/search/refresh、User toggle、兼容get目录。
- Assertions: remote不进scope、不误读远端home；参数化全部9builtin与readonly；settingsUserOnly不读workspace；plugin一文件一条；disabledUser不遮enabledbuiltin；Workspace无开关；customstorage根正确；当前无目录按钮/child执行入口。
- Required evidence: G-SUB source、已审builtinSubagents.test.ts与UI名单/颜色logic；另需本机scope组件/Host/native E2E，未运行。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-18 Self-created subagent CRUD and rename cleanup

- Setup: 每个form字段、16颜色/9tools/未知工具、invalidname/model、existing文件、User/Workspace、disabledrename、失败service。
- Action: CAP-SUB-02、06–13；字段+scope、create/edit/rename/save/cancel/delete确认、toggle。
- Assertions: 真实可写字段/initial保留字段不漏；保留名/必填校验；重复颜色可选；Edit scope禁用而name可改；wx冲突不覆盖；rename迁disabledID删旧file；delete清file/disabledID；readonly不进form；失败留草稿不误报运行停止；service raw旧路径安全不夸大。
- Required evidence: SubagentForm、ISubagentsService、serialize/parse/CRUD；需正式文件故障+identity/组件/native E2E，existing builtin/sync不涵盖全部CRUD。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-19 Builtin/plugin model and effort override

- Setup: 参数化9builtin与每个pluginStableID、available/loading/error/invalidmodels、supported/unsupported reasoning、推荐取消/失败、刷新失败。
- Action: CAP-SUB-05、09、14–16；model选择、两种footerkey、effort、manageModels/retry。
- Assertions: 完整provider/model/options选择；readonlymd不写，清覆盖恢复main继承且不影响他项；plugin升级同ID保override；模型非ready保意图、明确非法阻save；推荐取消无写；写成功refresh失败不回滚磁盘。
- Required evidence: SubagentModelOverrideControl、handleModelOverrideChange、state reader与loadPluginAgentProfiles，builtin fixture已审；另需模型registry/控件/mock/native E2E。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-20 Subagent config sync and scope-scoped backup

- Setup: 隔离User/Workspace/storage/dataRoot、fake credential/GitHub、3state键/legacyfields、revision冲突与knownbackup。
- Action: CAP-SUB-17–21；status/login/upload/secret confirm-cancel/preview/mirror confirm-cancel/backup选还原。
- Assertions: User仅顶层md+精选state，Workspace无state、不改User state；merge/replace不同、preview不写；unknownschema/md/revision拒；secret未确认不外发；备份范围/先备当前/knownpath；meta与UIreload真实。
- Required evidence: 已审阅 subagentConfigSync.test.ts 及 model fixture 的断言；该同步测试本轮未运行，另需 ConfigSyncDialog/host/native E2E。未执行 scope 见 [validation](validation.md)。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-21 Command sources, read-only rows, and reference-not-execution

- Setup: scope两根、User/Workspace同name、agents fallback、plugin enabled/suppressed、两个identity、CLI命令广播。
- Action: CAP-CMD-01、02、04、10、14、16；list/search/refresh、rowedit/toggle、slash选择。
- Assertions: 同scope非空zcode抑agents、workspace先User；agents不可Edit但可toggle，plugin无单项CRUD；target隔离；current Settings无Run/目录按钮；slash非App仅mention不send；与promptLibrary文本区别。
- Required evidence: CommandsSection/useCommands/store、commandsService、SlashCommandPlugin；需discovery/文件/组件与native E2E；输入触发fixture不证明服务执行。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-22 Per-field command CRUD, path override, and failure

- Setup: New/Edit、四字段/nestedexisting、invalid/冲突、User/Workspace、read-onlysources、失效target和失败IO。
- Action: CAP-CMD-03–10、15；scope/edit/save/cancel/delete确认/toggle、兼容update旧路径。
- Assertions: New校验、Editname/scope禁用；frontmatter保其它键；save服务随formtarget；deleteENOENT且清command[path]override；启用删override；失败不跨scope回写；公共兼容rename先删风险不误写atomic保证。
- Required evidence: CommandForm、CommandFileParser、commandsStore与公开ICommandsService；缺专用formal CRUDfixture，需临时目录故障/组件/Host/nativeE2E。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-23 External command import selection and target scope

- Setup: 各agent global/project资源、copy/symlink、existing与无capability、remote-ready/waiting目标，fakeSettingsSyncService。
- Action: CAP-CMD-11–13；展开/勾source/item/全选清空、mode/target、确认/关闭。
- Assertions: category=commands与commandPaths真实；selectedscope/identity和所选Host一致；readonlysource导入不等于原地编辑；结果imported/skipped/failed与refresh匹配；不启动用户工具、不新增GitHub/restore入口。
- Required evidence: ExternalAgentImportDialog、ISettingsSyncService与其import实现；需正式导入文件fixture/组件/native E2E，未运行。
- Status: planned（source-reviewed；未执行）。
