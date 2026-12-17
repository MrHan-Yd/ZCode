# 会话打开性能护栏（Performance Guards）

## 背景

对历史会话冷开、会话统计轮询和宽屏时间线计算进行性能排查后，确认三类会放大等待或拖累渲染的问题：

1. 会话统计 RPC 走普通业务请求超时语义；统计查询超时会触发整个工作区 Agent 的回收，影响无关会话。
2. 首帧订阅在 ACK 后如果没有收到任何初始帧/快照，界面会一直停留在骨架屏，没有独立的活性期限。
3. 未开启会话分享时，`SessionPane` 仍会构建分享专用的问题导航与 render units。
4. 冷开时全量 transcript 用同步 `DatabaseSync` 读取会阻塞 CLI 事件循环，尾部预览和订阅恢复无法真正并行。
5. 任务列表查询缓存和工具展开状态缓存没有条目上限，跨会话使用会持续累积 key。

本规格只处理这些已确认的护栏与无效计算，不改变权威冷恢复链路、协议快照契约、分支语义或用户历史。

## 产品规则

### 1. 统计查询不参与 Agent 故障回收

- `session/performance` 与 `session/performanceBatch` 使用协议客户端的 `lifecycle: "observation"` 语义，并使用独立的短超时（5 秒）。
- 观测请求超时只让本次统计请求失败，**不得触发 process manager 的请求超时回收**，不得停止或重启聊天 Agent。
- 统计查询失败时 UI 保留上一次成功读数；轮询不重叠，下一次请求在本次请求结束（成功或失败）后再排期。
- 取消/卸载后迟到的响应必须丢弃，不得回写到新的 `sessionId` 或新的 service 实例。
- 真正的聊天业务请求仍沿用原有 operation 超时与故障回收保护；不能用本次改动削弱健康 Agent 的独立健康判定。

### 2. 首帧等待有界恢复

- 会话订阅 ACK 成功且本地没有 snapshot 时，若在 `INITIAL_FRAME_WAIT_TIMEOUT_MS`（10 秒）内没有收到任何满足条件的首帧（initial/recovery 帧或有效快照），进入一次有界的同订阅恢复（same-sub recovery，force snapshot）。
- 自动恢复最多发起一次；恢复后若仍无快照，在第二个 10 秒期限内进入明确的 `error` 状态，`lastError = "fault.subscription.initialFrameTimedOut"`，复用现有订阅错误面板和“重新连接”入口。
- 首帧 / 恢复快照到达时立即取消计时器并重置恢复计数。切换会话、重连、runtime unavailable/restart、assembly fault 或 `close()` 时必须清理计时器与 `awaitingInitial` 状态，旧代际的迟到结果不得改变当前状态。
- 该恢复只重新建立/修复只读订阅，不重新发送任何用户命令，不伪造 snapshot，不把非权威尾部预览当作恢复完成，也不改变 `CommandInbox` 的串行准入语义。
- 该超时是活性保护，不承诺缩短数据库读取或运行时恢复耗时；原有分段耗时遥测字段保持兼容，超时/恢复会写入诊断日志。

### 3. 未开启分享时跳过分享专用计算

- 仅当当前会话处于部分分享（`shareActive`）时，`SessionPane` 才构建分享用的问题导航与 render units。
- 未开启分享时返回空集合，且不调用分享专用的增量 builder，避免改变其缓存基线。
- 正常时间线、分享开启后的选择/发布行为与既有语义不变；不修改分享协议和持久化。

### 4. 只读读取工作线程与尾部预览旁路

- `SqliteSessionStore.messages()` 与 `tailMessages()` 优先在独立只读工作线程内用独立只读数据库连接执行相同 SQL 与排序；主线程只做行到协议的同一套解码，避免同步大查询阻塞 CLI 事件循环。
- 工作线程按需懒创建、空闲自动退出；`SessionStore.close()` 必须释放全部工作线程与连接。工作线程不可用或只读连接失败时回退原同步 repository 路径，保持功能可用。
- 排序、NULL sequence 语义、返回行顺序和消息/part 解码结果必须与同步 repository 完全一致；不改变数据库 schema 或用户历史。
- CLI 协议传输中 `v4/conversation/tailPreview` 作为只读旁路请求，可越过正在等待的订阅/恢复请求；停止/取消请求的既有旁路规则不变。
- 尾部预览仍由独立只读查询产生，不是权威快照、不接受命令、在 snapshot 到达时整体卸载；旧版 CLI 或失败继续回退骨架。

