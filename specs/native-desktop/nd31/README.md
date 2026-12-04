# ND31 设置导航、常规、外观与快捷键

## 1. 范围与产品规则

用户已于 2026-12-04 批准按 ND31 范围自主推进。本项只改原生应用和独立 native Host 适配，不改经典客户端或其设置根，不自动导入原版设置、凭据、登录态或 CLI 配置。

基线是 `../nd00/settings.md` 的 SET-OWN、SET-GEN、SET-APP、SET-KEY：17 个导航分区、常规 27 项控件、外观 7 个字段、24 条注册快捷键（22 行可见）。导航不代表 ND32–ND42 的业务同时交付；未交付分区明确显示未实现。浏览器分区复用 ND28 已有 owner。

常规保留语言、interface mode、终端 profile/字体/Windows shell、搜索增强、代理/bypass/CA、Chromium 硬件加速、更新偏好、通知/声音、关闭托盘、防休眠、busy 交互、问答自动处理、完整 IO 留存、reasoning/todos/三类 tool 分组、Git 提交模型、自动归档、数据目录。外观保留 system/zai-dark/zai-light、UI 字号 12–20、独立代码亮暗主题/行号/换行/字号。不恢复隐藏设置与旧引导入口。

## 2. 唯一所有者与根隔离

```text
UI 草稿/字段校验 → SettingsController → setting RPC → native Setting service
                                           → 原子持久化 → 重读 → 平台副作用/投影通知
客户端外观/通知/interface 偏好 → SettingsController → ClientPreferenceStore
                                                        → 原子持久化 → 派生 UI
shortcutBindings 持久快照 → 现有 ShortcutController.SetOverrides → 生效表
```

- native Setting service 是持久 AppSettings 的唯一权威，注入既有 `createLocalServices({settingService})` 端口；使用现有公开 AppSettings schema 校验补丁和完整值。Go 不直接写第二份 AppSettings。
- 固定设置文件是 `RootPaths.BootstrapSettingsFile()`，即原生固定启动根的 `v2/setting.json`，其中含 `dataBaseDir` 定位值。所有普通读写/初始化迁移禁止访问原版 HOME `.zcode/v2/setting.json`。
- HostConfig 显式传 native 固定设置文件和 native 数据根；测试按临时 DataBaseDir 自动获得隔离设置路径，不允许缺省退回真实 HOME。原生入口在设置根缺席或非法时 fail closed。
- 客户端偏好与上次分区由独立的原生 userData JSON owner 持久化，不写 AppSettings。pending 分区是一次性内存意图，不持久化。
- SettingsController 只持有读取投影、在途状态与错误；保存串行，补丁提交，不用旧完整快照覆盖其他字段。异步 load/update 以代际守卫拒绝迟到结果；关闭取消在途、等待本地 worker 清理并阻止新写。RPC 的 PromiseCancel 不会传递到 service 方法，因此 native Setting owner 有独立 `beginShutdown/dispose`，Host 在 stopRpc 前关闭 admission、迁移逐文件取消和 rename 前提交栅栏，之后 drain 已接受 IO；不能把取消客户端等待当成取消持久写。
- Host 冷启动在暴露 stdio 服务前同步持久问答与完整 IO 偏好；只有监听后续设置补丁会使完整 IO 开关在重启后退回默认 false。
- 保存失败保留 UI 草稿和此前快照；已经落盘而平台同步失败显示“已保存、同步失败”，不得假装整体回滚。重读失败保留此前可读投影。
- Local/base 与 workspace 路由保持区别；本轮只接本地单窗口。远端设置不可用时拒绝，不回退写本机。

## 3. 数据目录与启动行为

