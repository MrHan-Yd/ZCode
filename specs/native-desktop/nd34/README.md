# ND34 插件商店、来源与完整生命周期

**状态：已完成单窗口竖切（2026-12-11）。** 实现文件：`contracts/plugin_store*.go`、`ports/plugin_store.go`、`transport/plugin_store_client*.go`、`app/plugin_store*.go`、`ui/workbench/settings_plugin_store*.go`、`cmd/zcode-native/workbench_plugins.go`。测试：`contracts/plugin_store_test.go`、`transport/plugin_store_client_test.go`、`app/plugin_store_test.go` + `app/plugin_store_fakes_test.go`、`ui/workbench/settings_plugin_store_test.go` + `settings_plugin_store_fakes_test.go`。真实 Host 生命周期、CDN zip/hash、离线/重启、多窗口/远端与平台专项未在本轮验收。

## 1. 范围与明确边界

本项只改原生应用（`apps/zcode-native`）。不得修改 `packages/**`、`apps/zcode-cli`、经典客户端数据或生产配置；插件安装/启停/配置的事实源仍是 Host 进程与 `~/.zcode` 插件目录。

### 1.1 本轮实现范围

1. **商店概览**：读取 `plugin-management.getPluginsOverview`，投影市场源、可安装目录、已安装、可恢复内置、诊断与能力位。
2. **公开/个人分段与检索**：公开分段只展示官方市场（`zcode-plugins-official`）的 Featured 与分类区块；个人分段按市场分组；搜索横跨两个分段。已安装条单独展示并提供「管理已安装」入口。
3. **详情**：listing 优先、manifest/describe 回退的显示名/描述/作者/版本/分类/链接；组件分区（MCP/Skill/Command/Agent/Hook）；安装插件的权威 `components`；未安装候选按需 `describe` 并支持重试。
4. **完整生命周期**：安装、恢复内置、更新、卸载（二次确认）、启停、配置/重置配置、检查更新、手动刷新、市场源刷新/移除/新增。
5. **操作语义**：安装/更新/市场刷新使用 `operationId` + `onDynamicPluginOperationProgress` 投影；支持取消；单飞门禁；代际守卫；失败不覆盖旧概览。
6. **内置与孤立语义**：内置卸载由 Host 写播种抑制，重启不自动重装；可恢复内置走 `restoreBuiltin`；删除来源不卸载已有插件，孤立插件仍可启停/配置/卸载，重新添加同源恢复目录关联。
7. **目录自动刷新**：进入插件分区时对官方市场做 10 分钟节流后台刷新，只覆盖官方市场；手动刷新不受节流限制。
8. **示例提示词**：点击后关闭设置、将 `plugin://` canonical mention + 提示词预填到当前 workspace 的新任务草稿；只预填，不自动发送；未安装时先引导安装。

### 1.2 明确不实现（登记边界）

- 多窗口广播与跨窗口生命周期同步；每个窗口只投影自身 Host 结果。
- 远端 workspace 的插件安装/配置（商店固定管理本机 base Host 的 user inventory）。
- 插件图标/hero 图的远程加载；原生使用字母头像与文本降级，不新增网络图片管线。
- 拖拽安装源、GitHub 快捷登录式来源创建；原生只收文本来源与目录选择。
- 插件同步（SSH/远端 `plugin-sync`）、Hooks 信任审查（ND36）、MCP 运行状态页（ND35）。
- 更新自动下载、后台静默升级、依赖解析 UI；更新仍由 Host 执行并返回诊断。

### 1.3 与 ND31 / ND32 / ND33 的衔接

- ND31：本项把设置导航 `plugin` 分区从占位改为已实现（`Implemented = true`），沿用 `SettingsController` 的“上次分区”与面包屑，不新增第二套设置导航状态。
- ND32/ND33：不共享 Provider 配置状态；插件配置通过 `plugin-management.configure` 写入，Provider 页面不出现插件卡。
- ND13：插件生命周期成功后调用 `MentionController.Invalidate(workspaceKey)`，让 @ 插件的候选重新发现；不复制 mention 目录。

## 2. 唯一所有者与事件顺序

### 2.1 所有者

