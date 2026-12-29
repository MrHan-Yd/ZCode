# 项目接口文档局域网共享 MCP（api-doc-share）

## 背景与定位

后端在本机 ZCode 里写 Markdown 接口文档，需要把其中**选中的几份**共享给局域网内前端同事的 Agent（ZCode、Cursor、Claude Code 等），前端 Agent 连接一个只读 MCP 服务按需拉取文档开发，而不是整目录发过去或让前端翻仓库。

本功能是 **ZCode 设置页里一个全新的独立分区**（`apiDocShare`，标题“文档共享 / Doc Share”），由本机 Host 进程内服务统一托管局域网 MCP HTTP 服务。

**与原有 MCP 的边界（硬约束）**：
- 不修改、不读取写入、不联动原有 MCP 配置、`mcpStore`、`McpSettingsSection`、`mcp-sync`、`official-mcp`、CLI `.mcp.json` 等任何既有 MCP 模块。
- 新分区不会自动把共享服务注册成用户的 MCP 客户端配置；是否接入由前端使用者在自己的 AI 客户端里手动添加 URL 决定。
- 不做“后端手动跑 `publish` 命令复制快照”的独立 CLI 产品流程；共享范围由设置页勾选决定，内容由源文件实时读取。

## 产品规则

1. **独立入口（仅标题栏，不改设置侧边栏）**：功能入口只在工作区标题栏右上角图标按钮及 Popover 中提供；**不新增、不改动设置侧边栏分区**（`SettingsPage`、`settingsNavigation`、`settingsPageConfig` 保持原样，无 diff）。本机监听地址、端口、Token 的修改收在标题栏 Popover 内的可折叠「监听设置」中。
2. **本机 Host 执行**：服务只在 base/本地 Host 上读写文件与监听端口。设置页通过 `useBaseWorkspaceServices()`（并 `ServiceProvider services={localHostServices}` 包裹）调用服务；远端 workspace 不触发远端 Host 开端口。要共享的项目目录必须是本机 Host 文件系统上真实存在的目录。
3. **按项目隔离（一对一连接模型，不做多项目混查）**：
   - 对外 MCP 连接采用**一对一模式**：一个 `/mcp/<shareId>` 地址只对应一个项目、只暴露该项目勾选文档；**不做多项目聚合混查入口**（避免前端 Agent 跨项目搜到别的项目同名文档）。前端同事做哪个项目就连哪个项目的专属地址；建议配置到各自前端项目的项目级 MCP 配置里（如前端项目仓库的 `.cursor/mcp.json` 或 `.zcode/config.json`），这样打开不同前端项目自动连接各自后端项目的文档，天然互不串查。
   - **URL 永久稳定**：`shareId` 首次添加项目时生成并持久化到 `api-doc-share.json`；同一规范化 `rootDir` 重复 `addProject` 幂等返回原记录与原 `shareId`。勾选文档变更、源文件编辑保存、`startServer`/`stopServer`、Host 重启或重新读取配置均**绝不改变** `shareId` 与专属 URL；仅当用户删除该项目的共享记录后重新添加时才可能生成新的 URL（同路径确定性哈希默认仍生成同一 `shareId`）。弹层说明文案必须明确告知用户“地址固定不变，前端配一次即可”。
   - 每个共享项目绑定一个本机绝对目录 `rootDir` 与一个稳定项目身份 `projectKey`（`workspaceIdentity?.trim() || 规范化后的 rootDir`）以及一个稳定短标识 `shareId`（形如 `p-` + 10 位小写 hex，首次添加时生成并持久化，跨重启不变）。
   - 每个项目只共享自己 `selectedPaths` 里勾选的 Markdown 文件；不同项目的勾选集合互不可见。
   - 整个 Host 只启动**一个** HTTP 监听（默认 `0.0.0.0:7321`），每个项目通过专属路径暴露 MCP：
     `http://<本机IP>:<port>/mcp/<shareId>`。客户端连哪个 URL 就只能看到哪个项目勾选的文档；未知 `shareId` 返回 `404`。
