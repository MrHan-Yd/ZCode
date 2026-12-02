package ports

import (
	"context"

	"zcode-native/internal/contracts"
)

// GitRepositoryReader 只读取 Node Git 服务拥有的仓库事实。
type GitRepositoryReader interface {
	GetRepositorySummary(context.Context, contracts.GitTarget) (contracts.GitRepositorySummary, error)
	GetWorkspaceRepositoryInfo(context.Context, contracts.GitTarget) (contracts.GitWorkspaceRepositoryInfo, error)
	Refresh(context.Context, contracts.GitTarget) (contracts.GitRefreshResult, error)
	GetChanges(context.Context, contracts.GitTarget, contracts.GitSourceID) ([]contracts.GitFileChange, error)
	GetDiff(context.Context, contracts.GitTarget, contracts.GitSourceID, string) (contracts.GitDiffResult, error)
	GetBranchComparison(context.Context, contracts.GitTarget) (contracts.GitBranchComparison, error)
	GetIgnoredPaths(context.Context, contracts.GitTarget, []string) ([]string, error)
	GetIdentity(context.Context, contracts.GitTarget) (contracts.GitIdentity, error)
}

type GitHistoryReader interface {
	GetLocalBranches(context.Context, contracts.GitTarget) (contracts.GitLocalBranchList, error)
	GetCommitGraph(context.Context, contracts.GitTarget, contracts.GitGraphQuery) (contracts.GitGraphResult, error)
	GetCommitGraphFilterOptions(context.Context, contracts.GitTarget) (contracts.GitGraphFilterOptions, error)
}

type GitMutations interface {
	StagePaths(context.Context, contracts.GitTarget, []string) error
	UnstagePaths(context.Context, contracts.GitTarget, []string) error
	DiscardPaths(context.Context, contracts.GitTarget, []string, bool) error
	SwitchBranch(context.Context, contracts.GitTarget, string) (contracts.GitBranchMutationResult, error)
	CreateBranchAndSwitch(context.Context, contracts.GitTarget, string, string) (contracts.GitBranchMutationResult, error)
	Commit(context.Context, contracts.GitTarget, contracts.GitCommitRequest) (contracts.GitCommitResult, error)
	Push(context.Context, contracts.GitTarget) (contracts.GitPushResult, error)
	Pull(context.Context, contracts.GitTarget) (contracts.GitPullResult, error)
}

type GitMessageGenerator interface {
	GenerateCommitMessage(context.Context, contracts.GitTarget, contracts.GitGenerateRequest) (contracts.GitGenerateResult, error)
	GetModelCatalog(context.Context) (contracts.GitModelCatalog, error)
	SetCommitMessageSelection(context.Context, *contracts.DraftModelSelection) error
}

type GitService interface {
	GitRepositoryReader
	GitHistoryReader
	GitMutations
	GitMessageGenerator
}

// GitWatchPlatform 读取目标 Host 的平台，不能用 UI 所在系统代替远端能力。
type GitWatchPlatform interface {
	GetGitHostPlatform(context.Context) (string, error)
}

// FileTreeChangeSource 提供 Git 唯一 owner 的派生快照；文件树不另存 Git 基线。
type FileTreeChangeSource interface {
	FileChangesSnapshot(contracts.WorkspaceScope) contracts.GitFileChangesSnapshot
}
