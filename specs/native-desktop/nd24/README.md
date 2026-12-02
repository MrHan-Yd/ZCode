# ND24 PreviewPane 总路由、文本、图片与媒体

**状态：已完成（2026-12-02，PreviewPane 路由、文本/Markdown/SVG、图片与媒体竖切）。** 对应 [任务书](../reconstruction-tasks.md) ND24，依赖 ND10、ND14、ND17、ND21。全部实现留在 `native/mygo`；原版、生产数据与现有 file/media-preview 服务不改写。

## 1. 源码合同与范围

- 原版 source 判别以 `packages/ui/src/lib/codeViewer.ts` 的 `CodeViewerSource` 为准：
  `file`、`code-review`、`text`、`patch`、`multi-file-diff`、`image`、`media`、`pdf`、`pptx`。
  本任务在原生合同里保留同一组判别，不把图片/媒体降级成纯文本。
- 文本数据面沿用 `file.readTextFile`（256 KB 上限）；图片预览沿用 `file.readMediaPreview`
  （默认 4 MB、上限 8 MB，对应 `packages/services/src/file/fileService.ts`）。
- 媒体预览沿用 `media-preview.prepare`：区分 `local-url`、`host-range-url`、`inline` 三种结果。
  原生本地 Host 的 `local-url` 使用 Host 返回的授权路径；`inline` 使用字节；
  `host-range-url` 属于远端链路，随 ND45，不在本轮伪造本地播放。
- ND25/ND26/ND27 的 PDF、Word/Excel、PPTX 不在本轮实现；路由已保留 `pdf`/`pptx` 判别，
  遇到时显示明确的“随 ND25/ND27”状态，不回退为纯文本。
- 不新增编辑、保存或导出入口。

## 2. 唯一所有者

| 状态/行为 | 唯一所有者 |
| --- | --- |
| source 判别、文本/图片/媒体加载、错误与代际取消 | `app.FilePreviewController` |
| 图片与媒体的 Host 数据（授权路径或字节） | `app.FilePreviewController` |
| 视频/音频播放器、当前时间、音量、面板全屏 | `ui/workbench` 的 preview media runtime（按 tab 常驻） |
| 解码后的图片位图/SVG | `ui/workbench` 的 preview image cache（按 tab + 数据代际） |
| wrap、源码/预览切换、字号、图片缩放、沉浸模式 | `ui/workbench` 的 preview view state（按 tab） |
| 侧栏标签本身 | 既有 `LayoutController` |

- 播放器与图片缓存不进入 `contracts`，避免把 UI 资源变成可持久化事实。
- 原生 tab 身份仍按 `code-viewer:<workspaceKey>:<path>` 复用；source 类型在打开时解析并写入
  `SidePaneTab.SourceType`，同一路径重复打开复用同一 tab。这是对 ND21 已落地规则的保留，
  不引入第二套 sourceKey。

## 3. 时序与并发

```mermaid
sequenceDiagram
  participant U as PreviewPane UI
  participant C as FilePreviewController
  participant F as file channel
  participant M as media-preview channel
  U->>C: Open(scope, path, sourceType)
  C->>C: 解析 source 类型 + generation++
  alt 文本
    C->>F: readTextFile
  else 图片
    C->>F: readMediaPreview
  else 媒体
    C->>M: prepare(path, expectedKind)
  end
  F-->>C: 文本/图片字节
  M-->>C: local-url / inline / host-range-url
  C-->>U: 快照 + notify
  U->>U: 建立/复用图片缓存或播放器（按 tab）
```

- 打开、重新加载、关闭、workspace 回收都会推进 generation；迟到的文本、图片、媒体结果一律丢弃。
- 图片与媒体加载失败保留真实错误；缺失文件与“文件过大/格式不支持”使用不同文案。
- 关闭 tab 释放该 tab 的播放器与图片缓存；隐藏 tab 只停止绘制，不销毁播放器/阅读状态。
- 媒体 `host-range-url` 在原生侧明确失败为“远端媒体随 ND45”，不使用本地路径兜底。

## 4. 用户面语义

### 头部

