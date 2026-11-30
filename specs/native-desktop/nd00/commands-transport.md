# ND00：命令传输账本（订阅、查询、ACK 激活、附件与流控）

## 范围与计数

本文件是 [协议命令账本](commands.md) 的传输补充，审计**不属于** `commandPayloadSchemas` 的 V4 方法和通知。它们不增加 37 个命令 key 的计数，也不建立第二条 accepted 命令队列。方法注册来源是 [transport.ts](../../../packages/shared/src/zcode-protocol-v4/transport.ts) 的 `V4_METHODS`/`V4_NOTIFICATIONS`；CLI 分派在 [server.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol/server.ts)；业务实现在 [v4-gateway.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/v4-gateway.ts) 与 [attachment-upload-registry.ts](../../../apps/zcode-cli/packages/bootstrap/src/zcode-protocol-v4/attachment-upload-registry.ts)；renderer 激活屏障在 [ackActivationBarrier.ts](../../../packages/ui/src/v4/ackActivationBarrier.ts)。

本文件所有 `SC-TPT-*` 场景与 `SC-CMD-*` 一样，本轮**未执行**，状态为 `planned`。源码接线为 `source-reviewed`，不能据此宣称 passed。

## 1. 编码、版本与信任边界

- **JSON-RPC 载体**：V4 RPC 通过现有 JSON-RPC 载体（stdio NDJSON / socket）传输，方法名带 `v4/` 前缀。`v4/command` 与 `v4/commands/query` 是命令面；`v4/conversation/*`、`v4/attachment/*`、`v4/usage/*` 等是查询/传输面。
- **RPC socket 是另一套编码**：[packages/rpc/src/protocol.ts](../../../packages/rpc/src/protocol.ts) 定义 Channel RPC 的二进制 `serialize` 帧（ServiceChannels、request id、params）；它不能与 V4 的 JSON 行或 topic frame 混为一套。附件通道的请求大小校验也基于该字节编码，但方法级 schema 仍是 V4。
- **版本分离**：物理 wire 版本是 `V4_WIRE_PROTOCOL_VERSION = 3`（hello/clientHello）；projection snapshot 使用独立 `protocolVersion: 1`（conversation/sessions-index/workspace-config/controller）。不得把 snapshot 版本写成 wire 版本，或反之。
- **可信注入**：`clientMode`、`connectionId`、`workflowRunDeltas`、`legacyTaskIds`、`workspace` 等由可信 Host 从 attachment/clientHello 注入。面向 UI 的 subscribe 不能自选能否识别增量，也不能自行降级 `desktop-continuous`/`web-remote-replayable`。
- **身份**：`workspaceIdentity?.trim() || workspacePath` 是隔离 key；`workspacePath` 用于路径操作；`remoteSessionId` 贯穿远端 attachment/请求。手机 remote 复用桌面 Host 已有 attachment，不另起 Host/Agent/远程会话；relay/Main 只路由与调度。
- **RPC 结果包装**：subscribe 的公共响应始终严格为 `{ack}`；initial snapshot/resume 由 server 的 request-scoped post-response outbox 在响应行之后作为 owned notification 发出。

## 2. 订阅、ACK 与激活

### 2.1 方法与时序

```text
renderer store
  │ transport.begin(topic) → token（有界 staging 开始）
  ▼
services/Host ──v4/conversation/subscribe──▶ CLI gateway.subscribeReserved
  │                                             │ publisher.subscribeReserved
  │                                             │   → Ack{subscriptionId, mode, logEpoch}
  │                                             │   → reservation(initial snapshot/resume)
  │◀──────────── JSON-RPC response {ack} ───────┘
  │                                             │ post-response outbox 写出 initial frame
  │◀──────────── notification v4/conversation/frame ──────┘
  ▼
store 写入 subscriptionId 后 transport.activate(subscriptionId)
  │ barrier 释放同一 subscriptionId 的暂存帧（按到达顺序）
  ▼
logical assembly → projection apply
```