| 事实 | 唯一所有者 | 原生职责 |
| --- | --- | --- |
| 市场源、目录、安装记录、播种抑制 | Host `plugin-management` 进程 | 只读概览；写操作只发命令 |
| 插件包目录、manifest、运行时能力 | Host 插件运行时 | 不直接读写插件目录 |
| 操作取消与进度 | Host `plugin-operations`（operationId） | 只生成 operationId、订阅进度、调用 cancel |
| 页面导航/分段/搜索/详情/弹层 | 原生 UI 局部状态 | 关闭设置即丢弃 |
| 配置草稿与清空待提交选择 | 原生 UI 局部状态 | 保存时一次性提交 `options` + `clearOptionKeys` |
| 概览投影、busy 单飞、自动刷新节流 | 原生 `PluginStoreController` | 唯一投影 owner |
| 插件 mention 候选 | ND13 `MentionController` | 生命周期成功后 `Invalidate` |

### 2.2 总事件顺序

```text
原生插件设置 UI
  │ 只发命令、只渲染快照
  ▼
PluginStoreController（唯一原生投影）
  │ 单飞门禁、generation 守卫、operationId、自动刷新节流、Close 取消
  ▼
transport（plugin-management，allowlist 内）
  ▼
窗口 base Host
  └─ IPluginManagementService → zcode-agent 插件管理 client
       └─ plugins/*（插件进程拥有安装目录与运行时热更新）
```

### 2.3 生命周期时序

```text
UI                  Controller                       Host plugin-management
 │ 进入插件分区 ────▶ EnsureLoaded(target) ─────────▶ getPluginsOverview
 │ ◀─ 概览 ──────────┘
 │ 自动刷新（10min） ▶ AutoRefreshOfficial ──────────▶ updatePluginMarketplace(official, opId)
 │                    │                               └─ onDynamicPluginOperationProgress(opId)=refreshing
 │                    └─ 成功后重新 overview
 │ 安装 ────────────▶ Install(opId) ────────────────▶ installPlugin(scope=user)
 │ ◀─ busy/诊断 ─────┘ ◀───────────────────────────── 完成后重新 overview
 │ 取消 ────────────▶ Cancel(opId) ─────────────────▶ cancelPluginOperation(opId)
 │                    │ 本地 generation++；迟到结果丢弃
 │ 启停 ────────────▶ SetEnabled ───────────────────▶ setPluginEnabled(scope=user)
 │ ◀─ 成功/失败 ─────┘ ◀───────────────────────────── 成功后重新 overview
 │ 配置保存 ────────▶ Configure(options,clear) ─────▶ configurePlugin
 │ ◀─ 诊断 ──────────┘ ◀───────────────────────────── 成功后重新 overview
```

要点：

1. 一个窗口同一时刻只允许一个写操作（busy 单飞）；busy 期间按钮禁用，不自动排队。
2. 所有写操作使用控制器生成的唯一 `operationId`；完成后必须重新读取 overview，不以返回值拼装第二份目录。
3. 取消只中止对应 `operationId` 的 Host 操作并递增本地 generation；旧结果不得覆盖新投影。
4. 自动刷新只更新官方市场；用户手动刷新 `updateMarketplace("")` 刷新全部来源，允许部分失败：展示 error 诊断但仍保留成功来源的重新概览。
5. 关闭设置不取消已提交的 Host 操作；关闭窗口由 `Close` 取消在途 RPC 并等待 worker。

## 3. 协议表（`plugin-management` channel）

所有调用沿用 classic `IPluginManagementService` 的 camelCase 方法名；参数为单个对象，`workspacePath`/`workspaceIdentity` 由当前活动 workspace 注入，`configScope`/`scope` 固定 `user`。