- 面包屑、完整路径 tooltip、重新加载、复制路径、在资源管理器中显示。
- Markdown 与 SVG 提供“源码/预览”切换；纯代码提供换行开关与字号加减。
- 图片提供“适应 / 100% / 放大 / 缩小”；展示像素尺寸、文件大小与 MIME。
- 视频提供“全屏”（隐藏头部与标签条，占满当前 pane）；音频不提供全屏。

### 文本与代码

- 行号 gutter、行选区、代码评论与“加入聊天”继续沿用 ND21。
- `wrap` 打开时按可用宽度换行，关闭时保留整行（超宽内容裁切）。
- 字号调整只影响当前预览正文，不改全局设置。

### 图片

- 支持 PNG/JPEG/GIF/WebP/AVIF/BMP/ICO 与 SVG；使用 `ui.DecodeImage` 解码。
- 默认适应容器并保持宽高比；100% 按原始像素显示；放大/缩小在 25%–400% 之间。
- 加载中、文件缺失、超过大小上限、解码失败分别显示独立状态。

### 媒体

- 视频使用 MyGo 系统媒体框架（`ui/video`），音频使用 `audio` 包；本地路径或内存字节。
- 控件：播放/暂停、进度拖动、当前/总时长、音量、静音；视频额外提供全屏。
- 元数据：kind、MIME、大小、视频宽高。
- 关闭标签或切换来源时 `Close()` 播放器；隐藏标签保留实例与播放位置。

## 5. 正式测试与验收

1. contracts：source 类型推断、图片 MIME、媒体格式、媒体准备 union 校验、字节上限。
2. transport：`file.readMediaPreview` 参数与 base64 解码；`media-preview.prepare/release` 严格解码；
   未知 union、缺失字段、损坏 base64 拒绝；channel 白名单。
3. app：文本/图片/媒体分别加载；source 切换与重新加载的代际丢弃；关闭/workspace 回收取消；
   缺失、过大、格式不支持错误保真。
4. UI（headless）：文本/Markdown/SVG 路由、wrap 与字号、图片缩放状态、媒体播放器控件、
   错误/加载态、关闭标签释放 runtime；不弹出无关系统窗口。
5. 真实隔离 Host（`-tags=integration`）：通过真实 `file.readMediaPreview` 读取 PNG 字节；
   `media-preview.prepare` 在 fake agent 上验证 union 解码；不访问外部服务。
6. 全部临时 fixture 自动清理。实际执行 native build/test/vet/fmt-check、`architecture:check --changed`、
   根 `pnpm typecheck`/`pnpm lint`。

## 6. 验证记录（2026-12-02）

- `bash scripts/native/go-native.sh build ./...`、`vet ./...`、`test ./...`：通过。
- `bash scripts/native/fmt-check.sh`：gofmt OK。
- `pnpm architecture:check --changed`：0 violations。
- `pnpm typecheck`：0 errors；`pnpm lint`：0 errors / 69 个既有 warning。
- 真实隔离 Host（`-tags=integration -run TestMediaPreviewRealHost`）：`file.readMediaPreview` 读取真实 PNG 并校验 MIME/字节/总大小；`media-preview.prepare` 返回 `inline` 或 `local-url` 且 MIME 为 `video/mp4`；临时目录自动清理。
- 纯合同/控制器/界面测试覆盖：source 推断与显式优先、图片 MIME/媒体格式、媒体准备 union 与上限校验、错误分类、`file.readMediaPreview` 参数与 base64 解码、`media-preview.prepare/release` 严格解码、文本/图片/媒体路由、图片错误分类、媒体租约释放、关闭后的迟到结果丢弃、图片缩放/解码失败、Markdown 预览/源码切换、媒体播放/暂停/全屏与关闭释放。

## 7. 已知边界

- 真实系统窗口的媒体手感、Windows Media Foundation/Linux GStreamer 可用性、DPI 与多显示器
  未在本轮取得证据。
- 远端 `host-range-url`、远端媒体字节随 ND45。
- PDF/Office/PPTX 预览随 ND25–ND27。
- `text`/`patch`/`multi-file-diff` 的内联来源由会话工具视图产生，本轮只保留路由判别与占位，
  不从磁盘伪造内容。
