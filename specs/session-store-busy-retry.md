# Session Store 写路径 SQLITE_BUSY 重试（Session Store Busy Retry）

## 背景

2026-12-08 用户库 `~/.zcode/cli/db/db.sqlite` ≈ 3.1GB，多个 Agent 进程共享同一个 WAL 库。日志确认：

- `usage.tool.write.failed` / `usage.model.write.failed` 被吞掉，只是噪音；
- `turn.failed` 的 cause 是 `database is locked (ERR_SQLITE_ERROR)`，发生在请求处理中途的 part/prompt 写入；
- 业务连接的 `busy_timeout` 只有 5s（`migration-runner.ts` 在迁移结束后恢复），另一个进程的长事务
  （fork 大批消息、purge + VACUUM、慢盘 fsync）超过 5s 时，当前 turn 直接失败；
- 失败后 assistant 消息/工具结果只写了一半，进一步触发
  [tool-call-pairing-recovery](tool-call-pairing-recovery.md) 描述的悬空 tool call。

## 产品规则

1. **写操作对 SQLITE_BUSY 有界重试**：`SqliteSessionStore` 的全部异步写方法在遇到主错误码
   `SQLITE_BUSY (5)` 时，以 25ms 起步、上限 500ms 的退避重试，总预算 60s；超预算后原样抛出原始错误。
   同步设置写（`saveProjectPermissionMode`）与同步 `workflowJournalStore()` 端口不在本次范围内。
2. **同步等待由 SQLite 负责，进程不额外阻塞**：不修改连接上的 `busy_timeout`；单次尝试的等待仍由
   `DatabaseSync` 完成，重试之间的退避使用 `node:timers/promises` 让出事件循环，避免长时间冻结流式输出。
3. **只重试写**：读操作（`getSession` / `messages` / 查询类）不包裹。WAL 下读不会被写锁阻塞，
   重试只会掩盖真实错误。
4. **事务边界不变**：每个写方法内部仍是原来的「`begin immediate` → 写入 → `commit`」，
   失败时先 `rollback` 再抛出；重试从方法入口完整重放，因此不会复用半截事务。
5. **幂等前提**：被重试的写都是 upsert、按主键覆盖或「先查存在再创建」的幂等路径；
   `purgeSession` 的再次执行是删除空集，不产生额外副作用。
6. **原始错误不被掩盖**：非 BUSY 错误、或超过预算的 BUSY 错误必须原样抛出；日志与上层分类看到的仍是
   `database is locked`，由上层决定 turn 终态。

## 状态所有者

- **重试策略**：`session-store/busy-retry.ts` 的纯函数，不持有连接或事务状态。
- **连接与事务**：`SqliteSessionStore` 唯一持有 `DatabaseSync`；重试包装不改变这一点。
- **turn 终态**：runtime（`turn.ts`）仍是唯一决定成功/失败/取消的组件；存储层只承诺「在预算内继续尝试」。

## 事件顺序

```text
write()
  → attempt 1（SQLite busy_timeout ≤5s）
  → SQLITE_BUSY
  → rollback（若事务已开启）
  → await sleep(25ms) → attempt 2（50ms）→ …（≤500ms，总预算 60s）
  → 成功：返回
  → 超预算：抛原始 SQLITE_BUSY
```

## 验收场景

1. 第一次写返回 SQLITE_BUSY、第二次成功：调用方拿到成功结果，不感知错误。
2. 持续返回 SQLITE_BUSY：到达预算后抛出原始错误，错误对象仍是 `errcode` 主码 5。
3. 返回其他 SQLite 错误（如 `SQLITE_CONSTRAINT`）：不重试，立即抛出。
4. 读方法遇到 BUSY：不重试。
5. 事务写方法（fork / purge / session input）在 BUSY 后重试成功：最终数据只有一份，没有重复行。

## 验证

- `pnpm typecheck`
- `pnpm lint`
- `pnpm architecture:check --changed`
- `node --import tsx --test apps/zcode-cli/packages/adapters/test/sessionStoreBusyRetry.test.ts`
