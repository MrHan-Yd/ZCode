package contracts

import (
	"sort"
	"strings"
)

// NormalizeDraftReferences 归一引用、去重、限量，并按正文重新定位 token。
func NormalizeDraftReferences(references []DraftReference, text string) []DraftReference {
	if len(references) == 0 {
		return nil
	}
	normalized := make([]DraftReference, 0, min(len(references), MaxDraftReferences))
	seen := make(map[string]struct{}, len(references))
	for _, raw := range references {
		reference := fillReferenceDefaults(raw.Clone())
		if reference.Validate() != nil {
			continue
		}
		key := referenceDedupeKey(reference)
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		normalized = append(normalized, reference)
		if len(normalized) == MaxDraftReferences {
			break
		}
	}
	return ReconcileReferenceTokens(normalized, text)
}

// ReconcileReferenceTokens 为 mention 引用定位 token；找不到时标 detached，撤销后重新挂回。
func ReconcileReferenceTokens(references []DraftReference, text string) []DraftReference {
	if len(references) == 0 {
		return references
	}
	claimed := make([][2]int, 0, len(references))
	next := 0
	for index := range references {
		reference := &references[index]
		if IsContextReferenceKind(reference.Kind) || reference.Token == "" {
			reference.Detached = false
			reference.TokenStart, reference.TokenEnd = 0, 0
			continue
		}
		start, end, found := findUnclaimedToken(text, reference.Token, claimed, next)
		if !found {
			start, end, found = findUnclaimedToken(text, reference.Token, claimed, 0)
		}
		if !found {
			reference.Detached = true
			reference.TokenStart, reference.TokenEnd = 0, 0
			continue
		}
		reference.Detached = false
		reference.TokenStart, reference.TokenEnd = start, end
		claimed = append(claimed, [2]int{start, end})
		next = end
	}
	return references
}

func findUnclaimedToken(text, token string, claimed [][2]int, from int) (int, int, bool) {
	for start := from; start <= len(text)-len(token); {
		index := strings.Index(text[start:], token)
		if index < 0 {
			return 0, 0, false
		}
		start += index
		end := start + len(token)
		if !overlapsClaimed(start, end, claimed) {
			return start, end, true
		}
		start += len(token)
	}
	return 0, 0, false
}

func overlapsClaimed(start, end int, claimed [][2]int) bool {
	for _, span := range claimed {
		if start < span[1] && span[0] < end {
			return true
		}
	}
	return false
}

// BuildSendPrompt 生成发送正文：先替换 mention token 为 canonical markdown，再追加上下文尾块。
func BuildSendPrompt(draft ComposerDraft) string {
	text := draft.Text
	references := ReconcileReferenceTokens(cloneReferences(draft.References), text)
	type replacement struct {
		start, end int
		markdown   string
	}
	replacements := make([]replacement, 0, len(references))
	for _, reference := range references {
		if IsContextReferenceKind(reference.Kind) || reference.Detached ||
			reference.Token == "" || reference.Markdown == "" || reference.Markdown == reference.Token {
			continue
		}
		if reference.TokenEnd <= reference.TokenStart || reference.TokenEnd > len(text) {
			continue
		}
		if text[reference.TokenStart:reference.TokenEnd] != reference.Token {
			continue
		}
		replacements = append(replacements, replacement{
			start: reference.TokenStart, end: reference.TokenEnd, markdown: reference.Markdown,
		})
	}
	sort.Slice(replacements, func(i, j int) bool { return replacements[i].start > replacements[j].start })
	for _, item := range replacements {
		text = text[:item.start] + item.markdown + text[item.end:]
	}
	return BuildPromptWithContextReferences(text, references)
}

func cloneReferences(references []DraftReference) []DraftReference {
	cloned := make([]DraftReference, len(references))
	for index, reference := range references {
		cloned[index] = reference.Clone()
	}
	return cloned
}
