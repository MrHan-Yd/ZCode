# 官方 3.15.1 ~ 4.0.0 缺陷最小回移

## 授权与依据

本 fork 的初始基线是官方 `v3.14.3`（`29628c9a`，工作树与官方 tag `v3.14.3` 相同）。对照官方公开仓库与更新日志：

- 官方 3.14.3 之后的同步快照：`aac4755`（v3.15.1）、`0a1fc56`（v3.16.1）、`3c5b227`（v3.16.2）、`a60ba6a`（v3.17.1）、`a9fe401`（v3.17.2）、`b95ebaf`（v3.18.0）、`c590468`（v3.18.1）、`fec9759`（v3.18.2）、`a4b4445`（v4.0.0）。
- 公开更新日志（3.16.2、3.16.3、3.17.2、3.18.2、3.19.1、4.0.0 等）。
- 只修复经本地源码确认仍存在、官方修复可逐 hunk 取证的已有模块缺陷；不 merge/rebase/cherry-pick 官方快照，不整文件替换，不引入官方后续新增功能或模块。
- 保留本 fork 的提示词库、配置同步、Git 工具、编排模式、使用统计、请求日志、动态工作流与模型设置等功能与布局。

## 已确认问题与修复范围

### 1. 动态工作流子进程可逃逸 vm 沙箱（官方 3.18.2「修复工作流脚本可逃逸沙箱的安全问题」）

- 官方 `child-source.ts` 把 `__send` / `__finish` 收进 cell 闭包并从全局删除，只允许字符串出界；cell 内部包装吞掉宿主异常并以 context-native Error 抛出；沙箱使用 `Object.create(null)`；外层在脚本运行前缓存 `deliver` / `execute`，不再取 `sandbox.*`，也不再对 cell promise 调用 `.then`；收尾改由 cell 调 `__finish` 通知。
- 本地 `apps/zcode-cli/packages/dynamic-workflow-runtime/src/child-source.ts` 仍是 3.14.3 版本：沙箱是外层 `{}`，`__send` 等宿主函数直接挂在全局，外层对 `__execute(runFn)` 调 `.then`，脚本可通过 `Function` 构造器拿到宿主 `process`。
- 只改沙箱边界，不改工作流协议、引擎和 fork 自有脚本 API（`publishArtifact` 等保持不变）。

### 2. 损坏的 config.json 被整文件覆盖（官方 3.17.2「损坏的配置文件不再被覆盖」）

- 官方在 `atomicFileUtils.ts` 提供 `JsonObjectFileUnreadableError`、`readJsonObjectFileForUpdate`、`updateJsonObjectFile`：文件不存在视为 `{}`；读失败/JSON 无效/根非对象时抛错；写入按「写前重读 → 只改自己的字段 → 原子替换」执行。
- 本地命令、钩子、技能与配置同步导入四处写入 `config.json` 仍是「读取失败当空对象，再整文件 `writeFile`」；文件损坏时会冲掉 MCP/插件/其他配置，且写入非原子。只读展示路径继续把损坏文件当空配置。
- 覆盖写入入口：`commandsService`（新建/编辑改名/删除/开关）、`hooksService`（保存用户与项目 hooks）、`skillsService`（技能开关）、`settingsSyncService`（MCP `mcp.servers` 与插件 `plugins.dirs` 导入）。

### 3. 普通文本被误识别为服务商错误码（官方 4.0.0「报错详情不再把普通文本误识别为服务商错误码」）

- 官方新增 `PROVIDER_CODE_SHAPE = /^[A-Za-z0-9_.:-]{1,64}$/`，在 `model-execution.ts` 的 `toProviderCode`、`failure-classifier.ts` 的 `normalizeProviderCode`、`provider-finish-business-error.ts` 的 `normalizeProviderCode`、核心 `provider-business-error.ts` 的 `normalizeProviderBusinessCode` 中过滤不像码值的字符串。
- 本地四处均把任意非空字符串当 `providerCode`；上游在 499 响应体 `code` 放整段脚本时，错误详情显示 `provider_code=<脚本>`，还会被当成非零业务码误判为业务错误。

### 4. 非法 JSON 工具入参被降级为 `{}` 后执行（官方 4.0.0 工具调用校验修复）

