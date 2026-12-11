# ND33 同步配置、GitHub 账户与敏感数据

## 1. 范围与明确边界

本项只改原生应用与独立 native Host 适配。本轮先落规格；实现阶段不得修改 `packages/**`、`apps/zcode-cli`、经典客户端数据或生产配置。

### 1.1 本轮实现范围

1. **GitHub 设备码登录与账号态**
   - 发起 OAuth Device Flow、展示设备码、打开系统浏览器、轮询换 token。
   - 读取当前账号状态（已连接、未连接、授权失效、无法验证）。
   - 退出登录。
2. **模型智能配置**
   - 只读本地 `model-smart-config.json` 并投影规则条数、路径、远端地址与本地解析错误。
   - 手动「从远端仓库同步」：拉取固定公开 gist 的 `index.json` 与分片，合并后原子覆盖本地文件。
   - 同步成功后触发 `provider-settings.refresh("model-smart-config-sync")`，让新规则进入 Provider Registry。
3. **Provider 配置的 GitHub 私有 gist 同步**
   - 状态读取：连接态、gist 标识、上次同步时间、本地是否有未上传修改、本地备份数。
   - 上传到 gist：内容指纹未变化时返回「无需上传」且零网络请求。
   - 下载两阶段：先预览计划（不写盘），再按 `merge` 或 `replace` 应用。
   - 冲突保护：应用时携带 `expectedRemoteRevision`，远端 revision 变化即拒绝。
   - 本地备份与还原：还原前先对当前状态做安全备份，再整份还原。
   - 疑似密钥确认、未登录引导、busy 单写与错误分类。

### 1.2 明确不实现（登记边界）

- **多窗口广播与同步**：同一账号在多个原生窗口的状态不保证实时互推；每个窗口只投影自身 Host 结果。
- **远端 workspace 同步**：Provider 配置与模型智能配置都固定消费本机 base Host，不把同步写入远端 workspace。
- **真实多供应商网络矩阵**：不在本轮扩充模型供应商连通性覆盖；连接测试仍属 ND32。
- **Coding Plan / 账号套餐 / 余额 / 购买入口**：不恢复已移除的账号套餐入口，也不伪造额度。
- **gist 定时/自动同步、逐条挑选、多 gist、把 API Key 纳入同步**：均不实现。
- **系统钥匙串（keytar / safeStorage）**：不引入新依赖；凭据加密强度按现有 AES-256-GCM 方案如实描述。
- **macOS / Linux 专项验证、手机远控、真实系统窗口手感**：本轮以 Windows 优先，其余登记延后。

### 1.3 与 ND31 / ND32 的衔接

- 设置导航沿用 ND31 的 `SettingsController` 与 `modelSmartConfig` 分区 id；本项只把该分区从占位改为已实现（`SettingsSection.Implemented = true`），不新增第二个设置状态所有者。
- 供应商/模型编辑、连接测试、Provider View 刷新沿用 ND32 的 `ProviderSettingsController` 与 `provider-settings` 客户端；本项只新增同步相关的 6 个方法与入口，不复制 Provider 配置事实。

## 2. 唯一所有者与事件顺序

### 2.1 所有者

| 事实                          | 唯一所有者                                                      | 原生职责                                                                      |
| ----------------------------- | --------------------------------------------------------------- | ----------------------------------------------------------------------------- |
| GitHub access / refresh token | Host `GithubTokenProvider` + `ICredentialService`               | 不读取、不缓存、不落盘、不写日志                                              |
| 设备码轮询节奏与单飞          | 原生 `SyncSettingsController`（每个窗口实例只允许一个在途轮询） | 持有 `deviceCode`/`interval`/`expiresAt` 投影，回传上次 interval；Host 无状态 |
| 账号展示态                    | Host `IGithubAuthService.getAccount`                            | 只投影；不把「凭据存在」当「token 在线有效」                                  |
| Provider 配置同步单飞         | Host 共享 `config-sync` 编排（`inFlight`）与 `enqueueWrite`     | 只发起一次调用；`busy` 不自动重试                                             |
| Provider 配置持久事实         | Host `PersonalProviderConfigRepository` / Provider Registry     | 不直接读写配置文件，不建立第二份 Registry                                     |
| Provider 同步元数据与备份     | Host `ProviderRuntime` 与数据存储路径                           | 只展示状态；不自行拼装备份路径                                                |
| 模型智能配置本地文件          | Host `ModelSmartConfigService`                                  | 只读 View；同步只发一次命令                                                   |
| 设置分区与导航                | Host/`SettingsController`（ND31）                               | 只触发选择；不另存导航事实                                                    |
| 下载预览/替换确认/还原选择    | 原生 UI 局部状态                                                | 关闭设置即丢弃；不冒充已应用                                                  |

### 2.2 总事件顺序

