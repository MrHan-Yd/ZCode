import assert from "node:assert/strict";
import test from "node:test";
import type {
  AppUsageModelUsage,
  AppUsageProjectModelUsage,
  AppUsageProjectUsage,
  AppUsageSnapshot,
} from "@zcode/shared";
import zhCN from "../src/i18n/locales/zh-CN.js";
import { buildAppUsageProjectRankingViewModel } from "../src/settings/usage-stats/appUsageProjectRankingViewModel.js";

/** 用 locale 表当字典，避免测试依赖 react-intl provider。 */
function intlFor(locale: Record<string, string>) {
  return {
    formatMessage: ({ id }: { id: string }) => locale[id] ?? id,
  };
}

function projectModel(modelId: string, totalTokens: number): AppUsageProjectModelUsage {
  return { modelId, totalTokens, share: 0 };
}

function project(
  projectPath: string,
  totalTokens: number,
  sessionCount = 1,
  models: AppUsageProjectModelUsage[] = [],
): AppUsageProjectUsage {
  return {
    projectId: `project:${projectPath}`,
    projectPath,
    sessionCount,
    totalTokens,
    requestCount: sessionCount,
    share: 0,
    models,
  };
}

function globalModel(modelId: string | null, totalTokens: number): AppUsageModelUsage {
  return {
    modelId,
    totalTokens,
    inputTokens: totalTokens,
    outputTokens: 0,
    requestCount: 1,
    share: 0,
  };
}

function viewFor(projects: AppUsageProjectUsage[], models: AppUsageModelUsage[] = []) {
  return buildAppUsageProjectRankingViewModel({
    intl: intlFor(zhCN as Record<string, string>),
    snapshot: { projects, models } as AppUsageSnapshot,
  });
}

test("项目排行按 Token 降序、用目录名作标签，并过滤 0 Token 项目", () => {
  const view = viewFor(
    [
      project("D:/workspace/small", 100, 2, [projectModel("model-c", 100)]),
      project("D:/workspace/big", 600, 3, [projectModel("model-a", 600)]),
      project("D:/workspace/zero", 0, 1, []),
      project("D:/workspace/mid", 300, 1, [projectModel("model-b", 300)]),
    ],
    [globalModel("model-a", 600), globalModel("model-b", 300), globalModel("model-c", 100)],
  );

  assert.deepEqual(
    view.items.map((item) => [item.label, item.totalTokens, item.sessionCount]),
    [
      ["big", 600, 3],
      ["mid", 300, 1],
      ["small", 100, 2],
    ],
  );
  assert.deepEqual(
    view.items.map((item) => item.share),
    [0.6, 0.3, 0.1],
  );
  assert.deepEqual(
    view.items.map((item) => item.segments.map((segment) => segment.label)),
    [["model-a"], ["model-b"], ["model-c"]],
  );
});

test("同一模型在所有项目使用同一颜色，段宽按项目内 Token 占比", () => {
  const view = viewFor(
    [
      project("D:/workspace/p1", 800, 1, [
        projectModel("model-a", 500),
        projectModel("model-b", 300),
      ]),
      project("D:/workspace/p2", 200, 1, [projectModel("model-b", 200)]),
    ],
    [globalModel("model-a", 500), globalModel("model-b", 500)],
  );

  const [first, second] = view.items;
  assert.deepEqual(
    first?.segments.map((segment) => [segment.label, segment.share]),
    [
      ["model-a", 0.625],
      ["model-b", 0.375],
    ],
  );
  const firstB = first?.segments.find((segment) => segment.label === "model-b")?.color;
  const secondB = second?.segments[0]?.color;
  assert.equal(firstB, secondB);
  assert.notEqual(first?.segments.find((segment) => segment.label === "model-a")?.color, firstB);
});

