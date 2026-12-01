package contracts

import "testing"

func TestPushSearchHistory(t *testing.T) {
	entries := PushSearchHistory(nil, SearchHistoryEntry{Query: " First ", Scope: SearchScopeAll, UpdatedAt: 1})
	entries = PushSearchHistory(entries, SearchHistoryEntry{Query: "second", Scope: SearchScopeFiles, UpdatedAt: 2})
	entries = PushSearchHistory(entries, SearchHistoryEntry{Query: "FIRST", Scope: SearchScopeCommands, UpdatedAt: 3})
	if len(entries) != 2 {
		t.Fatalf("大小写不敏感去重后应保留 2 条: %+v", entries)
	}
	if entries[0].Query != "FIRST" || entries[0].Scope != SearchScopeCommands {
		t.Fatalf("最新条目应在最前并更新 scope: %+v", entries[0])
	}
}

func TestPushSearchHistoryIgnoresBarePrefix(t *testing.T) {
	base := []SearchHistoryEntry{{Query: "keep", Scope: SearchScopeAll, UpdatedAt: 1}}
	for _, query := range []string{"", ">", "#", "@"} {
		got := PushSearchHistory(base, SearchHistoryEntry{Query: query, Scope: SearchScopeAll, UpdatedAt: 2})
		if len(got) != 1 || got[0].Query != "keep" {
			t.Fatalf("裸前缀 %q 不应写入历史: %+v", query, got)
		}
	}
}

func TestNormalizeSearchHistoryLimitAndScope(t *testing.T) {
	entries := make([]SearchHistoryEntry, 0, SearchHistoryLimit+5)
	entries = append(entries, SearchHistoryEntry{Query: "bad", Scope: "bogus"})
	for index := 0; index < SearchHistoryLimit+5; index++ {
		entries = append(entries, SearchHistoryEntry{Query: "q", Scope: SearchScopeAll, UpdatedAt: int64(index)})
	}
	normalized := NormalizeSearchHistory(entries)
	if len(normalized) != SearchHistoryLimit {
		t.Fatalf("应截断到 %d 条: %d", SearchHistoryLimit, len(normalized))
	}
	for _, entry := range normalized {
		if entry.Scope == "bogus" {
			t.Fatal("非法 scope 应被过滤")
		}
	}
}
