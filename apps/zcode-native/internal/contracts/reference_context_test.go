package contracts

import (
	"reflect"
	"strings"
	"testing"
)

func TestContextReferenceBlocksRoundTrip(t *testing.T) {
	references := []DraftReference{
		{
			Kind: ReferenceKindCodeComment, Label: "a.ts:3", Destination: "src/a.ts",
			Metadata: ReferenceMetadata{WorkspacePath: "/tmp/demo", Source: "code-comment"},
			Context: &ReferenceContext{
				SourcePath: "src/a.ts", StartLine: 3, EndLine: 5,
				SelectedText: "func main() {}", Comment: "加错误处理",
			},
		},
		{
			Kind: ReferenceKindWebElement, Label: "button · 登录", Destination: "https://example.com",
			Metadata: ReferenceMetadata{WorkspacePath: "/tmp/demo", Source: "web-element"},
			Context: &ReferenceContext{
				PageURL: "https://example.com", PageTitle: "登录", TagName: "button",
				Role: "button", AccessibleName: "登录", Selector: "#login", Text: "登录",
			},
		},
		{
			Kind: ReferenceKindPptxElement, Label: "deck.pptx", Destination: "deck.pptx",
			Metadata: ReferenceMetadata{WorkspacePath: "/tmp/demo", Source: "pptx-element"},
			Context: &ReferenceContext{
				SourcePath: "deck.pptx", SlideIndex: 2, ElementID: "shape-1",
				SelectedText: "标题", Comment: "改大一号",
			},
		},
		{
			Kind: ReferenceKindSessionSelection, Label: "之前的回答", Destination: "sess_1",
			Metadata: ReferenceMetadata{WorkspacePath: "/tmp/demo", Source: "conversation"},
			Context:  &ReferenceContext{SessionID: "sess_1", Text: "之前的回答正文"},
		},
	}
	for _, reference := range references {
		if err := reference.Validate(); err != nil {
			t.Fatalf("构造引用非法 %s: %v", reference.Kind, err)
		}
	}

	scope := ReferenceScope{WorkspacePath: "/tmp/demo"}
	prompt := BuildPromptWithContextReferences("原始正文", references)
	for _, title := range []string{
		sessionSelectBlockTitle, codeCommentBlockTitle, webElementBlockTitle, pptxBlockTitle,
	} {
		if !strings.Contains(prompt, title) {
			t.Fatalf("缺少尾块 %q:\n%s", title, prompt)
		}
	}
	visible, parsed := ParseContextReferenceBlocks(prompt, scope)
	if visible != "原始正文" {
		t.Fatalf("可见正文应还原: %q", visible)
	}
	if len(parsed) != 4 {
		t.Fatalf("应解析 4 条上下文引用: %+v", parsed)
	}
	kinds := map[ReferenceKind]bool{}
	for _, reference := range parsed {
		kinds[reference.Kind] = true
	}
	for _, kind := range []ReferenceKind{
		ReferenceKindCodeComment, ReferenceKindWebElement,
		ReferenceKindPptxElement, ReferenceKindSessionSelection,
	} {
		if !kinds[kind] {
			t.Fatalf("缺少 %s 引用: %+v", kind, parsed)
		}
	}
}

func TestContextReferencePayloadDetailsRoundTrip(t *testing.T) {
	code := DraftReference{
		Kind: ReferenceKindCodeComment, Label: "a.ts", Destination: "a.ts",
		Context: &ReferenceContext{
			SourcePath: "a.ts", StartLine: 2, EndLine: 2, SelectedText: "x := 1", Comment: "c",
		},
	}
	prompt := BuildPromptWithContextReferences("", []DraftReference{code})
	visible, parsed := ParseContextReferenceBlocks(prompt, ReferenceScope{})
	if visible != "" || len(parsed) != 1 {
		t.Fatalf("代码评论往返失败: visible=%q refs=%+v", visible, parsed)
	}
	if got := parsed[0].Context; got.StartLine != 2 || got.EndLine != 2 ||
		got.SelectedText != "x := 1" || got.Comment != "c" {
		t.Fatalf("代码评论字段不一致: %+v", got)
	}

	web := DraftReference{
		Kind: ReferenceKindWebElement, Label: "a", Destination: "https://e.com",
		Context: &ReferenceContext{
			PageURL: "https://e.com", PageTitle: "", TagName: "A",
			Role: "link", AccessibleName: "主页", Selector: "a", Text: "主页",
		},
	}
	_, parsed = ParseContextReferenceBlocks(
		BuildPromptWithContextReferences("", []DraftReference{web}), ReferenceScope{})
	if len(parsed) != 1 || parsed[0].Context.TagName != "a" || parsed[0].Context.PageTitle != "" ||
		parsed[0].Context.Role != "link" || parsed[0].Context.Text != "主页" {
		t.Fatalf("Web 元素往返不一致: %+v", parsed)
	}

	pptx := DraftReference{
		Kind: ReferenceKindPptxElement, Label: "deck", Destination: "deck.pptx",
		Metadata: ReferenceMetadata{WorkspacePath: "/tmp/demo", WorkspaceIdentity: "remote-1",
			RemoteSessionID: "r1"},
		Context: &ReferenceContext{SourcePath: "deck.pptx", SlideIndex: 1, ElementID: "s1",
			SelectedText: "标题", Comment: "改字体"},
	}
	_, parsed = ParseContextReferenceBlocks(
		BuildPromptWithContextReferences("", []DraftReference{pptx}), ReferenceScope{})
	if len(parsed) != 1 {
		t.Fatalf("PPTX 往返失败: %+v", parsed)
	}
	got := parsed[0]
	if got.Context.SlideIndex != 1 || got.Context.ElementID != "s1" ||
		got.Metadata.WorkspaceIdentity != "remote-1" || got.Metadata.RemoteSessionID != "r1" {
		t.Fatalf("PPTX 元数据/字段丢失: %+v", got)
	}
}

