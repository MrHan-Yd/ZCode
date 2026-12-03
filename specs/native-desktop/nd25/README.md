# ND25 PDF 原生排版、导航、选择与 range 读取

**状态：已完成（2026-12-02，PDFium 引擎竖切）。** 对应 [任务书](../reconstruction-tasks.md) ND25，依赖 ND14、ND24、B02。全部实现留在 `native/mygo`；原版 React/pdf.js 预览与现有 Node 服务不改写。

## 1. 引擎决策与授权边界

- 任务书允许“不限定必须由纯 Go 自行写 PDF parser”，但要求内存、线程、安全解析、跨平台与许可证据。ND01 已排除 MuPDF（AGPL），批准 PDFium（BSD-3）作为免费开源内容引擎。
- 本轮采用 PDFium 官方 C API 的动态绑定，不引入 cgo，也不把 PDF 渲染塞进 MyGo 主线程：
  - 动态库来自 `bblanchon/pdfium-binaries` 的固定版本 `chromium/8193`（PDFium 160.0），由
    `scripts/native/fetch-pdfium.sh` 下载到 `apps/zcode-native/.deps/pdfium/8193/`；该目录被
    `.deps/` 忽略，不入库。
  - `internal/platform/pdfium` 用 `purego` 在运行时加载 DLL，导出 C API 的最小绑定。
  - 查库顺序：`ZCODE_PDFIUM_PATH` → 可执行文件同目录 → 当前目录向上查找
    `.deps/pdfium/<版本>/bin/pdfium.dll`（Linux/macOS 对应 `.so`/`.dylib`）。
  - 找不到引擎时返回 `ErrEngineUnavailable`；UI 显示“PDF 引擎未安装”，不回退为文本或截图。
- 字体：初始化时向 PDFium 传入用户字体目录（Windows `%WINDIR%\Fonts`、Linux 常见字体目录、
  macOS 系统/用户字体目录），保证中文等未嵌入字体有系统字体可用；嵌入字体仍由文档自身提供。
- 许可：PDFium 为 BSD-3；下载包附带 `LICENSE` 与第三方许可清单，随 `.deps` 保留但不提交。
  发行打包时需把 `pdfium.dll` 与许可文本放进安装产物，属于 ND49 的产物清单。

## 2. 源码合同与数据面

- source 判别沿用 ND24：`.pdf` → `PreviewSourcePDF`。本任务替换的是 `previewBody` 的占位，
  不改 tab 身份（仍为 `code-viewer:<workspaceKey>:<path>`）。
- 数据面使用 Host 公开的 `file` 服务：
  - `file.stat` 获取大小；
  - `file.readFileRange({ path, offset, length })` 分片读取。原生 `FileClient` 新增该调用，
    单次 256 KiB，与 `packages/services/src/file/fileService.ts` 默认分段一致。
  - 原版阈值：≤ 2 MiB 循环拉全量后交给解析器；> 2 MiB 使用懒加载 range。
    原生保持同样阈值：小文件一次性读入内存；大文件通过 PDFium `FPDF_LoadCustomDocument`
    的 GetBlock 回调按需读取，不整档复制。
- 取消：切页、换倍率、重新加载、关闭标签、workspace 回收都推进打开/渲染代际。范围读取使用
  请求上下文；关闭后 PDFium 回调立即失败，不再发起新的 `file.readFileRange`。
- 不新增编辑、保存、导出、全文查找入口。原版 `pdf-viewer.tsx` 没有这些入口，本轮不补。

## 3. 唯一所有者

| 状态/行为 | 唯一所有者 |
| --- | --- |
| PDF 文档句柄、打开/关闭、分页与缩放数值 | `app.FilePreviewController` |
| 打开代际、渲染代际、迟到结果丢弃、range 读取取消 | `app.FilePreviewController` |
| 页面位图、文本字符框、链接矩形 | `app.FilePreviewController`（由 engine 返回） |
| PDFium 库初始化、文档/页面/文本/链接调用 | `internal/platform/pdfium` |
| 滚动位置、页码输入草稿、选区锚点/焦点、双击词选 | `ui/workbench` 的 preview PDF view state（按 tab） |
| 解码后的位图缓存 | `ui/workbench` 的 preview PDF runtime（按 tab + bitmap version） |
| 剪贴板与外部链接打开 | 既有 `ui.Context`（`WriteClipboard` / `OpenURL`） |

