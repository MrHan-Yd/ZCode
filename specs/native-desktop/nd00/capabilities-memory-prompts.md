# ND00 分册：Memory 与 prompt library

## 分册边界与共享合同

本分册记录当前原版 Memory 总开关、项目记忆目录/查看/删除，以及 prompt library 的列表/搜索/CRUD/置顶/插入/损坏只读/GitHub 同步。主归属 ND37（依赖 ND06/ND13/ND31/ND33）。Settings 的 Memory 与 prompt library 都强制使用 **本机 Local Host** 服务，不跟随远端 workspace 读取远端 home。

本轮为只读源码审查；**SC 设计场景仍为 `planned`，领域完整 UI/native 尚未执行**。主会话已运行部分局部 logic/静态断言（如 promptInputTriggers、promptLibrarySettings）并通过，scope 见 [validation](validation.md)；prompt library service、根 Memory 解析等未运行项仍保持未执行。未运行网络、下载、上传或用户工具，没有新增 `passed`。

**owner 与端口**

- Memory 开关：`SettingsPage.handleMemoryEnabledChange` → `useSettings().update`（SharedSettings）→ `onboardingRecordService.updateRecordPreferences`（best-effort）。唯一 UI 写入口。
- Memory catalog：[`MemorySettingsSection`](../../../packages/ui/src/settings/MemorySettingsSection.tsx) → `IMemoryService`（[memoryService.ts](../../../packages/services/src/memory/memoryService.ts)）的 `listProjectMemories / describeProjectMemoryRoots / readProjectMemoryFile / deleteProjectMemoryFile`。
- Prompt library：[`PromptLibrarySection`](../../../packages/ui/src/settings/PromptLibrarySection.tsx) + [`promptLibraryStore`](../../../packages/ui/src/store/promptLibraryStore.ts) → `IPromptLibraryService`（[promptLibrary.ts](../../../packages/services/src/prompt-library/promptLibrary.ts)）→ [promptLibraryService](../../../packages/services/src/prompt-library/promptLibraryService.ts)；Composer 侧 [`PromptLibraryPlugin`](../../../packages/ui/src/mentions/PromptLibraryPlugin.tsx) 只做插入。
- 两者都在 `ServiceProvider(localHostServices)` 内渲染；远端 workspace 激活时仍读写本机 Host。

**真实持久化**

- Memory：`getProjectMemoriesRoot() = getZCodeDataRootDir()/cli/memories/projects`；文件 `<workspaceId>/memory/MEMORY.md` 与其它 `.md`。CLI [`getMemoryCliStorageRoot`](../../../apps/zcode-cli/packages/bootstrap/src/app/paths.ts) 有 `ZCODE_DATA_BASE_DIR` 时只把 memory 的 CLI 根覆盖为 `<dataBaseDir>/.zcode/cli`，无/空值仍 fallback CLI storage.dir；不改 db/log/plugins/agents 的根。家目录旧根只做 inactive 探测。
- Memory 开关：`sharedSettings.memoryEnabled`；随后 best-effort 回写 onboarding record，防止换号同步复活旧值；回写失败只 warn，不阻塞开关。
- Prompt library：`{appConfigDir}/prompt-library.json`，v1 schema `{version,updatedAt,items[]}`；原子私有写；损坏主文件备份/隔离；超过 8MB 视为 corrupt。
- Prompt 同步（可选能力）：私有 gist + 本地备份目录；旧 Host/测试替身可以没有 `*Github*` 方法，UI 用 `typeof fn === "function"` 判断。

**范围、失败与清理**

- Memory viewer 只在 `memoryEnabled && isDesktop` 时加载；非桌面显示 localOnly 空态；关闭开关立即清 catalog/selection。
- Memory 列表只读正文与删除单文件；没有编辑/批量写入。删除不可恢复，需二次确认，删除后清理 `MEMORY.md` 对应索引行。
- Prompt library `readOnly=true`（损坏隔离/未来版本）时禁用 New/Edit/Delete/Pin/Sync；`reset()` 先备份再写空 v1。
- Prompt alias 全库唯一（大小写不敏感）；`expectedUpdatedAt` 冲突返回 conflict；最多 500 条。
- 插入只修改 Composer 当前 token，不自动发送/执行；`recordUsage` best-effort。
- 关闭 Settings/切 scope 不删除记忆或模板；prompt library 的 dirty leave guard 只拦截未保存草稿。

