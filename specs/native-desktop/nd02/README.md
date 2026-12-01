# ND02：应用模块、构建和架构纳管

**状态：已完成（2026-12-01）。依赖 ND01**（人工矩阵已按用户实测收口，DPI 150%/200% 与多显示器书面暂缓；B01–B03 产品级实物保真仍 `blocked`，不阻断 ND02 基础设施）。ND02 只建立正式原生模块与门禁，不实现产品 UI、协议或服务（属 ND03/ND04 及之后）。

## 目标

1. 在 `apps/zcode-native/` 建立独立 Go module、应用入口、正式测试和资源。
2. 新增构建/测试/静态检查命令，不覆盖 `pnpm dev:desktop`、原版入口或根 TypeScript 工具链。
3. 明确模块的依赖方向与公开端口；合同包只放合同/纯类型，不依赖实现。
4. 把 Go module 纳入 `architecture-policy.yaml` 与 `pnpm architecture:check`，补 Go 侧 `go vet` / `go build` 与导入边界检查。
5. 明确编译产物、fixture、临时数据位置并在收尾清理。

## 非目标

- 不实现产品窗口、工作台、聊天、文件/Git/终端等 UI（ND03/ND07+）。
- 不接 Node services/Host/Agent 兼容桥（ND04）。
- 不改原版 `main`、`ZCode-classic` 或根 `mise.toml`/全局 Go。
- 不把 `qualification/` 当作产品模块；其能力在正式测试覆盖后退役。

## 模块布局（建议）

```text
apps/zcode-native/
  go.mod                         # module zcode-native；go 1.27.3；require github.com/egoist/mygo v0.10.0
  go.sum
  .gitignore                     # .toolchain/、bin/、*.exe
  README.md
  cmd/zcode-native/main.go       # 入口：最小 MyGo 窗口，只验证构建/启动/退出
  internal/contracts/            # 纯合同与类型，仅依赖标准库
  internal/app/                  # 应用编排，依赖 contracts 与端口接口
  internal/platform/             # 平台适配：窗口/剪贴板/拖放/终端端口的实现
  internal/ui/                   # 原生视图，依赖 app/contracts
  testdata/                      # 正式 fixture
  .toolchain/                    # 固定 Go 1.27.3 + ghostty-vt.dll（忽略，不入库）
```

依赖方向（`architecture-policy.yaml` 的 `layerOrder`，索引越低越底层）：

| 层 | 目录 | 允许依赖 |
| --- | --- | --- |
| contracts | `internal/contracts` | 仅标准库 |
| app | `internal/app` | contracts |
| ui | `internal/ui` | app、contracts |
| platform | `internal/platform` | app、contracts |
| cmd | `cmd/zcode-native` | 全部（唯一组装根） |

`layerOrder: [contracts, app, ui, platform, cmd]`：低层不能依赖更高层；`cmd` 是唯一允许把 platform 适配器接到 app 端口的位置。

## 架构策略扩展

现有工具（`scripts/architecture/policy.mjs`、`index.mjs`）只扫描 `.ts/.tsx/.js` 等扩展，且 managed 模块强制要求 `module.ts` + `contract.ts`。ND02 需要：

1. **Go 文件纳入扫描**：`SOURCE_EXTENSIONS` 增加 `.go`；模块声明保留 `roots`。
2. **Go 模块契约差异**：新增模块类型（如 `kind: go`），Go module 的必需产物是 `go.mod` 与合同包（`internal/contracts/*.go`），不要求 `module.ts`/`contract.ts`。
3. **Go 导入解析**：解析 `import (...)`/单行 import，区分标准库、`zcode-native/...` 模块内包与第三方；映射到目录层后套用现有 `layerOrder` 与 `forbidDeepImports` 规则。
4. **排除嵌套模块**：`qualification/` 自带独立 `go.mod`，不得并入正式模块扫描；在 policy 增加 `exclude` 或只登记正式模块 roots。
5. **门禁接线**：`architecture:check` 之外新增 `pnpm native:vet`、`pnpm native:build`、`pnpm native:test`，用项目内 `scripts/native/go-native.sh`（包装固定工具链，行为同 ND01 `go-nd01.sh`）。`verify:pre-push` 是否纳入 Go 门禁在实现时按耗时决定，先保证可单独运行。

## 工具链

