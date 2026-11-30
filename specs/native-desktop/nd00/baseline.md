# ND00 Baseline and change intake

## Frozen reference

本账本核对日期为 **2026-11-27**。原版产品基线与原生工作分支起点分开记录；它们不是两套可并发写生产数据的应用。

| 项目         | 冻结值                                     | 本轮核对                                              |
| ------------ | ------------------------------------------ | ----------------------------------------------------- |
| 原版版本     | ZCode 4.1.3                                | 根 `package.json`                                     |
| 原版提交     | `f78689fd243dc02be37e38d6b34afa2137bdb4ac` | `main`、`origin/main` 与原版 worktree HEAD 一致       |
| 原版工作树   | `F:/Han/demo/test01/ZCode-classic`，`main` | 开工时 tracked/untracked 状态为空                     |
| 原生分支起点 | `38014a7a737005f14773879741a3bec84c8ded2f` | `native/mygo`、`origin/native/mygo` 与当前 HEAD 一致  |
| 原生工作树   | `F:/Han/demo/test01/ZCode`                 | 开工时仅 `specs/native-desktop/nd00/README.md` 未跟踪 |
| Node         | 24.14.0                                    | 与 `mise.toml` 一致                                   |
| pnpm         | 10.33.2                                    | 与 `mise.toml`、根 `packageManager` 一致              |
| 本机 Go      | 1.26.4 windows/amd64                       | 不升级；不满足候选 MyGo v0.10.0 的 Go 1.27.3 要求     |

开工实际运行 `node scripts/check-workspace-freshness.mjs`：基线新鲜，与远端原生分支同步，相对 `origin/main` ahead 1 / behind 0。此命令不等于允许自动合并或移动分支。

`git diff --name-status <原版提交> <原生起点>` 只有五个准备文档：`apps/zcode-native/README.md`、`specs/native-desktop/README.md`、`interaction-parity.md`、`performance-baseline.md`、`reconstruction-tasks.md`。产品源码一致。本轮结束时重新核实原版工作树、引用及产品文件差异，实际结果见 [validation.md](validation.md)。

## Evidence ownership

- 原版事实以当前检出的源码、真实注册表、实际 handler/callback 和测试断言为准。规格、feature graph、名称与目录只用于发现，不能覆盖源码。
- [coverage.json](coverage.json) 是注册项到账本、任务及场景的只读索引，不是协议 schema、运行时 catalog 或另一套状态。
- 每个领域账本保留显隐、兼容、不可用和未验证分支。注册集合变化不自动写快照；任何新增、删除或含义变化先审阅再接收。
- 现存 fixture 可标 `source-reviewed`；本轮真实运行的命令、退出码和断言范围另记。未执行的原版 UI 与全部原生交互仍为 `planned` 或 `blocked`，不能由索引通过推导 `passed`。
- ND00 的合同交付不放行 ND01–ND49，也不解决 B01–B07，不宣称性能收益。

## Mainline change intake

### BASE-INTAKE Explicit baseline acceptance

- **Task:** ND00；最终原生回归由 ND48 负责。
- **Entry/action:** 用户明确要求接收一个新的主线提交；先只读比较旧冻结提交与候选提交，不自动 fetch、merge、rebase、reset 或更新 worktree。
- **Parameters:** 旧基线完整 SHA、候选完整 SHA、当前分支、原版 worktree、当前未提交文件集与比较范围。
- **Owner/port:** Git 保存源码版本；ND00 文档维护者拥有账本及索引。产品状态仍归既有服务/CLI；接收基线不会迁移数据库或创建第二写入路径。
- **Result/guards:** 先验证候选 Git 对象、版本、工具链、注册集合和真实 handler 行为，再分别记录 added/removed/changed/unchanged。当前本地工作必须保留；有冲突或未知行为即停止接收，不用“默认不支持”消除缺项。
- **Persistence/cleanup:** 更新冻结元数据、变更记录和相应条目/场景；原生实现的已有证据只在仍满足新合同的范围内保留。一次性比较产物放系统临时目录并清理，不修改原版生产数据。
- **Scenario:** SC-BASE-01。

```text
旧冻结提交 + 候选提交 + 本地工作清单
  → 只读源码/注册/handler/fixture 差异
  → 明确新增、删除、行为变化与原生证据失效范围
  → 审阅后的账本与快照更新
  → 覆盖校验、负向测试和相关回归
  → 显式接受新基线（不是自动合并）
```

### SC-BASE-01 Baseline drift is fail closed

- **Setup:** 使用合成索引及 Git 元数据，保留当前原版/原生 worktree；分别模拟来源注册新增、删除、状态变化、冻结 SHA 或工作分支起点不匹配。
- **Action:** 运行只读覆盖校验；对新候选提交先生成审阅用差异，不自动刷新。
- **Assertions:** 每项变化明确失败并列出原因；错误路径、缺项、多余项、重复映射、不存在任务/场景均不能通过；不会写源文件、索引、Git 引用或用户数据。正常索引只证明合同完整性，不改变产品/原生场景状态。
- **Required evidence:** 覆盖校验正式测试的实际结果、变更分类记录、原版 worktree/引用复核及受影响领域的 handler/fixture 审阅。
- **Status:** planned；本轮执行结果只记入 [validation.md](validation.md)。

## Initial change record

| 类别      | 项目                                        | 当前源码结论                                  | 接收规则              |
| --------- | ------------------------------------------- | --------------------------------------------- | --------------------- |
| unchanged | 原版产品源码、版本、协议与发行              | 原版提交与原生起点产品文件一致                | ND00 不修改           |
| added     | 五份原生准备文档                            | 仅规划、任务与验收合同                        | 不表示实现            |
| added     | ND00 六域账本、注册索引、只读校验与正式测试 | 本轮合同交付                                  | 由覆盖与验证记录放行  |
| changed   | 早期规格的入口描述                          | 以六域审计的实际 callback、显隐与可用状态纠正 | 不恢复隐藏/已移除功能 |
| unchanged | 全部原生和性能证据                          | 尚无 MyGo 实现与同场景实测                    | 保持 planned/blocked  |

后续每次接受新基线均新增一条带旧/新 SHA、日期、added/removed/changed 明细和证据失效范围的记录，不覆盖这份初始记录。
