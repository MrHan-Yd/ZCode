package contracts

import (
	"fmt"
	"sort"
	"strings"
)

type GitCommitFile struct {
	GitFileChange
	Group                string
	HasUnstagedRemainder bool
}

type GitCommitMode struct {
	Paths         []string
	WorktreePaths []string
	StagedPaths   []string
	StagedOnly    bool
}

func BuildGitCommitFiles(staged, unstaged []GitFileChange, sessionPaths []string, summary GitRepositorySummary) []GitCommitFile {
	unstagedByPath := map[string]bool{}
	for _, file := range unstaged {
		unstagedByPath[NormalizePathKey(file.Path)] = true
	}
	stagedByPath := map[string]bool{}
	files := []GitCommitFile{}
	for _, file := range staged {
		key := NormalizePathKey(file.Path)
		if stagedByPath[key] || !GitFileInSessionScope(file, sessionPaths, summary) {
			continue
		}
		stagedByPath[key] = true
		files = append(files, GitCommitFile{file, "staged", unstagedByPath[key]})
	}
	for _, file := range unstaged {
		key := NormalizePathKey(file.Path)
		if stagedByPath[key] || !GitFileInSessionScope(file, sessionPaths, summary) {
			continue
		}
		group := "changes"
		if file.IsUntracked {
			group = "untracked"
		}
		files = append(files, GitCommitFile{file, group, false})
		stagedByPath[key] = true
	}
	sort.Slice(files, func(i, j int) bool { return files[i].RepoRelativePath < files[j].RepoRelativePath })
	return files
}

func GitFileInSessionScope(file GitFileChange, sessionPaths []string, summary GitRepositorySummary) bool {
	if len(sessionPaths) == 0 {
		return true
	}
	candidates := map[string]bool{}
	for _, path := range sessionPaths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		candidates[gitScopePath(path)] = true
		for _, base := range []string{summary.RepoRoot, summary.WorkspacePath} {
			if relative, ok := gitStripScopeBase(path, base); ok && relative != "" {
				candidates[gitScopePath(relative)] = true
			}
		}
		prefix := gitScopePath(summary.WorkspaceInRepoPath)
		if prefix != "" && prefix != "." && !strings.HasPrefix(gitScopePath(path), prefix+"/") {
			candidates[gitScopePath(prefix+"/"+gitScopePath(path))] = true
		}
	}
	return len(candidates) == 0 || candidates[gitScopePath(file.Path)] || candidates[gitScopePath(file.RepoRelativePath)] || candidates[gitScopePath(file.WorkspaceRelativePath)]
}

func gitScopePath(path string) string {
	// 提交范围沿用原版 ./ 与反斜杠别名，不改变通用文件树路径键的含义。
	return strings.TrimRight(strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(path), "\\", "/"), "./"), "/")
}

func gitStripScopeBase(path, base string) (string, bool) {
	path = strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(path), "\\", "/"), "/")
	base = strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(base), "\\", "/"), "/")
	if path == "" || base == "" {
		return "", false
	}
	if strings.EqualFold(path, base) {
		return "", true
	}
	// 原版只对基路径比较忽略大小写，保留相对后缀的真实拼写。
	prefix := base + "/"
	if len(path) >= len(prefix) && strings.EqualFold(path[:len(prefix)], prefix) {
		return path[len(prefix):], true
	}
	return "", false
}

func ResolveGitCommitMode(files []GitCommitFile, excluded map[string]bool) GitCommitMode {
	mode := GitCommitMode{}
	for _, file := range files {
		if excluded[NormalizePathKey(file.Path)] {
			continue
		}
		mode.Paths = append(mode.Paths, file.Path)
		if file.Group != "staged" {
			mode.WorktreePaths = append(mode.WorktreePaths, file.Path)
		}
		if file.Group == "staged" && file.HasUnstagedRemainder {
			mode.StagedPaths = append(mode.StagedPaths, file.Path)
		}
	}
	mode.StagedOnly = len(mode.WorktreePaths) == 0 || len(mode.StagedPaths) > 0
	return mode
}

func GitSelectionKey(paths []string) string {
	set := map[string]bool{}
	for _, path := range paths {
		set[NormalizePathKey(path)] = true
	}
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return strings.Join(keys, "\x00")
}

type GitCommitRequest struct {
	Message    string   `json:"message"`
	Paths      []string `json:"paths,omitempty"`
	StagedOnly bool     `json:"stagedOnly,omitempty"`
}

type GitCommitResult struct {
	CommitHash string               `json:"commitHash"`
	Summary    GitRepositorySummary `json:"summary"`
}

type GitConversationMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type GitConversationContext struct {
	SessionID           string                   `json:"sessionId,omitempty"`
	OmittedMessageCount int                      `json:"omittedMessageCount,omitempty"`
	Messages            []GitConversationMessage `json:"messages"`
}

type GitGenerateRequest struct {
	Locale                  string                  `json:"locale,omitempty"`
	IncludeUnstaged         bool                    `json:"includeUnstaged"`
	CurrentSessionFilePaths []string                `json:"currentSessionFilePaths,omitempty"`
	ExcludePaths            []string                `json:"excludePaths,omitempty"`
	StagedPaths             []string                `json:"stagedPaths,omitempty"`
	ConversationContext     *GitConversationContext `json:"conversationContext,omitempty"`
	Selection               *DraftModelSelection    `json:"-"`
}

func (r GitGenerateRequest) Validate() error {
	if r.Selection != nil {
		if err := r.Selection.Validate(); err != nil {
			return err
		}
	}
	if r.Locale != "" && r.Locale != "zh-CN" && r.Locale != "en-US" {
		return fmt.Errorf("Git 提交信息语言无效")
	}
	if r.ConversationContext != nil {
		for _, message := range r.ConversationContext.Messages {
			if message.Role != "user" && message.Role != "assistant" {
				return fmt.Errorf("Git 会话上下文角色无效")
			}
		}
	}
	return nil
}

type GitGenerateResult struct {
	Message    string `json:"message"`
	ProviderID string `json:"providerId"`
	Model      string `json:"model"`
}

type GitPushResult struct {
	BranchName         *string              `json:"branchName"`
	TrackingBranchName *string              `json:"trackingBranchName"`
	RemoteName         *string              `json:"remoteName"`
	SetUpstream        bool                 `json:"setUpstream"`
	Summary            GitRepositorySummary `json:"summary"`
}

type GitPullResult struct {
	BranchName         *string              `json:"branchName"`
	TrackingBranchName *string              `json:"trackingBranchName"`
	RemoteName         *string              `json:"remoteName"`
	Updated            bool                 `json:"updated"`
	CommitCount        *int                 `json:"commitCount"`
	FileCount          *int                 `json:"fileCount"`
	Added              *int                 `json:"added"`
	Removed            *int                 `json:"removed"`
	Summary            GitRepositorySummary `json:"summary"`
}

type GitModelOption struct {
	ProviderID   string
	ProviderName string
	ModelID      string
}

type GitModelCatalog struct {
	Revision            int
	Models              []GitModelOption
	PreferredSelection  *DraftModelSelection
	ConfiguredSelection *DraftModelSelection
}

type GitDataset struct {
	Source   GitSourceID
	Revision uint64
	Changes  []GitFileChange
}

type GitFileChangesSnapshot struct {
	Available bool
	Loading   bool
	Error     string
	Revision  uint64
	Changes   []GitFileChange
}
