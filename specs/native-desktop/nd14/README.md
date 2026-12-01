# ND14 附件选择、上传、读取与取消

**状态：已完成（2026-12-01，文件选择/拖入/粘贴/预览 chip/移除/重试/发送门禁、本地零拷贝与 V4 上传事务竖切；真实会话上传随 ND15）。**

本记录对应 [reconstruction-tasks.md](../reconstruction-tasks.md) 的 ND14。目标是在 ND11 草稿模型与
ND12/ND13 composer 之上，补齐附件这一独立 owner：采集（文件选择、拖入、粘贴）、状态机（等待会话/
排队/上传/提交/就绪/失败）、移除/重试/取消、发送门禁、会话已接管附件的恢复，以及与 Host 的
begin/chunk/commit/abort 事务边界。

## 1. 取证结论

| 事实 | 证据 |
| --- | --- |
| 附件最多 8 个；超出时忽略超出部分并提示，不是静默丢弃 | `packages/ui/src/lib/chatAttachments.ts` `MAX_CHAT_ATTACHMENTS` |
| 桌面上有真实本地路径的图片/视频/PDF/普通文件优先零拷贝，只传路径，不读 base64 | 同上 `serializeChatComposerAttachment` |
| 内联图片上限 20MiB；内联视频上限 `min(VIDEO_INPUT_MAX_BYTES=30MiB, attachmentMaxBytes=20MiB)`；内联 PDF 上限 `attachmentMaxBytes=20MiB` | 同上、`packages/shared/src/zcode-protocol-v4/core.ts` |
| 无路径文本超过 64KiB 截断并注明；长文本粘贴阈值 15KiB 转临时文件附件 | 同上 `INLINE_TEXT_ATTACHMENT_MAX_CHARS`、`shouldCreateClipboardTextAttachment` |
| Excel 剪贴板同时带文本/HTML/PNG 时，有表格证据（制表符或 Excel HTML 标记）应让文本获胜 | `packages/ui/src/lib/chatAttachmentMetadata.ts` `shouldPreferSpreadsheetClipboardText` |
| 上传采用 begin/chunk/commit/abort；分片编码 384KiB（可被 3 整除）；整文件上限 20MiB；每片解码后上限 512KiB | `packages/ui/src/v4/attachmentUploadTransaction.ts`、`core.ts` |
| begin 返回 `committed` 表示服务端已完整持有（幂等命中），直接使用其 ref | 同上 |
| 上传状态分为 waitingSession/queued/uploading/committing/ready/failed；本地零拷贝直接 ready | `packages/ui/src/store/composerAttachmentUploadStore.ts` |
| composer 拥有的附件才进入上传/暂存生命周期；session-owned 是从权威队列撤回的既有 ref，不能二次 upload/adopt/cleanup | 同上 `referenceOwnership` |
| 传输层瞬时错误自动重试一次（500ms）；结构性错误（超限、缺内容、权限、远端未物化）不重试 | `useComposerAttachments.ts` |
| runtime 换代时在途上传作废并降回 waitingSession，staged 内容清理；换代重传有独立上限 | 同上 |
| 删除/清空/发送成功分别走 abort/cleanup/adopt；发送失败仍由草稿持有附件 | 同上 |
| 发送前二次门禁：任一附件未 ready 或没有 ref 就拒绝发送 | 同上 `prepareForSend` |
| 已发送附件预览用 `v4AttachmentReadParams`：offset/limit 有界，ref 必须由 CLI 对当前 session projection 再授权 | `packages/shared/src/zcode-protocol-v4/transport.ts` |
| 原生已有 `Dialog.Open` 文件选择、元素级 `DroppedFiles`/`FileDragOver`、剪贴板 FileList/PNG 读取 | MyGo v0.10.0 `dialog.go`、`ui/drop.go`、`clipboard.go`、`transfer/data.go` |

## 2. 范围

### 本轮交付

