import assert from "node:assert/strict";
import test from "node:test";
import { isSqliteBusyError, withSqliteBusyRetry } from "../src/storage/session-store/busy-retry.js";

function sqliteBusyError(): Error {
  return Object.assign(new Error("database is locked"), { errcode: 5, code: "ERR_SQLITE_ERROR" });
}

test("SQLITE_BUSY 主码与扩展码都识别为可重试", () => {
  assert.equal(isSqliteBusyError(sqliteBusyError()), true);
  // 5 | (1 << 8)：SQLITE_BUSY_SNAPSHOT 等扩展码按低 8 位归一。
  assert.equal(
    isSqliteBusyError(Object.assign(new Error("busy"), { errcode: 5 | (1 << 8) })),
    true,
  );
  assert.equal(isSqliteBusyError(Object.assign(new Error("constraint"), { errcode: 19 })), false);
  assert.equal(isSqliteBusyError(new Error("database is locked")), false);
});

test("第一次 busy、第二次成功时不把错误抛给调用方", async () => {
  let attempts = 0;
  const result = await withSqliteBusyRetry(
    () => {
      attempts += 1;
      if (attempts === 1) throw sqliteBusyError();
      return "ok";
    },
    { initialDelayMs: 1, maxDelayMs: 2 },
  );

  assert.equal(result, "ok");
  assert.equal(attempts, 2);
});

test("非 busy 错误立即抛出且不重试", async () => {
  let attempts = 0;
  const constraint = Object.assign(new Error("constraint"), { errcode: 19 });

  await assert.rejects(
    withSqliteBusyRetry(
      () => {
        attempts += 1;
        throw constraint;
      },
      { initialDelayMs: 1 },
    ),
    (error) => error === constraint,
  );
  assert.equal(attempts, 1);
});

test("预算耗尽后抛出原始 busy 错误", async () => {
  let attempts = 0;
  const busy = sqliteBusyError();

  await assert.rejects(
    withSqliteBusyRetry(
      () => {
        attempts += 1;
        throw busy;
      },
      { initialDelayMs: 1, maxDelayMs: 2, timeoutMs: 10 },
    ),
    (error) => error === busy,
  );
  assert.ok(attempts > 1);
});
