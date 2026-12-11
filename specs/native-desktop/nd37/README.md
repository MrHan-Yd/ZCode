# ND37 记忆、提示词库与使用偏好

**状态：已完成单窗口竖切（2026-12-11；真实 GitHub 同步网络矩阵、旧 Host 全矩阵、多窗口/手机/远端、macOS/Linux、模板内容 i18n 与 memory 编辑/批量未验收）。**
本文是 ND37 的实现规格，供后续实现步骤直接遵循；命名（文件、类型、方法、channel）在本轮冻结，下游不得改名。
依赖 ND06、ND13、ND31、ND33。归属：memory/prompt services/UI。

## 1. 范围与明确边界

本项只改原生应用（`apps/zcode-native`）。不修改 `packages/**`、`apps/zcode-cli`、经典客户端数据或生产配置，也不恢复已移除的服务。

### 1.1 本轮实现范围

1. **Memory 设置分区（`memory`）**：总开关、当前生效项目记忆目录、工作区/文件列表、只读正文预览、删除单个文件（二次确认）、inactive 旧根提示、刷新。
2. **Prompt library 设置分区（`promptLibrary`）**：列表、搜索、排序偏好持久化、置顶、创建/编辑/删除、客户端校验、删除确认、损坏只读与 `reset`、可选 GitHub 同步三对话框。
3. **Composer `;` 提示词插入**：候选异步取正文后替换当前 token，只填正文、不发送、不执行命令、不创建任务；成功后 best-effort `recordUsage` 并失效候选缓存。
4. **Memory 总开关偏好**：`AppSettings.MemoryEnabled`（默认 `false`）+ onboarding record best-effort 镜像。
5. **提示词排序偏好**：`ClientPreferences.PromptLibrarySortMode`（默认 `recentUsed`）。

### 1.2 固定服务位置

- Memory 与 prompt-library **固定使用窗口 base Host**（`hostManager.Channel()` 的本地 base 连接），与 ND31/ND35/ND36 的 capability 控制器同类；不接受 workspace 级目标参数，也不因激活远端 workspace 而改连远端 Host。
- 远端 workspace 激活时，Settings 的 Memory / Prompt library 仍读写**本机** profile 与 `appConfigDir`，绝不读取远端 home 或远端 `~/.zcode`。
- Memory 文件事实：Host `memory` 服务（内部 `getZCodeDataRootDir()/cli/memories/projects`；`ZCODE_DATA_BASE_DIR` 只覆盖 memory 的 CLI 根）。
- Prompt library 文件事实：Host `prompt-library` 服务（`{appConfigDir}/prompt-library.json`，v1 schema，原子私有写，损坏隔离/恢复，8MB 上限）。
- 同步元数据、gist 凭据与本地备份归 Host；原生只发命令、消费投影。

### 1.3 明确不实现（登记边界）

- **Memory 只有只读预览 + 删除单文件**：没有编辑、批量删除、迁移、复制/移动按钮、上传或“一键切换生效根”。
- **提示词只填正文**：不发送消息、不执行 `/` 命令、不建任务、不注入上下文引用、不自动应用附件。
- 不修改 `packages/**`；不新增第二套 memory/prompt 文件读取实现。
- 不把 Memory 开关做成第二状态源：onboarding record 只是 best-effort 镜像。
- 不在原生侧实现 prompt 模板内容 i18n（仓库不存在该数据）；UI 文案 key 的中英切换沿用 ND31 的 locale 投影。
- `;` 仍是唯一提示词 trigger；不新增多 trigger 配置。

### 1.4 与既有任务衔接

- **ND06**：数据根切换后，memory catalog 必须显示 Host 当前生效根；旧根只在 inactive notice 中出现。
- **ND13**：复用 `MentionController`、token 对账与 `pendingMention` 替换；本项只新增 `prompts` 候选来源与异步正文解析。
- **ND31**：`memory`/`promptLibrary` 从占位改为 `Implemented = true`；沿用 `SettingsController` 的偏好写入、分区记忆与 `AddSettingsAppliedListener`。
- **ND33**：同步配置的 GitHub 登录态/备份语义；prompt library 同步只消费 `config-sync` 的返回形状，不复用 ND33 的 UI 状态。
- **ND35/ND36**：沿用 capability 控制器的单飞 busy、generation 守卫、写后重读、`Close` 语义。

## 2. 唯一所有者与事件顺序

| 事实 | 唯一所有者 | 原生职责 |
| --- | --- | --- |
| `settings.memoryEnabled` | Host `setting` 服务（`AppSettings`） | 唯一权威；开关成功后本地投影只来自重读快照 |
| onboarding record 的 `memoryEnabled` | Host `onboarding-record` 服务 | best-effort 镜像；失败只 warn，不阻塞/回滚开关 |
| 记忆目录、`MEMORY.md`、`.md` 文件 | Host `memory` 服务 | 只读列表/正文；删除只发 `deleteProjectMemoryFile` |
| 记忆生效根与 inactive 根探测 | Host `memory` 服务 | 只消费 `describeProjectMemoryRoots`，不本地猜根 |
| 提示词 JSON、alias 唯一性、上限、损坏隔离 | Host `prompt-library` 服务 | 只发 CRUD/pin/recordUsage/reset；不写本地 JSON |
| 提示词同步元数据、gist、备份 | Host `prompt-library` 服务 | 只发六个同步命令；不保存 token/revision |
| 提示词排序偏好 | `ClientPreferences`（native userData 文件） | 经 `SettingsController.UpdatePreferences` 单写 |
| Memory 投影、catalog 代际、删除/预览 busy | `app.MemorySettingsController` | 唯一投影 owner |
| Prompt 投影、30s 缓存、写单飞、OpSeq、同步 phase | `app.PromptLibraryController` | 唯一投影 owner |
| 分区搜索/排序/表单草稿/对话框 | 原生 UI 局部状态 | 关闭设置或切分区即丢弃，不删除服务端数据 |

```text
原生 Settings UI（memory / promptLibrary / composer ;）
  │ 只读 Snapshot，只发控制器命令
  ▼
MemorySettingsController / PromptLibraryController
  │ enabled gate / 30s 缓存 / 单飞 busy / generation / OpSeq / Close
  ▼
transport（memory / prompt-library / onboarding-record / setting，均在 allowlist 内）
  ▼
窗口 base Host（本地 profile，不跟远端 workspace）
  ├─ memory：文件与根
  ├─ prompt-library：JSON、损坏恢复、同步元数据/备份
  ├─ onboarding-record：偏好镜像
  └─ setting：AppSettings.memoryEnabled
```

```mermaid
sequenceDiagram
  participant U as 原生 Memory UI
  participant M as MemorySettingsController
  participant S as SettingsController
  participant H as Host setting
  participant O as Host onboarding-record

  U->>M: SetEnabled(true)
  M->>S: Update({memoryEnabled:true})
  S->>H: setting.update
  H-->>S: void
  S->>H: setting.get（成功快照）
  H-->>S: AppSettings
  S-->>M: AddSettingsAppliedListener(AppSettings)
  M->>O: updateRecordPreferences({memoryEnabled:true})  %% best-effort
  O-->>M: void / error（失败只 warn）
  M-->>U: 清 pending，投影来自权威快照
```

规则：

