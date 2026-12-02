package contracts

import (
	"fmt"
	"strings"
)

type GitSourceID string

const (
	GitSourceUnstaged GitSourceID = "unstaged"
	GitSourceStaged   GitSourceID = "staged"
	GitSourceBranch   GitSourceID = "branch"
	GitSourceLastTurn GitSourceID = "last-turn"
)

func (s GitSourceID) Valid() bool {
	return s == GitSourceUnstaged || s == GitSourceStaged || s == GitSourceBranch || s == GitSourceLastTurn
}

func (s GitSourceID) Writable() bool { return s == GitSourceUnstaged || s == GitSourceStaged }

type GitTarget struct {
	WorkspacePath     string `json:"workspacePath"`
	WorkspaceIdentity string `json:"workspaceIdentity,omitempty"`
	RemoteSessionID   string `json:"remoteSessionId,omitempty"`
}

func (t GitTarget) Key() string { return IdentityKey(t.WorkspaceIdentity, t.WorkspacePath) }

func (t GitTarget) Validate() error {
	if strings.TrimSpace(t.WorkspacePath) == "" || strings.ContainsAny(t.WorkspacePath, "\x00\r\n") {
		return fmt.Errorf("Git 工作区路径无效")
	}
	if t.RemoteSessionID != "" && strings.TrimSpace(t.WorkspaceIdentity) == "" {
		return fmt.Errorf("远程 Git 目标需要 workspaceIdentity")
	}
	return nil
}

func GitTargetFromScope(scope WorkspaceScope) GitTarget {
	return GitTarget{WorkspacePath: scope.WorkspacePath, WorkspaceIdentity: scope.WorkspaceIdentity}
}

type GitWatchPath struct {
	Path      string `json:"path"`
	Recursive bool   `json:"recursive"`
}

type GitRepositorySummary struct {
	WorkspacePath         string         `json:"workspacePath"`
	RepoRoot              string         `json:"repoRoot"`
	WorkspaceInRepoPath   string         `json:"workspaceInRepoPath"`
	AutoRefreshWatchPaths []GitWatchPath `json:"autoRefreshWatchPaths"`
	BranchName            *string        `json:"branchName"`
	TrackingBranchName    *string        `json:"trackingBranchName"`
	HeadRefType           string         `json:"headRefType"`
	Ahead                 int            `json:"ahead"`
	Behind                int            `json:"behind"`
	IsDirty               bool           `json:"isDirty"`
	IsGitAvailable        bool           `json:"isGitAvailable"`
	IsRepository          bool           `json:"isRepository"`
}

func (s GitRepositorySummary) Validate() error {
	if strings.TrimSpace(s.WorkspacePath) == "" || (s.HeadRefType != "branch" && s.HeadRefType != "detached") || s.Ahead < 0 || s.Behind < 0 {
		return fmt.Errorf("Git 仓库摘要无效")
	}
	if s.IsRepository && (s.RepoRoot == "" || s.WorkspaceInRepoPath == "") {
		return fmt.Errorf("Git 仓库摘要缺少根路径")
	}
	for _, watch := range s.AutoRefreshWatchPaths {
		if strings.TrimSpace(watch.Path) == "" {
			return fmt.Errorf("Git watcher 缺少路径")
		}
	}
	return nil
}

func (s GitRepositorySummary) Available() bool { return s.IsGitAvailable && s.IsRepository }
func (s GitRepositorySummary) CanPush() bool {
	// 原版只 trim 分支名；非空上游必须有 ahead，不能把空白上游当作无上游开放推送。
	return s.Available() && s.HeadRefType == "branch" && strings.TrimSpace(GitString(s.BranchName)) != "" && (GitString(s.TrackingBranchName) == "" || s.Ahead > 0)
}
func (s GitRepositorySummary) CanPull() bool {
	return s.Available() && s.HeadRefType == "branch" && strings.TrimSpace(GitString(s.BranchName)) != "" && strings.TrimSpace(GitString(s.TrackingBranchName)) != ""
}

