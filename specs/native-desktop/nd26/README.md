# ND26 Word 与 Excel 只读预览

**状态：已完成（2026-12-03，Word/Excel 只读预览竖切；未验证项见第 7 节）。** 对应 [任务书](../reconstruction-tasks.md) ND26，依赖 ND24、B02；全部改动留在 `native/mygo`。不修改原版 UI/服务、生产数据、经典模式或全局工具链。

## 1. 产品与引擎边界

- 保留 `.docx`、`.doc`、`.xlsx`、`.xlsm`、`.xls` 分流；未知格式仍使用既有文本/媒体路由。
- 工作台、文件标签、滚动、选区、复制、工作表导航与键盘交互仍由 MyGo 原生 UI 实现，不使用 `ui.WebView` 或 WebView2。
- DOCX 复用当前 `docx-preview` 0.4.0（Apache-2.0）的真实 section/page/margin/header/footer/footnote、表格、图形排版；legacy DOC 复用 `@extend-ai/react-docx` 0.8.1（MIT）完整只读分页视图，不用简易 `DocPreview` 或按字符估高的 `buildLayoutSnapshot` 顶替。
- Excel 复用 `@extend-ai/react-xlsx` 0.16.0 所用的 `@dukelib/sheets-wasm`（MIT）格式解析，保留多工作表、单元格显示值/公式缓存、尺寸、样式、合并区域与链接；不执行宏、不重新计算公式、不访问外部数据源。
- 需要 DOM 测量的 Word 排版使用一个按需启动、所有 Office 标签共享的受控 Chromium 内容进程。它只解析、排版并返回页面像素、真实文字/链接几何与文档锚点；不承载工作台或业务状态。原生绘制位图时必须同时提供字符命中/选择/复制/链接，不能把截图当作完整预览。
- Chromium/Playwright、现有 WASM 和渲染器版本以本地安装及固定打包产物为准；缺失时显示明确的引擎不可用错误，不降级成文本。内容进程的 runtime、浏览器与第三方许可属于 ND49 打包清单。
- 文件字节仅由现有 Host `file.stat` / `file.readFileRange` 授权读取，不把 `workspacePath` 交给引擎直接读取，不把用户文档发送到外部服务。

## 2. 唯一所有者与层边界

| 状态/行为                                                   | 唯一所有者                                                                   |
| ----------------------------------------------------------- | ---------------------------------------------------------------------------- |
| 格式分流、文件读取、打开代际、文档租约与关闭                | `app.FilePreviewController`                                                  |
| 已打开 Office 模型、工作表选择、渲染/读取结果与迟到结果丢弃 | `app.FilePreviewController` 的 Office 子状态                                 |
| Chromium/WASM 初始化、隔离上下文、解析/排版与资源释放       | `platform/office`，仅通过 `ports.OfficeEngine` / `ports.OfficeDocument` 调用 |
| 滚动、文字/单元格选区、页内焦点、显示比例与输入草稿         | `ui/workbench` 按 tab 的 Office 局部状态                                     |
| 原生位图纹理、可见单元格索引与绘制缓存                      | `ui/workbench`，以模型/页面版本失效                                          |
| 标签身份与持久布局                                          | 既有 `LayoutController`                                                      |

纯格式、文字/单元格几何与链接安全合同放 `internal/contracts`；IO 放平台适配器，app 通过 ports 编排，cmd 为唯一组装根。Office 不维护第二套文件加载器、任务队列或文件写入接口。

## 3. 时序、隔离与取消

```mermaid
sequenceDiagram
  participant U as MyGo Office 预览
  participant C as FilePreviewController
  participant F as FileClient / Host
  participant E as 共享 Office 内容引擎
  U->>C: 打开（workspace key + 格式 + 路径）
  C->>C: 推进打开代际，取消旧请求
  C->>F: stat + 有界 readFileRange
  F-->>C: 已授权字节
  C->>E: 打开（只读字节，独立 document lease）
  E-->>C: 页面/工作表模型
  C->>C: 校验打开代际，接纳模型或释放迟到租约
  C-->>U: 只读快照
  U->>C: 请求可见页面 / 切工作表
  C->>E: 有代际的渲染/读取
  E-->>C: 像素+文字/链接几何 或 单元格模型
  C->>C: 校验文档与请求代际
  C-->>U: 稳定版本快照
  U->>C: 重新加载 / 关闭 / workspace 回收
  C->>C: 先取消并推进代际
  C->>E: 幂等关闭租约
```

