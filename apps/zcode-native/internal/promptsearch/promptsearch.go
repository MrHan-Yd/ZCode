// Package promptsearch 提供 ND37 提示词库的本地搜索/排序纯函数。
//
// 放在 contracts 之外的独立包，是因为 NFKC 归一需要 golang.org/x/text；
// contracts 层按架构策略只能依赖标准库。搜索仍只消费 Host 返回的摘要，
// 不读写文件、不发 RPC。
package promptsearch

import (
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"zcode-native/internal/contracts"
)

// NormalizePromptSearchText 使用 NFKC 折叠全角字符并转小写，供本地搜索比较。
func NormalizePromptSearchText(value string) string {
	return strings.ToLower(norm.NFKC.String(value))
}

func promptRuneIndex(value string, byteIndex int) int {
	if byteIndex <= 0 {
		return 0
	}
	return utf8.RuneCountInString(value[:byteIndex])
}

// ScorePromptTemplate 计算搜索相关性：alias 精确 0，title 前缀 100+，
// title 子串 200+，标签 300+，正文预览 400+；不匹配返回 false。
func ScorePromptTemplate(item contracts.PromptTemplateSummary, query string) (int, bool) {
	normalizedQuery := NormalizePromptSearchText(strings.TrimSpace(query))
	if normalizedQuery == "" {
		return 0, true
	}
	if item.Alias != nil {
		if NormalizePromptSearchText(*item.Alias) == normalizedQuery {
			return 0, true
		}
	}
	title := NormalizePromptSearchText(item.Title)
	if strings.HasPrefix(title, normalizedQuery) {
		return 100 + utf8.RuneCountInString(title) - utf8.RuneCountInString(normalizedQuery), true
	}
	if index := strings.Index(title, normalizedQuery); index >= 0 {
		return 200 + promptRuneIndex(title, index), true
	}
	tagIndex := -1
	for _, tag := range item.Tags {
		index := strings.Index(NormalizePromptSearchText(tag), normalizedQuery)
		if index < 0 {
			continue
		}
		position := promptRuneIndex(NormalizePromptSearchText(tag), index)
		if tagIndex < 0 || position < tagIndex {
			tagIndex = position
		}
	}
	if tagIndex >= 0 {
		return 300 + tagIndex, true
	}
	preview := NormalizePromptSearchText(item.ContentPreview)
	if index := strings.Index(preview, normalizedQuery); index >= 0 {
		return 400 + promptRuneIndex(preview, index), true
	}
	return 0, false
}

func comparePromptFloatDesc(left, right float64) int {
	switch {
	case left > right:
		return -1
	case left < right:
		return 1
	default:
		return 0
	}
}

func comparePromptNullableDesc(left, right *float64) int {
	if left == nil && right == nil {
		return 0
	}
	// 未使用（nil）排在已使用之后。
	if left == nil {
		return 1
	}
	if right == nil {
		return -1
	}
	return comparePromptFloatDesc(*left, *right)
}

// ComparePromptTemplates 与 classic 一致：pinned 优先，其次按视图模式，最后 id 兜底。
func ComparePromptTemplates(left, right contracts.PromptTemplateSummary, mode string) int {
	if left.Pinned != right.Pinned {
		if left.Pinned {
			return -1
		}
		return 1
	}
	var result int
	switch contracts.ResolvePromptLibrarySortMode(mode) {
	case "recentUpdated":
		result = comparePromptFloatDesc(left.UpdatedAt, right.UpdatedAt)
	case "name":
		result = strings.Compare(strings.ToLower(left.Title), strings.ToLower(right.Title))
		if result == 0 {
			result = strings.Compare(left.Title, right.Title)
		}
	default:
		result = comparePromptNullableDesc(left.LastUsedAt, right.LastUsedAt)
	}
	if result != 0 {
		return result
	}
	return strings.Compare(left.ID, right.ID)
}

// SortPromptTemplates 返回按视图模式稳定排序的新切片，不修改入参。
func SortPromptTemplates(items []contracts.PromptTemplateSummary, mode string) []contracts.PromptTemplateSummary {
	sorted := append([]contracts.PromptTemplateSummary(nil), items...)
	resolved := contracts.ResolvePromptLibrarySortMode(mode)
	sort.SliceStable(sorted, func(i, j int) bool {
		return ComparePromptTemplates(sorted[i], sorted[j], resolved) < 0
	})
	return sorted
}

// FilterPromptTemplates 按 query 过滤并按相关性排序；空 query 原样返回副本。
func FilterPromptTemplates(items []contracts.PromptTemplateSummary, query string) []contracts.PromptTemplateSummary {
	if strings.TrimSpace(query) == "" {
		return append([]contracts.PromptTemplateSummary(nil), items...)
	}
	scoreByID := make(map[string]int, len(items))
	for _, item := range items {
		if score, ok := ScorePromptTemplate(item, query); ok {
			scoreByID[item.ID] = score
		}
	}
	filtered := make([]contracts.PromptTemplateSummary, 0, len(scoreByID))
	for _, item := range items {
		if _, ok := scoreByID[item.ID]; ok {
			filtered = append(filtered, item)
		}
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		left, right := filtered[i], filtered[j]
		leftScore, rightScore := scoreByID[left.ID], scoreByID[right.ID]
		if leftScore != rightScore {
			return leftScore < rightScore
		}
		if left.Pinned != right.Pinned {
			return left.Pinned
		}
		if compared := comparePromptNullableDesc(left.LastUsedAt, right.LastUsedAt); compared != 0 {
			return compared < 0
		}
		return left.ID < right.ID
	})
	return filtered
}
