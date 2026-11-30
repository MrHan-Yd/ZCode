import type {
  GithubChangeRequestCheckSummary,
  GithubChangeRequestListRequest,
  GithubChangeRequestListResult,
  GithubChangeRequestReviewDecision,
  GithubChangeRequestState,
  GithubChangeRequestSummary,
  GithubChangeRequestUnavailableReason,
} from "@zcode/shared";
import { ServiceChannels } from "@zcode/shared";
import { createServiceDescriptor } from "../descriptors.js";

export interface IGithubChangeRequestService {
  /** 只读列出仓库的变更请求；任何失败都返回 available=false 而不是抛错。 */
  list(params: GithubChangeRequestListRequest): Promise<GithubChangeRequestListResult>;
}

export const IGithubChangeRequestService = createServiceDescriptor<IGithubChangeRequestService>(
  ServiceChannels.GithubChangeRequest,
);

export type {
  GithubChangeRequestListResult,
  GithubChangeRequestSummary,
  GithubChangeRequestUnavailableReason,
};

interface RawCheckRollupItem {
  conclusion?: string | null;
  state?: string | null;
}

interface RawPullRequest {
  number?: unknown;
  title?: unknown;
  url?: unknown;
  state?: unknown;
  isDraft?: unknown;
  headRefName?: unknown;
  baseRefName?: unknown;
  author?: { login?: string | null } | null;
  updatedAt?: unknown;
  reviewDecision?: unknown;
  statusCheckRollup?: RawCheckRollupItem[] | null;
}

function asString(value: unknown): string {
  return typeof value === "string" ? value : "";
}

export function mapPullRequestState(value: unknown, isDraft: boolean): GithubChangeRequestState {
  if (isDraft) return "draft";
  const normalized = asString(value).toLowerCase();
  if (normalized === "merged" || normalized === "closed" || normalized === "open") {
    return normalized;
  }
  return "closed";
}

export function mapReviewDecision(value: unknown): GithubChangeRequestReviewDecision {
  const normalized = asString(value).toUpperCase();
  if (normalized === "APPROVED") return "approved";
  if (normalized === "CHANGES_REQUESTED") return "changes-requested";
  if (normalized === "REVIEW_REQUIRED") return "review-required";
  return "none";
}

export function summarizeChecks(items: RawCheckRollupItem[] | null | undefined): GithubChangeRequestCheckSummary {
  const summary: GithubChangeRequestCheckSummary = {
    total: 0,
    success: 0,
    failure: 0,
    pending: 0,
  };
  if (!items || items.length === 0) {
    return summary;
  }
  summary.total = items.length;
  for (const item of items) {
    if (typeof item.state === "string") {
      const state = item.state.toUpperCase();
      if (state === "SUCCESS") summary.success += 1;
      else if (state === "PENDING" || state === "EXPECTED") summary.pending += 1;
      else summary.failure += 1;
      continue;
    }
    const conclusion = typeof item.conclusion === "string" ? item.conclusion.toUpperCase() : "";
    if (!conclusion) {
      summary.pending += 1;
    } else if (
      conclusion === "FAILURE" ||
      conclusion === "TIMED_OUT" ||
      conclusion === "CANCELLED" ||
      conclusion === "ACTION_REQUIRED" ||
      conclusion === "STARTUP_FAILURE"
    ) {
      summary.failure += 1;
    } else {
      summary.success += 1;
    }
  }
  return summary;
}

/**
 * 解析 `gh pr list --json` 输出。gh 在无 PR 时输出 `[]`；字段缺失按空值降级，
 * 但不伪造 PR 条目。
 */
export function parsePullRequestListJson(stdout: string): GithubChangeRequestSummary[] {
  const trimmed = stdout.trim();
  if (!trimmed) return [];
  let parsed: unknown;
  try {
    parsed = JSON.parse(trimmed);
  } catch {
    return [];
  }
  if (!Array.isArray(parsed)) return [];
  const result: GithubChangeRequestSummary[] = [];
  for (const entry of parsed) {
    if (!entry || typeof entry !== "object") continue;
    const raw = entry as RawPullRequest;
    const number = typeof raw.number === "number" ? raw.number : Number(raw.number);
    if (!Number.isFinite(number)) continue;
    const isDraft = raw.isDraft === true;
    result.push({
      number,
      title: asString(raw.title),
      url: asString(raw.url),
      state: mapPullRequestState(raw.state, isDraft),
      headRefName: asString(raw.headRefName),
      baseRefName: asString(raw.baseRefName),
      author: raw.author?.login ?? null,
      isDraft,
      updatedAt: typeof raw.updatedAt === "string" ? raw.updatedAt : null,
      reviewDecision: mapReviewDecision(raw.reviewDecision),
      checks: summarizeChecks(raw.statusCheckRollup),
    });
  }
  return result;
}

export function classifyGhFailure(
  stderr: string,
  timedOut: boolean,
): GithubChangeRequestUnavailableReason {
  if (timedOut) return "timeout";
  const lower = stderr.toLowerCase();
  if (
    lower.includes("not logged in") ||
    lower.includes("not logged into") ||
    lower.includes("authentication") ||
    lower.includes("gh auth login") ||
    lower.includes("no oauth token") ||
    lower.includes("http 401") ||
    lower.includes("bad credentials")
  ) {
    return "gh-not-authenticated";
  }
  if (
    lower.includes("not a git repository") ||
    lower.includes("no git remotes") ||
    lower.includes("none of the git remotes") ||
    lower.includes("could not determine") ||
    lower.includes("no remote") ||
    lower.includes("could not resolve to a repository")
  ) {
    return "not-github-repository";
  }
  return "unknown";
}
