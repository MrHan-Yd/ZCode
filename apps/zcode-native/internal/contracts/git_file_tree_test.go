package contracts

import (
	"reflect"
	"testing"
)

func gitTreeChange(path, kind, section string) GitFileChange {
	return GitFileChange{Path: path, Kind: kind, Section: section}
}

func gitTreeRowAt(t *testing.T, rows []FileTreeRow, path string) FileTreeRow {
	t.Helper()
	for _, row := range rows {
		if NormalizePathKey(row.Path) == NormalizePathKey(path) {
			return row
		}
	}
	t.Fatalf("没有路径 %s 的行: %#v", path, rows)
	return FileTreeRow{}
}

func TestGitFileTreeDecorationsAndDirectoryAggregation(t *testing.T) {
	state := FileTreeState{
		RootPath: "/w",
		Children: map[string][]FileNode{
			"/w": {{Path: "/w/src", Name: "src", Type: "directory"}, {Path: "/w/clean", Name: "clean", Type: "file"}},
			"/w/src": {
				{Path: "/w/src/added", Name: "added", Type: "file"},
				{Path: "/w/src/changed", Name: "changed", Type: "file"},
				{Path: "/w/src/conflict", Name: "conflict", Type: "file"},
				{Path: "/w/src/new", Name: "new", Type: "file"},
				{Path: "/w/src/renamed", Name: "renamed", Type: "file"},
			},
		},
		Expanded: map[string]bool{"/w/src": true},
		Loaded:   map[string]bool{"/w": true, "/w/src": true},
	}
	snapshot := GitFileChangesSnapshot{Available: true, Changes: []GitFileChange{
		gitTreeChange("/w/src/changed", "modified", "unstaged"),
		gitTreeChange("/w/src/added", "added", "staged"),
		gitTreeChange("/w/src/new", "added", "untracked"),
		gitTreeChange("/w/src/conflict", "modified", "conflicted"),
		gitTreeChange("/w/src/renamed", "renamed", "staged"),
		gitTreeChange("/w/src/deleted", "deleted", "unstaged"),
	}}
	rows := BuildGitFileTreeRows(state, snapshot, false)
	for path, label := range map[string]string{
		"/w/src": "!", "/w/src/changed": "M", "/w/src/added": "A", "/w/src/new": "U",
		"/w/src/conflict": "!", "/w/src/renamed": "R", "/w/src/deleted": "D", "/w/clean": "",
	} {
		row := gitTreeRowAt(t, rows, path)
		if row.GitStatus != label || row.Deleted != (label == "D" && !row.IsDirectory()) {
			t.Fatalf("%s 装饰 = %+v, want %s", path, row, label)
		}
	}
	snapshot.Changes = append(snapshot.Changes[:3:3], snapshot.Changes[4:]...)
	if row := gitTreeRowAt(t, BuildGitFileTreeRows(state, snapshot, false), "/w/src"); row.GitStatus != "M" {
		t.Fatalf("目录 M 应优先于新增/删除/未跟踪: %+v", row)
	}
}

func TestGitFileTreeDuplicateStatusIsOrderIndependent(t *testing.T) {
	for _, changes := range [][]GitFileChange{
		{gitTreeChange("/w/a", "added", "staged"), gitTreeChange("/w/a", "modified", "unstaged")},
		{gitTreeChange("/w/a", "modified", "unstaged"), gitTreeChange("/w/a", "added", "staged")},
	} {
		state := FileTreeState{RootPath: "/w", Children: map[string][]FileNode{"/w": {{Path: "/w/a", Name: "a", Type: "file"}}}}
		rows := BuildGitFileTreeRows(state, GitFileChangesSnapshot{Available: true, Changes: changes}, true)
		if len(rows) != 1 || rows[0].GitStatus != "A" || rows[0].Deleted {
			t.Fatalf("staged added + unstaged modified 应保留 A: %#v", rows)
		}
	}
}

