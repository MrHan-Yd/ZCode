# ND35 Skills、Subagents、commands 与 MCP 配置

**状态：已完成单窗口竖切（2026-12-11；真实 Host 全矩阵、远端与平台专项未验收）。** 实现文件：`contracts/capability_*.go`、`ports/capability.go`、`transport/{skills,subagents,commands_settings,mcp_settings}_client.go`、`app/{skills,subagents,commands,mcp}_settings.go`、`ui/workbench/settings_{capabilities,skills,subagents,commands,mcp,mcp_form}.go`、`cmd/zcode-native/workbench_capabilities.go`。测试：`contracts/capability_contracts_test.go`、`transport/capability_clients_test.go`、`app/capability_settings_test.go`、`ui/workbench/settings_capabilities{,_fakes}_test.go`。验证证据见 §8。范围：原生设置页 `skill`、`subagents`、`commands`、`mcp` 四个分区。

## 1. 范围与明确边界

本项只改原生应用（`apps/zcode-native`）。不修改 `packages/**`、`apps/zcode-cli`、经典客户端数据或生产配置。Skills/Subagents/commands 的文件事实源仍是 Host 服务与 `~/.zcode`、workspace 目录；MCP 配置事实源是 Host `mcp-sync` 服务与用户目录/工作区配置文件。

### 1.1 本轮实现范围

1. **Skills（`skill`）**：读取 `skills.list`；按 scope（workspace/user/plugin）分组、搜索；详情展示名称/描述/路径/来源/元数据；启停；删除（二次确认，仅 workspace/user）；复制到通用目录、从通用目录移除；展示 diagnostics 与 `capability.userScopeAvailable`。
2. **Subagents（`subagents`）**：读取 `subagents.list`；用户/工作区 scope 切换与搜索；按 built-in/user/plugin 分组；详情；user/workspace 自定义 agent 的创建、编辑、删除；user agent 启停；built-in 与 plugin agent 只读（保留模型覆盖的只读展示，编辑入口不在本轮）。
3. **Commands（`commands`）**：读取 `commands.list`；用户/工作区分段与搜索；user command 创建、编辑、删除、启停；plugin command 只读；创建/编辑支持 user/project 存储级别；展示 `capability.userScopeAvailable`。
4. **MCP（`mcp`）**：读取 `mcp-sync.loadMcpFromUserDirectory` 得到 servers；读取 `mcp-sync.listWorkspaceMcpServerStatuses` 得到运行态；列表展示 source/scope/enabled/status/toolCount/failureKind/error/authorization；新增、编辑、删除、启停；手动刷新状态；stdio/http/sse 的基础配置字段与 timeout；插件/用户/工作区来源与位置只读展示。

### 1.2 明确不实现（登记边界）

- Skills：外部 Agent 导入（`SkillsImportDialog`）、远端 skill sync、配置同步上传/下载/备份还原；本轮只保留本地列表与本地写操作。
- Subagents：模型/思考等级覆盖控件（built-in 与 plugin）、配置同步（gist）、外部导入；本轮编辑自定义 agent 时保留既有 `modelSelection`，新建不强制设置模型。
- Commands：外部 Agent 导入、命令同步、prompt library（独立分区，ND35 不覆盖）。
- MCP：OAuth 授权流程发起/回跳、插件提供的 MCP 只读分组、legacy common MCP 迁移、远端 `mcp-sync`、逐 server 连接测试按钮；本轮只读取状态并写配置。
- 多窗口广播、远端 workspace 的 capability 管理、macOS/Linux 专项与真实 Host 全矩阵未在本轮验收。

### 1.3 与既有任务衔接

- **ND31**：把 `skill`、`subagents`、`commands`、`mcp` 四个分区从占位改为 `Implemented = true`，沿用 `SettingsController` 的“上次分区”与面包屑；不新增第二套设置导航。
- **ND13**：capability 写操作成功后调用 `MentionController.Invalidate(workspaceKey)`，让 `$`/`/`/`@` 候选重新发现 Skills/commands/subagents；不复制 mention 目录。
- **ND34**：插件提供的 Skills/commands/subagents/MCP 在列表中按 plugin 来源只读展示；插件生命周期成功后已由 ND34 失效 mention 目录，本节不重复订阅插件事件。