- Memory 开关**不得**先本地翻转再写服务；关闭后立即清 catalog/selection/preview，且 UI 明确说明“记忆不参与注入”。
- onboarding 镜像失败不回滚设置、不改开关、不重试风暴；`Method not found` 时标记能力不可用并停止后续镜像。
- 任何异步结果写回前比对 generation/requestSeq/target；迟到结果丢弃。
- 写后重读：delete/reset/apply/restore 成功后重新 `list`，不以返回值拼第二份列表。

## 3. 协议表

所有调用沿用 classic 服务的 camelCase 方法名与单个对象参数；channel 名复用 `packages/shared/src/channels.ts`。

### 3.1 Memory（channel `memory`）

| 原生方法 | Host 方法 | 参数 | 返回 |
| --- | --- | --- | --- |
| `ListProjectMemories` | `listProjectMemories` | 无 | `[]ProjectMemoryWorkspaceSummary` |
| `DescribeProjectMemoryRoots` | `describeProjectMemoryRoots` | 无 | `ProjectMemoryRootsDescription` |
| `ReadProjectMemoryFile` | `readProjectMemoryFile` | `{workspaceId, fileName}` | `{content, updatedAt}` |
| `DeleteProjectMemoryFile` | `deleteProjectMemoryFile` | `{workspaceId, fileName}` | `void` |

返回形状：

```text
ProjectMemoryFileSummary      = { name, path, kind: "index"|"item", size, updatedAt }
ProjectMemoryWorkspaceSummary = { id, label, updatedAt, files: []ProjectMemoryFileSummary }
ProjectMemoryInactiveRootSummary = { rootId: "home"|"dataBaseDir", path, workspaceCount, fileCount }
ProjectMemoryRootsDescription = { activeRootPath, inactiveRoots: []ProjectMemoryInactiveRootSummary }
```

- 空目录/不存在 = 空列表，不是错误；`inactiveRoots` 只用于提示，不合并进列表。
- 预览失败原因（Host 错误码，原生映射为可读错误，不重试）：
  - `PROJECT_MEMORY_PREVIEW_LIMIT_EXCEEDED`：文件超过 5MB 预览上限；提示只读上限，不整份读取。
  - `PROJECT_MEMORY_FILE_CHANGED`：读取期间文件被替换/修改；提示失败并刷新 catalog。
  - 非法路径/非普通文件/symlink/路径逃逸由 Host 拒绝；原生不自行拼路径。
- 删除不可恢复；原生只做二次确认，确认后发一次删除，成功后重读。

### 3.2 Prompt library（channel `prompt-library`）

| 原生方法 | Host 方法 | 参数 | 返回 |
| --- | --- | --- | --- |
| `List` | `list` | 无 | `{items, warning, readOnly}` |
| `Get` | `get` | `{id}` | `PromptLibraryGetResult` |
| `Create` | `create` | `{title, content, tags, alias}` | `PromptLibraryMutationResult` |
| `Update` | `update` | `{id, title, content, tags, alias, expectedUpdatedAt?}` | `PromptLibraryMutationResult` |
| `Remove` | `remove` | `{id}` | `{ok:true}` / `{ok:false, reason, message?}` |
| `SetPinned` | `setPinned` | `{id, pinned}` | `PromptLibraryMutationResult` |
| `RecordUsage` | `recordUsage` | `{id}` | `void`（best-effort） |
| `Reset` | `reset` | 无 | `{ok:true}` / `{ok:false, reason, message?}` |

返回联合与失败 reason：

```text
PromptTemplateSummary = { id, title, contentPreview, tags, alias?, pinned, lastUsedAt?, createdAt, updatedAt }
PromptTemplate        = PromptTemplateSummary 的正文版（含 content，无 contentPreview）
PromptLibraryWarning  = { code: "corrupt-recovered"|"corrupt-quarantined"|"unsupported-version",
                          message, quarantinePath?, version? }
PromptLibraryGetResult =
  { ok:true, item: PromptTemplate }
  | { ok:false, reason: PromptLibraryFailureReason, message? }
PromptLibraryMutationResult =
  { ok:true, item: PromptTemplate }
  | { ok:false, reason, message?, current?: PromptTemplateSummary }
PromptLibraryFailureReason =
  "invalid-title" | "invalid-content" | "invalid-tags" | "invalid-alias" | "alias-conflict"
  | "too-many-items" | "not-found" | "conflict" | "unsupported-version" | "corrupt" | "io-error"
```

- `list` 的 `readOnly=true` 表示损坏隔离或未来版本；`warning` 同时给出恢复/隔离说明。
- 字段规则（Host 最终裁决，原生表单先做同样的客户端校验）：title 1–60；content 1–8000（保留首尾空白，CRLF 归 LF）；tags ≤5、单项 1–20；alias `[a-z0-9_-]{1,24}`、全库大小写不敏感唯一；最多 500 条；客户端 id 一律忽略，Host 生成 `pl_<uuid>`。
- `remove` 幂等：未知 id 也返回 `ok:true`。
- `update` 携带 `expectedUpdatedAt`；冲突返回 `{ok:false, reason:"conflict", current}`。
- `reset` 例外：`readOnly`（corrupt-quarantined / corrupt-recovered）时其余写操作拒绝，但 `reset` 仍可执行（先备份再写空 v1）；`unsupported-version` 时 `reset` 也返回 `{ok:false, reason:"unsupported-version"}`。

### 3.3 Prompt library 同步（可选能力）

| 原生方法 | Host 方法 | 参数 | 返回 |
| --- | --- | --- | --- |
| `GetSyncStatus` | `getSyncStatus` | 无 | `ConfigSyncStatus` |
| `UploadToGithub` | `uploadToGithub` | `{confirmSecretUpload?}` | `ConfigSyncResult<ConfigSyncUploadResult>` |
| `PreviewDownload` | `previewDownload` | 无 | `ConfigSyncResult<ConfigSyncDownloadPlan>` |
| `ApplyDownload` | `applyDownload` | `{strategy:"merge"|"replace", expectedRemoteRevision, confirmReplace?}` | `ConfigSyncResult<ConfigSyncDownloadResult>` |
| `ListSyncBackups` | `listSyncBackups` | 无 | `ConfigSyncBackupList` |
| `RestoreSyncBackup` | `restoreSyncBackup` | `{backupDir}` | `ConfigSyncResult<ConfigSyncRestoreResult>` |

原生只镜像 `packages/services/src/config-sync/types.ts` 的必要字段：

```text
ConfigSyncStatus        = { connected, scopeLabel?, gistIdShort?, gistUrl?, lastRemoteRevision?,
                            lastSyncedAt?, localItemCount, localFingerprint,
                            localChangedSinceLastSync, skippedLocalFiles, backupCount }
ConfigSyncSecretWarning = { fileName, line, pattern }   // 绝不含命中值
ConfigSyncError         = { code, message, secretWarnings? }
ConfigSyncResult<T>     = T | { status:"error", error:ConfigSyncError }
ConfigSyncDownloadPlan  = { status:"ok", remoteRevision, remoteUpdatedAt, gistIdShort, gistUrl,
                            entries:[{name, kind:"add"|"update"|"same"|"localOnly"}],
                            localChangedSinceLastSync, remoteSkipped }
ConfigSyncUploadResult  = { status:"ok"|"unchanged", gistIdShort, gistUrl, remoteRevision, itemCount }
ConfigSyncDownloadResult= { status:"ok"|"up_to_date", applied:{added,updated,removed,kept},
                            remoteRevision, backupDir? }
ConfigSyncBackupList    = { backupRoot, backups:[{backupDir, createdAt, itemCount}] }
ConfigSyncRestoreResult = { status:"ok", backupDir, safetyBackupDir, itemCount }
```

