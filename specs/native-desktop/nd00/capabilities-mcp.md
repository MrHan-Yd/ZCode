# ND00 能力账本：MCP

返回[能力总账](capabilities.md)。`G-CAP` 与 `G-MCP` 为共享合同；ND35（插件来源 ND34，配置同步 ND33）；所有场景 `planned`。本轮未执行 MCP 领域 UI/E2E/native；主会话已运行的局部 logic/服务断言（不含 MCP 网络同步）见 [validation](validation.md)。

## G-MCP：配置、探测与 Session 是三个事实源

- [`McpSettingsSection`](../../../packages/ui/src/settings/McpSettingsSection.tsx) 的 `handleCreate / handleEdit / handleSave / handleToggle / handleDelete / handleManualRefresh / requestMcpServerStatusList` → [`useMcpStore`](../../../packages/ui/src/store/mcpStore.ts)。store当前目标键为identity fallback路径；配置未load或store不对齐时不下发空`mcpServers`。
- 本地目录IO经 [`mcpStoreDesktop.persistCliMcpToUserDirectory / fetchNativeMcpServers`](../../../packages/ui/src/store/mcpStoreDesktop.ts) → `IPlatformService.loadMcpFromUserDirectory / saveMcpToUserDirectory` → [`main mcpUserDirectory.loadCliMcpFromUserDirectory / saveCliMcpToUserDirectory`](../../../packages/desktop/src/main/mcpUserDirectory/index.ts)。远端经所选Host的 [`IMcpSyncService`](../../../packages/services/src/mcp-sync/mcpSync.ts) → [`createMcpSyncService`](../../../packages/services/src/mcp-sync/mcpSyncService.ts)。不能虚构“所有local写都已经走McpSyncService”。
- 配置路径：User `<home>/.zcode/cli/config.json:mcp.servers`；Workspace `<workspace>/.zcode/config.json:mcp.servers`；同scope的`.zcode`有server才优先，否则回退`<home|workspace>/.agents/mcp.json:mcpServers`，不是两个来源逐条合并。Workspace相同name优先User，服务端name是case-sensitive引用身份。
- 持久动作 `upsert / delete / set-enabled`；后者按`location(source,scope,directoryPath,projectPath)`写原来源，支持`.agents`开关，清旧`mcp[directoryPath][name]`override。权威字段是`enabled=false`；默认启用不落冗余字段；历史`enable`冲突停用优先并就地迁移。旧localStorage开关不再覆盖CLI；只保留deleted preload迁移。
- **现行异常缺口**：store的`persistScopedChange`与`toggleServer`catch仅warn、继续本地更新；platform方法缺失可返回false而不阻止投影。不能宣称保存/开关失败一定回滚或弹窗一定保留。表单`formToConfig`也会静默丢无效env/headers JSON与无效timeout；这是已审源码分支，不修复本任务。
- 探测公开端口`IMcpSyncService.listWorkspaceMcpServerStatuses` → agent专用MCP status client → wire `mcp/list` → [`listMcpServers`](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol/mcp.ts)。默认`connect`执行`connectConfiguredServers(...,{revalidate:true,workingDirectory})`及replace收敛，实际启动/握手/listTools在CLI；`status`只读运行状态，不能把OAuth pending子集当replace全集。
- UI `statusSnapshots`与connect/status分开epoch。批量refresh合并或按missing连接项报`status_unavailable`；status-only只merge子集不清其他项。旧CLI拒`mode=status`后停止OAuth轮询，提示不支持；不回退connect制造断开。pending每秒刷新最多5分钟，follow-up最多10次，focus/visibility也只status；effect cleanup移除timer/listener并拒stale workspace。
- 保存/开关/删除/import/sync落盘后失效**未发送deferred draft runtime**；不会擅自重建正在运行Session或声称配置立即进入既有Session；UI note明确下一新runtime生效。关闭设置不等于断开所有运行MCP。

