# ND00 能力账本：Skills

返回[能力总账](capabilities.md)。本册 `G-SKILL` 及 `G-CAP`；任务 ND35/ND34，创建与引用 ND13，同步 ND33；场景全为 `planned`。本轮未执行 Skills 领域 UI/E2E/native；主会话已运行的局部 logic/服务断言见 [validation](validation.md)。

## G-SKILL：发现、只读定义与状态写入

- 当前Settings不是`useSkills`管理：[`SkillsSection.loadSkills / setEnabled / handleDeleteSkill`](../../../packages/ui/src/settings/SkillsSection.tsx) → 所选target的[`ISkillsService`](../../../packages/services/src/skills/skills.ts) → [`createSkillsService`](../../../packages/services/src/skills/skillsService.ts)直接文件发现/写入。Settings列表是组件局部投影（requestId + loadedTargetKey），变更时另刷新[`useSkillStore`](../../../packages/ui/src/store/skillStore.ts)的共享入口；不能把shared store当权威。
- Composer [`useSkills`](../../../packages/ui/src/hooks/useSkills.ts)另走`zcodeAgentService.getSkillReferenceCatalog`：draft以workspace现扫，resident Session以session owner（面板打开`refresh:true`重新发现），runtime restart/attachment/requestScope隔离旧结果；不是Settings本地列表的永久副本。
- 目录：Workspace从当前向上至worktree根，每层**同时扫**`.zcode/skills`与`.agents/skills`；User也同时扫两根，User `.zcode`覆盖相同目录名/规范化name的`.agents`项。注释中的“整根fallback”不代表当前实现；路径realpath去重、bounded walk、根/分组SKILL文件识别。
- Plugin Skills从enabled的inline/official/cache manifests及installed records解析root；跳suppressed official；Settings按pluginId与当前scope启用plugin投影，旧无pluginId只在name唯一时fallback，不跨market同名合并。Plugin资源不能在Skills UI单独编辑/启停/删除，必须plugin生命周期。
- ID实际`glm:<scope>:<name>:<sha256(canonical-path)前12位>`；`path`是canonical `SKILL.md`，`sourcePath`保留扫描入口。没有独立Skill表单/manifest CRUD；New委托Root预填`skill-creator`mention，不执行技能脚本。
- 开关服务写User CLI `config.json:skills[normalize(SKILL.md)].enable=false`，启用删override；按完整路径不是name/provider新分桶，Workspace定义开关也写该Host User config；setEnabled内部writeQueue串行。不存在ID拒绝，界面catch示error而不optimistic伪成功。
- 删除service先再discover定位，拒plugin；以`sourcePath`目录项、realpath父目录及允许User/ancestor `.zcode|.agents/skills`根做越界校验；symlink叶子只删链接，普通目录整删。**不清CLI残留路径override**，不能写成全面配置cleanup；无独立恢复已删文件UI。
- metadata`_meta.json`损坏仅丢附加信息、不阻断SKILL本体；description>1024拒该技能；warning/partial-success diagnostics与全部加载失败不同。读CLI config catch空对象，写开关为普通writeFile，不宣称和Plugin文件事务完全一致。

```text
scope target → SkillsSection local request/version → ISkillsService.list → 目录/配置/manifest
                                           └→ 只读列表/详情+diagnostics
switch/delete → ISkillsService → CLI path override 或受控目录删除
                              → 失效未发送draft → reload Settings / shared catalog
New → Root createTask(initialPromptMention=skill-creator) → 草稿（不执行）
```

## 全部字段/诊断/注册键