- 同步失败 code 闭集：`not_authenticated | unauthorized | insufficient_scope | not_found | rate_limited | network | timeout | remote_invalid | too_large | local_invalid | conflict | busy | secret_warning | unknown`。
- `secret_warning` 必须返回 `secretWarnings`；原生只展示文件名/行号/规则名，不显示命中值，未确认前不再发上传。
- `readOnly` 库的 upload/preview/apply 由 Host 返回 `local_invalid`，原生不本地短路成成功。

### 3.4 Onboarding 镜像（channel `onboarding-record`）

| 原生方法 | Host 方法 | 参数 | 返回 |
| --- | --- | --- | --- |
| `UpdateRecordPreferences` | `updateRecordPreferences` | `{memoryEnabled}` | `void` |

- 仅在 `setting.update` 成功且重读快照确认 `memoryEnabled` 后调用一次；失败只 `warn`，不重试。
- 当前用户无 record 条目时 Host 幂等忽略；原生不得自行创建 record。

### 3.5 Method not found 降级

新增 `contracts.IsServiceMethodUnavailable(err error) bool`（`contracts/service_errors.go`）：

- 判定 `BridgeError.Kind == ErrorKindService && Code == ProtocolErrorMethodNotFound`，或 `Code == -32601`，或（兼容旧包装）消息包含 `Method not found`。
- 用途：
  - `onboarding-record.updateRecordPreferences` 缺失：标记 `OnboardingMirrorUnavailable=true`，后续开关不再请求镜像，仍保持设置写入成功。
  - prompt-library 同步方法缺失：`PromptLibraryController.SyncSupported=false`，隐藏全部同步入口，而不是报错。
  - memory 服务整体缺失：分区显示不可用，不伪造空列表为“没有记忆”。

## 4. 状态机与事件顺序

### 4.1 MemorySettingsController

投影字段：`Enabled`、`PendingEnabled *bool`、`Loaded/Loading`、`Workspaces`、`SelectedWorkspaceID`、`Roots`、`CatalogError`、`Error`、`Busy`、`Preview{workspaceId,fileName,content,updatedAt,loading,error}`。

- **enabled gate**：只有 `Enabled == true` 才 `ListProjectMemories`；`false` 时立即清空 `Workspaces`/`SelectedWorkspaceID`/`Roots`/`Preview`、递增 generation、丢弃在途结果。`Enabled` 只来自 `SettingsSnapshot.Settings.MemoryEnabled`。
- **list + roots 主辅关系**：一次 `Refresh` 用同一个 requestSeq：
  1. `listProjectMemories` 是主结果：成功→替换 `Workspaces`，必要时把选择修正到第一个 workspace；失败→保留上次成功列表，写 `CatalogError`。
  2. `describeProjectMemoryRoots` 是辅助信息：在 list 成功/失败后独立发起；成功→写 `Roots`；失败→只清 `Roots` 并 `warn`，**不得**把主列表置错。
  3. 两者返回时都必须 `requestSeq == 当前值` 才写回。
- **选择**：切 workspace 只改 UI 局部状态并清 preview；不发起写盘。
- **预览（busy/generation）**：`Preview(workspaceId,fileName)` 要求已选中 workspace，否则返回显式错误（不发送空 id）。busy 键 `memory:read:<workspaceId>:<fileName>`；写回前比对 generation + 当前选择；成功后保存正文；`PROJECT_MEMORY_FILE_CHANGED` → 错误 + 自动 `Refresh`；`PROJECT_MEMORY_PREVIEW_LIMIT_EXCEEDED` → 只读上限错误。
- **删除（busy/generation/重读）**：`Delete(workspaceId,fileName)` 只由 UI 二次确认后调用。busy 键 `memory:delete:<fileName>`；成功后清同文件 preview → `Refresh`（重读 catalog）；若原选择已不存在则回落到第一个 workspace；失败保留列表并写 `Error`，不本地移除行。
- **SetEnabled 顺序**（唯一写入口）：
  1. 若 `PendingEnabled != nil` 或 Settings 正在 `Saving`，忽略重复点击。
  2. 设 `PendingEnabled=&next`，UI 显示“保存中”，**不**先翻转 `Enabled`。
  3. 调 `SettingsController.Update({"memoryEnabled": next})`（走 ND31 的保存 → Host 重读 → 成功快照监听）。调用被拒（未加载/正在保存）→ 清 pending、写错误、保持旧 `Enabled`。
  4. `AddSettingsAppliedListener` 收到新 `AppSettings`：若 `PendingEnabled != nil` 且 `Settings.MemoryEnabled == *PendingEnabled`，更新 `Enabled`，然后：
     - 若 `next == true`：`EnsureLoaded()`；
     - 若 `next == false`：清 catalog/selection/preview；
     - 异步调用 `UpdateRecordPreferences({memoryEnabled: next})`（best-effort，失败 warn；`Method not found` 后不再调用）；
     - 最后清 `PendingEnabled`。
  5. settings 写失败（`OperationError`/`SyncError` 且未落盘）：保持旧 `Enabled`，写可见错误，清 pending，不触发镜像、不改变 catalog。
- `Close`：递增 generation、取消在途、等待 worker；关闭后的结果全部丢弃。

### 4.2 PromptLibraryController

投影字段：`Items`、`Loaded/Loading/LoadedAt`、`Error`、`Warning`、`ReadOnly`、`Busy`、`RequestSeq`、`OpSeq`、`LastOp`、`Conflict *PromptTemplateSummary`、`Sync` 子投影。

- **30s 缓存 / force / requestSeq**：
  - `EnsureLoaded(force bool)`：`!force && Loaded && LoadedAt != nil && now-LoadedAt < 30s` → 不发 RPC。
  - 否则 `RequestSeq++`、`Loading=true`、清 `Error`；`list()` 返回时只有 `RequestSeq == 当前` 才写回 `Items/Warning/ReadOnly/LoadedAt`。
  - 失败保留上次成功列表（若有），只写 `Error`；不把 `Loaded` 置 false。
  - 首次成功后探测同步能力（见 4.3）。
- **排序**：控制器保存服务端返回的 canonical items；`Snapshot` 时按 `ClientPreferences.PromptLibrarySortMode` 调用 `contracts.SortPromptTemplates(items, mode)`：
  - pinned 恒优先；
  - `recentUsed`：`lastUsedAt` 降序，未使用在后；
  - `recentUpdated`：`updatedAt` 降序；
  - `name`：title 本地化比较；
  - 一律以 id 兜底，保证稳定。
- **搜索**：UI/投影层用 `contracts.ScorePromptTemplate` / `FilterPromptTemplates`（见 4.4），不发服务端搜索、不改持久排序。alias 精确匹配优先，其次 title 前缀/子串、tags、contentPreview；同分 pinned 优先、再 `lastUsedAt` 降序。
- **写单飞与 OpSeq/LastOp**：`Busy != ""` 时新写操作直接忽略（不排队）。每个写操作：
  1. `Busy = "prompt:<create|update|remove|pin|reset>:<id?>"`，`OpSeq++`，`LastOp = {kind, id, seq}`；
  2. 发起 RPC；
  3. 返回时若 `OpSeq != seq` 或已 `Close` → 丢弃；否则应用结果并清 `Busy/LastOp`。
  - create/update 成功：用返回 item 的摘要 upsert，并保持当前排序/搜索；
  - 失败：保留表单草稿，暴露 `reason`（alias-conflict/invalid-* 用客户端文案，其余用 message/reason）；
  - update 冲突：`Current = result.current`，UI 显示“已被修改”，**不**清空草稿、不覆盖本地；
  - remove 成功：从列表剔除；幂等失败按 reason 处理；
  - setPinned 成功才 upsert，不做乐观翻转；
  - reset 成功：清 `Warning/ReadOnly`，`EnsureLoaded(true)`。
