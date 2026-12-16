import assert from "node:assert/strict";
import test from "node:test";
import {
  ZCodeStorageStartupError,
  ZCodeStorageStartupGate,
} from "../src/zcode-agent/zcodeStorageStartupGate.js";

function state(overrides: Record<string, unknown> = {}) {
  return {
    schemaVersion: 1,
    attemptId: "attempt-1",
    databaseId: "db-1",
    databaseKind: "session",
    sequence: 1,
    phase: "checking",
    elapsedMs: 0,
    ...overrides,
  };
}

test("required=false 时不等待启动状态", async () => {
  const gate = new ZCodeStorageStartupGate(false);
  assert.equal(gate.isWaiting, false);
  await gate.wait();
  gate.dispose();
});

test("首帧到达后清除首帧超时，ready 解除等待", async () => {
  const gate = new ZCodeStorageStartupGate(true, 20);
  const waiting = gate.wait();
  assert.equal(gate.accept(state()), true);
  await new Promise((resolve) => setTimeout(resolve, 40));
  // 首帧已受理，后续等待不能因首帧计时器再触发 timeout。
  assert.equal(gate.snapshot?.phase, "checking");
  assert.equal(gate.accept(state({ sequence: 2, phase: "ready" })), true);
  await waiting;
  gate.dispose();
});

test("首帧超时后 gate 终止，迟到 ready 不能恢复", async () => {
  const gate = new ZCodeStorageStartupGate(true, 10);
  const waiting = gate.wait();
  await assert.rejects(waiting, /SQLite startup failed: startup_status_timeout/);
  assert.equal(gate.snapshot?.phase, "failed");
  assert.equal(gate.snapshot?.errorCode, "startup_status_timeout");
  // 终止态是终局：之后到达的 ready 帧必须被忽略，避免调用方误以为 runtime 可用。
  assert.equal(gate.accept(state({ sequence: 2, phase: "ready" })), false);
  await assert.rejects(gate.wait(), /SQLite startup failed: startup_status_timeout/);
  gate.dispose();
});

test("CLI 上报 failed 时保留错误码并拒绝等待", async () => {
  const gate = new ZCodeStorageStartupGate(true, 10_000);
  const waiting = gate.wait();
  assert.equal(
    gate.accept(state({ sequence: 2, phase: "failed", errorCode: "lock_timeout" })),
    true,
  );
  await assert.rejects(waiting, /SQLite startup failed: lock_timeout/);
  assert.equal(gate.isFailed, true);
  const error = await waiting.catch((reason: unknown) => reason);
  assert.ok(error instanceof ZCodeStorageStartupError);
  assert.equal(error.errorCode, "lock_timeout");
  gate.dispose();
});

test("启动中 transport 关闭以 transport_closed 终止，且是 ZCodeStorageStartupError", async () => {
  const gate = new ZCodeStorageStartupGate(true, 10_000);
  const waiting = gate.wait();
  gate.dispose();
  assert.equal(gate.isFailed, true);
  await assert.rejects(waiting, (error: unknown) => {
    assert.ok(error instanceof ZCodeStorageStartupError);
    assert.equal(error.errorCode, "transport_closed");
    return true;
  });
  // 终止后迟到的 ready 不能恢复 gate。
  assert.equal(gate.accept(state({ phase: "ready" })), false);
});