- **ACK 前通知屏障**：notification（初始 snapshot 或 resume 增量）可能早于 RPC response 到达。renderer transport 用 `createAckActivationBarrier` 按 topic 暂存 physical wire；`bind` 写 subscriptionId，`activate` 后才按 subscriptionId 过滤并投递暂存帧。`activate` 还会解除同 topic 旧 subscription 的 active 归属。
- **有界暂存**：每 topic 最多 1024 帧或 32MiB；单帧超过 32MiB、帧数超限或累计字节超限时，整批清空并设置 `fault.subscription.initialFrameStagingOverflow`，`bind` 时抛错让 subscribe 明确失败。不能通过丢弃头部“维持上限”，那会留下缺片的可激活批次。
- **replacement**：同 topic 新 subscribe 成功 encode 后才 admission；旧的 flush timer 与 route state 在 encode 成功后被清理；失败路径 `rollback` 保留旧 subscription 与 timer。
- **取消/放弃**：`cancel(token)`（subscribe 失败）、`forget(subscriptionId)`（unsubscribe/不再拥有）、`clear()`（runtime/attachment generation invalidation）分别清理 pending 与 active ownership，不能混用。
- **resync**：`v4/conversation/resync` 按 owned `topic + subscriptionId + connectionId` 精确命中；客户端只声明 `base{logEpoch,seq}` 或 `forceSnapshot`；不匹配 → `fault.subscription.notOwned`。same-sub 恢复保持 subscriptionId/profile，物理 encode 失败会原子回滚并恢复旧 flush timer。
- **unsubscribe**：`v4/conversation/unsubscribe` 必须同时命中 topic、subscriptionId、connectionId；裸 subscriptionId 不能跨 topic/connection 删除。conversation 会清对应 flush timer；sessions-index/workspace-config 按各自 publisher 退订。
- **三类 topic**：`conversation/<sessionId>`、`sessions-index/<workspaceId>`、`workspace-config/<workspaceId>` 共用 `v4/conversation/subscribe` 方法但分派到不同 publisher；controller 订阅使用 `v4/controller/subscribe|resync|unsubscribe`。四者都只回 ACK，初始帧走 post-response notification。

### 2.2 连接流控与清理

- `v4/connection/flow` 的 `state` 为 `saturated|drained|closed`：saturated 暂停该 connection 的 flush 并清 timer；drained 恢复 flush；closed 清 flush 并 `attachmentUploads.clearConnection(connectionId)`。流控只按可信 connectionId 隔离，不改变 ingest/publisher 真值。
- server 的 `postResponseOutbox` 在请求错误、request id 复用、connection close/server dispose 时清理；production NDJSON 只有全部 write 成功后才 `commit`，避免半写出后仍保留 initial frame 引用。
- publisher 的 `cleanupSessionRuntime` 会清 flush state、publisher、hydration、ready flight 与附件 staging；`disposeSession` 不清 CommandInbox，`deactivateSession` 才清（见命令账本 G-LIFECYCLE）。

### 2.3 只读 query 与 unknown

- `v4/commands/query`：1..64 个 `{sessionId,commandId}`；`clock:true` 只允许全部 `sessionId=null`，返回固定 unknown 与 `localTtftClock`，不查账本、不建索引。其余查询与 `v4/command` 共用 CommandInbox key gate，找不到返回 `"unknown"`。
- `rowsRange`、`plans`、`fileChanges`、`tailPreview`、`backgroundBashOutput`、`workflowRunEvents`、`workflowRuns`、`orchestrationState`、workflow artifacts/workspace/nodeResult、usage 查询均为只读、无状态、超时重发安全；它们不进入命令 ACK 判别联合，也不新建 accepted queue。`rowsRange` 按 `clientMode` 选择 continuous/replayable 行可见性。

## 3. clientMode 与两种恢复语义

| 维度              | `desktop-continuous`                   | `web-remote-replayable` |
| ----------------- | -------------------------------------- | ----------------------- |
| delivery profile  | `continuous`                           | `replayable`            |
| desktop-only rows | 可见                                   | 过滤                    |
| flush window      | 30ms                                   | 150ms                   |
| stream paths      | text/inputText/output.text/summaryText | 仅 text                 |
| stream output cap | 256KiB                                 | 0                       |
| tool progress     | 关闭                                   | 开启                    |
| 典型链路          | 桌面窗口持续连接                       | 手机/断线恢复           |
| 行查询过滤        | `continuous`                           | `replayable`            |

