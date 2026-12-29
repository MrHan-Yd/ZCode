# ZCode

<div align="center">
  <img src="public/logo/icons/1024x1024.png" alt="ZCode" width="128" height="128" />
</div>
<p align="center">
  <a href="https://applink.feishu.cn/client/chat/chatter/add_by_link?link_token=47ag983c-8fcb-4d6d-814b-5395193a712c&amp;qr_code=true">飞书社群</a> ·
  <a href="https://discord.gg/z9aBcQXZQ3">Discord</a>
</p>
<p align="center">
  简体中文 | <a href="README.en.md">English</a>
</p>

ZCode 是 AI 编程工作台，提供桌面应用、浏览器界面和终端 Agent。本仓库包含客户端、后端服务、共享 UI，以及 Agent CLI 与运行时源码。

> **macOS 启动提示「已损坏」？** 发行包未签名，首次打开可能被 Gatekeeper 拦截。执行以下命令清除隔离属性后再打开：
>
> ```bash
> xattr -cr /Applications/ZCode.app
> ```

## 更新

- 2026-12-29：更新至 ZCode v4.2.3 版本，新增「接口文档局域网共享（文档共享）」功能：在工作区标题栏右上角新增独立入口（书本图标），不影响原有 MCP 服务器配置。支持按项目一对一隔离共享勾选的 Markdown 接口文档，启动一个局域网只读 MCP 服务，每个项目拥有固定不变的专属地址（`http://<IP>:<端口>/mcp/<shareId>`），前端同事的 Agent 配置一次即可按需调用 `list_api_docs` / `get_api_doc` 拉取文档；本地修改 Markdown 保存后实时生效，无需重新发布。支持按一级目录分组折叠、只看已选、忽略指定目录（自动取消该目录下已勾选文档的共享，方便屏蔽 Agent 生成的目录），以及一键启停、运行中呼吸小绿点提示、端口/监听范围/Token 配置和 DSH / Claude Code / Cursor / ZCode / VS Code 常见 Agent 连接示例一键复制。

- 2026-12-21：更新至 ZCode v4.2.2 版本，修复长会话在冷启动、切换会话或回到底部时消息内容自动向上滚动、正在运行的最新回复被裁掉并显示成「已完成」的问题。会话历史分页现在按完整轮边界合并，尾窗缺失首轮起始信息时自动补齐会在完整轮边界停止，不再级联加载整段历史；当单个长轮本身超过正文窗口的行数或字节预算时，补齐会保留当前尾窗、不裁掉最新行、不脱离尾窗，实时生成的回复继续正常追加；手动向上翻页仍保持原有的预算裁剪与脱离尾窗行为。另更新发布工作流，支持在 macOS arm64 免费 runner（macos-15 / macos-26 / macos-14）之间手动切换重试。

- 2026-12-17：更新至 ZCode v4.2.1 版本，大幅优化大体积会话库的冷开速度与内存占用：引入只读 SQLite 工作线程、紧凑尾部预览旁路通道、轻量问题导航目录（`turnDirectory`）与按锚点范围加载（`rowsAround`），打开长会话不再阻塞事件循环或拉取全量正文；同时为任务查询缓存、工具/工作流展开态、分享状态与 Gateway 事件去重设置容量上限，并将性能统计请求隔离为 5 秒观测超时、补齐首帧 10 秒有界恢复。同步并完善上游 4.2.x 核心能力：新增内置浏览器页面导出（PNG/PDF）、本地 HTML 设计模式、图片预览编辑器、对话选区批注与评论、侧栏搜索/访问面板、Git Worktree 管理、批量项目管理、「用 ZCode 打开」文件关联附件、渲染进程崩溃恢复与熔断、官方插件（Design / ZCode Sites）与本地鉴权命令端点。同时修复模型重复输出循环、大批量 Git 路径命令行超限、Bash Git 仓库越界作用域、未闭合 ANSI-C 引号解析卡死、UTF-8 多字节切片编码识别、存储启动失败恢复退役清理及中文项目记忆目录的升级兼容问题。

- 2026-12-15：更新至 ZCode v4.1.6 版本，使用统计的「项目用量排行」进度条改为按模型分段：同一项目内按模型展示 Token 占比，最多展示 6 个模型（前 5 个 + 其他模型），同一模型在所有项目保持同一颜色，并增加模型颜色图例与悬停明细；旧版数据没有模型拆分时回退为中性色整条。修复提交消息生成没有跟随当前思考等级的问题：现在按当前会话或固定模型配置的思考等级生成，并校验模型支持的档位，不再强制最低档；同时解决 any 等供应商的 GPT-6.1 模型因 `none` 档位被上游拒绝而无法生成提交消息的问题。