## CAP 条目

### CAP-MEM-TOGGLE Memory total switch and dual-write order

- 主归属：ND37/ND06。场景：SC-CAP-28。
- 实现：`implemented`。源码：`SettingsPage.handleMemoryEnabledChange`；`MemorySettingsSection` Switch；`useSettings`。
- 顺序：先 `updateSharedSettings({memoryEnabled})`，成功后 best-effort `updateRecordPreferences`；回写失败只 warn。开关状态以 SharedSettings 为权威，onboarding record 是防复活镜像，不是第二 owner。
- `memoryEnabled=false` 时不加载 catalog；`true` 且桌面才加载 viewer；非桌面只显示 localOnly。
- 证据/状态：`source-reviewed`；现有 `settings`/Memory 无直接 UI 测试（本审计检索范围；未执行）。

### CAP-MEM-CATALOG-ACTIVE-ROOT Active project memory root and catalog

- 主归属：ND37。场景：SC-CAP-29。
- 实现：`implemented`。源码：`memoryService.listProjectMemories/collectProjectMemoryWorkspaces`；`requireProjectMemoriesRoot`；`getProjectMemoriesRoot`。
- catalog 只读当前生效根；只接受普通目录、普通文件、已知文件名；跳过 symlink；按文件 mtime 排序 workspace；空目录/不存在返回空列表，不是错误。
- 数据根解析与 CLI 记忆写入同源：`getMemoryCliStorageRoot(cliStorageRoot, ZCODE_DATA_BASE_DIR)`；`memoryStorageRoot.test.ts` 已断言 `<dataBaseDir>/.zcode/cli/memories/projects` 与设置页 catalog 同根。
- 证据/状态：`source-reviewed`；现有 `projectMemoryRoots.test.ts`、`memoryStorageRoot.test.ts` 覆盖纯根解析（未执行）。

### CAP-MEM-INACTIVE-ROOTS Inactive home/data roots notice

- 主归属：ND37/ND06。场景：SC-CAP-29。
- 实现：`implemented`。源码：[roots.ts](../../../packages/services/src/memory/roots.ts) 的 `resolveCandidateProjectMemoryRoots`/`resolveInactiveProjectMemoryRoots`；`describeProjectMemoryRoots`；`ProjectMemoryInactiveRootsNotice`。
- 候选根 = home `.zcode` 与自定义 dataBaseDir；两路径相同时去重。只读探测非生效根，只有存在普通目录且至少一个 workspace 有记忆文件时才提示；不合并进列表。
- 提示展示路径/workspace 数/文件数与复制指引；不提供“一键迁移”按钮。
- 证据/状态：`source-reviewed`；`projectMemoryRoots.test.ts` 覆盖根差异（未执行）。

### CAP-MEM-FILE-READ Read a memory file with path guards

- 主归属：ND37。场景：SC-CAP-30。
- 实现：`implemented`。源码：`MemorySettingsSection.handleReadMemoryFile`；`memoryService.readProjectMemoryFile`；`projectMemoryStableRead`。
- 参数绑定当前 `selectedWorkspaceId`；校验 workspaceId/fileName 为合法 path segment 与已知扩展名；要求 workspaceRoot/memoryRoot 为普通目录；大小写不敏感文件系统的别名被 `requireExactProjectMemoryFile` 拦住；读取前再次校验 containment。
- 只读预览，不写盘；未选中 workspace 时显式报错，不发送空 id。
- 证据/状态：`source-reviewed`；`memoryIndexEntries.test.ts` 覆盖索引清理，不覆盖读取 UI（未执行）。

### CAP-MEM-FILE-DELETE Delete one memory file and index row