4. **选择文档与目录忽略**：
   - 服务扫描 `rootDir` 下的 `.md` / `.markdown` 文件（忽略大小写后缀），固定排除内置目录：`.git`、`node_modules`、`.pnpm-store`、`dist`、`build`、`out`、`.next`、`.nuxt`、`.output`、`coverage`、`target`、`.venv`、`venv`、`vendor`、`.cache`、`.turbo`、`.workbuddy`、`.zcode`。扫描结果按相对路径字典序排序；目录项遍历上限 `20,000`、文件返回上限 `5,000`（超出置 `truncated: true`），符号链接目录不递归进入。
   - **项目级忽略目录 `ignoredDirs`**（持久化在项目记录中，默认 `[]`；读取旧配置缺少该字段时视为 `[]`，不判损坏）：
     - 每项为相对项目根目录的 POSIX 目录路径（非空、非绝对、不含 `\`、段内无 `.`/`..`、去尾斜杠，最长 200 字符，最多 100 条），去重排序。
     - 匹配语义为**目录路径前缀**（忽略项 `D` 屏蔽目录路径 `=== D` 或 `startsWith(D + "/")` 的所有目录）：忽略 `.opencode` 会屏蔽 `.opencode` 下全部子目录，但**不会误伤** `.opencode-bak` 之类同名前缀目录。
     - 被忽略目录在扫描时直接跳过、不出现在 `listProjectFiles` 候选中。
     - 新增服务方法 `setIgnoredDirs({ projectKey, ignoredDirs })`：在同一串行写队列与**同一次原子落盘**中更新 `ignoredDirs` 并**自动移除 `selectedPaths` 中所有落入被忽略目录前缀的文件路径**，保证被忽略目录里的文档立即不再对外暴露。移除忽略规则只恢复后续扫描，不自动恢复被取消的勾选（防意外暴露）。
   - 返回相对路径统一为 POSIX 正斜杠形式（如 `docs/api/order.md`）。文档的对外 `id` 就是该相对路径。
   - 勾选状态以服务的 `selectedPaths` 为唯一事实源（最多 500 条，自动去重排序）。已勾选文件若后来从磁盘删除或暂时不可读，仍保留勾选记录，UI 标注“文件不可读”，Agent 拉取该文件时返回明确错误，不静默替换为其他文件。
   - `setProjectDocs` 只接受合法的相对路径：非空、非绝对路径、不含 `..` 越界段、不含 `\`、后缀为 `.md`/`.markdown`；不符合的直接拒绝并整体不写入。
5. **实时读取源文件（无快照、无需重启）**：
   - MCP 工具**每次调用**都从服务内存读取该项目最新的 `selectedPaths`，再直接从磁盘 `readFile` 读取 `rootDir` 下对应源文件。
   - 取消勾选立即不可见/不可取；勾选立即生效；本地保存 Markdown 后下一次工具调用即读到新内容，前端 Agent 无需重连。
   - 每次读取文件时做 `realpath` 校验：文件的 `realpath` 必须位于项目 `rootDir` 的 `realpath` 之内（防符号链接越界读到项目外文件），文件大小不超过 2 MiB。
6. **只读工具契约**：只暴露两个工具，均带 `readOnlyHint: true`、`destructiveHint: false`、`idempotentHint: true`、`openWorldHint: false`，只返回 `content: [{ type: "text", text }]`，不返回 `structuredContent`（避免客户端重复展开正文）：
   - `list_api_docs`：入参 `{ query?: string }`。返回 JSON 文本 `{ project, docs: [{ id, title, summary, updatedAt, sections, missing? }] }`，不含文档正文。`query` 非空时对 `id / title / summary / sections` 做大小写不敏感子串过滤。`missing: true` 表示文件当前不可读或越界，此时 `sections: []`，`title` 用路径名。`title` 取首个 `# ` 标题（跳过代码围栏），无则取文件名去后缀；`summary` 取 H1 后首个非空正文段（跳过代码围栏，压缩空白，最长 200 字符截断）。
   - `get_api_doc`：入参 `{ id: string; section?: string }`。
     - `id` 不在当前 `selectedPaths`（规范化后）内：返回 `isError: true` 文本错误，列出当前可用 `id`（最多 50 个）。
     - `section` 省略或 trim 后为空：返回该文件完整 Markdown 原文。
     - `section` 非空：只返回匹配的 `## ` 章节（含 `## ` 标题行，到下一个代码围栏外的 `## ` 前，末尾空白 trimEnd）。先按标题文本（去掉首尾空白及结尾闭合 `#`）精确匹配，不匹配再按大小写不敏感精确匹配；找不到返回 `isError: true` 并列出可用 `##` 章节。
     - 文件不存在、读取失败、符号链接越界或超 2 MiB：返回 `isError: true` 说明原因。
   - 章节解析只认二级标题 `## `，忽略代码围栏（` ``` ` 或 `~~~`，长度 ≥3）内部内容；围栏开启记录字符与长度，关闭要求同种字符且长度不小于开启长度（避免 4 反引号外层被 3 反引号内层提前闭合）。
7. **传输与鉴权**：
   - 协议：MCP Streamable HTTP，无状态（`sessionIdGenerator: undefined`、`enableJsonResponse: true`）。每个请求独立创建 Server + Transport，`res` 关闭时释放连接资源；同项目请求之间不共享会话状态。
   - 监听参数：`host` 默认 `0.0.0.0`（局域网可访问），可改为 `127.0.0.1`（仅本机）；`port` 默认 `7321`（允许 1–65535，也允许配置 0 由系统分配空闲端口，返回实际端口供查看）；可选 `token`。
   - `token` 非空时，`/mcp/<shareId>` 必须携带 `Authorization: Bearer <token>`，用 `timingSafeEqual` 比较（长度不等直接 false），否则 `401`（带 `WWW-Authenticate: Bearer`）。`GET /healthz` 不鉴权，返回 `200 { ok: true, service: "zcode-api-doc-share" }`，不含文档与路径信息。
   - 除 `GET /healthz` 外，未匹配 `/mcp/<shareId>` 的路径返回 `404`；`/mcp/<shareId>` 非 `POST|GET|DELETE` 方法返回 `405`（先鉴权再判方法，避免泄露路径存在性）。
8. **端口与启停生命周期**：
   - `running` 运行状态只存在于内存，**不持久化自动启动**：Host 重启后服务默认为停止态，需用户在页面手动点击启动。
   - 配置（`host`、`port`、`token`、项目列表与各项目 `selectedPaths`）持久化在 `<appConfigDir>/api-doc-share.json`（`schemaVersion: 1`）。采用写临时文件（同目录随机名）后 `rename` 的原子写入。
   - 启动时配置文件不存在 → 使用默认空配置；配置文件损坏（非法 JSON / 结构非法）→ 调用既有 `backupCorruptFile`（生成 `api-doc-share.json.corrupt-<hash>.bak`）后回退默认空配置，并在 `getState()` 返回 `warning` 说明，不抛未捕获异常导致 Host 启动失败。
   - `startServer` 幂等：已在运行且监听参数未变时直接成功返回当前状态。启动失败（如 `EADDRINUSE`）时不残留半开状态，返回 `{ ok: false, reason: "start-failed", message }` 并保持 `running: false`。
   - `stopServer` 幂等：未运行时也返回成功。
   - `updateServerSettings` 修改 `host` / `port` 时：若服务正在运行，在同一串行队列里**先原子替换配置，再执行重启监听**；若重启失败则保持配置已保存但 `running: false`，返回失败原因。修改 `token` 不影响监听（每个请求实时读当前 token，无需重启立即生效）。
9. **局域网地址与接入配置展示**：
   - `getState()` 返回 `runtime.lanBaseUrls`：当服务运行且绑定非回环地址时，列出探测到的非 internal、非 `169.254.*` IPv4 地址对应的 `http://<ip>:<port>`（按 `192.168.*` > `10.*` > `172.16-31.*` > 其他排序），外加回退 `http://127.0.0.1:<port>`；若绑定 `127.0.0.1` 则只给回环地址并附提示。
   - 设置页展示当前选中项目的完整 MCP URL（`lanBaseUrls[0] + "/mcp/" + shareId`，多网卡时可切换地址）与一键复制按钮，以及可复制的客户端配置片段（`{ "mcpServers": { "api-docs-<label>": { "type": "http", "url": "...", "headers"?: { "Authorization": "Bearer <你的 token>" } } } }`）。token 未配置时不带 headers；页面提示文案用占位符，配置编辑框本身为回显本机配置可显示已保存 token（密码输入框掩码）。
