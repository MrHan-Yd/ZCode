package contracts

import "testing"

func TestSortFileNodesDirectoriesFirst(t *testing.T) {
	nodes := []FileNode{
		{Name: "b.txt", Path: "/w/b.txt", Type: "file"},
		{Name: "Zoo", Path: "/w/Zoo", Type: "directory"},
		{Name: "a.txt", Path: "/w/a.txt", Type: "file"},
		{Name: "alpha", Path: "/w/alpha", Type: "directory"},
	}
	SortFileNodes(nodes)
	want := []string{"alpha", "Zoo", "a.txt", "b.txt"}
	for index, name := range want {
		if nodes[index].Name != name {
			t.Fatalf("排序第 %d 项 = %q, want %q", index, nodes[index].Name, name)
		}
	}
}

func TestBuildFileTreeRowsDepthAndExpansion(t *testing.T) {
	state := FileTreeState{
		RootPath: "/w",
		Children: map[string][]FileNode{
			"/w":     {{Name: "src", Path: "/w/src", Type: "directory"}, {Name: "a.txt", Path: "/w/a.txt", Type: "file"}},
			"/w/src": {{Name: "b.go", Path: "/w/src/b.go", Type: "file"}},
		},
		Expanded: map[string]bool{"/w/src": true},
		Loaded:   map[string]bool{"/w": true, "/w/src": true},
	}
	rows := BuildFileTreeRows(state)
	if len(rows) != 3 {
		t.Fatalf("rows = %#v", rows)
	}
	if rows[0].Name != "src" || rows[0].Depth != 1 || !rows[0].Expanded {
		t.Fatalf("目录行 = %+v", rows[0])
	}
	if rows[1].Name != "b.go" || rows[1].Depth != 2 {
		t.Fatalf("子文件行 = %+v", rows[1])
	}
	if rows[2].Name != "a.txt" || rows[2].Depth != 1 {
		t.Fatalf("根文件行 = %+v", rows[2])
	}
}

func TestBuildFileTreeRowsCompactsSingleDirectoryChain(t *testing.T) {
	state := FileTreeState{
		RootPath: "/w",
		Children: map[string][]FileNode{
			"/w":     {{Name: "a", Path: "/w/a", Type: "directory"}},
			"/w/a":   {{Name: "b", Path: "/w/a/b", Type: "directory"}},
			"/w/a/b": {{Name: "c.go", Path: "/w/a/b/c.go", Type: "file"}},
		},
		Loaded: map[string]bool{"/w": true, "/w/a": true, "/w/a/b": true},
	}
	rows := BuildFileTreeRows(state)
	if len(rows) != 1 {
		t.Fatalf("未展开时应只有合并后的目录行: %#v", rows)
	}
	if rows[0].Name != "a/b" || rows[0].Path != "/w/a/b" || rows[0].Depth != 1 {
		t.Fatalf("合并行 = %+v", rows[0])
	}
	if len(rows[0].CompactedPaths) != 2 {
		t.Fatalf("合并路径 = %#v", rows[0].CompactedPaths)
	}
	state.Expanded = map[string]bool{"/w/a/b": true}
	rows = BuildFileTreeRows(state)
	if len(rows) != 2 || rows[1].Name != "c.go" || rows[1].Depth != 2 {
		t.Fatalf("展开合并目录后的行 = %#v", rows)
	}
}

func TestBuildFileTreeRowsDoesNotCompactSymlinkDirectory(t *testing.T) {
	state := FileTreeState{
		RootPath: "/w",
		Children: map[string][]FileNode{
			"/w":      {{Name: "link", Path: "/w/link", Type: "directory", IsSymbolicLink: true}},
			"/w/link": {{Name: "x", Path: "/w/link/x", Type: "directory"}},
		},
		Expanded: map[string]bool{"/w/link": true},
		Loaded:   map[string]bool{"/w": true, "/w/link": true},
	}
	rows := BuildFileTreeRows(state)
	if len(rows) != 2 || rows[0].Name != "link" || rows[1].Name != "x" {
		t.Fatalf("软链接目录不应合并: %#v", rows)
	}
}

func TestFileTreeAncestorsAndParent(t *testing.T) {
	ancestors := FileTreeAncestors(`C:\w`, `C:\w\a\b\c.txt`)
	if len(ancestors) != 2 || ancestors[0] != "C:/w/a" || ancestors[1] != "C:/w/a/b" {
		t.Fatalf("ancestors = %#v", ancestors)
	}
	if parent := ParentDirectory("/w", "/w/a/b/c.txt"); parent != "/w/a/b" {
		t.Fatalf("parent = %q", parent)
	}
	if parent := ParentDirectory("/w", "/other/c.txt"); parent != "" {
		t.Fatalf("越界 parent = %q", parent)
	}
	if depth := DirectoryChildDepth("/w", "/w/a/b"); depth != 2 {
		t.Fatalf("depth = %d", depth)
	}
}

func TestBuildFileSearchRowsUsesRelativePath(t *testing.T) {
	rows := BuildFileSearchRows([]FileEntry{
		{Name: "Main.java", Path: "/w/a/Main.java", RelativePath: "a/Main.java", Type: "file"},
		{Name: "Main.java", Path: "/w/b/Main.java", RelativePath: "b/Main.java", Type: "file"},
	})
	if len(rows) != 2 || rows[0].Name != "a/Main.java" || rows[1].Name != "b/Main.java" {
		t.Fatalf("搜索结果名称 = %#v", rows)
	}
}