- 官方在契约增加进程内 symbol 标记 `markUnparsedToolInput` / `readUnparsedToolInput`；adapter 对无法解析的 JSON 字符串返回带标记的 `{}`（标记不进 JSON，历史/持久化仍是 `{}`）；executor 在编排策略、runtime schema 解析、validateInput、hook 与权限之前用 `createUnparsedToolInputError` 返回可读的「could not be parsed as JSON」tool_use_error，不执行工具；空白字符串视为未给参数返回 `{}`。
- 本地 `normalizeModelToolInput` 解析失败返回普通 `{}`，没有必填参数的工具会直接用空输入执行，有必填参数的工具只报「缺少参数」。

### 5. Bash 输出损坏图片仍发给模型（官方 3.19.1「修复 Bash 输出中损坏图片导致的显示异常」）

- 官方 `prepareBashImageOutput` 先校验声明的 data URL 类型必须与 magic bytes 一致；WebP 额外校验 RIFF 头声明的总长，截断则拒绝；resize 失败时一律回退文本，不再凭 magic bytes 放行原图。
- 本地只做 `parseImageDataUrl` 后直接交给 `imageProcessorPort`，失败时 `fallbackValidImageDataUrl` 会用原始坏图兜底；错标类型或截断的 WebP 会作为 image block 发出，provider 拒绝后坏图随历史重放。
- 仅改 `apps/zcode-cli/packages/core/src/tool/handlers/bash-image-output.ts`，不改图片预算/缩放策略。

### 6. 冷恢复丢失工具错误结果的 `is_error`（官方 4.0.0 会话持久化修复）

- 官方在 completed tool part 元数据增加 `providerIsError?: boolean`；结算时按 `isErrorForToolResult` 判定写入；冷恢复按它还原 tool_result 的 `is_error`，旧 part 缺少该字段按成功回放。
- 本地 `CompletedToolPartMetadata` 与 `completedToolPartMetadata` 没有该字段，`hydrateMessageHistoryFromSession` 对 completed part 固定按成功回放；Bash 非零退出/超时/取消、MCP `isError: true` 在冷恢复后从 `is_error: true` 变成成功结果，导致请求前缀与 live 不一致。

## 唯一所有者与不变量

```text
动态工作流子进程（dynamic-workflow-runtime/child-source.ts）
  outer realm ── __send(string) / __finish() ──▶ bootstrap 首句闭包捕获并删除全局
  script (vm cell, null-prototype sandbox)
    ├─ __emitLine / __finishExecution：只传字符串，宿主异常转 context-native Error
    ├─ __deliver / __execute：外层在脚本编译前缓存后裸调
    └─ 完成 → __finishExecution → reader.close + resolve execution promise（不对 cell promise 调 then）

配置文件（services/fs/atomicFileUtils.ts）
  updateJsonObjectFile(path, update)
    → readJsonObjectFileForUpdate：ENOENT={}；读失败/非法 JSON/非对象 → JsonObjectFileUnreadableError
    → update(current) 只返回自身字段变更
    → atomicWritePrivateTextFile 原子替换
  只读展示路径继续 lenient 读取，不改变浏览行为

服务商错误码（adapters/model + core/runtime/helpers）
  raw code → 形状校验 /^[A-Za-z0-9_.:-]{1,64}$/ 并排除 PROVIDER_BUSINESS_ERROR 包装码
    → 否则视为无码；不输出原始长文本

工具入参（contracts/model/unparsed-tool-input.ts → adapters/model/tool-input-normalization.ts → core/tool/executor）
  malformed JSON string → markUnparsedToolInput(raw) 返回带 symbol 标记的 {}
    → executor createUnparsedToolInputError 在编排策略/runtime schema/validateInput/hook/permission 前返回
    → 不执行工具；标记不进 JSON/历史

Bash 图片输出（core/tool/handlers/bash-image-output.ts）
  data URL → 声明类型 == magic bytes；WebP 校验 RIFF 长度 → 通过才 resize
    → resize 失败或校验失败返回 undefined（文本结果）

冷恢复工具错误（contracts/tools/tool-result-metadata.ts → core/runtime/methods → core/agent/session-history-hydrator.ts）
  ToolExecutionResult → isErrorForToolResult → completedToolPartMetadata.providerIsError
    → hydrate：completed part 的 is_error = metadata.providerIsError === true
```