```text
原生设置 UI（同步配置分区 + 模型供应商页同步入口）
  │ 只发命令、只渲染投影
  ▼
SyncSettingsController（唯一原生同步投影）
  │ 代际守卫、单飞轮询、busy 门禁、Close 取消在途 RPC
  ▼
transport（github-auth / model-smart-config / provider-settings，allowlist 内）
  ▼
窗口 base Host
  ├─ IGithubAuthService（无状态设备码；token 只经 Provider 持久化）
  │    └─ GithubTokenProvider（刷新单飞、writeEpoch、compare-and-delete）
  │         └─ ICredentialService（credentials.json，enc:v1: AES-256-GCM）
  ├─ IModelSmartConfigService（读本地 / 固定 gist raw 同步并原子写本地）
  └─ IProviderSettingsService → ProviderRuntime
       └─ createProviderConfigSync（inFlight 单飞）
            ├─ GistClient（私有 gist）
            ├─ Backup（应用前备份 / 还原前安全备份）
            └─ PersonalProviderConfigRepository.update()（文件锁 + 原子写 + 补回本机 Key）
```

### 2.3 GitHub 登录时序

```text
UI                     SyncSettingsController              Host github-auth             GitHub
 │ 登录 ───────────────▶ begin（禁用重复点击） ────────────▶ beginDeviceAuth ───────────▶ POST /login/device/code
 │ ◀─ 设备码/URI/interval/expiresAt ──────────────────────── {ok,...}
 │ openExternal(verificationUri)
 │ 每个 interval 秒 ───▶ pollOnce（单飞） ──────────────────▶ pollDeviceAuth ───────────▶ POST /login/oauth/access_token
 │                       │  pending → 更新 interval，排下一次
 │                       │  slow_down 的递进由 Host 在入参基础上 +5
 │                       │  success → token set 落盘（先）→ GET /user（后）→ success
 │ ◀─ connected ─────────┘
 │ 取消 ───────────────▶ 停止本地轮询，丢弃 deviceCode；不调用 Host 撤销
 │ 退出登录 ───────────▶ signOut ─────────────────────────▶ clearSession（两个 key）
 │                       失败则保持 connected，不宣称已退出
```

要点：

1. `beginDeviceAuth` 的 `deviceCode` 只存在原生内存与本次轮询参数里；Host 不保存中间态。
2. 轮询严格串行：上一次 `pollDeviceAuth` 返回后才排下一次；同一时刻只允许一个在途 RPC，取消后不得自动重发。
3. `interval` 必须原样回传；否则 `slow_down` 无法递进。
4. 过期判定以 Host `poll` 返回的 `expired` 为准；原生倒计时只是展示。
5. 退出登录失败时 Host 上可能仍有凭据，原生保持 `connected` 并提示失败，不擅自改成未登录。

### 2.4 Provider 配置同步时序

```text
UI                      SyncSettingsController             Host config-sync
 │ 读取状态 ────────────▶ getStatus ───────────────────────▶ 只读凭据/元数据/本地快照，不出网
 │ 上传 ────────────────▶ upload（busy 门禁） ──────────────▶ 单飞
 │                         │                                  token → 快照 → 校验 → 指纹
 │                         │                                  指纹相同且有 gistId → unchanged（零网络）
 │                         │                                  疑似密钥且未确认 → secret_warning（零网络）
 │                         │                                  PATCH/POST gist → 写元数据 → ok
 │ 下载（先预览） ───────▶ preview ─────────────────────────▶ 单飞 → GET → 校验 → diff 计划（不写盘）
 │ 确认 merge/replace ──▶ apply({strategy, expectedRemoteRevision})
 │                         │                                  revision 不符 → conflict
 │                         │                                  入队 → 备份 → repository.update() → 写元数据
 │ 还原 ────────────────▶ listBackups / restore ────────────▶ 已知备份校验 → 当前状态安全备份 → 整份还原
```

要点：

- Host 的 `inFlight` 覆盖 upload/preview/apply/restore 四类操作；第二个并发请求直接返回 `busy`，不排队、不用超时掩盖。
- 原生只发一次命令；收到 `busy` 或网络错误不自动重试，避免重复写远端或重复 RPC。
- 关闭设置不取消已提交的远端操作；Host 继续执行，重新打开后通过 `getConfigSyncStatus()` 与 Provider View 回读结果。
- 取消下载预览/还原选择只清除原生弹窗状态，不向 Host 发「取消」命令（Host 没有对应能力）。

### 2.5 模型智能配置时序

```text
UI ─ read ─────────▶ ModelSmartConfigService.read（只读本地，无网络）→ View
UI ─ 从远端同步 ───▶ syncFromRemote
                      → GET 固定 index.json
                      → 按清单逐片 GET / 校验 / 合并
                      → 原子写本地文件
                      → read 返回新 View
UI ─ 成功后 ───────▶ provider-settings.refresh("model-smart-config-sync")
                      → Provider Registry 重新读取本地规则
```

任一步失败都必须保持本地文件原样；原生不得用乐观规则列表冒充已生效。

## 3. 协议表

### 3.1 通用约定

