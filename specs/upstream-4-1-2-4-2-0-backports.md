# 官方 4.1.2 / 4.2.0 缺陷最小回移

## 授权与依据

对照官方 `zai-org/ZCode` 更新日志与公开源码快照：

- 官方最终参照：`82a618d43999f50b22115cfba5d602ec2c6b9e8b`（v4.2.0，2026-12-07）。
- 官方前一基准：`a4b4445141eb7d3b3e99eada9292775383bfc44e`（v4.0.0，2026-11-23）。
- 只修复经本地源码与调用链确认仍存在、官方公开修复可逐 hunk 取证的问题；不 merge/rebase/cherry-pick 官方快照，不整文件替换，不恢复官方已移除的架构或新增功能。
- 保留本 fork 的编排模式、团队与模型选择、动态工作流、提示词库、配置同步、Git 工具、使用统计、请求日志与记忆数据根等既有功能。

## 已确认问题与修复范围

### 1. 模型请求含孤立 UTF-16 代理项导致会话无法继续（官方 4.1.2「特殊字符文本导致会话卡死」）

- 官方 `runner.ts` 在逻辑请求入口新增 `toWellFormedModelRequest`：把出站请求 `messages`、`tools`（仅 `name`/`description`/`inputSchema`）与 `responseJsonSchema` 中的孤立代理项替换为 `U+FFFD`，写时复制，只生成发送副本，不写回历史；有替换时记录 `model.request.lone_surrogate_sanitized` warn。
- 本地 `apps/zcode-cli/packages/adapters/src/model/runner.ts` 目前只在 anthropic 分支做 `normalizeReasoningHistory`，没有 well-formed 处理；半截 emoji/特殊字符会以 `\udXXX` 形式落盘并被严格网关 400 拒绝，之后每轮与 compact 持续失败。

### 2. API 密钥缺失/无效被归为模糊失败（官方 4.2.0「API 密钥无效时明确提示配置问题」）

- 官方 `errors.ts` 增加 `isLocalProviderConfigurationError` / `findLocalProviderConfigurationError`，`failure-classifier.ts` 在 abort 之后识别 runtime 归因的本地配置错误，返回 `provider_not_configured` / `provider_not_configured`，不重试；不能改写 401/403 等已归一化错误的 `auth_failed` reason；`provider-finish-business-error.ts` 遇到本地配置错误不重建为供应商业务错误。
- 本地分类链路缺少该分支与 finish chunk 保护；同时 AI SDK 在构造请求头时抛出的 `AI_LoadAPIKeyError`（API Key 为空/类型错误）以前会落到 `model_request_failed` / `unknown`。回移时一并识别该错误为本地配置错误并跳过业务错误重建。

### 3. 技能目录单个条目不可读导致整个根为空（官方 4.1.2 / v3.19.1 线上回归）

- 官方 `skills/scan.ts` 为单个直接子条目增加 `onEntryError` 回退：非插件根读取条目失败时跳过该条目并回调诊断；`ENOTDIR` 视为常态缺失不报；插件根保持整根失败。
- 本地 `NodeSkillAdapter.skillFilesUnderRoot` 只做整根 try/catch，任一子条目 EACCES 会把整个技能根返回空，同根其他技能全部不可见。

### 4. 描述超长技能被整条丢弃（官方 4.2.0「描述超长的技能现在能正常加载」）

- 官方将超过 `MAX_DESCRIPTION_LENGTH`（1024）的 description 截断到上限并继续加载，诊断降级为 warning；截断避免切出孤立高代理项。
- 本地 `parseSkill` 直接返回 `null`，skill 不可发现、不可调用。

### 5. `.ts`/`.mts`/`.cts` 附件被误判为视频（官方 4.1.2）

- 浏览器按系统类型表可能给 `.ts` 的 `File.type` 为 `video/mp2t`。官方 `normalizeComposerMimeType` 对这三个扩展名遇到 `video/*` 时丢弃浏览器类型，按扩展名推断为文件附件。本地 `packages/ui/src/lib/chatAttachments.ts` 缺该规则，所有创建/恢复/序列化路径受影响；`restoreSessionOwnedAttachments` 与历史消息行读取 `AttachmentRef.mime` 时也需复用同一归一化，避免旧队列/旧消息仍按视频显示和重发。

