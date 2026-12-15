import assert from "node:assert/strict";
import test from "node:test";
import { appUsageSnapshotSchema } from "./usage-stats.js";

function baseSnapshot() {
  return {
    range: "7d" as const,
    generatedAt: 1,
    timeZone: "UTC",
    source: "agent-db" as const,
    summary: {
      totalTokens: 0,
      inputTokens: 0,
      outputTokens: 0,
      reasoningTokens: 0,
      cacheCreationTokens: 0,
      cacheReadTokens: 0,
      cacheHitRate: 0,
      totalSessions: 0,
      totalTurns: 0,
      toolCallCount: 0,
      toolErrorRate: 0,
      modelErrorRate: 0,
      avgTimeToFirstTokenMs: null,
      avgTurnDurationMs: null,
      activeDays: 0,
      currentStreakDays: 0,
      longestSessionMs: 0,
      longestStreakDays: 0,
      peakDayTokens: 0,
      favoriteModel: null,
    },
    heatmap: {
      startDate: null,
      endDate: null,
      maxTokens: 0,
      weeks: [],
    },
    dailyModelUsage: [],
    models: [],
    tools: [],
  };
}

test("旧版 CLI 缺少 projects 字段时解析为空数组", () => {
  const parsed = appUsageSnapshotSchema.parse(baseSnapshot());
  assert.deepEqual(parsed.projects, []);
});

test("旧版项目数据缺少 models 字段时解析为空数组", () => {
  const parsed = appUsageSnapshotSchema.parse({
    ...baseSnapshot(),
    projects: [
      {
        projectId: "project",
        projectPath: "D:/workspace",
        sessionCount: 1,
        totalTokens: 100,
        requestCount: 1,
        share: 1,
      },
    ],
  });
  assert.deepEqual(parsed.projects[0]?.models, []);
});
