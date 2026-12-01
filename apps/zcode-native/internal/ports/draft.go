package ports

import "context"

// DraftStore 是 composer 草稿文档的持久化端口。
//
// Load 在文件不存在时返回 nil, nil；Save 必须原子替换，避免半截 JSON。
type DraftStore interface {
	Load(ctx context.Context) ([]byte, error)
	Save(ctx context.Context, data []byte) error
}