- 2026-12-14：更新至 ZCode v4.1.5 版本，使用统计的「应用用量」在模型用量下方新增「项目用量排行」，按项目展示会话数、Token 用量与占比，跟随 7 天 / 30 天范围切换；最多展示 6 行，超出部分合并为「其他项目」。编排团队新增内置「performance」性能优化角色，按「先测量基线、定位热点、在所有者层修复、同条件复测」执行；「全栈」预设自动包含该角色，默认精简团队保持不变。另修复 Git 提交超时被误报为失败的问题：提交超时独立放宽到 10 分钟，超时后通过比较 HEAD 判断提交是否已落库，临时索引清理失败不再覆盖真实提交结果。

- 2026-12-08：更新至 ZCode v4.1.4 版本，修复数据库写入锁冲突导致会话中断的问题：出现 `database is locked` 时写入会自动重试，历史里缺少结果的工具调用会在发送请求前和本轮失败后自动补齐，切换模型也不会再被同一错误卡住，不必重开会话；同时针对大体积会话库做了读写优化（页缓存、内存映射、同步模式、冗余索引清理、会话时间戳写入节流），长会话的打开和写入更稳定。未完成的任务计划现在会自动续跑，同一轮最多 5 次，达到上限后在状态面板显示「本轮暂停」，不再静默收尾；Plan 模式、后台任务运行中、子智能体/工作流子会话不受此约束。另修复存储启动失败后 runtime 无法恢复的问题（失败即退出该进程，重连时重新启动，首帧等待放宽到 60 秒），并修正会话底部状态条与队列面板的堆叠顺序。

- 2026-11-27：更新至 ZCode v4.1.3 版本，修复非 Gemini 模型流式响应中的工具调用可能被丢弃的问题：此前流式结果只从有序内容视图派生工具调用，模型已经发起的调用可能没有被执行，界面会停在「Tool call ended without a terminal event.」；现在统一按「有序优先、缺失时回退聚合」解析，Gemini 行为不变。

- 2026-11-27：更新至 ZCode v4.1.2 版本，修复 Google 模型支持引入的历史兼容问题：有序内容回放现在只对 Gemini 生效，其他供应商的旧格式历史恢复为原来的聚合回放，避免历史被错误重排或补上并不存在的签名。

- 2026-11-26：更新至 ZCode v4.1.1 版本，新增 Google Gemini 原生 GenerateContent API 支持（新的 `gemini-generate-content` 供应商格式，走 Gemini 原生协议而非 OpenAI 兼容），并完善推理与工具调用流处理。编排团队新增内置「bug-fixer」修复角色；状态面板里运行中的子智能体（包括编排派发和前台运行）可以直接停止；修复 Git 工具入口在工作区没有未提交改动时消失，以及停用的同名用户角色让内置角色显示为不可用的问题。

- 2026-11-23：更新至 ZCode v4.0.1 版本，新增「编排模式」：把一句话目标拆成带依赖关系的计划，由调度器按步骤依赖确定性派发子智能体；运行中继续发消息会排队并入同一编排，可随时中断，也能在原运行上原地修订计划（保留已完成步骤），并支持冷启动恢复。编排派发的子智能体在时间线里沿用原有 Agent 行展示，状态面板的「编排计划」分区展示步骤依赖、状态与耗时。修复编排模式下已结束子代理点开详情看不到历史会话的问题：即使父会话没有 Agent 工具记录，也能从运行事件和后台结果恢复子代理列表，并以只读子会话打开完整历史。Git 工具的工作区刷新改为单一刷新源：打开 Git 工具或提交预览立即刷新，文件事件按静默窗口合批，提交预览与主面板共用同一次结果。子智能体的内置角色颜色统一到同一套身份解析，设置页色点与对话、计划中的角色颜色保持一致。

