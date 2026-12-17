import assert from "node:assert/strict";
import test from "node:test";
import {
  MAX_TASK_META_CACHE_ENTRIES,
  MAX_TASK_QUERY_CACHE_ENTRIES,
  MAX_TASK_UNREAD_OVERLAY_ENTRIES,
  trimTaskMetaCacheEntries,
  trimTaskQueryCacheEntries,
  trimTaskUnreadOverlayEntries,
} from "../src/lib/taskQueryCache.js";

test("任务查询缓存超过上限时淘汰旧 key，保留本次写入 key", () => {
  const entries: Record<string, number> = {};
  for (let index = 0; index < MAX_TASK_QUERY_CACHE_ENTRIES + 5; index += 1) {
    entries[`q-${index}`] = index;
  }
  const trimmed = trimTaskQueryCacheEntries(entries, ["q-0"]);
  assert.ok(Object.keys(trimmed).length <= MAX_TASK_QUERY_CACHE_ENTRIES);
  assert.equal(trimmed["q-0"], 0);
  assert.equal(trimmed[`q-${MAX_TASK_QUERY_CACHE_ENTRIES + 4}`], MAX_TASK_QUERY_CACHE_ENTRIES + 4);
});

test("任务查询缓存未超限时保持原引用", () => {
  const entries = { "q-1": 1 };
  assert.equal(trimTaskQueryCacheEntries(entries, ["q-1"]), entries);
});

test("taskMetaByEntityKey 超限时淘汰未引用旧实体，保留活跃引用实体", () => {
  const entries: Record<string, number> = {};
  for (let index = 0; index < MAX_TASK_META_CACHE_ENTRIES + 20; index += 1) {
    entries[`ws::t-${index}`] = index;
  }
  const protectedKeys = new Set(["ws::t-0", "ws::t-1"]);
  const trimmed = trimTaskMetaCacheEntries(entries, protectedKeys);
  assert.equal(Object.keys(trimmed).length, MAX_TASK_META_CACHE_ENTRIES);
  assert.equal(trimmed["ws::t-0"], 0);
  assert.equal(trimmed["ws::t-1"], 1);
  assert.equal(trimmed["ws::t-2"], undefined);
});

test("taskUnreadOverlayByEntityKey 超过上限时淘汰旧项并保留本次写入项", () => {
  const entries: Record<string, number | null> = {};
  for (let index = 0; index < MAX_TASK_UNREAD_OVERLAY_ENTRIES + 10; index += 1) {
    entries[`ws::t-${index}`] = index;
  }
  const trimmed = trimTaskUnreadOverlayEntries(entries, "ws::t-0");
  assert.equal(Object.keys(trimmed).length, MAX_TASK_UNREAD_OVERLAY_ENTRIES);
  assert.equal(trimmed["ws::t-0"], 0);
  assert.equal(trimmed["ws::t-1"], undefined);
});
