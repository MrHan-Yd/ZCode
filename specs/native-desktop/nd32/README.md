# ND32 模型供应商、目录与请求参数

## 1. 范围与产品规则

本项只改原生应用与独立 native Host 适配，不改经典客户端、`packages/**` 或 `apps/zcode-cli`。依赖 ND04（Host 通道）、ND20（会话模型意图）与 ND31（原生设置根/控制器纪律）。

用户已批准按重建任务书 ND32 范围自主推进。本轮交付单窗口、本地 Host 的模型供应商设置竖切：

- 设置页「模型供应商」只列自定义供应商（`group=standard-personal`）。没有自定义供应商时显示空态，不持续转圈；没有供应商入口时不渲染空分组标题。
- 保留「添加供应商」模板选择：智谱分组（`bigmodel-api`、`zai-api`、`bigmodel-standard-api`、`zai-standard-api`）与其他模板；其他分组首项是「创建自定义供应商」。模板来自 Host 当前 `ProviderSettingsView.providerTemplates`，原生端不维护第二份模板/模型清单。
- 供应商详情保留名称、启停、Base URL、API 格式、API Key、删除；API 格式覆盖 `anthropic-messages`、`openai-chat-completions`、`openai-responses`、`gemini-generate-content`。切换格式只写 `api.type`，不重写已有 URL、Key 或 headers。
- 模型列表来自当前 Provider 投影：模板内置模型可启停、测试、编辑参数、排序意图展示；个人模型可新增、改 ID、删除。模型完整 ID、能力、上下文/Token 限制、reasoning/tool/多模态全部读取 Host 的 catalog/规则解析结果，不在原生端硬编码模型或能力。
- 模型详情区分「智能配置（继承）」与「固定配置」：智能模式只继承，不改写隐藏字段；固定模式才编辑并提交当前合同允许的叶子（上下文窗口、最大输出 Token、图像/视频/PDF、结构化输出、原生联网搜索、对话中系统消息、推理等级及映射）。
- 模型目录与发送命令使用同一 Provider Registry：供应商/模型变更返回的 View 是唯一提交结果；成功后刷新设置页模型目录投影，使 Git 提交模型与后续发送意图看到同一组 provider/model。
- 供应商异常、认证、模型不存在、连接测试失败/取消均有明确状态；Key 的展示、编辑、清空不进入日志、错误文本或测试 fixture。

不交付（登记边界）：

- 内置账号/Coding Plan/Start Plan 入口与套餐购买、OAuth、账户余额属于 ND33/ND39；本轮侧栏只保留自定义供应商。
- 供应商级模型自动发现/导入当前 catalog 没有公开适配器入口；本轮使用模板内置模型与手工新增，绝不臆造模型列表。
- 客户端侧 1.2 秒空闲自动保存不移植；原生使用显式保存按钮与 Enter 提交。切换供应商保留各自未提交草稿；切换分区或关闭设置会丢弃草稿，不伪造已保存。
- 拖拽排序不移植；保留 Host 的 `providerOrder`/`modelOrder` 读取与展示顺序，原生不写新顺序。
- 真实多窗口同步、远端 workspace、手机远控、配置同步（ND33）与请求日志（ND38）不在本项。
- 连接测试只取消原生等待与投影，不声称中止 Host 内已开始的模型探测；该限制与 ND31 的 RPC PromiseCancel 语义一致。

## 2. 唯一所有者与事件顺序

```text
UI 草稿（名称/URL/Key/API 格式/模型参数）
  → ProviderSettingsController（唯一原生投影、单写门禁、代际守卫）
  → provider-settings RPC
  → IProviderSettingsService / ProviderSettingsFacade
  → ProviderConfigService + ProviderRegistryService（唯一持久权威）
  → 返回权威 ProviderSettingsView
  → 原生快照替换 → 重绘 → settings.LoadCatalog()（模型目录投影失效）

连接测试：
UI 先提交当前供应商草稿 → ProviderSettingsController.TestConnectivity
  → provider-settings.testModelConnectivity({workspacePath, providerId, modelId})
  → 目标 Environment 正式模型执行链
  → ProviderConnectivityResult → 按 provider/model 键投影；取消后丢弃迟到结果
```