- 2026-11-17：更新至 ZCode v3.19.4 版本，模型设置里 CommandCode、ClinePass、Ollama Cloud 三家内置供应商按接口格式拆成「Chat / Anthropic / Responses」三张卡片，分别对接 Chat Completions、Anthropic Messages、OpenAI Responses 三种协议，同一条 API Key 可以按模型能力挑协议：CommandCode 的 11 个 Claude 模型只出现在 Anthropic 卡片，53 个同时支持 chat 与 responses 的开放模型在两张卡片里都能选，6 个只支持 chat 的模型不会出现在 Responses 卡片；原有卡片改名为「…(Chat)」，已保存的供应商不受影响。设置页新增「请求日志」：用「请求日志 / 供应商 / 模型」三个视图只读分页查看模型调用记录，可按今日 / 最近 7 天 / 最近 30 天以及成功、失败状态筛选，不记录请求与响应正文。

- 2026-10-29：更新至 ZCode v3.19.2 版本，模型设置新增 Ollama Cloud 供应商：官方托管端点是 `https://ollama.com/v1`，内置 23 个模型（DeepSeek V4.1 / V4 Pro、GPT-OSS 120B / 20B、MiniMax M3 系列、Nemotron 3 系列、Kimi K3 / K2.6 / K2.7 Code、GLM 5.3 / 5.2、Gemma4、Mistral Large 3 / 4 等），API Key 在 `https://ollama.com/settings/keys` 申请；同时给 CommandCode、ClinePass 两家内置供应商补上官方 Logo，浅色与深色主题各用对应配色。这三家的推荐参数也已加入「模型智能配置」的远端同步库，点一次「同步」即可拿到准确的上下文窗口与最大输出，不再落到兜底值。

