package contracts

import (
	"strings"
	"testing"
)

func TestBuildSendPromptReplacesTokensAndAppendsContext(t *testing.T) {
	fileToken := "@a.ts"
	fileRef := DraftReference{
		Kind: ReferenceKindFile, Label: "a.ts", Destination: "src/a.ts",
		Token: fileToken, Markdown: BuildFileMentionMarkdown("src/a.ts", "a.ts", "file"),
		Metadata: ReferenceMetadata{WorkspacePath: "/tmp/demo"},
	}
	comment := DraftReference{
		Kind: ReferenceKindCodeComment, Label: "a.ts:3", Destination: "src/a.ts",
		Metadata: ReferenceMetadata{WorkspacePath: "/tmp/demo"},
		Context: &ReferenceContext{
			SourcePath: "src/a.ts", StartLine: 3, EndLine: 5,
			SelectedText: "func main() {}", Comment: "这里要加错误处理",
		},
	}
	draft := ComposerDraft{Text: "看看 " + fileToken + " 这段", References: []DraftReference{fileRef, comment}}
	normalized, ok := NormalizeComposerDraft(draft)
	if !ok {
		t.Fatal("草稿应被接受")
	}
	if normalized.References[0].Detached || normalized.References[0].TokenStart != len("看看 ") {
		t.Fatalf("token 应定位到正文: %+v", normalized.References[0])
	}
	prompt := BuildSendPrompt(normalized)
	if !strings.Contains(prompt, "看看 [a.ts](./src/a.ts) 这段") {
		t.Fatalf("mention 应替换为 canonical markdown:\n%s", prompt)
	}
	if !strings.Contains(prompt, "# Code comments:") || !strings.Contains(prompt, "Lines: 3-5") {
		t.Fatalf("代码评论尾块缺失:\n%s", prompt)
	}
	if strings.Index(prompt, "看看") > strings.Index(prompt, "# Code comments:") {
		t.Fatal("尾块应在正文之后")
	}
}

func TestReferenceReconcileDetachedAndUndoRestores(t *testing.T) {
	references := []DraftReference{{
		Kind: ReferenceKindFile, Label: "a.ts", Destination: "src/a.ts",
		Token: "@a.ts", Markdown: BuildFileMentionMarkdown("src/a.ts", "a.ts", "file"),
	}}
	attached := NormalizeDraftReferences(references, "see @a.ts")
	if attached[0].Detached || attached[0].TokenStart != 4 {
		t.Fatalf("token 应挂到正文: %+v", attached[0])
	}
	deleted := NormalizeDraftReferences(attached, "see ")
	if !deleted[0].Detached {
		t.Fatalf("删除正文后应标 detached: %+v", deleted[0])
	}
	restored := NormalizeDraftReferences(deleted, "see @a.ts")
	if restored[0].Detached || restored[0].TokenStart != 4 {
		t.Fatalf("撤销恢复正文后应重新挂回: %+v", restored[0])
	}
}

func TestNormalizeDraftReferencesValidatesAndDedupes(t *testing.T) {
	valid := DraftReference{
		Kind: ReferenceKindFile, Label: "a.ts", Destination: "src/a.ts", Token: "@a.ts",
	}
	duplicate := valid
	invalidPlugin := DraftReference{Kind: ReferenceKindPlugin, Label: "x", Destination: "not-a-plugin"}
	invalidMCP := DraftReference{Kind: ReferenceKindMCP, Label: "x", Destination: "bad name"}
	references := NormalizeDraftReferences(
		[]DraftReference{valid, duplicate, invalidPlugin, invalidMCP}, "@a.ts")
	if len(references) != 1 || references[0].Kind != ReferenceKindFile {
		t.Fatalf("只应保留一个合法文件引用: %+v", references)
	}
	if references[0].ID == "" {
		t.Fatal("空 ID 应生成稳定身份")
	}
	if references[0].Markdown != "[a.ts](./src/a.ts)" {
		t.Fatalf("默认 markdown 不正确: %q", references[0].Markdown)
	}
	if got := NormalizeDraftReferences([]DraftReference{{
		Kind: ReferenceKindPlugin, Label: "Demo", Destination: "demo@market",
	}}, ""); len(got) != 1 || got[0].Token != "@Demo" {
		t.Fatalf("plugin 引用身份应保留 stable id: %+v", got)
	}
}

func TestReferenceFromCandidateKeepsIdentity(t *testing.T) {
	file := ReferenceFromCandidate(CandidateFromFile(FileEntry{
		Name: "a.ts", Path: "/tmp/demo/src/a.ts", RelativePath: "src/a.ts", Type: "file",
	}))
	if file.Kind != ReferenceKindFile || file.Destination != "src/a.ts" ||
		file.Token != "@a.ts" || file.Markdown != "[a.ts](./src/a.ts)" {
		t.Fatalf("文件引用映射不一致: %+v", file)
	}
	plugin := ReferenceFromCandidate(MentionCandidate{
		ID: "plugin:p@m", Category: MentionCategoryPlugins, Label: "P",
		Value: "p@m", Markdown: BuildPluginMentionMarkdown("P", "p@m"), PluginID: "p@m",
	})
	if plugin.Kind != ReferenceKindPlugin || plugin.Destination != "p@m" || plugin.Token != "@P" {
		t.Fatalf("plugin 引用映射不一致: %+v", plugin)
	}
	if plugin.Validate() != nil {
		t.Fatalf("plugin 引用应合法: %v", plugin.Validate())
	}
}