```text
表单/开关 → store → local platform 或所选远端 M​​cpSyncService → 配置文件
                                                     └→ 失效未发送draft
配置ready + target/store同key → 独立status client → mcp/list connect → revalidate/replace
OAuth pending/follow-up/focus → mcp/list status → 只读快照 → 合并子集
新Session → 显式resolved mcpServers + enabled plugin MCP → runtime工具事实
```

## 全部字段及 source/read-only gate

| 注册对象         | 实际成员 / 当前规则                                                                                                                                                                                                                                                                                                                                                              |
| ---------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `MCP_SECTIONS`   | 仅`zcodeagentmcp`；旧`mcp`兼容source转该来源，不能恢复旧provider分区                                                                                                                                                                                                                                                                                                             |
| 行字段           | `id,name,config,enabled,changed,status,lastConnected,error,failureKind,serverRequestId,toolCount,authorization,source,projectPath,scope,location,file`；status完整值`unknown/connecting/connected/disconnected/error`；setting row传`hideMetadata`，scope/toolCount不都可见                                                                                                      |
| 表单 `FormState` | `name,scope,storageLevel,type,command,args,env,url,headers,timeoutMs,oauth?,protocolVersion`；额外UI `editorMode=form\|json,jsonDraft,jsonError,showEnv,scopeKey`                                                                                                                                                                                                                |
| 可见类型键       | `stdio/http/sse`；`streamableHttp`选项**注释隐藏**，但JSON/read兼容接受并归HTTP协议DTO，不能抹掉此长尾                                                                                                                                                                                                                                                                           |
| 名称与scope      | New可选User/connected Workspace；Edit name输入与scope禁用。JSON仍可读wrapper名称，但`handleSave(prev)`按旧`prev.name`写，无真正rename动作                                                                                                                                                                                                                                        |
| stdio            | `command`、`args`输入按空白split（**不支持shell引号语义声明**）、`env`可展开JSON；http/sse为`url,headers`；OAuth没有可见表单控件，但JSON/read隐藏保留`oauth`                                                                                                                                                                                                                     |
| 超时/协议        | timeout只正有限数floor后保留，否则省略；protocol实际`auto/legacy/2026-07-28`，auto哨兵转空串避免冗余，非法归auto；SSE控件隐藏protocol（原配置兼容读）                                                                                                                                                                                                                            |
| JSON             | 支持单server裸config、`{name:{...}}`、`{mcpServers:{name:{...}}}`；必须一次一个server；切回form解析失败回JSON并示错；不是无损通用config editor                                                                                                                                                                                                                                   |
| 真实配置长尾     | [`McpServerConfig`](../../../packages/shared/src/mcp.ts) 含`type,url,command,args,env,headers,http_headers,oauth,apiKey,projectId,issueType,personalAccessToken,fileId,nodeId,organizationName,projectName,dsn,apiEndpoint,[key:string]`；DTO另支持`isolation=session\|workspace,timeoutMs,protocolVersion`。表单只保留上述FormState字段，不能声称任意未知config字段编辑保存无损 |
| OAuth config     | `type=client_credentials`的`clientId,clientSecret,clientName?,scope?`；`authorization_code`的`clientId?,clientSecret?,clientName?,redirectPath?,scope?`。authorization状态`type=oauth_authorization_code,authorizationUrl,startedAt`；凭据不入账本/日志/fixture实值                                                                                                              |
| readonly row     | `canEdit=!location                                                                                                                                                                                                                                                                                                                                                               |     | location.source==="zcode"`；`.agents`行不能点击编辑，但**开关仍可写原location**，不是全行只读。没有单独MCP详情/工具CRUD菜单；plugin/host MCP行只读，只有authorization按钮，管理需回plugin |
| Plugin MCP显示   | 当前目标+scope匹配且plugin enabled；remote sync context隐藏plugin组；不是无条件展示停用plugin声明。`hostProvided`/runtimeServerName及declared与active不同，不伪造已连接                                                                                                                                                                                                          |