- **readOnly**：`ReadOnly=true` 时 Create/Update/Remove/SetPinned/同步写全部禁用；`Reset` 是唯一例外：
  - warning `corrupt-quarantined` / `corrupt-recovered`：允许 `reset`（先备份再写空 v1）；
  - warning `unsupported-version`：`reset` 也禁用并显示原因。
- **Fetch(id, purpose)**：`PromptFetchPurpose` 二值 `PromptFetchDetail` / `PromptFetchInsert`。
  - `PromptFetchDetail`：编辑器打开前取值；`not-found` → 提示“已删除”、关闭编辑器、`EnsureLoaded(true)`；其他失败保留列表并 toast。
  - `PromptFetchInsert`：composer 选择后取正文；失败不插入、不发送、不 recordUsage。
  - Fetch 结果带独立序号；编辑器关闭/切 scope/新 Fetch 后，旧结果丢弃。
- **recordUsage 本地排序**：先本地把该条 `lastUsedAt=now` 并立即重排（插入面板/设置页排序即时可见），再 best-effort `recordUsage`；RPC 失败只 warn，不影响插入。
- **Close**：取消 ctx、`RequestSeq++`、`OpSeq++`、清 `Busy/LastOp/Preview 类临时态`，等待 workers。

### 4.3 同步子状态机

`Sync{Supported, Status, Phase, DownloadPlan, SecretWarnings, RestoreBackups, Error}`，`Phase ∈ {idle, uploading, previewing, applying, restoring}`；`Busy = Phase != idle`。

- **能力探测**：首次 `list` 成功后调用 `GetSyncStatus()`。
  - 成功 → `Supported=true`，写 `Status`；
  - `IsServiceMethodUnavailable` → `Supported=false`（隐藏上传/下载/恢复/状态行）；
  - 其他错误 → `Supported=true` 但 `Status` 为空并显示状态错误（重试入口）。
- **上传**：`UploadToGithub(false)`：
  - error.code `secret_warning` → 保存 `SecretWarnings`，停止（未上传）；UI 弹确认框；
  - 取消确认 → 清 `SecretWarnings`，不发第二次请求；
  - 确认 → `UploadToGithub(true)`；`unchanged` 显示“无变化”、`ok` 显示已上传（条数用本地 items 数）；成功后刷新 `Status`；
  - 其他错误 code 按本地化文案 toast；`busy` 静默。
- **下载**：`PreviewDownload()` 只读取并保存 `DownloadPlan`（不写盘）；`ApplyDownload(strategy)` 以 `plan.remoteRevision` 作 `expectedRemoteRevision`，`replace` 时 `confirmReplace=true`；`conflict` 不改本地、保留 plan，要求重新 preview；成功/`up_to_date` 后清 plan、`EnsureLoaded(true)` 并刷新 `Status`。
- **恢复**：`ListSyncBackups()` 为空 → 提示无备份，不打开对话框；有备份才保存 `RestoreBackups`；`RestoreSyncBackup(backupDir)` 只接受列表中的已知目录，成功后清 `RestoreBackups`、`EnsureLoaded(true)`、刷新 `Status`。还原前 Host 自动安全备份当前状态，原生不自行复制。
- `readOnly` 时不展示可用同步操作（只显示禁用说明）；Host 侧仍会以 `local_invalid` 拒绝。

### 4.4 纯函数合同（建议放 `contracts/prompt_library.go`）

```text
ComparePromptTemplates(left,right,mode) int      // 与 @zcode/shared 一致
SortPromptTemplates([]summary, mode) []summary
NormalizePromptSearchText(string) string          // NFKC + lower
ScorePromptTemplate(summary, query) (int, bool)   // alias 0 / title 前缀 / title 子串 / tag / preview
FilterPromptTemplates([]summary, query) []summary // 有 query 时按分数排序
CandidateFromPrompt(summary) MentionCandidate     // 见 5.3
```

`Create/Update/Remove/SetPinned` 在原生侧不做服务端语义重算；客户端校验只用于表单即时反馈与禁用保存。

## 5. UI 映射

复用 `settingsLabel`、`settingsButton`、`settingsNamedButton`、`controls.TextInput`、`controls.TextArea`、`capabilityCard`、`capabilityDialog`、`capabilitySectionHeader`；不引入富文本、远程图片或新的设计 token。

### 5.1 Memory 分区（`ui/workbench/settings_memory.go`）

- 顶部开关：`MemoryEnabled` 绑定权威投影；保存中禁用并显示“保存中”；失败显示错误。
- 开关关闭时：不渲染 catalog 区，显示固定说明“记忆未启用，不会参与上下文注入”，且**不得**显示任何“已参与注入/已生效”措辞。
- 启用后：
  - workspace 选择（`PluginScopeMenu` 等价控件：仅 workspace，无 user 项）；
  - 文件数、搜索框、刷新；
  - 文件行：名称、更新时间、预览入口；删除按钮仅在悬停/聚焦显示，`deletingFileName` 期间禁用该行；
  - 预览对话框只读：正文、更新时间；`FILE_CHANGED` 提示关闭并刷新；`PREVIEW_LIMIT_EXCEEDED` 提示上限；
  - 删除确认：destructive，文案含文件名；取消不删除；成功后列表来自重读；
  - inactive roots：仅提示卡（路径、workspace 数、文件数、复制指引），**不提供迁移按钮**，不合并进列表；
  - 空态：无记忆文件时显示空态而非错误。
- 分区不可用（Host 无 memory）时显示“记忆服务不可用”，不显示假空列表。

### 5.2 Prompt library 分区（`ui/workbench/settings_prompt_library*.go`）

- 列表态：
  - 标题/说明；`New` 按钮（readOnly 禁用）；同步入口仅在 `Sync.Supported` 时显示上传/下载/恢复（readOnly 或 sync busy 禁用）；
  - 搜索框；排序选择（recentUsed / recentUpdated / name）→ `SetSortMode` 经 `SettingsController.UpdatePreferences` 持久化；切换立即生效且不请求服务端；
  - pinned 分组 + 全部（未 pinned）分组；搜索时单列搜索结果；
  - 行：置顶按钮（成功才翻转）、title、alias（`;alias`）、contentPreview、tags（最多 3 + “+n”）、最近使用/从未使用；编辑入口；删除按钮（readOnly 禁用）；
  - 状态提示：warning 条（corrupt-recovered/quarantined/unsupported-version）+ `Rebuild` 按钮；readOnly 说明；加载失败错误 + Retry。
- 编辑器态（`settings_prompt_library_form.go`）：
  - title（0–60 计数）、content（0–8000 计数，保留原文）、tags（Enter/逗号提交、Backspace 删除、≤5、单项 ≤20、重复忽略）、alias（`[A-Za-z0-9_-]*`，提交时 lower，≤24，全库大小写不敏感查重）；
  - 未提交的非空 tagInput 在保存时一并提交；
  - `Cmd/Ctrl+S` 保存；提交时聚焦第一个错误字段；
  - dirty 时离开编辑器（返回列表/切分区/关闭设置）先弹“放弃未保存修改”确认；确认前不写盘；native 不需要 `beforeunload`；
  - 删除（编辑已有项）同样二次确认；`not-found` → 提示已删除 + 关闭 + 强制 reload；
  - 保存成功保留搜索与排序；若新记录不匹配当前搜索，清空搜索并滚到该行。