- 原生 transport 只访问 allowlist 内的 channel；本项新增 `github-auth`、`model-smart-config`，复用已在 allowlist 的 `provider-settings`。
- 所有结果严格解码：已知字段类型不符、枚举越界、必填缺失、数组元素非法 → 协议错误；未知扩展字段忽略，兼容未来 Host。
- transport 错误不得拼接原始参数或原始 JSON。`provider-settings` 的保存参数可能含 API Key，错误文本只能带方法名与可读原因。
- 业务错误分两类：
  - **RPC 抛错**：连接不可用、Host 未连接、超时、解码失败。
  - **带内状态**：GitHub 的 `status: "error"` 与 Provider 同步的 `{ status: "error", error }`。

### 3.2 `github-auth`

| method            | 参数                                      | 结果                                                                                                                                                                                                         | 错误语义                                                        |
| ----------------- | ----------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------- |
| `beginDeviceAuth` | 无                                        | `{status:"ok", deviceCode, userCode, verificationUri, interval, expiresAt}` 或 `{status:"not_configured"}` / `{status:"device_flow_disabled"}` / `{status:"error", message}`                                 | 网络/超时抛 RPC 错误；GitHub 可预期错误用带内状态               |
| `pollDeviceAuth`  | `{deviceCode: string, interval?: number}` | `{status:"pending", interval?}` / `{status:"success", account?: {login, name?, avatarUrl?}}` / `{status:"denied"}` / `{status:"expired"}` / `{status:"device_flow_disabled"}` / `{status:"error", message?}` | 网络/超时/非法响应在 Host 内归一为 `status:"error"`，不抛 token |
| `getAccount`      | 无                                        | `{connected: boolean, login?, name?, avatarUrl?, reason?: "reauth_required" \| "unverified"}`                                                                                                                | RPC/网络异常抛错；`unverified` 表示凭据在但此刻无法验证         |
| `signOut`         | 无                                        | `void`                                                                                                                                                                                                       | 删除凭据失败时抛错，调用方保持已连接                            |

字段约束：

- `deviceCode`、`userCode`、`verificationUri` 在 `ok` 时必填且非空；`interval` 为正数秒；`expiresAt` 为 Host 时钟产生的 epoch ms。
- `success.account.login` 可能缺失（token 有效但 `GET /user` 暂不可达），缺失时只显示「已连接」。
- `reason` 只有 `reauth_required` / `unverified`；`reauth_required` 时 `connected` 必须为 false。

### 3.3 `model-smart-config`

| method           | 参数 | 结果                                     |
| ---------------- | ---- | ---------------------------------------- |
| `read`           | 无   | `ModelSmartConfigView`                   |
| `syncFromRemote` | 无   | `ModelSmartConfigView`（成功时为新视图） |

```text
ModelSmartConfigView {
  filePath: string
  remoteUrl: string
  revision: string          // 本地内容指纹；不存在时为 "absent"
  present: boolean
  error: string | null      // 本地读取/校验失败；文件缺失不算错误
  entries: ModelSmartConfigEntry[]
}

ModelSmartConfigEntry {
  // 选择器三选一（schema 强制恰好一个）：
  //   modelMatch（正则）/ providerId+modelId（精确）/ templateId+modelId（模板精确）
  modelMatch?: string
  providerId?: string
  templateId?: string
  modelId?: string                 // 非 modelMatch 时必填
  // 仅 modelMatch 可附加的收窄条件
  apiTypeMatch?: string
  baseUrlMatch?: string
  enabled?: boolean
  contextWindow?: number
  maxOutputTokens?: number
  reasoningLevels?: string[]
  reasoningLevelMap?: string
  maxOutputTokensMap?: string
  supportsText?: boolean
  supportsImage?: boolean
  supportsVideo?: boolean
  supportsAudio?: boolean
  supportsPdf?: boolean
  supportsToolCall?: boolean
  supportsJsonSchemaOutput?: boolean
  supportsNativeWebSearch?: boolean
  supportsMidConversationSystem?: boolean
}
```

- 本地/远端文件 schema 为 **strict**：条目出现未知字段会让整份文件解析失败（`error` 非空），不是可忽略的扩展。native 解码 RPC 结果时可忽略未知字段，但不得据此认为写回文件同样宽松。

- 两个方法失败都以 RPC 抛错返回可读原因（网络、超时、HTTP 非 2xx、非 JSON、schema 不符、超限）。
- `read` 绝不联网；文件缺失 → `present=false`、`error=null`、空规则；文件损坏或 schema 不符 → 空规则且 `error` 非空，不阻断启动。
- `syncFromRemote` 任一步失败时本地文件保持不变。

### 3.4 `provider-settings`（本项新增方法）

| method                    | 参数                                                                                         | 结果                                         |
| ------------------------- | -------------------------------------------------------------------------------------------- | -------------------------------------------- |
| `getConfigSyncStatus`     | 无                                                                                           | `ConfigSyncStatus`                           |
| `listConfigSyncBackups`   | 无                                                                                           | `ConfigSyncBackupList`                       |
| `restoreConfigSyncBackup` | `{backupDir: string}`                                                                        | `ConfigSyncResult<ConfigSyncRestoreResult>`  |
| `syncConfigToGist`        | `{confirmSecretUpload?: boolean}`                                                            | `ConfigSyncResult<ConfigSyncUploadResult>`   |
| `previewConfigFromGist`   | 无                                                                                           | `ConfigSyncResult<ConfigSyncDownloadPlan>`   |
| `applyConfigFromGist`     | `{strategy: "merge" \| "replace", expectedRemoteRevision: number, confirmReplace?: boolean}` | `ConfigSyncResult<ConfigSyncDownloadResult>` |

