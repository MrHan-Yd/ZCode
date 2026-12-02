package contracts

import "testing"

func nd22Ptr[T any](value T) *T { return &value }

func nd22GitSummary() GitRepositorySummary {
	return GitRepositorySummary{
		WorkspacePath: "/repo/app", RepoRoot: "/repo", WorkspaceInRepoPath: "app",
		HeadRefType: "branch", BranchName: nd22Ptr("main"), TrackingBranchName: nd22Ptr("origin/main"),
		IsGitAvailable: true, IsRepository: true,
		AutoRefreshWatchPaths: []GitWatchPath{{Path: "/repo/.git"}, {Path: "/repo/.git/refs", Recursive: true}},
	}
}

func nd22GitFile(relative, section string) GitFileChange {
	file := GitFileChange{
		Path: "/repo/app/" + relative, RepoRelativePath: "app/" + relative, WorkspaceRelativePath: relative,
		Kind: "modified", Section: section, Added: 2, Removed: 1,
		IsStaged: section == "staged", IsUntracked: section == "untracked", IsConflicted: section == "conflicted",
	}
	if file.IsUntracked {
		file.Kind = "added"
	}
	return file
}

func TestGitSourceContract(t *testing.T) {
	for _, tc := range []struct {
		source          GitSourceID
		valid, writable bool
	}{
		{GitSourceUnstaged, true, true}, {GitSourceStaged, true, true},
		{GitSourceBranch, true, false}, {GitSourceLastTurn, true, false},
		{"", false, false}, {"untracked", false, false}, {"Staged", false, false},
		{"staged ", false, false}, {"working-tree", false, false},
	} {
		t.Run(string(tc.source), func(t *testing.T) {
			if tc.source.Valid() != tc.valid || tc.source.Writable() != tc.writable {
				t.Fatalf("source %q: Valid=%v Writable=%v, want %v/%v", tc.source, tc.source.Valid(), tc.source.Writable(), tc.valid, tc.writable)
			}
		})
	}
}

func TestGitTargetValidationAndIdentity(t *testing.T) {
	for _, tc := range []struct {
		name    string
		target  GitTarget
		key     string
		wantErr bool
	}{
		{"local", GitTarget{WorkspacePath: "/repo/app"}, "/repo/app", false},
		{"windows", GitTarget{WorkspacePath: `C:\repo\app`}, `C:\repo\app`, false},
		{"path_fallback_trim", GitTarget{WorkspacePath: " /repo/app ", WorkspaceIdentity: " \t "}, "/repo/app", false},
		{"identity_preferred", GitTarget{WorkspacePath: "/repo/app", WorkspaceIdentity: " identity-a "}, "identity-a", false},
		{"remote", GitTarget{WorkspacePath: "/repo/app", WorkspaceIdentity: "identity-a", RemoteSessionID: "remote-a"}, "identity-a", false},
		{"missing_path", GitTarget{}, "", true},
		{"blank_path", GitTarget{WorkspacePath: " \t "}, "", true},
		{"nul_path", GitTarget{WorkspacePath: "/repo/\x00app"}, "", true},
		{"cr_path", GitTarget{WorkspacePath: "/repo/\rapp"}, "", true},
		{"lf_path", GitTarget{WorkspacePath: "/repo/\napp"}, "", true},
		{"remote_missing_identity", GitTarget{WorkspacePath: "/repo/app", RemoteSessionID: "remote-a"}, "", true},
		{"remote_blank_identity", GitTarget{WorkspacePath: "/repo/app", WorkspaceIdentity: " \t ", RemoteSessionID: "remote-a"}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := tc.target
			if err := tc.target.Validate(); (err != nil) != tc.wantErr {
				t.Fatalf("Validate() = %v, wantErr=%v", err, tc.wantErr)
			}
			if !tc.wantErr && tc.target.Key() != tc.key {
				t.Fatalf("Key() = %q, want %q", tc.target.Key(), tc.key)
			}
			if tc.target != before {
				t.Fatal("validation must not rewrite file-operation paths or routing identity")
			}
		})
	}
}

func TestGitTargetScopeAndIsolation(t *testing.T) {
	scope := WorkspaceScope{WorkspacePath: `C:\repo\app`, WorkspaceIdentity: " identity-a ", WorkspacePurpose: WorkspacePurposeProject}
	target := GitTargetFromScope(scope)
	if target != (GitTarget{WorkspacePath: scope.WorkspacePath, WorkspaceIdentity: scope.WorkspaceIdentity}) || target.Key() != scope.Key() {
		t.Fatalf("scope conversion lost its raw path or identity: %#v", target)
	}
	moved := target
	moved.WorkspacePath = "/new/path"
	if moved.Key() != target.Key() {
		t.Fatal("same identity at a new path must retain its workspace key")
	}
	other := target
	other.WorkspaceIdentity = "identity-b"
	if other.Key() == target.Key() || (GitTarget{WorkspacePath: scope.WorkspacePath}).Key() == target.Key() {
		t.Fatal("same-path local and identity-scoped targets must not alias")
	}
}