### 6. 会话附件上限 8 → 10（官方 4.2.0）

- 官方 `MAX_CHAT_ATTACHMENTS` 调整为 10，与手机端一致。本地仍为 8。

### 7. 本机链接紧贴中文标点时预览卡吞掉后文（官方 4.1.2）

- 本地 `LOCALHOST_URL_RE` 只排除半角括号与有限的中文标点，`）`、`【】「」《》“”…—`、全角空格和通用标点会被吞进 URL；主机名后无边界，`localhost.example.com` 会被截成 `localhost` 出卡。
- 按官方规则：路径字符排除 `U+2000–U+206F`、`U+3000–U+303F`、`U+FF00–U+FFEF` 与既有排除集合；主机名后不得紧跟 `\w`、`-`、`_` 或 `.`+字母数字。

### 8. 代码评论/文件引用指令兼容语法与特殊引号（官方 4.1.2）

- 官方把单/三冒号与中文弯引号兼容语法统一到 `assistantDirectiveParser` 的 `MODEL_TOLERANT_DIRECTIVE_SYNTAX`，供 `code-comment` 与 `zcode-file-citation` 共用；弯引号值遇到换行视为未闭合，避免错位引号吞掉后续指令与正文；流式前缀暂存统一使用 `MODEL_TOLERANT_DIRECTIVE_NAMES`。
- 本地 `code-comment` 仍严格双冒号，且解析器没有弯引号跨行终止规则，错位弯引号会把后续内容并入畸形卡片或在流式投影中隐藏正文。

### 9. 切换深浅主题后代码块配色不更新（官方 4.1.2）

- 官方 `useTheme.ts` 增加 `useResolvedTheme`（`useSyncExternalStore` 订阅根节点 `dark` class 变化，兼容 `system`）；`message.tsx` 通过 `MessageCodeThemeContext` 让已挂载 `CodeBlock` 原地读取新主题，不再把 `codeBlockTheme` 放进 Streamdown 重挂载 key；`mermaid-block.tsx` 复用 `useResolvedTheme`，换肤重画期间不清空预览图。
- 本地 `theme === "system"` 时渲染期只读一次 `matchMedia`，memo 化的消息组件不会随系统外观变化重渲染；代码块停留在旧主题。

### 10. 草稿恢复覆盖已有输入（官方 4.1.2）

- 官方 `ConversationComposer` scope 切换恢复中，复用已就绪编辑器时同步恢复；恢复帧执行前若正文版本号已变化（用户已输入），旧草稿恢复作废，旧正文不会被认作目标 scope 草稿。
- 本地 `applyDraft` 无条件在下一帧 `restoreDraftInto(api)`，跨 scope 且旧正文仍在编辑器时，晚到的空草稿会清掉新输入。

### 11. 默认模式下未确认即可改写记忆文件（官方 4.2.0）

- 官方删除 `memory-file-permission.ts` 的按路径自动放行，前台 Write/Edit 写 memory 目录 `.md` 统一走 `PermissionService`（默认 build 需审批、Plan 拒绝）；保留 `permission-input-recheck` 对 hook 改写输入进入 memory 目录的重判，防止绕过确认；后台 Extraction/Dream 运行在独立 yolo 执行器并由 `evaluateMemoryAgentToolPolicy` 拦截。
- 本地 `applyMemoryFilePermission` 在首次判定与 hook 改写重判两处把普通/plan 拒绝或待审批覆盖为 allow。

### 12. 工作流脚本可伪造未声明的 `world.run` 命令（官方 4.2.0）

- 官方在 `WorkflowEngine` 增加 `worldRunCommands`（缺省为空集 fail-closed），`readWorld` 在铸 ordinal / 写 journal / 查导入缓存 / 调 driver 之前核验 `run` 命令属于编译期声明集合，否则以 run 级 `UndeclaredWorldRun` 失败；harness / bootstrap compile / launch / snippet 转交同一份命令集。
- 本地运行期只在编译期/driver 侧信任命令集，引擎不核验，脚本可绕过 lowering 直接通过 `globalThis.__host` 发未批准命令。

