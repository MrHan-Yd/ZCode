import type { AppUsageSnapshot } from "@zcode/shared";
import { basenameFromPath } from "@/lib/chatAttachmentMetadata.js";
import { getAppUsageModelChartColor } from "@/settings/usage-stats/appUsageChartPalette.js";

// 图表调色板只有 6 个颜色：排名最多 6 行（含「其他项目」），
// 模型段最多 6 段（前 5 个模型 + 「其他模型」），保证同一行内颜色不重复。
const MAX_APP_USAGE_PROJECT_RANKING_ITEMS = 6;
const MAX_APP_USAGE_MODEL_SEGMENTS = 6;
// 旧版 CLI 只给项目总量、不给模型拆分时使用中性色，避免被误读成某个模型。
const NEUTRAL_SEGMENT_COLOR = "var(--color-foreground-subtle)";

interface UsageRankingIntl {
  formatMessage: (descriptor: { id: string }) => string;
}

export interface AppUsageProjectModelSegment {
  key: string;
  label: string;
  color: string;
  totalTokens: number;
  /** 占该项目 Token 的比例，0..1。 */
  share: number;
}

export interface AppUsageProjectRankingItem {
  key: string;
  label: string;
  path: string;
  sessionCount: number;
  totalTokens: number;
  share: number;
  segments: AppUsageProjectModelSegment[];
}

export interface AppUsageProjectRankingLegendItem {
  key: string;
  label: string;
  color: string;
}

export interface AppUsageProjectRankingViewModel {
  items: AppUsageProjectRankingItem[];
  legend: AppUsageProjectRankingLegendItem[];
}

function resolveProjectLabel(intl: UsageRankingIntl, projectPath: string): string {
  return (
    basenameFromPath(projectPath) ||
    projectPath ||
    intl.formatMessage({ id: "settings.usage.projectRanking.unknownProject" })
  );
}

function resolveModelLabel(intl: UsageRankingIntl, modelId: string | null): string {
  return modelId?.trim() || intl.formatMessage({ id: "settings.usage.unknownModel" });
}

function modelKey(modelId: string | null): string {
  return `model:${modelId ?? "__unknown__"}`;
}

