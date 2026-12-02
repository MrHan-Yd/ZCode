package contracts

import (
	"reflect"
	"slices"
	"testing"
)

func TestBuildGitCommitFilesStagedPriorityAndRemainder(t *testing.T) {
	partial := nd22GitFile("b.go", "staged")
	partial.Added, partial.Removed, partial.X, partial.Y = 3, 1, "M", "M"
	full := nd22GitFile("d.go", "staged")
	duplicate := partial
	duplicate.Path, duplicate.Added = `\repo\app\b.go\`, 99
	remainder := nd22GitFile("b.go", "unstaged")
	remainder.Path, remainder.Added, remainder.Removed = `\repo\app\b.go`, 17, 8
	untracked := nd22GitFile("a.go", "untracked")
	changes := nd22GitFile("c.go", "unstaged")
	staged := []GitFileChange{full, partial, duplicate}
	unstaged := []GitFileChange{changes, remainder, untracked, changes}
	stagedBefore, unstagedBefore := slices.Clone(staged), slices.Clone(unstaged)
	want := []GitCommitFile{
		{GitFileChange: untracked, Group: "untracked"},
		{GitFileChange: partial, Group: "staged", HasUnstagedRemainder: true},
		{GitFileChange: changes, Group: "changes"},
		{GitFileChange: full, Group: "staged"},
	}
	if got := BuildGitCommitFiles(staged, unstaged, nil, nd22GitSummary()); !reflect.DeepEqual(got, want) {
		t.Fatalf("commit rows = %#v, want %#v; staged stats must not include worktree remainder", got, want)
	}
	if !reflect.DeepEqual(staged, stagedBefore) || !reflect.DeepEqual(unstaged, unstagedBefore) {
		t.Fatal("building commit rows must not reorder or rewrite source datasets")
	}
}

func TestBuildGitCommitFilesScopeFiltersBothSources(t *testing.T) {
	staged := []GitFileChange{nd22GitFile("a.go", "staged"), nd22GitFile("b.go", "staged")}
	unstaged := []GitFileChange{nd22GitFile("a.go", "unstaged"), nd22GitFile("c.go", "untracked"), nd22GitFile("d.go", "unstaged")}
	for _, tc := range []struct {
		name    string
		session []string
		want    []string
	}{
		// 原版 activeTaskChangeSummary 为 null；nil/空文件集保持无会话限定。
		{"nil_all", nil, []string{"a.go", "b.go", "c.go", "d.go"}},
		{"empty_all", []string{}, []string{"a.go", "b.go", "c.go", "d.go"}},
		{"blank_all", []string{"", " \t "}, []string{"a.go", "b.go", "c.go", "d.go"}},
		{"known_subset", []string{"app/a.go", "/repo/app/c.go"}, []string{"a.go", "c.go"}},
		{"known_unmatched", []string{"missing.go"}, nil},
		{"directory_not_recursive", []string{"/repo/app"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := BuildGitCommitFiles(staged, unstaged, tc.session, nd22GitSummary())
			var paths []string
			for _, row := range rows {
				paths = append(paths, row.WorkspaceRelativePath)
				if row.Path == "/repo/app/a.go" && (row.Group != "staged" || !row.HasUnstagedRemainder) {
					t.Fatalf("session filtering lost staged priority or partial remainder: %#v", row)
				}
			}
			if !slices.Equal(paths, tc.want) {
				t.Fatalf("session %v selected %v, want %v", tc.session, paths, tc.want)
			}
		})
	}
	if len(BuildGitCommitFiles(nil, nil, nil, nd22GitSummary())) != 0 {
		t.Fatal("empty datasets must not fabricate a commit row")
	}
}

func TestResolveGitCommitModeSelectedPaths(t *testing.T) {
	partial := GitCommitFile{GitFileChange: nd22GitFile("partial.go", "staged"), Group: "staged", HasUnstagedRemainder: true}
	full := GitCommitFile{GitFileChange: nd22GitFile("full.go", "staged"), Group: "staged"}
	changed := GitCommitFile{GitFileChange: nd22GitFile("changed.go", "unstaged"), Group: "changes"}
	untracked := GitCommitFile{GitFileChange: nd22GitFile("new.go", "untracked"), Group: "untracked"}
	partial.Path = `C:\repo\app\partial.go`
	files := []GitCommitFile{partial, changed, full, untracked}
	all := []string{partial.Path, changed.Path, full.Path, untracked.Path}
	for _, tc := range []struct {
		name     string
		files    []GitCommitFile
		excluded map[string]bool
		want     GitCommitMode
	}{
		{"mixed_partial", files, nil, GitCommitMode{Paths: all, WorktreePaths: []string{changed.Path, untracked.Path}, StagedPaths: []string{partial.Path}, StagedOnly: true}},
		{"mixed_no_partial", []GitCommitFile{full, changed}, nil, GitCommitMode{Paths: []string{full.Path, changed.Path}, WorktreePaths: []string{changed.Path}}},
		{"only_staged", []GitCommitFile{full}, nil, GitCommitMode{Paths: []string{full.Path}, StagedOnly: true}},
		{"only_partial", []GitCommitFile{partial}, nil, GitCommitMode{Paths: []string{partial.Path}, StagedPaths: []string{partial.Path}, StagedOnly: true}},
		{"only_worktree", []GitCommitFile{changed, untracked}, nil, GitCommitMode{Paths: []string{changed.Path, untracked.Path}, WorktreePaths: []string{changed.Path, untracked.Path}}},
		{"exclude_partial_normalized_key", files, map[string]bool{"C:/repo/app/partial.go": true}, GitCommitMode{Paths: []string{changed.Path, full.Path, untracked.Path}, WorktreePaths: []string{changed.Path, untracked.Path}}},
		{"exclude_worktree", files, map[string]bool{changed.Path: true, untracked.Path: true}, GitCommitMode{Paths: []string{partial.Path, full.Path}, StagedPaths: []string{partial.Path}, StagedOnly: true}},
		{"exclude_all", files, map[string]bool{NormalizePathKey(partial.Path): true, full.Path: true, changed.Path: true, untracked.Path: true}, GitCommitMode{StagedOnly: true}},
		{"false_and_unknown_exclusions", files, map[string]bool{NormalizePathKey(partial.Path): false, "/repo/app/missing.go": true}, GitCommitMode{Paths: all, WorktreePaths: []string{changed.Path, untracked.Path}, StagedPaths: []string{partial.Path}, StagedOnly: true}},
		{"empty", nil, nil, GitCommitMode{StagedOnly: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, excludedBefore := slices.Clone(tc.files), nd22CloneExclusions(tc.excluded)
			if got := ResolveGitCommitMode(tc.files, tc.excluded); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("mode = %#v, want %#v; only selected worktree paths may be staged", got, tc.want)
			}
			if !reflect.DeepEqual(tc.files, before) || !reflect.DeepEqual(tc.excluded, excludedBefore) {
				t.Fatal("selection resolution mutated its rows or exclusions")
			}
		})
	}
}

func TestGitSelectionKeyNormalizedSet(t *testing.T) {
	for _, tc := range []struct {
		name  string
		paths []string
		want  string
	}{
		{"nil", nil, ""}, {"empty", []string{}, ""},
		{"order_and_duplicates", []string{"/repo/b.go", "/repo/a.go", "/repo/b.go"}, "/repo/a.go\x00/repo/b.go"},
		{"windows_normalization", []string{` C:\repo\b.go\ `, "C:/repo/a.go", "C:/repo/b.go"}, "C:/repo/a.go\x00C:/repo/b.go"},
		{"posix_trailing_slash", []string{" /repo/a.go/ ", "/repo/a.go"}, "/repo/a.go"},
		{"case_preserved", []string{"/repo/A.go", "/repo/a.go"}, "/repo/A.go\x00/repo/a.go"},
		{"distinct_same_basename", []string{"/repo/two/a.go", "/repo/one/a.go"}, "/repo/one/a.go\x00/repo/two/a.go"},
		{"drive_root", []string{`C:\`, "C:/"}, "C:/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := slices.Clone(tc.paths)
			if got := GitSelectionKey(tc.paths); got != tc.want {
				t.Fatalf("key = %q, want %q", got, tc.want)
			}
			if !slices.Equal(before, tc.paths) {
				t.Fatal("selection key must not sort or normalize caller paths in place")
			}
		})
	}
	if GitSelectionKey([]string{"ab", "c"}) == GitSelectionKey([]string{"a", "bc"}) || GitSelectionKey([]string{"/repo/a.go"}) == GitSelectionKey([]string{"/repo/a.go", "/repo/b.go"}) {
		t.Fatal("distinct selections must not collide through concatenation or membership changes")
	}
}

func TestGitGenerateRequestValidation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		request GitGenerateRequest
		wantErr bool
	}{
		{"optional_context_and_model", GitGenerateRequest{}, false},
		{"english", GitGenerateRequest{Locale: "en-US"}, false},
		{"chinese", GitGenerateRequest{Locale: "zh-CN"}, false},
		{"valid_context_and_model", GitGenerateRequest{IncludeUnstaged: true, Selection: &DraftModelSelection{ProviderID: "provider", ModelID: "model", ReasoningLevel: "high"}, ConversationContext: &GitConversationContext{Messages: []GitConversationMessage{{Role: "user", Content: "request"}, {Role: "assistant", Content: "reply"}}}}, false},
		{"empty_context", GitGenerateRequest{ConversationContext: &GitConversationContext{}}, false},
		{"unknown_locale", GitGenerateRequest{Locale: "fr-FR"}, true},
		{"missing_provider", GitGenerateRequest{Selection: &DraftModelSelection{ModelID: "model"}}, true},
		{"blank_model", GitGenerateRequest{Selection: &DraftModelSelection{ProviderID: "provider", ModelID: " \t "}}, true},
		{"unknown_role", GitGenerateRequest{ConversationContext: &GitConversationContext{Messages: []GitConversationMessage{{Role: "system", Content: "instruction"}}}}, true},
		{"missing_role", GitGenerateRequest{ConversationContext: &GitConversationContext{Messages: []GitConversationMessage{{Content: "request"}}}}, true},
		{"invalid_later_role", GitGenerateRequest{ConversationContext: &GitConversationContext{Messages: []GitConversationMessage{{Role: "user"}, {Role: "tool"}}}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.request.Validate(); (err != nil) != tc.wantErr {
				t.Fatalf("Validate() = %v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func nd22CloneExclusions(excluded map[string]bool) map[string]bool {
	if excluded == nil {
		return nil
	}
	cloned := make(map[string]bool, len(excluded))
	for path, value := range excluded {
		cloned[path] = value
	}
	return cloned
}