func TestGitFileTreeChangedFilterProjectsUnloadedAncestorsWithoutMutation(t *testing.T) {
	state := FileTreeState{
		RootPath: "/w",
		Children: map[string][]FileNode{"/w": {
			{Path: "/w/src", Name: "src", Type: "directory"}, {Path: "/w/clean", Name: "clean", Type: "file"},
		}},
		Expanded: map[string]bool{"/w/src": true, "/w/src/nested": true},
		Loaded:   map[string]bool{"/w": true},
	}
	original := append([]FileNode(nil), state.Children["/w"]...)
	snapshot := GitFileChangesSnapshot{Available: true, Changes: []GitFileChange{
		gitTreeChange("/w/src/nested/new.go", "added", "untracked"),
		gitTreeChange("/w/modified.go", "modified", "unstaged"),
	}}
	rows := BuildGitFileTreeRows(state, snapshot, true)
	if len(rows) != 4 {
		t.Fatalf("只保留变更文件及祖先: %#v", rows)
	}
	if row := gitTreeRowAt(t, rows, "/w/src/nested/new.go"); row.GitStatus != "U" || row.Depth != 3 {
		t.Fatalf("未加载目录中的 source 行 = %+v", row)
	}
	if row := gitTreeRowAt(t, rows, "/w/src/nested"); row.Loaded || !row.IsDirectory() || row.GitStatus != "U" {
		t.Fatalf("派生祖先不能伪造已加载状态: %+v", row)
	}
	if len(state.Children) != 1 || !reflect.DeepEqual(original, state.Children["/w"]) || len(state.Loaded) != 1 {
		t.Fatalf("投影污染了目录缓存: %+v", state)
	}
	delete(state.Expanded, "/w/src")
	rows = BuildGitFileTreeRows(state, snapshot, true)
	if len(rows) != 2 || rows[0].Path != "/w/src" || rows[0].Expanded {
		t.Fatalf("变更过滤仍须尊重祖先折叠: %#v", rows)
	}
}

func TestGitFileTreeDeletedRowsRespectRootAndDirectoryCollapse(t *testing.T) {
	state := FileTreeState{RootPath: "/w", Children: map[string][]FileNode{"/w": {}}, Expanded: map[string]bool{}}
	snapshot := GitFileChangesSnapshot{Available: true, Changes: []GitFileChange{
		gitTreeChange("/w/gone.txt", "deleted", "unstaged"),
		gitTreeChange("/w/gone/nested.txt", "deleted", "unstaged"),
		gitTreeChange("/w2/outside.txt", "deleted", "unstaged"),
		gitTreeChange("/w/../outside.txt", "deleted", "unstaged"),
		gitTreeChange("/w", "deleted", "unstaged"),
	}}
	rows := BuildGitFileTreeRows(state, snapshot, false)
	if len(rows) != 2 {
		t.Fatalf("隐式根不要求 expanded，折叠目录不能露出子文件或越界路径: %#v", rows)
	}
	if row := gitTreeRowAt(t, rows, "/w/gone"); row.GitStatus != "D" || row.Deleted || row.Expanded {
		t.Fatalf("已删除目录只是祖先装饰，不是可读文件: %+v", row)
	}
	if row := gitTreeRowAt(t, rows, "/w/gone.txt"); !row.Deleted || row.Depth != 1 {
		t.Fatalf("根目录已删除文件 = %+v", row)
	}
	state.Expanded["/w/gone"] = true
	rows = BuildGitFileTreeRows(state, snapshot, false)
	if len(rows) != 3 || !gitTreeRowAt(t, rows, "/w/gone/nested.txt").Deleted {
		t.Fatalf("展开后展示已删除文件: %#v", rows)
	}
}

func TestGitFileTreeCompactedDirectoryKeepsAffectedAncestor(t *testing.T) {
	state := FileTreeState{
		RootPath: "/w",
		Children: map[string][]FileNode{
			"/w":     {{Name: "a", Path: "/w/a", Type: "directory"}},
			"/w/a":   {{Name: "b", Path: "/w/a/b", Type: "directory"}},
			"/w/a/b": {{Name: "clean", Path: "/w/a/b/clean", Type: "file"}},
		},
		Loaded: map[string]bool{"/w": true, "/w/a": true, "/w/a/b": true},
	}
	rows := BuildGitFileTreeRows(state, GitFileChangesSnapshot{Available: true, Changes: []GitFileChange{
		gitTreeChange("/w/a/not-yet-listed.go", "modified", "unstaged"),
	}}, false)
	if len(rows) != 1 || rows[0].Name != "a/b" || rows[0].GitStatus != "M" {
		t.Fatalf("合并目录应保留整条链的子路径装饰: %#v", rows)
	}
}

