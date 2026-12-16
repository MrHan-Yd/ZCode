# 存储启动失败后的 runtime 回收（Storage Startup Failure Recovery）

## 背景

桌面端打开历史会话时，`ZCodeProtocolClient` 会用 `ZCodeStorageStartupGate` 等待 CLI 的
`startup/storageState` 首帧，确保迁移完成前不发送业务请求。旧实现给首帧固定 30s 超时，
超时后只把 gate 置为终止态（`SQLite startup failed: startup_status_timeout`），但
`ZCodeAgentProcessManager` 仍把该 `client` 留在 workspace 进程池里。

2026-12-06 的桌面端日志（`D:\ZCode\data\.zcode\v2\logs\2026-12-06.log`）确认了完整链路：

1. 10:39:29 `session/performance` 请求在旧 runtime 上超时，manager 回收旧进程（pid 6280）
   并重新 spawn（10:39:34，pid 36064）。
2. 新 runtime 在 10:40:05 才输出第一帧启动状态，距 spawn 30.8s；gate 已在 10:40:04
   以 `startup_status_timeout` 终止。
3. 失败后 `subscribeConversationV4`、`subscribeSessionsIndexV4` 等请求以 0.1ms 立即失败；
   `isWaiting` 因终止错误恒为 true，空闲回收也不再调度，坏 runtime 一直留到 11:20:35。
4. UI「重新连接」复用的是同一个终止态 client，因此无法恢复。

## 产品规则

1. **首帧超时放宽**：`ZCodeStorageStartupGate` 的首帧超时从 30s 调整为 60s。进程
   spawn 到 CLI 输出首帧包含 Electron-as-Node 冷启动、bundle 解析和磁盘扫描，实测在
   高负载下可超过 30s；60s 仍对真正无响应的 runtime 有界。
2. **终止失败即退休 runtime**：gate 进入 `failed`（`errorCode` 非 `transport_closed`）时，
   `ZCodeAgentProcessManager` 必须立即：
   - 从 `processesByWorkspaceKey` 移除该 managed process；
   - 上报 runtime `unavailable`；
   - 以 `storage-startup-failed` 为终止原因回收进程树。
3. **不改变传输关闭语义**：`transport_closed` 仍由既有 `client.onClose` 路径回收，
   首次回收原因保持 `protocol-close`，避免把进程退出误报成存储失败。
4. **失败快照照常发布**：退休 runtime 前仍通过 `onStorageStartupChanged` 发布 `failed`
   快照，UI 和任务索引同步器可以看到错误码，不需要新增查询接口。
5. **重试单一入口**：手动「重新连接」和任务索引的自动重试继续调用 `getClient`；
   runtime 已退休后该入口自然 spawn 新进程、建立新 gate，不需要新协议方法或持久化标记。
6. **启动中的传输关闭自动重试一次**：`ZCodeStorageStartupGate` 因 transport 在
   ready 前关闭而失败（`ZCodeStorageStartupError` 的 `transport_closed`）时，
   等待中的请求是在 `client.request()` 的 `storageStartup.wait()` 阶段被拒绝的，
   从未写入 transport、更未送达 CLI。V4 命令入口
   （`sendConversationCommandV4`，覆盖 createSession / sendText / 配置命令等）
   遇到该错误时必须重新调用 `getClient` 获取新 runtime，并用同一 envelope
   （同一 commandId）重试一次；第二次仍失败才向调用方失败。只有 gate 在发送前抛出的
   `transport_closed` 允许重试；请求已写入 transport 后的连接关闭
   （`ZCode agent transport closed` / `ZCode Protocol client is disposed`）
   可能已经 admission，严禁自动重试。
7. **终止态 gate 的 client 不复用**：`getClient`、`getExistingClient` 与
   `activeClientsByWorkspaceKey` 的复用检查都必须拒绝 `storageStartup.isFailed`
   的 client，移除其缓存并走既有清理路径重新 spawn，避免 CLI 上报 `transport_closed`
   等失败后复用坏 client 形成持续 0.1ms 的粘滞错误。

## 状态所有者

- **runtime 池与生命周期**：`ZCodeAgentProcessManager` 唯一持有
  `processesByWorkspaceKey`、空闲定时器、清理 Promise 和 runtime generation。
- **单连接的启动事实**：`ZCodeStorageStartupGate` 只描述当前 `ZCodeProtocolClient`
  对应进程的启动状态，不跨连接缓存。
- **UI 失败展示**：renderer 只消费订阅错误，不保存第二份 runtime 状态，也不直接回收进程。

## 事件顺序

```text
CLI spawn
  → client.storageStartup 计时开始（60s）
  → 首帧 startup/storageState(phase=checking)
  → gate ready（清除计时，恢复业务请求）
或
  → 60s 内无首帧
  → gate.fail(startup_status_timeout) → pending wait 全部 reject
  → onDidChange(failed)
  → manager: 移除 client → unavailable → cleanup(storage-startup-failed)
  → 后续 getClient 重新 spawn（新 gate，新 generation）
```

## 验收场景

1. runtime 正常启动：首帧在 60s 内到达，业务请求不被超时打断。
2. 首帧超时：等待中的请求以 `SQLite startup failed: startup_status_timeout` 失败；
   runtime 被移出池并回收；再次订阅会 spawn 新进程，而不是复用终止态 client。
3. CLI 主动上报 `phase=failed`（如 `lock_timeout`）：同样退休 runtime，错误码原样透出。
4. 传输关闭：仍按 `protocol-close` 回收，不产生 `storage-startup-failed` 终止原因。
5. 空闲回收：ready 后无业务请求时仍按既有 `idleTimeoutMs` 回收。
6. 启动中 transport 关闭：等待中的 v4 命令以 `SQLite startup failed: transport_closed`
   失败后自动在新的 runtime 上重试一次并成功；该失败发生在写入 transport 之前，不产生重复命令。
7. 终止态复用防护：CLI 上报 `phase=failed, errorCode=transport_closed` 后，
   下一次 `getClient` 不复用该 client，而是清理并 spawn 新 runtime。

## 验证

- `pnpm typecheck`
- `pnpm lint`
- `node --import tsx --test packages/services/test/storageStartupGate.test.ts`
- `node --import tsx --test packages/services/test/storageStartupRetirement.test.ts`
- `node --import tsx --test packages/services/test/storageStartupRetry.test.ts`
- `pnpm architecture:check --changed`