- 同步三对话框（`settings_prompt_library_sync.go`）：
  1. Secret warning：列 fileName/line/pattern，绝不显示命中值；取消 = 不上传；
  2. Download plan：展示 add/update/same/localOnly、remote revision、`localChangedSinceLastSync` 风险；merge/replace 选择，replace 需显式确认；
  3. Restore backups：列已知备份目录/时间/条数；只提交 `backupDir`。
- 关闭设置或切分区：重置分区局部状态（搜索、排序视图值不重置偏好本身、编辑器草稿、三个对话框），不删除服务端数据。

### 5.3 Composer `;`（`ui/workbench/mention.go`、`draft.go`、`app/mention*.go`）

- `app/mention_catalog.go` 新增 `SetPromptLibrary(*PromptLibraryController)`；`MentionCategoryPrompts` 从 prompt 列表摘要生成候选：
  - `contracts.CandidateFromPrompt(summary)`：`ID="prompt:"+id`、`Label=title`、`Description=alias/contentPreview`、`Value=id`、`Markdown=""`（正文由 Fetch 补）、`Keywords=[title,alias,tags]`、`Source="prompt-library"`。
- 触发与插入：
  1. 用户输入/选择 `;`，`MentionController` 查询 prompts 分组（控制器需已 `EnsureLoaded(false)`；30s 缓存生效）；
  2. 用户选中候选后，`workbench` 捕获 token 快照（scope key、tokenStart/tokenEnd、tokenText、caret），调用 `PromptLibrary.Fetch(id, PromptFetchInsert)`；
  3. 正文返回后校验：scope 未变、当前文本对应区间仍等于 tokenText、光标仍在 token 内；不匹配则丢弃（不覆盖新输入）；
  4. 生成 `pendingMention`：
     - `replacement = content`；
     - 若 token 前一个字符不是空白，前置一个空格；若 content 不以空白结尾且 token 后一个字符不是空白，追加一个尾随空格；caret 置于替换文本之后；
  5. 下一帧 `applyMentionPending` 只替换 token；**不**发消息、不执行命令、不建任务、不添加结构化引用（prompts 无 reference）；
  6. 替换成功后调用 `RecordUsage(id)`（本地排序即时，RPC best-effort）并 `Mentions.InvalidateAll()` 使 prompts 候选按 `lastUsedAt` 重新发现。
- 插入失败（Fetch 失败/正文空/token 失效）：保持草稿原样，面板可关闭；不写盘、不 recordUsage。
- `+` 工具栏的“提示词 ;”入口继续只插入 `;` 触发符，由下一帧重新解析 token。

## 6. 偏好与持久化

### 6.1 AppSettings.MemoryEnabled

- `contracts/settings.go` 的 `AppSettings` 增加 `MemoryEnabled bool \`json:"memoryEnabled"\``；`DefaultAppSettings()` 必须为 `false`（默认不启用记忆）。
- 不参与 `Validate` 的范围校验（布尔天然合法）；未知字段兼容策略不变。
- 写入只走 `SettingsController.Update({"memoryEnabled": next})`（`settings_client.Update` 的 patch），不直接改 `ClientPreferences`。
- 关闭状态是本轮默认；首次开启后才加载 catalog。

### 6.2 ClientPreferences.PromptLibrarySortMode

- `contracts/settings_preferences.go` 增加 `PromptLibrarySortMode string \`json:"promptLibrarySortMode"\``。
- `DefaultClientPreferences()` 为 `"recentUsed"`。
- 新增 `ResolvePromptLibrarySortMode(raw string) string`：`recentUsed|recentUpdated|name` 原样返回，其余（含空串/旧文件缺失）回落 `recentUsed`；在 `UnmarshalJSON` 中归一后再 `Validate`。
- `Validate` 只接受三个值；非法文件按既有偏好错误处理，不静默丢弃其他偏好。
- 切换排序只调 `SettingsController.UpdatePreferences(prefs)` 一次单写；不进入提示词 JSON，不影响 composer 面板（面板固定 `recentUsed`）。

### 6.3 onboarding 镜像

- 镜像字段仅 `{memoryEnabled}`；不镜像排序偏好、不写其他偏好。
- 顺序固定：设置写入成功 → 权威快照确认 → 镜像；镜像失败只 `warn`，不阻塞开关、不回滚、不在 UI 报错。
- `Method not found` 后标记不可用并停止请求；下次启动可重新探测。

## 7. 验收映射（SC-CAP-28..35 与 ND37）

每条都必须能落到原生 Go 测试或 headless workbench 断言，禁止只写“人工确认”。

| 场景 | 原生可测试断言 |
| --- | --- |
| SC-CAP-28 总开关、桌面 gate、双写顺序 | fake settings 记录 `Update` 先于 onboarding 调用；settings 失败时 onboarding 调用次数为 0；开启前 list 调用 0 次；关闭后 `Workspaces/Selected/Roots/Preview` 全空且 generation 递增；非桌面/不可用态不渲染 catalog；远端 workspace identity 下仍连 base Host（transport 目标无 remote 参数）。 |
| SC-CAP-29 生效根、catalog、inactive 提示 | list 结果只来自 active root；`describeProjectMemoryRoots` 失败不影响列表且 `Roots=nil`；`inactiveRoots` 只进入提示投影、不进入 `Workspaces`；空目录/不存在返回空列表且 `CatalogError=""`；旧根与 active 根相同时 Host 去重（原生只消费）；无“迁移”动作。 |
| SC-CAP-30 读取/删除确认/路径守卫/索引清理 | 未选 workspace 时 `Preview` 返回显式错误且不调用 RPC；`FILE_CHANGED` → 错误 + 重读；`PREVIEW_LIMIT_EXCEEDED` → 上限错误且无正文；删除必须显式确认（headless 点击取消无 RPC）；删除成功 → 重读一次；删除失败 → 行仍在；删除 `MEMORY.md` 与普通文件的差异由 Host 处理，原生不额外发索引写。 |
| SC-CAP-31 列表/搜索/排序/置顶/使用排序 | 30s 内二次 `EnsureLoaded(false)` 只发 1 次 list；`force` 必发；迟到 list 结果（seq 不匹配）不回写；pinned 恒在前；三种 mode 的排序稳定且 id 兜底；alias 精确命中排第一；搜索不改偏好；`RecordUsage` 立即改变本地顺序且 RPC 失败不影响插入。 |
| SC-CAP-32 CRUD/alias 冲突/上限/旧编辑器 | 客户端校验拒绝空 title、超长、非法 alias、重复 alias（大小写不敏感）、超 5 tags；保存成功 upsert；`conflict` 写入 `Current` 且草稿保留；`not-found` 关闭编辑器并强制 reload；`remove` 幂等；删除确认取消无 RPC；500/501 条由 Host 拒绝并原样显示 reason。 |
| SC-CAP-33 corrupt/unsupported/只读/reset | list 的 `readOnly/warning` 正确投影；readOnly 时 New/Edit/Delete/Pin/同步入口禁用（断言命令不可达）；corrupt-quarantined 下 `reset` 可调用且成功后重读；unsupported-version 下 `reset` 被禁用/返回失败；warning 清空后恢复可写。 |
| SC-CAP-34 插入/trigger/alias/不执行 | `;` 只产生 prompts 候选；选择后先 `Fetch(insert)` 再替换 token；正文为空/Fetch 失败不替换；替换后 `SendDraft` 调用次数为 0、无命令提交、无新 task；recordUsage 在成功后调用 1 次；关闭面板不写草稿以外的任何状态。 |
| SC-CAP-35 可选同步/secret/restore | 六个同步方法缺失（Method not found）时 `Sync.Supported=false` 且无上传/下载/恢复入口；未登录返回 `not_authenticated` 不发网络（fake 断言）；`secret_warning` 首次上传后停止且 `SecretWarnings` 不含值；取消确认无第二次上传；`preview` 不写盘、不重读 items；`apply` 使用 plan 的 revision，`conflict` 不改 items；restore 只接受列表内 `backupDir`；readOnly 时写操作入口禁用。 |

