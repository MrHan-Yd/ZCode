package workbench

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type gitUICall struct {
	method           string
	target           contracts.GitTarget
	source           contracts.GitSourceID
	paths            []string
	name, startPoint string
	query            contracts.GitGraphQuery
	commit           contracts.GitCommitRequest
	generate         contracts.GitGenerateRequest
	includeUntracked bool
}

type gitUIService struct {
	ports.GitService
	mu                sync.Mutex
	result            contracts.GitRefreshResult
	calls             []gitUICall
	catalog           contracts.GitModelCatalog
	blocked           bool
	generateGate      chan struct{}
	patchAvailability string
}

func gitUIPtr[T any](value T) *T { return &value }

func gitUIFile(name, section string) contracts.GitFileChange {
	return contracts.GitFileChange{
		Path: "/tmp/layout-workspace/" + name, RepoRelativePath: name, WorkspaceRelativePath: name,
		Kind: "modified", Section: section, Added: 2, Removed: 1, IsStaged: section == "staged",
	}
}

func newGitUIService() *gitUIService {
	untracked := gitUIFile("new.go", "untracked")
	untracked.Kind, untracked.IsUntracked = "added", true
	return &gitUIService{
		result: contracts.GitRefreshResult{
			Summary: contracts.GitRepositorySummary{
				WorkspacePath: "/tmp/layout-workspace", RepoRoot: "/tmp/layout-workspace", WorkspaceInRepoPath: ".",
				HeadRefType: "branch", BranchName: gitUIPtr("main"), TrackingBranchName: gitUIPtr("origin/main"),
				IsGitAvailable: true, IsRepository: true, IsDirty: true, Ahead: 1,
			},
			UnstagedChanges:  []contracts.GitFileChange{gitUIFile("README.md", "unstaged"), gitUIFile("partial.go", "unstaged"), untracked},
			StagedChanges:    []contracts.GitFileChange{gitUIFile("partial.go", "staged")},
			BranchComparison: &contracts.GitBranchComparison{Changes: []contracts.GitFileChange{gitUIFile("branch.go", "branch")}},
		},
		catalog: contracts.GitModelCatalog{Models: []contracts.GitModelOption{
			{ProviderID: "fake", ProviderName: "Fake", ModelID: "commit-model"},
			{ProviderID: "fake", ProviderName: "Fake", ModelID: "other-model"},
		}},
		patchAvailability: "patch",
	}
}

func (s *gitUIService) record(call gitUICall) {
	s.mu.Lock()
	s.calls = append(s.calls, call)
	s.mu.Unlock()
}

func (s *gitUIService) history(method string) []gitUICall {
	s.mu.Lock()
	defer s.mu.Unlock()
	var calls []gitUICall
	for _, call := range s.calls {
		if call.method == method {
			calls = append(calls, call)
		}
	}
	return calls
}

func (s *gitUIService) Refresh(_ context.Context, target contracts.GitTarget) (contracts.GitRefreshResult, error) {
	s.record(gitUICall{method: "refresh", target: target})
	s.mu.Lock()
	defer s.mu.Unlock()
	result := s.result
	result.StagedChanges = append([]contracts.GitFileChange(nil), result.StagedChanges...)
	result.UnstagedChanges = append([]contracts.GitFileChange(nil), result.UnstagedChanges...)
	return result, nil
}

func (s *gitUIService) GetDiff(_ context.Context, target contracts.GitTarget, source contracts.GitSourceID, path string) (contracts.GitDiffResult, error) {
	s.record(gitUICall{method: "diff", target: target, source: source, paths: []string{path}})
	patch := "diff --git a/README.md b/README.md\n--- a/README.md\n+++ b/README.md\n@@ -1 +1 @@\n-old line\n+new line\n"
	return contracts.GitDiffResult{Path: path, Availability: s.patchAvailability, Patch: &patch}, nil
}

func (s *gitUIService) GetLocalBranches(_ context.Context, target contracts.GitTarget) (contracts.GitLocalBranchList, error) {
	s.record(gitUICall{method: "branches", target: target})
	return contracts.GitLocalBranchList{HeadRefType: "branch", CurrentBranchName: gitUIPtr("main"), Branches: []contracts.GitLocalBranch{
		{Name: "main", IsCurrent: true}, {Name: "feature", CommitHash: gitUIPtr("parent")},
	}}, nil
}

func (s *gitUIService) GetCommitGraph(_ context.Context, target contracts.GitTarget, query contracts.GitGraphQuery) (contracts.GitGraphResult, error) {
	s.record(gitUICall{method: "graph", target: target, query: query})
	if query.Cursor != "" {
		return contracts.GitGraphResult{Commits: []contracts.GitGraphCommit{{Hash: "parent", Subject: "parent subject", AuthorName: gitUIPtr("Test Author")}}}, nil
	}
	return contracts.GitGraphResult{HasMore: true, Cursor: "next-page", Commits: []contracts.GitGraphCommit{
		{Hash: "merge", Parents: []string{"parent", "side"}, Subject: "merge subject", AuthorName: gitUIPtr("Test Author"), AuthoredAtMs: gitUIPtr(int64(1700000000000)), Refs: []contracts.GitGraphRef{{Name: "main", Kind: "branch"}}},
		{Hash: "side", Parents: []string{"parent"}, Subject: "side subject"},
	}}, nil
}

