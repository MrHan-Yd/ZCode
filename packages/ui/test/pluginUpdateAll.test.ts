import assert from "node:assert/strict";
import test from "node:test";
import {
  needsPluginUpdate,
  selectVisibleFeaturedItems,
  updatePluginsSerially,
  type StorePluginItem,
} from "../src/settings/pluginStoreListing.js";

function item(id: string, updateStatus: "none" | "update-available" | "version-changed"): StorePluginItem {
  return {
    id,
    name: id,
    marketplace: "zcode-plugins-official",
    installed: true,
    restorable: false,
    orphaned: false,
    installedMeta: {
      id,
      name: id,
      marketplace: "zcode-plugins-official",
      enabled: true,
      scope: "user",
      updateStatus,
    },
  };
}

test("全部更新候选：有更新才需要，正在更新的插件跳过", () => {
  const state = {
    installedPlugins: [
      { id: "a", updateStatus: "update-available" as const },
      { id: "b", updateStatus: "none" as const },
      { id: "c", updateStatus: "version-changed" as const },
    ],
    operationId: "plugin:update:a",
  };
  assert.equal(needsPluginUpdate(state, "a"), false);
  assert.equal(needsPluginUpdate(state, "b"), false);
  assert.equal(needsPluginUpdate(state, "c"), true);
  assert.equal(needsPluginUpdate({ ...state, operationId: null }, "a"), true);
});

test("串行更新：单个失败与抛错不打断后续插件", async () => {
  const calls: string[] = [];
  const result = await updatePluginsSerially(
    ["a", "b", "c", "d"],
    async (id) => {
      calls.push(id);
      if (id === "b") throw new Error("boom");
      return id !== "c";
    },
    { isCurrent: () => true, needsUpdate: (id) => id !== "d" },
  );
  assert.deepEqual(calls, ["a", "b", "c"]);
  assert.deepEqual(result, { succeeded: ["a"], failed: ["b", "c"], aborted: false });
});

test("串行更新：上下文切换立即中止，不再继续写旧目标", async () => {
  let current = true;
  const calls: string[] = [];
  const result = await updatePluginsSerially(
    ["a", "b"],
    async (id) => {
      calls.push(id);
      current = false;
      return true;
    },
    { isCurrent: () => current, needsUpdate: () => true },
  );
  assert.deepEqual(calls, ["a"]);
  assert.deepEqual(result, { succeeded: [], failed: [], aborted: true });
});

test("canUpdatePluginItem 对孤立条目返回 false", async () => {
  const { canUpdatePluginItem } = await import("../src/settings/pluginStoreListing.js");
  assert.equal(canUpdatePluginItem(item("a", "update-available")), true);
  assert.equal(canUpdatePluginItem(item("a", "none")), false);
  assert.equal(canUpdatePluginItem({ ...item("a", "update-available"), orphaned: true }), false);
});

test("插件推荐开关关闭时隐藏 Featured 推荐区，开启时按市场 featured 返回", () => {
  const items = [item("featured-plugin", "none")];
  const marketplaces = [
    {
      id: "zcode-plugins-official",
      name: "official",
      source: {},
      description: "",
      pluginCount: 1,
      featured: ["featured-plugin"],
      isOfficial: true,
    },
  ];
  assert.deepEqual(selectVisibleFeaturedItems(items, marketplaces, false), []);
  assert.deepEqual(
    selectVisibleFeaturedItems(items, marketplaces, true).map((entry) => entry.id),
    ["featured-plugin"],
  );
});
