# ND00 Validation record

## Delivery and evidence boundary

核对日期：**2026-11-27**。ND00 交付的是基线、六域功能/交互账本、注册索引和只读验证工具，不是 MyGo 功能迁移。原版基线为 ZCode 4.1.3 / `f78689fd243dc02be37e38d6b34afa2137bdb4ac`，原生分支起点为 `38014a7a737005f14773879741a3bec84c8ded2f`。

- 不创建 Go module、不升级全局 Go、不迁移生产数据、不改变产品协议、工具链或启动/发行流程。
- 每条 callback、handler、owner、持久化与 cleanup 来自源码审阅。全账本 **169 个正式场景**具有验收设计和状态，仍为 planned/source-reviewed；下方局部逻辑/静态测试的通过不能把整组 UI/平台/原生场景变为 passed。
- 没有启动 Electron/MyGo 窗口或 Chromium 浏览器，没有真实登录、购买、部署、网络外发、用户数据读取或性能采样。freshness 按仓库命令检查 Git 基线；没有自动合并、提交、推送或发版。
- ND01–ND49 的实现与 B01–B07 的放行不由 ND00 代替。浏览器 B01、复杂文档 B02、Mermaid/公式 B03、独立 Go 工具链 B04 等仍未解决。

## Coverage verification

**实际运行 `node scripts/native-baseline/check.mjs`：OK，退出码 0。**

- 24 组真实源码注册表，302 条逐 key 映射，无缺项、多余项或重复。
- 每条映射具有现存源码/symbol、明确列 key 的 entry、实际 ND 主归属及正式场景锚点；302 条映射引用 204 个不同 entry、77 个不同注册项场景。其余动态入口/内容与辅助场景继续由六域合同及独立审阅覆盖。
- 校验另扫描全部 169 个正式场景：非空 setup/action/assertions/required evidence/status、合法验证状态、ASCII 标题及实际本地链接；代码围栏、无关子节和示例不能补齐证据。
- 注册来源包含设置 22 IDs/20 BASE/4 hidden/3 groups/3 themes、24 shortcuts 及对应 ID union、17 quickpick/6 sections/3 main views、19 sidepane/9 source/26 格式键、37 V4 commands/15 CAS/5 row guards、49 browser methods、8 Bots/4 reply modes/4 channel entries。重复维度属于注册合同交叉核对，不是 302 个独立产品功能。
- 快照原版状态：implemented 266、conditional 14、hidden 17、unavailable 5；原生状态：planned 244、blocked:B01 51、blocked:B02 7。状态数仅针对索引键，不是整体原生资格计数。
- 校验读取完整 Git 工作树差异，验证 classic→nativeStart→HEAD 的祖先关系及精确 main worktree；只允许本轮原生规格/验证基础设施，不自动刷新快照或 Git 引用。

## Re-verification on 2026-11-30

续作在 `native/mygo` 重新执行，实际退出码如下：

| 验证                                                  | 真实结果                                               | 说明                                                                                                       |
| ----------------------------------------------------- | ------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------- |
| `node scripts/check-workspace-freshness.mjs`          | passed，退出 0                                         | 仅核对 Git 基线，不替代覆盖校验                                                                            |
| `node --test scripts/native-baseline/test/*.test.mjs` | passed，53/53，退出 0                                  | 与交付时同一套正式测试                                                                                     |
| `pnpm exec oxlint scripts/native-baseline`            | passed，0 warnings / 0 errors，退出 0                  | 校验模块本身                                                                                               |
| `pnpm architecture:check --changed`                   | passed，violations/baseline/new 均 0，退出 0           | managed 模块与层级边界                                                                                     |
| `pnpm typecheck`                                      | passed，退出 0                                         | 根 TypeScript references 与登记测试工程                                                                    |
| `pnpm lint`                                           | passed，退出 0；69 warnings / 0 errors                 | warning 全部位于既有产品文件                                                                               |
| `node scripts/native-baseline/check.mjs`              | 先 FAILED（退出 1），恢复 worktree 后 **OK（退出 0）** | 失败仅因 `baseline: classic main worktree is missing`；恢复后 24 组注册、302 条映射、77 个引用场景全部匹配 |

本次复跑 `node scripts/check-workspace-freshness.mjs` 时 GitHub 不可达（`git fetch` 报 `SSL_ERROR_SYSCALL`），属当前网络环境限制；此前在同一工作树的运行结果为 passed，本地 tracked/untracked 为空。

失败原因与边界：复核开始时 `F:/Han/demo/test01/ZCode-classic` 已检出到 `feat/worktree-change-request-mvp`（HEAD `7962b41d`，工作区干净），仓库内没有 `refs/heads/main` 的 worktree；`main` 与 `origin/main` 仍指向冻结提交 `f78689fd`。这是交付后对原版副本的主动切换，不是产品源码、版本或协议漂移，也不表示基线需要重新接受。