func TestGitFileTreeWindowsNormalization(t *testing.T) {
	state := FileTreeState{
		RootPath: "C:/w",
		Children: map[string][]FileNode{
			"C:/w":     {{Name: "src", Path: "C:/w/src", Type: "directory"}},
			"C:/w/src": {{Name: "a.go", Path: "C:/w/src/a.go", Type: "file"}},
		},
		Expanded: map[string]bool{"C:/w/src": true},
	}
	rows := BuildGitFileTreeRows(state, GitFileChangesSnapshot{Available: true, Changes: []GitFileChange{
		gitTreeChange(`C:\w\src\a.go`, "modified", "unstaged"),
		gitTreeChange(`C:\w\src\gone.go`, "deleted", "unstaged"),
		gitTreeChange(`C:\w2\outside.go`, "deleted", "unstaged"),
	}}, true)
	if len(rows) != 3 || gitTreeRowAt(t, rows, "C:/w/src/a.go").GitStatus != "M" || !gitTreeRowAt(t, rows, "C:/w/src/gone.go").Deleted {
		t.Fatalf("Windows 分隔符/包含边界投影 = %#v", rows)
	}
}

func TestGitFileTreeUnavailableLoadingAndErrorDoNotFakeEmpty(t *testing.T) {
	state := FileTreeState{RootPath: "/w", Children: map[string][]FileNode{"/w": {{Name: "clean", Path: "/w/clean", Type: "file"}}}}
	for _, snapshot := range []GitFileChangesSnapshot{
		{}, {Available: false, Changes: []GitFileChange{gitTreeChange("/w/gone", "deleted", "unstaged")}},
		{Available: true, Loading: true}, {Available: true, Error: "Git 索引锁"},
	} {
		rows := BuildGitFileTreeRows(state, snapshot, true)
		if len(rows) != 1 || rows[0].GitStatus != "" || rows[0].Deleted {
			t.Fatalf("不可用/加载/失败不能变成 0 个变更: snapshot=%+v rows=%#v", snapshot, rows)
		}
	}
	if rows := BuildGitFileTreeRows(state, GitFileChangesSnapshot{Available: true}, true); len(rows) != 0 {
		t.Fatalf("只有可用且完成的真实空快照才能过滤为空: %#v", rows)
	}
}

func TestGitFileSearchDecoratesFiltersAndMatchesCurrentDeletedQuery(t *testing.T) {
	entries := []FileEntry{
		{Name: "match.go", RelativePath: "src/match.go", Path: "/w/src/match.go", Type: "file"},
		{Name: "match-clean.go", RelativePath: "src/match-clean.go", Path: "/w/src/match-clean.go", Type: "file"},
	}
	snapshot := GitFileChangesSnapshot{Available: true, Changes: []GitFileChange{
		gitTreeChange("/w/src/match.go", "modified", "unstaged"),
		gitTreeChange("/w/src/match-deleted.go", "deleted", "unstaged"),
		gitTreeChange("/w/unloaded/match-new.go", "added", "untracked"),
		gitTreeChange("/w/src/other-deleted.go", "deleted", "unstaged"),
		gitTreeChange("/outside/match.go", "deleted", "unstaged"),
	}}
	rows := BuildGitFileSearchRows("/w", entries, "MATCH", snapshot, true)
	if len(rows) != 3 || gitTreeRowAt(t, rows, "/w/src/match.go").GitStatus != "M" || !gitTreeRowAt(t, rows, "/w/src/match-deleted.go").Deleted {
		t.Fatalf("搜索装饰/只看变更/删除命中 = %#v", rows)
	}
	if row := gitTreeRowAt(t, rows, "/w/unloaded/match-new.go"); row.Name != "unloaded/match-new.go" || row.GitStatus != "U" || row.Depth != 0 {
		t.Fatalf("搜索仍使用相对路径平铺 source 新文件: %+v", row)
	}
	rows = BuildGitFileSearchRows("/w", nil, "other", snapshot, false)
	if len(rows) != 1 || rows[0].Path != "/w/src/other-deleted.go" || !rows[0].Deleted {
		t.Fatalf("删除行必须匹配当前而非旧搜索词: %#v", rows)
	}
	rows = BuildGitFileSearchRows("/w", nil, "no-hit", snapshot, true)
	if len(rows) != 0 {
		t.Fatalf("不匹配删除/未跟踪行不能泄漏到搜索: %#v", rows)
	}
	rows = BuildGitFileSearchRows("/w", entries, "match", GitFileChangesSnapshot{}, true)
	if len(rows) != 2 {
		t.Fatalf("无 provider 不能伪造空搜索: %#v", rows)
	}
}