ND37 四条验收（reconstruction-tasks 原文）逐条映射：

| ND37 验收 | 原生断言 |
| --- | --- |
| A1 数据根变化、无文件/旧根 | 切换 dataBaseDir 后重开分区只显示新根；无 projects 目录 = 空列表；旧根只出现在 inactive notice，计数/路径来自 Host，无迁移按钮。 |
| A2 读取失败 | `FILE_CHANGED`/`PREVIEW_LIMIT_EXCEEDED`/非法路径都保留列表并显示错误；不把失败当空正文。 |
| A3 同步/取消 | secret 取消后无上传；download 取消不写盘；restore 取消不改本地；busy 时只静默不并发。 |
| A4 模板插入只填不发；未启用 memory 不得宣称注入 | 插入路径断言无发送/执行；`Enabled=false` 时 catalog 不加载、UI 文案不含“已参与注入/已生效”。 |

## 8. 测试分层与门禁

先补测试再实现；所有测试必须能在无真实 Host 的 fake gateway 下运行。

### 8.1 contracts

- `memory.go`：DTO 严格解码（空 workspaceId/fileName 拒绝、未知 kind 拒绝）；roots 描述解码；错误码映射辅助。
- `prompt_library.go`：summary/template/warning/readOnly 解码；failure reason 闭集；`ComparePromptTemplates` 三模式 + pinned + id 兜底；`FilterPromptTemplates` alias 精确优先；`CandidateFromPrompt` 字段与 `Validate`。
- `prompt_library_sync.go`：secret warning 不含值；plan/result/backup/status 严格解码；`ConfigSyncResult` 判别。
- `service_errors.go`：`IsServiceMethodUnavailable` 对 `-32601`、service kind、消息回退、普通错误四种输入。
- `mention_catalog.go`：prompts 分组候选生成、`InsertionText` 使用正文（Markdown）语义。
- `settings_navigation.go`：`memory`/`promptLibrary` 置 `Implemented=true`，其余不变。

### 8.2 transport

- `memory_client.go`：方法名/参数形状/返回解码/错误包装；`list/describe` 无参数；read/delete 单对象。
- `prompt_library_client.go`：八个核心方法名与参数；ok 联合与 reason 解码；`recordUsage` void ACK；`reset` 结果。
- `onboarding_client.go`：`updateRecordPreferences` 参数 `{memoryEnabled}`；void ACK。
- `allowlist.go`：新增 `memory`、`prompt-library`、`onboarding-record`；默认 allowlist 包含三者。
- 客户端测试用 fake channel 断言未把 workspace/remote 参数混入。

### 8.3 app

- Memory：enabled gate、list+roots 主辅、requestSeq 丢弃、preview/delete busy/generation、删除后重读、选择回落、`SetEnabled` 顺序（Update → applied listener → onboarding → 清 pending）、settings 失败保留旧值、onboarding 失败不影响、`Method not found` 后停止镜像、`Close` 等待 worker。
- Prompt：30s 缓存/force/requestSeq、写单飞、OpSeq/LastOp 丢弃、Fetch detail/insert 与 not-found、readOnly 写门禁、reset 例外与 unsupported 拒绝、冲突 `Current`、recordUsage 本地排序、sync 能力探测/secret/plan/apply/restore/busy、`Close`。
- Mention：`InvalidateAll` 使 prompts 查询 stale；插入成功后缓存失效。

### 8.4 ui/workbench（headless `ui.Tester`）

- Memory：开关保存中/失败、关闭说明、catalog 空态/加载/错误、workspace 切换、搜索、预览只读、删除取消/确认、inactive notice、刷新。
- Prompt：列表分组与排序、搜索空态、pin 成功/失败、编辑器校验与 dirty 离开确认、删除确认、readOnly/warning/Rebuild、同步三对话框、Secret warning 取消/确认。
- Composer：`;` 候选、选择后异步正文替换、token 失效丢弃、无发送、recordUsage、缓存失效。

### 8.5 必需门禁

```text
pnpm native:build
pnpm native:vet
pnpm native:test
pnpm native:fmt-check
pnpm typecheck
pnpm lint
pnpm architecture:check --changed
```

- 涉及 `packages/**` 的任何 typecheck/lint 改动都不属于本项；若门禁暴露既有失败，如实记录，不写成通过。
- 收尾 `git status --porcelain -uall`，确认没有临时脚本、截图或日志。

## 9. 交付文件清单

下游按此清单与命名实现，不得改名：

**contracts**

- `contracts/memory.go`：`ProjectMemoryFileSummary`、`ProjectMemoryWorkspaceSummary`、`ProjectMemoryInactiveRootSummary`、`ProjectMemoryRootsDescription`、错误码常量与映射。
- `contracts/prompt_library.go`：`PromptTemplate`、`PromptTemplateSummary`、`PromptTemplateInput`、`PromptLibraryWarning`、`PromptLibraryFailureReason`、`PromptLibraryListResult`、`Get/Mutation/Remove/Reset` 联合、`PromptFetchPurpose`、排序/搜索纯函数。
- `contracts/prompt_library_sync.go`：`ConfigSyncStatus`、`ConfigSyncSecretWarning`、`ConfigSyncError(Code)`、`ConfigSyncResult[T]` 等价 struct、upload/download/backup/restore DTO。
- `contracts/service_errors.go`：`IsServiceMethodUnavailable(error) bool`。
- `contracts/mention_catalog.go`：新增 `CandidateFromPrompt(PromptTemplateSummary) MentionCandidate`（prompts 分组插入正文）。
- `contracts/settings.go`：`AppSettings.MemoryEnabled` + 默认 false。
- `contracts/settings_preferences.go`：`ClientPreferences.PromptLibrarySortMode` + `ResolvePromptLibrarySortMode` + 默认 `recentUsed`。
- `contracts/settings_navigation.go`：`memory`、`promptLibrary` 的 `Implemented=true`。

**ports**

- `ports/memory.go`：`MemoryGateway`（四个方法；base Host，无 workspace target）。
- `ports/prompt_library.go`：`PromptLibraryGateway`（八个核心方法 + 六个同步方法；同步缺失以 RPC 错误表达）。
- `ports/onboarding_record.go`：`OnboardingRecordGateway.UpdateRecordPreferences(ctx, memoryEnabled bool)`。

**transport**

- `transport/memory_client.go`：channel `memory`。
- `transport/prompt_library_client.go`：channel `prompt-library`。
- `transport/onboarding_client.go`：channel `onboarding-record`。
- `transport/allowlist.go`：`ChannelMemory = "memory"`、`ChannelPromptLibrary = "prompt-library"`、`ChannelOnboardingRecord = "onboarding-record"` 并入 `DefaultAllowlist()`。