- 数据目录只能由原生目录对话框产生草稿。取消不改变草稿，保存需校验绝对路径与原版/安装目录禁区。
- native Host 数据实际为 `DataBaseDir/.zcode`（兼容现有 Node 存储结构）；原生启动传入的 DataBaseDir 是 `RootPaths.DataRoot`。改变用户选择的 base 时复制到 `base/.zcode-native/.zcode`，成功后才在固定原生设置文件更新用户 base 指针；当前 Host 不在保存后热切，提示重启。
- 复制跳过符号链接、设置/锁/临时产物；原生自身凭据随原生数据迁移，不读取原版来源。源不删除，失败不提交指针。目标有任何业务文件时整体拒绝迁移，不混合两个 owner 的数据；相同目标不复制。源含 SQLite/数据库或 WAL/SHM 时，必须有公开 quiescence/backup 的一致性快照入口，否则整体拒绝并提示；不能跳过 WAL 却复制活动数据库。环境覆盖数据根时需显示覆盖事实。
- 代理/CA 与内容 Chromium 硬件加速保存后在下一次启动生效。Chromium 设置不是 MyGo GPU 开关；不重启当前浏览器/Office/PPTX 文档。cmd 启动只读取已隔离的原生固定设置文件，将硬件加速值转换成 `ZCODE_NATIVE_CHROMIUM_HARDWARE_ACCELERATION_ENABLED=0/1`；缺省开启，仅 `0` 给浏览器与 Office/PPTX 内容进程追加 `--disable-gpu` / `--disable-gpu-compositing`，正式 fake-launch 测试覆盖缺省/0/1。
- 自动更新本轮只持久化偏好；下载、安装和发行完整流程依 ND42/ND49，不声称已经执行。
- 终端继承 profile/字体由 injected Setting service 供 Node terminal 读取；已有 VT 可 live 覆盖 family，字号不跟随 UI。清空 family 后新 PTY 才重新读取系统 profile，旧 PTY 不假装已经重新检测。
- `integratedTerminalShell` 当前公开 terminal.create 不接受 shell 参数，其设置只影响已有 user-execution 配置链路；底部 PTY 仍按系统 shell 自动选择。原生页明确说明此边界，不以修改全局环境变量绕过并发或擅改经典服务。
- closeToTray 控制现有 WindowManager 的关闭判定，无托盘可用时正常退出；不凭开关虚构托盘资源。PowerController 是防休眠资源唯一 owner，只从 SessionCommandController 的 activeWorks 派生 running，enabled+running 改变时 Acquire/Close；单 worker、无轮询，WaitSettled/Err 可观察失败。Windows 用 SystemRequired 请求，macOS 用生命周期持有的 `caffeinate -i`，Linux 缺少安全公开适配时明确 unsupported，不吞失败或退成阻止显示。不阻止合盖/手动睡眠。
- 通知使用 MyGo 原生 Notification，仅同 session/logEpoch 从有 activeWorks 到无 activeWorks 的边沿触发一次；旧会话/换代/首次空闲快照不重放，声音与总通知相与，通知正文不包含用户消息。开关本身不主动索取系统通知权限。

## 4. 设置导航与交互

- 使用原生单窗口设置页面，侧栏 + 单滚动内容区，标题/面包屑/返回入口；保留工作台运行，不因离开会话停止任务。
- 17 分区/3 组来自当前 `settingsPageConfig.ts`，aliases 和隐藏项按 `settingsNavigation.ts` 归一；上次分区保存失败不阻断页面，未知/隐藏目标回落 general 或当前合法分区。
- 输入字段保持 UI 草稿，保存或 Enter 提交；错误内联显示。布尔/枚举保存成功后才更新投影。字号 Escape 还原、Enter/blur 提交；不改变图标、间距或根几何。
- 中文/英文使用对应标签，系统语言解析为允许语言；主题 system 跟随系统，但偏好仍保存 system。代码和终端字号独立。

## 5. 快捷键

