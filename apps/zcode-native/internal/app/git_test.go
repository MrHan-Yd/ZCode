package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type fakeGitService struct {
	ports.GitService
	mu                          sync.Mutex
	refresh                     func(context.Context, contracts.GitTarget) (contracts.GitRefreshResult, error)
	diff                        func(contracts.GitSourceID, string) (contracts.GitDiffResult, error)
	graph                       func(contracts.GitGraphQuery) (contracts.GitGraphResult, error)
	generate                    func(contracts.GitGenerateRequest) (contracts.GitGenerateResult, error)
	staged, unstaged, discarded [][]string
	committed                   []contracts.GitCommitRequest
	generated                   []contracts.GitGenerateRequest
	switchCalls                 []string
	switchBlocked               bool
	switchIssuePaths            []string
	mutationErr                 error
}

func gitTestTarget() contracts.GitTarget {
	return contracts.GitTarget{WorkspacePath: "/w", WorkspaceIdentity: "workspace-one"}
}
func gitTestFile(name, section string) contracts.GitFileChange {
	return contracts.GitFileChange{Path: "/w/" + name, RepoRelativePath: name, WorkspaceRelativePath: name, Kind: "modified", Section: section, IsStaged: section == "staged", Added: 1}
}
func gitTestRefresh() contracts.GitRefreshResult {
	branch := "main"
	return contracts.GitRefreshResult{Summary: contracts.GitRepositorySummary{WorkspacePath: "/w", RepoRoot: "/w", WorkspaceInRepoPath: ".", HeadRefType: "branch", BranchName: &branch, IsGitAvailable: true, IsRepository: true}, UnstagedChanges: []contracts.GitFileChange{gitTestFile("a.go", "unstaged")}}
}
func (f *fakeGitService) Refresh(ctx context.Context, target contracts.GitTarget) (contracts.GitRefreshResult, error) {
	if f.refresh != nil {
		return f.refresh(ctx, target)
	}
	return gitTestRefresh(), nil
}
func (f *fakeGitService) GetDiff(_ context.Context, _ contracts.GitTarget, source contracts.GitSourceID, path string) (contracts.GitDiffResult, error) {
	if f.diff != nil {
		return f.diff(source, path)
	}
	patch := "@@ -1 +1 @@\n-old\n+new"
	return contracts.GitDiffResult{Path: path, Availability: "patch", Patch: &patch}, nil
}
func (f *fakeGitService) StagePaths(_ context.Context, _ contracts.GitTarget, paths []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.staged = append(f.staged, append([]string(nil), paths...))
	return f.mutationErr
}
func (f *fakeGitService) UnstagePaths(_ context.Context, _ contracts.GitTarget, paths []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unstaged = append(f.unstaged, append([]string(nil), paths...))
	return f.mutationErr
}
func (f *fakeGitService) DiscardPaths(_ context.Context, _ contracts.GitTarget, paths []string, _ bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.discarded = append(f.discarded, append([]string(nil), paths...))
	return f.mutationErr
}
func (f *fakeGitService) Commit(_ context.Context, _ contracts.GitTarget, request contracts.GitCommitRequest) (contracts.GitCommitResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.committed = append(f.committed, request)
	return contracts.GitCommitResult{CommitHash: "abc", Summary: gitTestRefresh().Summary}, f.mutationErr
}
func (f *fakeGitService) GenerateCommitMessage(_ context.Context, _ contracts.GitTarget, request contracts.GitGenerateRequest) (contracts.GitGenerateResult, error) {
	f.mu.Lock()
	f.generated = append(f.generated, request)
	f.mu.Unlock()
	if f.generate != nil {
		return f.generate(request)
	}
	return contracts.GitGenerateResult{Message: "feat: change", ProviderID: "p", Model: "m"}, nil
}
func (f *fakeGitService) GetModelCatalog(context.Context) (contracts.GitModelCatalog, error) {
	return contracts.GitModelCatalog{}, nil
}
func (f *fakeGitService) SetCommitMessageSelection(context.Context, *contracts.DraftModelSelection) error {
	return nil
}
func (f *fakeGitService) GetCommitGraph(_ context.Context, _ contracts.GitTarget, query contracts.GitGraphQuery) (contracts.GitGraphResult, error) {
	if f.graph != nil {
		return f.graph(query)
	}
	return contracts.GitGraphResult{}, nil
}
func (f *fakeGitService) GetCommitGraphFilterOptions(context.Context, contracts.GitTarget) (contracts.GitGraphFilterOptions, error) {
	return contracts.GitGraphFilterOptions{}, nil
}
func (f *fakeGitService) GetLocalBranches(context.Context, contracts.GitTarget) (contracts.GitLocalBranchList, error) {
	return contracts.GitLocalBranchList{HeadRefType: "branch"}, nil
}
func (f *fakeGitService) Push(context.Context, contracts.GitTarget) (contracts.GitPushResult, error) {
	return contracts.GitPushResult{}, nil
}
func (f *fakeGitService) Pull(context.Context, contracts.GitTarget) (contracts.GitPullResult, error) {
	return contracts.GitPullResult{}, nil
}
func (f *fakeGitService) SwitchBranch(_ context.Context, _ contracts.GitTarget, name string) (contracts.GitBranchMutationResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.switchCalls = append(f.switchCalls, name)
	result := contracts.GitBranchMutationResult{OK: !f.switchBlocked, Action: "switch", BranchName: &name, DidChange: !f.switchBlocked, Summary: gitTestRefresh().Summary}
	if f.switchBlocked {
		result.Issues = []contracts.GitBranchIssue{{Code: "tracked-changes-would-be-overwritten", Message: "tracked changes block switching", Paths: append([]string(nil), f.switchIssuePaths...)}}
	}
	return result, nil
}