func GitString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

type GitFileChange struct {
	Path                  string `json:"path"`
	RepoRelativePath      string `json:"repoRelativePath"`
	WorkspaceRelativePath string `json:"workspaceRelativePath"`
	X                     string `json:"x,omitempty"`
	Y                     string `json:"y,omitempty"`
	Kind                  string `json:"kind"`
	Section               string `json:"section"`
	Added                 int    `json:"added"`
	Removed               int    `json:"removed"`
	IsStaged              bool   `json:"isStaged"`
	IsUntracked           bool   `json:"isUntracked"`
	IsConflicted          bool   `json:"isConflicted"`
}

func (c GitFileChange) Validate() error {
	if c.Path == "" || c.RepoRelativePath == "" || c.WorkspaceRelativePath == "" || c.Added < 0 || c.Removed < 0 {
		return fmt.Errorf("Git 文件变更无效")
	}
	switch c.Kind {
	case "modified", "added", "deleted", "renamed":
	default:
		return fmt.Errorf("未知 Git 变更类型 %q", c.Kind)
	}
	switch c.Section {
	case "staged", "unstaged", "untracked", "conflicted", "branch", "last-turn":
		return nil
	default:
		return fmt.Errorf("未知 Git 变更分区 %q", c.Section)
	}
}

func (c GitFileChange) StatusLabel() string {
	if c.IsConflicted {
		return "!"
	}
	if c.IsUntracked {
		return "U"
	}
	switch c.Kind {
	case "added":
		return "A"
	case "deleted":
		return "D"
	case "renamed":
		return "R"
	default:
		return "M"
	}
}

type GitIdentity struct {
	UserName    *string `json:"userName"`
	UserEmail   *string `json:"userEmail"`
	NameSource  *string `json:"nameSource"`
	EmailSource *string `json:"emailSource"`
	ScopeLabel  *string `json:"scopeLabel,omitempty"`
}

type GitBranchComparison struct {
	BaseRef         *string         `json:"baseRef"`
	HeadRef         *string         `json:"headRef"`
	ComparisonLabel *string         `json:"comparisonLabel"`
	Changes         []GitFileChange `json:"changes"`
}

type GitRefreshResult struct {
	Summary          GitRepositorySummary `json:"summary"`
	Identity         *GitIdentity         `json:"identity"`
	UnstagedChanges  []GitFileChange      `json:"unstagedChanges"`
	StagedChanges    []GitFileChange      `json:"stagedChanges"`
	BranchComparison *GitBranchComparison `json:"branchComparison"`
}

func (r GitRefreshResult) Validate() error {
	if err := r.Summary.Validate(); err != nil {
		return err
	}
	groups := [][]GitFileChange{r.UnstagedChanges, r.StagedChanges}
	if r.BranchComparison != nil {
		groups = append(groups, r.BranchComparison.Changes)
	}
	for _, group := range groups {
		for _, file := range group {
			if err := file.Validate(); err != nil {
				return err
			}
		}
	}
	return nil
}

type GitDiffResult struct {
	Path          string  `json:"path"`
	Availability  string  `json:"availability"`
	Patch         *string `json:"patch"`
	BeforeContent *string `json:"beforeContent"`
	AfterContent  *string `json:"afterContent"`
	Summary       *string `json:"summary,omitempty"`
}

func (r GitDiffResult) Validate() error {
	if r.Path == "" {
		return fmt.Errorf("Git diff 缺少路径")
	}
	switch r.Availability {
	case "patch":
		if r.Patch == nil {
			return fmt.Errorf("Git patch 缺少内容")
		}
	case "binary", "truncated", "unavailable":
	default:
		return fmt.Errorf("未知 Git diff 状态 %q", r.Availability)
	}
	return nil
}

type GitWorkspaceRepositoryInfo struct {
	WorkspacePath  string `json:"workspacePath"`
	Kind           string `json:"kind"`
	IsGitAvailable bool   `json:"isGitAvailable"`
}
