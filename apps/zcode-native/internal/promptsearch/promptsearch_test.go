package promptsearch

import (
	"testing"

	"zcode-native/internal/contracts"
)

func promptFloat(value float64) *float64 { return &value }
func promptString(value string) *string  { return &value }

func derefFloat(value *float64, fallback float64) float64 {
	if value == nil {
		return fallback
	}
	return *value
}

func TestPromptLibrarySearchScoring(t *testing.T) {
	base := contracts.PromptTemplateSummary{ID: "x", Title: "Title", Tags: []string{}, ContentPreview: "preview", CreatedAt: 1, UpdatedAt: 1}
	aliasItem := base
	aliasItem.Alias = promptString("go")
	if score, ok := ScorePromptTemplate(aliasItem, "GO"); !ok || score != 0 {
		t.Fatalf("alias 精确匹配应为 0: %d %v", score, ok)
	}
	prefix := base
	prefix.Title = "go.mod"
	if score, ok := ScorePromptTemplate(prefix, "go"); !ok || score != 100+6-2 {
		t.Fatalf("title 前缀分数错误: %d %v", score, ok)
	}
	substring := base
	substring.Title = "let us go now"
	if score, ok := ScorePromptTemplate(substring, "go"); !ok || score != 200+7 {
		t.Fatalf("title 子串分数错误: %d %v", score, ok)
	}
	tag := base
	tag.Tags = []string{"zzz", "go"}
	if score, ok := ScorePromptTemplate(tag, "go"); !ok || score != 300 {
		t.Fatalf("tag 分数错误: %d %v", score, ok)
	}
	preview := base
	preview.ContentPreview = "please go home"
	if score, ok := ScorePromptTemplate(preview, "go"); !ok || score != 400+7 {
		t.Fatalf("preview 分数错误: %d %v", score, ok)
	}
	if _, ok := ScorePromptTemplate(base, "nomatch"); ok {
		t.Fatal("不匹配应返回 false")
	}
	if score, ok := ScorePromptTemplate(base, "   "); !ok || score != 0 {
		t.Fatalf("空 query 应为 0: %d %v", score, ok)
	}

	// NFKC 折叠全角字母，且大小写不敏感。
	fullWidth := base
	fullWidth.Title = "ＧＯ语言"
	if score, ok := ScorePromptTemplate(fullWidth, "go"); !ok || score != 100+4-2 {
		t.Fatalf("NFKC 前缀分数错误: %d %v", score, ok)
	}
}

func TestFilterPromptTemplatesStableTieBreak(t *testing.T) {
	makeItem := func(id string, pinned bool, lastUsed *float64) contracts.PromptTemplateSummary {
		return contracts.PromptTemplateSummary{
			ID: id, Title: "Title", Tags: []string{"go"}, ContentPreview: "x",
			Pinned: pinned, LastUsedAt: lastUsed, CreatedAt: 1, UpdatedAt: 1,
		}
	}
	items := []contracts.PromptTemplateSummary{
		makeItem("a", false, promptFloat(10)),
		makeItem("b", true, nil),
		makeItem("c", false, nil),
	}
	ordered := FilterPromptTemplates(items, "go")
	if len(ordered) != 3 || ordered[0].ID != "b" || ordered[1].ID != "a" || ordered[2].ID != "c" {
		t.Fatalf("同分应 pinned 优先再 lastUsedAt 降序: %v", []string{ordered[0].ID, ordered[1].ID, ordered[2].ID})
	}
	if copyAll := FilterPromptTemplates(items, ""); len(copyAll) != 3 || &copyAll[0] == &items[0] {
		t.Fatalf("空 query 应返回独立副本: %+v", copyAll)
	}
	// id 兜底：同分同 pinned 同 lastUsed。
	ids := []contracts.PromptTemplateSummary{makeItem("z", false, nil), makeItem("m", false, nil)}
	ordered = FilterPromptTemplates(ids, "go")
	if ordered[0].ID != "m" || ordered[1].ID != "z" {
		t.Fatalf("id 兜底排序错误: %+v", ordered)
	}
}

func TestSortPromptTemplatesModes(t *testing.T) {
	makeItem := func(id string, pinned bool, lastUsed, updated *float64, title string) contracts.PromptTemplateSummary {
		return contracts.PromptTemplateSummary{
			ID: id, Title: title, Tags: []string{}, ContentPreview: "", Pinned: pinned,
			LastUsedAt: lastUsed, CreatedAt: 1, UpdatedAt: derefFloat(updated, 1),
		}
	}
	items := []contracts.PromptTemplateSummary{
		makeItem("c", false, nil, promptFloat(5), "Bravo"),
		makeItem("b", false, promptFloat(9), promptFloat(2), "alpha"),
		makeItem("a", true, nil, promptFloat(1), "Zulu"),
	}
	recentUsed := SortPromptTemplates(items, "recentUsed")
	got := []string{recentUsed[0].ID, recentUsed[1].ID, recentUsed[2].ID}
	if got[0] != "a" || got[1] != "b" || got[2] != "c" {
		t.Fatalf("recentUsed 排序错误: %v", got)
	}
	recentUpdated := SortPromptTemplates(items, "recentUpdated")
	if recentUpdated[0].ID != "a" || recentUpdated[1].ID != "c" || recentUpdated[2].ID != "b" {
		t.Fatalf("recentUpdated 排序错误: %+v", recentUpdated)
	}
	byName := SortPromptTemplates(items, "name")
	if byName[0].ID != "a" || byName[1].ID != "b" || byName[2].ID != "c" {
		t.Fatalf("name 排序错误: %+v", byName)
	}
	// 未知模式回落 recentUsed。
	fallback := SortPromptTemplates(items, "bogus")
	if fallback[1].ID != "b" {
		t.Fatalf("未知模式应回落 recentUsed: %+v", fallback)
	}
}