- 文档与渲染结果留在 app 层，避免把大位图写进 `contracts` 的持久化事实。
- 选区不发回 app：它是 UI 局部状态；app 只提供稳定版本的字符框。

## 4. 时序与并发

```mermaid
sequenceDiagram
  participant U as Preview PDF UI
  participant C as FilePreviewController
  participant R as FileClient (file channel)
  participant P as PDFium engine
  U->>C: OpenSource(pdf)
  C->>R: stat
  alt <= 2 MiB
    C->>R: readFileRange 循环
    R-->>C: 全量字节
    C->>P: Open(内存)
  else > 2 MiB
    C->>P: Open(range reader)
    P->>R: GetBlock → readFileRange
    R-->>P: 分片字节
  end
  C->>P: PageCount / PageInfo(1)
  C->>P: RenderPage(1, zoom)
  P-->>C: RGBA 位图 + 字符框 + 链接
  C-->>U: 快照 + notify
  U->>U: 位图缓存(version)、选区、滚动
```

- 打开与渲染都在后台 goroutine；UI 线程只读快照、画位图、处理输入。
- 缩放连续变化（滚轮/触控板）先更新显示倍率，180 ms 停顿后提交一次渲染；页码切换立即渲染。
- 渲染完成后再次校验代际；关闭标签或切换文档后到达的位图、文本与链接一律丢弃。
- 文档 `Close` 在后台执行；PDFium 调用由引擎内部串行化，关闭等待当前调用结束后释放句柄。

## 5. 用户面语义

### 头部与底部

- 头部沿用 ND24：面包屑、重新加载、复制路径、资源管理器。
- 底部控制条与 `pdf-viewer.tsx` 对齐：上一页、页码输入（Enter/失焦提交）、`/ 总页数`、下一页；
  缩小、百分比、放大。倍率范围 25%–400%，步进 25%，默认 100%（不强制适应宽度）。
- 焦点在预览区时，`←`/`→` 切页；页码输入框内保留光标语义。

### 缩放

- `Ctrl`（macOS 为 `Cmd`）+ 滚轮连续缩放；触控板捏合（`InputZoom`）同样生效。
- 布局盒先按目标倍率变化；渲染停顿后提交。缩放锚点取指针下的页面比例，缩放后保持该点稳定。
- 渲染分辨率按 2× 像素密度生成，并限制单页最大像素数；超限时降低密度而不是阻断缩放。

### 选择与复制

- 页面使用 PDFium 字符框建立可选文本层，原生处理拖选、双击选词、Shift 扩展。
- 选区高亮按行合并为矩形；`Ctrl+C`、系统 Edit > Copy、底部“复制选中”均可复制；
  行末/换行按字符框基线变化生成换行，保持与 PDF.js 文本层一致的复制结果。
- 切页、换文档、重新加载会清空选区。

### 链接

- 原版 `pdf-viewer.tsx` 关闭了 annotation layer，因此当前原版没有可点击链接；任务书验收仍要求
  链接正确。本轮在合同与引擎中解析链接矩形，UI 只在点击链接矩形时打开 `http(s)` 外链或跳转
  文档内页，作为满足验收的显式扩展；其余入口不新增。
- 非 http/https/mailto 的外链拒绝打开，避免执行脚本或本地协议。

### 状态

- 加载中、引擎未安装、文件缺失、损坏/加密、页范围失效分别显示独立文案。
- 重新加载保留当前页与倍率，但清空渲染结果后重新请求。
- 关闭标签释放文档、位图缓存与选区；隐藏标签保留文档和阅读位置，不继续渲染。

## 6. 合同与端口