- 2026-10-21：更新至 ZCode v3.18.8 版本，设置页新增「提示词库」，可以把常用提示词存起来重复使用：每条提示词支持名称、正文、标签和快捷键别名，列表可以搜索、置顶、删除（删除需二次确认），并记录最近使用时间。在聊天输入框里输入 `;`（中文输入法下的 `；` 也可以）就能唤出提示词面板，继续输入名称或标签筛选（也可以直接输入完整别名），选中后把正文插入输入框再发送；`;` 只在行首或空格后触发，正文里紧贴前文的分号不会被误判。提示词库也能像 MCP 一样同步到 GitHub 私有 Gist：设置页右上角「⋯」里可上传、下载或从本地备份还原，下载先预览再确认，应用前自动备份并在失败时回滚。
- 2026-10-21：更新至 ZCode v3.18.7 版本，技能也能像 MCP 一样同步到 GitHub 私有 Gist：设置页「技能 → 已安装」右上角「⋯」里可上传、下载或从本地备份还原，个人级与项目级各用一份独立 Gist，文本文件原样同步、二进制文件自动编码，下载先预览再确认、应用前自动备份并在失败时回滚；同时优化了「使用统计 → 应用用量」的首次打开速度，用量聚合由多遍扫描改为单遍聚合并补上覆盖索引，本机实测查询耗时约降到原来的五分之一，30 秒内重复打开设置页直接复用缓存。
- 2026-10-20：更新至 ZCode v3.18.6 版本，修掉打包失败的问题——v3.18.5 因此没能生成安装包，功能内容与 v3.18.5 相同（见下条），装到 v3.18.6 即可。
- 2026-10-20：更新至 ZCode v3.18.5 版本，「同步配置」支持项目级：子智能体与 MCP 服务器在设置页切到某个项目分区后，可以单独上传/下载该项目的配置，用的是带项目名的独立 Gist（如 `zcode-subagents-config-sync:ZCode`），与用户级配置互不干扰，状态行会显示当前作用在哪个项目；项目级下载会写进项目目录下的 `.zcode/agents` 与 `.zcode/config.json`，应用前自动备份、可从备份还原（同名文件夹的项目会共用一份 Gist）。子智能体的颜色标记从 12 色扩到 16 色（新增深红、深绿、深蓝、深紫），已被自建子智能体用过的颜色会打上圆点，方便新建时避开重复，标记只提示不限制选择，内置子智能体即使占了颜色也不参与统计。归档管理页的项目下拉不再列出「外部已被移除、且当前工作区没有归档记录」的项目。
- 2026-10-19：更新至 ZCode v3.18.4 版本，修掉「同步配置」里上传到 GitHub 私有 Gist 必定失败的问题——子智能体、MCP、模型设置三处上传此前都会停在「同步失败：HTTP 422」，现在可以正常上传了。同时把 GitHub 返回的校验原因一并显示出来，失败时不再只有一句状态码。
- 2026-10-18：更新至 ZCode v3.18.3 版本，「模型设置」现在也能同步到 GitHub 私有 Gist：在模型设置页右上角的「⋯」菜单里上传或下载，供应商、模型列表与调序、模型参数、默认模型选择都会同步，各用一份独立 Gist，与子智能体、MCP 的同步互不干扰。**API Key 不会上传**，下载也不会覆盖本机已有的 Key，换新机器时需要重新填写；下载同样是先给出变更计划再确认，默认只增不删、可显式选择镜像远端，应用前自动备份，也能从本地备份还原。
- 2026-10-18：更新至 ZCode v3.18.2 版本，「同步配置」的下载在应用前会把本地配置整份备份，现在可以直接在设置页的「⋯ → 从备份还原…」里挑一份还原回来：还原前会再给当前状态备份一次，选错可以再还原回去；列表里能看到备份目录路径与每份的条目数，备份最多保留 10 份、超过 30 天自动清理。另外同步的元数据与备份改为跟随设置里的「数据存储路径」，自定义数据目录后不再固定写在 ~/.zcode 下。
- 2026-10-17：更新至 ZCode v3.18.1 版本，在「同步配置」里登录 GitHub 账号后，子智能体与 MCP 服务器的配置可以上传到该账号的私有 Gist，也能从远端下载同步回本地（两者各用一个 Gist，互不干扰）；下载先给出变更计划再确认，默认只增不删、可显式选择镜像远端，应用前自动备份本地配置并在失败时回滚；上传前扫描疑似密钥并提示，私有 Gist 不是加密存储；另外设置页「模型智能配置」的已配置规则列表改为默认收起。
- 2026-10-15：更新至 ZCode v3.18.0 版本，生成提交消息、提示词增强、会话标题这类辅助请求改用流式调用，修掉在部分第三方 API（例如只支持流式取正文的转发网关）上必定失败的问题；聊天里缺文件变更摘要的轮次改为按需回填，冷恢复后不再出现空的文件变更胶囊；会话统计面板补上子会话与子代理的输出速度；冷恢复首帧的三段只读查询改为并发，打开长会话更快。
- 2026-10-15：更新至 ZCode v3.17.9 版本，聊天消息里带行号的文件链接（如 Foo.java:263、Foo.java#L263）点开即定位到该行并高亮，不再停在文件开头；同一文件重复点击复用同一个标签页，滚动离开后再次点击仍会回到目标行；目标行因文件被改动而超出范围时在顶部给出提示，而不是点了没反应。
- 2026-10-14：更新至 ZCode v3.17.6 版本，提交弹窗的提交范围改由逐文件勾选表达，清单按「已暂存的更改 / 更改 / 未进行版本管理的文件」分组，原来的「包含未暂存的更改」开关删除：只勾「已暂存的更改」就只提交索引里已暂存的内容，用 git add -p 只暂存了一部分的文件不再被整份带进提交，未暂存的改动留在工作区；分组可折叠，展开收起带过渡动画。
- 2026-10-12：更新至 ZCode v3.17.5 版本，会话统计面板把「输出速度」拆成两行：「平均输出速度（TPS）」是整个会话的累计口径，「当前输出速度」是运行中的实时估算。两者本来就不是同一个量，并列给出后，工具条上的数字与面板不再看起来对不上。
- 2026-10-12：更新至 ZCode v3.17.4 版本，拉取改到 Git 工具里独立一行（点它即拉取，行尾显示落后多少个提交），不再藏在「提交或推送」的弹窗里；主按钮回到只负责提交与推送。
- 2026-10-11：更新至 ZCode v3.17.3 版本，修复 Git 拉取的若干问题：拉取结果面板不再被随后的刷新冲掉，拉取量稳定可见（提示里同时给出文件数与增删行数）；有上游分支的干净仓库不再隐藏 Git 入口，落后远端但还没 fetch 时也能拉取；远端分支已被删除时给出明确提示；读取分支状态失败时不再误报「已是最新」。
- 2026-10-11：更新至 ZCode v3.17.2 版本，Git 工具新增「拉取」：提交弹窗、主按钮与推送弹窗三处都能一键拉取远端代码，有更新时展示拉到的提交数、文件数与增删行数，没有更新则明确提示「已是最新」；无远程、无上游分支、本地改动会被覆盖、合并冲突、认证失败、网络不可达、超时等情况都有可读提示。内置模型规则补齐 Muse Spark 1.x 家族（1M 上下文 / 131k 最大输出，输入支持图片、视频与音频）。
- 2026-10-11：更新至 ZCode v3.17.1 版本，归档管理页补齐「任务索引里出现过的所有工作区」来源，修复很久没打开的项目里的归档任务在页面上看不到的问题。
- 2026-10-11：更新至 ZCode v3.17.0 版本，归档任务支持「彻底删除」：物理删除会话消息、快照与相关文件并回收磁盘空间（不可恢复），设置页「归档管理」提供单条、按项目、全部三种入口。
- 2026-10-11：更新至 ZCode v3.16.5 版本，自动归档改为扫描所有已知项目并增加常驻定时扫描，修复部分归档任务在列表里看不到的问题；设置页新增按项目分组的「归档管理」，可取消归档、移除或批量删除；`@` 引用文件搜索支持取消被取代的查询，并去掉打开面板时的全量排序。
- 2026-10-9：更新至 ZCode v3.16.2 版本，修复提示词增强必定报错、取消无法真正中断生成的问题；统一记忆与数据目录口径，改过「数据存储路径」后设置页不再看不到已有记忆，且搬移数据目录时会一并带走记忆；历史会话冷恢复期间改为显示加载骨架与上一轮回复预览。
- 2026-10-8：更新至 ZCode v3.16.1 版本，修复提交后 Git 工具入口随工作区变干净而消失、未推送的提交无处可推的问题。
- 2026-10-8：更新至 ZCode v3.16.0 版本，提交弹窗支持勾选本次要提交的文件；Review 面板文件右键可按文件暂存、取消暂存与撤销更改；设置页「记忆」支持在应用内查看正文与删除单条记忆，并在数据目录搬移后提示未生效的旧记忆。
- 2026-10-7：更新至 ZCode v3.15.3 版本，修复 macOS 上更新弹窗一闪而过、点不到「重启以更新」的问题：未签名发行下改为「前往下载」引导到 Release 页手动安装。
- 2026-10-2：更新至 ZCode v3.15.2 版本，降低文件遍历与 Bash 解析的重复开销、收紧代码高亮的内存占用，并缩短强制升级检查的启动等待。
- 2026-9-30：更新至 ZCode v3.15.1 版本，自动更新源与启动强更门禁改用 GitHub Releases；`/` 面板新增 MCP 对话引用；下线登录、升级、推荐提示词与内置预置供应商等入口。
- 2026-9-30：更新至 ZCode v3.15.0 版本，聊天框新增「会话统计」入口（模型用时、工具调用用时、首 token 平均、输出速度）。
- 2026-9-23：更新至 ZCode v3.14.3 版本。

