/**
 * GitHub 变更请求（只读）DTO。
 *
 * 只承载 `gh` CLI 能稳定产出的摘要字段：不建模 checks 的逐项明细和 review 正文，
 * 避免把 gh 的 JSON 形状泄漏到 UI 契约里。
 */

export type GithubChangeRequestState = "open" | "closed" | "merged" | "draft";

export type GithubChangeRequestReviewDecision =
  | "approved"
  | "changes-requested"
  | "review-required"
  | "none";

export interface GithubChangeRequestCheckSummary {
  total: number;
  success: number;
  failure: number;
  pending: number;
}

export interface GithubChangeRequestSummary {
  number: number;
  title: string;
  url: string;
  state: GithubChangeRequestState;
  headRefName: string;
  baseRefName: string;
  author: string | null;
  isDraft: boolean;
  updatedAt: string | null;
  reviewDecision: GithubChangeRequestReviewDecision;
  checks: GithubChangeRequestCheckSummary;
}

export type GithubChangeRequestUnavailableReason =
  | "gh-not-installed"
  | "gh-not-authenticated"
  | "github-not-configured"
  | "not-github-repository"
  | "timeout"
  | "unknown";

export type GithubChangeRequestSource = "api" | "gh";

export type GithubChangeRequestListResult =
  | {
      available: true;
      /** 本次数据的来源：ZCode GitHub 账号 API 或本机 gh CLI。 */
      source: GithubChangeRequestSource;
      repository: string | null;
      pullRequests: GithubChangeRequestSummary[];
    }
  | {
      available: false;
      reason: GithubChangeRequestUnavailableReason;
      message: string;
    };

export interface GithubChangeRequestListRequest {
  workspacePath: string;
}