func TestGitRepositorySummaryValidation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		change  func(*GitRepositorySummary)
		wantErr bool
	}{
		{"repository", func(*GitRepositorySummary) {}, false},
		{"workspace_at_root", func(s *GitRepositorySummary) { s.WorkspaceInRepoPath = "." }, false},
		{"detached_nullable_branch", func(s *GitRepositorySummary) {
			s.HeadRefType = "detached"
			s.BranchName = nil
			s.TrackingBranchName = nil
		}, false},
		{"not_repository", func(s *GitRepositorySummary) {
			s.IsRepository = false
			s.RepoRoot = ""
			s.WorkspaceInRepoPath = ""
			s.AutoRefreshWatchPaths = nil
		}, false},
		{"missing_workspace", func(s *GitRepositorySummary) { s.WorkspacePath = "" }, true},
		{"blank_workspace", func(s *GitRepositorySummary) { s.WorkspacePath = " \t " }, true},
		{"missing_head_type", func(s *GitRepositorySummary) { s.HeadRefType = "" }, true},
		{"unknown_head_type", func(s *GitRepositorySummary) { s.HeadRefType = "HEAD" }, true},
		{"negative_ahead", func(s *GitRepositorySummary) { s.Ahead = -1 }, true},
		{"negative_behind", func(s *GitRepositorySummary) { s.Behind = -1 }, true},
		{"missing_repo_root", func(s *GitRepositorySummary) { s.RepoRoot = "" }, true},
		{"missing_workspace_in_repo", func(s *GitRepositorySummary) { s.WorkspaceInRepoPath = "" }, true},
		{"missing_watch_path", func(s *GitRepositorySummary) { s.AutoRefreshWatchPaths[1].Path = "" }, true},
		{"blank_watch_path", func(s *GitRepositorySummary) { s.AutoRefreshWatchPaths[0].Path = " \t " }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			summary := nd22GitSummary()
			tc.change(&summary)
			if err := summary.Validate(); (err != nil) != tc.wantErr {
				t.Fatalf("Validate() = %v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestGitRepositoryNetworkGates(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		change                func(*GitRepositorySummary)
		available, push, pull bool
	}{
		{"up_to_date", func(*GitRepositorySummary) {}, true, false, true},
		{"ahead", func(s *GitRepositorySummary) { s.Ahead = 1 }, true, true, true},
		{"behind", func(s *GitRepositorySummary) { s.Behind = 1 }, true, false, true},
		{"dirty", func(s *GitRepositorySummary) { s.IsDirty = true }, true, false, true},
		{"no_upstream", func(s *GitRepositorySummary) { s.TrackingBranchName = nil }, true, true, false},
		{"empty_upstream", func(s *GitRepositorySummary) { s.TrackingBranchName = nd22Ptr("") }, true, true, false},
		{"no_branch", func(s *GitRepositorySummary) { s.BranchName = nil }, true, false, false},
		{"empty_branch", func(s *GitRepositorySummary) { s.BranchName = nd22Ptr("") }, true, false, false},
		// 原版网络门禁 trim 分支名；空白不能冒充可推送/拉取的分支。
		{"whitespace_branch", func(s *GitRepositorySummary) { s.BranchName = nd22Ptr(" \t "); s.Ahead = 1 }, true, false, false},
		{"whitespace_upstream", func(s *GitRepositorySummary) { s.TrackingBranchName = nd22Ptr(" \t ") }, true, false, false},
		{"detached", func(s *GitRepositorySummary) { s.HeadRefType = "detached"; s.Ahead = 1 }, true, false, false},
		{"git_missing", func(s *GitRepositorySummary) { s.IsGitAvailable = false; s.Ahead = 1 }, false, false, false},
		{"not_repository", func(s *GitRepositorySummary) { s.IsRepository = false; s.Ahead = 1 }, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			summary := nd22GitSummary()
			tc.change(&summary)
			if summary.Available() != tc.available || summary.CanPush() != tc.push || summary.CanPull() != tc.pull {
				t.Fatalf("Available/CanPush/CanPull = %v/%v/%v, want %v/%v/%v", summary.Available(), summary.CanPush(), summary.CanPull(), tc.available, tc.push, tc.pull)
			}
		})
	}
}