**app**

- `app/memory_settings.go`：`MemorySettingsSnapshot`、`MemorySettingsController`（enabled gate、catalog、preview 状态、Close）。
- `app/memory_settings_ops.go`：`Refresh/SelectWorkspace/Preview/Delete/SetEnabled` 与 generation/busy 写回。
- `app/prompt_library.go`：`PromptLibrarySnapshot`、控制器骨架、`EnsureLoaded`、`Close`。
- `app/prompt_library_ops.go`：`Create/Update/Remove/SetPinned/RecordUsage/Reset/Fetch`、OpSeq/LastOp、冲突 `Current`。
- `app/prompt_library_sync.go`：同步能力探测、`Phase`、`Upload/PreviewDownload/ApplyDownload/ListBackups/RestoreBackup`。
- `app/mention.go`：新增 `InvalidateAll()`（所有 prompts 查询 stale + version++）。
- `app/mention_catalog.go`：新增 `SetPromptLibrary(...)`，`MentionCategoryPrompts` 返回 prompt 候选。
- `app/settings.go`：新增 `AddSettingsAppliedListener(func(contracts.AppSettings))`（与既有 `SetSettingsHook` 并存，多消费者；成功重读后按注册顺序调用）。

**ui/workbench**

- `ui/workbench/settings_memory.go`：memory 分区（开关/说明/选择/列表/预览/删除确认/inactive notice/刷新）。
- `ui/workbench/settings_prompt_library.go`：列表、搜索、排序、pin、删除入口、warning/readOnly。
- `ui/workbench/settings_prompt_library_form.go`：编辑器与客户端校验、dirty 离开确认。
- `ui/workbench/settings_prompt_library_sync.go`：状态行与三个同步对话框。
- `ui/workbench/settings.go`：`settingsViewState` 增加 `memory`、`promptLibrary` 局部状态与重置/分发。
- `ui/workbench/deps.go`：`Memory *app.MemorySettingsController`、`PromptLibrary *app.PromptLibraryController`。
- `ui/workbench/mention.go`：prompts 候选的异步 Fetch + token 快照校验 + 替换/空格规则。
- `ui/workbench/draft.go`：`;` 插入后不触发发送；recordUsage/失效缓存接线。

**cmd/zcode-native**

- `cmd/zcode-native/workbench.go`：装配 Memory/PromptLibrary 控制器、注入 Deps、`capabilities`/mention 变更 hook 接线。
- `cmd/zcode-native/workbench_memory_prompts.go`：新装配函数（无 Host 时构造但 `view*` 为 nil；同步能力探测失败不影响分区基本功能）。
- `cmd/zcode-native/workbench_runtime_close.go`：在 ND36 之后统一 `Close` memory/promptLibrary。

**测试（最少）**

- `contracts/memory_test.go`、`contracts/prompt_library_test.go`、`contracts/prompt_library_sync_test.go`、`contracts/service_errors_test.go`、`contracts/mention_catalog_test.go`（补充 `CandidateFromPrompt`）。
- `transport/memory_client_test.go`、`transport/prompt_library_client_test.go`、`transport/onboarding_client_test.go`、`transport/allowlist_test.go`（补充）。
- `app/memory_settings_test.go`、`app/prompt_library_test.go`、`app/prompt_library_sync_test.go`、`app/mention_test.go`（补充 `InvalidateAll`）。
- `ui/workbench/settings_memory_test.go`、`ui/workbench/settings_prompt_library_test.go`、`ui/workbench/mention_test.go`（补充 prompts 插入）。

## 10. 延后与未验收

- 真实 GitHub gist 网络矩阵（登录/未登录/限流/超时/远端非法/过大/冲突/merge/replace）不在本轮验收；只用 fake gateway 覆盖状态机。
- 旧 Host 的全矩阵未验收：本轮只覆盖 `Method not found` 的同步与 onboarding 降级；其他旧 Host 缺失方法不逐一探测。
- 多窗口广播、手机远控、远端 workspace 激活下的 Settings 读写矩阵未验收。
- macOS/Linux 专项（路径大小写、文件锁、通知）未验收。
- 提示词模板内容 i18n 不存在，不做；`promptLibraryI18n` 只覆盖 UI 文案的 zh/en key 一致性。
- Memory 编辑、批量删除、迁移/复制按钮、回收站、非桌面 localOnly 的真实设备矩阵未验收（native 桌面恒可用，保留不可用分支用于测试注入）。
- Composer 浮动面板/图标视觉、`;` 多 trigger 配置、提示词内容中的图片/附件不纳入本轮。

## 11. 交付证据（2026-12-11）

### 11.1 实际交付文件

除本规格外，改动全部位于 `apps/zcode-native/**`；未修改 `packages/**`、`apps/zcode-cli`。验证时 `git status --porcelain -uall` 共 68 项，均落在声明的 `apps/zcode-native/**` 与本规格。

**contracts（新增）**

- `internal/contracts/memory.go`、`memory_test.go`：项目记忆 DTO、根描述与错误码映射。
- `internal/contracts/prompt_library.go`、`prompt_library_validation.go`、`prompt_library_test.go`：提示词 DTO、失败 reason、客户端校验；NFKC 搜索/排序移出到独立包，`contracts` 仅依赖标准库。
- `internal/contracts/prompt_library_sync.go`、`prompt_library_sync_test.go`：同步状态/计划/结果/备份 DTO 与判别解码。
- `internal/contracts/service_errors.go`、`service_errors_test.go`：`IsServiceMethodUnavailable`（service kind、`-32601`、消息回退）。

**contracts（修改）**

- `settings.go`：`AppSettings.MemoryEnabled`，默认 `false`。
- `settings_preferences.go`：`ClientPreferences.PromptLibrarySortMode` 与 `ResolvePromptLibrarySortMode`，默认 `recentUsed`。
- `settings_navigation.go`：`memory`、`promptLibrary` 置 `Implemented=true`。
- `mention_catalog.go`、`mention_catalog_test.go`：`CandidateFromPrompt` 与 prompts 分组候选。
- `settings_test.go`、`settings_validation_test.go`：新增字段/归一化覆盖。

**搜索纯函数（新增包）**

- `internal/promptsearch/promptsearch.go`、`promptsearch_test.go`：`NormalizePromptSearchText`/`ScorePromptTemplate`/`FilterPromptTemplates`/排序比较；因依赖 `golang.org/x/text` 从 `contracts` 拆出，满足架构分层。

**ports（新增）**

- `internal/ports/memory.go`、`prompt_library.go`、`onboarding_record.go`：base Host 端口，无 workspace/remote 目标参数。

**transport（新增）**

- `internal/transport/memory_client.go`、`memory_client_test.go`（channel `memory`）。
- `internal/transport/prompt_library_client.go`、`prompt_library_client_test.go`（channel `prompt-library`）。
- `internal/transport/onboarding_client.go`、`onboarding_client_test.go`（channel `onboarding-record`）。
- `internal/transport/allowlist.go`、`allowlist_test.go`（修改）：加入三个精确 channel，测试拒绝 `memories`、`prompt_library`、带空格等近似值。

**app（新增）**