- 身份 key 使用 `workspaceIdentity?.trim() || workspacePath`；路径只用于 Host 文件操作和展示。
- 本轮本地 desktop 读取复用已有 window Host；远端未完成路由时 fail closed，不能偷偷读取同路径本地文档。远端完整矩阵随 ND45。
- 每个文档租约是独立内容上下文；不同 workspace / 同路径不共享文档事实。
- 关闭或重新加载立即取消打开、分片读取及在途渲染；旧完成结果不能恢复关闭标签或覆盖新文档/工作表。
- UI 隐藏标签保留阅读位置与文档，不进行无意义渲染；关闭标签释放模型/位图/选区，最后租约与应用退出释放共享内容进程。
- 大文档、解压部件、字符、单元格与位图有明确资源上限。超限显示错误，不静默截断为“已成功”。
- 内容进程的启动代际与 document lease 绑定；重启后旧 lease 必须失效，旧读取/关闭/迟到 open 清理不得写入新进程。
- stdin/stdout 单帧上限为 160 MiB；发送前检查完整响应尺寸，接收帧损坏/超限立即终止对应代际并结算 pending，不等待一个被 stdout 背压卡住的进程自行退出。
- Word 同一文档的“测量 + 截页”按顺序串行化，不同文档保持隔离。关闭先撤销启动代际，再等待在途 Chromium/资源服务器释放；迟到初始化不得发布。
- base64 检验采用线性字符/长度/padding 扫描，不使用可能在合法大文件上耗尽栈的重复分组正则。

## 4. 只读交互与安全

### Word

- DOCX 保留真实分页与连续滚动、宽度适配、页边距、页眉页脚/脚注、表格/图片；legacy DOC 使用当前完整分页流程。
- 字符命中与拖选、双击选词、跨页面选择和复制必须来自实际排版几何；缩放不改变选择的文档身份。复制直接拼接引擎给出的语义字符，纸张边界不额外插入换行；Escape/系统取消终止按下手势，松手不得打开已取消的链接。
- 外链只允许原合同的安全 Web 链接；内部锚点按文档模型解析。控制字符、危险 scheme、本地文件和未经解析的 relationship 不可打开。
- 不新增编辑、保存、导出、打印、宏、查找入口；保留当前可达的阅读/选择/复制行为。

### Excel

- 显示全部原版可导航的 sheet，选择后显示对应单元格和正确状态；Home/End/左右键仅在 sheet 导航焦点内切换工作表，表格区域保留单元格选择与滚动语义。
- 保留中文、数字/日期/布尔/错误、公式显示值、单元格尺寸、字体/颜色/对齐、表格边界与合并区域；横向与纵向滚动，不把表格变成逐行文本。冻结行/列的数据与标题分开处理，滚动时冻结单元格保持可见，指针命中使用相同冻结坐标。
- 点击/拖选、Shift 扩选与复制保持矩形选区；切换 sheet 清理跨 sheet 选区，按 tab/sheet 保留独立滚动。
- XLSM 仅解析显示数据；任何宏、脚本、外部数据/公式求值均不获执行能力。
- 输入、粘贴、Delete 等不得改变单元格，不展示保存/编辑入口。

### 内容进程

- 只允许访问自身打包资源；拒绝外网、文件协议、WebSocket、下载、弹窗与文档发起的导航。
- OOXML 外部 relationship 和生成 DOM 链接使用与原版一致的清洗规则；只允许内嵌/包内图片资源，不自动拉取外部图片。
- stdin/stdout 为带 requestId/documentId 的严格协议，不使用 stdout 记录用户文档或诊断日志；解析异常返回明确错误，退出关闭全部租约。
- MyGo 输入回调中的剪贴板/打开外链意图先排入 UI 局部队列，在下一构建帧执行，沿用 ND25 已验证的时序约束。

## 5. 验收场景与正式测试

| 场景           | 设置与动作                                                         | 断言                                              |
| -------------- | ------------------------------------------------------------------ | ------------------------------------------------- |
| 格式分流       | 五种格式/大小写/显式 text source                                   | Office 格式正确，普通文本与已有 PDF/媒体不回归    |
| DOCX 保真      | 多 section、不同页宽/边距、页眉页脚/脚注、中文、复杂表格、图片     | 完整页模型/尺寸/像素/字符几何正确，不以纯文本替代 |
| DOC 完整分页   | 合格真实 legacy DOC 字节                                           | 与完整原版流程页数/内容一致，不使用简易估高       |
| Word 交互      | 连续滚动、适配宽度、拖选/双击/跨页、复制、安全外链/内部锚点        | 几何命中、选区文本和链接目标正确                  |
| Excel 格式     | XLSX/XLSM/XLS、多 sheet、中文、合并、日期/数字/公式缓存/样式       | 数据和格式保持，宏/外部求值不执行                 |
| Excel 交互     | sheet 点击与 Home/End/左右、表格拖选/Shift、双向滚动、复制、只读键 | 焦点规则正确；选择/滚动独立；无编辑/保存路径      |
| 文件与引擎错误 | 空/损坏/加密/缺失/超限、Chromium/WASM 未准备                       | 有明确错误，不降级成功                            |
| 竞态与释放     | 打开/渲染/切 sheet 时 reload/关闭/换 workspace、迟到回包           | 取消生效，旧结果被丢弃，资源幂等释放              |
| 安全           | 危险/控制字符/相对 relationship、外链图片、宏、导航/下载           | 协议清洗正确，内容进程外部请求为零                |

