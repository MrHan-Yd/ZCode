package platform

import (
	"os"
	"path/filepath"
	"testing"

	"zcode-native/internal/contracts"
)

func TestDirectoryChecker(t *testing.T) {
	root := t.TempDir()
	checker := DirectoryChecker{}
	if got := checker.Check(root); got != contracts.WorkspaceAvailabilityAvailable {
		t.Fatalf("临时目录应可用: %q", got)
	}
	if got := checker.Check(filepath.Join(root, "missing")); got != contracts.WorkspaceAvailabilityMissing {
		t.Fatalf("缺失目录应返回 missing: %q", got)
	}
	filePath := filepath.Join(root, "file.txt")
	if err := os.WriteFile(filePath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := checker.Check(filePath); got != contracts.WorkspaceAvailabilityUnreadable {
		t.Fatalf("普通文件不应被当作 workspace: %q", got)
	}
	if got := checker.Check(""); got != contracts.WorkspaceAvailabilityMissing {
		t.Fatalf("空路径应返回 missing: %q", got)
	}
}

func TestSearchHistoryStoreRoundTrip(t *testing.T) {
	store, err := NewFileSearchHistoryStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	entries := []contracts.SearchHistoryEntry{
		{Query: "first", Scope: contracts.SearchScopeAll, UpdatedAt: 1},
		{Query: "second", Scope: contracts.SearchScopeFiles, UpdatedAt: 2},
	}
	if err := store.Save("id-1", entries); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	loaded, err := store.Load("id-1")
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if len(loaded) != 2 || loaded[0].Query != "first" || loaded[1].Scope != contracts.SearchScopeFiles {
		t.Fatalf("历史内容错误: %+v", loaded)
	}

	other, err := store.Load("id-2")
	if err != nil {
		t.Fatalf("读取其他 key 失败: %v", err)
	}
	if len(other) != 0 {
		t.Fatalf("不同 workspace 不应共享历史: %+v", other)
	}
}

func TestSearchHistoryStoreRejectsBadJSON(t *testing.T) {
	root := t.TempDir()
	store, err := NewFileSearchHistoryStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "command-center-history"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.path("id-1"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load("id-1"); err == nil {
		t.Fatal("坏 JSON 应报错")
	}
}

func TestSearchHistoryStoreRequiresRoot(t *testing.T) {
	if _, err := NewFileSearchHistoryStore("  "); err == nil {
		t.Fatal("空根应报错")
	}
}
