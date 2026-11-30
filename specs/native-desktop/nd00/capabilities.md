# ND00：能力及数据设置账本（索引与共享合同）

## 范围、证据与状态

本账本记录当前 `native/mygo` 检出的原版能力配置面：插件商店与生命周期、MCP、Skills、Subagents、commands、Hooks 信任、Memory、prompt library、usage、request logs、storage、archive 与相关持久化/清理。主归属任务为 ND34–ND38（[任务书](../reconstruction-tasks.md#nd34-插件商店来源与完整生命周期)），页面布局与导航归属由 ND31 账本负责，本文件只核对能力语义。

本轮交付为只读源码审查与文档；**SC 设计场景仍为 `planned`，领域完整 UI/E2E/native 场景尚未执行**。主会话已运行部分局部 logic/service/静态断言并通过，具体测试名、数量与 scope 以 [validation.md](validation.md) 为准；本账本不把局部通过扩展为领域 UI 通过，也没有新增 `passed`。未读取用户 home、凭据、记忆正文或生产数据库；网络、下载、上传、登录、购买与用户工具未由本分册执行。类型检查、Lint、架构门禁与集中回归结果由主 agent/validation 记录。

状态维度遵循 [ND00 README](README.md)：

- 原版实现：`implemented`（入口及接线存在）、`conditional`（依 gate 可达）、`hidden`（兼容/注册仍在但当前入口隐藏）、`unavailable`（明确未实现或 fail-closed）。
- 原生实现：本账本一律 `planned`；不得因源码存在而标为已复刻。
- 验证：`source-reviewed`（已读函数体/测试断言）、`planned`（场景待执行）。不使用 `passed`。
- 场景裁剪：`accepted`、`undefined`、`pruned`。当前支持范围未知的项显式保留 `undefined`，不删除。

术语采用 [CONTEXT](../../../CONTEXT.md)。源链接以本文件目录为基准，使用 `../../../` 回到仓库根；精确符号优先于行号。

## 实际 SettingsPage 资源路由

[SettingsPage](../../../packages/ui/src/SettingsPage.tsx) 使用 `activeSection` 的单分支渲染，未见统一的资源路由表；[BASE_SETTINGS_SECTIONS](../../../packages/ui/src/settings/settingsPageConfig.ts) 只提供导航定义，实际组件、props 与服务目标由 `SettingsPage` 的 `activeSection === ...` 分支决定。以下成员均为 `source-reviewed`。

| section id      | 实际组件与 props                                                                                                               | 服务来源/目标                                                                                                                                               | 主归属         | 分册                                                 |
| --------------- | ------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------- | ---------------------------------------------------- |
| `plugin`        | `PluginsSection(key=plugin:navVersion, mode="plugin", initialTab, initialScopeKey, workspacePath/Identity, onOpenPluginStore)` | `PluginList` 内按选中 scope 的 `useWorkspaceServicesResolution` 解析 `pluginManagementService`，不是激活 workspace 的默认 service                           | ND34/ND35      | [插件](capabilities-plugins.md)                      |
| `mcp`           | `PluginsSection(key=mcp:navVersion, mode="mcp", ...)` → `McpSettingsSection`                                                   | target workspace 的 `mcpSyncService`/`pluginManagementService`；GitHub 同步固定本机 `baseServices.mcpSyncService`                                           | ND35/ND34      | [MCP](capabilities-mcp.md)                           |
| `skill`         | `PluginsSection(key=skill:navVersion, mode="skill", ...)` → `SkillsSection`                                                    | target workspace 的 `skillsService`/`skillSyncService`；GitHub 同步固定本机 base                                                                            | ND35/ND34      | [Skills](capabilities-skills.md)                     |
| `subagents`     | `SubagentsSection(onManageModels, onOpenSyncConfigSettings, workspacePath/Identity)`                                           | **本机 base/local** `subagentsService`/`modelSelectionService`；Scope 只列本机已连接 tab，远端不进入该设置页                                                | ND35/ND20      | [Subagents 与 commands](capabilities-definitions.md) |
| `commands`      | `PluginsSection(mode="command", ...)` → `CommandsSection`                                                                      | target workspace 的 `commandsService`；插件分组来自 plugin management                                                                                       | ND35           | [Subagents 与 commands](capabilities-definitions.md) |
| `promptLibrary` | `ServiceProvider(localHostServices)` → `PromptLibrarySection(onLeaveGuardChange)`                                              | **强制本机** `localHostServices.promptLibraryService`，不跟随远端 workspace                                                                                 | ND37/ND33      | [记忆与提示词](capabilities-memory-prompts.md)       |
| `hooks`         | `HooksSection(workspacePath/Identity)`                                                                                         | Scope 选中 target 的 `hooksService`（trust 与列表同源）                                                                                                     | ND36/ND16      | [Hooks](capabilities-hooks.md)                       |
| `memory`        | `ServiceProvider(localHostServices)` → `MemorySettingsSection(memoryService, projectMemoryViewerAvailable=isDesktop)`          | **强制本机** `localHostServices.memoryService`；`projectMemoryViewerAvailable` 仅桌面为真                                                                   | ND37/ND06      | [记忆与提示词](capabilities-memory-prompts.md)       |
| `usage`         | `UsageStatsSection(activeTab, providerSourcesLoading, workspaceIdentity, workspacePath, selectedCodingPlanSource)`             | 未包 `ServiceProvider`，`useServices()` 取激活环境；`CodingPlanUsagePanel` 明确 `void workspaceIdentity/workspacePath`                                      | ND38/ND39      | [统计与请求日志](capabilities-observability.md)      |
| `requestLogs`   | `RequestLogsSection(workspacePath, workspaceIdentity)`                                                                         | 内部 `useWorkspaceServicesResolution` 后包 `ServiceProvider`，使用 **target 环境** 的 `usageStatsService`/`providerSettingsService`，并传 `remoteSessionId` | ND38           | [统计与请求日志](capabilities-observability.md)      |
| `archive`       | `ArchiveManagementSection(workspaceTabs)`                                                                                      | base/local `zcodeTaskService` + 每个项目按 workspace service lookup 解析（含远端 session）                                                                  | ND38/ND09      | [归档与 storage](capabilities-storage-archive.md)    |
| `general` 内部  | `dataBaseDir`、`modelIoFullRetentionEnabled`、`taskAutoArchiveEnabled/olderThanDays`                                           | `settingService` / shared settings；**没有独立 `storage` section**                                                                                          | ND38/ND37/ND06 | [归档与 storage](capabilities-storage-archive.md)    |

### CAP-ROUTE Settings alias, hidden sections, and removed entries

- 主归属：ND31（本账本只登记与能力相关的路由语义）。
- `plugins` 仍是 `SettingsSectionId` 的成员，但被 `HIDDEN_SETTINGS_SECTIONS` 隐藏；`resolveSettingsSection("plugins")` 作为兼容映射归一到 `plugin`。持久化值 `plugins/skills/codePreview` 分别迁移到 `plugin/skill/appearance`。不要把“alias”理解成已从类型中删除。
- `HIDDEN_SETTINGS_SECTIONS` 当前包含 `automations`、`plugins`、`workspaceFileSearch`、`computerUse`。移除的是设置侧栏入口，不是 handler 或配置文件；`.zcodeignore` 规则仍生效。
- `SettingsSectionId` 仍含 `migration`、`shortcuts`、`browser` 等非本域项；本账本不重复 ND31 的导航结论。
- `computerUse`：设置 section 隐藏；插件设置仅在该 scope 支持时展示，远端/Linux 只渲染不可用卡片。当前原版结论是 **unavailable / fail-closed**：注册状态（仅特定平台注册）与原生资格（`planned`/`missing-native-evidence`）分开记录，不能用 `undefined` 代替“当前不可用”。

### CAP-ROUTE-SCOPE Settings leave guard and section reset

- 主归属：ND31/ND35。
- 一级导航切换会调用 `runWithSettingsLeaveGuard`：`PromptLibrarySection` 的 dirty guard 可拦截切区/返回工作区。
- `settingsSectionNavigationVersion` 只作为 `plugin/mcp/skill` 的 `key` 重置 New/Edit/Detail 子状态；`commands`、`subagents`、`hooks`、`archive`、`usage`、`requestLogs` 没有同 key。同一 section 的 quickpick 意图到达时，这些分区是否清理子状态未定义（`undefined`），需在原生实现前确认。

## 共享 scope、提交与生命周期合同 G-CAP

```text
Settings 一级入口 / scope 菜单 / search（客户端草稿与投影）
  → useWorkspaceServicesResolution(选中 target) 或 useBaseWorkspaceServices()
  → hook / Zustand store（requestVersion、pending、失败回滚；不是持久事实）
  → @zcode/services 公开端口 / 严格协议 handler
  → Host/Agent 服务（唯一写入 owner）
  → 权威结果 + 持久化 → 重读 catalog / 视图投影
       └─ 切 scope / 断连 / 关闭：丢弃旧响应与编辑目标；不是撤销已完成磁盘写入
```

1. **身份 key**：去重、绑定、缓存、队列与请求关联统一 `workspaceIdentity?.trim() || workspacePath`；文件路径、命令 cwd、Git 用 `workspacePath`；远端 `remoteSessionId` 必须贯穿请求，禁止同路径本机替换。
2. **唯一 owner**：插件/MCP 的权威在 CLI/Host（`pluginManagementService`、`mcpSyncService` → agent）；Skills/commands/hooks 的权威在**所选 Host**的 Node 服务（`createLocalServices`，target 可为本机或远端 Host）；Subagents 的 Settings 入口只使用**本机 base/local** 服务并排除远端 tab；Memory/prompt library 在 `SettingsPage` 显式注入的**本机 Local Host**；storage 在 desktop main（资源管理器桥），不在 Settings。UI store 只是投影。General/Shortcuts 等非本域分区使用 `services.settingService`/platform 的语义与上述不同，不能统一称为 local。
3. **target 与引用同源**：选中非激活 workspace 时，列表路径与服务必须来自同一个 `useWorkspaceServicesResolution` 结果；`remote-waiting` 时不回落到本机 service，也不发越界 RPC。
4. **草稿/锁**：MCP 与 Command 编辑器锁定 `formScopeKey`；锁定的 Workspace 消失当帧目标置空，随后关闭编辑器，不回落到 preferredHost。普通浏览视图在 scope 不存在时提示并切回 User。
5. **保存与生效**：`settings` 写盘成功是提交点；后续刷新失败只提示，不回滚磁盘事实。MCP/插件启停/技能/Hook 写入会使未发送 draft 失效或依赖 agent 广播；已运行会话的生效语义见各分册。
6. **失败/取消/迟到**：服务拒绝与 UI 取消分开记录；已开始远端 RPC 的迟到响应按 requestId/epoch/targetKey 丢弃，不伪造一致性。没有超时兜底。
7. **隐藏/关闭/卸载**：
   - 隐藏 tab 的 `forceMount` 只是保留投影，不停止运行；
   - 关闭设置/切 scope 不删除资源；
   - 插件卸载、技能删除、记忆删除、归档 purge 是不同语义，不能共用“removed”文案；
   - 来源删除 ≠ 插件卸载；`deleteSession` ≠ `purgeSession`。
8. **readonly/fail-closed**：插件 `marketplaceAvailabilityKnown=false` 时不推导 orphan；prompt library 损坏/未来版本 → readOnly；Hook trust store 损坏 → 全部未信任；远端断连时禁用写入口。
9. **清理**：UI 只清理本域缓存与投影；持久数据由服务 owner 删除。测试创建的临时目录/文件必须在 `finally` 清理，不能留在仓库或用户数据根。

## 所有权与持久化速查

| 能力           | UI 投影 owner                             | 权威 owner / 端口                                                  | 真实持久化（已核实）                                                                                                                                                              |
| -------------- | ----------------------------------------- | ------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 插件           | `pluginManagementStore`                   | `IPluginManagementService` → `plugins/*` 协议 → CLI plugin manager | User config `plugins.enabledPlugins`、`plugins.suppressedBuiltins`；plugin storage `installed_plugins.json`、known marketplaces、cache；Workspace 配置在项目 `.zcode/config.json` |
| MCP            | `mcpStore`                                | `IMcpSyncService` → `mcp/list`、Host 目录服务                      | User/Workspace `.zcode` / `.agents` MCP 配置；enabled override 与 secrets 由 Host/CLI 管理                                                                                        |
| Skills         | `skillStore` + `SkillsSection` 局部态     | `ISkillsService`（所选 Host 的 Node 服务）                         | `~/.zcode/cli/config.json` 的 `skills[path].enable`；技能文件 `.zcode/skills` / `.agents/skills` / plugin 目录                                                                    |
| Subagents      | `subagentsStore`                          | `ISubagentsService`（本机 base/local Host；Settings 排除远端 tab） | 用户 `agents/`、workspace `.zcode/agents`、`v2/agents-state.json`                                                                                                                 |
| Commands       | `commandsStore`                           | `ICommandsService`（所选 Host 的 Node 服务）                       | `~/.zcode/commands` / `~/.agents/commands`、`<ws>/.zcode/commands` / `<ws>/.agents/commands`；Markdown                                                                            |
| Hooks          | `hooksStore` + `workspaceHookReviewStore` | `IHooksService`（所选 Host 的 Node 服务）+ Agent trust authority   | `.zcode/config.json` 的 hooks、`.agents`/`.claude` 兼容文件；`<storageRoot>/security/workspace-hook-trust-v1.json`                                                                |
| Memory         | `MemorySettingsSection` 局部态            | `IMemoryService`（Host Node）                                      | `<activeRoot>/cli/memories/projects/<workspaceId>/memory/*.md`；开关 `sharedSettings.memoryEnabled` + onboarding record                                                           |
| Prompt library | `promptLibraryStore`                      | `IPromptLibraryService`（本机 Local Host）                         | `{appConfigDir}/prompt-library.json`（v1，原子写，损坏备份/隔离）                                                                                                                 |
| Usage          | hook 局部态                               | `IUsageStatsService`（当前环境）                                   | session DB / provider entitlement 服务；App Usage 聚合本地 session 历史                                                                                                           |
| Request logs   | hook 局部态                               | `IUsageStatsService.getModelRequestLogs`（目标环境）               | CLI session DB 的模型请求日志；与完整 I/O 留存不同源                                                                                                                              |
| Storage        | 资源管理器局部态                          | desktop main `IStorageService`（preload bridge）                   | 各 storage root 的实际文件；分类/清理计划在 services/storage                                                                                                                      |
| Archive        | `useArchivedTasksByProject`               | `IZCodeTaskService`（每项目 host）                                 | tasks-index DB 的 archived 状态；purge 额外删除 CLI session 行/消息/产物                                                                                                          |

## CAP 条目索引

每个分册用稳定 ASCII heading 定义语义动作；下表范围对应分册逐项表里的入口 ID。详细参数/结果/异常/cleanup 以分册为准，不在此复制 schema。

| CAP heading（分册）                                                                                                                                                                                                                                                                     | 入口范围             | 主归属              | 正式场景      |
| --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------- | ------------------- | ------------- |
| CAP-PLUG-ROUTE-AND-SCOPE, CAP-PLUG-STORE-DISCOVERY, CAP-PLUG-SOURCES, CAP-PLUG-INSTALL-AND-UPDATE, CAP-PLUG-UNINSTALL-ORPHAN, CAP-PLUG-CONFIG-AND-ENABLE, CAP-PLUG-REMOTE-SYNC, CAP-PLUG-CREATE-AND-TRY, CAP-PLUG-DIAGNOSTICS, CAP-PLUG-COMPUTER-USE（[插件](capabilities-plugins.md)） | CAP-PLUG-01..40      | ND34/ND35           | SC-CAP-01..08 |
| CAP-MCP-ROUTE-SCOPE, CAP-MCP-FORM-CRUD, CAP-MCP-STATUS-AND-OAUTH, CAP-MCP-TOGGLE-AND-APPLY, CAP-MCP-IMPORT-EXTERNAL, CAP-MCP-GITHUB-SYNC, CAP-MCP-REMOTE-SYNC, CAP-MCP-STATUS-ISOLATION（[MCP](capabilities-mcp.md)）                                                                   | CAP-MCP-01..27       | ND35/ND34/ND33      | SC-CAP-09..12 |
| CAP-SKILL-ROUTE-DISCOVER, CAP-SKILL-ENABLE-DELETE, CAP-SKILL-CREATE, CAP-SKILL-IMPORT, CAP-SKILL-GITHUB-SYNC, CAP-SKILL-REMOTE-SYNC, CAP-SKILL-COMPAT-PORTS, CAP-SKILL-PROMPT-CONTEXT（[Skills](capabilities-skills.md)）                                                               | CAP-SKILL-01..24     | ND35/ND34/ND33      | SC-CAP-13..16 |
| CAP-SUB-ROUTE-SCOPE, CAP-SUB-CRUD, CAP-SUB-MODEL-OVERRIDE, CAP-SUB-GITHUB-SYNC（[Subagents](capabilities-definitions.md)）                                                                                                                                                              | CAP-SUB-01..22       | ND35/ND20/ND33      | SC-CAP-17..20 |
| CAP-CMD-ROUTE-SCOPE, CAP-CMD-CRUD, CAP-CMD-IMPORT, CAP-CMD-EXECUTION（[Commands](capabilities-definitions.md)）                                                                                                                                                                         | CAP-CMD-01..16       | ND35/ND37           | SC-CAP-21..23 |
| CAP-HOOK-ENTRY-SCOPE, CAP-HOOK-DECLARATION-CRUD, CAP-HOOK-ENABLE, CAP-HOOK-COMPAT-IMPORT, CAP-HOOK-TRUST-REVIEW, CAP-HOOK-PROTOCOL-ONLY, CAP-HOOK-DISMISS, CAP-HOOK-EXECUTION-GATE（[Hooks](capabilities-hooks.md)）                                                                    | CAP-HOOK-01..20      | ND36/ND34/ND35      | SC-CAP-24..27 |
| CAP-MEM-TOGGLE, CAP-MEM-CATALOG-ACTIVE-ROOT, CAP-MEM-INACTIVE-ROOTS, CAP-MEM-FILE-READ, CAP-MEM-FILE-DELETE, CAP-PROMPT-LIST, CAP-PROMPT-CRUD, CAP-PROMPT-PIN-USAGE, CAP-PROMPT-INSERT, CAP-PROMPT-CORRUPT, CAP-PROMPT-SYNC（[记忆与提示词](capabilities-memory-prompts.md)）           | heading 直接定义动作 | ND37/ND06/ND33      | SC-CAP-28..35 |
| CAP-USAGE-TABS, CAP-USAGE-APP, CAP-USAGE-CODING-PLAN, CAP-USAGE-ENV, CAP-USAGE-ERROR-EMPTY, CAP-LOGS-QUERY, CAP-LOGS-FIELDS, CAP-LOGS-IDENTITY, CAP-LOGS-FAILURE, CAP-LOGS-VS-MODEL-IO（[统计与请求日志](capabilities-observability.md)）                                               | heading 直接定义动作 | ND38/ND39           | SC-CAP-36..41 |
| CAP-STORAGE-ENTRY, CAP-STORAGE-SCAN, CAP-STORAGE-CATEGORIES, CAP-STORAGE-CLEAN, CAP-ARCHIVE-SOURCES, CAP-ARCHIVE-LIST, CAP-ARCHIVE-RESTORE, CAP-ARCHIVE-DELETE, CAP-ARCHIVE-PURGE, CAP-DATA-ROOT, CAP-RETENTION-AUTOARCHIVE（[归档与 storage](capabilities-storage-archive.md)）        | heading 直接定义动作 | ND38/ND09/ND06/ND37 | SC-CAP-42..48 |

- 插件/MCP/Skills/Subagents/Commands/Hooks 分册保留逐项入口表（CAP-域-NN）；heading 是语义动作，表中一行是一个 UI 入口或协议动作。
- Memory/prompt/usage/logs/storage/archive 分册直接以 heading 定义动作，不再另设两级 ID。
- 所有场景编号连续 SC-CAP-01..SC-CAP-48；每个分册内按主题分组；参数化场景覆盖列出的每个成员。每个 CAP 正文都引用其 SC，不能只给范围。

## 场景接收与证据层级

- 正式场景只在分册用 `### SC-CAP-* English title`；每个场景都必须有 `Setup`、`Action`、`Assertions`、`Required evidence`、`Status`。
- 参数化覆盖：商店分段、scope、内置插件、来源类型、MCP transport、技能来源、Hook 兼容来源等按成员逐一列出，不能用分类名代替成员。
- 主会话本轮已运行并通过的局部断言包括（以 validation 为准）：promptInputTriggers、promptLibrarySettings、modelRequestLogs logic、archiveProjectSources、taskPurge、taskAutoArchive、configSyncScope 等。它们只覆盖所列断言，不覆盖插件/MCP/Skills/Hooks/storage 的完整 UI/native 场景。
- 测试证据分层写入场景：
  - **静态源码断言**：源码读取 + existing fixture/static tests（例如 prompt library i18n/settings 的源码切片断言）。
  - **纯函数/模型测试**：例如 `model-request-logs.test.ts`、`promptLibrarySearch.test.ts`、`archiveProjectSources.test.ts`。
  - **服务单测**：例如 `packages/services/test/promptLibrary.test.ts`、`modelRequestLogsService.test.ts`、`taskPurge.test.ts`。
  - **缺失层**：插件商店、MCP 设置、Skills 设置、Hooks 信任、storage UI 在本轮审计检索范围内**未定位专属 UI/E2E 测试**；这不等于仓库没有其他测试。已审阅的邻近 logic/service tests 只作分层证据，不能由相邻测试派生 UI 通过；全仓是否存在其他 fixture 尚未核实，由主会话/测试探索代理确认。
- 所有 SC 设计场景仍为 `Status: planned`（`source-reviewed` 只说明已读断言）。主会话已运行的局部 logic/service/静态断言不改变 SC 状态，实际通过的测试名与 scope 以 [validation.md](validation.md) 为准；不得把局部通过扩展为领域 UI/native 通过。
- 术语纪律：`source-reviewed` 表示“已读该符号/测试断言”，`planned` 表示“未执行本轮验证”；不得把“本轮未跑”写成“仓库无测试”，也不得把“已审阅邻近测试”写成“该 UI 已通过”。

## 主要纠正与未验证缺口

以下为源码核对后需要主会话注意的事实，均属于 `source-reviewed`，不是缺陷修复：

1. **插件启用/卸载的两条刷新路径不一致**：`PluginStorePage` 的安装/卸载/更新会 `invalidateDeferredDraftSessionForSkillChange` 并刷新共享 skill store；Settings `PluginList` 的启停只刷新 plugin overview，卸载只 `initialize` plugin management，不刷新 skill store/draft。设置页内切换插件后 Skills tab 可能保留旧投影，直到自身 load/refresh。
2. **`commands` 分区没有 section key**：`plugin/mcp/skill` 用 `key=...navVersion` 重置子状态，`commands`、`subagents`、`hooks` 没有；同一 section 的 quickpick 重入是否销毁编辑器为 `undefined`。
3. **usage 与 request logs 环境范围不同**：`UsageStatsSection` 未包 target provider，使用激活环境 `useServices()`；`RequestLogsSection` 用 target workspace resolution 并传 `remoteSessionId`。原生实现不得把两者合并成同一“当前环境”假设。
4. **Skills 开关持久化根是 home**：`skillsService` 固定写 `~/.zcode/cli/config.json`，而 Memory root 会跟随 `ZCODE_DATA_BASE_DIR`。数据根迁移后技能开关是否应与新根同源，当前为 `undefined`，需要 ND06 决策。
5. **MCP “专用 status 进程”不是独立 OS 进程**：代码是协议 agent 进程内的 `protocol-settings` 连接池 lease + `mcp/list mode:"status"` 只读路径。它与会话 lease 隔离，慢探测不阻塞插件卸载/chat；不要在文档中写成“另起一个 status 进程”。
6. **Official Marketplace 是渠道不是作者**：`zcode-plugins-official` 同时包含内置（`OFFICIAL_PLUGIN_DEFINITIONS`）与 CDN 条目，adapter 合成为唯一 canonical manifest；卸载内置写 `suppressedBuiltins`，CDN 卸载走 installed record 并清 cache。两者共用 id 空间，安装被抑制的内置条目必须走 restore。
7. **删除来源不卸载**：`removePluginMarketplace` 只删 marketplace 记录；已安装记录保留为 orphan。orphan 仅在 `marketplaceAvailabilityKnown && source==="cache" && marketplace id 不存在` 时成立；overview 失败时 `known=false`，不能把全部插件误判为 orphan。重新加回同一 source 后 orphan 消失、更新恢复。
8. **memory 当前生效根**：catalog 读 `getProjectMemoriesRoot()`（dataBaseDir 覆盖 `<dataBaseDir>/.zcode/cli/memories/projects`）；家目录旧根只做只读探测并提示“存在但不生效”，不合并进列表。
9. **prompt 插入不执行**：`;` trigger 只把模板正文插入 Composer 当前 token，`recordUsage` best-effort；不会发送、执行命令或创建新任务。`/` command 才执行 `run()`。
10. **`deleteSession` ≠ `purgeSession`**：归档页“移除”用 `deleteTask`（索引 tombstone + overlay，关闭/保留历史）；“彻底删除”用 v4 `purgeSession`（CLI 删会话行/消息 + VACUUM + 删产物），运行中/非归档项跳过；旧 Host 缺 purge 能力时整组失败，不降级软删。
11. **storage 不在 Settings**：入口是 Help 菜单打开的独立资源管理器窗口，storage 服务在 desktop main，经 preload bridge；扫描在 tab 失活/卸载时取消，窗口失焦 60s 取消；清理只命中已登记分类且排除受保护文件。
12. **当前 `computer use` 原版为 unavailable/fail-closed**：设置 section 隐藏；插件侧仅在远端/Linux 明确不可用时显示卡片；`restorableBuiltins` 对 computer-use 还受内部 feature gate。注册存在不等于能力可用；原生资格为 `planned`/`missing-native-evidence`，不得写成已启用或已支持。

## 主会话可执行的安全测试命令（复现入口）

以下命令只读源码/使用合成 fixture，不访问网络、用户数据或运行中应用。本轮主会话已执行的部分测试及结果不在此重复，统一以 [validation.md](validation.md) 为准；下列命令只作可复现入口。

```bash
# 提示词库：服务层 CRUD/损坏/readOnly/上限 + UI store/搜索/静态设置断言
TSX_TSCONFIG_PATH=packages/services/tsconfig.test.json node --import tsx --test packages/services/test/promptLibrary.test.ts
TSX_TSCONFIG_PATH=packages/ui/tsconfig.test.json node --import tsx --test packages/ui/test/promptLibraryStore.test.ts packages/ui/test/promptLibrarySearch.test.ts packages/ui/test/promptLibrarySettings.test.ts packages/ui/test/promptLibraryI18n.test.ts

# 记忆根与索引
TSX_TSCONFIG_PATH=packages/services/tsconfig.test.json node --import tsx --test packages/services/test/projectMemoryRoots.test.ts packages/services/test/memoryIndexEntries.test.ts
TSX_TSCONFIG_PATH=apps/zcode-cli/packages/bootstrap/tsconfig.subagent-test.json node --import tsx --test apps/zcode-cli/packages/bootstrap/test/memoryStorageRoot.test.ts

# 请求日志 / App Usage / 归档
TSX_TSCONFIG_PATH=packages/services/tsconfig.test.json node --import tsx --test packages/services/test/modelRequestLogsService.test.ts packages/services/test/taskPurge.test.ts packages/services/test/taskAutoArchive.test.ts
TSX_TSCONFIG_PATH=packages/shared/tsconfig.json node --import tsx --test packages/shared/src/model-request-logs.test.ts
TSX_TSCONFIG_PATH=packages/ui/tsconfig.test.json node --import tsx --test packages/ui/test/archiveProjectSources.test.ts packages/ui/test/appUsageSummaryStrip.test.ts

# 配置同步（MCP/Skills/Subagents）
TSX_TSCONFIG_PATH=packages/services/tsconfig.test.json node --import tsx --test packages/services/test/mcpConfigSync.test.ts packages/services/test/skillConfigSync.test.ts packages/services/test/subagentConfigSync.test.ts packages/services/test/configSyncScope.test.ts
```

在本轮审计检索范围内，插件商店/来源/内置抑制/恢复、MCP 设置与 status 轮询、Skills 设置 CRUD、Hooks 信任与损坏 store、storage 分类/清理 UI **未定位专属 UI/E2E 测试**；这不等于仓库不存在任何测试，邻近 logic/service tests 已在上文分层列出。相关场景只能保持 `planned`，需新增或手工 E2E 后再标状态。