### 13. 手动取消归档的会话被自动重新归档（官方 4.1.2）

- 官方在 tasks 增加 `unarchived_at`，真实 1→0 取消归档时记录时间；自动归档同时要求 `coalesce(unarchived_at,0) < cutoff`。
- 本地 `tasks` 无 `unarchived_at` 列，`archiveStaleTasks` 只看 `updated_at`，取消归档后下一轮扫描立即再次归档；fork 的 `syncTaskMeta`（Claude 原生导入以 `archived:false` 重导入旧归档任务）也必须在同一 1→0 转换写 `unarchived_at`。

### 14. Git 只读/自动查询可能触发仓库配置的外部程序（官方 4.1.2）

- 官方 `getGitCommandEnv` 大小写无关清理 `GIT_DIR`/`GIT_WORK_TREE`/`GIT_CONFIG_*` 等 local env 与 `GIT_CONFIG_KEY_/VALUE_` 索引变量，固定产品环境键覆盖外部值。
- 官方 `GitCommandProvider` 对 `status/diff/diff-files/diff-index/diff-tree/show/log` 先纯读配置探测全部 filter driver，再通过 `GIT_CONFIG_COUNT`（或旧版 `-c`）把 `clean/process/smudge` 置空、`required=false`；filter 探测失败 fail-closed。
- 本地 `getGitCommandEnv` 只删除大小写精确的固定变量，不清理索引变量、会被外部固定键覆盖；`GitCommandProvider` 对只读查询未禁用 filter，打开配置了 filter 的仓库会执行外部程序。

### 15. 冲突文件与分支对比统计/展开状态（官方 4.1.2 / 4.2.0）

- 官方冲突文件不再固定 0/0，而是按 `git diff HEAD --numstat` 统计冲突路径行数；分支对比改为固定 merge-base 后直接比较工作目录（包含未提交修改与未跟踪文件），按 workspace 子目录传字面 pathspec，输出超限时保留已读到的完整记录并截断而非整面报错。
- 官方 GitPane 的展开状态从单个 `expandedPath` 改为路径集合，展开一个对比文件不再收起其他文件；同时去掉会清空所有行尺寸缓存的 `virtualizer.measure()`，避免行序错位。
- 本地 `gitService` 冲突文件固定返回 0/0；分支对比用 `tracking...HEAD`（漏未提交修改）、不限定子目录且截断即报错；GitPane 仅保存一个 `expandedPath` 且每次展开清空虚拟行缓存。

## 唯一所有者与不变量

```text
模型请求（adapters/model/runner.ts）
  logical request → toWellFormedModelRequest（写时复制，仅替换孤立代理项）
    → projectRequestHistory → 物理重试复用同一投影结果

工具权限（core/tool/executor）
  Write/Edit → PermissionService.checkPermission
    → build: ask / plan: deny / yolo: allow
    → 不再有 memory 路径 allow 豁免
  后台 Memory Agent → evaluateMemoryAgentToolPolicy（独立 yolo 执行器边界不变）

动态工作流命令授权（dynamic-workflow → runtime → bootstrap）
  collectWorldRunCommands().commands（编译一次）
    → CompiledDynamicWorkflowScript.declaredRunCommands
    → RunWorkflowOptions.worldRunCommands → EngineConfig.worldRunCommands
    → WorkflowEngine.readWorld(op="run") 准入前查集合
      ├─ 未声明 → failRun(UndeclaredWorldRun)，不写 journal、不进 driver
      └─ 已声明 → ordinal/journal/driver 原顺序执行

自动归档（services/session）
  TaskIndexRepo.writeRecord（updateTaskState / syncTaskMeta 的 archived 1→0）
    → 同一 upsert 同时写 archived=0 与 unarchived_at=now
  archiveStaleTasks → WHERE updated_at < cutoff AND coalesce(unarchived_at,0) < cutoff

Git 只读查询（services/git）
  getGitCommandEnv（大小写无关清理 local env/索引配置/固定键）
    → GitCommandProvider.run
      → shouldDisableGitFilters(args)
        → probe git config filter drivers（失败/截断 fail-closed）
        → 覆盖 filter.<driver>.clean/process/smudge=""、required=false
      → spawn 只读命令

主题与草稿（packages/ui）
  applyTheme（dark class 唯一写入）→ MutationObserver → useResolvedTheme → MessageCodeThemeContext → 已挂载 CodeBlock 原地换色
  scope 切换 effect → 若编辑器已就绪同步恢复；否则 rAF 前检查 contentRevisionRef，用户已输入则旧恢复作废
```

