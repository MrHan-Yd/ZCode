package ports

import "zcode-native/internal/contracts"

// SearchHistoryStore 按 workspaceKey 持久化 Command Center 搜索历史。
//
// 存储失败不应影响搜索；调用方把错误作为可恢复异常记录。
type SearchHistoryStore interface {
	Load(workspaceKey string) ([]contracts.SearchHistoryEntry, error)
	Save(workspaceKey string, entries []contracts.SearchHistoryEntry) error
}