- `contracts/pdf_preview.go`：页信息、RGBA 位图、字符框、链接、选区文本拼接、分片/全量阈值、
  倍率与像素上限校验。字符框统一为“显示坐标、左上原点、PDF 点”，UI 只需乘倍率。
- `ports.PDFEngine` / `ports.PDFDocument`：打开（内存或 range）、页数/页信息、渲染、字符页、
  链接、关闭。引擎错误区分不可用、损坏/加密、页不存在。
- 位图以 RGBA 返回，app 负责代际守卫；UI 用 `ui.NewBitmap` 建纹理并按位图版本失效。
- 文本字符数、位图边长、链接数都有上限，超限返回明确错误而不是悄悄截断。

## 7. 正式测试与验收

1. contracts：倍率/像素上限、页范围、字符框与选区文本拼接、链接协议过滤、阈值常量。
2. transport：`file.readFileRange` 参数、二进制顶层帧与 base64 回退、边界 offset/length。
3. platform/pdfium（需要本地 `.deps` 引擎，缺失时 `t.Skip`）：打开合成 PDF、页数/尺寸、
   RGBA 位图非空白、文本字符与中文嵌入字体、旋转页、链接矩形、损坏样本错误、range 回调读取。
4. app：小文件全量读取、大文件 range、打开/渲染代际丢弃、切页/缩放 180 ms 合并、关闭释放、
   引擎不可用/损坏/缺失错误分类。
5. UI（headless）：页码导航与输入、方向键、缩放上下限、Ctrl+滚轮锚点、拖选/双击选词、
   Ctrl+C 复制、链接命中、加载/错误态、关闭释放位图缓存。
6. 真实隔离 Host（`-tags=integration`）：在临时目录生成 PDF，通过真实 `file.stat` 与
   `file.readFileRange` 读取并渲染；结束后清理临时目录，不访问外部服务。
7. 实际执行 `scripts/native/go-native.sh build/vet/test ./...`、`fmt-check`、
   `architecture:check --changed`、根 `pnpm typecheck` 与 `pnpm lint`。

## 8. 验证记录（2026-12-02）

- `bash scripts/native/go-native.sh build ./...`、`vet ./...`、`test ./...`：通过。
- `bash scripts/native/fmt-check.sh`：gofmt OK。
- `pnpm architecture:check --changed`：0 violations。
- `pnpm typecheck`：0 errors；`pnpm lint`：0 errors / 69 个既有 warning。
- 引擎测试（本地 PDFium `chromium/8193`）：两页样本页数/尺寸/旋转、RGBA 非白像素、文本与选区拼接、外链矩形、`/Rotate 90` 字符坐标、UniGB-UCS2-H 中文系统字体回退、嵌入 TrueType（GID/ToUnicode/宽度表）渲染与选择、损坏样本、range 回调、关闭后拒绝调用均通过。
- 真实隔离 Host（`-tags=integration -run TestPDFRealHost`）：`file.stat`（浮点 mtimeMs 已修正）+ `file.readFileRange` 读取真实 PDF，PDFium 渲染与文本提取通过；临时目录自动清理。
- 控制器测试：小文件整档、大文件 range、页/缩放代际丢弃、缩放停顿合并、重新加载保留页/倍率、引擎缺失/未接线错误分类、关闭释放文档。
- UI headless：PDF 路由、页码/总页数、下一页、放大、位图缓存失效与关闭释放、引擎未安装文案。

## 9. 已知边界

- Windows x64 使用预编译 PDFium 验证；macOS/Linux 动态库命名与字体目录已按平台处理，
  但本轮未取得运行证据，打包随 ND49。
- 单页渲染，不提供连续滚动、缩略图、全文查找、PDF 导出与表单填写；这些原版也不在
  `pdf-viewer.tsx` 当前入口内。
- 加密/签名 PDF 只显示“需要密码/不支持的安全方案”错误；不实现密码输入。
- PDFium 渲染与系统字体的像素差异属于平台容差，布局、导航、选择、链接与错误语义按本规格验收。
