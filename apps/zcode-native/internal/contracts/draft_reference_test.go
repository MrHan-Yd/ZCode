package contracts

import (
	"testing"
)

func TestDraftDocumentRoundTripKeepsStructuredReferences(t *testing.T) {
	scope := draftScope("/tmp/demo", "", "s1")
	file := DraftReference{
		Kind: ReferenceKindFile, Label: "a.ts", Destination: "src/a.ts", Token: "@a.ts",
		Markdown: BuildFileMentionMarkdown("src/a.ts", "a.ts", "file"),
		Metadata: ReferenceMetadata{WorkspacePath: "/tmp/demo", Source: "workspace"},
	}
	comment := DraftReference{
		Kind: ReferenceKindCodeComment, Label: "a.ts:3", Destination: "src/a.ts",
		Metadata: ReferenceMetadata{WorkspacePath: "/tmp/demo", Source: "code-comment"},
		Context: &ReferenceContext{SourcePath: "src/a.ts", StartLine: 3, EndLine: 4,
			SelectedText: "x", Comment: "c"},
	}
	draft := ComposerDraft{
		Text:       "看 @a.ts",
		References: []DraftReference{file, comment},
		Mode:       ComposerModeBuild,
		UpdatedAt:  7,
	}
	expected, ok := NormalizeComposerDraft(draft)
	if !ok {
		t.Fatal("草稿应被接受")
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
	if !ok || !restored.Equal(expected) {
		t.Fatalf("引用 roundtrip 不一致:\n got %+v\nwant %+v", restored, expected)
	}
	if restored.References[0].Detached || restored.References[0].TokenStart != len("看 ") {
		t.Fatalf("恢复后应按正文重新定位: %+v", restored.References[0])
	}
	if restored.References[1].Context == nil || restored.References[1].Context.Comment != "c" {
		t.Fatalf("上下文引用载荷丢失: %+v", restored.References[1])
	}
}

func TestParseDraftDocumentDropsInvalidReferences(t *testing.T) {
	raw := []byte(`{"version":1,"workspaces":{"/tmp/demo":{"scopes":{"root":{"text":"看 @a.ts",
		"references":[
			{"id":"file:a","kind":"file","label":"a.ts","destination":"a.ts","token":"@a.ts"},
			{"id":"bad","kind":"plugin","label":"x","destination":"not-a-plugin"},
			{"id":"bad2","kind":"unknown","label":"x","destination":"x"}
		]}}}}}`)
	document, err := ParseDraftDocument(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	draft, ok := document.Draft(draftScope("/tmp/demo", "", "root"))
	if !ok {
		t.Fatal("草稿不应整体丢弃")
	}
	if len(draft.References) != 1 || draft.References[0].Kind != ReferenceKindFile {
		t.Fatalf("非法引用应只丢弃自身: %+v", draft.References)
	}
}

func TestComposerDraftIsNotEmptyWithContextReferenceOnly(t *testing.T) {
	reference := DraftReference{
		Kind: ReferenceKindWebElement, Label: "button", Destination: "https://e.com",
		Context: &ReferenceContext{PageURL: "https://e.com", TagName: "button", Text: "x"},
	}
	draft := ComposerDraft{References: []DraftReference{reference}}
	if draft.IsEmpty() {
		t.Fatal("只有上下文引用也应视为非空草稿")
	}
}
