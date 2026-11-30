# ND00 分册：存储与归档管理

## 分册边界与共享合同

本分册记录当前原版资源管理器「存储」tab 与 Settings `archive`，以及 general 内的 `dataBaseDir`、`modelIoFullRetentionEnabled`、`taskAutoArchive*`。主归属 ND38（数据根/清理联动 ND06/ND09/ND31）。**storage 不是 Settings section**；它位于独立资源管理器窗口，服务在 desktop main。

本轮为只读源码审查；**SC 设计场景仍为 `planned`，领域 UI/native 与真实清理尚未执行**。主会话已运行 archiveProjectSources、taskPurge、taskAutoArchive 等局部断言并通过，scope 见 [validation](validation.md)；storage UI、真实文件清理与 native 仍未执行。不得读取或清理真实用户数据，没有新增 `passed`。

**owner、入口与端口**

- Storage 入口：Help 菜单 `OpenResourceManager` → `ResourceManagerApp` 的 `storage` tab → [`StorageSection`](../../../packages/ui/src/resource-manager/storage/StorageSection.tsx) → `window.resourceManager.storage` preload bridge → desktop main `IStorageService`（[contract.ts](../../../packages/services/src/storage/contract.ts)）。
- Storage 扫描/清理：`useStorageUsage` 的 `startScan/cancelScan/subscribeScanProgress/clean`；分类与清理计划在 `services/src/storage/domain`（[storageCatalog.ts](../../../packages/services/src/storage/domain/storageCatalog.ts)、[cleanPlan.ts](../../../packages/services/src/storage/domain/cleanPlan.ts)）。
- Archive：[`ArchiveManagementSection`](../../../packages/ui/src/settings/ArchiveManagementSection.tsx) + [`useArchivedTasksByProject`](../../../packages/ui/src/settings/useArchivedTasksByProject.ts) → base/local `IZCodeTaskService` + 每项目 service lookup（含远端 session）。
- 数据根：`SettingsPage` 的 `dataBaseDir` + `DataBaseDirControl` → `settingService.updateDataBaseDir`；自动归档：`taskAutoArchiveEnabled`/`taskAutoArchiveOlderThanDays`。

**真实持久化**

- Storage：各 root 的实际文件；分类规则只读扫描，`clean` 才删除；不在 Settings、不启动 agent。
- Archive：tasks-index DB 的 `archived` 状态与 tombstone；purge 额外物理删除 CLI session 行/消息/产物。
- `deleteSession`（v4）仅关闭运行时、保留历史；`purgeSession`（v4）物理删除会话及其独占数据，不可恢复。归档页“移除”对应 `deleteTask` 软删/tombstone，“彻底删除”对应 `purgeSession`。
- 数据根：`dataBaseDir` 变更迁移由 setting service 执行；失败时 UI 不能先把本地状态改成失败路径。
- 自动归档：`taskAutoArchiveEnabled` + `taskAutoArchiveOlderThanDays` 写 setting service；只归档已完成、超期、无未读、未置顶旧任务。

**范围、失败与清理**

- Storage 扫描与 tab 绑定：`active=false`、卸载、窗口失焦 60s 取消；回到前台重新开始；只消费当前 jobId 快照，旧 job 尾包丢弃；进入先展示上次完成快照（stale-while-revalidate）。
- 清理按卷聚合：同卷两个 root 逐 root 清理并合并结果；部分失败保留成功字节并提示；`cleanability=none` 不提供；`confirm` 类需二次确认。
- 清理只命中已登记分类且未受保护路径；`other` 不可清理；日志/子代理产物还有时间窗保护（当天日志、24h 内活动 subagent 目录跳过）。
- Archive 远端项目仅在可解析到在线 session 时可读；不可用项目显示提示，不阻塞其他项目。
- 关闭 Archive/Settings 不删除归档；批量操作逐项事务，一项失败不回滚其它成功项。

## CAP 条目

### CAP-STORAGE-ENTRY Storage entry is Resource Manager, not Settings

- 主归属：ND38。场景：SC-CAP-42。
- 实现：`implemented`。源码：`WorkspaceHelpMenuButton.handleOpenResourceManager`；`ResourceManagerApp`；`StorageSection`。
- `storage` tab 只在资源管理器窗口；Settings 没有 `storage` section。资源管理器桥不可用显示 unavailable，不伪造数据。
- 证据/状态：`source-reviewed`；本审计范围未定位 storage UI 专属测试（未执行）。

### CAP-STORAGE-SCAN Scan, progress, cancel, and stale job

