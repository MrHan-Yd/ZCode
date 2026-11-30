import type {
  GithubChangeRequestListRequest,
  GithubChangeRequestListResult,
} from "@zcode/shared";
import type { IGithubChangeRequestService } from "./githubChangeRequest.js";
import { classifyGhFailure, parsePullRequestListJson } from "./githubChangeRequest.js";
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
}

export function createGithubChangeRequestService(
  options: GithubChangeRequestServiceOptions,
): IGithubChangeRequestService {
  const { provider } = options;

  return {
    async list(params: GithubChangeRequestListRequest): Promise<GithubChangeRequestListResult> {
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
        repository,
        pullRequests: parsePullRequestListJson(listResult.stdout),
      };
    },
  };
}
