package contracts

import (
	"sort"
	"strings"
	"unicode"
)

func scoreMentionText(text, query string) (int, bool) {
	normalizedText := strings.ToLower(strings.TrimSpace(text))
	normalizedQuery := strings.ToLower(strings.TrimSpace(query))
	if normalizedText == "" {
		return 0, false
	}
	if normalizedQuery == "" {
		return 0, true
	}
	if strings.HasPrefix(normalizedText, normalizedQuery) {
		return len(normalizedText) - len(normalizedQuery), true
	}
	if index := strings.Index(normalizedText, normalizedQuery); index >= 0 {
		return 100 + index, true
	}
	if hasHanRune(normalizedQuery) {
		return 0, false
	}
	score := 200
	searchStart := 0
	for _, char := range normalizedQuery {
		index := strings.IndexRune(normalizedText[searchStart:], char)
		if index < 0 {
			return 0, false
		}
		score += index
		searchStart += index + len(string(char))
	}
	return score + len(normalizedText) - len(normalizedQuery), true
}

func hasHanRune(text string) bool {
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func scoreMentionCandidate(candidate MentionCandidate, query string) (int, bool) {
	best := -1
	consider := func(score int, penalty int) {
		if best < 0 || score+penalty < best {
			best = score + penalty
		}
	}
	if score, ok := scoreMentionText(candidate.Value, query); ok {
		consider(score, 0)
	}
	if score, ok := scoreMentionText(candidate.Label, query); ok {
		consider(score, 50)
	}
	if score, ok := scoreMentionText(candidate.Description, query); ok {
		consider(score, 250)
	}
	for _, keyword := range candidate.Keywords {
		if score, ok := scoreMentionText(keyword, query); ok {
			consider(score, 450)
		}
	}
	return best, best >= 0
}

// FilterMentionCandidates 按评分排序候选；空 query 保持原顺序。
func FilterMentionCandidates(items []MentionCandidate, query string) []MentionCandidate {
	normalized := strings.ToLower(strings.TrimSpace(query))
	if normalized == "" {
		return items
	}
	type scored struct {
		index     int
		score     int
		candidate MentionCandidate
	}
	ranked := make([]scored, 0, len(items))
	for index, candidate := range items {
		score, ok := scoreMentionCandidate(candidate, normalized)
		if !ok {
			continue
		}
		ranked = append(ranked, scored{index: index, score: score, candidate: candidate})
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score < ranked[j].score
		}
		if ranked[i].index != ranked[j].index {
			return ranked[i].index < ranked[j].index
		}
		return strings.ToLower(ranked[i].candidate.Label) < strings.ToLower(ranked[j].candidate.Label)
	})
	filtered := make([]MentionCandidate, 0, len(ranked))
	for _, item := range ranked {
		filtered = append(filtered, item.candidate)
	}
	return filtered
}

// BestMentionCandidateIndex 返回最佳候选下标；空 query 返回 0。
func BestMentionCandidateIndex(items []MentionCandidate, query string) int {
	if strings.TrimSpace(query) == "" || len(items) == 0 {
		return 0
	}
	bestIndex, bestScore := 0, -1
	for index, candidate := range items {
		score, ok := scoreMentionCandidate(candidate, query)
		if !ok {
			continue
		}
		if bestScore < 0 || score < bestScore {
			bestIndex, bestScore = index, score
		}
	}
	return bestIndex
}

// BuildMentionGroups 按触发词分组、过滤与裁剪；空 query 每组只保留预览条数。
func BuildMentionGroups(trigger MentionTrigger, query string, items []MentionCandidate) []MentionGroup {
	categories := MentionCategoriesForTrigger(trigger)
	byCategory := make(map[MentionCategory][]MentionCandidate, len(categories))
	for _, candidate := range items {
		if candidate.Validate() != nil {
			continue
		}
		byCategory[candidate.Category] = append(byCategory[candidate.Category], candidate)
	}
	groups := make([]MentionGroup, 0, len(categories))
	total := 0
	for _, category := range categories {
		filtered := FilterMentionCandidates(byCategory[category], query)
		if strings.TrimSpace(query) == "" && len(filtered) > MentionGroupPreviewLimit {
			filtered = filtered[:MentionGroupPreviewLimit]
		}
		if total+len(filtered) > MaxMentionCandidates {
			filtered = filtered[:max(0, MaxMentionCandidates-total)]
		}
		total += len(filtered)
		groups = append(groups, MentionGroup{
			Category: category,
			Title:    mentionGroupTitle(category),
			Items:    filtered,
			Empty:    mentionGroupEmpty(category),
		})
	}
	return groups
}

// FlattenMentionGroups 返回可见分组内的候选顺序，供键盘导航使用。
func FlattenMentionGroups(groups []MentionGroup) []MentionCandidate {
	flat := make([]MentionCandidate, 0)
	for _, group := range groups {
		if !group.Visible() {
			continue
		}
		flat = append(flat, group.Items...)
	}
	return flat
}
