package contracts

import "testing"

func TestGitFileInSessionScopeExactKnownFiles(t *testing.T) {
	file := nd22GitFile("src/a.go", "unstaged")
	for _, tc := range []struct {
		name  string
		paths []string
		want  bool
	}{
		{"nil_unrestricted", nil, true}, {"empty_unrestricted", []string{}, true},
		{"blank_unrestricted", []string{"", " \t "}, true},
		{"absolute", []string{"/repo/app/src/a.go"}, true},
		{"repo_relative", []string{"app/src/a.go"}, true},
		{"workspace_relative", []string{"src/a.go"}, true},
		{"trim_and_slashes", []string{` src\a.go/ `}, true},
		{"union", []string{"other.go", "app/src/a.go", "app/src/a.go"}, true},
		{"known_subset_excludes", []string{"src/b.go"}, false},
		{"blank_does_not_expand_subset", []string{"src/b.go", " \t "}, false},
		{"same_basename_elsewhere", []string{"/elsewhere/src/a.go"}, false},
		{"sibling_workspace", []string{"/repo/app-other/src/a.go"}, false},
		{"sibling_repo", []string{"/repo-other/app/src/a.go"}, false},
		{"directory_not_recursive", []string{"src"}, false},
		{"file_prefix_not_match", []string{"src/a.go.backup"}, false},
		{"case_not_folded", []string{"src/A.go"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := GitFileInSessionScope(file, tc.paths, nd22GitSummary()); got != tc.want {
				t.Fatalf("scope %v includes %s = %v, want %v", tc.paths, file.Path, got, tc.want)
			}
		})
	}
}

func TestGitFileInSessionScopeAllSourceCoordinates(t *testing.T) {
	for _, section := range []string{"staged", "unstaged", "untracked", "conflicted", "branch", "last-turn"} {
		t.Run(section, func(t *testing.T) {
			file := nd22GitFile("src/a.go", section)
			for _, paths := range [][]string{nil, {"src/a.go"}, {"app/src/a.go"}, {"/repo/app/src/a.go"}} {
				if !GitFileInSessionScope(file, paths, nd22GitSummary()) {
					t.Errorf("source %s lost a valid coordinate %v", section, paths)
				}
			}
			if GitFileInSessionScope(file, []string{"src/b.go"}, nd22GitSummary()) {
				t.Fatal("source kind must not expand a known file subset")
			}
		})
	}
}

func TestGitFileInSessionScopeNestedWorkspaceAndWindows(t *testing.T) {
	for _, tc := range []struct {
		name      string
		repo      string
		workspace string
		inRepo    string
		absolute  string
		relative  string
		paths     []string
		want      bool
	}{
		{"nested_workspace_relative", "/repo", "/repo/packages/app", "packages/app", "/repo/packages/app/src/a.go", "src/a.go", []string{"src/a.go"}, true},
		{"nested_repo_relative", "/repo", "/repo/packages/app", "packages/app", "/repo/packages/app/src/a.go", "src/a.go", []string{"packages/app/src/a.go"}, true},
		{"nested_absolute", "/repo", "/repo/packages/app", "packages/app", "/repo/packages/app/src/a.go", "src/a.go", []string{"/repo/packages/app/src/a.go"}, true},
		{"nested_sibling", "/repo", "/repo/packages/app", "packages/app", "/repo/packages/app/src/a.go", "src/a.go", []string{"/repo/packages/other/src/a.go"}, false},
		{"root_workspace", "/repo", "/repo", ".", "/repo/src/a.go", "src/a.go", []string{"src/a.go"}, true},
		{"windows_absolute", `C:\repo`, `C:\repo\packages\app`, `packages\app`, `C:\repo\packages\app\src\a.go`, "src/a.go", []string{` C:\repo\packages\app\src\a.go\ `}, true},
		{"windows_forward_absolute", `C:\repo`, `C:\repo\packages\app`, `packages\app`, `C:\repo\packages\app\src\a.go`, "src/a.go", []string{"C:/repo/packages/app/src/a.go"}, true},
		// 原版 stripBasePath 允许 Windows base 大小写变化，但保留文件名大小写。
		{"windows_base_case", `C:\repo`, `C:\repo\packages\app`, `packages\app`, `C:\repo\packages\app\src\a.go`, "src/a.go", []string{`c:\REPO\PACKAGES\APP\src\a.go`}, true},
		{"windows_repo_relative", `C:\repo`, `C:\repo\packages\app`, `packages\app`, `C:\repo\packages\app\src\a.go`, "src/a.go", []string{`packages\app\src\a.go`}, true},
		{"windows_workspace_relative", `C:\repo`, `C:\repo\packages\app`, `packages\app`, `C:\repo\packages\app\src\a.go`, "src/a.go", []string{`src\a.go`}, true},
		{"windows_other_drive", `C:\repo`, `C:\repo\packages\app`, `packages\app`, `C:\repo\packages\app\src\a.go`, "src/a.go", []string{`D:\repo\packages\app\src\a.go`}, false},
		{"windows_boundary", `C:\repo`, `C:\repo\packages\app`, `packages\app`, `C:\repo\packages\app\src\a.go`, "src/a.go", []string{`C:\repo\packages\app-extra\src\a.go`}, false},
		{"windows_drive_root", `C:\`, `C:\app`, "app", `C:\app\src\a.go`, "src/a.go", []string{"C:/app/src/a.go"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			summary := GitRepositorySummary{RepoRoot: tc.repo, WorkspacePath: tc.workspace, WorkspaceInRepoPath: tc.inRepo}
			file := GitFileChange{Path: tc.absolute, RepoRelativePath: WorkspaceRelativePath(tc.repo, tc.absolute), WorkspaceRelativePath: tc.relative}
			if got := GitFileInSessionScope(file, tc.paths, summary); got != tc.want {
				t.Fatalf("scope %v includes %#v = %v, want %v", tc.paths, file, got, tc.want)
			}
		})
	}
}

func TestGitFileInSessionScopeDotRelativePath(t *testing.T) {
	// 原版 scope 去掉 ./；会话文件使用该常见写法时不能被误判成不属于提交范围。
	for _, path := range []string{"./src/a.go", ` .\src\a.go `, "./app/src/a.go"} {
		t.Run(path, func(t *testing.T) {
			if !GitFileInSessionScope(nd22GitFile("src/a.go", "staged"), []string{path}, nd22GitSummary()) {
				t.Fatalf("known file %q was excluded instead of normalized", path)
			}
		})
	}
}
