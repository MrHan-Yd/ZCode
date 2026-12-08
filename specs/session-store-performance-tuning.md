# Session 库大库性能调优（不删数据）

## 背景

2026-12-08 排查确认 session 库 `~/.zcode/cli/db/db.sqlite` ≈ 3.27GB（1807 会话 / 13.85 万消息 /
53.4 万 part，数据从 2026-06-15 累积至今），`freelist_count=0`，属于真实历史数据而非碎片。
用户明确要求**不清理数据**，只做工程优化。

现状是 SQLite 默认连接配置直接用于大库：

| PRAGMA | 现状 | 默认值含义 |
| --- | --- | --- |
| `cache_size` | `-2000` ≈ 2MB | 页缓存极小，3.27GB B 树随机读频繁回表 |
| `mmap_size` | `0` | 关闭内存映射，每次读走系统调用 |
| `synchronous` | `2` (FULL) | 每次提交 fsync，慢盘上拉长写锁持有时间 |
| `temp_store` | `0` (默认) | 排序/临时表可能落磁盘 |

写入侧还有两处放大：

1. `part` 表有 4 个索引，其中 `part_session_idx(session_id)` 是
   `part_session_message_sequence_idx(session_id, message_id, sequence)` 的前缀，
   `part_message_id_id_idx(message_id, id)` 被 `part_message_sequence_idx(message_id, sequence, ...)`
   覆盖；每次 part 插入/更新都要多维护两个索引。
2. `saveMessage` / `savePart` 每次都调用 `touchSession` 更新同一行 session，turn 内高频写会
   反复重写同一个热点页并产生额外 WAL 帧。

## 产品规则

1. **不删除、不改写用户历史**：本次只调整连接参数与索引结构，不清理会话、消息或 part，不跑 VACUUM。
2. **连接参数按库规模设置**（`applySessionStoreConnectionPragmas`）：
   - `cache_size = -32768`（32MB 页缓存，默认 2MB 的 16 倍）；
   - `mmap_size = 134217728`（128MB 只读映射，减少大 B 树随机读系统调用）；
   - `synchronous = NORMAL`（WAL 下标准配置；断电最多丢最后一个事务，库保持一致）；
   - `temp_store = MEMORY`。
   参数在打开连接后、迁移前生效；每个 Agent 进程各自持有。
3. **索引去重**（迁移 `0025_part_index_cleanup`）：删除两个被覆盖的 part 索引，只释放索引页，
   不改表数据。外键级联仍可使用剩余索引的前缀列。
4. **session touch 节流**：同一 session 的 `time_updated` 最多每 1s 前推一次；turn 内批量 part
   写入不再逐条重写 session 行。会话列表排序最多滞后 1s，属于可接受的展示精度。
5. **失败语义不变**：连接参数设置失败按打开失败处理；索引迁移失败按既有迁移失败处理，
   不进入业务连接。`SQLITE_BUSY` 重试仍由 `withSqliteBusyRetry` 负责。

## 状态所有者

- **连接参数**：每个 `SqliteSessionStore` 自己的 `DatabaseSync` 连接，互不共享。
- **索引结构**：`schema_migration` 账本；只追加迁移，不改历史迁移。
- **`time_updated`**：`session` 行仍是唯一事实，`touchSession` 是唯一写入口。
- **用户数据**：不改写；本方案不产生数据迁移。

## 验收场景

1. 新连接打开后：`cache_size=-32768`、`synchronous=1`、`temp_store=2`；文件库 `mmap_size>0`。
2. 已迁移库启动后：`part_session_idx` 与 `part_message_id_id_idx` 不存在，其余索引保留。
3. `messages()` / `tailMessages()` / `messageWithParts()` 的查询计划仍命中剩余索引，不出现
   对 `part` 的全表扫描。
4. 同一 session 在 1s 内多次 `touchSession`：`time_updated` 只前进一次；超过 1s 后再前进。
5. `purgeSession` 级联删除仍正确（外键级联可用剩余索引前缀列）。
6. 既有存储、恢复、性能测试全部通过；不产生数据删除或改写。

## 验证

- `pnpm typecheck`
- `pnpm lint`
- `pnpm architecture:check --changed`
- `node --import tsx --test apps/zcode-cli/packages/adapters/test/sessionStorePerformanceTuning.test.ts`
- 既有 `sessionPurge` / `lastAssistantMessage` / `tailMessages` / `sessionPerformance` 回归