- ProviderConfig 与 ProviderConfigRule 分开：`providerName`、`templateId`、`enabled` 属于规则元数据，不塞进 `config`。普通字段保存只发送稀疏 overlay 和显式 metadata 补丁。
- 原生不直接读写 provider 配置文件；不建立第二份 Registry，不把 `effectiveConfig` 当持久值回写。
- 所有写操作串行：上一操作未结束时拒绝新的写入（UI 显示「正在保存」并可重试），保证 `revision` 与模型编辑的 CAS 一致。任何迟到结果必须同时满足 controller 代际与操作身份才可替换投影。
- 每次成功 mutation 直接采用 Host 返回的 View，不额外推测；同时触发 `SettingsController.LoadCatalog()` 使模型目录与 Git 提交模型查询失效重读。
- 供应商设置服务是窗口 base Host 的本地配置 owner；不把 workspace path 传给 provider CRUD。只有连接测试使用当前本地 workspace 的 `workspacePath`/`workspaceIdentity`；没有本地 workspace 或未来远端 workspace 时拒绝测试，不回退写远端/全局配置。

## 3. 数据合同

### 3.1 ProviderSettingsView

严格读取以下字段；未知扩展字段忽略以兼容未来 Host，已知字段类型/枚举/非空/非负校验失败按协议错误拒绝：

```text
revision: integer
providerOrder: string[]
providerTemplates: [{ templateId, templateNameMap{zh-CN?, en-US?}, config: ProviderConfig }]
providers: [{
  providerId, providerName?, templateId?, enabled, executable,
  accountState?, effectiveBuiltinConfig?, personalConfig?, effectiveConfig,
  issues: [{ code, path: string[], message }],
  models: [{
    kind: "candidate", modelId, builtin,
    effectiveBuiltinConfig,
    personalExactConfig?,
    useRecommendedConfig?,
    effectiveConfig,
    enabled, executable, selectable,
    issues
  }]
}]
```

`ProviderConfig` 只投影本项消费的字段：`group`、`logo`、`access`、`api`、`builtinModelIds`、`personalModelIds`、`modelOrder`、`visibility`。

- `access.type`：`api-key`、`zhipu-coding-plan-api-key`、`zhipu-account`。Key 只在 `access.apiKey`；账号 access 只读取 `accountType`/`mode`/`entitled`。
- `api.type`：四种 API 格式；`api.baseUrl`、`api.headers` 原样保留，原生不编辑 headers。
- `ModelConfig`：`enabled`、`properties`（`requiresMfjsToolSchema`、`contextWindow`、`inputFormat`、`outputFormat`、`supportsToolCall`、`supportsJsonSchemaOutput`、`supportsNativeWebSearch`、`supportsMidConversationSystem`）、`optionSpecs`（`reasoningLevel{values,map}`、`maxOutputTokens{max,map}`）。不存在 temperature/topP 等额外参数，不新增。

### 3.2 写入请求

- 创建：`createPersonalProvider({templateId} | {providerName})`；模板/名称由 Host 校验并生成唯一 ID，原生不拼 ID。
- 供应商保存：`savePersonalProviderOverlay(providerId, config, metadata?)`
  - Host 的保存入口整体替换 personal overlay，不是字段级补丁。Controller 以当前权威 `personalConfig` 为基线，合并本次变更叶子后再提交，保留未修改的 Key/URL/headers 和模型成员以外的字段。
  - URL：`{api:{type: 当前或新格式, baseUrl}}`；格式切换只改 `api.type`，其余字段由基线保留。
  - Key：`{access:{type: 当前 access 类型, apiKey}}`；空串表示清空。
  - 名称/启停：仅显式变更时发送 `metadata.providerName`/`metadata.enabled`。
  - 不发送 `builtinModelIds`/`personalModelIds`；`group`、headers、`modelOrder` 等沿基线保留，由 Host 归一。
