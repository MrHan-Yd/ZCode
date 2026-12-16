import { useCallback, useMemo, useState } from "react";
import { FolderGit2, GitBranch, Plus, RefreshCw, Trash2 } from "lucide-react";
import type { GitWorktreeInfo } from "@zcode/shared";
import { Button } from "@/components/ui/button.js";
import { Input } from "@/components/ui/input.js";
import { Spinner } from "@/components/ui/spinner.js";
import { toast } from "@/components/ui/toast.js";
import { useConfirmDialog } from "@/hooks/useConfirmDialog.js";
import { useZCodeIntl } from "@/i18n/IntlProvider.js";
import { logger } from "@/logger.js";
import { getPathLeaf } from "@/lib/path.js";
import {
  selectLinkedWorktrees,
  suggestWorktreeBranchName,
} from "@/managed-worktrees/worktreeManagement.js";
import {
  SettingsResourceGroupHeader,
  SettingsResourceList,
} from "@/settings/SettingsResourceGroup.js";
import type { WorktreeProject } from "@/managed-worktrees/worktreeManagement.js";
import type { WorktreeProjectState } from "@/settings/useManagedWorktrees.js";
import { useManagedWorktrees } from "@/settings/useManagedWorktrees.js";
import { useTabStore } from "@/store/TabStoreProvider.js";
import { useZCodeSessionStore } from "@/store/zcodeSessionStore.js";
import type { WorkspaceTabState } from "@/store/tabStore.js";

function worktreeDisplayName(worktree: GitWorktreeInfo): string {
  return worktree.branchName || getPathLeaf(worktree.path) || worktree.path;
}