- 主归属：ND38。场景：SC-CAP-42。
- 实现：`implemented`。源码：`useStorageUsage`；`StorageSection` 的 `rescan`/status。
- 进入 tab 启动 scan 并订阅进度；切走/卸载取消；失焦 60s 取消，回焦重启；只接受当前 jobId；旧结果只在无 in-flight 时作为先验展示。
- 状态含 idle/scanning/failed/lastScanned；错误数量显示但不影响分类展示。
- 证据/状态：`source-reviewed`；无直接测试（未执行）。

### CAP-STORAGE-CATEGORIES Catalog, cleanability, and protected paths

- 主归属：ND38。场景：SC-CAP-43。
- 实现：`implemented`。源码：`storageCatalog.ts` 的 `CLEANABILITY`/`FILE_RULES`/`PREFIX_RULES`/`isProtectedStoragePath`；`usageAggregate`。
- 类别：`sessionStore`(none)、`subagentTranscripts`(safe)、`toolOutputs`(none)、`modelTrajectory`(safe)、`devTraces`(safe)、`logs`(safe)、`backups`(confirm)、`exports`(safe)、`runtimes`(none)、`config`(none)、`other`(none)。
- 受保护：`setting.json`、`setting.json.lock`、`credentials.json`、`.credentials.json`、`.tokens`、`zcode-stdio-tap.json`、`v2/crash/live`；自定义数据根时 home `v2` 归 other 不可清。
- 未知路径归 `other`，不可清理；不会把未归本版的原版数据当可清理缓存。
- 证据/状态：`source-reviewed`；无直接测试（未执行）。

### CAP-STORAGE-CLEAN Clean confirm, per-root merge, partial failure

- 主归属：ND38。场景：SC-CAP-43。
- 实现：`implemented`。源码：`StorageSection.requestClean/runClean`；`StorageCleanConfirmDialog`；`planStorageClean`。
- `cleanability=none` 直接无入口；`confirm` 先弹确认；`safe` 直接执行。按选中卷的所有 root 逐 root 清理并 merge freed/deleted/skipped/failures。
- 计划过滤：分类必须一致、非受保护；`logs` 跳过当天；`subagentTranscripts` 跳过 24h 内活动会话目录；`other`/none 返回空。
- 结果：全 0 显示 nothing；有 failure 显示 partial；成功显示 freed；失败 toast；结束后重扫。临时/失败项不误报已清。
- 证据/状态：`source-reviewed`；无直接测试（未执行）。

### CAP-ARCHIVE-SOURCES Archive project sources and remote availability

- 主归属：ND38/ND09。场景：SC-CAP-44。
- 实现：`implemented`。源码：`buildArchiveProjects`；`selectListedArchiveProjects`；`useArchivedTasksByProject`。
- 来源 = 当前 workspace tabs ∪ `recentProjects` ∪ `lastWorkspaceSession` ∪ `listKnownWorkspaceScopes`；去重 key 为 identity 优先/path fallback。标签来源优先于历史。
- 下拉展示：仍在应用项目列表，或本地归档库有任务；归档数据未读回前不隐藏任何项目。远端项目无在线 session 时 unavailable。
- 证据/状态：`source-reviewed`；`archiveProjectSources.test.ts` 覆盖纯来源构建，本轮已运行并通过（scope 见 validation）。

### CAP-ARCHIVE-LIST List archived tasks per project, sort, search

- 主归属：ND38/ND09。场景：SC-CAP-44。
- 实现：`implemented`。源码：`useArchivedTasksByProject.refresh`；`ArchiveManagementSection`。
- 每项目 `listArchivedTasks({workspacePath, workspaceIdentity?})`，按 updatedAt 倒序；只读 tasks-index，不启动 agent；单项目失败设 unavailable，不阻塞其他项目。
- 搜索只匹配 title；scope 下拉“全部项目”或具体项目；项目归档清空后回落“全部项目”。
- 证据/状态：`source-reviewed`；`archiveProjectSources.test.ts` 仅来源构建；本轮已运行并通过（scope 见 validation）。

### CAP-ARCHIVE-RESTORE Unarchive a task

- 主归属：ND38/ND09。场景：SC-CAP-45。
- 实现：`implemented`。源码：`useArchivedTasksByProject.restoreTask`；`zcodeTaskService.unarchiveTask`。
- 恢复只改 archived 状态并更新 task cache（archived=true→false），从归档列表移除；不重启任务、不自动打开 session。
- 失败日志/错误不伪造成功；项目不可用时不发请求。
- 证据/状态：`source-reviewed`；无直接测试（未执行）。

