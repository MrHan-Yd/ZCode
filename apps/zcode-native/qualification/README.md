# zcode-native qualification

ND01 的 MyGo 资格验证模块。**不是产品代码**，只用于固定版本、无窗口交互断言和终端/窗口冒烟。ND02 已建立正式 `apps/zcode-native` Go module、构建命令和 Go 架构登记；本模块暂与正式模块并存（架构扫描以 `exclude` 排除），能力迁入正式测试后退役。

## 内容

- `ui_test.go`：组合输入、快捷键 guard、Unicode、10,000 行虚拟列表、流式更新、可访问性树、live region、缩放几何、文件拖放、可变行高树列表。
- `terminal_test.go`：固定 Ghostty 库加载、ConPTY 启动/输出/Unicode/1 MB 输出、OSC 52 剪贴板写入、Ctrl+C 输入送达与中断回归。
- `content_fixtures_test.go`：B01–B03 样本结构校验；静态 HTML/Mermaid/公式样本在 `testdata/fidelity/`，DOCX/XLSX/PPTX/PDF 在测试临时目录生成。只验证结构有效，不验证渲染保真。
- `cmd/smoke/main.go`：最小原生窗口，用于 D3D11、无 WebView、启动和空壳内存冒烟。
- `cmd/manual/main.go`：ND01 人工验证窗口（IME、可访问性、DPI、剪贴板、拖放、终端），配合 [人工矩阵](../../../specs/native-desktop/nd01/manual-matrix.md)。
- `cmd/bench/main.go`：最小性能基线应用（idle / 10,000 行列表 / 10 MB 终端），由 `scripts/nd01-perf` 采样进程树。

当前共 17 个 Go 测试。缩放、拖放、OSC 52 只覆盖 headless 框架路径，样本只覆盖结构有效；不代表真实显示器、系统拖放、系统剪贴板或内容保真已通过。

## 运行

工具链固定在 `apps/zcode-native/qualification/.toolchain/go1.27.3`，通过同目录的 `go-nd01.sh` 使用；该目录已被 `.gitignore` 排除。

```bash
cd apps/zcode-native/qualification

# UI / 列表 / 可访问性测试（无需终端库）
./.toolchain/go-nd01.sh test ./...

# 全部测试，含终端
MYGO_GHOSTTY_VT="$PWD/.toolchain/natives/ghostty-vt.dll" \
  ./.toolchain/go-nd01.sh test -v ./...

# 构建原生冒烟窗口
./.toolchain/go-nd01.sh build -o ./.toolchain/bin/smoke.exe ./cmd/smoke

# 构建人工验证窗口
./.toolchain/go-nd01.sh build -o ./.toolchain/bin/manual.exe ./cmd/manual

# 记录显示器/缩放信息到系统临时目录
powershell -NoProfile -ExecutionPolicy Bypass -File ../../../scripts/nd01/manual-evidence.ps1
```

Ctrl+C 回归测试先在测试进程里调用 `SetConsoleCtrlHandler(NULL, FALSE)`：Git Bash 或受限进程树会把“忽略 Ctrl+C”属性传给 ConPTY 子进程，导致 `0x03` 只成为普通输入。GUI 应用从正常父进程启动，但同样应在启动时清除该属性，避免继承。

## 边界

- 不复制原版用户数据库、凭据或真实历史。
- 不在 `main` 或 `ZCode-classic` 中运行或修改。
- 不把这里的通过当作原生功能、真实 IME、性能或 B01–B03 通过。