| 对象            | 实际字段 / gate                                                                                                                                                                                                                                                                                                                                                             |
| --------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| SkillSummary    | `id,name,description,body,path,sourcePath?,scope=workspace\|user\|plugin,enabled,pluginName?,pluginId?,metadata?`；详情显示`description,scope,status,metadata.version/slug/publishedAt/ownerId,path`，**不展示可编辑body控件**                                                                                                                                              |
| 文件            | `SKILL.md` frontmatter`name,description`+body；附加`_meta.json`为`slug,version,ownerId,publishedAt`；其他frontmatter可兼容不据此注册UI字段                                                                                                                                                                                                                                  |
| Capability      | `userScopeAvailable,userScopeReason=desktop_only?`；由service `isDesktopRuntime`或`ZCODE_PROCESS_LABEL`决定，UI Import按该字段禁用；不据网页/桌面图标猜测                                                                                                                                                                                                                   |
| Diagnostics枚举 | `skill_root_not_found,skill_scan_failed,skill_read_failed,skill_missing_frontmatter,skill_invalid_frontmatter,skill_missing_name,skill_invalid_name,skill_missing_description,skill_description_too_long,skill_unknown_frontmatter,skill_duplicate_name,skill_too_large,skill_not_found`；字段`code,severity,message,path?,skillName?`；显示error/warning计数非失效技能数量 |
| Scanner gate    | max depth8；排`node_modules/dist/build/out/target/vendor/coverage/.cache/.next/.turbo/.venv/__pycache__`及dot目录（`.system`例外）；canonical路径去重，不执行文件                                                                                                                                                                                                           |
| 同步UI字段      | `configSyncPhase=idle/uploading/previewing/applying,downloadPlan,secretWarnings,restoreBackups`；remote `step=loading/selection/preflighting/syncing/complete,showExistingRemoteSkills,selectedIds`；均客户端意图/投影                                                                                                                                                      |

## CAP 条目 heading 索引

每个 heading 是一个语义动作；逐项表保留同语义入口。主归属 ND35（来源 ND34、同步 ND33）；全部 `planned`、源码 `source-reviewed`、本领域 UI/E2E/native 本轮未执行；主会话已运行的局部断言 scope 见 [validation](validation.md)。

### CAP-SKILL-ROUTE-DISCOVER Skill section routing, discovery, detail, and diagnostics

- 主归属：ND35。场景：SC-CAP-13。
- 语义：独立 `skill` section/plugin `skills` tab、scope 与 target service、目录合并、只读详情、诊断。
- 入口明细：CAP-SKILL-01、02、03、04、05、24。

### CAP-SKILL-ENABLE-DELETE Enable switch, delete guard, and source ownership

- 主归属：ND35。场景：SC-CAP-14。
- 语义：只对非 plugin 技能启停/删除；删除只允许受控根；plugin 技能由卸载插件管理。
- 入口明细：CAP-SKILL-06、07。

### CAP-SKILL-CREATE Create via skill-creator prefill

- 主归属：ND35。场景：SC-CAP-14。
- 语义：不直接写技能目录；委托新任务草稿并预填 canonical mention。
- 入口明细：CAP-SKILL-08。

### CAP-SKILL-IMPORT Import skills from external agents

- 主归属：ND35。场景：SC-CAP-15。
- 语义：来源/target scope、copy/symlink 模式、结果与刷新；部分 copy 失败的回滚未证实。
- 入口明细：CAP-SKILL-09、10、11。

### CAP-SKILL-GITHUB-SYNC Skill file gist sync and backup

- 主归属：ND35/ND33。场景：SC-CAP-16。
- 语义：本机 local-only、secret warning、preview/merge/replace、备份还原。
- 入口明细：CAP-SKILL-12、13、14、15、16、17。

### CAP-SKILL-REMOTE-SYNC Remote skill add-only sync

- 主归属：ND35/ND33。场景：SC-CAP-15。
- 语义：只新增 User 技能、不覆盖 existing、无逐项 stop/abort。
- 入口明细：CAP-SKILL-18、19、20、21。

### CAP-SKILL-COMPAT-PORTS Legacy copy/remove common ports

- 主归属：ND35。场景：SC-CAP-14。
- 语义：`copyToCommon`/`removeFromCommon` 仍存在但 Settings 无 callback；不恢复已移除菜单。
- 入口明细：CAP-SKILL-22、23。

