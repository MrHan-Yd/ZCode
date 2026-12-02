package contracts

import (
	"strings"
	"testing"
)

func testSelectionScope() ReferenceScope {
	return ReferenceScope{WorkspacePath: "/work", WorkspaceIdentity: "id-1"}
}

func TestSessionSelectionReferenceAndDedupe(t *testing.T) {
	reference := NewSessionSelectionReference(testSelectionScope(), "sess-1", 42,
		SelectionContentAssistant, "选中正文")
	if reference.Kind != ReferenceKindSessionSelection || reference.Context == nil {
		t.Fatalf("引用形状错误: %+v", reference)
	}
	if reference.Context.SourceRowID != 42 || reference.Context.SessionID != "sess-1" ||
		reference.Context.ContentType != string(SelectionContentAssistant) {
		t.Fatalf("选区定位字段错误: %+v", reference.Context)
	}
	result := AppendSessionSelection(nil, reference)
	if result.Reason != SelectionLimitNone || len(result.References) != 1 {
		t.Fatalf("首次追加失败: %+v", result)
	}
	duplicate := AppendSessionSelection(result.References, reference)
	if duplicate.Reason != SelectionLimitNone || !duplicate.Duplicate ||
		len(duplicate.References) != 1 {
		t.Fatalf("重复追加应去重: %+v", duplicate)
	}
}

func TestSessionSelectionLimits(t *testing.T) {
	base := NewSessionSelectionReference(testSelectionScope(), "sess-1", 1,
		SelectionContentAssistant, "ok")
	refs := []DraftReference{base}

	tooLong := NewSessionSelectionReference(testSelectionScope(), "sess-1", 2,
		SelectionContentAssistant, strings.Repeat("字", MaxSessionSelectionText+1))
	if result := AppendSessionSelection(refs, tooLong); result.Reason != SelectionLimitSingle {
		t.Fatalf("超长选区应拒绝: %+v", result)
	}

	eight := make([]DraftReference, 0, MaxSessionSelectionCount)
	for index := 0; index < MaxSessionSelectionCount; index++ {
		reference := NewSessionSelectionReference(testSelectionScope(), "sess-1",
			int64(index+1), SelectionContentAssistant, "t"+strings.Repeat("x", index))
		eight = append(eight, reference)
	}
	ninth := NewSessionSelectionReference(testSelectionScope(), "sess-1", 99,
		SelectionContentAssistant, "ninth")
	if result := AppendSessionSelection(eight, ninth); result.Reason != SelectionLimitCount {
		t.Fatalf("第 9 条应拒绝: %+v", result)
	}

	total := []DraftReference{
		NewSessionSelectionReference(testSelectionScope(), "sess-1", 1,
			SelectionContentAssistant, strings.Repeat("a", MaxSessionSelectionText)),
		NewSessionSelectionReference(testSelectionScope(), "sess-1", 2,
			SelectionContentAssistant, strings.Repeat("b", MaxSessionSelectionTotal-MaxSessionSelectionText-1)),
	}
	overflow := NewSessionSelectionReference(testSelectionScope(), "sess-1", 3,
		SelectionContentAssistant, "xy")
	if result := AppendSessionSelection(total, overflow); result.Reason != SelectionLimitTotal {
		t.Fatalf("合计超限应拒绝: %+v", result)
	}
}

func TestSessionSelectionBuildsPromptBlock(t *testing.T) {
	reference := NewSessionSelectionReference(testSelectionScope(), "sess-1", 7,
		SelectionContentUser, "被选中的问题")
	prompt := BuildPromptWithContextReferences("继续", []DraftReference{reference})
	if !strings.Contains(prompt, "# userselect:") || !strings.Contains(prompt, "被选中的问题") {
		t.Fatalf("发送尾块缺少选区: %q", prompt)
	}
	if reference.Validate() != nil {
		t.Fatalf("选区引用应合法: %v", reference.Validate())
	}
}