## CAP 条目 heading 索引

每个 heading 是一个语义动作；下方逐项表保留同语义的多个 UI 入口。主归属 ND35（来源 ND34、同步 ND33）；全部 `planned`、源码 `source-reviewed`、本领域 UI/E2E/native 本轮未执行；主会话已运行的局部断言 scope 见 [validation](validation.md)。

### CAP-MCP-ROUTE-SCOPE MCP section routing, scope, and read-only rows

- 主归属：ND35。场景：SC-CAP-09、SC-CAP-10。
- 语义：独立 `mcp` section 与 plugin `mcps` tab、User/Workspace scope、`.agents` 只读行、plugin/host MCP 只读投影。
- 入口明细：CAP-MCP-01、03、04。

### CAP-MCP-FORM-CRUD MCP create, edit, save, cancel, and delete

- 主归属：ND35。场景：SC-CAP-10。
- 语义：表单/JSON 草稿、字段、必填、scope 锁定、保存/取消/删除；不包含运行态探测。
- 入口明细：CAP-MCP-02、05、06、07、08、09。

### CAP-MCP-STATUS-AND-OAUTH Status probing, manual/auto refresh, and OAuth polling

- 主归属：ND35。场景：SC-CAP-09。
- 语义：`mcp/list` connect/status 分离、epoch、pending/follow-up/focus 轮询、旧 CLI status 不支持时停止轮询。
- 入口明细：CAP-MCP-10、11、12、13、14。

### CAP-MCP-TOGGLE-AND-APPLY Enable switch and next-runtime application

- 主归属：ND35。场景：SC-CAP-09、SC-CAP-10。
- 语义：开关先落盘再本地投影、disabled 与 unknown 区别、draft 失效、运行中 Session 不重建。
- 入口明细：CAP-MCP-10、11、12。

### CAP-MCP-IMPORT-EXTERNAL Import MCP servers from external agents

- 主归属：ND35。场景：SC-CAP-11。
- 语义：来源 scope、选择、目标 scope、导入结果；导入不是运行成功。
- 入口明细：CAP-MCP-15、16、17。

### CAP-MCP-GITHUB-SYNC GitHub gist sync and backup restore

- 主归属：ND35/ND33。场景：SC-CAP-12。
- 语义：本机 local-only、secret warning、preview/merge/replace、备份还原。
- 入口明细：CAP-MCP-18、19、20、21、22、23。

### CAP-MCP-REMOTE-SYNC Remote MCP add-only sync

- 主归属：ND35/ND33。场景：SC-CAP-11。
- 语义：remote target 写 preflight、只新增不覆盖、无逐项 stop/abort（与 Plugin 不同）。
- 入口明细：CAP-MCP-24、25、26、27。

### CAP-MCP-STATUS-ISOLATION Status lease isolated from session

- 主归属：ND35。场景：SC-CAP-09。
- 语义：协议 agent 内的 `protocol-settings` 连接池 lease + `mode:"status"` 只读路径，不是独立 OS 进程；慢探测不阻塞插件卸载/chat。
- 入口明细：CAP-MCP-11、12、14 与 G-MCP 第 3 条。

## 动作账本

每行一个条目，公共持久化/异常/cleanup见G-MCP。