### CAP-SKILL-PROMPT-CONTEXT Mention-gated skill prompt context

- 主归属：ND35/ND37。场景：SC-CAP-13、SC-CAP-14。
- 语义：只有 prompt 显式提及且启用的技能进入上下文并记 audit；不把 UI 列表当注入事实。
- 入口明细：CAP-SKILL-24。

## 逐项动作

| 条目         | callback / 实际 action 键                                             | 参数、结果、例外及cleanup（继承G-SKILL）                                                                                                                                      | 场景          |
| ------------ | --------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------- |
| CAP-SKILL-01 | 独立`skill`或plugin `skills`、scope/search/clear                      | 指定target services及`scopeFilter`；user/workspace只列本scope direct+enabled plugin；无target/断连loading，不带旧列表                                                         | SC-CAP-13     |
| CAP-SKILL-02 | header Refresh `refresh / refreshSharedSkillStoreForCurrentWorkspace` | `skillsService.list(workspacePath,workspaceIdentity,provider=glm)`，不下载/执行；新请求覆盖旧，当前数据后台保留                                                               | SC-CAP-13     |
| CAP-SKILL-03 | row click/Enter/Space、Dialog open/close/breadcrumb                   | `selectedSkill.id`；详情只读metadata/path，查当前skills更新，移除项可能保旧selected作为fallback；独立skill是Dialog，plugin容器可报breadcrumb                                  | SC-CAP-13     |
| CAP-SKILL-04 | detail path `openSkillFilePath`                                       | `platform.openInFileManager(path)`，失败toast；当前未做remote平台能力额外gate，不伪装用本机读取远端文件内容                                                                   | SC-CAP-13     |
| CAP-SKILL-05 | diagnostics expand/collapse `setDiagnosticsOpen`                      | 展示severity/code/name/message/path；不触发修复或授权；无diagnostic隐藏                                                                                                       | SC-CAP-13     |
| CAP-SKILL-06 | direct row Switch `setEnabled`                                        | `skillId,enabled,scope,workspacePath,workspaceIdentity`；plugin无Switch；成功写path override、draft失效、刷新两目录；失败error                                                | SC-CAP-14     |
| CAP-SKILL-07 | direct row delete `handleDeleteSkill`                                 | `skillId`；confirm/cancel；pluginUI及handler双拒；成功清对应selected并reload；sourcePath/父根guard，保symlink目标                                                             | SC-CAP-14     |
| CAP-SKILL-08 | header/empty New `handleCreateSkill`                                  | `onCreateTask(provider=glm,initialPrompt,initialPromptMention)`；只需path/callback，找不到creator时仍构造fallback mention；**不等同PluginCreator严格存在/read-only异步guard** | SC-CAP-14     |
| CAP-SKILL-09 | Skills Import open/close                                              | `category=skills`；`capability.userScopeAvailable`及busy禁用；ready目标的`ISettingsSyncService.detect`，关闭只清UI                                                            | SC-CAP-15     |
| CAP-SKILL-10 | Import scope/source/row/bulk/expand                                   | 实际选择键`agent,category,sourceScope,resourcePath`；source`global/project`；copy/symlink可选、target`global/project`；不把symlink import当拷贝资产                           | SC-CAP-15     |
| CAP-SKILL-11 | Import confirm `importSelected`                                       | `workspacePath,workspaceIdentity,selections.skillPaths,targetScope,sourceScope,importMode`；result imported/skipped/failed；成功draft失效+reload                              | SC-CAP-15     |
| CAP-SKILL-12 | GitHub status / goLogin                                               | 本机无remoteSessionId/target、User或真实workspace；selected host的skillSyncService（gate后local）；`getConfigSyncStatus`只读，goLogin跳modelSmartConfig                       | SC-CAP-16     |
| CAP-SKILL-13 | GitHub Upload `handleUploadSkillConfig`                               | `workspacePath?,confirmSecretUpload?`；unchanged/secret_warning/busy/error真实提示；不改运行态                                                                                | SC-CAP-16     |
| CAP-SKILL-14 | Secret warning confirm/cancel                                         | 显式允许后重调upload，取消不上传；显示位置/规则不显示命中值                                                                                                                   | SC-CAP-16     |
| CAP-SKILL-15 | Download preview `handlePreviewSkillConfig`                           | 无写入计划`remoteRevision,entries,remoteSkipped,localChanged...`；失败保文件                                                                                                  | SC-CAP-16     |
| CAP-SKILL-16 | Download mirror/confirm/cancel `handleApplySkillConfig`               | `strategy=merge\|replace,expectedRemoteRevision,confirmReplace`；文件级merge/replace，替换先backup；cancel丢plan                                                              | SC-CAP-16     |
| CAP-SKILL-17 | Backup open/radio/restore/cancel                                      | `backupDir,workspacePath?`；无备份disabled；先备当前writeRoot、整份还原已知backup，reload/draft失效                                                                           | SC-CAP-16     |
| CAP-SKILL-18 | remote Upload open                                                    | ready remote+desktop-continuous+base local SkillSync服务；remote service跟selectedtarget，显示targetLabel不收藏真实地址                                                       | SC-CAP-15     |
| CAP-SKILL-19 | remote filter / card / checkbox / selectAll / clearAll                | 默认选missing；directory/name存在不可选、过滤不改变目标；card点击规则和独立checkbox避免双触发                                                                                 | SC-CAP-15     |
| CAP-SKILL-20 | remote start `syncSelected`                                           | single-flight、remoteUser写preflight；export`skillIds`、import`archive,overwrite:false`；只新增User技能不覆盖existing                                                         | SC-CAP-15     |
| CAP-SKILL-21 | remote close/load cleanup                                             | preflight/syncing禁止关闭；load cancelled guard；**sync无逐项stop/AbortController，不宣称Plugin取消等价**；service temp finally清                                             | SC-CAP-15     |
| CAP-SKILL-22 | 兼容公开 `copyToCommon`                                               | 当前SkillsSection没有callback；旧服务仍可把原scope资源复制到`.zcode/skills`，冲突拒绝，返回newPath；不恢复已移除菜单                                                          | SC-CAP-14     |
| CAP-SKILL-23 | 兼容公开 `removeFromCommon`                                           | 当前无UI；要求路径位于common，否则拒；与deleteSkill安全guard实现不同，不能共享“仅删链接”保证                                                                                  | SC-CAP-14     |
| CAP-SKILL-24 | `buildPromptContext` / Composer catalog区别                           | 服务仅显式提及且启用时构建block并记audit；当前Settings无“执行/插入该技能”按钮，New只creator；session catalog另由runtime authority                                             | SC-CAP-13、14 |