`ConfigSyncResult<T> = T | {status:"error", error: ConfigSyncError}`。

```text
ConfigSyncError {
  code: "not_authenticated" | "unauthorized" | "insufficient_scope" |
        "not_found" | "rate_limited" | "network" | "timeout" |
        "remote_invalid" | "too_large" | "local_invalid" |
        "conflict" | "busy" | "secret_warning" | "unknown"
  message: string                    // 技术细节；不含 token、文件内容、命中值
  secretWarnings?: ConfigSyncSecretWarning[]   // 仅 secret_warning
}

ConfigSyncSecretWarning { fileName: string, line: number, pattern: string }  // 不含命中值

ConfigSyncStatus {
  connected: boolean                 // 凭据库里是否有 token；不代表 token 有效
  scopeLabel?: string                // Provider 同步为用户级，不提供
  gistIdShort?: string
  gistUrl?: string
  lastRemoteRevision?: number
  lastSyncedAt?: number
  localItemCount: number
  localFingerprint: string
  localChangedSinceLastSync: boolean
  skippedLocalFiles: string[]
  backupCount: number
}

ConfigSyncUploadResult {
  status: "ok" | "unchanged"
  gistIdShort: string
  gistUrl: string
  remoteRevision: number
  itemCount: number
}

ConfigSyncDownloadPlan {
  status: "ok"
  remoteRevision: number
  remoteUpdatedAt: string
  gistIdShort: string
  gistUrl: string
  entries: [{ name: string, kind: "add" | "update" | "same" | "localOnly" }]
  localChangedSinceLastSync: boolean
  remoteSkipped: [{ fileName: string, reason: "unknown_file" | "invalid" }]
}

ConfigSyncDownloadResult {
  status: "ok" | "up_to_date"
  applied: { added: number, updated: number, removed: number, kept: number }
  remoteRevision: number
  backupDir?: string                 // up_to_date 时不产生
}

ConfigSyncBackupList {
  backupRoot: string
  backups: [{ backupDir: string, createdAt: number, itemCount: number | null }]
}

ConfigSyncRestoreResult {
  status: "ok"
  backupDir: string
  safetyBackupDir: string
  itemCount: number | null
}
```

Provider 同步条目语义（Host 已实现，原生只消费结果；完整业务规则见 [模型设置同步规格](../../model-provider-config-sync.md)）：

- 条目 = 一个个人 Provider 规则，名称 = `providerId`；文件名为 `provider.<百分号转义 id>.json`。
- 额外通道 = `settings.json`（`providerOrder` / `modelConfigRules` / `defaultModelSelection`）。
- 上传前剥离 `config.access.apiKey`；下载后仅对同 `providerId` 且同 access 类型补回本机 Key；新供应商 Key 为空。
- gist 为私有但**不是加密存储**；`api.headers` 等字段仍可能命中疑似密钥扫描。
- Provider 同步没有「未纳入同步的本地文件」，因此 `skippedLocalFiles` 恒为空、状态行不展示跳过数。

## 4. 状态机

### 4.1 GitHub 账号 phase

```text
idle ──begin ok──▶ authorizing ──poll success──▶ connected
  ▲                    │
  │                    ├─poll denied───────────▶ denied
  │                    ├─poll expired──────────▶ expired
  │                    ├─poll device_flow_disabled ──▶ device_flow_disabled
  │                    ├─poll error────────────▶ error
  │                    └─用户取消──────────────▶ idle
  ├─begin not_configured────▶ not_configured
  ├─begin device_flow_disabled──▶ device_flow_disabled
  ├─begin error / RPC 抛错──▶ error
  ├─getAccount connected=false + reason=reauth_required──▶ reauth_required
  ├─getAccount connected=false（其它）──▶ idle
  ├─getAccount connected=true───────────▶ connected
  └─signOut 成功──▶ idle；signOut 失败保持 connected
```

| phase                  | 含义                           | 可执行动作                                  |
| ---------------------- | ------------------------------ | ------------------------------------------- |
| `idle`                 | 未登录或刚取消                 | 登录                                        |
| `authorizing`          | 已拿到设备码，正在轮询         | 重新打开浏览器、取消、等待/倒计时           |
| `connected`            | 本机凭据存在（不等于在线验证） | 退出登录；无账号名时只显示「已连接」        |
| `reauth_required`      | refresh token 失效，须重新授权 | 登录                                        |
| `denied`               | 用户拒绝授权                   | 登录                                        |
| `expired`              | 设备码过期                     | 登录                                        |
| `not_configured`       | Host 未配置 OAuth App          | 无重试入口，提示环境限制                    |
| `device_flow_disabled` | OAuth App 未启用 Device Flow   | 无登录入口，提示改 OAuth App 设置后重新进入 |
| `error`                | 其它发起/轮询/读取错误         | 登录                                        |

