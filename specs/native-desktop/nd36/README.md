# ND36 Hooks 与 workspace 信任管理

**状态：已完成单窗口竖切（2026-12-11；真实 Host 全矩阵、多窗口与远端未验收）。**
实现文件：`contracts/capability_hooks.go`、`contracts/capability_hooks_config.go`、`ports/hooks.go`、`transport/hooks_client.go`、`transport/allowlist.go`、`app/hooks_settings.go`、`app/hooks_settings_ops.go`、`ui/workbench/settings_hooks.go`、`ui/workbench/settings_hooks_form.go`、`ui/workbench/settings_hooks_plugin.go`、`cmd/zcode-native/workbench_capabilities.go`、`cmd/zcode-native/workbench_plugins.go`、`cmd/zcode-native/workbench.go`、`cmd/zcode-native/workbench_runtime_close.go`。测试：`contracts/capability_hooks_test.go`、`transport/hooks_client_test.go`、`app/hooks_settings_test.go`、`ui/workbench/settings_hooks_test.go`。范围：原生设置页 `hooks` 分区。

## 1. 范围与明确边界

本项只改原生应用（`apps/zcode-native`）。不修改 `packages/**`、`apps/zcode-cli`、经典客户端数据或生产配置。Hook 配置文件、legacy `settings.json`、workspace trust store 与 bundle/declaration digest 的事实源仍是 Host `hooks` 服务（内部读取 `~/.zcode`、`~/.agents`、`~/.claude`、workspace `zcode.json`/`.zcode/config.json` 与 `security/workspace-hook-trust-v1.json`）。

### 1.1 本轮实现范围

1. **Hooks 列表（`hooks`）**：读取 `hooks.loadHooks`；按作用域（用户 / 当前工作区）与来源（安装目录、legacy 兼容源、插件）分组；搜索；
   展示 event / matcher / type / command / args / timeout / enabled / 来源路径 / 可编辑性。
2. **声明来源与内容 digest**：展示 `location`（source/scope/directoryPath）、`configuredState` 四道 gate、
   `workspaceHook.bundleDigest` 与 `hookDeclarationDigest`；`trustStoreCorrupt=true` 时显式提示并说明全部持久信任按未授权处理。
3. **启停 / 新建 / 修改 / 删除**：只对 `editable != false` 的 zcode 用户/工作区 Hook 开放；写操作通过 `hooks.saveHooks`
   提交完整列表，成功后重新读取；legacy（agents/claude）只读，不提供导入（见 §1.2）。
4. **Workspace 信任**：对带 `workspaceHook` 的条目展示 trustState（`pending_trust`/`trusted_persistent`/`revoked`/`stale_digest`/`blocked_*`），
   未授权条目不能直接启用；单项 `Trust` 调用 `hooks.grantWorkspaceHookTrust`，只以 Host 返回的 `accepted=true` 为成功，
   失败显示 reasonCode 解释；成功后重新读取列表，不本地伪造 `trusted_persistent`。
5. **拒绝与解释状态**：`grantWorkspaceHookTrust` 的 reasonCode（bundle changed / snapshot mismatch / policy / corrupt store / config unreadable）
   映射为可读说明；保存或信任失败保留旧投影并显示错误。
6. **插件 Hook 只读展示**：从 ND34 `PluginStoreController` 的插件概览读取 `hookDetails`，按插件分组只读展示；
   插件启停/更新导致声明变化时由 Host discovery 重新计算 digest，旧 trust 不再匹配。

### 1.2 明确不实现（登记边界）

- 撤销信任的写入口不在本分区重复实现：已有活动审查 flow 时撤销仍走 ND16 审查面板的 `revokeWorkspaceHookTrust`
  （flow + reviewItemIds 或 non-flow + declarationDigests）；本分区只消费 ND16 投影与 trustState，不创建第二套审核状态。
- legacy 兼容源（`~/.agents/settings.json`、`~/.claude/settings.json`）的导入到 zcode 配置不在本轮；只读展示。
- 插件 Hook 的编辑/启停、插件声明变更通知的主动订阅不在本轮；进入/刷新分区时重新读取 Host 投影。
- 多窗口广播、远端 workspace、手机同时审核的端到端矩阵、macOS/Linux 专项与真实 Host 全矩阵未在本轮验收。

### 1.3 与既有任务衔接

