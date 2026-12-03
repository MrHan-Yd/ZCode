# ND27 PPTX、元素引用、watch 与 PDF 导出

**状态：已完成（2026-12-03，PPTX 内容引擎与原生只读交互竖切；未验证项见第 7 节）。** 对应 [任务书](../reconstruction-tasks.md) ND27，依赖 ND13–ND14、ND24–ND26、B02；全部改动留在 `native/mygo`，不修改原版 React/服务、生产数据或经典模式。

## 1. 产品与引擎边界

- `.pptx` 由 `PreviewSourcePptx` 路由到原生 PPTX 面板，工作台仍为 MyGo 原生 UI，不使用 `ui.WebView`/WebView2。
- 排版复用现有受控 Chromium 内容进程中的 `@aiden0z/pptx-renderer` 1.2.4（Apache-2.0），与 ND26 Word 共用同一个按需启动的内容进程；只解析、排版并返回页面像素、元素/字符/链接几何与 PDF 字节，不承载工作台或业务状态。
- 文件字节只由现有 Host `file.stat` / `file.readFileRange` 授权读取；`path` 仅作显示名，不交给引擎直接读取，不把用户文档发送到外部服务。
- PDF 导出在同一个受控内容进程中按 print media 全量排版后生成，不使用 Electron 打印或工作台 DOM；保存走 `mygo.Dialog.Save` 原生对话框，取消不视为失败。该边界与 ND26 的 Chromium 内容进程一致，属于内容引擎而非工作台 WebView。
- 引擎缺失时显示“PPTX 内容引擎未安装”，不回退为文本、截图或静默成功。

## 2. 唯一所有者与层边界

| 状态/行为 | 唯一所有者 |
| --- | --- |
| 格式分流、授权读取、打开代际、页面/倍率、渲染代际、缩略图缓存、导出与 watch | `app.FilePreviewController` |
| 元素/字符/链接模型与渲染结果 | `app.FilePreviewController`（由内容引擎返回） |
| Chromium/PPTX 解析、排版、截图、PDF 生成、租约与进程代际 | `internal/platform/office`，通过 `ports.PresentationEngine` / `ports.PresentationDocument` 调用 |
| 滚动、页码输入草稿、元素/文字选区、评论草稿、复制/外链/跳页意图 | `ui/workbench` 按 tab 的 PPTX 局部状态 |
| 侧栏标签身份与布局 | 既有 `LayoutController` |
| 草稿引用 | 既有 `DraftController`（`pptx-element` 上下文引用） |
| 原生保存对话框与落盘 | `cmd/zcode-native` 的 `PresentationPDFSaver` |

纯几何、链接安全、元素命中与引用序列化放在 `internal/contracts`；app 只编排，UI 不直接访问引擎。

## 3. 时序、watch 与取消

```mermaid
sequenceDiagram
  participant U as MyGo PPTX 预览
  participant C as FilePreviewController
  participant F as FileClient / Host
  participant E as 共享内容引擎
  participant W as file-watcher
  U->>C: OpenSource(pptx)
  C->>C: 推进打开代际，取消旧请求
  C->>F: stat + 有界 readFileRange
  F-->>C: 已授权字节
  C->>C: 重新 stat + SHA-256 指纹
  C->>E: open(pptx 字节)
  E-->>C: 页数/尺寸/元素模型
  C->>C: 校验打开代际，接纳或释放迟到租约
  C-->>U: 只读快照
  U->>C: 切页 / 缩放 / 请求缩略图
  C->>E: renderPage(index, scale, measure)
  E-->>C: PNG + 字符/链接几何
  C->>C: 校验文档与渲染代际
  C-->>U: 稳定页面快照
  C->>W: watch(文件所在目录)
  W-->>C: changedPath 事件
  C->>C: 200ms 去抖 + 重新打开
  C->>E: 失败时不完整写入保留 2 次重试
  U->>C: 导出 PDF
  C->>E: exportPdf（全部可见页）
  E-->>C: PDF 字节
  C->>U: 原生保存对话框
  U->>C: 关闭标签 / workspace 回收
  C->>C: 停止 watch、取消渲染/导出、幂等关闭租约
```

- 身份 key 使用 `workspaceIdentity?.trim() || workspacePath`；同一路径不同 identity 不共享文档。
- 切页/缩放/重载/关闭都会推进代际；旧渲染、旧缩略图和迟到 `open` 不得覆盖新文档。
- 目录 watch 只用于失效；文件内事件按规范化路径过滤，多个写入事件合并为一次重读。
- 重读遇到文件大小变化或读取不完整时保留最多 2 次自动重试；仍失败显示真实错误，不把半写入文件当成完整文档。
- 缩略图按 tab 最多缓存 24 张，只为可见范围请求；关闭标签释放模型、位图、选区、评论与 watch。