- 附件纯合同（contracts）：
  - `ComposerAttachment`：id/filename/mime/sizeBytes/localPath/sourceKind/lineCount/charCount，字段长度上限。
  - MIME 推断、PDF 归一、`kind`（image/video/pdf/file）判定、文本类判定。
  - 附件数量、单文件大小、内联上限、长文本阈值、Excel 剪贴板优先规则、剪贴板临时文件名。
  - 序列化计划：有本地路径时零拷贝；无路径时按 image/video/pdf/file 决定内联 base64 / textContent /
    无内容可发；超 limit 返回结构化错误码而不是静默截断。
  - `AttachmentRef` 与上传事务参数/结果、uploadId/checksum/分片/总字节校验、`decodedBase64ByteLength`
    与分片切分（384KiB，末片无 padding 要求）。
  - 已发送附件 read 参数校验：offset/limit、target/attachmentIndex 成对、`nextOffset ≤ totalBytes`。
- 上传事务（app）：
  - `AttachmentUploader` 端口：begin/chunk/commit/abort/adopt/cancel；transport 以 `zcode-agent`
    的 `attachmentBeginV4` 等方法实现。
  - 读文件 → SHA-256 → begin → 从 `nextChunkIndex` 续传 → commit；失败/取消自动 abort；
    `invalidServerProgress` 严格拒绝。
  - 进度按已上传字节单调递增，commit 阶段单独标记。
- 附件控制器（app）：
  - 以 `DraftScope`（workspace identity + session）为隔离 key 的唯一 owner；每 scope 最多 8 项。
  - 本地路径附件立即 ready（零拷贝 ref=path）；无路径附件按 target.sessionId 决定 queued/waitingSession。
  - 队列并发 2；失败一次自动重试；结构性错误直接 failed；retry/remove/clear 取消在途并 abort/cleanup。
  - `PrepareForSend` 二次门禁；`AdoptSent` 只在 send accepted 后移交；`RestoreSessionOwned` 恢复
    权威队列撤回的 ready ref，且不触发上传/adopt。
  - runtime 换代：composer-owned 在途项作废、清理 staged、降回 waitingSession；session-owned 与
    failed 项不动。
- composer 界面（ui）：
  - `+` 同排的“附件”入口打开原生多选文件框；选择后按顺序加入。
  - 草稿区作为文件拖放目标：`DroppedFiles` 加入附件，`FileDragOver` 显示拖放提示。
  - 粘贴：Ctrl/Cmd+V 时优先读剪贴板文件与 PNG；表格文本优先保留文本；长文本写临时 `.txt` 附件；
    其余交回编辑器正常插入。
  - chip 显示 filename、大小、状态（等待会话/上传中/就绪/失败）；提供单项移除与失败重试；
    失败原因直接展示。
  - 发送门禁：附件未就绪时 Enter 不发送，保留草稿并提示；就绪时把 refs 交给提交端口（ND15 接线）。
- 装配（cmd）：
  - 用 Host 连接构造 `AttachmentClient`，用隔离用户数据根构造临时文件端口，注入 View。
  - window 退出时 `AttachmentController.Close()` 取消在途操作。

### 延期登记

- 真实会话创建/发送/队列/审批：ND15。本轮 `SubmitDraft` 仍非必需，附件 refs 通过
  `PrepareForSend` 暴露给 ND15；Root→session 的附件归属转移随 ND15。
- 远端 workspace 的暂存/adopt/cleanup 真实链路：ND45。本轮端口与状态位就绪；远端 scope 由
  `workspaceIdentity` + `remoteSessionId` 成对标识，缺 `sessionId` 时停在 waitingSession。
- 已发送附件的预览 UI（图片/视频/PDF 阅读器与进度）：ND17/ND24–ND26。本轮只交付 read 合同与
  transport 方法。
- 浮动 chip 详情、图片缩略图、拖放高亮动画与多选文件过滤 UI：随 ND23 视觉抛光。
- 白板导出为 PNG 附件：ND29/ND30。
- 结构化剪贴板（引用元数据）往返：ND23。

## 3. 所有者与事件顺序

```mermaid
flowchart LR
  Picker["platform.Dialog.Open<br/>文件选择"]
  Drop["ui.DroppedFiles<br/>拖入"]
  Paste["Clipboard<br/>文件/PNG/长文本"]
  Ctl["app.AttachmentController<br/>每 scope 唯一 owner"]
  Files["ports.AttachmentFiles<br/>读取/临时文件"]
  Up["ports.AttachmentUploader<br/>begin/chunk/commit/abort"]
  Host["zcode-agent<br/>attachment*V4"]
  UI["workbench chips/门禁"]

  Picker --> Ctl
  Drop --> Ctl
  Paste --> Ctl
  Ctl --> Files
  Ctl --> Up
  Up --> Host
  Ctl --> UI
  UI -->|移除/重试| Ctl
```