- **ND16**：会话内 `workspaceHookReview` 弹层、pendingItems 的信任/撤销、`workspaceHookAdmission` 提示条保持为唯一审查入口；
  本分区展示同一 `trustState`，不复制 review request 状态机。
- **ND31**：把 `hooks` 分区从占位改为 `Implemented = true`，沿用 `SettingsController` 的“上次分区”与面包屑；不新增第二套设置导航。
- **ND34**：插件 Hook 明细来自插件商店概览；插件生命周期成功后，窗口装配把插件 change hook 接到
  `HooksSettingsController.RefreshWorkspace`（只刷新匹配目标），重新读取以获取新 bundle digest；
  旧 digest 对应的 trust 由 Host 判为不匹配，不会被复用。
- **ND35**：沿用 capability 控制器的目标切换重置、单飞 busy、generation 守卫、写后重读与 `Close` 语义。

## 2. 唯一所有者与事件顺序

| 事实 | 唯一所有者 | 原生职责 |
| --- | --- | --- |
| Hook 配置文件与 legacy 配置 | Host `hooks` 服务 | 只读列表；写操作只发 `saveHooks` |
| workspace bundle snapshot 与 digest | Host `hooks.loadHooks` | 只读展示，不本地计算 |
| trust store 与持久信任记录 | Host/Agent authority | 只发 `grantWorkspaceHookTrust`；不落盘、不本地补信任 |
| 审查 flow 与撤销 | ND16 会话投影与命令控制器 | 只读展示 trustState |
| 插件 Hook 明细 | ND34 `PluginStoreController` | 只读投影 |
| 分区 query/scope/详情/表单/确认弹层 | 原生 UI 局部状态 | 关闭设置或切换分区即丢弃 |
| 列表投影、busy 单飞、代际 | `HooksSettingsController` | 唯一投影 owner |
```text
原生 Hooks 分区 UI
  │ 只读取 Snapshot，只发控制器命令
  ▼
HooksSettingsController
  │ 单飞 busy、generation 守卫、Close 取消、写后重读
  ▼
transport（hooks，allowlist 内）
  ▼
窗口 base Host
  └─ IHooksService
       ├─ loadHooks / saveHooks（文件事实）
       └─ grantWorkspaceHookTrust → Agent authority（trust store）
```

```mermaid
sequenceDiagram
  participant U as 原生 Hooks UI
  participant C as HooksSettingsController
  participant H as Host hooks 服务
  participant A as Agent authority

  U->>C: EnsureLoaded(target)
  C->>H: hooks.loadHooks
  H-->>C: hooks + workspaceHookSnapshot + trustStoreCorrupt
  C-->>U: Snapshot（列表/trustState/digest）
  U->>C: Trust(hookId)
  C->>H: hooks.grantWorkspaceHookTrust(bundleDigest, declarationDigest)
  H->>A: 重新发现 canonical snapshot 并写入 trust store
  A-->>H: accepted / reasonCode
  H-->>C: accepted / reasonCode
  alt accepted
    C->>H: hooks.loadHooks（写后重读）
  else rejected
    C-->>U: 保留旧投影 + reasonCode 解释
  end
```

规则：

- 编辑/保存 Hook **不等于**授权执行；保存后旧 digest 对应的信任不会复用，列表仍显示 `pending_trust`/`stale_digest`。
- `trustStoreCorrupt=true` 时所有持久信任按未授权处理；UI 不得根据文件内容猜测信任。
- 信任命令必须携带列表返回的 `bundleDigest` 与 `hookDeclarationDigest`，且 `workspaceHook.workspaceIdentity` 必须等于当前目标 key。
- 信任/保存期间切换目标：结果按 generation 丢弃，不覆盖新目标投影。

## 3. 协议表

所有调用沿用 classic 服务的 camelCase 方法名，参数为单个对象。

| 原生方法 | Host 方法 | 关键参数 | 结果 |
| --- | --- | --- | --- |
| `Load` | `loadHooks` | workspacePath, workspaceIdentity? | `{hooks, hooksEnabled, workspaceHookSnapshot?, trustStoreCorrupt?}` |
| `Save` | `saveHooks` | workspacePath, workspaceIdentity?, hooks | `void` |
| `GrantTrust` | `grantWorkspaceHookTrust` | workspacePath, workspaceIdentity?, bundleDigest, hookDeclarationDigest | `{accepted, reasonCode?}` |