## 2. 唯一所有者与事件顺序

| 事实 | 唯一所有者 | 原生职责 |
| --- | --- | --- |
| Skills 文件、启用状态、plugin 技能 | Host `skills` 服务 | 只读列表；写操作只发命令 |
| Subagent Markdown 与 `agents-state.json` | Host `subagents` 服务 | 只读列表；写操作只发命令 |
| Commands Markdown 与启用状态 | Host `commands` 服务 | 只读列表；写操作只发命令 |
| MCP 配置文件与启用状态 | Host `mcp-sync` 服务 | 只读加载；写操作只发命令 |
| MCP 运行态（握手/toolCount/failure） | Host `mcp-sync.listWorkspaceMcpServerStatuses`（内部走 agent `mcp/list`） | 只读状态投影，不本地探测 |
| 页面 query/segment/表单草稿/确认弹层 | 原生 UI 局部状态 | 关闭设置或切换分区即丢弃 |
| 四个分区的列表投影、busy 单飞、代际 | 四个原生控制器 | 各自唯一投影 owner |

```text
原生设置分区 UI
  │ 只读取 Snapshot，只发控制器命令
  ▼
Skills/Subagents/Commands/MCPSettings Controller
  │ 单飞 busy、generation 守卫、Close 取消、change hook
  ▼
transport（skills / subagents / commands / mcp-sync，allowlist 内）
  ▼
窗口 base Host
  └─ ISkillsService / ISubagentsService / ICommandsService / IMcpSyncService
```

## 3. 协议表

所有调用沿用 classic 服务的 camelCase 方法名，参数为单个对象。

### 3.1 `skills`

| 原生方法 | Host 方法 | 关键参数 | 结果 |
| --- | --- | --- | --- |
| `List` | `list` | workspacePath, workspaceIdentity?, provider=`glm` | `{skills, capability, diagnostics}` |
| `SetEnabled` | `setEnabled` | skillId, enabled, scope?, provider=`glm`, workspacePath | `void` |
| `CopyToCommon` | `copyToCommon` | skillId, workspacePath | `{newPath}` |
| `RemoveFromCommon` | `removeFromCommon` | skillId, workspacePath | `void` |
| `Delete` | `deleteSkill` | skillId, workspacePath | `void` |

### 3.2 `subagents`

| 原生方法 | Host 方法 | 关键参数 | 结果 |
| --- | --- | --- | --- |
| `List` | `list` | workspacePath, workspaceIdentity?, provider=`glm`, mode=`settingsUserOnly`/`allRuntimeScopes` | `{agents, userAgents, pluginAgents, capability, diagnostics}` |
| `SetEnabled` | `setEnabled` | agentId, enabled | `void` |
| `Create` | `createAgent` | config, provider=`glm`, scope, workspacePath?, workspaceIdentity? | `{agent}` |
| `Update` | `updateAgent` | agentId, config, oldFilePath?, provider=`glm`, scope, workspacePath? | `{agent}` |
| `Delete` | `deleteAgent` | agentId, filePath | `void` |

### 3.3 `commands`

| 原生方法 | Host 方法 | 关键参数 | 结果 |
| --- | --- | --- | --- |
| `List` | `list` | workspacePath?, workspaceIdentity?, agentSource=`zcodeAgent` | `{commands, userCommands, pluginCommands, capability}` |
| `Create` | `writeCommandFile` | config, agentSource=`zcodeAgent`, storageLevel, workspacePath? | `{command}` |
| `Update` | `updateCommandFile` | commandId, config, oldFilePath?, agentSource, storageLevel, workspacePath? | `{command}` |
| `Delete` | `deleteCommandFile` | commandId, filePath, agentSource | `void` |
| `SetEnabled` | `setCommandEnabled` | commandId, filePath, enabled, agentSource | `void` |