## 同步与清理证据

- [`ISkillSyncService`](../../../packages/services/src/skill-sync/skillSync.ts) / [`createSkillSyncService`](../../../packages/services/src/skill-sync/skillSyncService.ts)：本地候选读取User `.zcode/.agents/skills`，按canonical路径/name去重；remote按目录或规范化name判existing；归档默认50MiB，`selected-content/archive/extracted-content`各阶段超限错误使用稳定code与phase；overwrite拒绝。
- [`importArchive`](../../../packages/services/src/skill-sync/skillSyncService.ts) 解到remoteUser `.sync-tmp-*`，先校验SKILL再逐项copy，目录/name冲突skip，finally清临时。**copy失败可能留部分目标目录**，未见Plugin import一样回滚新target；保留风险、不臆造原子恢复。
- GitHub [`createSkillConfigSync / resolveSkillSyncRoots`](../../../packages/services/src/skill-sync/skillConfigSync.ts)：User或当前Workspace两种roots，写`.zcode/skills`；meta`skill-config-sync.json`，backup`skill-config-sync-backup/<scope>/skills`跟dataRoot v2。文件是`skill.<escaped-relative-path>`，内容含文本/二进制保真；不只同步SKILL.md，也不默认整个home。
- `ISkillsService`开关writeQueue与SkillSync导入/配置sync writeQueue不是同一个owner队列；删除定义未同步删path override。New/Edit/同步在UI侧不保证所有并发语义，需文件结果取证。
- 已读 [`skillConfigSync.test.ts`](../../../packages/services/test/skillConfigSync.test.ts)：fake GitHub、HOME/data root隔离且finally；未登录零请求、文本/脚本/二进制四文件往返与unchanged、新机器下载、merge保独有/replace删、转义与路径穿越拒绝。**未覆盖Settings CRUD、symlink delete、remote停止或原生窗口**。