实现约束：

- 只有 `authorizing` 允许轮询；`pending` 只更新 `intervalSeconds`，不新增状态。
- 迟到的轮询结果不得覆盖新状态：回包必须同时满足「仍为 authorizing」「deviceCode 未变」「controller 代际未变」。
- 倒计时基于 Host `expiresAt`，只驱动显示；不得本地判定 `expired`。
- 账号读取错误（RPC 异常）单独记录为 `accountError`，不混进授权状态机；已连接时仍可展示连接态与重试提示。

### 4.2 Provider 同步 busy 单写

```text
idle ──读取状态（不占 busy）──▶ idle（带 status 或错误）
idle ──上传──────▶ uploading ──▶ idle（toast：uploaded / unchanged / error）
idle ──下载预览──▶ previewing ──▶ idle（得到 downloadPlan 或错误）
idle ──备份列表──▶ previewing ──▶ idle（得到 restoreBackups 或错误）
idle ──应用下载──▶ applying ──▶ idle（applied / up_to_date / conflict / error）
idle ──还原──────▶ applying ──▶ idle（restored / error）
```

- `busy = phase != idle`；busy 期间禁用上传、下载、还原、刷新入口。
- Host 返回 `busy` 时：不弹错误 toast、不自动重试、不重复发请求；恢复为 idle 后可再次点击。
- `preview` 成功才打开下载弹窗；`apply` 使用弹窗捕获的 `remoteRevision` 作为 `expectedRemoteRevision`。
- `conflict` 时保留本地与计划，提示远端已变化；用户必须重新预览，不能自动覆盖。
- `secret_warning` 时打开确认弹窗，只有用户确认后才以 `confirmSecretUpload: true` 重发上传。
- 上传/下载成功后刷新 Provider View（`refresh`）并重新读取状态；刷新失败不得把已成功的远端结果改写成失败。
- 还原成功后同样刷新 Provider View 与状态行。

### 4.3 模型智能配置

```text
loading（初次读取） → 成功：view + loading=false
                     → 失败：toast「读取本地失败」+ 保留旧 view/空态
syncing（点击同步） → 成功：替换 view → 触发 provider refresh → toast 成功
                     → 失败：toast 具体原因，本地文件与旧列表保持不变
```

- `syncing` 期间禁用「同步」与「重新读取」。
- 规则列表呈现状态：有规则 → 可折叠列表（默认收起）；无规则 → 空态；本地解析失败 → 错误直接可见，不提供折叠。
- 读取中（无 view）与现网一致按空态呈现，同时按钮禁用；不额外伪造一份「加载中」占位或假规则。

### 4.4 取消语义（统一）

| 动作                             | 取消什么                                                 | 不取消什么                                                      |
| -------------------------------- | -------------------------------------------------------- | --------------------------------------------------------------- |
| 取消 GitHub 授权                 | 停止本地定时器与在途轮询等待；丢弃 deviceCode；回到 idle | 不删除已有凭据；不调用 Host 撤销（Host 无状态）；不发额外 RPC   |
| 关闭设置                         | 丢弃原生局部弹窗/草稿与投影                              | 不取消已提交到 Host 的上传/预览/应用/还原；不假装远端操作已停止 |
| 切换设置分区                     | 丢弃该分区的局部弹窗状态与下载计划                       | 不改变 Host 已发生的同步事实                                    |
| `SyncSettingsController.Close()` | 递增代际、取消 ctx 中的在途 RPC 等待、等待 worker 退出   | 不把取消写成成功；不写盘；不删除凭据；迟到结果一律丢弃          |
| 下载预览后点取消                 | 只清除 `downloadPlan`                                    | 不发「取消下载」命令；不重复预览                                |

「取消不重复 RPC」的落点：

- 登录按钮在 `begin` 在途时禁用；`authorizing` 只允许一个在途 poll。
- 上传/预览/应用/还原入口在 busy 时禁用；`busy` 不做自动重试。
- 每次异步回包都校验 controller 代际与操作身份；旧请求结果不触发新的请求。

## 5. 安全

### 5.1 Token 与凭据

- **token 只归 Host**：`github:oauth:token_set`（JSON：`accessToken`、可选 `refreshToken`、`accessTokenExpiresAt`、`refreshTokenExpiresAt`）由 `GithubTokenProvider` 独占读写。
- 旧 key `github:oauth:access_token` 只作只读迁移来源；新代码只读不写，登录/刷新成功后删除。
- 原生不得读取 `credentials.json`，不得在内存/磁盘/日志/崩溃报告/诊断 fixture 中出现 token。
- 刷新单飞只在同一 provider 实例内生效；跨实例/多 Host 由 `bad_refresh_token` 重读 + compare-and-delete 兜底。
- 退出登录先递增 `writeEpoch`，在飞刷新写盘前比对代际；登出压过在飞刷新。
- `getAccount` 的 401 是软失败：先刷新再判定；只有真实刷新后的 token 仍 401 才清凭据。代理/企业网关的非 `Bad credentials` 401 按 `unverified` 保留凭据。