- 固定 Go 1.27.3，项目内 `.toolchain/`，不修改全局 `go`/`GOROOT`。
- 从 ND01 `qualification/.toolchain` 复用或按 `specs/native-desktop/nd01/toolchain.md` 记录重新下载；版本与 SHA-256 写入文档，产物忽略。
- 终端依赖 `ghostty-vt.dll`；构建/测试通过 `MYGO_GHOSTTY_VT` 指向固定库。

## 构建与校验入口（新增，不改原命令）

| 命令 | 作用 | 说明 |
| --- | --- | --- |
| `pnpm native:build` | `go build ./cmd/zcode-native` | 只构建原生入口 |
| `pnpm native:test` | `go test ./...` | 正式 Go 测试 |
| `pnpm native:vet` | `go vet ./...` | 静态检查 |
| `pnpm native:fmt-check` | `gofmt -l` 判定 | 格式门禁 |
| `pnpm architecture:check --changed` | 既有入口 | 扩展后覆盖 Go 导入边界 |

`pnpm dev:desktop`、`dev:desktop:prod` 等原版命令保持原样。

## 产物、fixture 与临时数据

- 编译产物只落 `apps/zcode-native/bin/` 或 `.toolchain/bin/`，均忽略。
- 正式 fixture 只放 `testdata/`；一次性脚本放系统临时目录并在任务结束前删除。
- `*.tsbuildinfo`、日志、`.exe`、`.dll` 构建物不入库（fixture 例外）。

## 迁移与退役

- `qualification/` 保留为 ND01 证据。正式测试覆盖同等用例后，将 `ui_test.go`、`terminal_test.go`、`content_fixtures_test.go` 的能力迁入 `apps/zcode-native/internal/**` 或 `test/`，再删除 qualification 子模块；不一次性搬空，避免丢失 ND01 证据链。

## 验收

1. 干净机器按文档步骤准备固定工具链后，`pnpm native:build`、`pnpm native:test`、`pnpm native:vet`、`pnpm native:fmt-check` 全部可执行并通过。
2. `pnpm architecture:check --changed` 覆盖 Go 导入，0 违规；故意注入跨层/深层导入能被拒绝。
3. 原版 `pnpm dev:desktop`、`pnpm typecheck`、`pnpm lint` 入口未被改写或覆盖。
4. 没有提交 `.toolchain/`、`.exe`、日志或临时脚本；`git status --porcelain -uall` 干净。
5. 正式入口能启动最小 MyGo 窗口并以 0 退出（不要求产品 UI）。

## 执行结果（2026-12-01）

- **module 路径**：`zcode-native`（本地模块，不发布）。
- **qualification 处理**：与正式模块并存；`architecture-policy.yaml` 用 `exclude: [apps/zcode-native/qualification]` 排除其嵌套 Go module，待正式测试补齐后退役。
- **Go 门禁**：新增 `native:build/test/vet/fmt-check` 与 `test:architecture`；`verify:pre-push` 先不纳入 Go 门禁，单独可用后再评估耗时。
- **架构工具**：`policy.mjs` 增加 `.go` 扫描、`kind`/`exclude`/`modulePath` 与 Go import 解析；`index.mjs` 拆出 `context.mjs`、`native-checks.mjs` 保持单文件行数上限；contracts 只允许标准库。
- **基线合同**：`scripts/native-baseline` 的允许前缀扩到 `apps/zcode-native/`、`scripts/native/`、`scripts/architecture/`，`package.json` 允许变更；对应测试改为允许正式原生模块、仍拒绝无关产品漂移。

验证结果：

| 命令 | 结果 |
| --- | --- |
| `pnpm native:vet` | 通过 |
| `pnpm native:test` | 通过（`internal/app` 1 个测试） |
| `pnpm native:fmt-check` | 通过 |
| `pnpm native:build` | 通过（产出 `bin/zcode-native.exe`，验证后删除） |
| `pnpm test:architecture` | 2/2 通过（含注入跨层与 contracts 违规被拒绝） |
| `pnpm architecture:check --changed` | OK，0 违规 |
| `node scripts/native-baseline/check.mjs` | OK |
| `node --test scripts/native-baseline/test/*.test.mjs` | 53/53 通过 |
| `pnpm typecheck` | 通过 |
| `pnpm lint` | 0 errors / 69 既有 warnings |

未执行：干净机器重新下载工具链的完整复现（本轮复用 ND01 固定工具链）；`qualification` 退役。
