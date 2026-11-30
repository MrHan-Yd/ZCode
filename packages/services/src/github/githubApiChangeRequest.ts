import type {
  GithubChangeRequestListRequest,
  GithubChangeRequestSummary,
} from "@zcode/shared";
import type { IGithubTokenProvider } from "./githubTokenProvider.js";
import {
  mapPullRequestState,
  mapReviewDecision,
  summarizeChecks,
} from "./githubChangeRequest.js";

const DEFAULT_API_BASE_URL = "https://api.github.com/graphql";
const DEFAULT_TIMEOUT_MS = 15_000;
const MAX_PULL_REQUESTS = 20;
const MAX_CHECK_CONTEXTS = 50;

const PULL_REQUEST_QUERY = `
query ZCodeChangeRequests($owner: String!, $repo: String!, $first: Int!) {
  repository(owner: $owner, name: $repo) {
    nameWithOwner
    pullRequests(
      first: $first
      states: [OPEN, CLOSED, MERGED]
      orderBy: { field: UPDATED_AT, direction: DESC }
    ) {
      nodes {
        number
        title
        url
        state
        isDraft
        headRefName
        baseRefName
        updatedAt
        reviewDecision
        author { login }
        commits(last: 1) {
          nodes {
            commit {
              statusCheckRollup {
                contexts(first: ${MAX_CHECK_CONTEXTS}) {
                  nodes {
                    __typename
                    ... on CheckRun { conclusion status }
                    ... on StatusContext { state }
                  }
                }
              }
            }
          }
        }
      }
    }
  }
}
`;

export type GithubApiUnavailableReason = "no-token" | "unauthorized" | "network" | "unknown";

export type GithubApiListOutcome =
  | {
      kind: "ok";
      result: {
        available: true;
        source: "api";
        repository: string | null;
        pullRequests: GithubChangeRequestSummary[];
      };
    }
  | { kind: "not-github-repository"; message: string }
  | { kind: "unavailable"; reason: GithubApiUnavailableReason; message: string };

export interface GithubApiChangeRequest {
  list(params: GithubChangeRequestListRequest): Promise<GithubApiListOutcome>;
}

export type GithubApiTokenProvider = Pick<
  IGithubTokenProvider,
  "getAccessToken" | "refreshAfterRejectedToken"
>;

export interface GithubApiChangeRequestOptions {
  tokenProvider: GithubApiTokenProvider;
  /** 从 workspace 的 git remote 解析 `owner/repo`；非 GitHub 返回 null。 */
  resolveRepository: (workspacePath: string) => Promise<string | null>;
  fetchImpl?: typeof fetch;
  apiBaseUrl?: string;
  timeoutMs?: number;
}

interface GraphqlCheckNode {
  __typename?: string;
  conclusion?: string | null;
  state?: string | null;
}

interface GraphqlPullRequestNode {
  number?: unknown;
  title?: unknown;
  url?: unknown;
  state?: unknown;
  isDraft?: unknown;
  headRefName?: unknown;
  baseRefName?: unknown;
  updatedAt?: unknown;
  reviewDecision?: unknown;
  author?: { login?: string | null } | null;
  commits?: {
    nodes?: Array<{
      commit?: {
        statusCheckRollup?: { contexts?: { nodes?: GraphqlCheckNode[] | null } | null } | null;
      } | null;
    }>;
  } | null;
}

interface GraphqlPayload {
  data?: {
    repository?: {
      nameWithOwner?: unknown;
      pullRequests?: { nodes?: GraphqlPullRequestNode[] | null } | null;
    } | null;
  } | null;
  errors?: Array<{ message?: unknown }>;
}

function asString(value: unknown): string {
  return typeof value === "string" ? value : "";
}

function collectChecks(node: GraphqlPullRequestNode): GraphqlCheckNode[] {
  const commit = node.commits?.nodes?.[0]?.commit;
  const contexts = commit?.statusCheckRollup?.contexts?.nodes ?? [];
  return contexts.filter((item): item is GraphqlCheckNode => Boolean(item));
}

/** 解析 GraphQL 响应；形状非法时返回 null，由调用方降级。 */
export function parseGithubGraphqlPullRequests(payload: unknown): {
  repository: string;
  pullRequests: GithubChangeRequestSummary[];
} | null {
  if (!payload || typeof payload !== "object") return null;
  const parsed = payload as GraphqlPayload;
  const repository = parsed.data?.repository;
  if (!repository) return null;
  const nameWithOwner = asString(repository.nameWithOwner);
  const nodes = repository.pullRequests?.nodes ?? [];
  if (!nameWithOwner || !Array.isArray(nodes)) return null;

  const pullRequests: GithubChangeRequestSummary[] = [];
  for (const node of nodes) {
    const number = typeof node.number === "number" ? node.number : Number(node.number);
    if (!Number.isFinite(number)) continue;
    const isDraft = node.isDraft === true;
    pullRequests.push({
      number,
      title: asString(node.title),
      url: asString(node.url),
      state: mapPullRequestState(node.state, isDraft),
      headRefName: asString(node.headRefName),
      baseRefName: asString(node.baseRefName),
      author: node.author?.login ?? null,
      isDraft,
      updatedAt: typeof node.updatedAt === "string" ? node.updatedAt : null,
      reviewDecision: mapReviewDecision(node.reviewDecision),
      checks: summarizeChecks(collectChecks(node)),
    });
  }
  return { repository: nameWithOwner, pullRequests };
}

