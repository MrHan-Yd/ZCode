package contracts

import (
	"strings"
	"testing"
)

func TestGitBranchMutationValidation(t *testing.T) {
	codes := []string{
		"invalid-branch-name", "branch-already-exists", "target-branch-not-found",
		"tracked-changes-would-be-overwritten", "untracked-changes-would-be-overwritten",
		"conflicts-present", "operation-in-progress", "branch-in-other-worktree", "unknown",
	}
	for _, action := range []string{"switch", "create-and-switch"} {
		for _, code := range codes {
			t.Run(action+"/"+code, func(t *testing.T) {
				result := GitBranchMutationResult{Action: action, Summary: nd22GitSummary(), Issues: []GitBranchIssue{{Code: code, Message: "blocked", Paths: []string{"/repo/a.go"}}}}
				if err := result.Validate(); err != nil {
					t.Fatalf("known blocked result rejected: %v", err)
				}
			})
		}
	}
	for _, tc := range []struct {
		name    string
		change  func(*GitBranchMutationResult)
		wantErr bool
	}{
		{"success_no_issues", func(*GitBranchMutationResult) {}, false},
		{"missing_action", func(r *GitBranchMutationResult) { r.Action = "" }, true},
		{"unsupported_action", func(r *GitBranchMutationResult) { r.Action = "create" }, true},
		{"invalid_summary", func(r *GitBranchMutationResult) { r.Summary.Behind = -1 }, true},
		{"missing_issue_message", func(r *GitBranchMutationResult) { r.Issues = []GitBranchIssue{{Code: "unknown"}} }, true},
		{"missing_issue_code", func(r *GitBranchMutationResult) { r.Issues = []GitBranchIssue{{Message: "blocked"}} }, true},
		{"unknown_issue_code", func(r *GitBranchMutationResult) {
			r.Issues = []GitBranchIssue{{Code: "force-switch", Message: "blocked"}}
		}, true},
		{"invalid_later_issue", func(r *GitBranchMutationResult) {
			r.Issues = []GitBranchIssue{{Code: "unknown", Message: "blocked"}, {Code: "unknown"}}
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := GitBranchMutationResult{OK: true, Action: "switch", Summary: nd22GitSummary()}
			tc.change(&result)
			if err := result.Validate(); (err != nil) != tc.wantErr {
				t.Fatalf("Validate() = %v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestGitGraphCommitValidation(t *testing.T) {
	for _, kind := range []string{"branch", "remote", "tag", "head"} {
		commit := GitGraphCommit{Hash: "abc", Parents: []string{"p1", "p2"}, Refs: []GitGraphRef{{Name: "ref", Kind: kind}}}
		if err := commit.Validate(); err != nil {
			t.Errorf("valid %s ref rejected: %v", kind, err)
		}
	}
	for _, tc := range []struct {
		name    string
		commit  GitGraphCommit
		wantErr bool
	}{
		{"root_nullable_metadata", GitGraphCommit{Hash: "abc"}, false},
		{"missing_hash", GitGraphCommit{}, true},
		{"empty_parent", GitGraphCommit{Hash: "abc", Parents: []string{"p1", ""}}, true},
		{"empty_ref_name", GitGraphCommit{Hash: "abc", Refs: []GitGraphRef{{Kind: "tag"}}}, true},
		{"empty_ref_kind", GitGraphCommit{Hash: "abc", Refs: []GitGraphRef{{Name: "main"}}}, true},
		{"unknown_ref_kind", GitGraphCommit{Hash: "abc", Refs: []GitGraphRef{{Name: "main", Kind: "stash"}}}, true},
		{"invalid_later_ref", GitGraphCommit{Hash: "abc", Refs: []GitGraphRef{{Name: "main", Kind: "branch"}, {Name: "bad", Kind: "HEAD"}}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.commit.Validate(); (err != nil) != tc.wantErr {
				t.Fatalf("Validate() = %v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestGitGraphFilterValidation(t *testing.T) {
	branchAtLimit := "refs/heads/" + strings.Repeat("b", 1024-len("refs/heads/"))
	for _, tc := range []struct {
		name    string
		filters GitGraphFilters
		wantErr bool
	}{
		{"none", GitGraphFilters{}, false},
		{"literal_empty", GitGraphFilters{Search: &GitGraphSearch{Mode: "literal"}}, false},
		{"literal_limit", GitGraphFilters{Search: &GitGraphSearch{Mode: "literal", Value: strings.Repeat("a", 512)}}, false},
		{"regex_case_sensitive", GitGraphFilters{Search: &GitGraphSearch{Mode: "regex", Value: "fix.*", CaseSensitive: true}}, false},
		{"search_over_limit", GitGraphFilters{Search: &GitGraphSearch{Mode: "literal", Value: strings.Repeat("a", 513)}}, true},
		{"search_nul", GitGraphFilters{Search: &GitGraphSearch{Mode: "literal", Value: "a\x00b"}}, true},
		{"search_missing_mode", GitGraphFilters{Search: &GitGraphSearch{Value: "fix"}}, true},
		{"search_unknown_mode", GitGraphFilters{Search: &GitGraphSearch{Mode: "glob", Value: "fix*"}}, true},
		{"local_branch", GitGraphFilters{BranchRef: "refs/heads/main"}, false},
		{"remote_branch", GitGraphFilters{BranchRef: "refs/remotes/origin/main"}, false},
		{"branch_limit", GitGraphFilters{BranchRef: branchAtLimit}, false},
		{"branch_over_limit", GitGraphFilters{BranchRef: branchAtLimit + "b"}, true},
		{"branch_nul", GitGraphFilters{BranchRef: "refs/heads/a\x00b"}, true},
		{"short_branch", GitGraphFilters{BranchRef: "main"}, true},
		{"tag_branch", GitGraphFilters{BranchRef: "refs/tags/v1"}, true},
		// 公开 schema 的 refs/(heads|remotes)/.+ 要求 namespace 后仍有分支名。
		{"empty_local_branch_name", GitGraphFilters{BranchRef: "refs/heads/"}, true},
		{"empty_remote_branch_name", GitGraphFilters{BranchRef: "refs/remotes/"}, true},
		{"empty_author", GitGraphFilters{Author: &GitGraphAuthor{}}, false},
		{"author_limit", GitGraphFilters{Author: &GitGraphAuthor{Name: strings.Repeat("a", 1024), Email: strings.Repeat("b", 1024)}}, false},
		{"author_name_over_limit", GitGraphFilters{Author: &GitGraphAuthor{Name: strings.Repeat("a", 1025)}}, true},
		{"author_email_over_limit", GitGraphFilters{Author: &GitGraphAuthor{Email: strings.Repeat("b", 1025)}}, true},
		{"author_name_nul", GitGraphFilters{Author: &GitGraphAuthor{Name: "a\x00b"}}, true},
		{"author_email_nul", GitGraphFilters{Author: &GitGraphAuthor{Email: "a\x00b"}}, true},
		{"empty_date", GitGraphFilters{Date: &GitGraphDate{}}, false},
		{"date_from_only", GitGraphFilters{Date: &GitGraphDate{FromMs: nd22Ptr(int64(-1))}}, false},
		{"date_to_only", GitGraphFilters{Date: &GitGraphDate{ToMs: nd22Ptr(int64(0))}}, false},
		{"date_increasing", GitGraphFilters{Date: &GitGraphDate{FromMs: nd22Ptr(int64(-1)), ToMs: nd22Ptr(int64(0))}}, false},
		{"date_equal", GitGraphFilters{Date: &GitGraphDate{FromMs: nd22Ptr(int64(1)), ToMs: nd22Ptr(int64(1))}}, true},
		{"date_reversed", GitGraphFilters{Date: &GitGraphDate{FromMs: nd22Ptr(int64(2)), ToMs: nd22Ptr(int64(1))}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.filters.Validate(); (err != nil) != tc.wantErr {
				t.Fatalf("Validate() = %v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestGitGraphFilterUTF16Boundaries(t *testing.T) {
	// 原版 Zod max 使用 JS UTF-16 长度；不能用 rune 数放行 Host 必定拒绝的过滤器。
	for _, tc := range []struct {
		name    string
		filters GitGraphFilters
		wantErr bool
	}{
		{"bmp_search_limit", GitGraphFilters{Search: &GitGraphSearch{Mode: "literal", Value: strings.Repeat("中", 512)}}, false},
		{"bmp_search_over", GitGraphFilters{Search: &GitGraphSearch{Mode: "literal", Value: strings.Repeat("中", 513)}}, true},
		{"surrogate_search_limit", GitGraphFilters{Search: &GitGraphSearch{Mode: "literal", Value: strings.Repeat("\U00010400", 256)}}, false},
		{"surrogate_search_over", GitGraphFilters{Search: &GitGraphSearch{Mode: "literal", Value: strings.Repeat("\U00010400", 257)}}, true},
		{"surrogate_author_name_limit", GitGraphFilters{Author: &GitGraphAuthor{Name: strings.Repeat("\U00010400", 512)}}, false},
		{"surrogate_author_name_over", GitGraphFilters{Author: &GitGraphAuthor{Name: strings.Repeat("\U00010400", 513)}}, true},
		{"surrogate_author_email_over", GitGraphFilters{Author: &GitGraphAuthor{Email: strings.Repeat("\U00010400", 513)}}, true},
		{"surrogate_branch_over", GitGraphFilters{BranchRef: "refs/heads/" + strings.Repeat("\U00010400", 507)}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.filters.Validate(); (err != nil) != tc.wantErr {
				t.Fatalf("Validate() = %v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestGitGraphQueryValidation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		query   GitGraphQuery
		wantErr bool
	}{
		{"defaults", GitGraphQuery{}, false},
		{"pagination", GitGraphQuery{MaxCount: 100, Skip: 20, Cursor: "opaque-page"}, false},
		{"cursor_limit", GitGraphQuery{Cursor: strings.Repeat("a", 65536)}, false},
		{"negative_max_count", GitGraphQuery{MaxCount: -1}, true},
		{"negative_skip", GitGraphQuery{Skip: -1}, true},
		{"cursor_over_limit", GitGraphQuery{Cursor: strings.Repeat("a", 65537)}, true},
		{"cursor_nul", GitGraphQuery{Cursor: "a\x00b"}, true},
		{"invalid_nested_filter", GitGraphQuery{Filters: GitGraphFilters{Search: &GitGraphSearch{Mode: "unknown"}}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.query.Validate(); (err != nil) != tc.wantErr {
				t.Fatalf("Validate() = %v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}