10. **文件与尺寸限制**：单文件最大 2 MiB（`2 * 1024 * 1024` 字节）；`id`（相对路径）长度 ≤ 512 字符；`projectKey` 非空；标签 `label` 去首尾空白、最长 80 字符（缺省取目录名）。
11. **工作区标题栏快捷入口与呼吸小绿点**：
    - 在工作区标题栏右上角 `WorkspaceHeaderActionSection` 常驻「文档共享」图标按钮（`BookOpenText` 图标，`size="icon-md"`，`[app-region:no-drag]`），排在**帮助按钮左侧**（从左到右顺序：Git/状态图标 → 文档共享 → 帮助 → 终端）；窄屏远端精简模式（`simplifyForNarrowRemote`）下不渲染。
    - 服务处于运行状态时，图标按钮右上角显示**呼吸小绿点**：`bg-emerald-500` 实心圆点 + `animate-ping` 外扩光环（加 `motion-safe:` 尊重减少动态效果偏好）；停止运行后立即消失。为了让跨窗口/设置页操作也能同步状态，入口每 10s 静默刷新一次 `getState()`（不切换加载态），并在每次打开浮层时立即刷新。
    - 点击图标按钮弹出 Popover（`align="end"`，宽约 `w-96`），面向**当前工作区项目**快捷配置，核心是「启动/停止」与「选择共享哪些文档」：
      - 顶部行：当前服务运行状态与监听端口 + 「启动服务 / 停止服务」按钮（启动前若浮层内端口/Token 未改则直接用已保存配置启动；完整监听参数仍在设置页改）。
      - **已共享项目切换下拉**：提供「共享项目」下拉，候选包含当前窗口本地项目（置顶，标注当前窗口项目 / 未启用）及所有其他已启用共享的项目；打开浮层时默认选中当前窗口项目。切换下拉只改变当前查看/复制/勾选的项目记录，用于后端在一个窗口里方便地复制多个项目各自的固定地址；每个地址背后仍严格只对应单一项目，不做跨项目聚合。当前窗口项目未启用时选中它显示「启用当前项目共享」一键添加；远端 workspace 仅列出已共享本地项目供查看复制（无已共享项目时显示说明提示）。
      - **固定地址说明**：URL 框下方展示固定地址说明文案（明确说明只要不删除共享记录，勾选变更、修改文档、启停服务或重启 Host 都不会改变 URL，前端配一次即可）。
      - 已加入共享的项目：直接展示该项目 MCP URL 与「复制」按钮，以及复用的 `ApiDocShareDocList`（搜索、勾选、批量筛选勾选、失效勾选提示），勾选立即保存并对 MCP 生效，列表在 Popover 内限高滚动（`max-h-60`）。
      - 监听设置：浮层内提供可折叠「监听设置」，直接修改 `host` / `port` / `token` 并保存（保存调用 `updateServerSettings`）。不再提供跳转设置 Tab 的按钮（设置 Tab 已移除）。
