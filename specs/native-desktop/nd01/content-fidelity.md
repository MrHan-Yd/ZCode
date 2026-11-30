# B01–B03 内容保真资格合同

**状态：样本与验收合同已建立，实物保真未验证（2026-11-30）。** 本文件定义 B01–B03 的样本、对照方法和放行条件；它不表示任何网页、文档或图形已经在内嵌 Chromium 中通过。渲染器路线与许可见 [内容引擎决策](content-engine-decisions.md)。

## 1. 分工

- **ND01（本文件）**：固定样本集、对照方法、验收维度和阻断条件，证明“路线可验证”，不实现产品 surface。
- **ND28**：B01 浏览器、DOM 选取、Agent CDP、Cookie/弹窗/截图/录制与关闭恢复。
- **ND25–ND27**：B02 PDF/Office 与 B03 PPTX/元素引用/导出的实物实现与逐项验收。
- **ND17**：聊天内 Markdown、Mermaid、公式的嵌入粒度和选择/复制语义。

所有 surface 共用同一个内嵌 Chromium/CEF 后端；工作台本身仍为原生 UI，不使用 WebView。

## 2. 样本集

静态文本样本位于 `apps/zcode-native/qualification/testdata/fidelity/`；OOXML 与 PDF 由正式 Go 测试在临时目录生成，不提交二进制。

| ID        | Surface      | 样本                                   | 必须能证明                                                         |
| --------- | ------------ | -------------------------------------- | ------------------------------------------------------------------ |
| WEB-BASIC | 网页         | `web-basic.html`                       | 标题/列表/表格/代码/图片/表单/链接/滚动/富文本选区                  |
| WEB-DOM   | 网页拾取     | `web-dom.html`                         | 嵌套 DOM、id/data 属性、命中元素与选中文字                          |
| WEB-COOKIE| 网页数据     | `web-basic.html` 内脚本                 | `document.cookie` 读写、同源持久化、弹窗入口可触发                  |
| PDF-BASIC | PDF          | 测试生成 `sample.pdf`                  | 单页文本、字体、URI 链接注解、缩放/分页                            |
| PDF-CJK   | PDF          | 待补（OFL 中文字体嵌入）                | 中文字体、嵌入字体、文本选择/复制                                  |
| DOCX-BASIC| Word         | 测试生成 `sample.docx`                 | 段落、粗斜体、表格、section、页面宽度                              |
| DOCX-DOC  | legacy Word  | 待补（真实 `.doc` 样本）                | 旧格式真实解析与完整分页，不能只做文本抽取                          |
| XLSX-BASIC| Excel        | 测试生成 `sample.xlsx`                 | 多 sheet、数字、合并单元格、公式缓存值、键盘导航                    |
| PPTX-BASIC| PowerPoint   | 测试生成 `sample.pptx`                 | 2 页、标题/正文、形状坐标、页切换                                  |
| MMD-BASIC | Mermaid      | `diagram.mmd`                          | flowchart/sequence/class 三类图形、主题、选择/复制                 |
| MMD-ERROR | Mermaid      | `diagram-error.mmd`                    | 非法语法的错误态，不静默吞掉                                       |
| TEX-BASIC | 公式         | `formula.tex`                          | 行内/块级、分数、矩阵、希腊字母、积分                              |
| TEX-ERROR | 公式         | `formula-error.tex`                    | 非法公式错误态                                                     |

当前 `TestFidelityFixtures` 只校验样本“结构有效”（zip 部件、XML 标记、PDF xref/EOF），**不校验渲染保真**。PDF-CJK 与 DOCX-DOC 仍需有许可的真实样本。

## 3. 对照方法

1. **参考端**：原版 ZCode（Electron/Chromium）打开同一样本，记录截图、DOM 文本、选区文本、链接目标、搜索命中数、导出字节。
2. **候选端**：原生版在内嵌 Chromium/CEF surface 打开同一样本，记录同样的证据。
3. **比较**：
   - 布局：同平台、同字号、同缩放下的像素差，按字体栅格化容差评估；布局、命中区和可读性不能只用容差放宽。
   - 选择/复制：选区文本必须相等，不能只比截图。
   - 链接：目标 URL 与安全清洗结果必须相等。
   - 搜索：命中数、顺序和定位一致（以原版实际提供入口为准）。
   - 导出：PDF/PNG 等导出结果的页数、字体、图片完整性。
   - 无障碍：角色、名称、可读文本和焦点顺序可被辅助技术读取。
   - 内存：内容后端、渲染进程和缓存分别计入总占用。

截图只能作为布局证据，不能替代导航、DOM 选取、Agent 控制或文本选择。

## 4. 放行条件

| 阻断 | 放行所需证据                                                                 |
| ---- | ---------------------------------------------------------------------------- |
| B01  | CEF/Chromium 构建与更新责任明确；同页导航、DOM 拾取、Agent CDP、Cookie、弹窗、截图/录制、关闭恢复逐项通过 |
| B02  | PDF/DOCX/DOC/XLSX/XLSM/XLS/PPTX 样本的排版、导航、选择/复制、链接、搜索、缩放与导出等价；许可明确 |
| B03  | Mermaid 与公式的语法覆盖、错误态、主题、选择/复制、缩放与缓存上限通过          |

任何一项未通过都保持 `blocked`，不能用“主要功能可用”降级。离屏渲染成图片会丢失选择/复制，必须保留源码/复制替代并记录为批准差异。

## 5. 执行顺序

1. 样本集结构有效（本轮已完成）。
2. 原版参考端采集截图、DOM/选区/链接/搜索/导出证据。
3. 内嵌 Chromium/CEF 探针建立，重复采集。
4. 逐项比较并写入 `qualification-matrix.md`；未过项保持 `blocked`。
5. ND25–ND28 分别实现产品 surface，仍复用同一后端。

## 6. 当前阻断

- 尚未固定 Chromium/CEF 构建与分发方式。
- 尚无内嵌浏览器探针，无法产生候选端证据。
- 原版参考端采集脚本尚未建立。
- PDF-CJK 与 legacy DOC 需要合格样本。