- 新增模型：`addPersonalModel(providerId, modelId, config, useRecommendedConfig)`。智能模式发送空/稀疏覆盖，固定模式发送完整手工叶子。
- 模型草稿：`savePersonalModelDraft({providerId, originalModelId, nextModelId, personalConfig, useRecommendedConfig, basedOnRevision})`；`basedOnRevision` 取 controller 当前 View revision。
- 启停模型：`setPersonalModelEnabled(providerId, modelId, enabled)`。
- 删除模型：`deletePersonalModel(providerId, modelId)`；内置模型不提供删除。
- 删除供应商：`deletePersonalProvider(providerId)`，UI 二次确认；成功后选择回落到第一张供应商卡片或空态。

## 4. 原生界面

- 「模型供应商」分区替换原占位。顶部为刷新与添加供应商；加载失败显示错误和重试。
- 左栏仅自定义供应商；显示名称或 ID、启停/可用状态。选中项不在栏内时回落到第一项。
- 右栏供应商详情：
  - 标题行：名称草稿（Enter/失焦提交，空名恢复）、启用开关（立即保存）、删除（确认对话框）。
  - 连接：Base URL、API 格式、API Key（默认隐藏，可切换显示）；显式「保存」与「撤销」处理文本草稿；保存失败保留草稿并显示可重试错误。
  - 状态与 issues 摘要；不可执行时明确提示，不把「不完整」显示为「已就绪」。
- 模型区：
  - 列表行显示模型 ID、上下文窗口、视觉能力标记、启停、测试、编辑、删除（仅个人模型）与不可用原因。
  - 添加/编辑模型使用模态框；「智能配置」开启时只展示继承值，关闭后编辑固定字段。保存失败保持对话框与草稿。
  - 测试按钮在供应商禁用时禁用并提示先启用；测试中显示进行中，可取消原生等待。结果按 provider/model 键展示，切换供应商不清除其他模型结果。
- 所有控件使用已有 `controls`/`settingsText`；密码 `.Password()`；不新增专用发送入口或模式选择器。

## 5. 密钥与错误

- `ProviderSettingsView` 为设置编辑需要包含真实 `apiKey`；原生只在 UI 草稿与提交参数中使用，不写入日志、错误文本、诊断 fixture 或提交说明。
- Controller 对 Host 错误做 Key 脱敏：若错误文本包含本次提交的 Key，替换为 `[redacted]`。Transport 解码失败不拼接原始 JSON。
- 空 Key 保存为空串（Host 语义为清除），不是删除 access 对象；UI 不提供单独的「删除 Key」按钮，清空即可。
- API 格式切换与启停保存失败时保留原投影与草稿；不得用乐观状态假装 Host 已接受。
- 连接测试的 `provider-unavailable`/`model-unavailable` 使用独立文案；其他错误显示 Host 消息，取消显示「已取消」，迟到结果不覆盖更新的测试状态。

## 6. 验收与测试（先写测试）

- contracts：View 合法 fixture、未知扩展字段兼容、错误枚举/缺失 ID/非法 issues 拒绝、模板本地化名、深拷贝。
- transport：getView/refresh/create/save/delete/addModel/saveDraft/setEnabled/deleteModel/test 的参数与 `null`/View 解码；无基线时格式切换补丁只含 `api.type`，有基线时合并保留 URL/Key/headers；错误身份保留；空 source 拒绝；channel allowlist 含 `provider-settings`。
- app：加载成功/失败、写入串行、迟到刷新不覆盖新 View、保存失败保留旧 View、Key 脱敏、catalog 失效 hook、Close 取消、连接测试成功/失败/取消/迟到。
- 原生 headless UI：空态；模板选择并创建；供应商保存（名称/URL/格式/Key）；Key 掩码；模型新增/固定参数保存/启停/删除；测试按钮状态；删除供应商确认。
- 真实 Host 集成（`ZCODE_NATIVE_HOST_RUNTIME/BUNDLE/VERSION`）：临时数据根与经典 HOME sentinel；读取模板；创建 OpenAI/Anthropic/Gemini 等自定义供应商；保存 URL/Key/格式；新增模型并读取同一 `model-selection.getView` 证明设置与发送目录一致；重启后恢复；禁用供应商后连接测试返回 `provider-unavailable` 而不触网；删除 model/provider；stderr 不含 Key；经典 sentinel 不变。
- 必需门禁：`pnpm native:test`、`native:build`、`native:vet`、`native:fmt-check`、`pnpm typecheck`、`pnpm lint`、`pnpm architecture:check --changed`；有 Host 产物时执行 `pnpm native:test:integration`。临时目录与产物按 AGENTS.md 清理。