function isRateLimited(messages: string[]): boolean {
  return messages.some((message) => /rate limit/i.test(message));
}

function graphqlErrorMessage(payload: unknown): string[] {
  if (!payload || typeof payload !== "object") return [];
  const errors = (payload as GraphqlPayload).errors;
  if (!Array.isArray(errors)) return [];
  return errors.map((error) => asString(error?.message)).filter(Boolean);
}

export function createGithubApiChangeRequest(
  options: GithubApiChangeRequestOptions,
): GithubApiChangeRequest {
  const fetchImpl = options.fetchImpl ?? globalThis.fetch;
  const apiBaseUrl = options.apiBaseUrl ?? DEFAULT_API_BASE_URL;
  const timeoutMs = options.timeoutMs ?? DEFAULT_TIMEOUT_MS;

  async function request(
    token: string,
    owner: string,
    repo: string,
  ): Promise<{ status: number; payload: unknown }> {
    const response = await fetchImpl(apiBaseUrl, {
      method: "POST",
      headers: {
        accept: "application/vnd.github+json",
        authorization: `Bearer ${token}`,
        "content-type": "application/json",
        "user-agent": "ZCode",
      },
      body: JSON.stringify({
        query: PULL_REQUEST_QUERY,
        variables: { owner, repo, first: MAX_PULL_REQUESTS },
      }),
      signal: AbortSignal.timeout(timeoutMs),
    });
    let payload: unknown = null;
    try {
      payload = await response.json();
    } catch {
      payload = null;
    }
    return { status: response.status, payload };
  }

  return {
    async list(params: GithubChangeRequestListRequest): Promise<GithubApiListOutcome> {
      const repository = await options.resolveRepository(params.workspacePath);
      if (!repository) {
        return {
          kind: "not-github-repository",
          message: "No GitHub remote (origin) was found for this workspace.",
        };
      }
      const [owner, repo] = repository.split("/");
      if (!owner || !repo) {
        return {
          kind: "not-github-repository",
          message: "GitHub remote is not in owner/repo form.",
        };
      }

      const tokenResult = await options.tokenProvider.getAccessToken();
      if (tokenResult.status !== "ok") {
        return { kind: "unavailable", reason: "no-token", message: tokenResult.status };
      }

      let token = tokenResult.token;
      let response: { status: number; payload: unknown };
      try {
        response = await request(token, owner, repo);
        if (response.status === 401) {
          const refreshed = await options.tokenProvider.refreshAfterRejectedToken(token);
          if (refreshed.status !== "ok") {
            return { kind: "unavailable", reason: "unauthorized", message: "GitHub token rejected." };
          }
          token = refreshed.token;
          response = await request(token, owner, repo);
        }
      } catch (error) {
        return {
          kind: "unavailable",
          reason: "network",
          message: error instanceof Error ? error.message : String(error),
        };
      }

      if (response.status === 401 || response.status === 403) {
        return {
          kind: "unavailable",
          reason: "unauthorized",
          message: `GitHub API returned HTTP ${response.status}.`,
        };
      }
      if (response.status < 200 || response.status >= 300) {
        return {
          kind: "unavailable",
          reason: "unknown",
          message: `GitHub API returned HTTP ${response.status}.`,
        };
      }

      const messages = graphqlErrorMessage(response.payload);
      if (messages.length > 0) {
        if (messages.some((message) => /could not resolve to a repository/i.test(message))) {
          // git origin 是 github.com，但 API 看不到仓库：最常见的是私有仓库缺少
          // 当前 token 的 repo 权限。不能直接判成“非 GitHub 仓库”，交给 gh 兜底。
          return { kind: "unavailable", reason: "unauthorized", message: messages.join("; ") };
        }
        if (isRateLimited(messages)) {
          return { kind: "unavailable", reason: "network", message: messages.join("; ") };
        }
        return { kind: "unavailable", reason: "unknown", message: messages.join("; ") };
      }

      const parsed = parseGithubGraphqlPullRequests(response.payload);
      if (!parsed) {
        return { kind: "unavailable", reason: "unknown", message: "Unexpected GitHub response." };
      }
      return {
        kind: "ok",
        result: {
          available: true,
          source: "api",
          repository: parsed.repository,
          pullRequests: parsed.pullRequests,
        },
      };
    },
  };
}
