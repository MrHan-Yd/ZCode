import { useMemo } from "react";
import { CheckCircle2, Clock3, ExternalLink, GitPullRequest, RefreshCw, X } from "lucide-react";
import type {
  GithubChangeRequestReviewDecision,
  GithubChangeRequestSummary,
} from "@zcode/shared";
import {
  TID_CHANGE_REQUEST_LIST,
  TID_CHANGE_REQUEST_PANE,
  TID_CHANGE_REQUEST_UNAVAILABLE,
} from "@zcode/shared";
import { Button } from "@/components/ui/button.js";
import { useZCodeIntl } from "@/i18n/IntlProvider.js";
import { useGithubChangeRequest } from "@/hooks/useGithubChangeRequest.js";
import { cn } from "@/components/lib/utils.js";

export interface ChangeRequestPaneProps {
  workspacePath: string;
  workspaceIdentity?: string | null;
  remoteSessionId?: string | null;
  branchName?: string | null;
  onClose(): void;
}

function stateLabelId(state: GithubChangeRequestSummary["state"]): string {
  return `changeRequest.state.${state}`;
}

function reviewLabelId(decision: GithubChangeRequestReviewDecision): string {
  if (decision === "approved") return "changeRequest.review.approved";
  if (decision === "changes-requested") return "changeRequest.review.changesRequested";
  if (decision === "review-required") return "changeRequest.review.reviewRequired";
  return "changeRequest.review.none";
}

function PullRequestRow({ pullRequest }: { pullRequest: GithubChangeRequestSummary }) {
  const { intl } = useZCodeIntl();
  const { checks } = pullRequest;
  return (
    <div className="rounded-xl border border-card-border bg-card px-3 py-2">
      <div className="flex items-start gap-2">
        <GitPullRequest className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <span className="truncate text-sm font-medium">{pullRequest.title}</span>
            <span className="shrink-0 rounded-md bg-surface px-1.5 py-0.5 text-[11px] text-muted-foreground">
              {intl.formatMessage({ id: stateLabelId(pullRequest.state) })}
            </span>
          </div>
          <div className="mt-0.5 truncate text-xs text-muted-foreground">
            #{pullRequest.number} · {pullRequest.headRefName} → {pullRequest.baseRefName}
            {pullRequest.author ? ` · ${pullRequest.author}` : ""}
          </div>
          <div className="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
            <span className="inline-flex items-center gap-1">
              <CheckCircle2 className="size-3.5" />
              {intl.formatMessage(
                { id: "changeRequest.checksSummary" },
                {
                  success: checks.success,
                  failure: checks.failure,
                  pending: checks.pending,
                },
              )}
            </span>
            <span
              className={cn(
                pullRequest.reviewDecision === "changes-requested" && "text-destructive",
              )}
            >
              {intl.formatMessage({ id: reviewLabelId(pullRequest.reviewDecision) })}
            </span>
            {pullRequest.state === "draft" ? (
              <span className="inline-flex items-center gap-1">
                <Clock3 className="size-3.5" />
                {intl.formatMessage({ id: "changeRequest.state.draft" })}
              </span>
            ) : null}
          </div>
        </div>
        {pullRequest.url ? (
          <a
            href={pullRequest.url}
            target="_blank"
            rel="noreferrer"
            title={intl.formatMessage({ id: "changeRequest.open" })}
            className="shrink-0 rounded-md p-1.5 text-muted-foreground hover:bg-surface hover:text-foreground"
          >
            <ExternalLink className="size-4" />
          </a>
        ) : null}
      </div>
    </div>
  );
}

/**
 * 变更请求面板（只读）。
 *
 * 数据来自 workspace Host 的 gh CLI；任何不可用都降级为提示，不阻塞会话。
 * UI 不缓存权威事实，刷新即重新查询。
 */
export function ChangeRequestPane({
  workspacePath,
  workspaceIdentity,
  remoteSessionId,
  branchName,
  onClose,
}: ChangeRequestPaneProps) {
  const { intl } = useZCodeIntl();
  const { state, refresh } = useGithubChangeRequest({
    workspacePath,
    workspaceIdentity,
    remoteSessionId,
  });

  const body = useMemo(() => {
    if (state.status === "loading") {
      return (
        <div className="px-3 py-6 text-center text-sm text-muted-foreground">
          {intl.formatMessage({ id: "changeRequest.pullRequests" })}…
        </div>
      );
    }
    if (state.status === "error") {
      return (
        <div
          className="rounded-xl border border-card-border bg-surface px-3 py-3 text-sm text-muted-foreground"
          data-testid={TID_CHANGE_REQUEST_UNAVAILABLE}
        >
          {state.message}
        </div>
      );
    }
    const result = state.result;
    if (!result.available) {
      return (
        <div
          className="rounded-xl border border-card-border bg-surface px-3 py-3 text-sm text-muted-foreground"
          data-testid={TID_CHANGE_REQUEST_UNAVAILABLE}
        >
          <div>{intl.formatMessage({ id: `changeRequest.unavailable.${result.reason}` })}</div>
          {result.message ? (
            <div className="mt-1 break-words text-[11px] opacity-70">{result.message}</div>
          ) : null}
        </div>
      );
    }
    if (result.pullRequests.length === 0) {
      return (
        <div className="px-3 py-6 text-center text-sm text-muted-foreground">
          {intl.formatMessage({ id: "changeRequest.empty" })}
        </div>
      );
    }
    return (
      <div className="flex flex-col gap-2" data-testid={TID_CHANGE_REQUEST_LIST}>
        {result.pullRequests.map((pullRequest) => (
          <PullRequestRow key={pullRequest.number} pullRequest={pullRequest} />
        ))}
      </div>
    );
  }, [intl, state]);

  const repository =
    state.status === "ready" && state.result.available ? state.result.repository : null;
  const source = state.status === "ready" && state.result.available ? state.result.source : null;

  return (
    <div className="flex h-full min-h-0 flex-col" data-testid={TID_CHANGE_REQUEST_PANE}>
      <div className="flex items-center gap-2 border-b border-card-border px-3 py-2">
        <GitPullRequest className="size-4 text-muted-foreground" />
        <span className="text-sm font-medium">
          {intl.formatMessage({ id: "changeRequest.title" })}
        </span>
        <span className="ml-auto" />
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          onClick={() => void refresh()}
          title={intl.formatMessage({ id: "changeRequest.refresh" })}
        >
          <RefreshCw className="size-4" />
        </Button>
        <Button type="button" variant="ghost" size="icon-sm" onClick={onClose} title="Close">
          <X className="size-4" />
        </Button>
      </div>
      <div className="flex flex-wrap gap-x-3 gap-y-1 px-3 pt-2 text-xs text-muted-foreground">
        {repository ? (
          <span>
            {intl.formatMessage({ id: "changeRequest.repository" })}: {repository}
          </span>
        ) : null}
        {branchName ? (
          <span>
            {intl.formatMessage({ id: "changeRequest.branch" })}: {branchName}
          </span>
        ) : null}
        {source ? (
          <span>{intl.formatMessage({ id: `changeRequest.source.${source}` })}</span>
        ) : null}
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto px-3 py-2">{body}</div>
    </div>
  );
}