12. **常见 Agent 连接示例**：在已启用项目的 MCP 地址下方、文档勾选列表上方，提供默认收起的 `<details>` 折叠区「常见 Agent 连接示例」，展开后可切换常见客户端标签查看对应配置或命令，并一键复制：
    - **DSH（DeepSeek Harness）**：Cordis YAML 覆盖层片段（合并到 `~/.dsh/cordis.patch.yml` 或 `~/.dsh/profiles/<name>/cordis.patch.yml`），结构为 `- insert: [{ id, name: '@deepseek-ai/dsh-mcp-client', config: { serverName, transport: 'streamable-http', url } }]`（开启 Token 时 `config.headers.Authorization` 为 `'Bearer <后端提供的 token>'`）。DSH `serverName` 必须满足 `[A-Za-z0-9_-]{1,32}`（把点号等替换为 `-` 并截断至 32 字符）。
    - **Claude Code**：CLI 命令 `claude mcp add --transport http <serverName> <url>`；开启 Token 时追加 `--header "Authorization: Bearer <后端提供的 token>"`。
    - **Cursor**：写入项目 `.cursor/mcp.json` 或全局 `~/.cursor/mcp.json`，顶层 `mcpServers`，条目含 `url`（开启 Token 时含 `headers.Authorization`）。
    - **ZCode / WorkBuddy**：顶层 `mcpServers`，条目含 `type: "http"` 与 `url`（开启 Token 时含 `headers.Authorization`）。
    - **VS Code（Copilot）**：写入项目 `.vscode/mcp.json`，**顶层键为 `servers`**，条目含 `type: "http"` 与 `url`（开启 Token 时含 `headers.Authorization`）。
    - 标签顺序：DSH（默认选中第一个）→ Claude Code → Cursor → ZCode / WorkBuddy → VS Code。
    - **一键复制位置**：示例代码框右上角内嵌悬浮一键复制小图标按钮（复制后原地变为绿色对勾反馈 2s），底部不再重复放置复制按钮，仅保留提示文案。
    - **切换过渡**：代码展示区使用固定高度 `h-36`（内部滚动）避免不同示例长度切换导致 Popover 高度跳变；提示与代码内容容器以 `key={active.id}` 切换重挂载并播放 `animate-in fade-in-0 slide-in-from-top-1 duration-200`（加 `motion-safe:` 支持减少动画偏好）淡入下滑过渡；标签按钮颜色切换带 `transition-colors duration-200`。
    - 所有示例中的 Token 一律使用占位符 `<后端提供的 token>`（生成函数不接收真实 Token 参数，从结构上杜绝泄露）；开启 Token 时显示提示文案要求把占位符替换为真实令牌。提示文案同时告知用户也可以直接把 MCP 地址发给对方 AI 助手帮其配置。

## 状态所有者、数据流与事件顺序