- 复用 `contracts.ShortcutCommands` 和 `app.ShortcutController`，不建立另一套执行分派表；隐藏的两条仍参与冲突检测。
- 支持文本/组合键搜索、替换已分配绑定、未分配第一条录制、显式空数组清空、删除 override 恢复默认、全部恢复默认二次确认。
- 录制与组合键搜索互斥、独占按键；Escape 取消，Backspace 恢复默认；IME/repeat/纯修饰键不录入。退出录制、切区、关闭页均释放独占，录制期间全局命令不执行。
- reserved 系统键拒绝，occupied 显示占用者并确认；物理等价的同命令重复不提交。抢绑仅删除冲突绑定，不静默删除其余绑定。持久化失败不替换生效表。
- 菜单加速键与可用平台 API 联动；若当前 MyGo 没有命令菜单能力，明确登记边界。ND12 任意非 Enter 光标换行端口缺口必须验证，不能仅依据可保存宣称全部可执行。

## 6. 跨任务边界

分享导入深链使用原生 scheme，复用 ND19 ShareController，不注册原版 scheme。分享码为 1–512 位 ASCII `[A-Za-z0-9._~-]`，parse 按 kind+code 去重；Startup 只去重 Ready 以前的 pending，Ready 后重开不被全局吞掉。View FIFO 等当前导入框关闭且无 import busy 后逐个预填，不覆盖当前草稿、不自动网络导入或发布。

```text
launch → Startup pending → OpenShareImport 互斥队列 → Content 帧内预填
                                                     → 用户点击 → ShareController.Import
```

模型目录消费复用已有 model-selection 查询；供应商 CRUD/API/Key/请求参数属于 ND32，账户/余额属于 ND39。ND06 的凭据与旧配置导入不自动进行，本轮不复制敏感数据。

真实多窗口宿主尚未落地，本轮实现单窗口、可测试的状态隔离与同步事件语义；真实多窗口验收未完成，必须在任务状态和验证记录中保留。远端/手机 delivery 不新增任何执行 owner，随 ND45。

## 7. 验收与测试（先测试后实现）

- contracts：字段类型/enum/边界、27/7 账本、17 导航/aliases/隐藏门禁、快捷键平台等价/reserved/conflict/steal。
- app：load 迟到、补丁串行、保存失败保留投影、保存后同步失败、关闭、快捷键生效只在成功后、偏好存储失败与切区独占清理。
- transport：setting get/update/updateDataBaseDir 方法与参数、fail closed、schema 结果保真、连接换代。
- native Host：临时设置根 + 原版 sentinel，启动/get/update/重启不读写 sentinel；并发补丁不丢字段；非法值拒绝；数据迁移失败不提交指针。
- 原生 UI/headless E2E：进入设置/导航/返回、三类页面、修改并重启恢复、保存拒绝、录制冲突确认/取消、主题字号和独立预览偏好消费。
- 必需门禁：native build/test/vet/fmt-check、native Host bundle/check、architecture:check --changed、根 typecheck 与 lint。测试临时目录 finally/cleanup 清理，不产生仓库截图/诊断脚本。

### 7.1 ND28 内容进程关闭门禁修复

沿用 ND28 §4.1、§验收的关闭契约，不改变 Browser/Office owner 或设置接口。`contentengine.Engine` 唯一拥有自己启动的 Node 进程及其 `Wait`；浏览器 Node owner 通过 Playwright 持久 context 的 `close()` 关闭自己启动的 Chromium，不按进程名杀用户 Chrome。

```text
Go Close（禁止新请求）→ shutdown + stdin EOF
  → BrowserHost 同一个关闭 Promise（shutdown / EOF / 重复关闭共享）
  → BrowserEngine 等待在途 launch → 关闭 tabs / popup / context
  → context.close 完成（Playwright 等待自有 Chromium 退出）
  → shutdown response → Node stdout EOF → Go cmd.Wait → Close 返回 → profile 可删除
```