### CAP-ARCHIVE-DELETE Soft delete/tombstone, not purge

- 主归属：ND38/ND09。场景：SC-CAP-45。
- 实现：`implemented`。源码：`deleteTask`/`deleteArchivedTask(s)`（[zcodeTaskServiceAdapter](../../../packages/services/src/zcode-agent/zcodeTaskServiceAdapter.ts)）；`deleteArchivedTaskSelection`。
- `deleteTask` 写 overlay deleted + tasks-index deleted，广播 `task_deleted`；**保留 CLI session 历史**（等价关闭/隐藏，不是物理清除）。批量逐项事务，一项失败不回滚其它成功项。
- 归档页“移除”需确认；成功从列表移除；无恢复入口。
- 证据/状态：`source-reviewed`；`taskPurge.test.ts` 覆盖 purge 而非软删，本轮已运行并通过（scope 见 validation）。

### CAP-ARCHIVE-PURGE Physical delete, archived/running guards

- 主归属：ND38/ND09。场景：SC-CAP-46。
- 实现：`implemented`。源码：`purgeArchivedTasks`；v4 `purgeSession`；`purgeArchivedTaskSelection`。
- 顺序：查 meta + archived + 非 running → 发送 `purgeSession`（CLI 关运行时、删会话行/消息、按阈值 VACUUM、删产物）→ 删 Host v2 快照 → 物理删索引行/分组引用。最后删索引，失败重试仍幂等。
- 运行中或非归档项跳过（skipped）；无 purge 能力时整组失败，不降级软删；确认文案明确不可恢复。
- 证据/状态：`source-reviewed`；`taskPurge.test.ts` 覆盖物理删除/仅归档行，本轮已运行并通过（scope 见 validation）。

### CAP-DATA-ROOT dataBaseDir change and migration

- 主归属：ND38/ND06。场景：SC-CAP-47。
- 实现：`implemented`。源码：`SettingsPage.handleDataBaseDirChange`；`DataBaseDirControl`；`settingService.updateDataBaseDir`。
- 选择目录后提交迁移；成功后才更新本地显示；失败保留旧路径并显示错误（`failureStage=data_directory_update`），不能把 UI 显示切到失败路径。
- 迁移是 setting service 事务；关闭 Settings 不取消已提交迁移。数据根连续性（memory 根/缓存）见 memory 分册与 `memory-data-root-continuity`。
- 证据/状态：`source-reviewed`；`copyDataDirectory.test.ts`、`memoryStorageRoot.test.ts` 覆盖部分（未执行）。

### CAP-RETENTION-AUTOARCHIVE Full I/O retention and automatic archiving

- 主归属：ND38/ND37。场景：SC-CAP-48。
- 实现：`implemented`。源码：`settingsPageHelpers` 的 modelIo/autoArchive 控件；`SettingsPage.handleModelIoFullRetentionEnabledChange`/`handleTaskAutoArchive*`；`taskAutoArchive` 服务。
- `modelIoFullRetentionEnabled` 写 SharedSettings，控制完整模型 I/O 留存（与 request logs 分源）；`taskAutoArchiveEnabled` 关闭时天数 select 禁用；天数只写 setting service。
- 自动归档只命中已完成、超期、无未读、未置顶旧任务；开关关闭不归档任何任务。天数变化不重写已归档任务。
- 证据/状态：`source-reviewed`；`taskAutoArchive.test.ts` 覆盖筛选/关闭，本轮已运行并通过（scope 见 validation）。

## 固定长尾

- Storage 类别 11 个；`streamableHttp`/logs 分类规则、受保护 basename/prefix、custom dataBaseDir 的 home `v2`、`cli/plugins` 整体不可清。
- 清理 `backups` 需确认；`logs` 跳过当天；`subagentTranscripts` 跳过 24h 活动目录；`other` 永不清理。
- Archive 来源四类；远端 unavailable；搜索空态；批量/单条/组级 remove 与 purge；运行中/非归档 skip。
- `deleteSession`（关闭/保留）与 `purgeSession`（物理/不可恢复）必须分开；不要用同一文案。
- 数据根为空/家目录/自定义；自动归档关闭时天数禁用。

## 正式场景

### SC-CAP-42 Storage entry, scan lifecycle, cancel, and stale job

