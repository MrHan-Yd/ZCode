# B01–B03 内容引擎决策

决策日期：2026-11-30。约束由用户确认：**免费开源优先；免费方案无法完整还原时，允许借浏览器内核实现；浏览器内核只服务功能面，工作台仍为原生 UI。**

## 许可核对

以下版本来自当前检出的 `packages/ui/package.json` 与实际安装的 `node_modules`，不是估计值。

| 组件                                       | 版本     | 许可       | 结论                                        |
| ------------------------------------------ | -------- | ---------- | ------------------------------------------- |
| MyGo                                       | 0.10.0   | MIT        | 可用                                        |
| Ghostty / libghostty-vt                    | 固定构建 | MIT        | 可用，固定来源与 hash                       |
| Chromium / CEF                             | 待固定   | BSD-3      | 可用；需保留 Chromium 第三方许可与 NOTICE   |
| PDFium                                     | 可选     | BSD-3      | 可用，PDF 的原生免费选项                    |
| pdfjs-dist                                 | 5.4.296  | Apache-2.0 | 可用，浏览器内核内 PDF 选项                 |
| react-pdf                                  | 10.4.1   | MIT        | 可用，当前 PDF 视图封装                     |
| docx-preview                               | 0.4.0    | Apache-2.0 | 可用，DOCX 当前渲染器                       |
| @extend-ai/react-docx                      | 0.8.1    | MIT        | 可用，legacy DOC（WASM）当前渲染器          |
| @extend-ai/react-xlsx                      | 0.16.0   | MIT        | 可用，Excel（WASM）当前渲染器               |
| @aiden0z/pptx-renderer                     | 1.2.4    | Apache-2.0 | 可用，PPTX 当前渲染器                       |
| @streamdown/mermaid                        | 1.0.2    | Apache-2.0 | 可用，包装 mermaid                          |
| mermaid                                    | 11.14.0  | MIT        | 可用                                        |
| @streamdown/math                           | 1.0.2    | Apache-2.0 | 可用，包装 katex / rehype-katex / remark-math |
| katex                                      | 0.16.45  | MIT        | 可用                                        |
| shiki                                      | 3.23.0   | MIT        | 可用                                        |
| streamdown                                 | 2.5.0    | Apache-2.0 | 可用，当前 Markdown 流式渲染壳              |
| LibreOffice                                | 可选     | MPL-2.0    | 可用但体积大，作为 Office 备选              |
| MuPDF                                      | —        | AGPL-3.0   | **排除**，与商业分发不兼容                  |
| WebView2                                   | —        | 专有可分发 | **排除**，不满足“免费开源”约束              |

当前原版渲染器全部为 Apache/MIT，但依赖 DOM/JS；复用它们需要浏览器内核，这正是 B01 已放行的边界。逐项样本与验收要求见 [内容保真合同](content-fidelity.md)。

## B01：内置浏览器与元素选取

**决策：**使用一个内嵌 Chromium/CEF 作为功能面后端，服务网页 pane、PDF/Office、Mermaid/公式等需要浏览器能力的 surface；工作台不使用 WebView。

- 不把整个应用改成 WebView，也不把工作台页面塞进 Chromium。
- 不采用截图流顶替导航、DOM 选取、Agent 控制或截图/导出。
- 外置 Chrome + CDP 作为备选，但需要处理窗口管理、Cookie/配置隔离、弹窗和关闭恢复，不作为首选。

**开放项（ND28 验证）：**

1. CEF 与直接嵌入 Chromium 的构建/更新/签名责任。
2. 每个 surface 一个进程还是一个共享内容进程；内存、崩溃隔离和关闭回收。
3. 同页导航、DOM 拾取、Agent CDP、Cookie/配置、弹窗、截图/录制、关闭恢复逐项验收。
4. 无障碍桥接、输入法、拖放、下载与权限提示。
5. 与工作台原生覆盖层、焦点和快捷键的边界。

在上述完成前，B01 仍为“路线已定、实物未放行”。

## B02：PDF、DOCX/DOC、Excel、PPTX

**决策：**优先复用现有 Apache/MIT 渲染器，在共享 Chromium 后端内运行；PDF 可评估 PDFium 原生嵌入或 PDF.js，二者都免费开源。

- PDF：`pdfjs-dist`（Apache-2.0）已在原版使用，放进共享 Chromium 的改造成本最低；若需要原生 range 读取或更低内存，再评估 PDFium（BSD-3）。
- DOCX：`docx-preview`（Apache-2.0）。
- Excel：`react-xlsx`（MIT）。
- PPTX：`pptx-renderer`（Apache-2.0）。
- 备选：LibreOffice（MPL-2.0）headless 转 PDF，但体积、启动和选择/链接语义成本高。
- MuPDF 因 AGPL 排除。

**开放项（ND25–ND27 验证）：**排版保真、文本选择/复制、链接、搜索、range 读取、元素引用、缩放、导出、无障碍和大文件内存。简单文本抽取或转图片不算完整还原。

## B03：Mermaid、公式与特殊富内容

**决策：**复用 `mermaid`（MIT）与 `katex`（MIT）在共享 Chromium 后端渲染；不要求为每个语法另写原生渲染器。

- 聊天正文仍由原生 Markdown/文本渲染；只有 Mermaid、公式等特殊块可能需要内容 surface。
- 每个 Mermaid 块一个 Chromium surface 的内存代价高，ND17/ND28 需要比较“单块内嵌”“共享离屏渲染结果 + 原生展示”“按需打开”三种方式。
- 离屏渲染成图片会丢失选择/复制语义，不能直接当作完整对等；若采用，必须保留可访问的源码/复制替代并记录为批准差异。
- 主题、错误态、流式未闭合语法、代码高亮/复制、链接与缩放逐项验证。

**开放项：**内嵌粒度、选择/复制、错误态、主题同步、离屏缓存上限、无障碍。

## 不接受的替代

- 用截图流替代网页导航、DOM 选取或 Agent 控制。
- 用简单文本抽取替代 PDF/Office 排版。
- 用图片替代 Mermaid/公式的选择、复制和错误态。
- 为降低内存删除浏览器、文档或图形能力。

以上任何一条都不能以“原生版核心功能可用”为由静默降级；未验证项保持 `undefined/blocked`，由 ND17、ND25–ND28 放行。
