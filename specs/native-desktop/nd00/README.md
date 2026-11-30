# ND00：原版基线与功能交互账本

**状态：已完成合同交付（2026-11-27）。** 24 组真实注册、302 条逐 key 映射、169 个正式场景设计；覆盖校验与 53 项正式测试通过，相关原版回归 217 passed / 1 skipped。完整门禁、复核与证据边界见 [validation.md](validation.md)。原生实现与性能验收未放行。2026-11-30 复核：测试与门禁仍通过；覆盖校验曾因原版 worktree 切到独立分支而按合同 fail-closed，经用户批准将 classic worktree 恢复到 `main`（`f78689fd`）后重跑通过（OK，退出 0），经过见 validation.md。

## 范围与完成口径

ND00 对应[重构任务书](../reconstruction-tasks.md#nd00-基线冻结功能与交互账本)，交付原版当前状态的可追踪合同，不实现 MyGo 窗口或迁移业务。原版基线为 ZCode 4.1.3 / `f78689fd243dc02be37e38d6b34afa2137bdb4ac`；本次核对的原生分支起点为 `38014a7a737005f14773879741a3bec84c8ded2f`。两提交之间只有准备文档，产品源码一致。

本任务允许新增账本文档、注册项快照和只读覆盖校验，不修改原版 `packages/**`、CLI、根工具链、现有启动/发行脚本、Git 引用或生产数据。新增验证入口直接使用实际文件的 `node` 命令，不伪造原生启动或统一 Go 测试命令。

**ND00 的完成表示入口盘点、任务映射和验收合同经过验证，不表示原版所有交互重新验收，更不表示原生功能已通过。** 公共完成定义中的 MyGo、真实系统输入法、DPI、PTY、跨平台视觉、原生恢复和性能证据不适用于本次纯合同交付，继续由 ND01–ND49 的相关任务负责，状态不得借 ND00 放行。

## 交付结构

- [基线与接收主线变更规则](baseline.md)：版本、Git 引用、工具链、源注册项快照和新增/删除/行为变化记录。
- [导航、菜单与快捷键](navigation.md)：用户入口、平台/焦点 gate、实际 callback 和导航状态。
- [设置导航、常规、外观、模型与同步](settings.md)：字段、保存路径、服务所有者和平台副作用。
- [插件、能力、Hooks、记忆、统计与归档](capabilities.md)：能力配置、来源、信任、持久化和清理。
- [协议命令与传输](commands.md)：当前命令全集、参数与 guard、handler、权威结果、恢复/取消。
- [工作台、侧栏与内容](panes.md)：每种 side-pane、source 路由、隐藏/关闭/保活，以及专业内容和运行态视图。
- [自动化、账户、Bots、辅助与远端](auxiliary.md)：条件入口、服务动作、权限、失败和生命周期。
- [注册项映射快照](coverage.json)：只有来源枚举、账本条目和场景映射，不复制协议 schema 或业务状态。
- [验证记录与未验证范围](validation.md)：真实执行结果、证据层级和原生阻断。

各账本内的场景是正式验收设计，包含 setup、action、assertions、required evidence 和当前执行状态；它们不是已存在的 MyGo 测试。固定注册项场景参数化覆盖该组的每个成员，条件分支须列出相应 gate，不能用组名代替遗漏的成员。

## 每条记录必须回答的问题

1. **入口与动作**：当前控件、菜单、快捷键、命令或面板注册；已移除入口不恢复。
2. **参数与作用域**：workspace identity、路径、session/run/row、模型意图和必要的幂等键。
3. **唯一 owner 与提交端口**：草稿/布局/投影与权威业务状态分开，列出实际 callback/handler。
4. **结果与异常**：成功结果、禁用/不可用、校验拒绝、取消、迟到/重复、断连/换代。
5. **持久化与清理**：真实存储来源；隐藏、切 scope、关闭、停止和 quit 分别处理，不凭文件名推断。
6. **任务与正式场景**：每个注册项映射到 ND 任务及场景标识；所有长尾、隐藏和兼容项保留在账本。
7. **证据与状态**：源码和 fixture 以存在的路径/符号为证据，已执行测试另列；一个测试的通过不扩展到未断言的 UI 或原生行为。

组内共享的 owner、持久化、异常、清理和测试层级可以在组合同中说明，条目必须明确引用该组；具有不同语义的动作单独记录。源码证明当前已接线，不等于该动作本轮实测通过。

## 状态与证据维度

状态分开记录，不用一个 `done` 混合产品、源码和验证：

- **原版实现**：`implemented`（当前入口及接线存在）、`conditional`（依 gate 可达）、`hidden`（注册/兼容仍在，但当前入口隐藏）、`unavailable`（当前明确未实现或 fail-closed）。
- **原生实现**：`planned`、`framework-only`（仅官方资料）、`missing-native-evidence`、`blocked:Bxx`；ND00 不新增原生实现。
- **验证**：`source-reviewed`、`planned`、`passed`、`failed`、`blocked`；`passed` 必须绑定本轮真实命令和断言范围，不能由测试路径存在派生。
- **场景裁剪**：`accepted`、`undefined`、`pruned`。裁剪必须给出不变量/guard，浏览器和复杂内容的开放边界只能保持 undefined/blocked，不移出范围。

## 所有者与事件顺序

```text
用户入口 / 键位 / 条件 gate
  └─ UI 草稿、焦点、布局或 pending 意图（客户端所有）
       └─ 服务公开端口 / 带 identity 的协议命令
            └─ Host 路由、owner/lease 与可信来源
                 └─ CLI admission / 服务事务（权威 owner）
                      └─ 事件、持久化与只读投影
                           └─ UI 对账、失败恢复和资源清理
```

本地与远端隔离 key 为 `workspaceIdentity?.trim() || workspacePath`，文件操作/cwd/Git 使用 `workspacePath`；`remoteSessionId` 贯穿请求。Desktop continuous 与手机 replayable 共用业务 owner，不合并恢复语义，不新增 accepted queue。

## 可执行覆盖校验合同

只读校验读取当前源码的有限注册表和 `coverage.json`，核对完整集合、重复项、实际来源/证据路径、账本条目、任务编号和正式场景引用。源注册表变化必须导致失败并报告新增/删除项，不能自动刷新快照、自动合并 main 或把新增项归为不支持。

至少核对设置注册、快捷键注册、全部 side-pane discriminant、内容 source discriminant、V4 command 注册、浏览器公开方法及 Bots provider 可用状态；导航的动态 callback 和平台条件由账本逐项核实，静态集合检查不宣称穷尽运行时路径。注册快照是文档索引，不是另一套 TypeScript/Go DTO。

校验实现归属仓库验证基础设施 `native-baseline-verification`（`scripts/native-baseline/`），而非尚未创建的 Go 应用或产品 UI；在架构策略登记为 managed，依赖仅 Node 内置模块和仓库既有 TypeScript parser。公开 `contract.ts` 定义只读校验请求/结果；纯集合比对在 domain，文件/AST/Git 在 adapters，app 协调并报告。该登记不改变原版源码或启动/发行命令。

校验脚本使用异步文件 IO，不访问网络、用户数据或运行中应用，不启动窗口、不改注册表、数据根、缓存或 Git 引用。正式校验自身需要测试缺项、多余项、重复映射、无效任务/场景/路径，以及基线变化时的 fail-closed 行为。一次性诊断/测试产物放系统临时目录并在 finally 中清理。

快照必须覆盖预先声明的 registry 集合，不能删除整个 registry 以绕过覆盖；每个 key 的 entry section 需要实际列出该 key、主归属 ND 任务和所引用的正式场景。场景必须具有非空 setup/action/assertions/required evidence/status，且状态属于本合同的验证词表；示例代码、无关章节或空标签不算证据。字段、事件、source discriminant、方法/品牌元数据用静态 AST 核对；主线提交/产品版本、可达 gate 或非静态接线发生变化时，额外审阅差异并登记，不能由集合相等推断行为未变。

冻结元数据还必须验证原生起点属于当前分支历史、原版引用/工作树未变，以及产品源码无漂移。原生后续提交可以继续存在，不强制 HEAD 永远等于起点。实际校验入口为 `node scripts/native-baseline/check.mjs`，正式测试为 `node --test scripts/native-baseline/test/*.test.mjs`。新增 TypeScript 合同另做定向类型检查，不声称根 TypeScript 项目已经包含新 Go 模块。

## ND00 放行条件

- 原版 main 引用和 worktree 无本轮修改，产品源码相对冻结基线无变化。
- 注册集合无遗漏、重复或无任务/场景映射；每项均保留实际显隐/不可用状态。
- 账本的 callback/handler、owner、持久化、cleanup 和已有 fixture 已核实；深层原生验证缺口明确记录。
- 接收下一主线基线的差异流程及初始变更记录存在，不自动更新分支。
- 覆盖校验及其正式测试实际通过，相关原版回归实际运行并准确限定证据范围。
- 根 `pnpm typecheck`、`pnpm lint` 和改动架构检查有真实结果；无本轮临时产物、凭据或真实用户数据。
- ND01–ND49、B01–B07 和所有原生/性能场景不因本任务完成而变为 passed。