### 所有者划分
- **唯一可变状态所有者**：Host 侧 `ApiDocShareService` 实例（在 `packages/services/src/api-doc-share/` 实现，注册进 `createLocalServices` 的 `ServiceCollection`）。所有配置读取与写命令只能经由 `IApiDocShareService`。
- **持久化事实源**：`<appConfigDir>/api-doc-share.json`，由 `ApiDocShareService` 独占读写。
- **UI 状态**：设置页 hook 只持有从 `getState()` / `listProjectFiles()` 拉取的投影与加载中/错误提示，不作为持久事实源；任何命令成功后重新拉取 `getState()`（或用返回的最新 `state` 替换本地投影）。
- **释放路径**：`packages/services/src/node.ts` 的 `disposeServiceResources` 与 `disposeServiceResourcesAndWait` 必须把本服务纳入 dispose，关闭 HTTP server（断开 keep-alive 连接），防止 Host 退出时端口残留。

### 配置变更与 MCP 读取时序

```
设置页 UI (hook)                 ApiDocShareService (唯一 Owner)              前端 Agent 客户端
      │                                  │                                        │
      │─ setProjectDocs / updateSettings →│                                        │
      │                                  │ 进入串行 mutationQueue                   │
      │                                  │ 校验输入 → 改内存已提交状态 → 原子写盘     │
      │←─────────── 最新 state ──────────│                                        │
      │                                  │                                        │
      │                                  │←── HTTP POST /mcp/<shareId> (tools/call)│
      │                                  │ 查 shareId（无 → 404）                  │
      │                                  │ 校验 Bearer token（不符 → 401）          │
      │                                  │ 工具调用时实时读内存最新 selectedPaths   │
      │                                  │ + realpath 校验 + readFile 磁盘最新内容  │
      │                                  │── 返回该章节/全文 JSON-RPC ────────────→│
      │─ dispose()（Host 退出）─────────→ │ server.close + closeAllConnections     │
```

- **串行队列与幂等键**：所有修改配置或监听状态的公共方法共享同一个内部 Promise 链 `enqueueMutation`，后到的写等待先到的写完成（含落盘与必要的重启监听）后才执行。重复点击启动/停止/相同勾选内容幂等，不产生重复监听或多余 revision。
- **并发与纵深加固（Review 修复项）**：
  - 释放竞态防护：`startListener` 在 `await listen` 完成后二次检查 `disposed`，若期间已释放则立即关闭新创建的监听实例不赋给 `this.server`；`disposeAllAndWait` 先置 `disposed = true` 再排入 `enqueueMutation` 等待前序写任务收口。
  - 忽略目录纵深防御：MCP 数据源 `listSelectedIds` / `listSummaries` / `readDocContent` 均过滤 `ignoredDirs` 前缀路径，即使 `setProjectDocs` 被绕过 UI 直接写入被忽略文件也不会被读取或列出。
  - HTTP 请求体上限：`POST /mcp/<shareId>` 声明的 `Content-Length` 超过 1 MiB 时返回 `413`。
  - UI 状态同步防竞态（`docShareConcurrency.ts`）：`ProjectionFreshnessGuard` 丢弃在 mutation 期间完成/之后返回的旧 `getState` 读快照，以及非最新发起的读结果；`createSelectionUpdateQueue` 把勾选变更以「基于最新已提交值的增量函数」串行执行，快速连续勾选不丢失、失败回退到本次执行前的已提交值；忽略目录变更（服务端原子取消部分勾选）经 `enqueueAuthoritative` 进入**同一队列**并用服务端返回的最新 `selectedPaths` 刷新队列缓存，避免双写路径；`ApiDocShareDocList` 按 `projectKey` 加 `key` 渲染，切项目自动重置搜索词与只看已选状态。
  - 端口粘滞与监听切换韧性（`listenerLifecycle.ts`）：`port: 0` 自动分配端口后回写持久化为固定端口，重启 Host 或重启监听仍使用同一端口（URL 不变）；运行中改监听参数优先零停机切换（先起新监听再关旧监听），同端口换 host 等重叠场景需停旧重试，若新参数启动失败（如端口被外部占用）**自动恢复原监听参数继续运行**（`runtime` 如实反映当前运行端口并返回失败原因，旧端口上的前端服务不中断）；HTTP 启停 IO 封装在 `listenerLifecycle.ts`，串行队列仍统一由 `ApiDocShareService.enqueueMutation` 持有（禁止嵌套排队死锁）。
  - `get_api_doc` 的 `id` 匹配与 `section` 一致：先精确匹配，不匹配时在已勾选且未被忽略的集合内做大小写不敏感兜底，仍绝不访问未勾选文件。