- 两者由可信宿主上下文决定，不能由某次 subscribe 自选；`workflowRunDeltas` 同理来自 clientHello 能力位，缺席按旧消费者处理（整键 patch + 旧界裁剪）。
- 二者共享同一业务 owner、同一 CommandInbox 与同一权威 snapshot；区别只在投递/恢复策略与可见性，不产生第二份权威状态。
- 客户端重连先经 resync/forceSnapshot 对齐 `logEpoch/seq`，恢复正确 scope 后才允许执行命令；旧 subscription、旧 epoch、旧 runtime generation 的帧不能写新 scope。

## 4. 附件：begin/chunk/commit/abort/adopt/read/range

### 4.1 上行事务

- **begin**（`v4/attachment/begin`）：`connectionId`、`uploadId`（`[A-Za-z0-9][A-Za-z0-9._:-]*`，≤128）、`sessionId`、`fileName`（≤255，无 NUL/CR/LF）、`mime`（type/subtype）、`totalBytes` ≤20MiB、`totalChunks` ≤64、`checksum:"sha256:<64 hex>"`。零字节必须零分片。结果 `staging|committed` + `nextChunkIndex`（committed 还带 `ref`）。
- **幂等**：同 `(connectionId,sessionId,uploadId)`、同 metadata 的 begin 返回同一 staging 进度或同一 committed ref；metadata 不同 → `fault.attachment.beginConflict`。staging 并发上限 16；`totalBytes > totalChunks * 512KiB` → `fault.attachment.chunkCountInsufficient`。
- **chunk**（`v4/attachment/chunk`）：`chunkIndex` 从 `nextChunkIndex` 连续；`dataBase64` 解码后 ≤512KiB，base64 必须合法。重复相同分片返回当前进度；不同字节 → `chunkConflict`；跳号 → `chunkGap`；超过声明分片 → `tooManyChunks`；空分片 → `emptyChunk`；超过 totalBytes → `totalBytesExceeded`；全局 staged 超 64MiB → `stagingCapacityExceeded`。上传 TTL 5 分钟，成功 chunk 续期。
- **commit**（`v4/attachment/commit`）：校验分片数、总字节与 sha256；不完整 → `uploadIncomplete`，校验不符 → `checksumMismatch`。同一 upload 的 commit 单飞（`commitPromise`）；已 committed 的重复 commit 返回同一 ref。成功后把完整 bytes 交给 `app.writePromptAttachment(sessionId, {fileName,mime,bytes})`，staged 删除，committed 记录保留 5 分钟。
- **abort**（`v4/attachment/abort`）：若该 upload 正在 commit，await 该 commit 后返回（提交是单向的，不能回滚已提交产物）；否则删除 staged 并归还 stagedBytes。committed 记录不会被 abort 删除。
- **取消与清理**：renderer `uploadAttachmentTransaction` 在 abort signal/失败时调用 `attachmentAbortV4`；`clearConnection`（flow closed）、`clearSession`（session dispose/deactivate）删除对应 staging/committed；gateway 每 ≤30s `pruneExpired`。这些是 TTL/连接/会话清理，不是用定时器掩盖同步失败。
- **UI 进度/重试**：`uploadAttachmentTransaction` 从 `begin.nextChunkIndex` 续传；服务端返回 `nextChunkIndex !== chunkIndex+1` 视为 `fault.attachment.invalidServerProgress`；成功后返回 `{ref}`。请求在 renderer→Host Channel 与 Host→CLI NDJSON 都必须逐请求 ≤1MiB，不能 full-data RPC。

### 4.2 adopt（不是 V4 wire 方法）