func (s *gitUIService) GetCommitGraphFilterOptions(_ context.Context, target contracts.GitTarget) (contracts.GitGraphFilterOptions, error) {
	return contracts.GitGraphFilterOptions{Branches: []contracts.GitGraphFilterBranch{{Ref: "refs/heads/main", Name: "main", Kind: "branch"}}, Authors: []contracts.GitGraphAuthor{{Name: "Test Author", Email: "test@example.invalid"}}}, nil
}

func (s *gitUIService) StagePaths(_ context.Context, target contracts.GitTarget, paths []string) error {
	s.record(gitUICall{method: "stage", target: target, paths: append([]string(nil), paths...)})
	return nil
}

func (s *gitUIService) UnstagePaths(_ context.Context, target contracts.GitTarget, paths []string) error {
	s.record(gitUICall{method: "unstage", target: target, paths: append([]string(nil), paths...)})
	return nil
}

func (s *gitUIService) DiscardPaths(_ context.Context, target contracts.GitTarget, paths []string, includeUntracked bool) error {
	s.record(gitUICall{method: "discard", target: target, paths: append([]string(nil), paths...), includeUntracked: includeUntracked})
	return nil
}

func (s *gitUIService) SwitchBranch(_ context.Context, target contracts.GitTarget, name string) (contracts.GitBranchMutationResult, error) {
	s.record(gitUICall{method: "switch", target: target, name: name})
	result := contracts.GitBranchMutationResult{OK: !s.blocked, Action: "switch", BranchName: &name, Summary: s.result.Summary}
	if s.blocked {
		result.Issues = []contracts.GitBranchIssue{{Code: "tracked-changes-would-be-overwritten", Message: "tracked changes block switching", Paths: []string{"README.md"}}}
	}
	return result, nil
}

func (s *gitUIService) CreateBranchAndSwitch(_ context.Context, target contracts.GitTarget, name, startPoint string) (contracts.GitBranchMutationResult, error) {
	s.record(gitUICall{method: "create", target: target, name: name, startPoint: startPoint})
	return contracts.GitBranchMutationResult{OK: true, Action: "create-and-switch", BranchName: &name, Summary: s.result.Summary}, nil
}

func (s *gitUIService) Commit(_ context.Context, target contracts.GitTarget, request contracts.GitCommitRequest) (contracts.GitCommitResult, error) {
	s.record(gitUICall{method: "commit", target: target, commit: request})
	return contracts.GitCommitResult{CommitHash: "committed", Summary: s.result.Summary}, nil
}

func (s *gitUIService) Push(_ context.Context, target contracts.GitTarget) (contracts.GitPushResult, error) {
	s.record(gitUICall{method: "push", target: target})
	return contracts.GitPushResult{RemoteName: gitUIPtr("origin"), Summary: s.result.Summary}, nil
}

func (s *gitUIService) Pull(_ context.Context, target contracts.GitTarget) (contracts.GitPullResult, error) {
	s.record(gitUICall{method: "pull", target: target})
	return contracts.GitPullResult{Updated: true, Summary: s.result.Summary}, nil
}

func (s *gitUIService) GetModelCatalog(context.Context) (contracts.GitModelCatalog, error) {
	return s.catalog, nil
}

func (s *gitUIService) GenerateCommitMessage(ctx context.Context, target contracts.GitTarget, request contracts.GitGenerateRequest) (contracts.GitGenerateResult, error) {
	s.record(gitUICall{method: "generate", target: target, generate: request})
	if s.generateGate != nil {
		select {
		case <-s.generateGate:
		case <-ctx.Done():
			return contracts.GitGenerateResult{}, ctx.Err()
		}
	}
	return contracts.GitGenerateResult{Message: "generated message", ProviderID: "fake", Model: "commit-model"}, nil
}

func setupGitUI(t *testing.T, service *gitUIService) (*View, *ui.Tester, *app.GitController, string) {
	t.Helper()
	deps := testLayoutDeps(t)
	controller := app.NewGitController(service, nil, nil)
	t.Cleanup(controller.Close)
	deps.Git = controller
	view := New(deps)
	tester := ui.NewTester(view.Content, 1400, 1200)
	tester.Frame()
	return view, tester, controller, deps.Workspaces.Scopes()[0].Key()
}

func gitUIClick(t *testing.T, tester *ui.Tester, label string) {
	t.Helper()
	if err := tester.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
	tester.Frame()
}

func gitUIMenu(t *testing.T, tester *ui.Tester, label string) {
	t.Helper()
	gitUIClick(t, tester, "打开Git")
	if err := tester.ChooseMenuItem(label); err != nil {
		t.Fatalf("Git menu %q: %v", label, err)
	}
	tester.Frame()
}

func gitUIWait(t *testing.T, tester *ui.Tester, predicate func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !predicate() {
		if time.Now().After(deadline) {
			t.Fatal("Git UI async result timed out")
		}
		time.Sleep(time.Millisecond)
	}
	tester.Frame()
}

func gitUIOpen(t *testing.T, tester *ui.Tester, controller *app.GitController, key string) {
	t.Helper()
	gitUIMenu(t, tester, "更改")
	gitUIWait(t, tester, func() bool { return controller.View(key).Loaded && !controller.View(key).Loading })
}
