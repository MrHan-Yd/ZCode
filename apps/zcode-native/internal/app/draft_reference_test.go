package app

import (
	"strings"
	"testing"

	"zcode-native/internal/contracts"
)

func TestDraftControllerAllowsDuplicateMentions(t *testing.T) {
	scope := testDraftScopes("/tmp/demo", "")
	controller := NewDraftController(nil, nil)
	defer controller.Close()
	file := contracts.DraftReference{
		Kind: contracts.ReferenceKindFile, Label: "a.ts", Destination: "src/a.ts",
		Token: "@a.ts", Markdown: contracts.BuildFileMentionMarkdown("src/a.ts", "a.ts", "file"),
	}
	controller.Update(scope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		draft.Text = "@a.ts @a.ts"
		return draft
	})
	if !controller.AddReference(scope, file) || !controller.AddReference(scope, file) {
		t.Fatal("两次添加同一引用应成功")
	}
	references := controller.Snapshot(scope).References
	if len(references) != 2 || references[0].ID == references[1].ID {
		t.Fatalf("重复引用应保留两条且 ID 唯一: %+v", references)
	}
	if references[0].TokenStart != 0 || references[1].TokenStart != len("@a.ts ") {
		t.Fatalf("两条引用应对应两个 token: %+v", references)
	}
	sent := controller.SendableDraft(scope, "@a.ts @a.ts")
	if strings.Count(sent.Text, "[a.ts](./src/a.ts)") != 2 {
		t.Fatalf("发送时应替换两个 token: %q", sent.Text)
	}
}

func TestDraftControllerReferenceAddRemoveAndSend(t *testing.T) {
	scope := testDraftScopes("/tmp/demo", "")
	controller := NewDraftController(nil, nil)
	defer controller.Close()
	if !controller.Update(scope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		draft.Text = "看 @a.ts"
		return draft
	}) {
		t.Fatal("写入正文失败")
	}
	file := contracts.DraftReference{
		Kind: contracts.ReferenceKindFile, Label: "a.ts", Destination: "src/a.ts",
		Token: "@a.ts", Markdown: contracts.BuildFileMentionMarkdown("src/a.ts", "a.ts", "file"),
	}
	if !controller.AddReference(scope, file) {
		t.Fatal("添加引用失败")
	}
	snapshot := controller.Snapshot(scope)
	if len(snapshot.References) != 1 {
		t.Fatalf("引用未写入: %+v", snapshot.References)
	}
	if snapshot.References[0].Metadata.WorkspacePath != "/tmp/demo" {
		t.Fatalf("引用应补齐 scope 元数据: %+v", snapshot.References[0])
	}
	if snapshot.References[0].Detached || snapshot.References[0].TokenStart != len("看 ") {
		t.Fatalf("引用应按正文定位: %+v", snapshot.References[0])
	}
	sent := controller.SendableDraft(scope, "看 @a.ts")
	if !strings.Contains(sent.Text, "[a.ts](./src/a.ts)") {
		t.Fatalf("发送草稿应替换 canonical markdown: %q", sent.Text)
	}

	if !controller.RemoveReference(scope, snapshot.References[0].ID) {
		t.Fatal("按 id 移除引用失败")
	}
	if len(controller.Snapshot(scope).References) != 0 {
		t.Fatal("引用应被移除")
	}
	if controller.RemoveReference(scope, "missing") {
		t.Fatal("不存在的引用不应报告删除")
	}
}

func TestDraftControllerClearReferencesByKind(t *testing.T) {
	scope := testDraftScopes("/tmp/demo", "")
	controller := NewDraftController(nil, nil)
	defer controller.Close()
	file := contracts.DraftReference{
		Kind: contracts.ReferenceKindFile, Label: "a.ts", Destination: "a.ts", Token: "@a.ts",
	}
	comment := contracts.DraftReference{
		Kind: contracts.ReferenceKindCodeComment, Label: "a.ts:1", Destination: "a.ts",
		Context: &contracts.ReferenceContext{SourcePath: "a.ts", StartLine: 1, EndLine: 1,
			SelectedText: "x", Comment: "c"},
	}
	controller.AddReference(scope, file)
	controller.AddReference(scope, comment)
	kind := contracts.ReferenceKindFile
	if !controller.ClearReferences(scope, &kind) {
		t.Fatal("按类型清空失败")
	}
	references := controller.Snapshot(scope).References
	if len(references) != 1 || references[0].Kind != contracts.ReferenceKindCodeComment {
		t.Fatalf("应只保留上下文引用: %+v", references)
	}
	if !controller.ClearReferences(scope, nil) {
		t.Fatal("全部清空失败")
	}
	if len(controller.Snapshot(scope).References) != 0 {
		t.Fatal("全部引用应被清空")
	}
}

func TestDraftControllerMarksReferenceStale(t *testing.T) {
	scope := testDraftScopes("/tmp/demo", "")
	controller := NewDraftController(nil, nil)
	defer controller.Close()
	controller.AddReference(scope, contracts.DraftReference{
		Kind: contracts.ReferenceKindFile, Label: "a.ts", Destination: "a.ts", Token: "@a.ts",
	})
	id := controller.Snapshot(scope).References[0].ID
	if !controller.SetReferenceStale(scope, id, true) {
		t.Fatal("应能标记引用 stale")
	}
	if !controller.Snapshot(scope).References[0].Stale {
		t.Fatal("引用应标记 stale")
	}
	if controller.SetReferenceStale(scope, "missing", true) {
		t.Fatal("不存在的引用不应报告变更")
	}
	if !controller.SetReferenceStale(scope, id, false) {
		t.Fatal("应能清除 stale")
	}
}

func TestDraftControllerSendableDraftAppendsContextAndKeepsIdentity(t *testing.T) {
	scope := testDraftScopes("/tmp/demo", "")
	controller := NewDraftController(nil, nil)
	defer controller.Close()
	controller.AddReference(scope, contracts.DraftReference{
		Kind: contracts.ReferenceKindFile, Label: "a.ts", Destination: "src/a.ts",
		Token: "@a.ts", Markdown: contracts.BuildFileMentionMarkdown("src/a.ts", "a.ts", "file"),
	})
	controller.AddReference(scope, contracts.DraftReference{
		Kind: contracts.ReferenceKindCodeComment, Label: "a.ts:2", Destination: "src/a.ts",
		Context: &contracts.ReferenceContext{SourcePath: "src/a.ts", StartLine: 2, EndLine: 2,
			SelectedText: "x := 1", Comment: "改成常量"},
	})
	sent := controller.SendableDraft(scope, "解释 @a.ts")
	if !strings.Contains(sent.Text, "解释 [a.ts](./src/a.ts)") {
		t.Fatalf("mention token 应替换为 markdown: %q", sent.Text)
	}
	if !strings.Contains(sent.Text, "# Code comments:") {
		t.Fatalf("上下文尾块缺失: %q", sent.Text)
	}
	if !strings.Contains(sent.Text, "Comment:\n改成常量") {
		t.Fatalf("评论正文缺失: %q", sent.Text)
	}
}