Hook 条目沿用 `@zcode/shared` 的 `Hook`：

- `id/event/type/command/enabled` 必填；`matcher/args/async/shell/statusMessage/timeout/custom` 可选。
- `editable` 缺省按“无 location 或 location.source=zcode”解释。
- `configuredState {sourceRootEnabled, declarationEnabled, runtimeHooksEnabled, configuredEnabled, sourcePath}`。
- `workspaceHook {reviewItemId, workspaceIdentity, bundleDigest, hookDeclarationDigest, sourceFileIndex, trustState?, ...configuredState}`。
- `location {source, scope, directoryPath, projectPath?}`。

## 4. 状态机

### 4.1 通用

- `loading=true` 且无缓存：显示加载；有缓存：刷新保留旧列表。
- `loaded` 仅在成功解析并通过 `Validate` 后置位；失败保留上次成功投影并记录 `error`。
- 写入 busy 键：`hook:save:<new|id>`、`hook:delete:<id>`、`hook:toggle:<id>`、`hook:trust:<id>`；busy 期间该分区写按钮禁用，不自动排队。
- 任何异步结果写回前比对 generation/target key；迟到结果丢弃。
- `Close` 取消在途 RPC、递增 generation、等待 worker 退出。
- 写操作成功后重新读取列表，不以返回值拼装第二份列表；插件声明变化由装配处的插件 change hook 调用 `RefreshWorkspace`。

### 4.2 列表与作用域

- 用户页 = `location.scope=user`（含 legacy user）；工作区页 = `location.scope=project`（含只读上游 `zcode.json`）。
- `editable=false` 的 zcode 工作区 Hook 只读，但仍可逐条 Trust。
- 插件 Hook 没有 location，按 ND34 插件概览分组展示，scope 未知时两页都保留并标注未知。
- 排序：editable zcode → 只读上游 zcode → legacy → plugin；同组按 event、命令、id 稳定排序。

### 4.3 写操作

- 新建：默认 `storageLevel=user`；工作区页默认 `project` 且必须打开工作区。
- 修改/删除/启停：只接受 `editable != false` 的 hooks；使用列表返回的 id，不自行拼路径。
- 提交前把 UI 表单转换为 `Hook`，保留未知 `custom` 字段与 `location`；`saveHooks` 一次提交完整列表，由 Host 按 editable/location 过滤落盘。
- 保存失败：保留旧列表并显示错误；不本地应用乐观修改。

### 4.4 信任

- `requiresTrust(hook) = hook.workspaceHook != nil && trustState != trusted_persistent`；requiresTrust 时 Switch 强制关闭且禁用。
- `Trust` 只对带 workspaceHook 且 identity 匹配的条目可用；无 workspaceHook 的 legacy/用户级 Hook 不显示 Trust。
- 结果处理：`accepted=true` → 重新读取；`accepted=false` → 显示 reasonCode 解释，保持旧 trustState，等待用户刷新或重新审核。
- `trustStoreCorrupt=true`：显示损坏提示，所有 workspace Hook 按未授权展示；Trust 仍可尝试，由 Host 决定是否可恢复。

## 5. UI 映射

- 侧栏分区标签：Hooks。
- 顶部：作用域按钮（用户 / 工作区）、搜索、刷新、新建。
- 提示条：损坏 trust store、存在待信任 Hook 的风险说明、拒绝 reasonCode。
- 列表：分组标题 + 行（event、命令、来源路径、trustState 标记、Trust、启停、查看）。
- 详情：id、来源路径、configuredState、bundle/declaration digest、trustState、可编辑/只读原因、编辑/删除。
- 表单：event、type（command/process）、matcher、command、args（一行一个）、async、shell、statusMessage、timeout、enabled、
  storageLevel（user/project）、custom JSON（必须是对象）。
- 插件分组：插件名 + 只读 Hook 行（event、命令、sourcePath、runnable 标记）。
- 复用 `settingsButton`、`settingsLabel`、`settingsNamedButton`、`controls.TextInput`、`controls.TextArea`；不引入富文本或远程图片。
- 关闭设置或切换分区重置 hooks 局部状态。

## 6. 验收场景

