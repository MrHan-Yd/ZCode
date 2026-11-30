import assert from "node:assert/strict";
import { normalize } from "node:path";
import test from "node:test";
import { parseWorktreePorcelain } from "../src/git/repo/gitWorktreeRepo.js";
import {
  classifyGhFailure,
  mapReviewDecision,
  parsePullRequestListJson,
  summarizeChecks,
} from "../src/github/githubChangeRequest.js";

test("worktree porcelain：解析主工作树、分支与 detached/prunable 标记", () => {
  const worktrees = parseWorktreePorcelain(
    [
      "worktree C:/repo",
      "HEAD 1111111",
      "branch refs/heads/main",
      "",
      "worktree C:/repo/.wt/feature",
      "HEAD 2222222",
      "branch refs/heads/zcode/20260101-120000-abcd",
      "",
      "worktree C:/repo/.wt/detached",
      "HEAD 3333333",
      "detached",
      "prunable gitdir file points to non-existent location",
    ].join("\n"),
  );

  assert.equal(worktrees.length, 3);
  assert.deepEqual(worktrees[0], {
    path: normalize("C:/repo"),
    head: "1111111",
    branch: "main",
    isDetached: false,
    isMain: true,
    isPrunable: false,
  });
  assert.equal(worktrees[1]?.branch, "zcode/20260101-120000-abcd");
  assert.equal(worktrees[1]?.isMain, false);
  assert.equal(worktrees[2]?.isDetached, true);
  assert.equal(worktrees[2]?.isPrunable, true);
});

test("worktree porcelain：空输出与 bare 记录被忽略", () => {
  assert.deepEqual(parseWorktreePorcelain(""), []);
  assert.deepEqual(parseWorktreePorcelain("worktree C:/bare\nbare\n"), []);
});

test("PR list：解析 gh --json 输出并汇总 checks / review", () => {
  const pullRequests = parsePullRequestListJson(
    JSON.stringify([
      {
        number: 12,
        title: "Add worktree sessions",
        url: "https://github.com/acme/repo/pull/12",
        state: "OPEN",
        isDraft: true,
        headRefName: "zcode/feature",
        baseRefName: "main",
        author: { login: "octocat" },
        updatedAt: "2026-11-30T10:00:00Z",
        reviewDecision: "REVIEW_REQUIRED",
        statusCheckRollup: [
          { conclusion: "SUCCESS" },
          { conclusion: "FAILURE" },
          { conclusion: null, status: "IN_PROGRESS" },
          { state: "PENDING" },
        ],
      },
    ]),
  );

  assert.equal(pullRequests.length, 1);
  const pullRequest = pullRequests[0]!;
  assert.equal(pullRequest.state, "draft");
  assert.equal(pullRequest.author, "octocat");
  assert.equal(pullRequest.reviewDecision, "review-required");
  assert.deepEqual(pullRequest.checks, {
    total: 4,
    success: 1,
    failure: 1,
    pending: 2,
  });
});

test("PR list：非法 JSON 与缺字段条目降级为空，不抛错", () => {
  assert.deepEqual(parsePullRequestListJson("not json"), []);
  assert.deepEqual(parsePullRequestListJson(""), []);
  assert.deepEqual(parsePullRequestListJson(JSON.stringify([{ title: "no number" }])), []);
});

test("review decision 映射覆盖四种稳定值", () => {
  assert.equal(mapReviewDecision("APPROVED"), "approved");
  assert.equal(mapReviewDecision("CHANGES_REQUESTED"), "changes-requested");
  assert.equal(mapReviewDecision("REVIEW_REQUIRED"), "review-required");
  assert.equal(mapReviewDecision(""), "none");
  assert.equal(mapReviewDecision(undefined), "none");
});

test("checks 汇总：无 rollup 时为零，status context 按 state 归类", () => {
  assert.deepEqual(summarizeChecks(null), {
    total: 0,
    success: 0,
    failure: 0,
    pending: 0,
  });
  assert.deepEqual(
    summarizeChecks([{ state: "SUCCESS" }, { state: "FAILURE" }, { state: "PENDING" }]),
    { total: 3, success: 1, failure: 1, pending: 1 },
  );
});

test("gh 失败分类：未登录、非仓库、超时与未知", () => {
  assert.equal(classifyGhFailure("HTTP 401: Bad credentials", false), "gh-not-authenticated");
  assert.equal(
    classifyGhFailure("none of the git remotes configured for this repository", false),
    "not-github-repository",
  );
  assert.equal(classifyGhFailure("anything", true), "timeout");
  assert.equal(classifyGhFailure("boom", false), "unknown");
});
