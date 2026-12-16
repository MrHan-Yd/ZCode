import { useCallback, useMemo, useState } from "react";
import { Cloud, Folder, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button.js";
import { Checkbox } from "@/components/ui/checkbox.js";
import { toast } from "@/components/ui/toast.js";
import { useConfirmDialog } from "@/hooks/useConfirmDialog.js";
import { useZCodeIntl } from "@/i18n/IntlProvider.js";
import { SettingsResourceGroupHeader, SettingsResourceList } from "@/settings/SettingsResourceGroup.js";
import { useProjectManagement } from "@/settings/useProjectManagement.js";
import type { WorkspaceTabState } from "@/store/tabStore.js";

export function ProjectsSettingsSection({
  workspaceTabs,
}: {
  workspaceTabs: WorkspaceTabState[];
}) {
  const { intl } = useZCodeIntl();
  const confirmDialog = useConfirmDialog();
  const { entries, busy, removeProjects } = useProjectManagement(workspaceTabs);
  const [selectedKeys, setSelectedKeys] = useState<Set<string>>(() => new Set());
  const [cleanData, setCleanData] = useState(false);

  const selectedEntries = useMemo(
    () => entries.filter((entry) => selectedKeys.has(entry.key)),
    [entries, selectedKeys],
  );
  const allSelected = entries.length > 0 && selectedEntries.length === entries.length;
  const someSelected = selectedEntries.length > 0 && !allSelected;

  const toggleAll = useCallback(
    (checked: boolean) => {
      setSelectedKeys(checked ? new Set(entries.map((entry) => entry.key)) : new Set());
    },
    [entries],
  );

  const toggleOne = useCallback((key: string, checked: boolean) => {
    setSelectedKeys((current) => {
      const next = new Set(current);
      if (checked) next.add(key);
      else next.delete(key);
      return next;
    });
  }, []);

  const handleRemove = useCallback(async () => {
    if (selectedEntries.length === 0) return;
    const confirmed = await confirmDialog({
      title: cleanData
        ? intl.formatMessage(
            { id: "settings.projects.removeCleanTitle" },
            { count: String(selectedEntries.length) },
          )
        : intl.formatMessage(
            { id: "settings.projects.removeTitle" },
            { count: String(selectedEntries.length) },
          ),
      description: cleanData
        ? intl.formatMessage({ id: "settings.projects.removeCleanDescription" })
        : intl.formatMessage({ id: "settings.projects.removeDescription" }),
      confirmLabel: intl.formatMessage({
        id: cleanData ? "settings.projects.removeAndClean" : "settings.projects.remove",
      }),
      cancelLabel: intl.formatMessage({ id: "common.cancel" }),
      confirmVariant: "destructive",
    });
    if (!confirmed) return;
    const results = await removeProjects(selectedEntries, { cleanData });
    const failed = results.filter((result) => !result.ok);
    const removedCount = results.length - failed.length;
    setSelectedKeys(new Set(failed.map((result) => result.key)));
    if (removedCount > 0) {
      const purged = results.reduce((total, result) => total + result.purgedTasks, 0);
      toast(
        cleanData
          ? intl.formatMessage(
              { id: "settings.projects.removedClean" },
              { count: String(removedCount), tasks: String(purged) },
            )
          : intl.formatMessage(
              { id: "settings.projects.removed" },
              { count: String(removedCount) },
            ),
        { variant: failed.length > 0 ? "warning" : "info" },
      );
    }
    if (failed.length > 0) {
      toast(
        intl.formatMessage(
          { id: "settings.projects.removeFailed" },
          { count: String(failed.length) },
        ),
        { variant: "warning" },
      );
    }
  }, [cleanData, confirmDialog, intl, removeProjects, selectedEntries]);

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <h2 className="text-ui-lg font-medium text-foreground">
            {intl.formatMessage({ id: "settings.projects.title" })}
          </h2>
          <span className="text-ui-base text-foreground-subtle">{entries.length}</span>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={busy || selectedEntries.length === 0}
            onClick={() => void handleRemove()}
            className="text-destructive hover:text-destructive"
          >
            <Trash2 className="size-4" />
            {intl.formatMessage({ id: "settings.projects.removeSelected" })}
          </Button>
        </div>
      </div>
      <p className="text-ui-base text-foreground-subtle">
        {intl.formatMessage({ id: "settings.projects.description" })}
      </p>

      <label className="flex items-start gap-2 rounded-lg border border-border bg-surface px-3 py-2 text-ui-base">
        <Checkbox
          checked={cleanData}
          onCheckedChange={(checked) => setCleanData(checked === true)}
          disabled={busy}
          className="mt-0.5"
        />
        <span>
          <span className="block font-medium text-foreground">
            {intl.formatMessage({ id: "settings.projects.cleanDataLabel" })}
          </span>
          <span className="block text-foreground-subtle">
            {intl.formatMessage({ id: "settings.projects.cleanDataHint" })}
          </span>
        </span>
      </label>

      {entries.length === 0 ? (
        <p className="text-ui-base text-foreground-subtle">
          {intl.formatMessage({ id: "settings.projects.empty" })}
        </p>
      ) : (
        <div className="flex flex-col gap-2">
          <SettingsResourceGroupHeader
            title={intl.formatMessage({ id: "settings.projects.listTitle" })}
            count={entries.length}
            actions={
              <label className="flex items-center gap-2 text-ui-base text-foreground-subtle">
                <Checkbox
                  checked={allSelected ? true : someSelected ? "indeterminate" : false}
                  onCheckedChange={(checked) => toggleAll(checked === true)}
                  disabled={busy}
                />
                {intl.formatMessage({ id: "settings.projects.selectAll" })}
              </label>
            }
          />
          <SettingsResourceList
            items={entries}
            getKey={(entry) => entry.key}
            renderItem={(entry) => {
              const checked = selectedKeys.has(entry.key);
              return (
                <div className="flex items-center gap-3 px-3 py-2.5">
                  <Checkbox
                    checked={checked}
                    onCheckedChange={(next) => toggleOne(entry.key, next === true)}
                    disabled={busy}
                    aria-label={intl.formatMessage(
                      { id: "settings.projects.selectProject" },
                      { name: entry.label },
                    )}
                  />
                  {entry.remote ? (
                    <Cloud className="size-4 shrink-0 text-foreground-subtle" />
                  ) : (
                    <Folder className="size-4 shrink-0 text-foreground-subtle" />
                  )}
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-ui-base font-medium text-foreground">
                      {entry.label}
                    </div>
                    <div className="truncate font-mono text-ui-xs text-foreground-subtlest">
                      {entry.workspacePath}
                    </div>
                  </div>
                  {entry.openTabIds.length > 0 ? (
                    <span className="rounded bg-surface px-1.5 py-0.5 text-ui-xs text-foreground-subtle">
                      {intl.formatMessage({ id: "settings.projects.openBadge" })}
                    </span>
                  ) : null}
                  {entry.remote ? (
                    <span className="rounded bg-surface px-1.5 py-0.5 text-ui-xs text-foreground-subtle">
                      {intl.formatMessage({ id: "settings.projects.remoteBadge" })}
                    </span>
                  ) : null}
                </div>
              );
            }}
          />
        </div>
      )}
    </div>
  );
}
