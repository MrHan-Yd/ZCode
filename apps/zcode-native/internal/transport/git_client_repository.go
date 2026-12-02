package transport

import (
	"context"
	"fmt"

	"zcode-native/internal/contracts"
)

var gitSummaryWire = gitWireObject(map[string]gitWireRule{
	"workspacePath": gitWireName, "repoRoot": gitWireString, "workspaceInRepoPath": gitWireString,
	"autoRefreshWatchPaths": gitWireArray(gitWireObject(map[string]gitWireRule{"path": gitWireName, "recursive": gitWireBool})),
	"branchName":            gitWireNullString, "trackingBranchName": gitWireNullString,
	"headRefType": gitWireEnum("branch", "detached"), "ahead": gitWireCount, "behind": gitWireCount,
	"isDirty": gitWireBool, "isGitAvailable": gitWireBool, "isRepository": gitWireBool,
})

var gitChangeWire = gitWireObject(map[string]gitWireRule{
	"path": gitWireName, "repoRelativePath": gitWireName, "workspaceRelativePath": gitWireName,
	"x": gitWireOptional(gitWireString), "y": gitWireOptional(gitWireString),
	"kind":    gitWireEnum("modified", "added", "deleted", "renamed"),
	"section": gitWireEnum("staged", "unstaged", "untracked", "conflicted", "branch", "last-turn"),
	"added":   gitWireCount, "removed": gitWireCount,
	"isStaged": gitWireBool, "isUntracked": gitWireBool, "isConflicted": gitWireBool,
})

var gitIdentityWire = gitWireObject(map[string]gitWireRule{
	"userName": gitWireNullString, "userEmail": gitWireNullString,
	"nameSource": gitWireNullString, "emailSource": gitWireNullString,
	"scopeLabel": gitWireOptional(gitWireNullString),
})

var gitComparisonWire = gitWireObject(map[string]gitWireRule{
	"baseRef": gitWireNullString, "headRef": gitWireNullString, "comparisonLabel": gitWireNullString,
	"changes": gitWireArray(gitChangeWire),
})

var gitRefreshWire = gitWireObject(map[string]gitWireRule{
	"summary": gitSummaryWire, "identity": gitWireNullable(gitIdentityWire),
	"unstagedChanges": gitWireArray(gitChangeWire), "stagedChanges": gitWireArray(gitChangeWire),
	"branchComparison": gitWireNullable(gitComparisonWire),
})

var gitDiffWire = gitWireObject(map[string]gitWireRule{
	"path": gitWireName, "availability": gitWireEnum("patch", "binary", "truncated", "unavailable"),
	"patch": gitWireNullString, "beforeContent": gitWireNullString, "afterContent": gitWireNullString,
	"summary": gitWireOptional(gitWireNullString),
})

func (c *GitClient) GetRepositorySummary(ctx context.Context, target contracts.GitTarget) (contracts.GitRepositorySummary, error) {
	result, err := gitQuery[contracts.GitRepositorySummary](c, ctx, target, "getRepositorySummary", false, nil, gitSummaryWire)
	if err == nil {
		err = result.Validate()
	}
	if err != nil {
		return contracts.GitRepositorySummary{}, err
	}
	return result, nil
}

func (c *GitClient) GetWorkspaceRepositoryInfo(ctx context.Context, target contracts.GitTarget) (contracts.GitWorkspaceRepositoryInfo, error) {
	rule := gitWireObject(map[string]gitWireRule{
		"workspacePath": gitWireName, "kind": gitWireEnum("not-repository", "main-tree", "linked-worktree"), "isGitAvailable": gitWireBool,
	})
	return gitQuery[contracts.GitWorkspaceRepositoryInfo](c, ctx, target, "getWorkspaceRepositoryInfo", false, nil, rule)
}