## 初始化

准备 Git、Node.js **24.14.0** 和 pnpm **10.33.2**，版本以 [mise.toml](mise.toml) 为准。以下开发和打包命令均在仓库根目录执行。

```bash
pnpm bootstrap
```

`pnpm bootstrap` 安装 workspace 依赖、准备桌面本地运行资源，再执行 `build:bootstrap`。

Agent CLI 与运行时源码位于 [apps/zcode-cli/](apps/zcode-cli/)，作为普通目录随本仓库一起克隆，无需单独拉取或初始化 Git submodule。

根据需要选择其他初始化或构建入口：

| 命令                           | 用途                                                              |
| ------------------------------ | ----------------------------------------------------------------- |
| `pnpm install`                 | 安装依赖                                                          |
| `pnpm prepare:desktop-runtime` | 准备桌面运行资源，默认包含远程资源准备                            |
| `pnpm prepare:remote-assets`   | 单独准备远程运行资源                                              |
| `pnpm bootstrap:with-remote`   | 初始化依赖、本地与远程资源，并串行构建相关包；跳过桌面应用 bundle |
| `pnpm build`                   | 递归执行各 workspace 包的构建脚本，包括包内的资源准备步骤         |

默认 `bootstrap` 跳过远程资源准备，适合本地桌面开发。使用远程工作区或验证远程发行资源时，再运行对应准备命令。

## 开发与运行

### 桌面版

```bash
pnpm dev:desktop

# 使用测试环境
pnpm dev:desktop:test
```

`pnpm dev:desktop` 默认等同于 `pnpm dev:desktop:prod`，使用生产服务配置。启动脚本会准备本地运行资源、构建桌面 Agent，再启动 Electron 和源码监听。

需要独立开发数据目录时，可设置 `ZCODE_DATA_BASE_DIR`。例如在 macOS / Linux 中：

