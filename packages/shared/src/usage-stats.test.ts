import assert from "node:assert/strict";
import test from "node:test";
import { appUsageSnapshotSchema } from "./usage-stats.js";

test("旧版 CLI 缺少 projects 字段时解析为空数组", () => {
  const parsed = appUsageSnapshotSchema.parse({
    range: "7d",
    generatedAt: 1,
    timeZone: "UTC",
    source: "agent-db",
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
  });

  assert.deepEqual(parsed.projects, []);
});