### 3.4 `mcp-sync`

| 原生方法 | Host 方法 | 关键参数 | 结果 |
| --- | --- | --- | --- |
| `Load` | `loadMcpFromUserDirectory` | workspacePath? | `{servers: NativeMcpServerRecord[]}` |
| `Save` | `saveMcpToUserDirectory` | action=`upsert`/`delete`/`set-enabled`, source=`zcodeagentmcp`, name, config?, enabled?, projectPath?, location? | `void` |
| `Statuses` | `listWorkspaceMcpServerStatuses` | workspacePath, workspaceIdentity?, mcpServers?, mode=`status` | `{statuses: Record<string, snapshot>}` |

## 4. 状态机

### 4.1 通用

- `loading=true` 且无缓存：显示加载；有缓存：刷新保留旧列表。
- `loaded` 仅在成功解析并通过 `Validate` 后置位；失败保留上次成功投影并记录 `error`。
- 每个分区一个 busy 键（如 `skill:toggle:<id>`），busy 期间该分区写按钮禁用，不自动排队。
- 任何异步结果写回前比对 generation/scope key；迟到结果丢弃。
- `Close` 取消在途 RPC、递增 generation、等待 worker 退出。
- 写操作成功后重新读取列表，不以返回值拼装第二份列表。
- 写操作成功后触发 change hook，失效 ND13 mention 目录。

### 4.2 Skills

- scope 过滤：all/workspace/user/plugin；plugin 条目只读（可启停，不允许删除/复制）。
- `capability.userScopeAvailable=false`：隐藏 user 作用域写入口并显示 Host 原因。
- diagnostics 按 severity 展示；错误诊断不阻止已发现技能展示。

### 4.3 Subagents

- 用户页 `mode=settingsUserOnly`；工作区页 `mode=allRuntimeScopes`。
- 列表投影：非 plugin 的 `agents` + `pluginAgents`（一文件一条）。
- 启停只对 `source=user && scope=user` 开放；其它来源显示只读标记。
- built-in/plugin 只读；编辑表单不修改其文件。
- 创建/更新必须带 `provider=glm`；`scope` 由当前分段决定（user/workspace）。
- 删除与更新使用列表返回的 `id`/`path`，不自行拼路径。

### 4.4 Commands

- 列表投影同时保留 `commands`/`userCommands`/`pluginCommands`，UI 以 `commands` 为全集并按 source 分组。
- 启停与删除对 `source=user` 开放；plugin command 只读并展示所属插件。
- 创建默认 `storageLevel=user`；工作区页默认 `project` 并带 workspacePath。
- 重命名使用 `oldFilePath`；删除使用服务返回的 `filePath`。

### 4.5 MCP

- 列表 = `loadMcpFromUserDirectory` 的 servers，按 `source|scope|name` 去重与排序；`enabled` 缺省视为 true。
- 状态在首次加载后异步刷新；手动刷新重发 `mode=status`（不主动 connect 全部 server，避免卡住设置页）。
- 状态按 server name 匹配；无状态显示 unknown。
- 启用/停用写 `action=set-enabled`；新增/编辑写 `action=upsert`；删除写 `action=delete`；成功后重新加载列表并刷新状态。
- 保存字段：stdio 的 command/args/env；http/sse 的 url/headers；共同 timeoutMs。未知字段不丢弃（编辑时保留原 config 的其它键）。
- authorization 存在时展示授权进行中，不自动打开浏览器（OAuth 启动不在本轮）。

## 5. UI 映射

- 侧栏四个分区标签：Skills / 子代理 / 命令 / MCP。
- 顶部：搜索框、scope/分段、刷新、新建（subagents/commands/mcp）。
- 列表：分组标题 + 行（名称、状态/来源、启停、编辑/删除/详情）。
- 详情：路径、作用域、来源、描述/正文、诊断/状态、只读原因。
- 弹层：删除确认、创建/编辑表单、MCP 配置表单。
- 复用 `settingsButton`、`settingsLabel`、`settingsNamedButton`、`controls.TextInput`、`controls.TextArea`；不引入富文本或远程图片。
- 关闭设置或切换分区重置四个分区的局部状态。