```bash
ZCODE_DATA_BASE_DIR="$HOME/.zcode-dev-home" pnpm dev:desktop:test
```

### 远程功能（SSH/WSL）

先执行 `pnpm bootstrap:with-remote` 准备远程资源（mock-cdn），再 `pnpm dev:desktop`；连接远程项目时资源选择「本地下载后上传」。开发态资源取自本地 `packages/desktop/mock-cdn` 和本地构建产物，经 SFTP 上传到远程，不访问 CDN。

### Web 开发

修改 Web 或后端源码时，使用开发模式：

```bash
pnpm dev:web

# 指定后端工作区（macOS / Linux）
ZCODE_SERVER_WORKSPACE=/path/to/project pnpm dev:web
```

该命令同时启动 Web 开发服务器（默认 `http://localhost:5173`）和后端（默认 `http://localhost:3030`）；浏览器访问前者。`/ws` 和一般 `/api` 请求代理到本地后端，`/api/v1/oauth/token` 单独代理到当前配置的产品服务。

Agent 源码修改后，执行 `pnpm --filter @zcode/cli... build` 并重启服务。需要验证完整发行包时，按下方“ZCode 命令行版”打包章节解压运行。

### ZCode 命令行版

命令行发行包包含 TUI、Web 和 Agent，统一使用 `zcode` 启动：无参数进入 TUI；第一个参数为 `--web` 时启动 Web；其他参数交给现有 Agent CLI 处理。两种模式都在本机运行，无需 Electron。

```bash
# 默认进入终端交互界面
zcode

# 启动 Web 界面
zcode --web

# 指定项目和端口，不自动打开浏览器
zcode --web --workspace /path/to/project --port 3030 --no-open

# 查看 CLI 或 Web 参数
zcode --help
zcode --web --help
```

Web 模式默认工作目录为当前目录，监听 `127.0.0.1`，默认不启用访问令牌，自动选择空闲端口并打开浏览器。访问终端输出的地址，按 `Ctrl+C` 停止服务。局域网访问可使用 `--host 0.0.0.0`；监听非本机地址时默认生成访问令牌，使用终端输出的带令牌链接。可通过 `--token` 指定令牌或 `--no-token` 关闭令牌认证。

直接启动通用 Web 服务的 HTTP 入口时，通过 `ZCODE_SERVER_AUTH_TOKEN` 配置 API／WebSocket 认证；通过程序接口创建服务时，使用 `authToken` 选项。

构建方式见下方打包章节。`pnpm build:zcode` 只生成发行包，不会替换 `PATH` 中已有的 `zcode`。如果命令仍指向旧安装或其他源码目录，macOS / Linux 可用 `command -v zcode` 检查，Windows 可用 `where.exe zcode` 检查。

### CLI 源码开发

直接开发 TUI 或 Agent 时，运行源码入口：

```bash
pnpm --filter @zcode/cli dev --help
pnpm --filter @zcode/cli dev

# 构建 CLI 及其 workspace 依赖
pnpm --filter @zcode/cli... build
node apps/zcode-cli/packages/cli/dist/zcode.cjs --help
```

这个入口直接运行 Agent CLI，不经过发行包的 `--web` 分流。开发 Web 用 `pnpm dev:web`；验证统一的 `zcode` 命令，用下方解压后的 `bin/zcode.mjs`。

## 配置

根目录 [.env.example](.env.example) 提供服务地址与构建配置示例，可按需复制到 `.env`，本地覆盖放入 `.env.local`。Desktop 的开发环境通过 `dev:desktop:test` / `dev:desktop:prod` 选择。

| 配置                                 | 用途                                             |
| ------------------------------------ | ------------------------------------------------ |
| `ZCODE_DATA_BASE_DIR`                | 应用数据基目录，数据写入其下的 `.zcode/`         |
| `ZCODE_SERVER_WORKSPACE`             | Web 后端的工作区路径                             |
| `ZCODE_BUILTIN_PROVIDER_CONFIG_FILE` | 本地 Provider 配置文件路径；未设置时使用内置配置 |
| `ZCODE_DIST_BASE_URL`                | 命令行安装脚本使用的下载根地址                   |

运行时变量可在启动命令的环境中显式设置。随客户端发布的默认配置见 [config/README.md](config/README.md)。

## 打包

第三方声明生成、发行校验流程及声明在发行物中的位置见 [third-party/README.md](third-party/README.md)。