- shutdown response 与 stdout EOF 都不是 Node 物理退出屏障；Go `Close` 必须等待读取协程唯一执行的 `cmd.Wait`，包括已失效但尚未回收的旧代际。重复/并发 Close 等待同一物理完成边界。
- 正常 stdout EOF 不得立即 kill Node，避免中断其 Chromium 清理；仅协议读取错误沿用终止自己启动的 helper 的失败路径，不新增 sleep、重试、临时目录清理兜底或全局 taskkill。
- Node shutdown/EOF/重复关闭共享同一 Promise；关闭遇到在途 Chromium launch 必须等它关闭，不能提前回应或静默吞掉 context.close 失败。
- 正式测试用可控 helper 与其自有 child 的 IPC 栅栏验证 response/EOF 后 Close 仍未完成，只有 child 清理、parent 真正退出、Wait 完成后才返回；覆盖并发 Close、无启动 Close 和旧代际回收。Node fake-context 测试验证重复关闭、启动中关闭与失败传播。真实 `TestBrowserBridgeEndToEnd`、`TestBrowserEngineRealChromium` 连续三轮不跳过且 `t.TempDir` 清理无文件锁。
- 2026-12-04 实证：修前 Go shutdown/detach 栅栏用例与 Node 四个关闭回归稳定失败；修后 contentengine 回归三轮、两项 Go 真实 Chromium 测试各三轮全部通过且没有 skip/cleanup 文件锁，Node main/engine 17 项（含四组真实 Chromium）全部通过，contentengine vet 与受控架构检查通过（0 violations）。第一次 cmd 三轮因并行 UI 生产字段尚未齐全而编译失败，字段补齐后重跑三轮通过；未在此子任务执行全量 native 门禁或根 typecheck/lint，由主任务统一执行。

## 8. 实施与验证记录

2026-12-04 完成单窗口竖切，未提交。经典 `packages/**`、CLI 与生产配置零修改；根 `package.json` 仅追加正式 native Host TypeScript 检查。

已执行：

- `pnpm native:test` 全包通过，含 ND31 contracts/app/transport/headless UI、真实内容 Chromium、Office/PDF 和正式关闭物理屏障测试。初次两项 UI 回归与 Chromium profile 文件锁已修，重跑全绿。
- `pnpm native:build`、`pnpm native:vet` 通过。
- Node native settings/runtime 正式测试 11 项通过（隔离、串行补丁、schema/reset、冷启动、部分成功、shutdown、非空目标/数据库拒绝、迁移失败不提交）。browser main/engine 17 项通过，Office Chromium fake-launch 参数与生命周期测试通过。
- 真实 `TestNativeHostSettingsIntegration`、`TestWorkbenchRealHost` 通过：临时原版 sentinel 不变、并发补丁重启恢复、非法字段/迁移失败拒绝，设置内容未出现在 Host 日志。
- `pnpm native:host:bundle`、`pnpm native:host:check` 通过，正式 native Host TS 文件与测试纳入根 `pnpm typecheck`。
- `pnpm typecheck` 通过；`pnpm lint` 通过（0 errors / 69 已有 warnings）；架构检查 0 violations；`pnpm native:fmt-check` 通过；最终状态检查无本轮诊断脚本、截图、日志或临时配置残留。
- 独立 code-diagnostician 复核确认并修复冷启动完整 IO 偏好缺失及 shutdown drain 阻断 Agent 清理；设置 drain 与服务资源清理独立启动，正式测试覆盖 pending sync 时 cleanup 仍执行。

保留边界：

- 完整多窗口广播/真实多窗口、远端/手机、macOS/Linux 交互矩阵未验证。Power macOS/Linux 适配器仅交叉编译；Linux 明确 unsupported。
- Windows 本机未开启额外原生窗口人工验证；headless 交互 E2E 已实际执行。Go race 因无 cgo/GCC 无法执行，不计通过。
- 代码主题为现有原生语义色板近似，不具备经典 Web 高亮器完整主题集合；非 Enter 光标换行仍沿 ND12 端口边界。
- 底部 PTY shell 选择无公开注入端口；本项设置仅影响 user-execution。数据目录含数据库需一致性快照入口，当前安全拒绝而不是部分复制；自动归档执行/更新安装/供应商管理按后续任务交付。
- 不自动导入原版设置/CLI 配置/凭据，不迁移用户生产数据。
