import { useMemo } from "react";
import type { AppUsageSnapshot } from "@zcode/shared";
import { useZCodeIntl } from "@/i18n/IntlProvider.js";
import { buildAppUsageProjectRankingItems } from "@/settings/usage-stats/appUsageProjectRankingViewModel.js";
import {
  UsageEmptyState,
  formatCompactNumber,
  formatCompactTokenUsage,
  formatPercent,
} from "@/settings/usage-stats/usageStatsUiParts.js";

export function AppUsageProjectRanking({ snapshot }: { snapshot: AppUsageSnapshot }) {
  const { intl, locale } = useZCodeIntl();
  const items = useMemo(
    () => buildAppUsageProjectRankingItems({ intl, snapshot }),
    [intl, snapshot],
  );
  const tokenUnit = intl.formatMessage({ id: "settings.usage.tokenUnit" });

  return (
    <section className="space-y-3 rounded-xl bg-surface p-4">
      <h3 className="text-ui-base font-medium text-foreground">
        {intl.formatMessage({ id: "settings.usage.projectRankingTitle" })}
      </h3>
      {items.length === 0 ? (
        <UsageEmptyState
          title={intl.formatMessage({ id: "settings.usage.emptyTitle" })}
          description={intl.formatMessage({
            id: "settings.usage.emptyDescription",
          })}
        />
      ) : (
        <div className="space-y-3" role="list">
          {items.map((item) => (
            <div key={item.key} className="space-y-1.5" role="listitem">
              <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
                <div className="flex min-w-0 flex-1 items-baseline gap-2">
                  <span className="min-w-0 truncate text-ui-sm font-semibold text-foreground">
                    {item.label}
                  </span>
                  {item.path ? (
                    <span
                      className="hidden min-w-0 truncate font-mono text-ui-xs text-foreground-subtle sm:inline"
                      title={item.path}
                    >
                      {item.path}
                    </span>
                  ) : null}
                </div>
                <div className="flex shrink-0 items-baseline gap-2.5 text-ui-sm text-foreground-subtle">
                  <span className="tabular-nums">
                    {intl.formatMessage(
                      { id: "settings.usage.projectRanking.sessions" },
                      { count: formatCompactNumber(locale, item.sessionCount) },
                    )}
                  </span>
                  <span className="flex items-baseline gap-1">
                    <span className="font-mono font-medium text-foreground tabular-nums">
                      {formatCompactTokenUsage(locale, item.totalTokens)}
                    </span>
                    <span>{tokenUnit}</span>
                  </span>
                  <span className="w-9 text-right font-mono tabular-nums">
                    {formatPercent(locale, item.share)}
                  </span>
                </div>
              </div>
              <div aria-hidden="true" className="h-1.5 overflow-hidden rounded-full bg-border/60">
                <div
                  className="h-full rounded-full"
                  style={{
                    width: `${Math.max(item.share * 100, item.share > 0 ? 2 : 0)}%`,
                    backgroundColor: item.color,
                  }}
                />
              </div>
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