## 正式场景

### SC-CAP-13 Discovery, every source, and read-only detail

- Setup: 嵌套workspace/worktree两层两根、User同名覆盖、enabled/disabled/suppressed/plugin同名不同market、坏meta和过长description、受控directory，两个identity。
- Action: CAP-SKILL-01–05、24；load/refresh/search、每来源mouse/Enter/Space详情、path平台fake、diagnostics开合、composer/session目录重读。
- Assertions: 实际同时扫两根/realpath去重、User同名zcode覆盖；scope与pluginId正关联；body没有可写UI；warning不是全失败；目录depth/exclusion；ready/stale/currenttarget隔离；Settings catalog不取代residentSession authority。
- Required evidence: SkillsSection、skillsService.discoverSkills、useSkills、skill-scan-policy；需discovery logic/临时目录、组件/host与native E2E；现有syncfixture只覆盖同步文件非完整发现。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-14 Enable, delete, create delegation, and compat ports

- Setup: User/Workspace/direct/plugin，canonical path与symlink叶子/祖先逃逸；CLI path override、丢失ID；creator存在/缺失、失败fake服务。
- Action: CAP-SKILL-06–08、22–24；开关/delete取消确认、New预填，兼容copy/remove端口。
- Assertions: 开关准确写`skills[path].enable`；启用删override；pluginUI无CRUD且delete handler拒；delete只删受控目录项、symlink目标不删，但残留config override不假称清；New仅creator草稿不send且缺creatorfallback符合现行；copy冲突拒/无UI，remove安全能力不扩展。
- Required evidence: setEnabled/deleteSkill/copyToCommon/removeFromCommon、handleCreateSkill；需逻辑/文件结果与故障/symlinkfixture、组件与native E2E；本轮不执行技能工具。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-15 External skill import and remote add-only sync

- Setup: 各agent global/project来源、copy/symlink、remote同目录/同name/readonly、合成archive超限/逃逸、部分copy失败与迟到结果。
- Action: CAP-SKILL-09–11、18–21；选source/item/bulk/mode/target并import，remotefilter/选择/start/close。
- Assertions: source/target/identity不串；User capability gate；existing不覆盖；各阶段大小错误明确；unsafe archive拒绝、temp finally清；remote sync没有per-item stop且copy失败target回滚未证实，不能误报全原子；reload与deferred draft失效不停止运行Session。
- Required evidence: ExternalAgentImportDialog、ISkillsService/ISkillSyncService、RemoteSkillSyncDialog、importArchive；需adapter临时文件、mock RPC、native E2E；缺专用完整remote取消fixture。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-16 Skill file sync, mirror confirmation, and backup

- Setup: 隔离User/Workspace/data根、fake Github/credential、多文件及binary、secret warning、远端revision改变与已知/伪造backup。
- Action: CAP-SKILL-12–17；status/goLogin、upload/secret确认取消、preview/merge/replace/cancel、backup选择还原。
- Assertions: 仅本机scope可sync，未授权不外发；文本/binary字节一致；merge/replace文件级差异、revision拒绝、本地独有镜像须确认；missingSKILL组拒；backup只writeRoot、finally清；同步后catalog重读不自动执行。
- Required evidence: 已审skillConfigSync.test.ts fake/finally和字节断言、ConfigSyncDialogs；另需backup/secret/conflict组件/host及native E2E。本轮未运行。
- Status: planned（source-reviewed；未执行）。
