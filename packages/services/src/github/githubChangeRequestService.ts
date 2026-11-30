import type {
  GithubChangeRequestListRequest,
  GithubChangeRequestListResult,
} from "@zcode/shared";
import type { IGithubChangeRequestService } from "./githubChangeRequest.js";
import { classifyGhFailure, parsePullRequestListJson } from "./githubChangeRequest.js";
import type { GithubApiChangeRequest, GithubApiListOutcome } from "./githubApiChangeRequest.js";
import type { GhCommandProvider } from "./providers/ghCommandProvider.js";

const PR_LIST_FIELDS = [
  "number",
  "title",
  "url",
  "state",
  "isDraft",
  "headRefName",
  "baseRefName",
  "author",
  "updatedAt",
  "reviewDecision",
  "statusCheckRollup",
].join(",");

export interface GithubChangeRequestServiceOptions {
  provider: GhCommandProvider;
  /**
   * GitHub API 数据源（使用 ZCode 的 GitHub 账号 token）。
   * 存在时优先使用；不可用时回退到本机 gh CLI。
   */
  api?: GithubApiChangeRequest;
}

export function createGithubChangeRequestService(
  options: GithubChangeRequestServiceOptions,
): IGithubChangeRequestService {
  const { provider, api } = options;

  async function listWithGh(
    params: GithubChangeRequestListRequest,
  ): Promise<GithubChangeRequestListResult> {
    let binary: string | null;
    try {
      binary = await provider.resolveGhBinary();
    } catch {
      binary = null;
    }
    if (!binary) {
      return {
        available: false,
        reason: "gh-not-installed",
        message: "GitHub CLI (gh) is not installed on this host.",
      };
    }

    const repoResult = await provider.run(["repo", "view", "--json", "nameWithOwner"], {
      cwd: params.workspacePath,
    });
    if (repoResult.exitCode !== 0 || repoResult.timedOut) {
      return {
        available: false,
        reason: classifyGhFailure(repoResult.stderr, repoResult.timedOut),
        message: repoResult.stderr.trim() || "GitHub repository information is unavailable.",
      };
    }

    let repository: string | null = null;
    try {
      const parsed = JSON.parse(repoResult.stdout) as { nameWithOwner?: unknown };
      repository = typeof parsed.nameWithOwner === "string" ? parsed.nameWithOwner : null;
    } catch {
      repository = null;
    }

    const listResult = await provider.run(
      ["pr", "list", "--state", "all", "--limit", "20", "--json", PR_LIST_FIELDS],
      { cwd: params.workspacePath },
    );
    if (listResult.exitCode !== 0 || listResult.timedOut) {
      return {
        available: false,
        reason: classifyGhFailure(listResult.stderr, listResult.timedOut),
        message: listResult.stderr.trim() || "Failed to list pull requests.",
      };
    }

    return {
      available: true,
      source: "gh",
      repository,
      pullRequests: parsePullRequestListJson(listResult.stdout),
    };
  }

  return {
    async list(params: GithubChangeRequestListRequest): Promise<GithubChangeRequestListResult> {
      let apiOutcome: GithubApiListOutcome | null = null;
      if (api) {
        try {
          apiOutcome = await api.list(params);
        } catch (error) {
          apiOutcome = {
            kind: "unavailable",
            reason: "unknown",
            message: error instanceof Error ? error.message : String(error),
          };
        }
        if (apiOutcome.kind === "ok") {
          return apiOutcome.result;
        }
        if (apiOutcome.kind === "not-github-repository") {
          return {
            available: false,
            reason: "not-github-repository",
            message: apiOutcome.message,
          };
        }
      }

      const ghResult = await listWithGh(params);
      if (ghResult.available) {
        return ghResult;
      }
      // API 与 gh 都不可用时，给出可操作的合并提示，而不是只说 gh 没装。
      if (
        apiOutcome?.kind === "unavailable" &&
        (ghResult.reason === "gh-not-installed" || ghResult.reason === "gh-not-authenticated")
      ) {
        return {
          available: false,
          reason: "github-not-configured",
          message: `${apiOutcome.message}; ${ghResult.message}`,
        };
      }
      return ghResult;
    },
  };
}