- 协议身份是 `AttachmentRef{ref,fileName,mime,bytes,previewRef?}`。`adopt` 只存在于 Desktop 的 [promptAttachmentTransferService.ts](../../../packages/desktop/src/host/promptAttachmentTransferService.ts)：`adopt(operationId)` 把本地 staging record 标记 `adopted` 并删除，避免 composer 清理时删除已归 session 的文件。
- `useComposerAttachments.adoptSentAttachments` 在 `sendText`/`createSession` ACK 成功后按本次提交的附件 id 调用 adopt；adopt 回执失败只 warn，不能把已发送消息恢复到 composer。已由 session 接管的 queue refs 通过 `restoreSessionOwnedAttachments` 以 `adopted:true` 恢复，不再次 upload/adopt。
- 因此“adopt”验收要同时断言：wire 上没有 `v4/attachment/adopt`；Desktop staging record 被删除；session-owned ref 不再产生第二次上传；关闭/撤回未发送附件才走 cleanup。

### 4.3 read/range 与预览

- **attachmentRead**（`v4/attachment/read`）：`sessionId`、`ref`、可选成对的 `target{rowId,entityId}` + `attachmentIndex`、`offset`、`limit` ≤512KiB。必须由当前 session projection 的 userInput row 证明 `ref`/`previewRef` 归属；否则 `fault.attachment.previewRefNotAuthorized`。`offset > totalBytes` → `fault.attachment.previewRangeInvalid`；返回 `dataBase64/mediaType/totalBytes/nextOffset`，`nextOffset=null` 表示结束。只允许 image/video/pdf。
- **conversationAttachmentRead/Stat**（share 预检）：按 userInput row + attachmentIndex 授权；Stat 只返回元数据，上限 `attachmentStatMaxBytes=2GiB`，不读取完整文件；授权失败/文件消失有稳定 share fault code，不能靠错误文本分流。
- **attachmentPreviewSource**：只有 `clientMode === "desktop-continuous"`、媒体为 video 且 Host 具备 local preview 能力时返回 `{kind:"local_path", path, mediaType:"video/*"}`；remote/web 或 PDF 一律 `{kind:"chunked"}`，再走 attachmentRead 分块。不能把远端路径当本地文件。
- **缓存**：已发送附件读取有 `attachmentReadCacheTtlMs=30s`、`attachmentReadCacheMaxBytes` 上限；关闭/清理 session 时同步移除对应 cache。

## 5. 正式验收场景（全部 planned）

### SC-TPT-01 subscribe ACK activation barrier

- Setup: synthetic conversation publisher; server post-response outbox; renderer barrier; force notification to arrive before RPC response.
- Action: call `v4/conversation/subscribe`; hold the response, deliver initial frame first, then bind/activate with the ACK subscriptionId; also exercise replacement and overflow.
- Assertions: frames are staged per topic, delivered only after activate, and in order; replacement releases only the new subscription; overflow clears the whole batch and fails subscribe with `fault.subscription.initialFrameStagingOverflow`; no frame from an old subscription is delivered to the new owner.
- Required evidence: subscribe request/ACK, notification order log, barrier internals, projection result, fault code.
- Status: planned.

### SC-TPT-02 resync and unsubscribe ownership

- Setup: active subscription; wrong topic/connection/subscriptionId; stale base logEpoch/seq; encode failure branch.
- Action: call `v4/conversation/resync` with valid/invalid ownership and forceSnapshot; call `v4/conversation/unsubscribe` with correct and wrong ownership.
- Assertions: resync only hits the owned subscription and keeps the same subscriptionId/profile; `fault.subscription.notOwned` for mismatch; encode failure rolls back and restores the old flush timer; unsubscribe requires all three identities and stops future frames; other connections/subscriptions survive.
- Required evidence: ownership registry, resync ACK, flush timers, frame stream, unsubscribe effect.
- Status: planned.

### SC-TPT-03 desktop-continuous vs web-remote-replayable