- **读取不缓存**：MCP 读取路径不进入写队列、不缓存 `index.json` 或正文，直接读取 owner 当前已提交的内存引用（不可变替换），读取磁盘文件为异步 IO。
- **远端与实时性边界**：本功能只涉及本机 Host 的本地 HTTP 监听和文件 IO，不涉及 `desktop-continuous` / `web-remote-replayable` 会话流，也不向 Agent 推送通知；前端是否重新拉取由前端自己的对话时机决定。

## 接口契约

### 频道与类型

- `ServiceChannels.ApiDocShare = "api-doc-share"`（`packages/shared/src/channels.ts`）。
- 服务契约与 descriptor：`packages/services/src/api-doc-share/apiDocShare.ts`，从 `@zcode/services` 根入口导出（browser-safe，仅 `import type` 与 `createServiceDescriptor`，绝不引入 `node:fs` 等）。
- `IServiceAccessor` 新增可选字段 `readonly apiDocShareService?: IApiDocShareService`；`packages/client/src/remoteServiceAccess.ts` 通过 `ProxyChannel.toService` 代理。

### 数据结构

```ts
export const API_DOC_SHARE_SCHEMA_VERSION = 1 as const;
export const DEFAULT_API_DOC_SHARE_PORT = 7321;
export const MAX_DOC_SHARE_BYTES = 2 * 1024 * 1024;
export const MAX_SELECTED_PATHS = 500;

export interface ApiDocShareServerSettings {
  host: string;        // 默认 "0.0.0.0"
  port: number;        // 0..65535，默认 7321
  token: string;       // "" 表示不启用鉴权
}

export interface ApiDocShareProjectView {
  projectKey: string;
  shareId: string;         // 稳定 URL 段，如 "p-0123456789"
  rootDir: string;         // 本机规范化绝对路径
  label: string;
  selectedPaths: string[]; // POSIX 相对路径，已排序去重
}

export interface ApiDocShareRuntimeView {
  running: boolean;
  host: string;            // 实际监听 host（未运行为配置值）
  port: number;            // 实际监听端口（未运行为配置值）
  lanBaseUrls: string[];   // 可用于拼项目 MCP URL 的 base URL 列表
  startedAt: string | null;
}

export interface ApiDocShareStateView {
  settings: ApiDocShareServerSettings;
  projects: ApiDocShareProjectView[];
  runtime: ApiDocShareRuntimeView;
  warning: string | null;
}

export interface ApiDocShareFileCandidate {
  path: string;          // POSIX 相对路径，作为文档 id
  title: string;         // 文件名（不含扩展名），避免扫描全目录时逐文件读盘
  sizeBytes: number;
}

export type ApiDocShareFailureReason =
  | "invalid-input"
  | "not-found"
  | "invalid-directory"
  | "path-outside-root"
  | "too-many-selected"
  | "too-large"
  | "start-failed"
  | "io-error";

export type ApiDocShareResult<T = ApiDocShareStateView> =
  | { ok: true; value: T }
  | { ok: false; reason: ApiDocShareFailureReason; message: string; state?: ApiDocShareStateView };

export interface IApiDocShareService {
  getState(): Promise<ApiDocShareStateView>;
  updateServerSettings(input: Partial<ApiDocShareServerSettings>): Promise<ApiDocShareResult>;
  startServer(): Promise<ApiDocShareResult>;
  stopServer(): Promise<ApiDocShareResult>;
  addProject(input: { rootDir: string; label?: string }): Promise<ApiDocShareResult<ApiDocShareProjectView>>;
  removeProject(input: { projectKey: string }): Promise<ApiDocShareResult>;
  listProjectFiles(input: { projectKey: string }): Promise<ApiDocShareResult<{ files: ApiDocShareFileCandidate[]; truncated: boolean }>>;
  setProjectDocs(input: { projectKey: string; selectedPaths: string[] }): Promise<ApiDocShareResult>;
}
```

### HTTP 端点

- `GET /healthz` → `200 { "ok": true, "service": "zcode-api-doc-share" }`。
- `POST|GET|DELETE /mcp/<shareId>` → 按产品规则 7/8 鉴权与路由到对应项目工具处理。
- 其余路径 `404`，`/mcp/<shareId>` 非法方法 `405`，`shareId` 未登记 `404`。

### 内部复用结构（`packages/services/src/api-doc-share/`）

