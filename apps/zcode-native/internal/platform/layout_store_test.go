package platform

import (
	"context"
	"testing"
)

func TestFileLayoutStoreRoundTrip(t *testing.T) {
	store, err := NewFileLayoutStore(t.TempDir())
	if err != nil {
		t.Fatalf("构造存储失败: %v", err)
	}
	ctx := context.Background()
	if raw, err := store.Load(ctx); err != nil || raw != nil {
		t.Fatalf("缺失文件应返回 nil,nil: %q %v", raw, err)
	}
	if err := store.Save(ctx, []byte("v1")); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	if raw, err := store.Load(ctx); err != nil || string(raw) != "v1" {
		t.Fatalf("读取内容不一致: %q %v", raw, err)
	}
	if err := store.Save(ctx, []byte("v2")); err != nil {
		t.Fatalf("覆盖保存失败: %v", err)
	}
	if raw, err := store.Load(ctx); err != nil || string(raw) != "v2" {
		t.Fatalf("覆盖后内容不一致: %q %v", raw, err)
	}
}