### 5. 跨会话派生缓存有界

- 任务列表查询缓存按 `MAX_TASK_QUERY_CACHE_ENTRIES`（32）保留最近写入的有限 key，超出时优先淘汰旧 key，本次写入 key 至少保留；未超限保持原对象引用。
- 工具展开状态缓存按 `MAX_TOOL_LAYOUT_OPEN_STATES`（512）保留最近写入的 toolId，避免跨会话累积无限字符串 key。
- 缓存淘汰只影响性能，下一次读取可重新填充；不能丢失服务端权威任务事实、持久化状态或当前展开的必要行为。

## 状态所有者

- **统计请求语义与超时**：`ZCodeAgentService` 的统计方法调用 `ZCodeProtocolClient.request` 时注入 observation 生命周期与短超时；超时事件 emitter 仍只由非观测请求触发。
- **首帧活性计时器**：`ConversationProjectionStore` 持有 `initialFrameDeadline` 和单次恢复计数，随订阅代际/生命周期清理；不属于 snapshot 事实，不持久化。
- **只读工作线程**：每个 `SqliteSessionStore` 持有按需创建的只读线程；线程只读 `db.sqlite` 并通过消息返回原始行，写入仍只走主连接与既有事务/repository；不持久化派生状态。
- **跨会话派生缓存**：`taskQueryCacheStore` 与 `toolLayoutOpenState` 分别拥有自己的有界 UI 派生缓存，不改变任务/会话持久事实。
- **分享派生数据**：`SessionPane` 仅消费当前投影的派生结果；分享 builder 仍是调用点私有缓存。
- **会话事实**：仍由 CLI 的持久 session store、Runtime 和 `ConversationTopicPublisher` 共同拥有，本次不新增事实源。

## 数据流

```text
统计轮询 → ZCodeAgentService.readSessionPerformance(Batch)
          → ZCodeProtocolClient.request(lifecycle: observation, timeoutMs: 5000)
          → 成功：更新统计显示；失败/超时：保留上一次统计；不触发 Agent 回收

点击会话 → subscribe ACK 且 snapshot=null
        → 启动首帧活性计时器（10s）
        → initial/recovery 快照：清理计时器、正常渲染
        → 10s 无帧：最多一次 same-sub resync（force snapshot）
        → 仍无快照：error.fault.subscription.initialFrameTimedOut（可手点重连）
```

## 验收场景

1. 统计查询在聊天 Agent 中执行超过 5 秒后超时：统计端返回失败/保留旧值，Agent 进程不被回收，后续聊天请求继续可用。
2. 统计轮询在请求未完成前不并发发起第二次；切换/卸载后迟到响应不污染新状态。
3. 订阅 ACK 后 10 秒内无任何首帧：只触发一次同订阅恢复；恢复快照到达后正常进入 live；仍无快照则在有限时间内进入错误面板。
4. 初始帧正常在期限内到达：不触发恢复，计时器不泄漏。
5. 关闭 pane/切换会话/runtime 重启发生在等待期间：旧计时器清理，不向旧 session 写入或触发恢复。
6. 未开启部分分享：宽屏时间线或普通流式更新不触发分享 render units/navigator 构建；开启分享后选择、发布与既有结果一致。
7. 只读工作线程读取结果与同步 repository 对同一库/同一 session 的排序、NULL sequence、parts 归属逐项一致；关闭 store 后没有残留工作线程阻塞进程。
8. 订阅恢复占住普通请求队列时，尾部预览请求仍可先进入处理；工作线程不可用或失败时回退同步路径，结果不变。
9. 任务查询/工具展开缓存超过上限时仅淘汰派生缓存条目，当前新写入条目保留，重新读取可恢复。
10. 桌面连续流与手机可回放链路、workspaceIdentity 隔离和旧 CLI 兼容行为保持不变。

## 验证

- `pnpm typecheck`
- `pnpm lint`
- `pnpm architecture:check --changed`
- 相关测试：`packages/services/test` 的协议客户端超时观测、`packages/ui/test` 的首帧活性计时器与分享派生构建测试，以及既有会话性能/尾部预览回归。