| 条目       | 实际动作键 / callback                                    | 参数、结果及特有gate                                                                                                                                                                | 场景          |
| ---------- | -------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------- |
| CAP-MCP-01 | 独立`mcp`或plugin `mcps` / scope / search-clear          | G-CAP目标与`scopeFilter=user\|workspace`；User含common兼容，search过滤本地+plugin可见投影；无target空态                                                                             | SC-CAP-09     |
| CAP-MCP-02 | New / 空态New `handleCreate`                             | form scope固定初始parentScopeKey，可再选connected scope；客户端草稿不落盘                                                                                                           | SC-CAP-10     |
| CAP-MCP-03 | row click/keyboard `handleEdit`                          | 仅zcode/无location；owner workspace锁定；不存在定义编辑不补造                                                                                                                       | SC-CAP-09、10 |
| CAP-MCP-04 | form New `onScopeKeyChange`                              | `user`/workspace key更新storageLevel及父锁定target；编辑禁用；目标丢失清editor，不错写另一host                                                                                      | SC-CAP-10     |
| CAP-MCP-05 | `editorMode form/json`切换                               | `formToJsonDraft / jsonDraftToForm`；无效JSON留原模式及error；不写配置                                                                                                              | SC-CAP-10     |
| CAP-MCP-06 | 每字段 `update` / `jsonDraft.onChange`                   | 字段全集见上表；env/header展开`setShowEnv`；输入是草稿，无UI OAuth CRUD                                                                                                             | SC-CAP-10     |
| CAP-MCP-07 | Save `handleSaveClick → handleSave`                      | name及对应command/url必填；`upsert(name,config,projectPath)`，Edit用prev.name；保禁用时legacy`enable:false`由读迁移折叠；G-MCP错误缺口需保留                                        | SC-CAP-10     |
| CAP-MCP-08 | Cancel / breadcrumb `closeFormView`                      | 清showForm/editing/editorMode/formScopeKey；不删除持久定义，不停止MCP                                                                                                               | SC-CAP-10     |
| CAP-MCP-09 | form delete `handleDelete`                               | confirm/cancel；确认`delete(source,name,projectPath)`，reload与draft失效；非zcode不能到达该form                                                                                     | SC-CAP-10     |
| CAP-MCP-10 | row Switch `handleToggle → toggleServer`                 | `id,enabled,projectPath,location`；落盘开关后启用显示connecting直到真实status，禁用unknown；服务失败当前不保证UI回滚                                                                | SC-CAP-09、10 |
| CAP-MCP-11 | header `handleManualRefresh`                             | 先load配置再`mcp/list(mode=connect,revalidate)`；即使只有host/plugin没有user也真实请求；busy反馈/手动失败toast                                                                      | SC-CAP-09     |
| CAP-MCP-12 | effect auto status                                       | 配置+active+store+ready同key、list/config变化才请求；connect/status epoch防旧结果；加载失败不以空configreplace                                                                      | SC-CAP-09     |
| CAP-MCP-13 | local/plugin OAuth button                                | `authorizationUrl`存在才渲染，`handleOpenAuthorization / handleOpenPluginAuthorization → platform.openExternal`；不直接取回secret                                                   | SC-CAP-09     |
| CAP-MCP-14 | OAuth pending/follow-up/focus刷新                        | `mode=status,mcpServers=pending子集`；旧CLI不支持停止自动status，不触发connectfallback；timer/listenercleanup                                                                       | SC-CAP-09     |
| CAP-MCP-15 | header/empty Import open/close                           | `McpServersImportDialog(category="mcpServers")`；仅store匹配target才open；读取所选host `ISettingsSyncService.detect`                                                                | SC-CAP-11     |
| CAP-MCP-16 | Import scope/source/row/selectAll/clearAll/expand/target | source scope实际`global/project`；JSON选择key含`agent,category,sourceScope,resourcePath`；target`global/project`；MCP不提供copy/symlink模式切换                                     | SC-CAP-11     |
| CAP-MCP-17 | Import confirm `startImport → importSelected`            | `workspacePath,workspaceIdentity,selections(mcpServerPaths,targetScope,sourceScope)`；result imported/skipped/failed；reload+draft失效，无工具执行                                  | SC-CAP-11     |
| CAP-MCP-18 | GitHub status/goLogin                                    | local-only canSyncConfig、User或真实Workspace路径；base `getConfigSyncStatus({workspacePath?})`只读，goLogin跳`modelSmartConfig`                                                    | SC-CAP-12     |
| CAP-MCP-19 | GitHub Upload `handleUploadConfig`                       | base `syncConfigToGist({workspacePath?,confirmSecretUpload?})`；未登录/secret_warning/busy等真实结果；无变化不联网                                                                  | SC-CAP-12     |
| CAP-MCP-20 | Secret warning confirm/cancel                            | confirm显式`confirmSecretUpload:true`，cancel丢warning不上传；只列位置/规则不列命中secret                                                                                           | SC-CAP-12     |
| CAP-MCP-21 | GitHub Download preview `handlePreviewConfig`            | `previewConfigFromGist({workspacePath?})`只读计划，不写；失败留本机                                                                                                                 | SC-CAP-12     |
| CAP-MCP-22 | Download mirror checkbox/confirm/cancel                  | `strategy=merge\|replace,expectedRemoteRevision,confirmReplace`；merge远端同名覆、本地独有保留；replace显式确认删除本地独有；cancel只丢plan                                         | SC-CAP-12     |
| CAP-MCP-23 | Backup restore open/select/confirm/cancel                | `listConfigSyncBackups`、radio `backupDir`、`restoreConfigSyncBackup`；无backup禁用；已知backup范围，先备当前，再整份还原，不改同步meta                                             | SC-CAP-12     |
| CAP-MCP-24 | Remote Upload open                                       | remote target+desktop-continuous+local source service；remote plugin组不显示；remote CRUD目标不回本机                                                                               | SC-CAP-11     |
| CAP-MCP-25 | Remote existing filter/row/selectAll/clearAll            | `showExistingRemoteMcp,selectedIds`；默认选missing，同名case-normalized已存在不可覆盖                                                                                               | SC-CAP-11     |
| CAP-MCP-26 | Remote start `syncSelected`                              | single-flight、write preflight、export选serverIds、import`servers,localHomeDir,localWorkspacePath?,remoteWorkspacePath,overwrite:false`；User配置，不是迁移remote workspace所有配置 | SC-CAP-11     |
| CAP-MCP-27 | Remote dialog close / load cleanup                       | preflighting/syncing禁止用户关闭；load有cancelled guard，**sync阶段无AbortController/逐项stop或全量迟到guard**；不得借Plugin同步的取消合同声称MCP也支持                             | SC-CAP-11     |

