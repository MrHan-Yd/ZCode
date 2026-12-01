package contracts

import "strings"

// 本文件定义 Command Center 搜索历史的纯规则。
// 持久化由 ports.SearchHistoryStore 与 platform 实现负责。

// SearchHistoryLimit 与原版 COMMAND_CENTER_HISTORY_LIMIT 一致。
const SearchHistoryLimit = 20

// SearchHistoryEntry 是一条搜索历史。
type SearchHistoryEntry struct {
	Query     string      `json:"query"`
	Scope     SearchScope `json:"scope"`
	UpdatedAt int64       `json:"updatedAt"`
}

// NormalizeSearchHistory 过滤非法条目并截断到上限；读取持久化文件后使用。
func NormalizeSearchHistory(entries []SearchHistoryEntry) []SearchHistoryEntry {
	normalized := make([]SearchHistoryEntry, 0, len(entries))
	for _, entry := range entries {
		query := strings.TrimSpace(entry.Query)
		if query == "" || query == ">" || query == "#" || query == "@" {
			continue
		}
		if !IsValidSearchScope(entry.Scope) {
			continue
		}
		normalized = append(normalized, SearchHistoryEntry{Query: query, Scope: entry.Scope, UpdatedAt: entry.UpdatedAt})
		if len(normalized) == SearchHistoryLimit {
			break
		}
	}
	return normalized
}

// PushSearchHistory 前插一条历史，大小写不敏感去重并保留最新一条。
func PushSearchHistory(entries []SearchHistoryEntry, entry SearchHistoryEntry) []SearchHistoryEntry {
	query := strings.TrimSpace(entry.Query)
	if query == "" || query == ">" || query == "#" || query == "@" {
		return NormalizeSearchHistory(entries)
	}
	if !IsValidSearchScope(entry.Scope) {
		return NormalizeSearchHistory(entries)
	}
	dedupeKey := strings.ToLower(query)
	next := make([]SearchHistoryEntry, 0, len(entries)+1)
	next = append(next, SearchHistoryEntry{Query: query, Scope: entry.Scope, UpdatedAt: entry.UpdatedAt})
	for _, existing := range NormalizeSearchHistory(entries) {
		if strings.ToLower(existing.Query) == dedupeKey {
			continue
		}
		next = append(next, existing)
	}
	if len(next) > SearchHistoryLimit {
		next = next[:SearchHistoryLimit]
	}
	return next
}