func TestGitBranchAssistStagesIssuePathsAndReportsBlockedRetry(t *testing.T) {
	f := &fakeGitService{switchBlocked: true, switchIssuePaths: []string{"blocked.go"}}
	c, key := openTestGit(t, f)
	if err := c.SwitchBranch(key, "feature"); err != nil {
		t.Fatal(err)
	}
	waitGit(t, func() bool { return c.View(key).Busy == "" && len(c.View(key).BranchIssues) == 1 })
	if !c.OpenBranchAssist(key) {
		t.Fatal("受阻切换应提供独立的提交辅助")
	}
	// 分支辅助即使没有人工消息也有独立默认说明；再次受阻必须保留失败，而不是显示成功。
	if err := c.SubmitCommit(key, false); err != nil {
		t.Fatal(err)
	}
	waitGit(t, func() bool { return c.View(key).Busy == "" && c.View(key).OperationMessage == "" })
	view := c.View(key)
	if view.OperationError == "" || !strings.Contains(view.OperationError, "分支切换仍受阻") {
		t.Fatalf("辅助重试仍受阻却未报告失败: %+v", view)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.committed) != 1 || f.committed[0].Paths != nil || f.committed[0].StagedOnly {
		t.Fatalf("分支辅助应提交完整索引: %#v", f.committed)
	}
	if len(f.staged) != 1 || !strings.Contains(strings.Join(f.staged[0], ","), "blocked.go") || !strings.Contains(strings.Join(f.staged[0], ","), "/w/a.go") {
		t.Fatalf("分支辅助应同时暂存问题路径与工作区改动: %#v", f.staged)
	}
}

func waitGit(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("Git 状态未在期限内收敛")
}
func openTestGit(t *testing.T, source *fakeGitService) (*GitController, string) {
	t.Helper()
	c := NewGitController(source, nil, nil)
	t.Cleanup(c.Close)
	target := gitTestTarget()
	if !c.Open(target) {
		t.Fatal("Open")
	}
	key := target.Key()
	waitGit(t, func() bool { return c.View(key).Loaded && !c.View(key).Loading })
	return c, key
}

func TestGitRefreshDropsLateSnapshot(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var mu sync.Mutex
	calls := 0
	f := &fakeGitService{refresh: func(context.Context, contracts.GitTarget) (contracts.GitRefreshResult, error) {
		mu.Lock()
		calls++
		call := calls
		mu.Unlock()
		result := gitTestRefresh()
		if call == 1 {
			close(started)
			<-release
			result.UnstagedChanges[0].Added = 99
		} else {
			result.UnstagedChanges[0].Added = 7
		}
		return result, nil
	}}
	c := NewGitController(f, nil, nil)
	defer c.Close()
	key := gitTestTarget().Key()
	c.Open(gitTestTarget())
	<-started
	c.Refresh(key)
	waitGit(t, func() bool { return c.View(key).Loaded })
	close(release)
	waitGit(t, func() bool { return !c.View(key).Loading })
	if got := c.View(key).Datasets[contracts.GitSourceUnstaged].Changes[0].Added; got != 7 {
		t.Fatalf("旧结果覆盖新值 %d", got)
	}
}