### 5.2 静态加密

- 凭据 value 写入前加密为 `enc:v1:<iv>.<authTag>.<ciphertext>`，算法 AES-256-GCM，IV 12 字节、AuthTag 16 字节，base64url 编码。
- 密钥 = `sha256(ZCODE_CREDENTIAL_SECRET)`；未设置时回退为 `sha256("zcode-credential-fallback:<platform>:<homedir>:<username>")`。
- 该方案用于**防误读**（避免明文出现在配置文件、截图、无关日志），**不是**抵御同机攻击者的安全存储；原生文案不得写「安全存储 / 钥匙串 / 加密保险箱」。
- `credentials.json` 使用私有权限原子写与文件锁；损坏时备份证据并拒绝覆盖，避免清空其他登录凭据。

### 5.3 Provider 配置同步的 Key 隔离

- 上传前剥离 `config.access.apiKey`；`access.type`、`apiKeyManagementUrl`、`api.headers` 等字段照常同步。
- 下载（merge 与 replace 都）保留本机已有的同类型 API Key；新机器/新供应商的 Key 为空，需要用户重新填写。
- 同步范围只限个人 Provider 配置层，不包含 `model-smart-config.json`，也不包含账号 Provider 的凭据库。
- 私有 gist 不是加密存储；上传前扫描疑似密钥（`api.headers` 等），命中时只返回文件名、行号、规则名，不含命中值；用户显式确认后才上传。
- 还原使用功能自己的写入路径（文件锁、原子写、落盘前整份校验），不直接 `cp` 覆盖。

### 5.4 日志、错误与展示

- 错误与日志不得包含 API Key、access/refresh token、凭据内容、gist 文件内容或疑似密钥命中值。
- 原生 transport 对 `provider-settings` 错误只带方法名；controller 对提交过的 Key 做 `[redacted]` 兜底。
- Host 的错误 message 可作技术细节展示，但句子模板必须走原生本地化；不得直接显示含敏感数据的原始响应。
- **原生不得把配置展示缓存当在线认证**：`connected` 只表示本机凭据存在；GitHub `unverified` 仍是已连接但未验证；Provider 同步状态行的 connected 也不代表 token 此刻可用。需要在线验证时仍以 Host 的 `getAccount` / 同步结果为权威。
- 账号头像加载失败只降级为默认图标与名称，不得把「头像失败」当成未连接。

## 6. UI 映射

### 6.1 设置导航与分区

- 导航 id 保持 `modelSmartConfig`，label 为 `settings.syncConfig.title`（「同步配置」），分组 `basics`，位于「模型供应商」之后。
- 实现后 `SettingsSections()` 中该分区 `Implemented` 改为 true；未交付分区仍显示占位。
- 页面结构：标题「设置 / 同步配置」，内容上下两个分区：
  1. 「模型智能配置」
  2. 「GitHub 账号」
- **Provider 配置同步卡不在 `SyncConfigPage` 内**：按当前源码，它的状态行与上传/下载/还原入口位于「模型供应商」页顶部，见 6.4。若后续产品要求把它也放进「同步配置」分区，只能复用 `SyncSettingsController` 的同一份投影，不得复制第二份状态所有者。
- 模型供应商页的同步入口与「同步配置」分区共享同一组 Host 方法，但状态与弹窗各自持有，不互相改写。

### 6.2 模型智能配置卡

| 元素       | 内容/行为                                                              |
| ---------- | ---------------------------------------------------------------------- |
| 说明       | `settings.modelSmartConfig.description`                                |
| 本地文件   | 只读展示 `filePath`（可选中复制）                                      |
| 远端地址   | 只读展示 `remoteUrl`                                                   |
| 同步按钮   | `settings.modelSmartConfig.sync`；loading/syncing 时禁用并显示 spinner |
| 重新读取   | `settings.modelSmartConfig.reload`；loading/syncing 时禁用             |
| 已配置规则 | 有规则：`已配置规则（N）` 折叠标题，默认收起；点击展开/收起            |
| 空态       | 无规则、无解析错误：`settings.modelSmartConfig.empty`                  |
| 解析错误   | `settings.modelSmartConfig.localInvalid`，直接显示在标题下，不提供折叠 |
| 失败提示   | 读取失败 / 同步失败 toast；同步失败保留旧列表                          |

### 6.3 GitHub 账号卡