## 4. 只读交互与安全

- 页数/页码输入/前后页/缩放（25%–300%）与缩略图导航；渲染失败显示引擎错误，不静默空页。
- 元素模型保留 `slidePart/nodeId/nodePath/nodeType/bounds/zIndex` 与表格单元格 `rowIndex/cellIndex`；点击按单元格优先、层级从高到低命中，不使用截图矩形替代元素身份。
- 字符框来自真实排版；拖选、双击选词、跨行合并、Cmd/Ctrl+C 复制与选区高亮均基于字符几何。链接矩形与外链白名单复用 Office 合同；内部 slide 跳转只切换页码，危险 scheme/本地协议不打开。
- 选取元素后可输入评论并“加入对话”，生成 `pptx-element` 结构化引用，保留来源路径、slidePart、元素身份、几何、来源指纹与文本指纹；取消只退出本地编辑，不写草稿。
- 用户消息中的 PPTX 元素引用块被剥离为正文 + chip；点击 chip 通过 `OpenPresentationReference` 打开/复用来源标签并定位到对应页，来源指纹不一致时提示“源文件已变化”。
- 不新增编辑、保存、宏执行或公式重算入口；XLSM/宏仍只读。

## 5. 验收场景与正式测试

| 场景 | 设置与动作 | 断言 |
| --- | --- | --- |
| 引擎与模型 | 合成两页 PPTX，中文标题、表格、外链 | 页数/尺寸正确，shape/table/table-cell 元素身份完整 |
| 页面渲染 | 页 0 scale=1、页 1 scale=0.25，缩略图 | PNG 尺寸正确，真实字符与外链几何存在，缩略图不测量字符 |
| 原生交互 | 切页、缩放、拖选复制、元素选取、AI 编辑评论 | 页码/倍率生效，复制文本正确，引用写入草稿 |
| 反向引用 | 用户消息含完整 pptx 尾块 | 正文不显示 JSON，chip 打开来源标签并定位页面 |
| watch | 目录事件触发重读，首次读取返回不完整 | 自动重试后恢复 Ready，旧代际结果被丢弃 |
| 导出 | 内容引擎导出 + 假保存端口 | 保存名 `.pdf`，字节以 `%PDF-` 开头，取消/失败路径可区分 |
| 错误与关闭 | 无引擎、空文件、超限、关闭标签 | 明确错误；关闭释放租约与 watch |

正式测试入口：`go test ./...`、`pnpm native:office:test`（`presentation.test.ts` 使用真实 Chromium 与合成 PPTX）、以及 `-tags=integration` 的真实 Host 用例 `TestPresentationRealHost`。临时产物在系统临时目录生成并 `t.Cleanup` 清理，不提交文档、截图或日志。

## 6. 验证记录（2026-12-03）

- `pnpm native:test`（`bash scripts/native/go-native.sh test ./...`）：通过。
- `pnpm native:vet`、`pnpm native:build`、`pnpm native:fmt-check`：通过。
- `pnpm native:office:test`：30/30 通过；新增 PPTX 用例验证两页模型、中文/表格元素、真实字符与外链几何、缩略图不携带字符/链接、PDF 导出 `%PDF-`。
- `go test -run Pptx ./internal/ui/workbench`：页导航/复制、元素选取 + 评论引用 + 导出、消息内引用 chip 反向打开通过。
- `go test -run Presentation ./internal/app`：授权字节、切页/缩放、缩略图、导出、watch 重试、引用跳转与指纹变化通过。
- 真实 Chromium PPTX 内容引擎与 `TestPresentationRealHost` 的隔离 Host 读取/渲染/导出在本轮依赖可用时执行；不可用时明确跳过。

## 7. 已知边界

- 图表、SmartArt 复杂图元、EMF/WMF、嵌入音视频与宏不执行；渲染器不支持的图元会显示引擎错误或空白，不做截图/文本兜底。
- 元素级内部链接目前覆盖形状级 `hlinkClick` 与文本 `<a>` 外链；表格单元格内的细粒度超链接未做完整矩阵。
- watch 目前只覆盖本地窗口 Host 的目录事件；远端 workspace 的 source watch 与媒体/远端导出随 ND45。
- PDF 导出依赖内容进程的 Chromium print media；字体/图片完整性由该引擎保证，跨平台 Skia 差异与 macOS/Linux 手测未覆盖。
- 侧栏在极窄宽度下工具栏会换行/滚动；工具条位于内容滚动区，放大后可能随页面滚出，固定工具条与宽窄布局手感需在 ND48/ND49 的交互矩阵中复核。
- 缩略图按当前页面宽度绘制；侧栏尺寸变化后不会主动重绘已缓存缩略图，重新打开标签可恢复清晰度。
