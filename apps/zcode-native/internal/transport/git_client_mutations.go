package transport

import (
	"context"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
)

var gitBranchMutationWire = gitWireObject(map[string]gitWireRule{
	"ok": gitWireBool, "action": gitWireEnum("switch", "create-and-switch"), "branchName": gitWireNullString,
	"didChange": gitWireBool, "created": gitWireBool, "summary": gitSummaryWire,
	"issues": gitWireArray(gitWireObject(map[string]gitWireRule{
		"code":    gitWireEnum("invalid-branch-name", "branch-already-exists", "target-branch-not-found", "tracked-changes-would-be-overwritten", "untracked-changes-would-be-overwritten", "conflicts-present", "operation-in-progress", "branch-in-other-worktree", "unknown"),
		"message": gitWireName, "paths": gitWireOptional(gitWireArray(gitWireName)), "detail": gitWireOptional(gitWireNullString),
	})),
})

var gitCommitWire = gitWireObject(map[string]gitWireRule{"commitHash": gitWireName, "summary": gitSummaryWire})
var gitPushWire = gitWireObject(map[string]gitWireRule{
	"branchName": gitWireNullString, "trackingBranchName": gitWireNullString, "remoteName": gitWireNullString,
	"setUpstream": gitWireBool, "summary": gitSummaryWire,
})
var gitPullWire = gitWireObject(map[string]gitWireRule{
	"branchName": gitWireNullString, "trackingBranchName": gitWireNullString, "remoteName": gitWireNullString,
	"updated": gitWireBool, "commitCount": gitWireNullable(gitWireCount), "fileCount": gitWireNullable(gitWireCount),
	"added": gitWireNullable(gitWireCount), "removed": gitWireNullable(gitWireCount), "summary": gitSummaryWire,
})

func (c *GitClient) StagePaths(ctx context.Context, target contracts.GitTarget, paths []string) error {
	return c.mutatePaths(ctx, target, "stagePaths", paths, nil)
}

func (c *GitClient) UnstagePaths(ctx context.Context, target contracts.GitTarget, paths []string) error {
	return c.mutatePaths(ctx, target, "unstagePaths", paths, nil)
}

func (c *GitClient) DiscardPaths(ctx context.Context, target contracts.GitTarget, paths []string, staged bool) error {
	return c.mutatePaths(ctx, target, "discardPaths", paths, map[string]any{"staged": staged})
}

func (c *GitClient) mutatePaths(ctx context.Context, target contracts.GitTarget, method string, paths []string, fields map[string]any) error {
	params, err := gitTargetParams(target, false)
	if err != nil {
		return err
	}
	if err := gitInputPaths(paths, true); err != nil {
		return err
	}
	params["paths"] = paths
	for name, value := range fields {
		params[name] = value
	}
	raw, err := c.gitCall(ctx, method, params)
	if err != nil {
		return err
	}
	return gitDecodeVoid(raw)
}

func (c *GitClient) SwitchBranch(ctx context.Context, target contracts.GitTarget, branchName string) (contracts.GitBranchMutationResult, error) {
	return c.mutateBranch(ctx, target, "switchBranch", "switch", branchName, "")
}

func (c *GitClient) CreateBranchAndSwitch(ctx context.Context, target contracts.GitTarget, branchName, startPoint string) (contracts.GitBranchMutationResult, error) {
	return c.mutateBranch(ctx, target, "createBranchAndSwitch", "create-and-switch", branchName, startPoint)
}

func (c *GitClient) mutateBranch(ctx context.Context, target contracts.GitTarget, method, action, branchName, startPoint string) (contracts.GitBranchMutationResult, error) {
	if _, err := gitTargetParams(target, false); err != nil {
		return contracts.GitBranchMutationResult{}, err
	}
	if err := gitInputText(branchName, "分支名"); err != nil {
		return contracts.GitBranchMutationResult{}, err
	}
	fields := map[string]any{"branchName": branchName}
	if action == "switch" {
		fields = map[string]any{"targetBranchName": branchName}
	}
	if startPoint != "" {
		if err := gitInputText(startPoint, "分支起点"); err != nil {
			return contracts.GitBranchMutationResult{}, err
		}
		fields["startPoint"] = startPoint
	}
	result, err := gitQuery[contracts.GitBranchMutationResult](c, ctx, target, method, false, fields, gitBranchMutationWire)
	if err == nil {
		err = result.Validate()
	}
	if err == nil && result.Action != action {
		err = fmt.Errorf("Git 分支响应 action 与请求不一致")
	}
	if err != nil {
		return contracts.GitBranchMutationResult{}, err
	}
	return result, nil
}

func (c *GitClient) Commit(ctx context.Context, target contracts.GitTarget, request contracts.GitCommitRequest) (contracts.GitCommitResult, error) {
	if _, err := gitTargetParams(target, false); err != nil {
		return contracts.GitCommitResult{}, err
	}
	if strings.TrimSpace(request.Message) == "" || strings.ContainsRune(request.Message, 0) {
		return contracts.GitCommitResult{}, fmt.Errorf("Git 提交信息无效")
	}
	fields := map[string]any{"message": request.Message}
	if request.Paths != nil {
		// Node 把 [] 当成全索引提交；明确的空勾选集必须拒绝，nil 才表示公开的全索引流程。
		if err := gitInputPaths(request.Paths, true); err != nil {
			return contracts.GitCommitResult{}, err
		}
		fields["paths"] = request.Paths
	}
	if request.StagedOnly {
		fields["stagedOnly"] = true
	}
	result, err := gitQuery[contracts.GitCommitResult](c, ctx, target, "commit", false, fields, gitCommitWire)
	if err == nil {
		err = result.Summary.Validate()
	}
	if err != nil {
		return contracts.GitCommitResult{}, err
	}
	return result, nil
}

func (c *GitClient) Push(ctx context.Context, target contracts.GitTarget) (contracts.GitPushResult, error) {
	result, err := gitQuery[contracts.GitPushResult](c, ctx, target, "push", false, nil, gitPushWire)
	if err == nil {
		err = result.Summary.Validate()
	}
	if err != nil {
		return contracts.GitPushResult{}, err
	}
	return result, nil
}

func (c *GitClient) Pull(ctx context.Context, target contracts.GitTarget) (contracts.GitPullResult, error) {
	result, err := gitQuery[contracts.GitPullResult](c, ctx, target, "pull", false, nil, gitPullWire)
	if err == nil {
		err = result.Summary.Validate()
	}
	if err != nil {
		return contracts.GitPullResult{}, err
	}
	return result, nil
}