| phase                          | 控件与文案                                                                                                     |
| ------------------------------ | -------------------------------------------------------------------------------------------------------------- |
| `idle`                         | 说明 + 「登录 GitHub」按钮                                                                                     |
| `authorizing`                  | 提示「已在浏览器中打开 GitHub」；设备码大号等宽字体可选中；「重新打开浏览器」「取消」；「等待授权…」+ 剩余秒数 |
| `connected`                    | 头像（可选）/ 默认账号图标；「已登录：{name 或 login}」；无账号名时仅「已连接」；「退出登录」                  |
| `reauth_required`              | 「GitHub 授权已过期，请重新登录」+ 登录                                                                        |
| `denied` / `expired` / `error` | 对应文案 + 登录；`error` 带 Host message                                                                       |
| `not_configured`               | 环境未配置 OAuth App，不显示登录                                                                               |
| `device_flow_disabled`         | 提示去 OAuth App 设置勾选 Enable Device Flow；不显示登录按钮（同一配置下重试无意义，需改配置后重新进入设置）   |
| 账号读取 RPC 错误              | 额外显示「无法连接本地服务，请稍后重试」；不改变已连接态                                                       |

### 6.4 Provider 配置同步卡（模型供应商页顶部）

该卡是模型供应商页的同步入口，不是「同步配置」页的第三张卡。原生 `SyncSettingsController` 统一持有它的状态、busy 与弹窗；设置页若未来增加同功能入口，只做同一控制器的第二处渲染。

状态行：

- busy：「正在同步…」。
- 未连接：「尚未登录 GitHub 账号」+「去登录」（跳转同步配置分区）。
- 已连接且有 gist：「远端 Gist：{id}」可打开外链；以及上次同步时间、本地未上传修改、备份数。Provider 同步没有「未纳入同步的本地文件」，不显示跳过数。
- 已连接但无 gist：「尚未上传过配置」。

操作与对话框：

| 操作           | 前置                       | 对话框/结果                                                                                                                                                            |
| -------------- | -------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 上传到 GitHub  | 已连接、非 busy            | 成功 toast（上传 N 项 / 无需上传）；`secret_warning` 打开疑似密钥确认；`busy` 静默                                                                                     |
| 从 GitHub 下载 | 已连接、非 busy            | 先预览；下载弹窗列出 add/update/same/localOnly、本地已改警告、远端跳过文件；默认 merge；勾选「镜像远端（删除本地独有 N 项）」才以 replace 提交且 `confirmReplace=true` |
| 从备份还原     | `backupCount > 0`、非 busy | 备份列表（时间 + 条目数/未知）；空列表提示「还没有可用的本地备份」；确认后还原并提示安全备份                                                                           |
| 刷新           | 非 busy                    | 重新读取状态与 Provider View                                                                                                                                           |

- 所有按钮在 busy 时禁用；加载状态不清空已有状态行。
- gist 外链经平台服务打开，不在应用内伪造浏览器视图。

### 6.5 原生控件

- 复用 ND03 的 `controls.Button`、`TextInput`、`Toggle`（替换确认勾选）、`Dialog`/`Alert` 与 ND31 的排版 token。
- 只读字段用文本展示，不伪装成可编辑输入框。
- 失败提示区分「未登录 / 授权失效 / 网络 / 超时 / 冲突 / busy / 本地非法 / 远端非法」；不要把所有错误压成一句「同步失败」。
- 关闭设置或切换分区会丢弃未提交的弹窗状态；重新进入时只按 Host 事实重建。

## 7. 验收场景

Windows x64 优先；以下场景需要同时断言 UI、Host 状态与本地文件。

1. **断网 / 超时**
   - 登录 `begin` 网络失败：进入 `error`，不泄露 token，允许重试。
   - 轮询网络失败：进入 `error`，不留下未清理的定时器；再次登录只发一轮新请求。
   - Provider 上传/预览/应用超时：显示 `timeout` 或 `network`；本地配置零变更；不自动重试。
   - 模型智能配置同步超时：本地文件保持原样，旧列表仍可读。
2. **Key 隔离**
   - 上传后的 gist 任何文件都不含 `apiKey`；`access.type`、headers 等其余字段保留。
   - merge/replace 下载后，本机同供应商同 access 类型的 Key 仍在；新供应商 Key 为空。
   - 设置页与诊断输出（stderr、日志、错误文本）不含 Key。
3. **登录过期与 reauth**
   - `getAccount` 返回 `connected:false, reason:"reauth_required"`：显示「授权已过期，请重新登录」，而不是普通未登录。
   - `unverified`：保持已连接，账号名可缺省。
   - 退出登录删除失败：保持 connected 并提示失败，不显示「已退出」。
4. **取消不重复 RPC**
   - `authorizing` 中双击登录/重复点击不会产生第二个 `begin`；取消后不再排下一次 poll，迟到 poll 结果被丢弃。
   - 上传/预览/应用/还原 busy 期间按钮禁用；Host 返回 `busy` 时原生不重试、不弹重复错误。
   - 关闭设置后重新打开：在途 Host 操作继续；原生不重复提交同一操作。
5. **下载差异与冲突**
   - 预览返回 add/update/same/localOnly；本地自上次同步后修改时显示覆盖警告。
   - 预览后远端 revision 变化：应用返回 `conflict`，本地零变更，计划保留并要求重新预览。
   - `up_to_date` 时不产生备份，界面提示「远端与本地已一致」。