export function buildAppUsageProjectRankingViewModel({
  intl,
  snapshot,
}: {
  intl: UsageRankingIntl;
  snapshot: AppUsageSnapshot;
}): AppUsageProjectRankingViewModel {
  const positiveProjects = snapshot.projects
    .filter((project) => project.totalTokens > 0)
    .slice()
    .sort((left, right) => right.totalTokens - left.totalTokens);
  const totalTokens = positiveProjects.reduce((sum, project) => sum + project.totalTokens, 0);
  if (totalTokens <= 0) {
    return { items: [], legend: [] };
  }

  const positiveModels = snapshot.models
    .filter((model) => model.totalTokens > 0)
    .slice()
    .sort((left, right) => right.totalTokens - left.totalTokens);
  const shouldMergeOtherModels = positiveModels.length > MAX_APP_USAGE_MODEL_SEGMENTS;
  const visibleModelLimit = shouldMergeOtherModels
    ? MAX_APP_USAGE_MODEL_SEGMENTS - 1
    : MAX_APP_USAGE_MODEL_SEGMENTS;
  const visibleModels = positiveModels.slice(0, visibleModelLimit);
  const visibleModelKeys = new Set(visibleModels.map((model) => model.modelId));
  // 只有确实需要合并时才占用第 6 个图表色；数据不一致时用中性色避免撞色。
  const otherModelColor = shouldMergeOtherModels
    ? getAppUsageModelChartColor(MAX_APP_USAGE_MODEL_SEGMENTS - 1)
    : NEUTRAL_SEGMENT_COLOR;
  let otherModelUsed = false;
  let realModelSegmentUsed = false;

  const buildSegments = (
    models: ReadonlyArray<{ modelId: string | null; totalTokens: number }>,
    projectTotalTokens: number,
  ): AppUsageProjectModelSegment[] => {
    const tokensByModel = new Map<string | null, number>();
    for (const model of models) {
      if (model.totalTokens <= 0) continue;
      tokensByModel.set(model.modelId, (tokensByModel.get(model.modelId) ?? 0) + model.totalTokens);
    }

    const segments: AppUsageProjectModelSegment[] = [];
    for (const [index, model] of visibleModels.entries()) {
      const tokens = tokensByModel.get(model.modelId) ?? 0;
      if (tokens <= 0) continue;
      realModelSegmentUsed = true;
      segments.push({
        key: modelKey(model.modelId),
        label: resolveModelLabel(intl, model.modelId),
        color: getAppUsageModelChartColor(index),
        totalTokens: tokens,
        share: projectTotalTokens > 0 ? tokens / projectTotalTokens : 0,
      });
    }

    let otherTokens = 0;
    for (const [modelId, tokens] of tokensByModel) {
      if (visibleModelKeys.has(modelId)) continue;
      otherTokens += tokens;
    }
    if (otherTokens > 0) {
      otherModelUsed = true;
      realModelSegmentUsed = true;
      segments.push({
        key: "model:aggregate-other",
        label: intl.formatMessage({ id: "settings.usage.modelChart.other" }),
        color: otherModelColor,
        totalTokens: otherTokens,
        share: projectTotalTokens > 0 ? otherTokens / projectTotalTokens : 0,
      });
    }

    // 旧版 CLI 的快照有项目总量但没有模型拆分；用中性色整条保住总量展示。
    if (segments.length === 0 && projectTotalTokens > 0) {
      segments.push({
        key: "project:total",
        label: "",
        color: NEUTRAL_SEGMENT_COLOR,
        totalTokens: projectTotalTokens,
        share: 1,
      });
    }

    return segments;
  };

  const shouldMergeOtherProjects = positiveProjects.length > MAX_APP_USAGE_PROJECT_RANKING_ITEMS;
  // 合并时保留 5 个项目 + 1 行「其他项目」，区块总行数不超过 6。
  const visibleLimit = shouldMergeOtherProjects
    ? MAX_APP_USAGE_PROJECT_RANKING_ITEMS - 1
    : MAX_APP_USAGE_PROJECT_RANKING_ITEMS;
  const visibleProjects = positiveProjects.slice(0, visibleLimit);
  const items: AppUsageProjectRankingItem[] = visibleProjects.map((project) => ({
    key: `project:${project.projectPath || project.projectId}`,
    label: resolveProjectLabel(intl, project.projectPath),
    path: project.projectPath,
    sessionCount: project.sessionCount,
    totalTokens: project.totalTokens,
    share: project.totalTokens / totalTokens,
    segments: buildSegments(project.models, project.totalTokens),
  }));

  if (shouldMergeOtherProjects) {
    const otherProjects = positiveProjects.slice(visibleLimit);
    const otherTokens = otherProjects.reduce((sum, project) => sum + project.totalTokens, 0);
    items.push({
      key: "project:aggregate-other",
      label: intl.formatMessage({ id: "settings.usage.projectRanking.other" }),
      path: "",
      sessionCount: otherProjects.reduce((sum, project) => sum + project.sessionCount, 0),
      totalTokens: otherTokens,
      share: otherTokens / totalTokens,
      segments: buildSegments(
        otherProjects.flatMap((project) => project.models),
        otherTokens,
      ),
    });
  }

  // 所有项目都回退成中性整条时，全局模型色与条形没有对应关系，不展示图例。
  const legend: AppUsageProjectRankingLegendItem[] = realModelSegmentUsed
    ? visibleModels.map((model, index) => ({
        key: modelKey(model.modelId),
        label: resolveModelLabel(intl, model.modelId),
        color: getAppUsageModelChartColor(index),
      }))
    : [];
  if (realModelSegmentUsed && otherModelUsed) {
    legend.push({
      key: "model:aggregate-other",
      label: intl.formatMessage({ id: "settings.usage.modelChart.other" }),
      color: otherModelColor,
    });
  }

  return { items, legend };
}