## 6. 验收场景

1. Skills：列表/分组/搜索/scope 过滤；启停；删除确认；复制/移除通用目录；plugin 只读；diagnostics 与 capability 展示。
2. Subagents：用户/工作区分段；搜索；built-in/user/plugin 分组；创建/编辑/删除自定义 agent；user 启停；built-in/plugin 只读；列表按 Host 重读。
3. Commands：分段/搜索；user 创建/编辑/删除/启停；project storageLevel；plugin 只读；重命名后列表一致。
4. MCP：加载 servers；状态刷新/未知；启用/停用；新增/编辑/删除；stdio 与 http/sse 字段；失败详情与授权中状态；状态探测不阻塞列表。
5. 写操作 busy 单飞；失败保留旧列表并显示错误；关闭设置/重启窗口控制器 `Close` 取消在途 RPC。
6. 写操作成功后 mention 目录失效（change hook 调用）。

## 7. 测试分层与门禁

### 7.1 测试分层（先补测试）

- `contracts`：DTO `Validate`、列表 join/排序/分组/搜索、model selection 解析、MCP config 归一与状态匹配。
- `transport`：方法名/参数形状/结果解析/错误包装；allowlist 含 `skills`、`subagents`、`commands`、`mcp-sync`。
- `app`：加载单飞、write busy、generation 丢弃迟到结果、change hook、Close 等待 worker。
- `workbench`：headless 分区渲染、搜索/分段、详情、创建/编辑/删除、MCP 表单与状态。

### 7.2 必需门禁

`pnpm native:build`、`pnpm native:vet`、`pnpm native:test`、`pnpm native:fmt-check`、`pnpm typecheck`、`pnpm lint`、`pnpm architecture:check --changed`。

### 7.3 延后边界

- 真实 Host 的全矩阵需要 `ZCODE_NATIVE_HOST_RUNTIME/BUNDLE/VERSION`；缺失时集成测试跳过并如实记录。
- 多窗口广播、远端 workspace、macOS/Linux 专项、OAuth 回跳、插件 MCP 分组、外部 Agent 导入与同步不纳入本轮。

## 8. 交付证据（2026-12-11）

已交付四个分区的原生竖切：

- **contracts**：`CapabilityTarget`（UI 身份与 mention workspace key 分离）、Skills/Subagents/Commands/MCP 的严格 DTO、搜索/排序/分组、模型选择 `provider/model$level` 解析与 classic `options.reasoningLevel` 编解码、MCP 配置合并与 `KEY=VALUE`/行列表解析。
- **transport**：`skills` / `subagents` / `commands` / `mcp-sync` 四个客户端；`mcp-sync` 用 `mode=status` 只读状态；四个 channel 已加入默认 allowlist。
- **app**：四个控制器各自唯一投影 owner，具备目标切换重置、单飞 busy、generation 丢弃迟到结果、写后重读、change hook、`Close` 取消并等待 worker。
- **workbench**：四个分区接入设置导航（`Implemented = true`），包含搜索、scope/分段、列表、详情、创建/编辑/删除、启停与 MCP 配置表单；关闭设置或切换分区重置局部状态。
- **cmd**：`newCapabilityControllers` 装配；无 Host 时控制器仍构造但不注入视图；退出顺序在 ND34 之后统一 `Close`；写成功后按 `MentionKey()` 失效 ND13 目录。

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

明确未验收：真实 Host 的 Skills/commands 写盘、子代理 Markdown 创建、MCP 配置文件落盘与真实握手状态矩阵；多窗口、远端 workspace、macOS/Linux、插件 MCP 分组、OAuth 回跳与外部 Agent 导入/同步仍按 §1.2/§7.3 延后。
