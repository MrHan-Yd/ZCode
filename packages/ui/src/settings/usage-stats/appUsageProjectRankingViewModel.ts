import type { AppUsageSnapshot } from "@zcode/shared";
import { basenameFromPath } from "@/lib/chatAttachmentMetadata.js";
import { getAppUsageModelChartColor } from "@/settings/usage-stats/appUsageChartPalette.js";

// 图表调色板只有 6 个颜色；行数超过 6 会让第 7 行开始重复取色，因此合并时保留 5 个项目 + 1 行「其他项目」。
const MAX_APP_USAGE_PROJECT_RANKING_ITEMS = 6;

interface UsageRankingIntl {
  formatMessage: (descriptor: { id: string }) => string;
}

export interface AppUsageProjectRankingItem {
  key: string;
  label: string;
  path: string;
  sessionCount: number;
  totalTokens: number;
  share: number;
  color: string;
}

function resolveProjectLabel(intl: UsageRankingIntl, projectPath: string): string {
  return (
    basenameFromPath(projectPath) ||
    projectPath ||
    intl.formatMessage({ id: "settings.usage.projectRanking.unknownProject" })
  );
}

export function buildAppUsageProjectRankingItems({
  intl,
  snapshot,
}: {
  intl: UsageRankingIntl;
  snapshot: AppUsageSnapshot;
}): AppUsageProjectRankingItem[] {
  const positiveProjects = snapshot.projects
    .filter((project) => project.totalTokens > 0)
    .slice()
    .sort((left, right) => right.totalTokens - left.totalTokens);
  const totalTokens = positiveProjects.reduce((sum, project) => sum + project.totalTokens, 0);
  if (totalTokens <= 0) {
    return [];
  }

  const shouldMergeOther = positiveProjects.length > MAX_APP_USAGE_PROJECT_RANKING_ITEMS;
  // 合并时保留 5 个项目 + 1 行「其他项目」，区块总行数不超过 6。
  const visibleLimit = shouldMergeOther
    ? MAX_APP_USAGE_PROJECT_RANKING_ITEMS - 1
    : MAX_APP_USAGE_PROJECT_RANKING_ITEMS;
  const visibleProjects = positiveProjects.slice(0, visibleLimit);
  const items: AppUsageProjectRankingItem[] = visibleProjects.map((project, index) => ({
    key: `project:${project.projectPath || project.projectId || index}`,
    label: resolveProjectLabel(intl, project.projectPath),
    path: project.projectPath,
    sessionCount: project.sessionCount,
    totalTokens: project.totalTokens,
    share: project.totalTokens / totalTokens,
    color: getAppUsageModelChartColor(index),
  }));

  if (shouldMergeOther) {
    const otherProjects = positiveProjects.slice(visibleLimit);
    const otherTokens = otherProjects.reduce((sum, project) => sum + project.totalTokens, 0);
    items.push({
      key: "project:other",
      label: intl.formatMessage({ id: "settings.usage.projectRanking.other" }),
      path: "",
      sessionCount: otherProjects.reduce((sum, project) => sum + project.sessionCount, 0),
      totalTokens: otherTokens,
      share: otherTokens / totalTokens,
      color: getAppUsageModelChartColor(visibleLimit),
    });
  }

  return items;
}
