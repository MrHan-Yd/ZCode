import assert from "node:assert/strict";
import test from "node:test";
import {
  ProjectionFreshnessGuard,
  createSelectionUpdateQueue,
} from "../src/api-doc-share/docShareConcurrency.js";

test("ProjectionFreshnessGuard rejects stale read that resolves after a newer mutation", () => {
  const guard = new ProjectionFreshnessGuard();
  const slowRead = guard.beginRead();
  const writeVersion = guard.beginMutation();
  assert.equal(guard.shouldApplyMutation(writeVersion), true);
  // 慢读在写入完成后才返回，不应覆盖新勾选。
  assert.equal(slowRead.shouldApply(), false);

  const freshRead = guard.beginRead();
  assert.equal(freshRead.shouldApply(), true);
});

test("ProjectionFreshnessGuard keeps latest read and rejects out-of-order mutation versions", () => {
  const guard = new ProjectionFreshnessGuard();
  const r1 = guard.beginRead();
  const r2 = guard.beginRead();
  assert.equal(r1.shouldApply(), false);
  assert.equal(r2.shouldApply(), true);

  const v1 = guard.beginMutation();
  const v2 = guard.beginMutation();
  assert.equal(guard.shouldApplyMutation(v2), true);
  assert.equal(guard.shouldApplyMutation(v1), false);
});

test("createSelectionUpdateQueue preserves rapid consecutive toggles on top of prior commits", async () => {
  const commits: string[][] = [];
  let committed = ["base.md"];
  const queue = createSelectionUpdateQueue(async (_projectKey, next) => {
    // 模拟落盘耗时，强制后续任务在队列里等待。
    await new Promise((resolveWait) => setTimeout(resolveWait, 5));
    committed = [...next];
    commits.push([...next]);
    return committed;
  });

  const toggle = (path: string, select: boolean) => (prev: string[]) => {
    const set = new Set(prev);
    if (select) set.add(path);
    else set.delete(path);
    return [...set];
  };

  // 模拟用户几乎同时点击三个操作：加 a、加 b、取消 base。
  const p1 = queue.enqueue("p1", committed, toggle("a.md", true));
  const p2 = queue.enqueue("p1", committed, toggle("b.md", true));
  const p3 = queue.enqueue("p1", committed, toggle("base.md", false));
  await Promise.all([p1, p2, p3]);

  assert.deepEqual(committed, ["a.md", "b.md"]);
  assert.deepEqual(commits, [
    ["base.md", "a.md"],
    ["base.md", "a.md", "b.md"],
    ["a.md", "b.md"],
  ]);
});

test("createSelectionUpdateQueue isolates a failed write from subsequent toggles", async () => {
  const results: Array<string[] | null> = [
    null, // 第一次写入失败
    ["keep.md", "second.md"], // 第二次成功
  ];
  const calls: string[][] = [];
  const queue = createSelectionUpdateQueue(async (_projectKey, next) => {
    calls.push([...next]);
    return results.shift() ?? null;
  });

  const r1 = await queue.enqueue("p1", ["keep.md"], (prev) => [...prev, "failed.md"]);
  assert.equal(r1, false);
  const r2 = await queue.enqueue("p1", ["keep.md"], (prev) => [...prev, "second.md"]);
  assert.equal(r2, true);
  // 第二次计算时不应包含第一次失败的 failed.md
  assert.deepEqual(calls[1], ["keep.md", "second.md"]);
});

test("enqueueAuthoritative shares single queue so ignore-dir server result resets cache for next selection", async () => {
  let persisted = ["a.md", "b.md"];
  const queue = createSelectionUpdateQueue(async (_key, next) => {
    persisted = [...next];
    return persisted;
  });
  const toggle = (path: string, select: boolean) => (prev: string[]) => {
    const set = new Set(prev);
    if (select) set.add(path);
    else set.delete(path);
    return [...set];
  };

  // 先排入加 c.md，再排入忽略目录导致 a.md 被服务端取消（返回 ["b.md", "c.md"]），再排入加 d.md
  const p1 = queue.enqueue("p1", persisted, toggle("c.md", true));
  const pAuth = queue.enqueueAuthoritative("p1", persisted, async () => {
    persisted = persisted.filter((p) => p !== "a.md");
    return [...persisted];
  });
  const p2 = queue.enqueue("p1", persisted, toggle("d.md", true));
  await Promise.all([p1, pAuth, p2]);
  assert.deepEqual(persisted, ["b.md", "c.md", "d.md"]);
});