## 同步来源、文件与已有证据

- GitHub与remote复制不是同一动作：[`createMcpConfigSync`](../../../packages/services/src/mcp-sync/mcpConfigSync.ts) 使用私有gist profile `server.<escaped-name>.json + manifest.json`，User/Workspace各scope，meta `mcp-config-sync.json`，backup `mcp-config-sync-backup/<scope>`跟`getAppConfigDir`（数据根v2）。两同名项目可能共gist label，但本地端口cache绑定完整workspacePath，不共享IO目标。
- Remote import只新增，不覆盖；[`importMcpServers / rewriteFilesystemMcpConfig`](../../../packages/services/src/mcp-sync/mcpSyncService.ts) 对filesystem MCP的local home/workspace路径做远端转换，其他config保持clone；会携带env/header/OAuth配置，**不能借plugin portable规则声称secret被自动剔除**。先read现有配置，坏JSON/权限失败不覆盖空对象；原子temp文件限制权限并cleanup。
- 当前远端`importMcpServers`没有使用该service的`enqueueWrite`（save/GitHub路径使用）；同时写入竞争仍需fixture，不能写成已证实单队列无竞争。
- 已读正式fixture [`mcpConfigSync.test.ts`](../../../packages/services/test/mcpConfigSync.test.ts)：`withHome`同时隔离HOME/数据根并finally恢复清理，fake GitHub不联网；断言未登录零请求、上传格式、unchanged、agents fallback、merge/replace确认、revision/非法远端拒绝、secret warning不泄值、401不删credential、备份范围/还原与项目scope。
- 已读 [`mcpConfigSyncModel.test.ts`](../../../packages/services/test/mcpConfigSyncModel.test.ts)：名称文件名安全往返、enabled归一/稳定文本、对象校验、merge/replace整份集合。它们不覆盖真实MCP启动、GUI、remote-copy race或OAuth窗口。