正式测试纳入 `go test ./...` 与内容引擎的 Node 测试入口；引擎真实测试仅在依赖可用时执行并明确报告。用例在系统临时目录生成 OOXML/诊断产物并在 finally/t.Cleanup 清理；不提交文档二进制、截图或日志。完成后执行原生 build/test/vet/fmt-check、架构检查、根 typecheck/lint；独立复核发现真实缺陷须补回归并修复。

## 6. 验证记录（2026-12-03）

- `pnpm native:test` / `native:vet` / `native:build` / `native:fmt-check`：通过。
- `pnpm native:office:test`：29/29 通过（Node/WASM/协议 + 真实 Chromium Word）。
  - Excel：可见中文 sheet、样式/尺寸/合并/冻结、99.00 保存公式缓存（不重算）、XLSM 宏与外部数据不执行、安全链接、真实 BIFF8 XLS、ZIP/OOXML 限额、批间取消、关闭幂等、超大 base64 与协议响应上限、取消读表不影响已接纳文档。
  - Word：DOCX 页眉/页脚/脚注/尾注、中文 emoji、tab/表格、section 页边距与显式分页、安全外链/锚点、损坏恢复；legacy DOC 用真实 CFB/FIB/Clx 保留两页、emoji、tab 与段内硬分页，完整只读 Viewer 不启虚拟化；真实 Range 几何、并发三页截图、关闭/重叠打开丢弃旧结果。
- Go `TestOfficeEngineRealExcelProtocol`、`TestOfficeOldLeaseCannotReadOrCloseRestartedProcess`、`TestOfficeCanceledAndInvalidRequests`：通过；重启后旧租约读取/关闭被拒绝。
- 真实隔离 Host（`-tags=integration -run 'TestOfficeRealHost|TestPDFRealHost'`）：`file.stat` + `file.readFileRange` 读取真实 XLSX/DOCX/PDF；Excel 保存值与 Word 文字几何通过，临时目录自动清理。
- 原生 UI（ui.Tester）：Word 跨页 Unicode 选择/复制、Escape 取消按下手势、安全外链/内锚点、Home/End、关闭释放；Excel 拖选/Shift/系统复制/只读键、合并命中与跳格、长表虚拟化/双向滚动/键盘滚动定位、多 sheet 点击/焦点/Home/End/左右环绕与每表独立滚动、冻结行列保持可见且命中一致、单 sheet 不显示 tabs、外链与未知内锚点拒绝。
- `pnpm typecheck`、`pnpm lint`、`pnpm architecture:check --changed`、`native-office` 模块类型检查：通过。
- 独立复核发现并已修复：helper 重启旧租约隔离、Scanner 超限 pending 结算、open 响应超限租约回滚、Chromium 启动撤销与迟到资源释放、base64 正则栈溢出、并发截图争用、Word Escape 取消与跨页多余换行、冻结行列未渲染；对应回归已纳入上述测试。

## 7. 已知边界

- DOC 仅支持 Word 97 FIB/Clx；CFB mini-stream/DIFAT 扩展、跨 piece 拆分的 surrogate pair、加密/XOR 文档未取得真实样本验证，异常时明确报错。
- 未额外实现 WMF/EMF 解码；浏览器不支持的内嵌图片会返回资源错误，不用截图或估高替代。复杂 DOC 图片/表格与嵌入字体未做完整矩阵。
- Excel 图表工作表保留顺序并显示“当前原生图表渲染未支持”的占位；公式只显示保存缓存，不提供公式栏/重算。原版 Canvas 点击可直接打开外部链接的绕过行为没有复制，统一走安全链接合同。
- 远端 Office（host-range/远端 workspace）随 ND45；Windows x64 已验证，macOS/Linux 与真实窗口手感/DPI 未验证。Chromium/Playwright 与 `.deps/office` 的发行打包、许可文本与体积计入 ND49。
- 以上不阻断本地只读预览竖切，但不能宣称所有 Word/Excel 格式与平台完全对等。