```mermaid
sequenceDiagram
  participant U as 用户
  participant V as workbench.View
  participant C as AttachmentController
  participant F as AttachmentFiles
  participant A as AttachmentUploader

  U->>V: 选择/拖入/粘贴
  V->>C: AddPaths(scope, paths, source)
  alt 有 localPath
    C->>C: ready，ref=localPath（零拷贝）
  else 无路径
    alt scope 有 sessionId
      C->>C: queued
      C->>F: ReadFile
      C->>A: Begin(checksum,totalChunks)
      loop nextChunkIndex..totalChunks
        C->>A: Chunk(index, base64)
      end
      C->>A: Commit
      C->>C: ready + ref
    else 无 sessionId
      C->>C: waitingSession
    end
  end
  C-->>V: notify → 下一帧快照
  U->>V: Enter
  V->>C: PrepareForSend
  alt 任一未 ready
    C-->>V: 拒绝，保留草稿
  else 全部 ready
    C-->>V: refs
    V->>V: SubmitDraft（ND15）
    V->>C: AdoptSent(ids)
  end
```

规则：

- `AttachmentController` 是附件状态的唯一所有者；UI 只读快照并调用动作。
- 身份 key 复用 `DraftScope.Key()`（workspace identity + session）；同路径不同 identity 不共享队列/状态。
- 本地零拷贝是桌面主路径：有 `localPath` 时不再读取文件内容，不进入上传队列。
- 只有 composer-owned 附件接受 abort/cleanup/retry；session-owned 只展示与发送。
- `PrepareForSend` 是发送前的二次门禁；发送失败不得提前 adopt。
- 关闭/切换 scope/移除附件必须取消在途上传并 abort 已 begin 的事务；不能留下读取或临时 buffer。

## 4. 分层与文件

| 层 | 文件 | 职责 |
| --- | --- | --- |
| contracts | `prompt_attachment.go` | 附件模型、MIME/kind、数量与大小规则、剪贴板规则、序列化计划 |
| contracts | `attachment_transaction.go` | AttachmentRef、上传/读取参数与校验、base64/分片/checksum |
| ports | `attachment.go` | `AttachmentUploader`、`AttachmentFiles` 端口 |
| app | `attachment.go` | `AttachmentController` 状态机、队列、门禁、恢复与 runtime 失效 |
| app | `attachment_upload.go` | 读文件→checksum→begin/chunk/commit/abort 事务执行器 |
| transport | `attachment_client.go` | `zcode-agent` V4 attachment 方法映射与错误包装 |
| platform | `attachment_files.go` | 读取/stat 与隔离根下临时文本/图片文件 |
| ui | `workbench/attachment.go` | 附件入口、chip、拖放、粘贴路由与发送门禁 |
| ui | `workbench/draft.go` / `view.go` | composer 接线与 Deps |
| cmd | `workbench.go` / `main.go` | 控制器装配与退出关闭 |

## 5. 验收

| 场景 | 期望 |
| --- | --- |
| 文件选择 | 多选按顺序加入；超过 8 个只加入剩余槽位并提示 |
| 拖入 | 草稿区接收 `DroppedFiles`；拖拽悬停显示提示并吞掉文本插入 |
| 粘贴文件 | 剪贴板有文件时加入附件并阻止文本粘贴 |
| 粘贴图片 | 剪贴板只有 PNG 时写临时图片附件并加入 |
| 粘贴长文本 | ≥15KiB 文本写临时 `.txt` 附件；<15KiB 正常插入 |
| Excel 文本 | 文本含制表符或 HTML 有表格标记时不转附件，按文本插入 |
| 零拷贝 | 本地路径附件立即 ready，ref 为绝对路径，不调用 uploader |
| 无会话 | 无路径附件停在 waitingSession；会话可用后自动入队 |
| 上传事务 | begin 返回 committed 直接完成；分片从 nextChunkIndex 续传；进度单调 |
| 分片失败/取消 | 自动 abort；remove/close 后无在途读取与临时 buffer |
| 重试 | 瞬时失败自动重试一次；永久失败需用户显式 retry |
| 超限 | 单文件超过上限直接 failed 并给出原因；不读完整文件 |
| 发送门禁 | 任一附件未 ready 时 Enter 拒绝发送并保留草稿 |
| adopt | 只有 send accepted 后 adopt；失败不清空 composer 附件 |
| 恢复 | session-owned refs 恢复为 ready/adopted，不二次上传/adopt |
| 换代 | 在途 composer 附件降回 waitingSession，staged 清理；session-owned 不动 |
| 身份隔离 | 同路径不同 identity 的附件列表、上传队列互不影响 |
| read 合同 | offset/limit/target 组合与 nextOffset/totalBytes 边界严格校验 |