### 桌面版

```bash
pnpm bundle:desktop

# 指定目标平台与 CPU 架构
pnpm bundle:desktop -- --os win --arch x64

pnpm bundle:desktop -- --help
```

默认目标为 macOS arm64，默认输出目录为 `packages/desktop/dist/`。`--os` 支持 `mac`、`win`、`linux`，`--arch` 支持 `x64`、`arm64`；实际打包与签名需要目标平台对应的工具和配置。

安装：双击打开产物 DMG，将 ZCode 拖入"应用程序"。本地构建未签名，首次打开若被 macOS 拦截，执行：

```bash
sudo xattr -rd com.apple.quarantine /Applications/ZCode.app
```

### ZCode 命令行版

构建入口为 `pnpm build:zcode`。脚本会依次构建 CLI/TUI、后端和 Web，收集 TUI 的原生库、worker 与运行时依赖，再组装发行包；运行发行包仍需要 Node.js，版本以 `mise.toml` 为准。

打包前必须设置下载根地址 `ZCODE_DIST_BASE_URL`（可放在 `.env`、`.env.local` 或环境变量中），也可以通过 `--base-url` 传入。以下地址是占位示例，发布时替换为实际托管地址：

```bash
pnpm build:zcode --base-url https://downloads.example.com/zcode/

# 已配置 ZCODE_DIST_BASE_URL 时
pnpm build:zcode

# 仅重新组包，复用已有的 Agent、后端和 Web 构建产物
pnpm build:zcode --skip-build

# 查看版本、输出目录等可选参数
pnpm build:zcode --help
```

默认版本取根目录 `package.json`，输出目录为 `dist/zcode/`：

- `releases/<version>/zcode-<version>.tar.gz`：运行包。
- `releases/<version>/sha256.txt`：校验摘要。
- `latest.json`、`install.sh`：版本索引和安装脚本。

完整目录可上传到配置的下载根地址。安装脚本从该地址下载运行包，默认安装到 `~/.zcode/runtime`，并在 `~/.local/bin` 创建 `zcode` 命令。安装目录可通过 `ZCODE_DIST_HOME` 修改，命令目录可通过 `ZCODE_DIST_BIN_DIR` 修改。

旧 Lite 用户需要改用上述构建命令、环境变量和新的安装脚本。新安装不会删除旧 Lite 目录，也不会迁移或删除已有会话数据。

本地调试打包产物时，可直接解压运行，无需上传或安装：

```bash
zcode_version=$(node -p "require('./dist/zcode/latest.json').version")
mkdir -p dist/zcode/debug
tar -xzf "dist/zcode/releases/$zcode_version/zcode-$zcode_version.tar.gz" \
  -C dist/zcode/debug
# 默认启动 TUI
node dist/zcode/debug/zcode/bin/zcode.mjs

# 启动 Web
node dist/zcode/debug/zcode/bin/zcode.mjs --web \
  --workspace "$PWD" --port 3030 --no-open
```

浏览器打开 `http://127.0.0.1:3030`，即可验证同一后端服务托管 Web 页面和 Agent 的完整链路。该端口需要空闲；如正在运行 `pnpm dev:web`，可改用其他 `--port`。

## 仓库结构

| 目录                                                 | 职责                                       |
| ---------------------------------------------------- | ------------------------------------------ |
| `packages/desktop`                                   | Electron Main、Host、Renderer 与桌面打包   |
| `packages/web`                                       | Web 客户端                                 |
| `packages/server`                                    | HTTP / WebSocket 服务与远程连接            |
| `packages/zcode-server-cli`                          | 独立 Server 启动与进程管理                 |
| `packages/ui`                                        | 共享 React 组件、hooks 与 Zustand 状态     |
| `packages/services`                                  | 业务服务与持久化                           |
| `packages/shared`、`packages/rpc`、`packages/client` | 共享协议和类型、RPC 框架、Agent 客户端 SDK |
| `packages/provider`、`packages/provider-node`        | Provider 公共能力与 Node 实现              |
| `apps/zcode-cli`                                     | Agent CLI、TUI、运行时与工具               |
| `scripts`、`config`、`third-party`                   | 构建维护脚本、内置配置与第三方声明材料     |

## 项目声明

功能与优惠范围、维护规则、执行与数据风险，以及许可和第三方版权说明，详见 [NOTICE.md](NOTICE.md)。