func (c *GitClient) Refresh(ctx context.Context, target contracts.GitTarget) (contracts.GitRefreshResult, error) {
	result, err := gitQuery[contracts.GitRefreshResult](c, ctx, target, "refresh", false, map[string]any{
		"includeIdentity": true, "includeBranchComparison": true,
	}, gitRefreshWire)
	if err == nil {
		err = result.Validate()
	}
	if err == nil {
		err = gitValidateChanges(result.UnstagedChanges, contracts.GitSourceUnstaged)
	}
	if err == nil {
		err = gitValidateChanges(result.StagedChanges, contracts.GitSourceStaged)
	}
	if err == nil && result.BranchComparison != nil {
		err = gitValidateChanges(result.BranchComparison.Changes, contracts.GitSourceBranch)
	}
	if err != nil {
		return contracts.GitRefreshResult{}, err
	}
	return result, nil
}

func (c *GitClient) GetChanges(ctx context.Context, target contracts.GitTarget, source contracts.GitSourceID) ([]contracts.GitFileChange, error) {
	if _, err := gitTargetParams(target, false); err != nil {
		return nil, err
	}
	switch source {
	case contracts.GitSourceBranch:
		comparison, err := c.GetBranchComparison(ctx, target)
		return comparison.Changes, err
	case contracts.GitSourceLastTurn:
		// 原版 last-turn 尚无公开事实源；不能把它编码给只接受 staged/unstaged 的 getChanges。
		return []contracts.GitFileChange{}, nil
	case contracts.GitSourceUnstaged, contracts.GitSourceStaged:
	default:
		return nil, fmt.Errorf("Git 变更 source 无效")
	}
	changes, err := gitQuery[[]contracts.GitFileChange](c, ctx, target, "getChanges", false, map[string]any{"sourceId": source}, gitWireArray(gitChangeWire))
	if err == nil {
		err = gitValidateChanges(changes, source)
	}
	if err != nil {
		return nil, err
	}
	return changes, nil
}

func (c *GitClient) GetDiff(ctx context.Context, target contracts.GitTarget, source contracts.GitSourceID, path string) (contracts.GitDiffResult, error) {
	if _, err := gitTargetParams(target, false); err != nil {
		return contracts.GitDiffResult{}, err
	}
	if !source.Valid() {
		return contracts.GitDiffResult{}, fmt.Errorf("Git diff source 无效")
	}
	if source == contracts.GitSourceLastTurn {
		// Node getDiff 未实现 last-turn，传入后会落到 worktree 分支；拒绝以免混淆只读源。
		return contracts.GitDiffResult{}, contracts.NewDeniedError("当前 Git 服务没有 last-turn diff")
	}
	if err := gitInputText(path, "diff 路径"); err != nil {
		return contracts.GitDiffResult{}, err
	}
	result, err := gitQuery[contracts.GitDiffResult](c, ctx, target, "getDiff", false, map[string]any{"path": path, "sourceId": source}, gitDiffWire)
	if err == nil {
		err = result.Validate()
	}
	if err != nil {
		return contracts.GitDiffResult{}, err
	}
	return result, nil
}

func (c *GitClient) GetBranchComparison(ctx context.Context, target contracts.GitTarget) (contracts.GitBranchComparison, error) {
	result, err := gitQuery[contracts.GitBranchComparison](c, ctx, target, "getBranchComparison", false, nil, gitComparisonWire)
	if err == nil {
		err = gitValidateChanges(result.Changes, contracts.GitSourceBranch)
	}
	if err != nil {
		return contracts.GitBranchComparison{}, err
	}
	return result, nil
}

func (c *GitClient) GetIgnoredPaths(ctx context.Context, target contracts.GitTarget, paths []string) ([]string, error) {
	if err := gitInputPaths(paths, false); err != nil {
		return nil, err
	}
	return gitQuery[[]string](c, ctx, target, "getIgnoredPaths", false, map[string]any{"paths": contracts.NonNilSlice(paths)}, gitWireArray(gitWireName))
}

func (c *GitClient) GetIdentity(ctx context.Context, target contracts.GitTarget) (contracts.GitIdentity, error) {
	return gitQuery[contracts.GitIdentity](c, ctx, target, "getIdentity", false, nil, gitIdentityWire)
}