| 原生方法 | Host 方法 | 关键参数 | 结果 |
| --- | --- | --- | --- |
| `Overview` | `getPluginsOverview` | workspace, configScope=user | `marketplaces/availablePlugins/installedPlugins/restorableBuiltins/diagnostics/capability` |
| `AddMarketplace` | `addPluginMarketplace` | source, operationId | `marketplaces/diagnostics` |
| `RemoveMarketplace` | `removePluginMarketplace` | marketplace | 同上 |
| `UpdateMarketplace` | `updatePluginMarketplace` | marketplace? (空=全部), operationId | 同上 |
| `Install` | `installPlugin` | pluginName, marketplace, scope=user, operationId | `installedPlugins/dependencyClosure/diagnostics` |
| `Uninstall` | `uninstallPlugin` | pluginId, removeCache=true | `removedPlugin/diagnostics` |
| `Update` | `updatePlugin` | pluginId | 同 install |
| `RestoreBuiltin` | `restoreBuiltinPlugin` | pluginId | `pluginId/diagnostics` |
| `SetEnabled` | `setPluginEnabled` | pluginId, enabled, scope=user, operationId | `plugin/enabled` |
| `Configure` | `configurePlugin` | pluginId, options, clearOptionKeys?, scope=user | `pluginId/diagnostics` |
| `ResetConfig` | `resetPluginConfig` | pluginId, scope=user | `pluginId/diagnostics` |
| `ValidateSource` | `validatePlugin` | source | `ok/diagnostics/compatibility` |
| `Describe` | `describePlugin` | pluginName, marketplace | `components/diagnostics/metadata` |
| `Cancel` | `cancelPluginOperation` | operationId | `cancelled` |
| `WatchProgress` | `onDynamicPluginOperationProgress` | operationId（Listen 参数） | `{operationId,state:"refreshing"}` |

## 4. 状态机

### 4.1 概览

- `loading=true` 且无缓存：显示加载；有缓存：后台刷新保留旧列表，避免切换分区闪烁。
- `loaded` 只在成功解析并通过 `Validate` 后置位；失败保留上次成功概览并记录 `error`。
- `capability.supported=false`：显示 Host 给出的原因，不伪造空成功态。

### 4.2 busy 单写

| 操作 | busy 键 | 完成后 |
| --- | --- | --- |
| 添加/移除/刷新来源 | `marketplace:add/remove/update` | 重新 overview |
| 安装/恢复/更新/卸载 | `plugin:install/restore/update/uninstall:<id>` | 重新 overview |
| 启停 | `plugin:enable:<id>` | 重新 overview |
| 配置/重置 | `plugin:configure/reset:<id>` | 重新 overview + 清空草稿 |
| 手动刷新 | `marketplace:update:__all__` | 重新 overview |

### 4.3 诊断与错误

- `diagnostics`（error）来自操作回包时进入 `operationError`，并阻止把“部分成功”宣称为成功。
- 操作失败不覆盖旧 overview；`error` 与 `operationError` 分开渲染。
- 详情页插件 warning 诊断按 pluginId 过滤展示；不可解析来源的 `describe` 无组件 + error 诊断 → 详情可重试错误态。

### 4.4 取消

- 仅当有在途操作且 `operationId` 非空时可用。
- 调用 `cancelPluginOperation` 后本地 `CancelRequested=true`；结果返回时若 generation 已变化，直接丢弃。
- 取消不删除已安装文件；Host 负责原子安装/回滚。

## 5. 生命周期语义

1. **安装**：只有目录条目可安装；`installed` 为假且非 restorable。安装成功或失败均以 Host 诊断为准；成功后重新概览并失效 mention 目录。
2. **恢复内置**：`restorableBuiltins` 条目走 `restoreBuiltin`，不调用普通安装；恢复后播种抑制由 Host 清除。
3. **卸载**：先弹出确认（展示显示名）；确认后 `removeCache=true`。内置插件卸载后进入 restorable；非内置从已安装列表移除。
4. **孤立插件**：来源已删除但安装目录仍在的插件仍展示、可启停/配置/卸载，禁止更新；重新添加同一来源后按完整 ID 恢复目录关联（Host 行为，原生仅重新读取）。
5. **来源移除**：只移除目录，不卸载插件；官方市场不可移除。
6. **配置**：只展示 `userConfig`；`sensitive` 选项输入遮罩；布尔开关；`optionSources` 标识用户/工作区；保存一次性提交草稿与 `clearOptionKeys`，重置回默认。
7. **组件**：已安装用 `info.components`；未安装详情用 `describe`，失败可重试；组件顺序固定 MCP → Skill → Command → Agent → Hook。
8. **示例提示词**：点击已安装插件 → 关闭设置 → 在当前 workspace 的 root 草稿写入 `[ @显示名](plugin://id) 提示词`；不发送。未安装 → 先安装。

