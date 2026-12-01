package contracts

import (
	"strings"
	"testing"
)

func TestDraftDocumentRoundTrip(t *testing.T) {
	scope := draftScope("/tmp/demo", "", "s1")
	draft := ComposerDraft{
		Text:                  "实现 ND11",
		EditorStateJSON:       `{"blocks":1}`,
		Mention:               &ComposerMention{ID: "m1", Category: "files", Label: "a.go", Value: "/a.go", Markdown: "@a.go"},
		Mode:                  ComposerModeYolo,
		PlanEnabled:           true,
		ModelSelection:        &DraftModelSelection{ProviderID: "zcode", ModelID: "claude", ReasoningLevel: "high"},
		OrchestrationEnabled:  true,
		SubagentPool:          []string{"general-purpose", "planner"},
		OrchestrationTouched:  true,
		LastPlanTransitionID:  "t1",
		LastPermissionGrantID: "g1",
		UpdatedAt:             123,
	}
	document, ok := EmptyDraftDocument().WithDraft(scope, draft)
	if !ok {
		t.Fatal("写入草稿失败")
	}
	raw, err := EncodeDraftDocument(document)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	parsed, err := ParseDraftDocument(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	restored, ok := parsed.Draft(scope)
	if !ok || !restored.Equal(draft) {
		t.Fatalf("roundtrip 不一致: %+v vs %+v", restored, draft)
	}
}

func TestParseDraftDocumentNormalizesPlanAndBadEntries(t *testing.T) {
	raw := []byte(`{"version":1,"workspaces":{"/tmp/demo":{"scopes":{
		"root":{"text":"a","mode":"plan"},
		"bad-model":{"text":"b","modelSelection":{"providerId":"p","modelId":"m","reasoningLevel":""}},
		"bad-mention":{"text":"c","mention":{"id":"m","category":"nope"}},
		"no-text":{"mode":"build"},
		"empty":{"text":"   ","planEnabled":true}
	}}}}`)
	document, err := ParseDraftDocument(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	root, ok := document.Draft(draftScope("/tmp/demo", "", "root"))
	if !ok || root.Mode != ComposerModeBuild || !root.PlanEnabled {
		t.Fatalf("plan 应读回 build + planEnabled: %+v", root)
	}
	model, ok := document.Draft(draftScope("/tmp/demo", "", "bad-model"))
	if !ok || model.ModelSelection == nil || model.ModelSelection.ProviderID != "p" ||
		model.ModelSelection.ReasoningLevel != "" {
		t.Fatalf("坏 options 应保留模型身份: %+v", model.ModelSelection)
	}
	mention, ok := document.Draft(draftScope("/tmp/demo", "", "bad-mention"))
	if !ok || mention.Text != "c" || mention.Mention != nil {
		t.Fatalf("非法 mention 只丢弃 mention: %+v", mention)
	}
	for _, scopeID := range []string{"no-text", "empty"} {
		if _, ok := document.Draft(draftScope("/tmp/demo", "", scopeID)); ok {
			t.Fatalf("scope %q 不应保留", scopeID)
		}
	}
}

func TestParseDraftDocumentRejectsCorruptAndVersionMismatch(t *testing.T) {
	if _, err := ParseDraftDocument([]byte("{")); err == nil {
		t.Fatal("损坏 JSON 应返回错误")
	}
	document, err := ParseDraftDocument([]byte(`{"version":2,"workspaces":{"/tmp/demo":{"scopes":{"s":{"text":"a"}}}}}`))
	if err != nil {
		t.Fatalf("版本不符不应报错: %v", err)
	}
	if len(document.Workspaces) != 0 {
		t.Fatal("版本不符应回空文档")
	}
}

func TestEncodeDraftDocumentDropsEmptyScopes(t *testing.T) {
	scope := draftScope("/tmp/demo", "", "s1")
	document, _ := EmptyDraftDocument().WithDraft(scope, ComposerDraft{Text: "  ", PlanEnabled: true})
	raw, err := EncodeDraftDocument(document)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	if strings.Contains(string(raw), "s1") {
		t.Fatalf("空草稿不应落盘: %s", raw)
	}
}