- 主归属：ND37。场景：SC-CAP-30。
- 实现：`implemented`。源码：`MemorySettingsSection.handleDeleteMemoryFile`；`memoryService.deleteProjectMemoryFile`/`removeMemoryIndexEntries`。
- 二次确认（destructive），文案含文件名；确认后 `unlink` 普通文件，路径校验与读取同链；若删除的是 `MEMORY.md` 本身，不再清理索引；否则从索引移除指向该文件的条目。
- 删除不可恢复，不进回收站；失败 toast 并保留列表；成功后刷新 catalog。
- 证据/状态：`source-reviewed`；`memoryIndexEntries.test.ts` 覆盖索引清理（未执行）。

### CAP-PROMPT-LIST List, search, sort, group, and 30s cache

- 主归属：ND37。场景：SC-CAP-31。
- 实现：`implemented`。源码：`PromptLibrarySection` 的 `searchQuery/sort/group`；`promptLibraryStore.load`；`promptLibrarySearch`。
- `load` 在 30s 内复用摘要缓存，force 跳过；旧请求用 `requestSeq` 丢弃。列表按 pinned 优先，再按 `recentUsed/recentUpdated/name`，id 兜底。
- 搜索匹配 title/contentPreview/tags/alias（alias 精确优先）；不发起服务端搜索，不改排序持久化。
- 证据/状态：`source-reviewed`；`promptLibrarySearch.test.ts`、`promptLibraryStore.test.ts` 覆盖搜索/缓存/排序（未执行）。

### CAP-PROMPT-CRUD Create, update, delete, conflict, and limits

- 主归属：ND37。场景：SC-CAP-32、SC-CAP-33。
- 实现：`implemented`。源码：`PromptLibrarySection.handleSave/handleDelete/handleDeleteRow`；store `createPrompt/updatePrompt/removePrompt`；service 的锁内校验。
- 字段：title 1–60、content 1–8000（CRLF 归一、保留首尾空白）、tags ≤5（单项 1–20）、alias `[a-z0-9_-]{1,24}` 且全库唯一、pinned、lastUsedAt；最多 500 条；客户端 id 一律忽略，Host 生成。
- create/update 返回 `ok:false` 时保留草稿并 toast；update 携带 `expectedUpdatedAt`，冲突返回 current；remove 幂等（未知 id 也成功）。
- 编辑前 `service.get`；`not-found` 时提示“已删除”并关闭编辑器 + force reload。删除通过行/表单确认，均 destructive。
- 证据/状态：`source-reviewed`；`packages/services/test/promptLibrary.test.ts` 覆盖校验/冲突/上限/并发/原子写（未执行）。

### CAP-PROMPT-PIN-USAGE Pin toggle and best-effort usage

- 主归属：ND37。场景：SC-CAP-31。
- 实现：`implemented`。源码：`PromptLibrarySection.handleTogglePin`；store `setPinned`/`recordUsage`。
- `setPinned` 服务成功才更新列表；失败 toast，不乐观翻转。`recordUsage` 先本地更新时间用于排序，服务失败只 warn，不影响插入。
- 证据/状态：`source-reviewed`；`promptLibrary.test.ts` 覆盖 setPinned/recordUsage（未执行）。

### CAP-PROMPT-INSERT Semicolon trigger inserts text only

- 主归属：ND37。场景：SC-CAP-34。
- 实现：`implemented`。源码：`PromptLibraryPlugin` 的 `;` trigger 与 `insertPromptLibraryAtToken`；`promptLibraryInsert`。
- trigger 固定 `;`；选择项后在当前 token 插入模板正文，`recordUsage` best-effort；不发送消息、不执行命令、不创建新任务。
- 没有 alias 时按 token 搜索；alias 精确匹配优先。关闭面板/切换 trigger 不写盘。
- 证据/状态：`source-reviewed`；`promptInputTriggers.test.ts` 覆盖输入触发层，本轮已运行并通过（scope 见 validation），但不等同实际插入/发送。

### CAP-PROMPT-CORRUPT Read-only, quarantine, and reset

- 主归属：ND37。场景：SC-CAP-33。
- 实现：`implemented`。源码：`promptLibraryService.readRawFile/loadState/reset`；`PromptLibrarySection` 的 readOnly/warning/reset。
- JSON 非法/schema 非法/超过 8MB → corrupt；有有效 `.bak` 则恢复并提示 `corrupt-recovered`，否则隔离并 `readOnly=true`；`version>1` → unsupported-version + readOnly。readOnly 时所有写操作（含 reset）拒绝，直到用户显式 reset（先备份再写空 v1）。
- 主文件损坏不会整份读入超限内存；原子写无临时残留。
- 证据/状态：`source-reviewed`；`promptLibrary.test.ts` 覆盖 corrupt/Bak/version/8MB/reset/原子写（未执行）。