- Setup: same synthetic session with desktop-only rows, streaming text/tool progress, and rowsRange pagination.
- Action: subscribe once as `desktop-continuous` and once as `web-remote-replayable`; query rowsRange with each clientMode; include a workflowRun delta capability mismatch.
- Assertions: continuous sees desktop-only rows and 30ms multi-path stream; replayable filters them, streams only text, exposes tool progress, and uses 150ms flush; rowsRange visibility matches; missing workflowRunDeltas falls back to whole-key patches; both converge to the same authoritative projection after resync.
- Required evidence: two subscriptions, delivery profile settings, row visibility, delta shapes, resync convergence.
- Status: planned.

### SC-TPT-04 attachment upload transaction and cleanup

- Setup: synthetic session; valid multi-chunk upload; duplicate begin/chunk; metadata conflict; checksum mismatch; commit in progress; TTL expiry; connection close.
- Action: run begin → chunks → commit; repeat identical operations; inject gap/conflict/incomplete/checksum failures; abort during and after commit; close the connection.
- Assertions: begin/chunk idempotency returns the same progress; all fault codes are exact; commit is single-flight and idempotent; abort cannot undo a committed artifact; staged bytes and records are released by abort/TTL/clearConnection; no full-data RPC occurs.
- Required evidence: request/result traces, registry staged/committed state, artifact bytes and sha256, cleanup counters.
- Status: planned.

### SC-TPT-05 attachment read and range authorization

- Setup: sent image/video/PDF and text attachment rows; wrong session/ref/row/index; offset at/over boundary; remote and desktop previewSource.
- Action: call `v4/attachment/read` with valid and invalid target/index pairs and ranges; call `previewSource` for desktop video, remote video, and PDF.
- Assertions: only projection-authorized refs are readable; ref/index mismatch fails closed; range chunks are bounded and `nextOffset` terminates; media types are restricted; desktop video may return local_path while remote/web/PDF always chunk; no cross-session path read.
- Required evidence: projection rows, authorization result, byte ranges, previewSource results, cache/cleanup.
- Status: planned.

### SC-TPT-06 commands/query unknown and clock probe

- Setup: settled, in-flight, live-pinned, durable transcript/timeline/child/discarded, and truly unknown command keys; session and global keys.
- Action: call `v4/commands/query` with 1/64 keys; call with `clock:true` and null/global keys; call with `clock:true` plus a session key; close/reopen a session.
- Assertions: settled/durable keys resolve to the same ACK; in-flight shares the final; unknown is `"unknown"`; clock probes never query the ledger and reject session keys; results preserve input order; closed-session durable facts still resolve; no second execution is triggered.
- Required evidence: query request/result, ledger sources, in-flight final, clock result, restart behavior.
- Status: planned.

### SC-TPT-07 connection flow saturation and close cleanup

- Setup: active conversation flush; attachment staging on the same connection; saturated/drained/closed transitions.
- Action: send `v4/connection/flow` saturated, drained, and closed; close the server/connection.
- Assertions: saturated pauses and clears flush timers without changing publisher truth; drained flushes pending frames; closed also clears connection attachment staging; post-response outbox is cleared; no frame is delivered on a closed connection.
- Required evidence: flow state transitions, flush timers, attachment registry, outbox lifecycle, delivered frame log.
- Status: planned.

## 6. 证据缺口

- 没有针对 subscribe/resync/unsubscribe、ACK activation barrier、附件事务或 commands/query 的正式协议测试；本轮只做源码核对。
- `ackActivationBarrier` 的 32MiB/1024 帧边界是 UI 常量，Host/CLI 的 physical/logical 限额另有定义；需要跨层 golden vector 证明两套限额不互相掩盖。
- 附件 `abort` 在 commit 进行中会等待提交完成而不是取消提交；验收必须显式覆盖“abort 不能撤销已提交产物”，不能用 timeout 假定已取消。
- `previewSource` 的 local_path 只在 desktop continuous + video + Host 能力齐备时返回；remote/web/PDF 的 chunked 路径需要独立断言。
- `desktop-continuous` 与 `web-remote-replayable` 的同步语义必须分别通过；一个 profile 的通过不能外推到另一个。
- 所有场景仍需实际执行；原生 MyGo、真实手机 remote、relay、跨平台和性能证据由 ND05/ND44/ND45/ND47/ND48 负责。