## 6. 验证命令

```bash
pnpm native:test
pnpm native:vet
pnpm native:fmt-check
pnpm architecture:check --changed
pnpm typecheck
pnpm lint
```

## 7. 验证结果（2026-12-01）

- `pnpm native:test`：contracts/app/platform/transport/ui/workbench 全部通过。新增覆盖：
  - `contracts/prompt_attachment_test.go`：MIME 推断与 PDF 归一、attachment kind、零拷贝/内联/超限/
    丢弃计划、剪贴板阈值、Excel 文本优先、行数与临时文件名、文本截断、附件字段校验。
  - `contracts/attachment_transaction_test.go`：严格 base64 解码长度与非法字符、384KiB 分片计数/切分、
    SHA-256 checksum、begin 的 zero-byte/分片一致/MIME/文件名/限额校验、begin 结果 discriminated
    union、chunk 解码上限、read 的 offset/limit 与 target/attachmentIndex 成对约束、read 结果
    mediaType/totalBytes/nextOffset 边界。
  - `app/attachment_test.go`：本地路径零拷贝 ready、8 项上限、同路径不同 identity 隔离、移除/清空、
    剪贴板文本/图片落盘、session-owned 恢复、Root→session 提升后上传、永久失败分类与显式重试、
    瞬时失败自动重试一次、runtime 换代降回 waitingSession 且不动零拷贝、发送门禁阻止未就绪。
  - `app/attachment_upload_test.go`：begin 已 committed 幂等命中、从 nextChunkIndex 续传、分片失败
    abort、非法服务端进度 abort、超限拒绝、checksum 与 totalChunks 对账。
  - `transport/attachment_client_test.go`：`zcode-agent` 的 begin/chunk/commit/abort/read 方法映射、
    workspace/session/uploadId 参数、非法参数不发起调用、连接错误传播。
  - `platform/attachment_files_test.go`：隔离根下临时文件写入/读取、临时前缀清洗与空根拒绝。
  - `ui/workbench/attachment_test.go`：附件 chip 显示/移除、未就绪时 Enter 拒绝发送并提示、
    Ctrl/Cmd+V 剪贴板文件接管、文件拖入草稿区。
- `pnpm native:vet`、`pnpm native:fmt-check`：通过（gofmt: OK）。
- `pnpm architecture:check --changed`：0 violations；新增文件均在 400 行内
  （`prompt_attachment.go` 380、`attachment_transaction.go` 383、`app/attachment.go` 330、
  `app/attachment_upload.go` 377、`app/attachment_ops.go` 199、`app/attachment_scope.go` 198、
  `transport/attachment_client.go` 158、`ui/workbench/attachment.go` 244）。
- `pnpm typecheck`：通过；`pnpm lint`：0 errors，69 warnings（与既有基线一致）。
- 语义修正：`AttachmentTarget.Remote` 只以 `remoteSessionId` 为远端标记；`workspaceIdentity` 在本地
  也用于身份隔离，不能单独把本地 workspace 判成远端，否则本地附件会永远停在 waitingSession。
  远端 scope 仍由 `DraftScope.Validate` 保证 identity + remoteSessionId 成对出现。
- 已交付：附件采集（文件选择/拖入/剪贴板文件与 PNG/长文本）、零拷贝与 V4 begin/chunk/commit/abort
  事务、读取 range 合同、每 scope 唯一 owner 状态机、并发与自动重试、移除/清空/取消/重试、发送门禁、
  session-owned 恢复、scope 转移、runtime 换代、composer chip 与退出关闭。
- 未交付：真实会话创建/发送/队列/审批（ND15）；远端暂存/adopt/cleanup（ND45）；已发送附件预览 UI
  （ND17/ND24–ND26）；白板导出 PNG（ND29/ND30）；浮动 chip 视觉与结构化剪贴板（ND23）。