1. 列表：用户/工作区作用域、来源分组、搜索、legacy 只读、插件只读、trustState 与 digest 展示。
2. 写操作：新建 user/project Hook、修改、删除确认、启停；写后列表来自 Host 重读；legacy/插件无写入口。
3. 信任：requiresTrust 行禁用启停；Trust 只提交 digest；accepted 后重读显示 trusted_persistent；rejected 显示 reasonCode 且不本地变信任。
4. Fail-closed：`trustStoreCorrupt=true` 显示损坏提示且不展示 trusted；修改声明后旧信任不复用（Host 返回 pending/stale）。
5. 并发：busy 单飞；目标切换/迟到结果丢弃；`Close` 取消在途并等待 worker。
6. 插件：插件 Hook 只读展示；插件概览刷新后分组更新。

## 7. 测试分层与门禁

### 7.1 测试分层（先补测试）

- `contracts`：DTO `Validate`、scope/来源分组与搜索、trustState 判定、HookConfig→Hook 构造、保存列表序列化、trust 请求/结果校验。
- `transport`：方法名/参数形状/结果解析/错误包装；allowlist 含 `hooks`。
- `app`：加载单飞、写 busy、generation 丢弃迟到结果、写后重读、rejected reasonCode、`RefreshWorkspace`、`Close` 等待 worker。
- `workbench`：headless 分区渲染、作用域/搜索、Trust/启停、详情、创建/编辑/删除、损坏提示与插件只读。

### 7.2 必需门禁

`pnpm native:build`、`pnpm native:vet`、`pnpm native:test`、`pnpm native:fmt-check`、`pnpm typecheck`、`pnpm lint`、`pnpm architecture:check --changed`。

### 7.3 延后边界

- 真实 Host 的全矩阵需要 `ZCODE_NATIVE_HOST_RUNTIME/BUNDLE/VERSION`；缺失时集成测试跳过并如实记录。
- 多窗口广播、远端 workspace、手机同时审核矩阵、macOS/Linux 专项、legacy 导入与插件 Hook 编辑不纳入本轮。

## 8. 交付证据（2026-12-11）

已交付 Hooks 分区与 workspace 信任的单窗口竖切：

- **contracts**：`HookView` / `HookListResult` / `WorkspaceHookSnapshotRef` 严格解码与校验；
  `IsEditable` / `IsReadOnlyZCode` / `IsCompatibility` / `RequiresTrust` / `Trustable` 与 classic 规则一致；
  来源分组排序、scope/search 过滤、`HookConfig` 校验与 `NewHookFromConfig`/`WithConfig`（保留 Host 来源与 trust 事实）、
  custom JSON 对象解析、单项 trust 请求/结果校验、reasonCode 中文解释。
- **transport**：`hooks` 客户端（`loadHooks` / `saveHooks` / `grantWorkspaceHookTrust`），`hooks` 已加入默认 allowlist；
  保存提交完整列表，信任只传 bundle/declaration digest。
- **app**：`HooksSettingsController` 唯一投影 owner，具备目标切换重置、单飞 busy、generation 丢弃迟到结果、
  写后重读、trust 只以 `accepted=true` 为成功、拒绝 reasonCode 保留、`Close` 取消并等待 worker；
  `RefreshWorkspace` 供插件变更后只刷新匹配目标。
- **workbench**：`hooks` 分区接入设置导航（`Implemented = true`），包含用户/工作区作用域、搜索、风险提示、
  trust store 损坏提示、安装目录/上游只读/兼容源/插件只读分组、详情（digest/gate/trustState）、
  新建/编辑/删除/启停与单项 Trust；未信任条目禁用启停，legacy 与插件无写入口。
- **cmd**：capability 装配新增 Hooks 控制器；无 Host 时构造但不注入视图；退出时在 ND35 之后统一 `Close`；
  插件 change hook 同时失效 mention 目录并刷新匹配目标的 Hooks 投影。

门禁结果：

```text
pnpm native:build        通过
bash scripts/native/go-native.sh vet ./...    通过
bash scripts/native/go-native.sh test ./...   通过
pnpm native:fmt-check    通过（gofmt OK）
pnpm typecheck           通过
pnpm lint                0 errors / 69 条既有 warning
pnpm architecture:check --changed   0 violation
```

明确未验收：真实 Host 的 Hook 文件写盘、workspace trust store 写入与损坏恢复、真实会话/手机同时审核矩阵；
多窗口、远端 workspace、macOS/Linux、legacy 导入与插件 Hook 编辑仍按 §1.2/§7.3 延后。
