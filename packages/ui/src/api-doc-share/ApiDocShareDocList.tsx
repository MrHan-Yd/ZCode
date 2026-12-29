import { useMemo, useState } from "react";
import {
  Ban,
  ChevronDown,
  ChevronRight,
  ListFilter,
  Plus,
  RefreshCw,
  RotateCcw,
} from "lucide-react";
import type { ApiDocShareFileCandidate } from "@zcode/services";
import { Button } from "@/components/ui/button.js";
import { Checkbox } from "@/components/ui/checkbox.js";
import { Input } from "@/components/ui/input.js";
import { cn } from "@/components/lib/utils.js";
import { useZCodeIntl } from "@/i18n/IntlProvider.js";
import {
  buildDocDirectoryGroups,
  toDocListItem,
  type DocDirectoryGroup,
} from "./apiDocGrouping.js";

const COMMON_AGENT_DIRS = [".opencode", ".claude", ".agents", ".codex", ".cursor"];

interface ApiDocShareDocListProps {
  files: ApiDocShareFileCandidate[];
  selectedPaths: string[];
  ignoredDirs: string[];
  filesLoading: boolean;
  truncated: boolean;
  saving: boolean;
  onPersist: (update: (prevSelected: string[]) => string[]) => Promise<void>;
  onPersistIgnoredDirs: (nextIgnoredDirs: string[]) => Promise<void>;
  onRefresh: () => void;
}

