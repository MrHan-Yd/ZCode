# ND01：MyGo 与原生能力资格验证

**状态：进行中——自动化/技术资格已完成，人工矩阵部分执行（2026-11-30，Windows x64）。** 项目内独立 Go 1.27.3 工具链、D3D11 原生窗口、headless 输入/列表/可访问性、Ghostty/ConPTY、Ctrl+C 中断、B01–B03 样本与 Chromium 引擎探针、三场景最小性能基线均已完成首轮实测。人工工具已验证 DPI 读数、应用内剪贴板、单文件拖放、中文输入、终端 `中文😀` 输出、`ping` 后 Ctrl+C 和 live region；组合中 Enter/Esc、Narrator/NVDA、系统级剪贴板粘贴、多文件/目录拖放、终端选区/OSC 52/resize 仍未执行，150%/200% DPI 由用户暂缓；B01–B03 的产品级实物保真与内嵌 CEF 仍未放行。

## 目标与边界

ND01 只回答“MyGo v0.10.0 能否在 Windows 上忠实承载 ZCode 的交互和内容，不能的部分是什么”。本轮不创建正式应用模块、不写产品 UI、不改根工具链、不动原版 `main`。正式 Go module、构建和架构纳管属于 ND02。

- 工作目录：`F:/Han/demo/test01/ZCode`，分支 `native/mygo`。
- 原版参照：`F:/Han/demo/test01/ZCode-classic`，分支 `main`，只读，不在其中做 ND01。
- 试验代码：`apps/zcode-native/qualification/`，项目内、随 `native/mygo` 提交；工具链与缓存放 `apps/zcode-native/qualification/.toolchain/`，已加入 `.gitignore`。

## 已确认决策

1. **B01 边界**：允许内嵌 Chromium/CEF，但只用于功能面（网页、文档、图形预览）；工作台仍是无 WebView 的原生 UI。
2. **B02/B03 路线**：免费开源优先；免费方案无法完整还原时，允许借浏览器内核实现。文档与 Mermaid/公式复用同一个内嵌 Chromium 后端，而不是每个 surface 单独造引擎。
3. **试验位置**：ND01 用项目内 qualification 模块和文档；正式 `apps/zcode-native` Go module、构建和架构登记留到 ND02。

许可核对：MyGo/Ghostty、mermaid/katex/shiki、react-xlsx 为 MIT；pdfjs/docx-preview/pptx-renderer 为 Apache-2.0；Chromium/CEF、PDFium 为 BSD-3；LibreOffice 为 MPL-2.0；MuPDF 为 AGPL-3.0，排除。详见 [内容引擎决策](content-engine-decisions.md)。

## 结果摘要

| 工作包       | 结果                                                                        | 入口                                        |
| ------------ | --------------------------------------------------------------------------- | ------------------------------------------- |
| W0 工具链    | Go 1.27.3 项目内并存；MyGo v0.10.0 与依赖离线可构建                         | [工具链](toolchain.md)                      |
| W1 窗口      | 原生窗口、D3D11、无 WebView/Chromium；3 次首窗 786–1069 ms                  | [验证矩阵](qualification-matrix.md)         |
| W2 输入      | 组合期间 Enter 不提交；Ctrl 组合键需 `Composing()` 显式拦截                 | [验证矩阵](qualification-matrix.md)         |
| W3 列表/流式 | 10,000 行首帧只建 24 行；1,001 行流式每帧 22 行                             | [验证矩阵](qualification-matrix.md)         |
| W4 终端      | 加载固定 Ghostty 库；ConPTY 输出、Unicode、1 MB 通过；Ctrl+C 可中断程序（需清除继承的 ignore 属性） | [验证矩阵](qualification-matrix.md)         |
| W5 可访问性  | 标题/输入框/按钮角色与名称、live region 公告可读                            | [验证矩阵](qualification-matrix.md)         |
| W6 内容引擎  | B01–B03 采用共享 Chromium + 免费开源渲染器；样本与验收合同已建立，实物保真未验证 | [内容引擎决策](content-engine-decisions.md)、[内容保真合同](content-fidelity.md) |
| W7 所有权    | MyGo 主线程/goroutine 模型与 ZCode 映射                                     | [Ownership](ownership.md)                   |

## 本轮明确未完成

- **真实系统输入法**：headless `Tester.Compose` 只证明框架接口，未验证 Microsoft Pinyin 的真实候选窗、选词、取消与焦点切换。
- **DPI/多显示器**：本机当前 96 DPI（100%），未测 150%/200%、跨屏拖动和混合缩放；headless 缩放几何（1.0/1.5/2.0）已补测，但不代表真实显示器。
- **屏幕阅读器**：只验证无窗口可访问性树，未用 Narrator/NVDA 实读。
- **剪贴板/文件拖放/终端宽字符选区**：未做真实系统动作；headless 拖放与 OSC 52 写入路径已补测，系统剪贴板和系统级拖放仍未验证。
- **B01–B03 实物**：CEF/Chromium 尚未接入，PDF/Office/Mermaid 的保真、选择、复制、搜索、导出未验证。样本集与验收合同见 [内容保真合同](content-fidelity.md)；样本只通过结构校验，不代表渲染通过。
- **完整性能矩阵与两版对比**：原生空壳/10,000 行列表/10 MB 终端已各测 5 轮（见 [最小性能基线](performance.md)）；原版同场景构建与驱动仍 blocked，完整矩阵留 ND47。

自动化、内容引擎探针和最小性能基线已完成；人工矩阵未执行前 ND01 不能标记完成。按任务书由实测和 ND02 补充，不能由本页的局部通过派生为原生功能通过。

## 证据入口

- [工具链与版本固定](toolchain.md)
- [资格验证矩阵](qualification-matrix.md)
- [人工验证矩阵](manual-matrix.md)
- [B01–B03 内容引擎决策](content-engine-decisions.md)
- [B01–B03 内容保真合同](content-fidelity.md)
- [最小性能基线](performance.md)
- [线程/所有权与首次测量](ownership.md)
- [qualification 模块](../../../apps/zcode-native/qualification/README.md)