## 6. UI 映射

### 6.1 设置导航

- `plugin` 分区 `Implemented = true`；别名 `plugins` 保留。
- 面包屑：列表 → “插件”；详情 → “插件 / 显示名”；管理已安装 → “插件 / 管理已安装”。

### 6.2 列表页

- 顶栏：标题、搜索框、刷新按钮、市场源按钮、新建市场源按钮、错误条。
- 已安装条：字母头像 + 名称，更新角标可点击更新；右侧齿轮进入管理视图。
- 分段：公开 / 个人。
- 公开：Featured（官方 featured 名单顺序）→ 分类区块（未知分类原样，无分类归 Other 排最后）；分组默认展开，超过 6 个可收起/展开。
- 个人：按市场分组，最近刷新优先，空态提示；管理视图：插件行展示启停、作用域、版本、更新、卸载，可按全部/已启用/已停用筛选。

### 6.3 详情页

- 返回列表；头像、显示名、付费套餐标记（仅提示）、描述、来源缺失警告。
- 主操作：安装 / 恢复 / 更新 / 卸载 / 试用；已安装显示配置区。
- 信息区：开发者、分类、版本、官网/隐私/条款（仅 https，外部打开）。
- 高级区：rootPath、Hook 明细、warning 诊断。
- 配置区：输入/开关/清除/保存。

### 6.4 原生控件

- 复用 `settingsButton`、`ui.TextInput`、`controls.TextArea`；不引入富文本或远程图片。
- 所有异步结果通过控制器 `notify` 触发重绘；UI 不直接调用 gateway。

## 7. 验收场景

1. 概览：空来源/空目录/能力不支持/诊断错误分别可见；有缓存时刷新不闪烁。
2. 公开/个人分段、Featured、分类排序、搜索命中名称/ID/描述/市场/作者。
3. 已安装条与更新角标；管理视图启停、筛选、更新、卸载。
4. 生命周期：安装→概览→磁盘（Host 负责）→mention 失效；更新/恢复/卸载/来源移除/孤立插件。
5. 内置卸载→restorable→重启仍为 restorable（Host 播种抑制）；恢复后回到已安装。
6. 来源：新增、刷新单个、刷新全部、移除（官方不可移除）；刷新部分失败保留成功来源并显示错误。
7. 配置：敏感/布尔/数值/文本、清空、重置、保存后重新概览；保存失败保留草稿。
8. 取消：安装中取消，Host 调用一次 cancel，迟到结果不覆盖；关闭设置不影响在途操作。
9. 自动刷新：10 分钟内重复进入只触发一次；手动刷新不受限。
10. 示例提示词：预填 `plugin://` mention 且不发送；未安装先安装。

## 8. 测试与延后边界

### 8.1 测试分层（实现时先补测试）

- `contracts`：DTO `Validate`、概览 join、排序/分组/搜索、显示名/描述本地化、更新可用性。
- `transport`：方法名/参数形状/结果解析/错误包装；allowlist 含 `plugin-management`。
- `app`：概览加载单飞、写操作 busy、诊断→错误、取消 generation、自动刷新节流、Close 取消 worker。
- `workbench`：headless 分区导航、列表/分段/搜索、详情、管理视图启停/卸载确认、来源弹层、配置草稿、试用预填。

### 8.2 必需门禁

`pnpm native:build`、`pnpm native:vet`、`pnpm native:test`、`pnpm native:fmt-check`、`pnpm typecheck`、`pnpm lint`、`pnpm architecture:check --changed`。

### 8.3 延后边界

- 真实 Host 集成的安装/更新/取消矩阵需要 `ZCODE_NATIVE_HOST_RUNTIME/BUNDLE/VERSION`；缺失时集成测试跳过并如实记录。
- 多窗口广播、远端 workspace、macOS/Linux 专项、远程图标/hero 图、插件同步不纳入本轮。
