import assert from "node:assert/strict";
import test from "node:test";
import type { AppUsageSnapshot, AppUsageProjectUsage } from "@zcode/shared";
import zhCN from "../src/i18n/locales/zh-CN.js";
import { buildAppUsageProjectRankingItems } from "../src/settings/usage-stats/appUsageProjectRankingViewModel.js";

/** 用 locale 表当字典，避免测试依赖 react-intl provider。 */
function intlFor(locale: Record<string, string>) {
  return {
    formatMessage: ({ id }: { id: string }) => locale[id] ?? id,
  };
}

function project(
  projectPath: string,
  totalTokens: number,
  sessionCount = 1,
): AppUsageProjectUsage {
  return {
    projectId: `project:${projectPath}`,
    projectPath,
    sessionCount,
    totalTokens,
    requestCount: sessionCount,
    share: 0,
  };
}

function snapshotWith(projects: AppUsageProjectUsage[]): AppUsageSnapshot {
  return { projects } as AppUsageSnapshot;
}

function itemsFor(projects: AppUsageProjectUsage[]) {
  return buildAppUsageProjectRankingItems({
    intl: intlFor(zhCN as Record<string, string>),
    snapshot: snapshotWith(projects),
  });
}

test("项目排行按 Token 降序、用目录名作标签，并过滤 0 Token 项目", () => {
  const items = itemsFor([
    project("D:/workspace/small", 100, 2),
    project("D:/workspace/big", 600, 3),
    project("D:/workspace/zero", 0, 1),
    project("D:/workspace/mid", 300, 1),
  ]);

  assert.deepEqual(
    items.map((item) => [item.label, item.totalTokens, item.sessionCount]),
    [
      ["big", 600, 3],
      ["mid", 300, 1],
      ["small", 100, 2],
    ],
  );
  assert.deepEqual(
    items.map((item) => item.share),
    [0.6, 0.3, 0.1],
  );
});

test("超过 6 个项目时保留前 5 个并把剩余合并为其他项目", () => {
  const projects = [700, 600, 500, 400, 300, 200, 100].map((tokens, index) =>
    project(`D:/workspace/p${index + 1}`, tokens, index + 1),
  );
  const items = itemsFor(projects);

  assert.equal(items.length, 6);
  assert.deepEqual(
    items.slice(0, 5).map((item) => item.totalTokens),
    [700, 600, 500, 400, 300],
  );
  const other = items.at(-1);
  assert.equal(other?.label, "其他项目");
  assert.equal(other?.totalTokens, 300);
  assert.equal(other?.sessionCount, 13);
  assert.equal(
    items.reduce((sum, item) => sum + item.share, 0),
    1,
  );
});

test("没有可用项目时返回空列表", () => {
  assert.deepEqual(itemsFor([]), []);
  assert.deepEqual(itemsFor([project("D:/workspace/zero", 0)]), []);
});

test("路径为空时回退到未知项目文案", () => {
  const items = itemsFor([project("", 100)]);
  assert.equal(items[0]?.label, "未知项目");
});
