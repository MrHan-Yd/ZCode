import assert from "node:assert/strict";
import test from "node:test";
import { parseGithubGraphqlPullRequests } from "../src/github/githubApiChangeRequest.js";
import { parseGithubRepositoryFromRemoteUrl } from "../src/github/repositoryResolver.js";

test("git remote：识别 GitHub HTTPS / SSH / scp 形式", () => {
  assert.equal(
    parseGithubRepositoryFromRemoteUrl("https://github.com/acme/repo.git"),
    "acme/repo",
  );
  assert.equal(parseGithubRepositoryFromRemoteUrl("https://github.com/acme/repo"), "acme/repo");
  assert.equal(parseGithubRepositoryFromRemoteUrl("git@github.com:acme/repo.git"), "acme/repo");
  assert.equal(
    parseGithubRepositoryFromRemoteUrl("ssh://git@github.com/acme/repo.git"),
    "acme/repo",
  );
  assert.equal(
    parseGithubRepositoryFromRemoteUrl("https://github.com/acme/repo/tree/main"),
    "acme/repo",
  );
});

test("git remote：非 GitHub、空值与非法输入返回 null", () => {
  assert.equal(parseGithubRepositoryFromRemoteUrl("https://gitlab.com/acme/repo.git"), null);
  assert.equal(parseGithubRepositoryFromRemoteUrl("git@gitlab.com:acme/repo.git"), null);
  assert.equal(parseGithubRepositoryFromRemoteUrl("  "), null);
  assert.equal(parseGithubRepositoryFromRemoteUrl("not a url"), null);
});

test("GraphQL：解析 PR、checks 与 reviewDecision", () => {
  const parsed = parseGithubGraphqlPullRequests({
    data: {
      repository: {
        nameWithOwner: "acme/repo",
        pullRequests: {
          nodes: [
            {
              number: 7,
              title: "Worktree sessions",
              url: "https://github.com/acme/repo/pull/7",
              state: "OPEN",
              isDraft: false,
              headRefName: "zcode/feature",
              baseRefName: "main",
              updatedAt: "2026-11-30T10:00:00Z",
              reviewDecision: "APPROVED",
              author: { login: "octocat" },
              commits: {
                nodes: [
                  {
                    commit: {
                      statusCheckRollup: {
                        contexts: {
                          nodes: [
                            { __typename: "CheckRun", conclusion: "SUCCESS", status: "COMPLETED" },
                            { __typename: "CheckRun", conclusion: "FAILURE", status: "COMPLETED" },
                            { __typename: "StatusContext", state: "PENDING" },
                          ],
                        },
                      },
                    },
                  },
                ],
              },
            },
          ],
        },
      },
    },
  });

  assert.equal(parsed?.repository, "acme/repo");
  const pullRequest = parsed?.pullRequests[0];
  assert.equal(pullRequest?.number, 7);
  assert.equal(pullRequest?.state, "open");
  assert.equal(pullRequest?.reviewDecision, "approved");
  assert.deepEqual(pullRequest?.checks, { total: 3, success: 1, failure: 1, pending: 1 });
});

test("GraphQL：缺 repository 或 PR 节点时返回 null / 空列表", () => {
  assert.equal(parseGithubGraphqlPullRequests({ data: { repository: null } }), null);
  assert.equal(parseGithubGraphqlPullRequests(null), null);
  const empty = parseGithubGraphqlPullRequests({
    data: { repository: { nameWithOwner: "acme/repo", pullRequests: { nodes: [] } } },
  });
  assert.deepEqual(empty, { repository: "acme/repo", pullRequests: [] });
});