## 7. 实施与验证记录

2026-12-04 完成单窗口竖切，未提交。经典 `packages/**`、CLI 与生产配置零修改。

- contracts：ProviderSettingsView/ProviderConfig/ModelConfig/模板/issue/写入请求严格校验与深拷贝；未知扩展字段兼容；格式切换补丁只含 `api.type`；Key 与 headers 不进入错误文本。
- transport：新增 `provider-settings` channel 与 allowlist；getView/refresh/create/save/delete/addModel/saveModelDraft/setEnabled/deleteModel/test 参数与 View 解码；Host 整体替换 personal overlay，因此保存以当前 `personalConfig` 为基线合并变更叶子，保留未改动的 Key/URL/headers；智能模式保存模型时同样合并已有稀疏个人覆盖，固定模式整体替换；协议错误不拼接原始 JSON。
- app：ProviderSettingsController 单写门禁、加载/写入代际守卫、失败保留旧 View、Key 脱敏、模型目录失效 hook、连接测试按 provider/model 键投影并支持取消与迟到结果丢弃、Close 等待在途 worker。
- UI：设置分区「模型供应商」侧栏仅自定义供应商、空态、模板选择/创建、名称/启停/删除、Base URL/API 格式/API Key（掩码/显示）显式保存与撤销、模型列表与新增/固定参数编辑/启停/删除/测试、智能配置继承展示、删除确认与错误提示；文本字段支持 Enter 保存。新增模型先以智能配置创建，保存后可在编辑器关闭智能配置并编辑固定叶子，避免要求用户手工推导未公开的系统映射。
- 真实 Host（`ZCODE_NATIVE_HOST_RUNTIME/BUNDLE/VERSION`）：临时数据根与经典 HOME sentinel；读取 29 个模板；创建自定义供应商与模板供应商；保存 URL/Key；切换 Gemini 等 API 格式后 URL/Key 保留；新增固定参数模型并通过 `savePersonalModelDraft` 修改上下文/输出 Token/多模态/能力/推理等级；设置页可选发送模型与 `model-selection.getView` 同 Registry 一致；重启后供应商/模型/Key 恢复；禁用供应商后 `testModelConnectivity` 返回 `provider-unavailable` 且不触网；删除模型/供应商；stderr 不含 Key；经典 sentinel 不变。

已执行门禁：

- `pnpm native:test`（全 Go 包通过，含 contracts/transport/app/headless UI 与真实 Host integration）。
- `pnpm native:build`、`pnpm native:vet`、`pnpm native:fmt-check`、`pnpm native:host:check`。
- `pnpm typecheck`、`pnpm lint`、`pnpm architecture:check --changed`（结果见父任务收尾记录）。

保留边界：

- 真实多窗口广播/同步、远端 workspace 与手机远控未验证；provider CRUD 不接收 workspace 路由。
- 模型自动发现当前 catalog 无公开适配器，原生使用模板内置模型与手工新增；不硬编码模型或能力。
- 客户端 1.2 秒空闲自动保存、供应商/模型拖拽排序、账号/Coding Plan/Start Plan 入口、OAuth、配置同步、请求日志与用量统计不在本项。
- 连接测试取消只停止原生等待与投影，不声称中止 Host 内已开始的探测。
- 原生无品牌 logo 资源，侧栏使用名称与状态文本；不伪造品牌图标。
