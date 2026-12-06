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

## 验证

- `pnpm typecheck`
- `pnpm lint`
- `node --import tsx --test packages/services/test/storageStartupGate.test.ts`
- `node --import tsx --test packages/services/test/storageStartupRetirement.test.ts`
- `pnpm architecture:check --changed`
