package contracts

import "testing"

func TestGitFileChangeValidation(t *testing.T) {
	for _, kind := range []string{"modified", "added", "deleted", "renamed"} {
		for _, section := range []string{"staged", "unstaged", "untracked", "conflicted", "branch", "last-turn"} {
			t.Run(kind+"/"+section, func(t *testing.T) {
				file := nd22GitFile("src/a.go", section)
				file.Kind, file.Added, file.Removed = kind, 0, 0
				if err := file.Validate(); err != nil {
					t.Fatalf("valid enum and zero statistics rejected: %v", err)
				}
			})
		}
	}
	for _, tc := range []struct {
		name   string
		change func(*GitFileChange)
	}{
		{"missing_path", func(c *GitFileChange) { c.Path = "" }},
		{"missing_repo_relative", func(c *GitFileChange) { c.RepoRelativePath = "" }},
		{"missing_workspace_relative", func(c *GitFileChange) { c.WorkspaceRelativePath = "" }},
		{"negative_added", func(c *GitFileChange) { c.Added = -1 }},
		{"negative_removed", func(c *GitFileChange) { c.Removed = -1 }},
		{"missing_kind", func(c *GitFileChange) { c.Kind = "" }},
		{"unknown_kind", func(c *GitFileChange) { c.Kind = "copied" }},
		{"case_sensitive_kind", func(c *GitFileChange) { c.Kind = "Modified" }},
		{"missing_section", func(c *GitFileChange) { c.Section = "" }},
		{"unknown_section", func(c *GitFileChange) { c.Section = "index" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := nd22GitFile("src/a.go", "unstaged")
			tc.change(&file)
			if err := file.Validate(); err == nil {
				t.Fatalf("invalid change accepted: %#v", file)
			}
		})
	}
}

func TestGitFileChangeStatusPriority(t *testing.T) {
	for _, tc := range []struct {
		kind                  string
		untracked, conflicted bool
		want                  string
	}{
		{"modified", false, false, "M"}, {"added", false, false, "A"},
		{"deleted", false, false, "D"}, {"renamed", false, false, "R"},
		{"modified", true, false, "U"}, {"renamed", true, false, "U"},
		{"added", false, true, "!"}, {"deleted", true, true, "!"},
	} {
		file := GitFileChange{Kind: tc.kind, IsUntracked: tc.untracked, IsConflicted: tc.conflicted}
		if got := file.StatusLabel(); got != tc.want {
			t.Errorf("StatusLabel(%#v) = %q, want %q", file, got, tc.want)
		}
	}
}

func TestGitRefreshResultValidatesEveryChangeGroup(t *testing.T) {
	for _, tc := range []struct {
		name    string
		change  func(*GitRefreshResult)
		wantErr bool
	}{
		{"nullable_optional_data", func(*GitRefreshResult) {}, false},
		{"identity_and_branch", func(r *GitRefreshResult) { r.Identity = &GitIdentity{}; r.BranchComparison = &GitBranchComparison{} }, false},
		{"unstaged", func(r *GitRefreshResult) { r.UnstagedChanges = []GitFileChange{nd22GitFile("a.go", "unstaged")} }, false},
		{"staged", func(r *GitRefreshResult) { r.StagedChanges = []GitFileChange{nd22GitFile("a.go", "staged")} }, false},
		{"branch", func(r *GitRefreshResult) {
			r.BranchComparison = &GitBranchComparison{Changes: []GitFileChange{nd22GitFile("a.go", "branch")}}
		}, false},
		{"invalid_summary", func(r *GitRefreshResult) { r.Summary.Ahead = -1 }, true},
		{"invalid_unstaged", func(r *GitRefreshResult) { r.UnstagedChanges = []GitFileChange{nd22GitFile("a.go", "unstaged"), {}} }, true},
		{"invalid_staged", func(r *GitRefreshResult) { r.StagedChanges = []GitFileChange{nd22GitFile("a.go", "staged"), {}} }, true},
		{"invalid_branch", func(r *GitRefreshResult) {
			r.BranchComparison = &GitBranchComparison{Changes: []GitFileChange{nd22GitFile("a.go", "branch"), {}}}
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := GitRefreshResult{Summary: nd22GitSummary()}
			tc.change(&result)
			if err := result.Validate(); (err != nil) != tc.wantErr {
				t.Fatalf("Validate() = %v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestGitDiffResultValidation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		result  GitDiffResult
		wantErr bool
	}{
		{"patch", GitDiffResult{Path: "/repo/a.go", Availability: "patch", Patch: nd22Ptr("@@ -1 +1 @@\n-old\n+new\n"), BeforeContent: nd22Ptr("old\n"), AfterContent: nd22Ptr("new\n")}, false},
		{"empty_patch", GitDiffResult{Path: "/repo/a.go", Availability: "patch", Patch: nd22Ptr("")}, false},
		{"null_patch", GitDiffResult{Path: "/repo/a.go", Availability: "patch"}, true},
		{"binary", GitDiffResult{Path: "/repo/a.bin", Availability: "binary", Summary: nd22Ptr("binary file")}, false},
		{"truncated", GitDiffResult{Path: "/repo/a.go", Availability: "truncated", Summary: nd22Ptr("diff limit reached")}, false},
		{"truncated_partial_patch", GitDiffResult{Path: "/repo/a.go", Availability: "truncated", Patch: nd22Ptr("partial")}, false},
		{"unavailable", GitDiffResult{Path: "/repo/a.go", Availability: "unavailable"}, false},
		{"missing_path", GitDiffResult{Availability: "binary"}, true},
		{"missing_availability", GitDiffResult{Path: "/repo/a.go"}, true},
		{"unknown_availability", GitDiffResult{Path: "/repo/a.go", Availability: "text", Patch: nd22Ptr("patch")}, true},
		{"case_sensitive_availability", GitDiffResult{Path: "/repo/a.go", Availability: "Patch", Patch: nd22Ptr("patch")}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.result.Validate(); (err != nil) != tc.wantErr {
				t.Fatalf("Validate() = %v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
	if GitString(nil) != "" || GitString(nd22Ptr("")) != "" || GitString(nd22Ptr(" raw ")) != " raw " {
		t.Fatal("GitString must distinguish null safely without rewriting non-null DTO content")
	}
}