- Setup: 资源管理器桥可用/不可用；on/off tab；失焦 >60s；快速重扫；旧 job 尾包。
- Action: 打开资源管理器 storage；切走/切回；失焦/回焦；手动 rescan；关闭窗口。
- Assertions: 入口只在资源管理器；桥缺失显示 unavailable；进入启动 scan；切走/卸载取消；失焦 60s 取消、回焦重启；只接受当前 jobId；旧完成快照可先展示；重扫不叠加旧进度。
- Required evidence: `WorkspaceHelpMenuButton`、`ResourceManagerApp`、`StorageSection`、`useStorageUsage`。现有测试：本审计范围未定位 storage UI 专属测试；未执行。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-43 Storage categories, protected paths, clean confirm, and partial failure

- Setup: 合成各分类文件、受保护文件、custom dataBaseDir、当天日志、24h 内 subagent、`other`、无权限/删除失败、同卷双 root。
- Action: 查看分类/明细；打开 reveal；清理 safe/confirm/none 类别；取消；确认；部分失败。
- Assertions: 分类/大小/可清理性正确；受保护/`other` 不可清；logs 当天跳过；subagent 活动目录跳过；confirm 才弹框；按 root 合并结果；partial 明确；reveal 用 main 能力；失败不误报清空。
- Required evidence: `storageCatalog`、`planStorageClean`、`StorageSection.runClean`、`StorageCategoryDetail/List`、`StorageCleanConfirmDialog`、`useStorageUsage`。未执行。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-44 Archive project sources, unavailable remote, list, and search

- Setup: tabs/recent/lastSession/knownScopes 重叠；同路径不同 identity；远端在线/断连；无归档；归档数据未读回。
- Action: 打开 archive；切换项目/全部；搜索；刷新；关闭重开。
- Assertions: 来源去重且 tab 优先；未读回不隐藏；远端无 session unavailable；list 按 updatedAt；单项目失败不阻塞；搜索 title；清空项目回落全部；关闭不删除。
- Required evidence: `buildArchiveProjects`、`selectListedArchiveProjects`、`useArchivedTasksByProject`、`ArchiveManagementSection`、`archiveProjectSources.test.ts`（本轮已运行并通过，scope 见 validation）。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-45 Archive restore vs remove, confirmation, and cache sync

- Setup: 归档任务、不可用项目、恢复失败、移除取消/确认、批量部分失败。
- Action: 取消归档；移除单条/批量/组；刷新。
- Assertions: 恢复改用 archived=false 并更新 cache；移除需确认；软删保留 CLI 历史；逐项事务失败不回滚成功项；不可用不发请求；列表/cache 收敛。
- Required evidence: `restoreTask/removeTask/deleteTasks`、`zcodeTaskService.unarchiveTask/deleteTask`、`deleteArchivedTaskSelection`。未执行。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-46 Archive purge, running/not-archived guards, and irreversibility

- Setup: 已归档非运行、运行中、非归档、旧 Host 无 purge、CLI purge 成功但 Host 删索引失败、重复 purge。
- Action: 单条/批量/组级 purge；取消确认；重复确认；失败重试。
- Assertions: 仅 archived 且非 running 执行；先 CLI `purgeSession` 再快照/索引；运行中/非归档 skip；无能力整组失败不降级；确认文案不可恢复；重复 purge 幂等；失败项保留可见行。
- Required evidence: `purgeArchivedTasks`、`purgeArchivedTaskSelection`、v4 `purgeSession` schema、`taskPurge.test.ts`（本轮已运行并通过，scope 见 validation）。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-47 Data base directory change, migration failure, and UI truth

- Setup: 空/家目录/自定义/无权限目标；迁移成功/失败；迁移中关闭设置；多窗口。
- Action: 选择目录；保存；取消；失败重试；重启。
- Assertions: 成功后才更新显示；失败保留旧值并报错；不把 UI 切到失败路径；迁移与 memory/存储根同源；关闭不取消已提交迁移；重启读权威值。
- Required evidence: `SettingsPage.handleDataBaseDirChange`、`DataBaseDirControl`、`createSettingServiceWithMigrations`、`copyDataDirectory.test.ts`。未执行。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-48 Full I/O retention and auto-archive settings

- Setup: modelIo true/false；autoArchive true/false；天数选项；已完成/超期/有未读/置顶任务；旧任务。
- Action: 切换 modelIo；切换 autoArchive；改天数；关闭 autoArchive 后改天数。
- Assertions: modelIo 只影响 I/O 留存；autoArchive 关闭时天数禁用且不归档；只归档满足四条条件的任务；天数不重写历史；request logs 不受 modelIo 影响。
- Required evidence: `settingsPageHelpers` 两控件、`SettingsPage` handlers、`taskAutoArchive.test.ts`（本轮已运行并通过，scope 见 validation）；CLI model I/O 目录与真实 UI 未执行。
- Status: planned（source-reviewed；未执行）。