- `internal/app/memory_settings.go`、`memory_settings_ops.go`、`memory_settings_fakes_test.go`、`memory_settings_test.go`：enabled gate、catalog/roots、preview/delete、`SetEnabled` 顺序、异步写失败清 pending。
- `internal/app/prompt_library.go`、`prompt_library_ops.go`、`prompt_library_sync.go`、`prompt_library_clone.go`、`prompt_library_sync_backup.go`、`prompt_library_fakes_test.go`、`prompt_library_test.go`、`prompt_library_sync_test.go`：30s 缓存、requestSeq/OpSeq、写单飞、readOnly/Reset 例外、Fetch、同步子状态机与 Close。
- `internal/app/settings_write_listener.go`：`AddSettingsWriteListener`（成功/失败/写后重读失败均回调），供 Memory 开关识别异步写失败。

**app（修改）**

- `mention.go`、`mention_catalog.go`、`mention_test.go`、`mention_catalog_test.go`：`InvalidateAll`、prompt 候选接线与测试。
- `settings.go`、`settings_lifecycle_test.go`、`settings_test.go`：`AddSettingsAppliedListener`/写监听与既有 hook 并存。

**ui/workbench（新增）**

- `settings_memory.go`、`settings_memory_test.go`：开关、说明、workspace/搜索、只读预览、删除确认、inactive notice、刷新。
- `settings_prompt_library.go`、`settings_prompt_library_form.go`、`settings_prompt_library_sync.go`、`settings_prompt_library_fakes_test.go`、`settings_prompt_library_test.go`、`settings_prompt_library_sync_test.go`、`settings_capability_shared_test.go`：列表/搜索/排序/置顶、编辑器校验、readOnly/warning/Rebuild、同步三对话框与 Secret warning。
- `mention_prompt.go`：prompts 异步 Fetch 与 token 快照校验（`mention.go` 拆分以满足 400 行上限）。

**ui/workbench（修改）**

- `mention.go`、`mention_test.go`：`;` 插入后不发送、recordUsage/缓存失效。
- `draft.go`、`deps.go`、`settings.go`：插入接线、控制器注入、分区状态与重置。

**cmd/zcode-native**

- `workbench.go`、`workbench_runtime_close.go`（修改）与 `workbench_memory_prompts.go`（新增）：固定用窗口 base `hostManager` 装配 Memory/PromptLibrary 控制器、注入 Deps、统一 `Close`。

### 11.2 协议与所有权要点

- **memoryEnabled 唯一权威**：唯一写入口为 `MemorySettingsController.SetEnabled -> SettingsController.Update({"memoryEnabled": ...})`；只在权威快照重读且与 pending 一致后更新投影并 best-effort 镜像 `onboarding-record`。异步写入失败（Host 拒绝或写后重读失败）会清 pending 并显示可见错误，不镜像、不改 catalog；已补回归用例 `TestMemorySettingsAsyncSaveFailureClearsPending`。
- **固定窗口 base Host**：`cmd/zcode-native/workbench_memory_prompts.go` 始终使用 `buildHostManager` 产出的本地 base Host，调用不携带 workspace/remote 目标；远端 workspace 激活时不读取远端 home。
- **两个控制器为唯一投影 owner**：`MemorySettingsController` 负责 enabled gate、list 主/roots 辅、requestSeq 与删除/预览 generation；`PromptLibraryController` 负责 30s TTL、requestSeq、`Busy` 单飞、`OpSeq/LastOp`、readOnly（Reset 为例外）、`IsServiceMethodUnavailable` 降级、secret_warning/conflict、`Close` 递增序号并等待 worker。
- **`;` 只填正文**：选择后仅 `Fetch(insert)`，`applyPromptInsertPending` 只替换 token；scope/文本区间变化即丢弃；不发送、不执行命令、不建任务、不建结构化引用；`RecordUsage` 成功后本地排序即时、RPC best-effort；随后失效 mention 候选缓存。
- **偏好单写**：排序偏好只经 `SettingsController.UpdatePreferences`；Memory 开关在 `AppSettings`（默认关闭）；切分区/关闭设置重置局部状态。
- **架构拆分**：搜索/排序纯函数移入 `internal/promptsearch` 保持 `contracts` 纯度；多个 app/ui 文件按 400 行上限拆分，门禁违规清零。

### 11.3 门禁命令与真实结果（最终一轮）

基线：分支 `native/mygo`，HEAD `916ebca8`；`node scripts/check-workspace-freshness.mjs` 输出 `[freshness] 基线新鲜：native/mygo（与 origin/native/mygo 同步），相对 origin/main：ahead 41 / behind 7（阈值 50）`，EXIT=0。

| # | 命令 | 真实结果 |
| --- | --- | --- |
| 1 | `pnpm native:build` | 通过，EXIT=0 |
| 2 | `pnpm native:vet` | 通过，EXIT=0 |
| 3 | `pnpm native:test` | 最终一轮通过，EXIT=0（全部包 `ok`，含新增 `internal/promptsearch`） |
| 4 | `pnpm native:fmt-check` | `gofmt: OK`，EXIT=0 |
| 5 | `pnpm typecheck` | 通过，EXIT=0 |
| 6 | `pnpm lint` | `Found 69 warnings and 0 errors`，EXIT=0；无 `apps/zcode-native` / `specs/native-desktop` 命中，告警数与既有基线一致 |
| 7 | `pnpm architecture:check --changed` | `architecture: OK / violations: 0 / new: 0`，EXIT=0 |

`native:test` 的既有偶发失败（非本次引入）：`TestGitCommitEmptyMessageGeneratesThenCommits`、`TestModelProviderSaveConnectionAndKey`、`TestSkillsSettingsListToggleAndDelete`、`TestMCPSettingsStatusToggleAndDelete` 等，表现为 `internal/ui/workbench` 既有 UI 单帧/异步时序竞态。已在未含 ND37 改动的 HEAD 独立 worktree 复现同类失败；ND37 相关包（`internal/app`、`internal/contracts`、`internal/promptsearch`、`internal/transport`）与 ND37 定向 UI/composer 用例连续 3 次稳定通过。最终门禁轮通过，但全量重跑仍可能再现上述既有失败。

### 11.4 明确未验收边界

- **真实 GitHub 同步网络矩阵未验收**：登录/未登录、限流、超时、远端非法、过大、冲突、merge/replace 只用 fake gateway 覆盖状态机，未跑真实 gist 网络。
- **旧 Host 全矩阵未验收**：只覆盖 `Method not found` 的同步与 onboarding 降级，其他旧 Host 缺失方法未逐一探测；未用真实 Host 做 memory/prompt-library 端到端。
- **多窗口/手机/远端未验收**：多窗口广播、手机远控、远端 workspace 激活下的 Settings 读写矩阵均未跑。
- **macOS/Linux 未验收**：本轮仅在 Windows x64 验证。
- **模板内容 i18n 不存在**：仓库无提示词模板内容 i18n 数据，未实现；只覆盖 UI 文案 zh/en key。
- **Memory 编辑/批量未实现**：只有只读预览 + 单文件删除；无编辑、批量删除、迁移/复制、回收站，非桌面 localOnly 真实设备矩阵未验收。
- **`-race` 未执行**：工具链需 `CGO_ENABLED=1`；并发安全依赖控制器锁与 `Close` 等待 worker。
- **既有交互边界**：切分区/关闭设置时编辑器 dirty 确认仅在“返回列表”实现，切分区当前直接重置草稿；提示词插入区间复核沿用 ND13 `tokenText` 对比，候选尾部被吞（tail>0）时会判定正文已变化并丢弃插入（既有模式，本次未改）。