6. **替换需确认**
   - 未勾选「镜像远端」时只能 merge；本地独有项保留。
   - 勾选后才以 replace 提交，且必须携带 `confirmReplace=true`；Host 缺少确认时拒绝且本地零变更。
7. **备份还原安全备份**
   - 还原前自动为当前状态生成安全备份；还原后本机配置回到所选备份内容。
   - 备份目录不完整或内容非法：还原被拒绝，本地配置保持原样。
   - 传入任意路径：拒绝，不当作备份。
8. **本地文件失败保持原样**
   - 模型智能配置本地文件损坏：显示解析错误，不提供折叠；同步失败不覆盖损坏/有效文件。
   - Provider 同步写盘失败：尝试回滚；回滚失败时提示备份位置，不宣称成功。
9. **状态行与入口**
   - 未登录时状态行给出「去登录」，跳转「同步配置」分区。
   - 已连接但无 gist、已上传、上次同步时间、本地未上传、备份数逐项显示；Provider 同步不显示跳过文件数。
   - 模型供应商页的上传/下载/还原入口与状态行消费同一 Host 事实；重新进入页面会重新读取状态。
10. **模型智能配置**
    - 无本地文件：空态、无网络请求。
    - 同步成功：本地文件更新、列表更新、Provider Registry 刷新；`gpt-7.*` 等规则能进入智能配置。
    - 同步失败：本地文件与列表均不变。
11. **退出与关闭**
    - 关闭设置不取消已提交的 Host 同步；重新打开读到真实结果。
    - 控制器 Close 后所有迟到 RPC 结果被丢弃；无写盘、无新请求、无 UI 崩溃。
12. **隔离**
    - 临时数据根与经典 HOME sentinel：同步/登录只影响原生数据根，经典设置与凭据 sentinel 不变。

## 8. 测试与延后边界

### 8.1 测试分层（实现时先补测试）

- **contracts**
  - GitHub：`begin`/`poll`/`account` 判别联合解码；`ok` 缺字段拒绝；未知扩展字段忽略；`reason` 枚举校验。
  - Model smart：View 字段类型、entries 稀疏组合、`error`/`present` 一致性。
  - Config sync：Status/Plan/Upload/Download/Restore/Backup 与错误码严格解码、nullable 与数组元素校验。
- **transport**
  - 三个 channel 的 method 名、参数形状、null/可选字段、结果解码。
  - allowlist 包含 `github-auth`、`model-smart-config`、`provider-settings`；未列入的 channel 拒绝。
  - 错误文本不含参数、原始 JSON、Key、token。
- **app（Controller）**
  - GitHub phase 全迁移、轮询单飞、interval 递进、迟到结果丢弃、取消停止轮询、退出失败保持 connected、Close 取消。
  - Provider 同步 busy 单写、busy 不重试、代际守卫、conflict 保留计划、secret_warning 后确认重发、状态刷新。
  - 模型智能 loading/syncing/error、同步失败保留旧 View、成功后 provider refresh。
- **headless UI**
  - 同步配置分区两卡片的空态/错误态/进行中态。
  - 设备码展示、打开浏览器、取消、倒计时。
  - 下载弹窗 add/update/localOnly、镜像勾选、本地已改警告、远端跳过。
  - 疑似密钥确认、备份列表/空列表/还原确认。
  - 模型供应商页同步入口与「去登录」跳转。
- **真实 Host 集成**（`ZCODE_NATIVE_HOST_RUNTIME/BUNDLE/VERSION`）
  - 临时数据根 + 经典 HOME sentinel；未登录时上传零网络；登录/账号态/退出；模型智能配置真实拉取与失败保持；Provider 上传/预览/merge/replace/备份还原；stderr 不含 Key/token；经典 sentinel 不变。

### 8.2 必需门禁

- `pnpm native:test`、`pnpm native:build`、`pnpm native:vet`、`pnpm native:fmt-check`。
- `pnpm typecheck`、`pnpm lint`、`pnpm architecture:check --changed`。
- 有 Host 产物时执行 `pnpm native:test:integration`。
- 临时目录、临时脚本、日志与构建产物按 AGENTS.md 清理；收尾检查 `git status --porcelain -uall` 与 `git status --ignored --porcelain`。

### 8.3 延后边界

- **平台**：macOS / Linux 的浏览器打开、系统集成与凭据文件权限专项验证延后；Windows 先验收。
- **窗口**：多窗口状态广播/同步、跨窗口 busy 协同延后；当前以 Host 单飞兜底，但原生不保证实时互推。
- **远端**：远端 workspace、手机远控的同步语义延后；本项固定本机 base Host。
- **账号与套餐**：Coding Plan、账号余额、购买/升级、quota 横幅延后到 ND39；不伪造入口或额度。
- **网络矩阵**：真实多供应商连通性矩阵仍属 ND32/后续任务。
- **同步增强**：定时/自动同步、逐条挑选、多 gist、API Key 入同步、系统钥匙串均不在本项。
- **头像**：远端头像加载作为可选展示增强；无图片加载或加载失败时使用默认图标与名称，不影响账号态。