复用并迁移原 `packages/api-docs-mcp/src/` 的核心实现到此目录（随后删除独立包 `packages/api-docs-mcp/`）：
- `markdown.ts`：纯函数 `extractSections` / `extractTitle` / `deriveSummary` / `sliceSection`（修正围栏长度匹配，无 Node IO，可在单测直接测）。
- `mcpTools.ts`：工具定义与 `createProjectDocsMcpServer({ label, listDocs, getDoc })`（依赖 `@modelcontextprotocol/sdk`）。
- `apiDocShareServer.ts`：局域网 HTTP 监听、路由、token 校验、LAN IP 探测、无状态 MCP transport 挂载。
- `apiDocShareStore.ts`：持久化 JSON 读写、原子写、结构校验、损坏备份。
- `apiDocShareService.ts`：唯一状态所有者实现（内存配置 + 串行队列 + 扫描 + 勾选校验 + MCP 数据源绑定），工厂 `createApiDocShareService(options)` 支持注入 `dataDir`、`now`、测试用临时目录。
- `packages/services/package.json` 增加依赖 `"@modelcontextprotocol/sdk": "1.29.0"`，删除独立 `packages/api-docs-mcp` 后同步根 `package.json`（保持 `typecheck` 不含独立包；新增 `"test:api-doc-share": "node --import tsx --test packages/services/test/apiDocShare*.test.ts"`）与 `pnpm-lock.yaml`。

## 标题栏入口交互（`WorkspaceApiDocShareEntry`）

1. 通过 `useApiDocShare` hook（`packages/ui/src/hooks/useApiDocShare.ts`）访问 `useOptionalBaseWorkspaceServices()?.apiDocShareService`；服务不存在（旧 Host）时不渲染按钮。目录组件与纯函数位于 `packages/ui/src/api-doc-share/`（`ApiDocShareDocList.tsx`、`apiDocShareHelpers.ts`）。
2. 紧凑布局（Popover 宽 `w-[28rem]`、最大高 `max-h-[86vh]`，`flex flex-col overflow-hidden`；顶部控件区 `shrink-0`，文档区 `min-h-0 flex-1` 弹性占满剩余高度，仅文件列表内部滚动，避免小框嵌套双层滚动）：
   - **启停行（一行）**：运行状态点与文案（运行中显示端口）+ 「启动服务 / 停止服务」按钮。
   - **已共享项目下拉行（一行）**：小标签 + `size="sm"` 下拉同行显示；默认当前窗口项目，可切到其他已共享项目查看/复制；路径仅作 `title` 悬停提示，不单独折行占位。当前窗口项目未添加时可一键「启用当前项目共享」。
   - **URL 行（一行）**：单行省略 `code` 地址 + 右侧两个紧凑图标按钮（复制地址、复制客户端配置 JSON）；下方一行精简固定地址提示（“固定地址，勾选或重启不变，前端配一次即可”）。URL 取 `lanBaseUrls[0]`。
   - **互斥折叠面板行（收起时一行）**：两个并排触发按钮「监听设置」与「Agent 连接示例」，同一时刻最多展开一个全宽面板（再点收起），替代两个各自占行的 `<details>`：
     - 监听设置面板：监听范围下拉（`0.0.0.0` / `127.0.0.1`）、端口（0 自动分配）、Token（可显隐）与保存；运行中改地址/端口自动重启，Token 立即生效。
     - Agent 示例面板：DSH（默认）/ Claude Code / Cursor / ZCode / VS Code 切换，`h-36` 固定高度代码框 + `motion-safe:animate-in` 切换过渡与复制。
   - **文档勾选区（`ApiDocShareDocList`，按一级目录分组折叠，弹性填满剩余高度）**：
     - **一级目录分组**：按路径第一段目录分组（无 `/` 的文件归入「根目录」组，key 为空串 `""`）。组排序：「根目录」最前 → 普通目录按字典序 → `.` 开头的隐藏目录（如 `.opencode`）沉底。组内文件按完整路径排序。
     - **组头行**：展开/收起箭头（点击组名切换）+ 整组勾选框（支持 `indeterminate` 半选）+ 目录名与 `已选 x / 共 y` 计数 + 「忽略此目录」小图标（根目录组不显示忽略按钮，防止把根目录整个屏蔽）。未手动展开过的组默认收起（打开先看到目录概览）；**搜索词非空时强制展开所有匹配组**（不被此前手动收起状态覆盖，清空搜索后恢复原手动展开状态）；「只看已选」模式下默认展开有匹配行的组（可手动收起）；用户手动展开/收起状态在单次弹层会话中记忆。工具区提供「全部展开 / 全部收起」小按钮。
     - **组内文件行**：双行结构（首行文件名加粗，次行显示组内子目录路径、无子目录则显示根目录名或省略），已勾选行淡色底色高亮，不自动置顶跳动。扫描不到的已勾选文件归入所属一级目录组并标「不可读」。
     - **工具条（单行或两行紧凑）**：第一行「已选 N 份」（点击切只看已选）+「忽略目录」按钮（带已忽略数量角标，切换忽略配置面板）+ 刷新图标；第二行「全选筛选 / 取消筛选 / 全部展开 / 全部收起」紧凑小按钮，避免单行挤压。
     - **忽略目录配置面板**（点「忽略目录」展开）：手动输入相对目录路径添加 + 常用 Agent 目录快捷屏蔽胶囊（`.opencode`、`.claude`、`.agents`、`.codex`、`.cursor`，只显示未忽略的）+ 当前已忽略目录列表及每项「恢复」按钮；明确提示“被忽略目录下的已勾选文件会自动取消共享”。所有变更立即调用 `setIgnoredDirs` 落盘生效。