test("超过 6 个模型时保留前 5 个，其余合并为其他模型并进入图例", () => {
  const models = ["m1", "m2", "m3", "m4", "m5", "m6", "m7"].map((id, index) =>
    globalModel(id, 700 - index * 100),
  );
  const view = viewFor(
    [
      project("D:/workspace/p1", 800, 1, [
        projectModel("m1", 600),
        projectModel("m6", 100),
        projectModel("m7", 100),
      ]),
      project("D:/workspace/p2", 200, 1, [projectModel("m2", 200)]),
    ],
    models,
  );

  assert.deepEqual(
    view.items[0]?.segments.map((segment) => [segment.label, segment.totalTokens]),
    [
      ["m1", 600],
      ["其他模型", 200],
    ],
  );
  assert.deepEqual(
    view.items[1]?.segments.map((segment) => segment.label),
    ["m2"],
  );
  assert.deepEqual(
    view.legend.map((entry) => entry.label),
    ["m1", "m2", "m3", "m4", "m5", "其他模型"],
  );
});

test("旧版数据没有项目模型拆分时回退为中性单色，且不展示模型图例", () => {
  const view = viewFor([project("D:/workspace/p1", 400, 2, [])], [globalModel("model-a", 400)]);
  assert.equal(view.items.length, 1);
  assert.equal(view.items[0]?.segments.length, 1);
  assert.equal(view.items[0]?.segments[0]?.totalTokens, 400);
  assert.equal(view.items[0]?.segments[0]?.share, 1);
  assert.equal(view.items[0]?.segments[0]?.color, "var(--color-foreground-subtle)");
  assert.deepEqual(view.legend, []);
});

test("合并的其他项目行按模型汇总，而不是丢弃模型拆分", () => {
  const models = ["m1", "m2", "m3", "m4", "m5", "m6"].map((id, index) =>
    globalModel(id, 1000 - index * 100),
  );
  const projects = [
    project("D:/workspace/p1", 1000, 1, [projectModel("m1", 1000)]),
    project("D:/workspace/p2", 900, 1, [projectModel("m2", 900)]),
    project("D:/workspace/p3", 800, 1, [projectModel("m3", 800)]),
    project("D:/workspace/p4", 700, 1, [projectModel("m4", 700)]),
    project("D:/workspace/p5", 600, 1, [projectModel("m5", 600)]),
    project("D:/workspace/p6", 200, 2, [projectModel("m6", 200)]),
    project("D:/workspace/p7", 100, 3, [projectModel("m6", 100)]),
  ];
  const view = viewFor(projects, models);

  const other = view.items.at(-1);
  assert.equal(other?.label, "其他项目");
  assert.deepEqual(
    other?.segments.map((segment) => [segment.label, segment.totalTokens, segment.share]),
    [["m6", 300, 1]],
  );
  assert.equal(other?.sessionCount, 5);
});

test("空 modelId 使用未知模型标签并保持独立段", () => {
  const view = viewFor(
    [
      project("D:/workspace/p1", 150, 1, [
        projectModel("model-a", 100),
        { modelId: null, totalTokens: 50, share: 0 },
      ]),
    ],
    [globalModel("model-a", 100), globalModel(null, 50)],
  );

  assert.deepEqual(
    view.items[0]?.segments.map((segment) => [segment.label, segment.totalTokens]),
    [
      ["model-a", 100],
      ["未知模型", 50],
    ],
  );
});

test("超过 6 个项目时保留前 5 个并把剩余合并为其他项目", () => {
  const projects = [700, 600, 500, 400, 300, 200, 100].map((tokens, index) =>
    project(`D:/workspace/p${index + 1}`, tokens, index + 1),
  );
  const view = viewFor(projects);

  assert.equal(view.items.length, 6);
  assert.deepEqual(
    view.items.slice(0, 5).map((item) => item.totalTokens),
    [700, 600, 500, 400, 300],
  );
  const other = view.items.at(-1);
  assert.equal(other?.label, "其他项目");
  assert.equal(other?.totalTokens, 300);
  assert.equal(other?.sessionCount, 13);
  assert.equal(
    view.items.reduce((sum, item) => sum + item.share, 0),
    1,
  );
});

test("没有可用项目时返回空视图", () => {
  assert.deepEqual(viewFor([]), { items: [], legend: [] });
  assert.deepEqual(viewFor([project("D:/workspace/zero", 0)]), { items: [], legend: [] });
});

test("路径为空时回退到未知项目文案", () => {
  const view = viewFor([project("", 100)]);
  assert.equal(view.items[0]?.label, "未知项目");
});