/** 按一级目录分组折叠的文档勾选列表，支持只看已选与按项目配置忽略目录。 */
export function ApiDocShareDocList({
  files,
  selectedPaths,
  ignoredDirs,
  filesLoading,
  truncated,
  saving,
  onPersist,
  onPersistIgnoredDirs,
  onRefresh,
}: ApiDocShareDocListProps) {
  const { intl } = useZCodeIntl();
  const [query, setQuery] = useState("");
  const [onlySelected, setOnlySelected] = useState(false);
  const [showIgnoredPanel, setShowIgnoredPanel] = useState(false);
  const [manualDir, setManualDir] = useState("");
  const [manualExpand, setManualExpand] = useState<Record<string, boolean>>({});
  const t = (id: string, values?: Record<string, string>) => intl.formatMessage({ id }, values);

  const rootLabel = t("settings.apiDocShare.docs.rootDir");
  const selectedSet = useMemo(() => new Set(selectedPaths), [selectedPaths]);
  const ignoredSet = new Set(ignoredDirs);

  const groups = useMemo(() => {
    const candidatePaths = new Set(files.map((file) => file.path));
    const lowerQuery = query.trim().toLowerCase();
    const matchesQuery = (value: string) => !lowerQuery || value.toLowerCase().includes(lowerQuery);
    const orphans = selectedPaths
      .filter((p) => !candidatePaths.has(p) && matchesQuery(p))
      .map((p) => toDocListItem(p, rootLabel, true));
    const normal = files
      .filter((f) => (!onlySelected || selectedPaths.includes(f.path)) && matchesQuery(f.path))
      .map((f) => toDocListItem(f.path, rootLabel, false));
    return buildDocDirectoryGroups([...orphans, ...normal], selectedPaths, rootLabel);
  }, [files, onlySelected, query, rootLabel, selectedPaths]);

  // 搜索过滤时强制展开所有匹配分组（不被之前手动收起覆盖，清空搜索后恢复原状态）。
  const isExpanded = (key: string): boolean => {
    if (query.trim() !== "") return true;
    if (onlySelected) return manualExpand[key] ?? true;
    return manualExpand[key] ?? false;
  };

  const toggleGroup = (group: DocDirectoryGroup, checked: boolean) => {
    const groupPaths = group.rows.map((row) => row.path);
    void onPersist((prevSelected) => {
      const next = new Set(prevSelected);
      for (const path of groupPaths) {
        if (checked) next.add(path);
        else next.delete(path);
      }
      return [...next];
    });
  };

  const setAllVisibleGroupsExpanded = (expanded: boolean) => {
    const next: Record<string, boolean> = { ...manualExpand };
    for (const group of groups) next[group.key] = expanded;
    setManualExpand(next);
  };

  const handleIgnoreDir = async (dir: string) => {
    await onPersistIgnoredDirs([...ignoredDirs, dir]);
  };

  const handleAddManualDir = () => {
    const trimmed = manualDir.trim().replace(/\/+$/, "");
    if (!trimmed) return;
    void handleIgnoreDir(trimmed).then(() => setManualDir(""));
  };

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-2">
      <div className="flex shrink-0 items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-1.5">
          <button
            type="button"
            onClick={() => setOnlySelected((v) => !v)}
            title={t("settings.apiDocShare.docs.onlySelected")}
            aria-pressed={onlySelected}
            className={cn(
              "inline-flex shrink-0 items-center gap-1 rounded-full border px-2 py-0.5 text-ui-xs font-medium transition-colors",
              onlySelected
                ? "border-primary/40 bg-accent text-accent-foreground"
                : "border-border bg-muted/40 text-foreground hover:bg-muted",
            )}
          >
            {onlySelected ? <ListFilter className="size-3" /> : null}
            {t("settings.apiDocShare.docs.selectedCount", { count: String(selectedSet.size) })}
          </button>
          <Button
            size="xs"
            variant={showIgnoredPanel ? "secondary" : "outline"}
            className="px-1.5 text-ui-xs"
            onClick={() => setShowIgnoredPanel((v) => !v)}
            aria-expanded={showIgnoredPanel}
          >
            {t("workspace.apiDocShare.ignore.title", { count: String(ignoredDirs.length) })}
          </Button>
        </div>
        <Button
          size="icon-xs"
          variant="ghost"
          onClick={onRefresh}
          disabled={filesLoading}
          title={t("settings.apiDocShare.docs.refresh")}
          aria-label={t("settings.apiDocShare.docs.refresh")}
        >
          <RefreshCw className={filesLoading ? "animate-spin" : undefined} />
        </Button>
      </div>

      <div className="flex shrink-0 items-center justify-between gap-1 text-ui-xs">
        <div className="flex items-center gap-0.5">
          <Button
            size="xs"
            variant="ghost"
            className="px-1.5 text-ui-xs"
            onClick={() => setAllVisibleGroupsExpanded(true)}
          >
            {t("workspace.apiDocShare.docs.expandAll")}
          </Button>
          <Button
            size="xs"
            variant="ghost"
            className="px-1.5 text-ui-xs"
            onClick={() => setAllVisibleGroupsExpanded(false)}
          >
            {t("workspace.apiDocShare.docs.collapseAll")}
          </Button>
        </div>
        <span className="truncate text-foreground-subtle">
          {t("workspace.apiDocShare.docs.groupTip")}
        </span>
      </div>

      {showIgnoredPanel ? (
        <div className="shrink-0 space-y-2 rounded-lg border border-border bg-background-alt/40 p-2.5 text-ui-xs">
          <p className="text-amber-600 dark:text-amber-400">
            {t("workspace.apiDocShare.ignore.effectHint")}
          </p>
          <form
            className="flex gap-1.5"
            onSubmit={(e) => {
              e.preventDefault();
              handleAddManualDir();
            }}
          >
            <Input
              value={manualDir}
              onChange={(e) => setManualDir(e.target.value)}
              placeholder={t("workspace.apiDocShare.ignore.placeholder")}
              className="h-7 text-ui-xs"
            />
            <Button type="submit" size="xs" className="h-7" disabled={saving || !manualDir.trim()}>
              <Plus className="size-3" />
              {t("workspace.apiDocShare.ignore.add")}
            </Button>
          </form>
          <div className="flex flex-wrap items-center gap-1">
            <span className="text-foreground-subtle">
              {t("workspace.apiDocShare.ignore.quickAdd")}
            </span>
            {COMMON_AGENT_DIRS.filter((dir) => !ignoredSet.has(dir)).map((dir) => (
              <button
                key={dir}
                type="button"
                disabled={saving}
                onClick={() => void handleIgnoreDir(dir)}
                className="rounded border border-border bg-background px-1.5 py-0.5 font-mono text-ui-xs hover:bg-muted"
              >
                + {dir}
              </button>
            ))}
          </div>
          {ignoredDirs.length > 0 ? (
            <div className="max-h-24 space-y-0.5 overflow-y-auto">
              {ignoredDirs.map((dir) => (
                <div
                  key={dir}
                  className="flex items-center justify-between gap-2 rounded bg-muted/50 px-2 py-0.5"
                >
                  <span className="truncate font-mono text-foreground">{dir}</span>
                  <Button
                    size="xs"
                    variant="ghost"
                    className="h-5 px-1.5 text-ui-xs"
                    disabled={saving}
                    onClick={() => void onPersistIgnoredDirs(ignoredDirs.filter((d) => d !== dir))}
                  >
                    <RotateCcw className="size-3" />
                    {t("workspace.apiDocShare.ignore.restore")}
                  </Button>
                </div>
              ))}
            </div>
          ) : null}
        </div>
      ) : null}

      <Input
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        placeholder={t("settings.apiDocShare.docs.searchPlaceholder")}
        className="h-8 shrink-0 text-ui-xs"
      />

      <div className="min-h-0 flex-1 overflow-y-auto rounded-lg border border-border [scrollbar-width:thin]">
        {groups.length === 0 ? (
          <p className="p-4 text-ui-xs text-foreground-subtle">
            {onlySelected
              ? t("settings.apiDocShare.docs.noSelectedYet")
              : files.length === 0
                ? t("settings.apiDocShare.docs.empty")
                : t("settings.apiDocShare.docs.noMatch")}
          </p>
        ) : (
          groups.map((group) => {
            const expanded = isExpanded(group.key);
            const allChecked = group.selectedCount === group.rows.length && group.rows.length > 0;
            return (
              <div key={group.key || "__root__"} className="border-b border-border last:border-b-0">
                <div className="flex items-center gap-1.5 bg-muted/40 px-2 py-1.5 hover:bg-muted/70">
                  <Checkbox
                    checked={allChecked ? true : group.selectedCount > 0 ? "indeterminate" : false}
                    onCheckedChange={(value) => toggleGroup(group, value === true)}
                    className="shrink-0"
                  />
                  <button
                    type="button"
                    className="flex min-w-0 flex-1 items-center gap-1 text-left"
                    onClick={() => setManualExpand((prev) => ({ ...prev, [group.key]: !expanded }))}
                    aria-expanded={expanded}
                  >
                    {expanded ? (
                      <ChevronDown className="size-3.5 shrink-0 text-foreground-subtle" />
                    ) : (
                      <ChevronRight className="size-3.5 shrink-0 text-foreground-subtle" />
                    )}
                    <span
                      className="truncate font-mono text-ui-xs font-semibold text-foreground"
                      title={group.label}
                    >
                      {group.label}
                    </span>
                    <span className="ml-auto shrink-0 pl-1 text-ui-xs text-foreground-subtle tabular-nums">
                      {group.selectedCount}/{group.rows.length}
                    </span>
                  </button>
                  {group.key !== "" ? (
                    <Button
                      size="icon-xs"
                      variant="ghost"
                      className="shrink-0 text-foreground-subtle hover:text-destructive"
                      disabled={saving}
                      title={t("workspace.apiDocShare.ignore.groupTooltip", { dir: group.key })}
                      aria-label={t("workspace.apiDocShare.ignore.groupTooltip", {
                        dir: group.key,
                      })}
                      onClick={() => void handleIgnoreDir(group.key)}
                    >
                      <Ban className="size-3" />
                    </Button>
                  ) : null}
                </div>
                {expanded
                  ? group.rows.map((row) => {
                      const checked = selectedSet.has(row.path);
                      return (
                        <label
                          key={row.path}
                          title={row.path}
                          className={cn(
                            "flex cursor-pointer items-center gap-2.5 border-t border-border/40 px-2.5 py-1.5 transition-colors hover:bg-muted/50",
                            checked && "bg-accent/35 hover:bg-accent/50",
                            row.missing && "bg-amber-500/5",
                          )}
                        >
                          <Checkbox
                            checked={checked}
                            onCheckedChange={(next) => {
                              const targetPath = row.path;
                              const select = next === true;
                              void onPersist((prevSelected) => {
                                const nextSet = new Set(prevSelected);
                                if (select) nextSet.add(targetPath);
                                else nextSet.delete(targetPath);
                                return [...nextSet];
                              });
                            }}
                            className="shrink-0"
                          />
                          <div className="flex min-w-0 flex-1 flex-col">
                            <span className="truncate text-ui-xs font-medium text-foreground">
                              {row.name}
                            </span>
                            <span className="truncate font-mono text-ui-xs text-foreground-subtle/80">
                              {row.subDir}
                            </span>
                          </div>
                          {row.missing ? (
                            <span className="shrink-0 text-ui-xs text-amber-600 dark:text-amber-400">
                              {t("settings.apiDocShare.docs.missingBadge")}
                            </span>
                          ) : null}
                        </label>
                      );
                    })
                  : null}
              </div>
            );
          })
        )}
      </div>

      {truncated ? (
        <p className="shrink-0 text-ui-xs text-amber-600 dark:text-amber-400">
          {t("settings.apiDocShare.docs.truncated")}
        </p>
      ) : null}
      <p className="shrink-0 text-ui-xs text-foreground-subtle">
        {t("settings.apiDocShare.docs.liveHint")}
      </p>
    </div>
  );
}