export function WorktreesSettingsSection({
  workspaceTabs,
}: {
  workspaceTabs: WorkspaceTabState[];
}) {
  const { intl } = useZCodeIntl();
  const confirmDialog = useConfirmDialog();
  const { states, refresh, createWorktree, removeWorktree, pruneWorktrees } =
    useManagedWorktrees(workspaceTabs);
  const [branchDraftByProject, setBranchDraftByProject] = useState<Record<string, string>>({});
  const [actionErrorByProject, setActionErrorByProject] = useState<
    Record<string, { key: string; detail: string | null }>
  >({});

  const createTab = useTabStore((state) => state.addTab);
  const startDraft = useZCodeSessionStore((state) => state.startDraft);

  const sortedStates = useMemo(
    () => [...states].sort((left, right) => left.project.label.localeCompare(right.project.label)),
    [states],
  );

  const setActionError = useCallback(
    (projectKey: string, error: { key: string; detail: string | null } | null) => {
      setActionErrorByProject((current) => {
        if (!error) {
          if (!(projectKey in current)) return current;
          const { [projectKey]: _removed, ...rest } = current;
          return rest;
        }
        return { ...current, [projectKey]: error };
      });
    },
    [],
  );

  const handleCreate = useCallback(
    async (state: WorktreeProjectState) => {
      const projectKey = state.project.key;
      const branchDraft = (branchDraftByProject[projectKey] ?? "").trim();
      const branchName =
        branchDraft ||
        suggestWorktreeBranchName(
          getPathLeaf(state.project.workspacePath),
          state.worktrees.map((worktree) => worktree.branchName),
        );
      setActionError(projectKey, null);
      const result = await createWorktree(projectKey, { branchName, name: branchName });
      if (!result.ok) {
        setActionError(projectKey, {
          key: result.errorKey ?? "settings.worktrees.error.gitFailed",
          detail: result.detail,
        });
        return;
      }
      setBranchDraftByProject((current) => ({ ...current, [projectKey]: "" }));
    },
    [branchDraftByProject, createWorktree, setActionError],
  );

  const handleRemove = useCallback(
    async (state: WorktreeProjectState, worktree: GitWorktreeInfo) => {
      const projectKey = state.project.key;
      const title = worktreeDisplayName(worktree);
      const firstConfirmed = await confirmDialog({
        title: intl.formatMessage({ id: "settings.worktrees.removeTitle" }, { name: title }),
        description: worktree.isDirty
          ? intl.formatMessage({ id: "settings.worktrees.removeDirtyDescription" })
          : intl.formatMessage({ id: "settings.worktrees.removeDescription" }),
        confirmLabel: intl.formatMessage({ id: "settings.worktrees.remove" }),
        cancelLabel: intl.formatMessage({ id: "common.cancel" }),
        confirmVariant: "destructive",
      });
      if (!firstConfirmed) return;
      setActionError(projectKey, null);
      const result = await removeWorktree(projectKey, worktree.path, worktree.isDirty);
      if (!result.ok) {
        setActionError(projectKey, {
          key: result.errorKey ?? "settings.worktrees.error.gitFailed",
          detail: result.detail,
        });
        return;
      }
      toast(
        intl.formatMessage({ id: "settings.worktrees.removed" }, { name: title }),
        { variant: "info" },
      );
    },
    [confirmDialog, intl, removeWorktree, setActionError],
  );

  const handlePrune = useCallback(
    async (state: WorktreeProjectState) => {
      const projectKey = state.project.key;
      setActionError(projectKey, null);
      const result = await pruneWorktrees(projectKey);
      if (!result.ok) {
        setActionError(projectKey, {
          key: result.errorKey ?? "settings.worktrees.error.gitFailed",
          detail: null,
        });
      }
    },
    [pruneWorktrees, setActionError],
  );

  const handleOpen = useCallback(
    (project: WorktreeProject, worktree: GitWorktreeInfo) => {
      if (project.remote) {
        setActionError(project.key, {
          key: "settings.worktrees.error.openRemoteUnsupported",
          detail: null,
        });
        return;
      }
      try {
        createTab(worktree.path, { workspacePurpose: "project" });
        startDraft(worktree.path);
      } catch (error) {
        logger.error("[WorktreesSettingsSection] 打开 worktree 失败", { error });
        setActionError(project.key, {
          key: "settings.worktrees.error.gitFailed",
          detail: error instanceof Error ? error.message : String(error),
        });
      }
    },
    [createTab, setActionError, startDraft],
  );

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <FolderGit2 className="size-5 text-foreground-subtle" />
          <h2 className="text-ui-lg font-medium text-foreground">
            {intl.formatMessage({ id: "settings.worktrees.title" })}
          </h2>
        </div>
        <Button type="button" variant="outline" onClick={() => void refresh()}>
          <RefreshCw className="size-4" />
          {intl.formatMessage({ id: "common.refresh" })}
        </Button>
      </div>
      <p className="text-ui-base text-foreground-subtle">
        {intl.formatMessage({ id: "settings.worktrees.description" })}
      </p>

      {sortedStates.length === 0 ? (
        <p className="text-ui-base text-foreground-subtle">
          {intl.formatMessage({ id: "settings.worktrees.noProjects" })}
        </p>
      ) : null}

      {sortedStates.map((state) => {
        const projectKey = state.project.key;
        const linked = selectLinkedWorktrees(state.worktrees);
        const actionError = actionErrorByProject[projectKey];
        return (
          <section key={projectKey} className="flex flex-col gap-3">
            <SettingsResourceGroupHeader
              title={`${state.project.label}${state.project.remote ? ` · ${intl.formatMessage({ id: "settings.worktrees.remoteBadge" })}` : ""}`}
              count={linked.length}
              actions={
                <div className="flex flex-wrap items-center gap-2">
                  <Input
                    value={branchDraftByProject[projectKey] ?? ""}
                    onChange={(event) =>
                      setBranchDraftByProject((current) => ({
                        ...current,
                        [projectKey]: event.target.value,
                      }))
                    }
                    placeholder={intl.formatMessage({ id: "settings.worktrees.branchPlaceholder" })}
                    aria-label={intl.formatMessage({ id: "settings.worktrees.branchPlaceholder" })}
                    disabled={state.busy || state.loading || state.unsupported}
                    className="h-8 w-52"
                  />
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={state.busy || state.loading || state.unsupported}
                    onClick={() => void handleCreate(state)}
                  >
                    {state.busy ? (
                      <Spinner className="size-4" />
                    ) : (
                      <Plus className="size-4" />
                    )}
                    {intl.formatMessage({ id: "settings.worktrees.create" })}
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={state.busy || state.loading || state.unsupported}
                    onClick={() => void handlePrune(state)}
                  >
                    <Trash2 className="size-4" />
                    {intl.formatMessage({ id: "settings.worktrees.prune" })}
                  </Button>
                </div>
              }
            />

            {state.loading && state.worktrees.length === 0 ? (
              <div className="flex items-center gap-2 px-1 text-ui-base text-foreground-subtle">
                <Spinner className="size-4" />
                {intl.formatMessage({ id: "settings.worktrees.loading" })}
              </div>
            ) : state.unsupported || state.errorKey ? (
              <div className="rounded-lg border border-border bg-surface px-3 py-2 text-ui-base text-foreground-subtle">
                <div>{intl.formatMessage({ id: state.errorKey ?? "settings.worktrees.error.gitFailed" })}</div>
                {state.errorDetail ? (
                  <div className="mt-1 break-all font-mono text-ui-xs text-foreground-subtlest">
                    {state.errorDetail}
                  </div>
                ) : null}
              </div>
            ) : linked.length === 0 ? (
              <p className="px-1 text-ui-base text-foreground-subtle">
                {intl.formatMessage({ id: "settings.worktrees.empty" })}
              </p>
            ) : (
              <SettingsResourceList
                items={linked}
                getKey={(worktree) => worktree.path}
                renderItem={(worktree) => (
                  <div className="flex flex-wrap items-center gap-3 px-3 py-2.5">
                    <GitBranch className="size-4 shrink-0 text-foreground-subtle" />
                    <div className="min-w-0 flex-1">
                      <div className="flex min-w-0 items-center gap-2">
                        <span className="truncate text-ui-base font-medium text-foreground">
                          {worktreeDisplayName(worktree)}
                        </span>
                        {worktree.isDirty ? (
                          <span className="rounded bg-warning/15 px-1.5 py-0.5 text-ui-xs text-warning">
                            {intl.formatMessage({ id: "settings.worktrees.dirty" })}
                          </span>
                        ) : null}
                        {worktree.isMissing || worktree.isPrunable ? (
                          <span className="rounded bg-surface px-1.5 py-0.5 text-ui-xs text-foreground-subtle">
                            {intl.formatMessage({ id: "settings.worktrees.missing" })}
                          </span>
                        ) : null}
                        {worktree.isLocked ? (
                          <span className="rounded bg-surface px-1.5 py-0.5 text-ui-xs text-foreground-subtle">
                            {intl.formatMessage({ id: "settings.worktrees.locked" })}
                          </span>
                        ) : null}
                      </div>
                      <div className="truncate font-mono text-ui-xs text-foreground-subtlest">
                        {worktree.path}
                      </div>
                    </div>
                    <div className="flex items-center gap-1.5">
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        disabled={state.busy || worktree.isMissing}
                        onClick={() => handleOpen(state.project, worktree)}
                      >
                        {intl.formatMessage({ id: "settings.worktrees.open" })}
                      </Button>
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        className="text-destructive hover:text-destructive"
                        disabled={state.busy}
                        onClick={() => void handleRemove(state, worktree)}
                      >
                        {intl.formatMessage({ id: "settings.worktrees.remove" })}
                      </Button>
                    </div>
                  </div>
                )}
              />
            )}

            {actionError ? (
              <div className="rounded-lg border border-destructive/40 bg-destructive/10 px-3 py-2 text-ui-base text-destructive">
                <div>{intl.formatMessage({ id: actionError.key })}</div>
                {actionError.detail ? (
                  <div className="mt-1 break-all font-mono text-ui-xs">{actionError.detail}</div>
                ) : null}
              </div>
            ) : null}
          </section>
        );
      })}
    </div>
  );
}