## 验收场景

1. **隔离互不干扰**：原 MCP 相关文件 diff 为空；原 `mcp` 设置页行为不变。项目 A 勾选 `a.md`，项目 B 勾选 `b.md`；用项目 A 的 URL `list_api_docs` 只见 `a.md`，`get_api_doc({ id: "b.md" })` 返回 `isError: true`；请求未登记的 `/mcp/p-unknown` 返回 404。
2. **实时生效**：服务运行中，页面把 `b.md` 加入项目 A 勾选 → 不重启服务，`list_api_docs` 立即出现 `b.md`；修改磁盘上 `a.md` 正文保存 → 下一次 `get_api_doc` 返回新正文；取消勾选 `a.md` → 后续 `get_api_doc` 报错。以上过程中 `get_api_doc({ section })` 只返回目标 `##` 章节（代码围栏内的 `## ` 与 4 反引号外层场景均测试）。
3. **路径安全**：构造越界 `selectedPaths`（`../outside.md`、绝对路径、反斜杠路径）`setProjectDocs` 拒绝且原配置不变；项目内符号链接指向项目外 `.md` 时，`list_api_docs` 标 `missing: true`（或读取时）拒绝，`get_api_doc` 返回 `isError: true` 且不泄露内容。
4. **鉴权与端点**：设置 token 后，无 token / 错 token 请求 `/mcp/<shareId>` 返回 401（token 立即生效无需重启）；`GET /healthz` 无 token 返回 200；`PUT /mcp/<shareId>` 返回 405。
5. **持久化与重启**：修改端口、token、勾选集合、添加项目后重新创建 service 实例读取同一 `dataDir`，配置与 `shareId` 完全一致，但 `runtime.running` 为 `false`（不自动开端口）。`api-doc-share.json` 写入非法 JSON 后启动不崩溃，原文件备份为 `.corrupt-*` 且 `warning` 非空。
6. **启停幂等与端口冲突**：重复 `startServer` 成功；`stopServer` 两次成功；端口被外部进程占用时 `startServer` 返回 `ok: false` 且 `runtime.running === false`，释放占用后可再次启动成功。
7. **工具只读契约**：`tools/list` 只返回 `list_api_docs`、`get_api_doc`，annotations 均为只读非破坏，响应不含 `structuredContent`；`list_api_docs` 文本解析后不含正文内容。
8. **扫描与 UI**：扫描忽略 `node_modules` 等目录、按路径排序；UI 使用 `text-ui-*` 字号、`zh-CN`/`en-US` 词条齐全、`pnpm typecheck` 与 `pnpm lint` 无新增错误、`pnpm architecture:check --changed` 通过。
9. **标题栏入口**：右上角文档共享图标按钮点击后弹出当前项目的启动/停止与文档勾选浮层；启动服务后按钮右上角出现呼吸小绿点（`motion-safe:animate-ping`），停止后消失；未添加的本地项目可一键启用当前项目共享；远端项目不自动按本机路径添加。
10. **连接示例**：浮层展开「常见 Agent 连接示例」后，Claude Code / Cursor / ZCode / VS Code 示例中的 URL 与当前项目专属 MCP URL 完全一致；JSON 示例均可被 `JSON.parse` 解析且顶层键正确（Cursor/ZCode 为 `mcpServers`、VS Code 为 `servers`）；开启 Token 时示例带占位符 Authorization 而不含真实 Token。

## 已知限制

- 只支持读取运行 ZCode 本机 Host 可直接访问的文件系统目录；远端 SSH workspace 的远端磁盘文档不在本期直接共享范围（用户可在本机挂载目录后添加）。
- 不做目录内全文检索，`query` 只匹配路径、标题、摘要、章节名；章节仅按 `## ` 二级标题切分。
- 单 Host 单监听端口；Host 重启后需手动在设置页启动共享服务；并发连接数受单进程 Node HTTP 能力约束，面向可信局域网开发协作场景。