处理：经用户确认后，将该 worktree 切回干净的 `main`（HEAD `f78689fd`，无 tracked/untracked 改动），未重置分支、未改动原版源码；重跑覆盖校验 **OK，退出 0**，24 组注册、302 条映射、77 个被引用场景全部匹配，169 个正式场景字段、标题、状态与本地链接无新增错误。校验器“必须存在干净 main worktree”的 fail-closed 规则保持不变。本次续作没有新增账本/校验缺陷，也没有把任何正式场景从 `planned`/`source-reviewed` 提升为 `passed`。

## Actually executed gates

全部在原生 worktree 根运行并取得实际退出码，不依赖上一会话缺失退出码的日志。

| 验证                                                                                                                                                                                                                                  | 真实结果                                     | 断言范围                                                                                                                                  |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| `node scripts/check-workspace-freshness.mjs`                                                                                                                                                                                          | passed，退出 0                               | native/mygo 基线新鲜，与 origin/native/mygo 同步；相对 origin/main ahead 1 / behind 0                                                     |
| `pnpm typecheck`（收口后复跑）                                                                                                                                                                                                        | passed，退出 0                               | 根当前 TypeScript references 与登记测试工程；不包含尚不存在的 Go 应用，也不覆盖所有直接 tsx 运行的既有测试                                |
| `pnpm lint`（收口后复跑）                                                                                                                                                                                                             | passed，退出 0；69 warnings / 0 errors       | 根源码及新验证模块；全部 warning 在既有产品文件，本轮不修无关代码                                                                         |
| `pnpm architecture:check --changed`                                                                                                                                                                                                   | passed，退出 0；violations/baseline/new 均 0 | 新 managed 验证模块与层级/依赖边界；没有更新 architecture baseline                                                                        |
| `pnpm architecture:context native-baseline-verification`                                                                                                                                                                              | 已读取                                       | owner、contract、requires、层级；context 不是通过证据                                                                                     |
| 定向 `pnpm exec tsc --noEmit --strict --skipLibCheck --target ES2022 --module NodeNext --moduleResolution NodeNext scripts/native-baseline/contract.ts scripts/native-baseline/module.ts scripts/native-baseline/contract.example.ts` | passed，退出 0                               | 新 TypeScript 合同、manifest、example；JS 实现由正式测试/Lint 验证，不宣称根 references 已纳入 scripts                                    |
| `node --test scripts/native-baseline/test/*.test.mjs`                                                                                                                                                                                 | passed，53/53，退出 0                        | 真实 AST、完整固定 registry IDs、索引结构/元数据、缺多余/重复、task/SC 关联、Markdown 字段/围栏/链接、真实临时 Git fixture 及 fail-closed |
| 定向 `pnpm exec oxfmt --check architecture-policy.yaml scripts/native-baseline specs/native-desktop/nd00 specs/native-desktop/README.md specs/native-desktop/reconstruction-tasks.md apps/zcode-native/README.md`                     | passed，40 文件，退出 0                      | 本轮全部交付文件；不对全仓格式检查作通过声明                                                                                              |

## Focused original-product regressions

采用现有 desktop runner 的真实启动方式：`node --import tsx --experimental-test-module-mocks --test --test-concurrency=1 <实际文件>`，按目标工程设置 `TSX_TSCONFIG_PATH`。使用合成数据、fake service/fetch、临时 SQLite/Git 文件，临时目录按用例 finally 清理；不启动应用或浏览器。

| 分组                                               | 真实结果                      | 实际范围                                                                                                                                                                        |
| -------------------------------------------------- | ----------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| UI，12 个文件                                      | 98/98 passed，退出 0          | 设置注册/pending/未知回落、API 稀疏保存、GitHub reducer/取消、遗留账号清理、quickpick 登录项退役、archive identity、触发符、状态自动展开/旧 ACK fence、Git 文件 guard、冷开槽位 |
| services，6 个文件                                 | 20/20 passed，退出 0          | config sync scope、credential compare-delete、自动归档/物理删除、两种 delivery 的导入历史恢复、设置写入 quiescence                                                              |
| bootstrap，2 个文件                                | 19/19 passed，退出 0          | row-target/file-rewind 补种/revision-neutral/幂等、delta 字节上界及 200 轮合成差分                                                                                              |
| core，4 个文件                                     | 45/45 passed，退出 0          | 编排 owner identity、generation、journal、修订/重试、guide/queue/interrupt admission、依赖/并发/写范围 guard                                                                    |
| desktop clear-data mock                            | 9/9 passed，退出 0            | confirmation/admission/物理 IO 屏障/窗口保留/失败/重启的 fake 生命周期，没有真实清数据                                                                                          |
| 非 native About suite                              | 20 passed / 1 skipped，退出 0 | 6 个 React 静态文案/版本转义断言与 14 个 Main mock/bridge/合成 ROI/无效 HWND worker 断言；非 Windows 分支在 Windows skip                                                        |
| desktop runner 自检                                | 6/6 passed，退出 0            | suite 并集、native 显式 gate、list 不启动 fixture                                                                                                                               |
| `node scripts/test-desktop-regressions.mjs --list` | passed，退出 0                | 仅列清单，不是用例执行                                                                                                                                                          |