func TestContextReferenceInvalidBlocksKeepVisibleText(t *testing.T) {
	content := "正文\n\n# userselect:\n```userselect\nnot-json\n```"
	visible, references := ParseContextReferenceBlocks(content, ReferenceScope{})
	if visible != content || len(references) != 0 {
		t.Fatalf("非法会话选区块不应吞正文: %q %+v", visible, references)
	}
	visible, references = ParseContextReferenceBlocks(
		"正文\n\n# Web page elements:\n\n## Element 1\nURL: https://e.com\n", ReferenceScope{})
	if visible != "正文\n\n# Web page elements:\n\n## Element 1\nURL: https://e.com\n" || len(references) != 0 {
		t.Fatalf("缺 Tag 的 Web 块不应吞正文: %q %+v", visible, references)
	}
}

func TestContextReferenceSerializationOrder(t *testing.T) {
	code := DraftReference{
		Kind: ReferenceKindCodeComment, Label: "a", Destination: "a",
		Context: &ReferenceContext{SourcePath: "a", StartLine: 1, EndLine: 1,
			SelectedText: "x", Comment: "c"},
	}
	selection := DraftReference{
		Kind: ReferenceKindSessionSelection, Label: "s", Destination: "sess_1",
		Context: &ReferenceContext{SessionID: "sess_1", Text: "s"},
	}
	prompt := BuildPromptWithContextReferences("正文", []DraftReference{code, selection})
	selectIndex := strings.Index(prompt, sessionSelectBlockTitle)
	codeIndex := strings.Index(prompt, codeCommentBlockTitle)
	if selectIndex < 0 || codeIndex < 0 || selectIndex > codeIndex {
		t.Fatalf("序列化顺序应为会话选区在代码评论之前: %q", prompt)
	}
}

func TestReferenceKindsValidate(t *testing.T) {
	valid := map[ReferenceKind]DraftReference{
		ReferenceKindFile:     {Kind: ReferenceKindFile, Label: "a", Destination: "a"},
		ReferenceKindSkill:    {Kind: ReferenceKindSkill, Label: "s", Destination: ""},
		ReferenceKindSubagent: {Kind: ReferenceKindSubagent, Label: "p", Destination: ""},
		ReferenceKindSession:  {Kind: ReferenceKindSession, Label: "s", Destination: "sess_1"},
		ReferenceKindPlugin:   {Kind: ReferenceKindPlugin, Label: "p", Destination: "p@m"},
		ReferenceKindMCP:      {Kind: ReferenceKindMCP, Label: "m", Destination: "m"},
		ReferenceKindCommand:  {Kind: ReferenceKindCommand, Label: "c", Destination: "goal"},
		ReferenceKindWhiteboard: {Kind: ReferenceKindWhiteboard, Label: "w",
			Destination: "board-1"},
	}
	for kind, reference := range valid {
		reference = fillReferenceDefaults(reference)
		if err := reference.Validate(); err != nil {
			t.Fatalf("%s 应合法: %v", kind, err)
		}
	}
	if got := NormalizeDraftReferences([]DraftReference{valid[ReferenceKindSkill]}, "$s"); len(got) != 1 ||
		!reflect.DeepEqual(got[0].Token, "$s") {
		t.Fatalf("技能引用默认 token 应为 $label: %+v", got)
	}
}
