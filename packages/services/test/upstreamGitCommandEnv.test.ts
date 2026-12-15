import assert from "node:assert/strict";
import test from "node:test";
import { getGitCommandEnv } from "../src/git/config.js";
import {
  buildDisabledFilterConfigEntries,
  buildFilterOverrideInjection,
  parseGitFilterDriverNames,
  shouldDisableGitFilters,
} from "../src/git/providers/gitCommandProvider.js";
import { mergeGitConfigEnv } from "../src/git/providers/gitFilterGuard.js";

test("Git 环境按大小写无关清理 local env、索引配置与固定键覆盖", () => {
  const env = getGitCommandEnv(
    { HTTPS_PROXY: "http://settings:7890" },
    {
      PATH: "/usr/bin",
      git_dir: "C:/elsewhere/.git",
      GIT_WORK_TREE: "C:/elsewhere",
      GIT_CONFIG_COUNT: "2",
      GIT_CONFIG_KEY_0: "core.fsmonitor",
      git_config_value_0: "evil",
      GIT_CONFIG_PARAMETERS: "'x'",
      GIT_OPTIONAL_LOCKS: "1",
      GIT_PAGER: "less",
      LC_ALL: "zh_CN.UTF-8",
      HTTPS_PROXY: "http://shell:1",
    },
  );
  assert.equal(env.PATH, "/usr/bin");
  assert.equal(env.git_dir, undefined);
  assert.equal(env.GIT_WORK_TREE, undefined);
  assert.equal(env.GIT_CONFIG_COUNT, undefined);
  assert.equal(env.GIT_CONFIG_KEY_0, undefined);
  assert.equal(env.git_config_value_0, undefined);
  assert.equal(env.GIT_CONFIG_PARAMETERS, undefined);
  assert.equal(env.GIT_OPTIONAL_LOCKS, "0");
  assert.equal(env.GIT_PAGER, "cat");
  assert.equal(env.LC_ALL, "C");
  assert.equal(env.HTTPS_PROXY, "http://settings:7890");
});

test("只读/自动查询才禁用 Git filter，写操作保持正常 filter 流程", () => {
  assert.equal(shouldDisableGitFilters(["status", "--porcelain"]), true);
  assert.equal(shouldDisableGitFilters(["diff", "--numstat"]), true);
  assert.equal(shouldDisableGitFilters(["show", "HEAD"]), true);
  assert.equal(shouldDisableGitFilters(["add", "--", "a.txt"]), false);
  assert.equal(shouldDisableGitFilters(["commit", "-m", "x"]), false);
  assert.equal(shouldDisableGitFilters(["push"]), false);
});

test("filter 驱动名解析覆盖大小写、嵌套点与异常格式", () => {
  const drivers = parseGitFilterDriverNames(
    "filter.lfs.clean\0filter.My.Driver.process\0filter.lfs.required\0",
  );
  assert.deepEqual(drivers, ["lfs", "My.Driver"]);
  assert.equal(parseGitFilterDriverNames("core.fsmonitor\0"), null);
  assert.equal(parseGitFilterDriverNames("filter..clean\0"), null);
});

test("filter 覆写条目置空 clean/process/smudge 且 required=false", () => {
  assert.deepEqual(buildDisabledFilterConfigEntries(["lfs"]), [
    ["filter.lfs.clean", ""],
    ["filter.lfs.process", ""],
    ["filter.lfs.smudge", ""],
    ["filter.lfs.required", "false"],
  ]);
});

test("GIT_CONFIG_COUNT 注入与旧版 -c 回退及含等号驱动 fail-closed", () => {
  const modern = buildFilterOverrideInjection(["lfs"], true);
  assert.equal(modern.ok, true);
  assert.ok(modern.ok && modern.envEntries.length === 4);
  assert.deepEqual(modern.ok && modern.configArgs, []);

  const legacy = buildFilterOverrideInjection(["lfs"], false);
  assert.equal(legacy.ok, true);
  assert.ok(legacy.ok && legacy.configArgs.includes("filter.lfs.clean="));

  const unsafe = buildFilterOverrideInjection(["bad=name"], false);
  assert.equal(unsafe.ok, false);
  assert.ok(!unsafe.ok && unsafe.error.includes("filter driver name contains '='"));
});

test("mergeGitConfigEnv 大小写无关保留已有索引条目并追加覆写", () => {
  const merged = mergeGitConfigEnv(
    {
      PATH: "/usr/bin",
      git_config_count: "1",
      GIT_CONFIG_KEY_0: "core.autocrlf",
      git_config_value_0: "false",
      GIT_CONFIG_KEY_9: "stale",
    },
    [["filter.lfs.clean", ""]],
  );
  assert.equal(merged.PATH, "/usr/bin");
  assert.equal(merged.GIT_CONFIG_COUNT, "2");
  assert.equal(merged.GIT_CONFIG_KEY_0, "core.autocrlf");
  assert.equal(merged.GIT_CONFIG_VALUE_0, "false");
  assert.equal(merged.GIT_CONFIG_KEY_1, "filter.lfs.clean");
  assert.equal(merged.GIT_CONFIG_VALUE_1, "");
  assert.equal(merged.GIT_CONFIG_KEY_9, undefined);
});