- 模型请求的 well-formed 替换只在 `adapters/model/runner.ts` 逻辑请求入口发生一次；后续物理重试复用；不写回历史、不改变缓存前缀与消息内容语义（仅替换非法 UTF-16）。
- `PermissionService` 是前台工具权限的唯一裁决者；memory 目录不再有路径豁免；`evaluateMemoryAgentToolPolicy` 继续负责后台记忆代理的独立执行边界。
- 动态工作流命令授权事实源是编译期 `collectWorldRunCommands().commands`，引擎在 `readWorld` 准入 `run` 时强制核验，缺省空集 fail-closed。
- 自动归档取消记录由 `TaskIndexRepo.writeRecord` 在真实 `archived 1→0` 时写入 `unarchived_at`（覆盖 `updateTaskState` 与 `syncTaskMeta` 重导入路径），与行写入同一 SQL 语句原子提交；自动归档查询读取同一列；迁移只新增列，不改历史已应用 migration checksum。
- Git 子进程的过滤行为只在 `GitCommandProvider` 层统一处理；显式写操作保留正常 filter 流程；探测失败不执行命令（fail-closed）。
- 主题解析唯一入口是 `useTheme.ts` 的 `useResolvedTheme`，已挂载代码块通过 context 原地更新，不因系统主题变化重挂载消息子树。
- 不新增第二套状态、缓存或跨进程协议；不改 owner/lease、CommandInbox、workspaceIdentity fallback 与远端 session 语义。

## 正式回归与验证

- 正式测试放在各包既有约定位置：
  - CLI adapters：`test/upstreamModelRequestWellFormed.test.ts`、`test/upstreamLocalConfigError.test.ts`（含 `AI_LoadAPIKeyError` 与 cause 链）、`test/upstreamSkills.test.ts`；
  - CLI core：`test/upstreamMemoryPermission.test.ts`；
  - CLI dynamic-workflow：`test/upstreamWorldRunAuthorization.test.ts`；
  - services：`test/upstreamTaskUnarchive.test.ts`（含 `syncTaskMeta` 重导入路径）、`test/upstreamGitCommandEnv.test.ts`、`test/upstreamGitConflictStats.test.ts`；
  - UI：`test/upstreamUiFixes.test.ts`（附件上限、`.ts` MIME 归一化导出、预览卡、指令语法；已纳入 `packages/ui/tsconfig.upstream-test.json` 与统一回归运行器；主题与草稿恢复由共享 UI 类型检查覆盖，真实浏览器交互不在本轮执行）。
- 先补测试并确认修前失败（或在说明中记录修前行为），再实现最小修复。
- 必跑：`pnpm typecheck`、`pnpm lint`、`pnpm architecture:check --changed`、`pnpm test:upstream-fixes`；新增测试入口组（本轮已加入 `packages/ui`）时同步更新 `scripts/test-upstream-fixes.mjs`、`scripts/test-upstream-fixes.test.mjs` 与根 `typecheck`。
- 真实 Electron / 手机 / 网络盘不执行；不提交任何临时脚本、截图、日志或配置文件。

## 明确不纳入

- 明确不纳入：官方新增功能与架构（插件市场、系统凭据存储、MCP Apps、installer/preinstalled/Windows runtime host、Chrome 扩展后端、受管 worktree 新模型、登录新流程、remote 服务端升级等）；需要新增配置/事件/header 协议与重发预算的模型输出重复循环检测（留待独立变更）；需要真实远端/模型/系统服务才能验证的行为（登录区域、SFTP 断连、Windows 卸载更新、Linux 圆角、Windows 125% 缩放、工作区 Hook 脚本绑定等）；以及与本轮确认缺陷无关的重构、UI 布局改动与错误文案批量国际化。