合计原版相关回归 **217 passed / 1 skipped / 0 failed**；加本轮校验正式测试为 **270 passed / 1 skipped**。这些是各断言的总数，不是 169 个正式产品/原生场景全部通过。

### Reproduction file sets

```text
UI (TSX_TSCONFIG_PATH=packages/ui/tsconfig.test.json):
packages/ui/test/promptLibrarySettings.test.ts
packages/ui/src/lib/modelRequestLogs.test.ts
packages/ui/test/modelProviderApiFormat.test.ts
packages/ui/test/githubAuthFlowModel.test.ts
packages/ui/test/legacyAccountRetirement.test.ts
packages/ui/test/loginEntryRetirement.test.ts
packages/ui/test/archiveProjectSources.test.ts
packages/ui/test/promptInputTriggers.test.ts
packages/ui/test/statusPanelSendAutoOpen.test.ts
packages/ui/test/statusPanelOverlayStore.test.ts
packages/ui/test/gitPaneFileActions.test.ts
packages/ui/test/sessionOpenLoadingState.test.ts

Services (TSX_TSCONFIG_PATH=packages/services/tsconfig.test.json):
packages/services/test/configSyncScope.test.ts
packages/services/test/credentialDeleteIf.test.ts
packages/services/test/taskAutoArchive.test.ts
packages/services/test/taskPurge.test.ts
packages/services/test/importedClaudeRecovery.test.ts
packages/services/test/upstreamSettingsQuiescence.test.ts

Bootstrap (TSX_TSCONFIG_PATH=apps/zcode-cli/packages/bootstrap/tsconfig.json):
apps/zcode-cli/packages/bootstrap/test/fileChangeSummarySeed.test.ts
apps/zcode-cli/packages/bootstrap/test/conversationDeltaByteAccounting.test.ts

Core (TSX_TSCONFIG_PATH=apps/zcode-cli/packages/core/tsconfig.orchestration-test.json):
apps/zcode-cli/packages/core/test/orchestrationRunStore.test.ts
apps/zcode-cli/packages/core/test/orchestrationRevisionStore.test.ts
apps/zcode-cli/packages/core/test/orchestrationInputPolicy.test.ts
apps/zcode-cli/packages/core/test/orchestrationAdmission.test.ts

Desktop (TSX_TSCONFIG_PATH=packages/desktop/tsconfig.upstream-test.json):
packages/desktop/test/upstreamClearData.test.ts

Official runner:
node scripts/test-desktop-regressions.mjs --suite about
node --test scripts/test-desktop-regressions.test.mjs
```

About 的 Windows worker 只加载本地 FFI 并拒绝无效 HWND，没有有效窗口采样；不是 About 真实 Electron/native E2E，也不证明性能。

## Independent review and corrections

两次只读复核分别检查账本语义及验证工具。已当场修正：settings alias 成员/显隐计数、shortcut 场景重编号、Bot channels 与手机 UI 分界、backend-specific browser 可用性、隐藏 Treemapping/whiteboard 的真实行为、各账本过期“未运行”表述，以及校验器自身的漏检。

校验修复先写负向测试：最初场景/关联/元数据测试实际失败 8 项，围栏链接/重复任务失败 2 项，源 AST 失败 4 项。最终复核还发现 group Keys 归属、跨文件/大小写场景编号、native 目录过宽 allowlist、重复 interface discriminant 和 Git fixture setup 失败清理；五项均补先红后绿测试并经独立复核确认闭环。最终统一 53 项通过，无剩余阻断。Git adapter 使用真实临时 repo/worktree 检查祖先、root toolchain/scripts 漂移、untracked 及 main worktree 缺失/脏；不会在真实项目提交或删除用户内容。

源码中既有设计缺口（如批量关闭 ordinary tab 的 owner 过滤差异、browser toggle 与 × 路径不同、queue 不存在目标的 ACK 不对称）只记录，不在 ND00 修改产品。没有把问题记为原生默认降级或默认为不支持。

## Not executed and not released

未运行全 desktop-regressions（含 Chromium fixture）、显式 desktop-native About、真实 IME/拖放/ConPTY/UnixPTY、远端/Bot/OAuth/购买/反馈网络流程、安装/更新、格式引擎、原生辅助技术与性能验收。相关场景继续 planned/blocked。完整发行、verify:pre-push、knip 与无关回归未运行；没有提交/推送授权。

## Workspace integrity and cleanup

原版 main/origin/main/原版 worktree HEAD 保持冻结 SHA；原版 tracked/untracked 状态为空。`packages/**`、CLI、根 package/lock/toolchain 与现有启动/发行文件没有本轮差异。architecture policy 只新增 `native-baseline-verification` 登记，未改变原有模块、规则或 baseline。

收尾已将验证前的 ignored 文件清单与最终状态比较：**新增 ignored 产物 0**，既有依赖/构建与用户改动保留。本轮自己的系统临时清单目录已核对内容后删除；Git 及文件测试的临时目录均由 finally 清理。`git status --porcelain -uall` 与 `git status --ignored --porcelain` 的最终检查只保留本轮正式文档/快照/校验源文件及原有 ignored 目录，没有未跟踪脚本、截图、日志、临时配置或构建包。
