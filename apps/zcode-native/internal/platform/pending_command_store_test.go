package platform

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestFilePendingCommandStoreRoundTrip(t *testing.T) {
	root := t.TempDir()
	store, err := NewFilePendingCommandStore(root)
	if err != nil {
		t.Fatalf("构造存储失败: %v", err)
	}
	ctx := context.Background()
	if raw, err := store.Load(ctx); err != nil || raw != nil {
		t.Fatalf("缺失文件应返回 nil,nil: %q %v", raw, err)
	}
	if err := store.Save(ctx, []byte(`[{"commandId":"c"}]`)); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	if raw, err := store.Load(ctx); err != nil || string(raw) != `[{"commandId":"c"}]` {
		t.Fatalf("读取内容不一致: %q %v", raw, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("读取目录失败: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "v4-pending-commands.json" {
		t.Fatalf("不应残留临时文件: %+v", entries)
	}
	if err := store.Save(ctx, nil); err != nil {
		t.Fatalf("清空失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "v4-pending-commands.json")); !os.IsNotExist(err) {
		t.Fatalf("空账本应删除文件: %v", err)
	}
}

func TestFilePendingCommandStoreRejectsEmptyRoot(t *testing.T) {
	if _, err := NewFilePendingCommandStore("  "); err == nil {
		t.Fatal("空根应拒绝")
	}
}