## 正式场景

### SC-CAP-09 Sources, read-only rows, real status, and OAuth refresh

- Setup: User/Workspace同名、`.agents`fallback、enabled plugin/host MCP，unknown/连接/错误/OAuth pending；fake独立status client、旧CLI不认status，同路径不同identity。
- Action: CAP-MCP-01、03、10–14；load/manual/auto、authorize与focus/pending/follow-up、切target。
- Assertions: zcode非空按scope抑制agents不是拼表；agents不可edit但开关走原location；plugin/host只读；connecting不伪造绿灯；connect replace/revalidate与status子集合并分开；坏配置不发空replace；旧CLI停自动poll；timer/listener/epoch cleanup与stale隔离；不误停既有Session。
- Required evidence: G-MCP source chain、CLI listMcpServers与store epochs；需logic/handler/status-port mock、受控stdio/HTTP握手fixture及native E2E，不能以配置同步fixture替代。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-10 Per-field MCP CRUD and failure projection boundaries

- Setup: New/Edit、每种type/protocol/timeout、env/headers/OAuth、未知config字段，失效scope、保存失败及缺platform fake。
- Action: CAP-MCP-02–10；逐字段form/JSON往返、scope、save/cancel/delete确认、toggle。
- Assertions: 实际必填/JSON单server规则；Edit scope/name禁用与无rename；stdio args空白split；streamableHttp只兼容JSON；OAuth隐藏保留但未知字段不保证无损；persist catch继续UI的现行缺口显式记录；删除/禁用配置不同于Session stop；文件结果与UI各自取证。
- Required evidence: McpServerForm、mcpSettingsShared、mcpStore、platform/main与IMcpSyncService；需logic、component、文件故障/回读及native E2E；现有同步测试只作部分格式证据。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-11 External import and remote add-only MCP sync

- Setup: 合成外部agent各global/project来源、可导入/已存在/坏配置，remote missing/readonly/断连与filesystem路径；mock所有公开IO。
- Action: CAP-MCP-15–17、24–27；逐source/row/selection/target导入、remote filter/start/close。
- Assertions: 导入选中项和target scope准确、结果不等于运行成功；remote仅missing无overwrite，filesystem重写范围正确；secret数据仅授权流不入日志；preflight拒绝不写；sync中禁止关闭；MCP没有Plugin的per-item cancel/abort保证，迟到与并发写入缺口不能标passed；temp清理。
- Required evidence: ExternalAgentImportDialog、ISettingsSyncService、RemoteMcpSyncDialog、mcpSyncService；需服务mock/导入文件fixture与native E2E；完整remote并发取消场景尚缺专用证据。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-12 MCP config sync and explicit backup confirmation

- Setup: 隔离HOME/data/workspace、fake GitHub与credential，不用真实secret；未登录、empty/unchanged、revision冲突、secret warning和备份列表。
- Action: CAP-MCP-18–23；status/goLogin、upload/warning confirm/cancel、preview/merge/replace checkbox/cancel、backup radio/restore。
- Assertions: local-only gate且scope端口一致；未确认不上传secret/不replace；preview不写；conflict/invalid不改本地；备份在当前dataRoot、只接受已知backup、restore先安全备份且不改meta；成功reload、仅失效未发送draft。
- Required evidence: 已审阅 mcpConfigSync.test.ts、mcpConfigSyncModel.test.ts 的断言与 fake/finally；MCP 配置同步测试本轮未运行，另需共享 Dialog 组件、Host/local scope 与 native E2E。该未执行结论与全局 validation 一致。
- Status: planned（source-reviewed；未执行）。
