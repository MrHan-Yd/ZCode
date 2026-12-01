package ports

import "context"

// LayoutStore 是窗口布局文档的持久化端口。
//
// Load 在文件不存在时返回 nil, nil；Save 必须原子替换，避免半截 JSON。
type LayoutStore interface {
	Load(ctx context.Context) ([]byte, error)
	Save(ctx context.Context, data []byte) error
}