### CAP-PROMPT-SYNC Optional GitHub sync and secret warning

- 主归属：ND37/ND33。场景：SC-CAP-35。
- 实现：`conditional`。源码：`PromptLibrarySection` 的 `syncSupported` 与 `*Sync*` methods；service `uploadToGithub/previewDownload/applyDownload/listSyncBackups/restoreSyncBackup`。
- 只有六个方法都存在才显示同步入口；旧 Host 缺任一方法时隐藏而不是报错。上传前 secret warning 只列位置/规则，不显示命中值；确认后才重发；cancel 不上传。
- 下载先 preview 再确认 merge/replace；`expectedRemoteRevision` 冲突拒绝；restore 只接受已知 backup，先备当前再还原，不改同步 meta；readOnly library 拒绝同步写入。
- 证据/状态：`source-reviewed`；`promptLibrarySync.test.ts` 覆盖 gist/备份/secret（未执行）。

## 固定长尾

- Memory：非桌面 localOnly、家目录 inactive root、`MEMORY.md` 索引、删除单文件、无编辑/批量写入。
- Prompt：alias（大小写不敏感唯一）、tags、pinned、lastUsedAt、contentPreview 200 字、500 条上限、8MB 上限、unsupported-version、corrupt-recovered/quarantined、可选同步方法、旧 Host 能力缺失。
- 当前没有 prompt 模板内容 i18n；`promptLibraryI18n.test.ts` 只断言 UI 文案 key 的中英一致。trigger 只有 `;`；不存在多 trigger 配置。

## 正式场景

### SC-CAP-28 Memory total switch, desktop gate, and dual-write order

- Setup: SharedSettings memoryEnabled true/false；桌面/Web；onboarding record 可用/失败；远端 workspace 激活。
- Action: 切换开关；关闭后重新打开；在 Web/非桌面打开 Memory；在远端 workspace 打开 Settings Memory。
- Assertions: 先写 SharedSettings 再 best-effort 回写 record；record 失败不阻塞；关闭清 catalog；非桌面 localOnly；远端不影响本机 Memory 服务；开关唯一 owner。
- Required evidence: `SettingsPage.handleMemoryEnabledChange`、`MemorySettingsSection`、`useSettings`、`onboardingRecordService`。现有测试：本审计范围未定位 Memory 开关 UI 专属测试；未执行。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-29 Active root, catalog, and inactive root notice

- Setup: dataBaseDir 为空/家目录/自定义；旧家目录有记忆；新根有部分记忆；两路径相同；无 projects 目录。
- Action: 打开 Memory；切换 dataBaseDir 后重开；查看 inactive notice。
- Assertions: catalog 只读 active root；两路径相同不重复提示；旧根只提示不合并；无目录=空列表；计数/路径准确；复制指引存在但不自动迁移。
- Required evidence: `memoryService.listProjectMemories/describeProjectMemoryRoots`、`memory/roots.ts`、`getMemoryCliStorageRoot`、`projectMemoryRoots.test.ts`、`memoryStorageRoot.test.ts`。现有测试为纯根解析/服务层（未执行）。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-30 Memory file read, delete confirmation, path guards, and index cleanup

- Setup: 合法 workspace/文件、symlink、大小写别名、路径逃逸、`MEMORY.md` 自身、删除失败、catalog 读取中文件消失。
- Action: 预览；删除取消；删除确认；删除索引文件；删除被索引项。
- Assertions: 只读预览；非法 path 拒绝；symlink 不跟随；删除需确认且不可恢复；删除非索引文件清理索引行；删除索引文件不清理自身；失败保留列表；并发消失不报错。
- Required evidence: `MemorySettingsSection.handleRead/Delete`、`memoryService.read/deleteProjectMemoryFile`、`projectMemoryStableRead`、`memoryIndexEntries.test.ts`。现有测试覆盖索引清理（未执行）。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-31 Prompt list, search, sort, pin, and usage ordering

