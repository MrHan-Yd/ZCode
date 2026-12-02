package contracts

import "testing"

func TestSplitFileLinesKeepsInnerEmptyLines(t *testing.T) {
	lines := SplitFileLines("a\n\nb\n")
	if len(lines) != 3 || lines[0] != "a" || lines[1] != "" || lines[2] != "b" {
		t.Fatalf("SplitFileLines = %#v", lines)
	}
	if lines := SplitFileLines("a\r\nb"); len(lines) != 2 || lines[1] != "b" {
		t.Fatalf("CRLF 行应去掉 \\r: %#v", lines)
	}
	if lines := SplitFileLines(""); lines != nil {
		t.Fatalf("空内容应为 nil: %#v", lines)
	}
	if lines := SplitFileLines("\n"); len(lines) != 1 || lines[0] != "" {
		t.Fatalf("单换行应保留一个空行: %#v", lines)
	}
}

func TestFileTextSliceLineCount(t *testing.T) {
	slice := FileTextSlice{Content: "one\ntwo\n"}
	if slice.LineCount() != 2 {
		t.Fatalf("LineCount = %d", slice.LineCount())
	}
	binary := FileTextSlice{Content: "", IsBinary: true}
	if binary.LineCount() != 0 {
		t.Fatalf("二进制行数应为 0: %d", binary.LineCount())
	}
}

func TestWorkspacePathHelpers(t *testing.T) {
	root := `C:\work\demo`
	file := `C:\work\demo\src\main.go`
	if !IsPathInside(root, file) {
		t.Fatal("子路径应判定为 workspace 内")
	}
	if IsPathInside(root, `C:\work\demox\main.go`) {
		t.Fatal("前缀相同但不同目录不应判定为内部")
	}
	if got := WorkspaceRelativePath(root, file); got != "src/main.go" {
		t.Fatalf("relative = %q", got)
	}
	if got := NormalizePathKey(`/work\demo/src/`); got != "/work/demo/src" {
		t.Fatalf("normalize = %q", got)
	}
	if got := PathLeaf(`C:\work\demo\src\main.go`); got != "main.go" {
		t.Fatalf("leaf = %q", got)
	}
	crumbs := Breadcrumbs(root, file)
	if len(crumbs) != 2 || crumbs[0] != "src" || crumbs[1] != "main.go" {
		t.Fatalf("breadcrumbs = %#v", crumbs)
	}
	if IsPathInside("", file) {
		t.Fatal("空 root 不应包含任何路径")
	}
}

func TestInferFileLanguage(t *testing.T) {
	cases := map[string]string{
		"/w/a.go": "go", "/w/b.ts": "ts", "/w/c.tsx": "ts",
		"/w/d.py": "python", "/w/e.unknown": "", "/w/.env": "",
	}
	for path, want := range cases {
		if got := InferFileLanguage(path); got != want {
			t.Fatalf("InferFileLanguage(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestNormalizeDriveRootAndContainment(t *testing.T) {
	if got := NormalizePathKey(`C:\`); got != "C:/" {
		t.Fatalf("盘符根 = %q", got)
	}
	if !IsPathInside(`C:\`, `C:\work\a.go`) {
		t.Fatal("盘符根应包含其下的路径")
	}
	if got := WorkspaceRelativePath(`C:\work`, `C:\work\a.go`); got != "a.go" {
		t.Fatalf("盘符相对路径 = %q", got)
	}
	ancestors := FileTreeAncestors(`C:\`, `C:\work\a.go`)
	if len(ancestors) != 1 || ancestors[0] != "C:/work" {
		t.Fatalf("盘符祖先 = %#v", ancestors)
	}
}

func TestFileNodeAndStatValidation(t *testing.T) {
	if err := (FileNode{Name: "a", Path: "/w/a", Type: "file"}).Validate(); err != nil {
		t.Fatalf("合法条目被拒绝: %v", err)
	}
	if err := (FileNode{Name: "", Path: "/w/a", Type: "file"}).Validate(); err == nil {
		t.Fatal("空名称应被拒绝")
	}
	if err := (FileNode{Name: "a", Path: "/w/a", Type: "socket"}).Validate(); err == nil {
		t.Fatal("未知类型应被拒绝")
	}
	if err := (EditorInfo{ID: "vscode", Name: "VS Code"}).Validate(); err != nil {
		t.Fatalf("合法编辑器被拒绝: %v", err)
	}
}