func TestGitDiscardCancelConfirmAndStaleRevision(t *testing.T) {
	f := &fakeGitService{}
	c, key := openTestGit(t, f)
	if err := c.RequestDiscard(key, contracts.GitSourceUnstaged, "/w/a.go"); err != nil {
		t.Fatal(err)
	}
	c.CancelDiscard(key)
	if err := c.ConfirmDiscard(key); err == nil {
		t.Fatal("取消后不能发送")
	}
	if err := c.RequestDiscard(key, contracts.GitSourceUnstaged, "/w/a.go"); err != nil {
		t.Fatal(err)
	}
	c.Refresh(key)
	waitGit(t, func() bool { return !c.View(key).Loading })
	if err := c.ConfirmDiscard(key); err == nil {
		t.Fatal("旧 revision 不能丢弃")
	}
	if err := c.RequestDiscard(key, contracts.GitSourceUnstaged, "/w/a.go"); err != nil {
		t.Fatal(err)
	}
	if err := c.ConfirmDiscard(key); err != nil {
		t.Fatal(err)
	}
	waitGit(t, func() bool { return c.View(key).Busy == "" && !c.View(key).Loading })
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.discarded) != 1 || f.discarded[0][0] != "/w/a.go" {
		t.Fatalf("discard = %#v", f.discarded)
	}
}

func TestGitActionsRejectReadonlyUnknownAndPreserveFailure(t *testing.T) {
	f := &fakeGitService{mutationErr: errors.New("index.lock permission denied")}
	c, key := openTestGit(t, f)
	if err := c.Stage(key, contracts.GitSourceBranch, "/w/a.go"); err == nil {
		t.Fatal("只读 source 不能 stage")
	}
	if err := c.Stage(key, contracts.GitSourceUnstaged, "/other/a.go"); err == nil {
		t.Fatal("不在 dataset 的路径不能 stage")
	}
	if err := c.Stage(key, contracts.GitSourceUnstaged, "/w/a.go"); err != nil {
		t.Fatal(err)
	}
	waitGit(t, func() bool { return c.View(key).Busy == "" && c.View(key).OperationError != "" })
	if c.View(key).OperationError != f.mutationErr.Error() {
		t.Fatal("真实错误丢失")
	}
}

func TestGitDiffSeparatesSourcesAndDropsOldRevision(t *testing.T) {
	f := &fakeGitService{refresh: func(context.Context, contracts.GitTarget) (contracts.GitRefreshResult, error) {
		result := gitTestRefresh()
		result.StagedChanges = []contracts.GitFileChange{gitTestFile("a.go", "staged")}
		return result, nil
	}}
	f.diff = func(source contracts.GitSourceID, path string) (contracts.GitDiffResult, error) {
		patch := string(source)
		return contracts.GitDiffResult{Path: path, Availability: "patch", Patch: &patch}, nil
	}
	c, key := openTestGit(t, f)
	for _, source := range []contracts.GitSourceID{contracts.GitSourceUnstaged, contracts.GitSourceStaged} {
		c.RequestDiff(key, source, "/w/a.go")
	}
	waitGit(t, func() bool {
		return c.Diff(key, contracts.GitSourceUnstaged, "/w/a.go").Result.Patch != nil && c.Diff(key, contracts.GitSourceStaged, "/w/a.go").Result.Patch != nil
	})
	if *c.Diff(key, contracts.GitSourceStaged, "/w/a.go").Result.Patch != "staged" {
		t.Fatal("source 缓存混用")
	}
	c.Refresh(key)
	waitGit(t, func() bool { return !c.View(key).Loading })
	if c.Diff(key, contracts.GitSourceStaged, "/w/a.go").Result.Patch != nil {
		t.Fatal("旧 revision diff 应失效")
	}
}