- Setup: pinned/未 pinned、lastUsedAt/未使用、多语言、alias、tags、30s 内重复打开、强制刷新、并发 list。
- Action: 搜索/清空；切换排序；置顶/取消；插入一次后回列表看排序；30s 内重开；force refresh。
- Assertions: 缓存 30s 命中；force 重发；旧请求不回写；pinned 始终优先；alias 精确优先；搜索不改持久排序；recordUsage 本地排序即时、服务失败不阻塞。
- Required evidence: `promptLibraryStore.load`、`sortPromptLibraryItems`、`PromptLibrarySection`、`promptLibrarySearch.ts`；`promptLibraryStore.test.ts`、`promptLibrarySearch.test.ts`。现有测试为 store/logic（未执行）。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-32 Prompt create/update/delete, alias conflict, limits, and stale editor

- Setup: 合法/非法 title/content/tags/alias；同 alias 大小写变体；500/501 条；`expectedUpdatedAt` 冲突；编辑时被删除；保存失败。
- Action: New/Edit 保存；重复 alias；超限；删除确认/取消；列表行列删除；编辑时外部删除后保存。
- Assertions: 字段归一与上限；客户端 id 忽略；alias 全库唯一；冲突返回 current 且保留草稿；remove 幂等；not-found 提示并关闭 + reload；删除确认不可恢复；成功 toast 并保留搜索/排序。
- Required evidence: `PromptLibrarySection.handleSave/handleDeleteRow`、`promptLibraryStore`、`promptLibraryService` 各 mutation、`promptLibrary.test.ts`、`promptLibrarySettings.test.ts`（静态源码断言）。该静态断言本轮已运行并通过（scope 见 validation）；promptLibrary service/真实 UI 流程未执行。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-33 Prompt corrupt/unsupported read-only, quarantine, and reset

- Setup: 合法文件；坏 JSON；schema 非法；有效 `.bak`；无 `.bak`；version=2；>8MB；reset 备份。
- Action: 打开列表；尝试 New/Edit/Delete/Pin/Sync；执行 reset；重启再读。
- Assertions: JSON/schema 错误不部分信任；有 bak → recovered 可写；无 bak → quarantined readOnly；version 2 → readOnly 且 reset 也拒绝；>8MB 不整读、readOnly；reset 先备份空 v1；原子写无残留。
- Required evidence: `promptLibraryService.readRawFile/loadState/reset`、`PromptLibrarySection` readOnly gates、`promptLibrary.test.ts`。未执行。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-34 Prompt insertion, trigger, alias, and no execution

- Setup: Composer 空/非空 token、`;` trigger、alias 命中/不命中、无 alias 模板、服务不可用、插入时切换 selection。
- Action: 输入 `;`；搜索/选择；Enter/Tab 插入；查看 composer 文本与消息状态。
- Assertions: 只对 `;` 生效；alias 精确优先；插入当前 token 正文；不发送、不执行命令、不创建任务；recordUsage 失败不影响插入；关闭面板不写盘。
- Required evidence: `PromptLibraryPlugin`、`insertPromptLibraryAtToken`、`promptInputTriggers.test.ts`（输入层）本轮已运行并通过（scope 见 validation）；实际插入/发送 UI 流程未执行。
- Status: planned（source-reviewed；未执行）。

### SC-CAP-35 Prompt optional sync, secret warning, and restore

- Setup: 旧 Host 缺部分 sync 方法；已登录/未登录；unchanged；secret warning；revision 冲突；merge/replace；已知/伪造 backup；readOnly。
- Action: 打开同步入口；上传/取消 secret；preview/apply；restore；在 readOnly 时尝试。
- Assertions: 能力缺失隐藏入口；未登录不发网络；secret 未确认不外发且不显示值；unchanged 零网络；preview 不写；冲突不改本地；restore 只接受已知 backup 且先备当前；readOnly 拒绝写入。
- Required evidence: `PromptLibrarySection` syncSupported/各 handler、`promptLibraryService` 可选方法、`promptLibrarySync.test.ts`（服务层）。未执行。
- Status: planned（source-reviewed；未执行）。