- 沙箱只保留字符串跨 realm；不改变工作流引擎、journal、driver 和脚本可见 API。
- 本轮迁移的四个服务（命令、钩子、技能、同步导入）统一经 `updateJsonObjectFile` 写 config.json，不再直接 `writeFile` 覆盖整个文件；仓库中其他既有配置写入方保持原状。`updateJsonObjectFile` 按官方实现与已知限制：写前重读但读写之间不加锁，并发写仍可能丢失其他字段；原子替换不做 rename 重试。
- 错误码形状校验四层同源，任何一层都不能把超长/多行/带换行文本当 providerCode，也不能把 `PROVIDER_BUSINESS_ERROR` 包装码当真实 providerCode。
- `unparsed` 标记是进程内 symbol，不序列化、不写库、不改历史内容。
- Bash 图片拒绝时只回退文本，不改变无图输出与正常图片输出。
- `providerIsError` 只影响 tool_result 的 `is_error`，不改 UI 展示、不推断旧 part。

## 正式回归与验证

- 新增测试：
  - `apps/zcode-cli/packages/dynamic-workflow-runtime/test/upstreamWorkflowSandbox.test.ts`（realm 边界、全局传输函数删除、非字符串 payload、缓存入口、Promise.then 不泄漏，以及 fork 扩展 API `createActor/ask/worldRead`、`publishArtifact/declareArtifact`、`log/enterPhase/report` 的线协议冒烟）；
  - `packages/services/test/upstreamConfigWriters.test.ts`（损坏 config 拒绝写入且字节不变、写入保留其他字段、命令/钩子/技能/同步导入写前重读与原子写）；
  - `apps/zcode-cli/packages/adapters/test/upstreamProviderCodeShape.test.ts`（普通文本/多行脚本不被当 providers 码；短码保留；finish error chunk 中的本地配置错误不被重建）；
  - `apps/zcode-cli/packages/core/test/upstreamProviderCodeShape.test.ts`（core 归一化不把脚本写进 context；跳过包装码保留真实 providerCode）；
  - `apps/zcode-cli/packages/adapters/test/upstreamUnparsedToolInput.test.ts`（非法 JSON 打标记、空白输入为 {}、标记不序列化）；
  - `apps/zcode-cli/packages/core/test/upstreamUnparsedToolInput.test.ts`（executor 在策略/runtime schema/validateInput 前拒绝非法 JSON 入参且不调用 handler）；
  - `apps/zcode-cli/packages/core/test/upstreamBashImageOutput.test.ts`（错标类型/截断 WebP 拒绝、resize 失败回退文本、正常 PNG 保留）；
  - `apps/zcode-cli/packages/core/test/upstreamToolErrorHydration.test.ts`（completed 错误 metadata 与冷恢复 is_error）。
- 先补测试并确认修前失败，再实现最小修复。
- 必跑：`pnpm typecheck`、`pnpm lint`、`pnpm architecture:check --changed`、`pnpm test:upstream-fixes`；扩展测试入口组时同步更新 `scripts/test-upstream-fixes.mjs` 与 `scripts/test-upstream-fixes.test.mjs`。
- 真实 Electron / 手机 / 远程环境不执行；不提交任何临时脚本、截图、日志或配置文件。

## 明确不纳入

- 官方新增功能（插件市场、语音输入、工作流多特性、登录/账号/计费、远程设备迁移、文档插件、受管 worktree、Chrome 扩展等）及其 UI/协议改动。
- 需要平台/远端/真实模型验证的项目（Windows 卸载/缩放/更新、Linux 圆角/密钥环、macOS 更新、SFTP、远程升级、移动端、iOS/Android、容器插件缓存）。
- 依赖官方新架构的模型上下文/重试大改（模型重复循环保护、OpenAI 加密推理回放、上下文组成新技能公告、输出上限续写持久化、模型切换服务端草稿迁移等）。
- 未在本地源码中确认仍存在或当前 fork 已实现等价修复的条目（如 Plan 模式权限收紧、工作流 `world.run` 授权、4.1.2/4.2.0 已回移项等）。
