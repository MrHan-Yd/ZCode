package contracts

import (
	"strings"
	"testing"
)

func draftScope(path, identity, session string) DraftScope {
	return NewDraftScope(PaneWorkspaceScope{WorkspacePath: path, WorkspaceIdentity: identity}, session)
}

func TestDraftScopeKeyIsolatesIdentityAndSession(t *testing.T) {
	root := draftScope("/tmp/demo", "", "")
	if root.ScopeID() != DraftScopeRoot || !root.IsRoot() {
		t.Fatalf("空 session 应归一为 Root: %q", root.ScopeID())
	}
	if got := draftScope("/tmp/demo", "remote-1", "").Key(); got != "remote-1::"+DraftScopeRoot {
		t.Fatalf("identity 应优先于路径: %q", got)
	}
	// 同路径不同 identity 必须分开。
	if draftScope("/tmp/demo", "", "s1").Key() == draftScope("/tmp/demo", "remote-1", "s1").Key() {
		t.Fatal("同路径不同 identity 的草稿 key 不应相同")
	}
	if draftScope("/tmp/demo", "", "s1").Key() == draftScope("/tmp/demo", "", "s2").Key() {
		t.Fatal("不同 session 的草稿 key 不应相同")
	}
	if err := (DraftScope{WorkspaceIdentity: "remote-1", RemoteSessionID: "r1"}).Validate(); err == nil {
		t.Fatal("远程草稿缺少路径应失败")
	}
	if err := (DraftScope{WorkspacePath: "/tmp/demo", RemoteSessionID: "r1"}).Validate(); err == nil {
		t.Fatal("远程草稿缺少 identity 应失败")
	}
}

func TestNormalizeComposerDraftSalvagesFields(t *testing.T) {
	draft := ComposerDraft{
		Text:                  "hello",
		Mode:                  "invalid-mode",
		InitializeFromNewTask: true,
		Mention:               &ComposerMention{Category: "unknown", ID: "m1"},
		ModelSelection:        &DraftModelSelection{ProviderID: " p ", ModelID: " m "},
		SubagentPool:          []string{" general-purpose ", "", "general-purpose", "planner"},
		UpdatedAt:             -5,
	}
	normalized, ok := NormalizeComposerDraft(draft)
	if !ok {
		t.Fatal("普通草稿不应被拒绝")
	}
	if normalized.Mode != "" {
		t.Fatalf("非法模式应清空: %+v", normalized)
	}
	if !normalized.InitializeFromNewTask {
		t.Fatal("没有合法模式时首次导入标记应保留")
	}
	if normalized.Mention != nil {
		t.Fatal("非法 mention 应丢弃")
	}
	if normalized.ModelSelection == nil || normalized.ModelSelection.ProviderID != "p" ||
		normalized.ModelSelection.ModelID != "m" || normalized.ModelSelection.ReasoningLevel != "" {
		t.Fatalf("模型身份应保留并归一: %+v", normalized.ModelSelection)
	}
	if len(normalized.SubagentPool) != 2 || normalized.SubagentPool[0] != "general-purpose" ||
		normalized.SubagentPool[1] != "planner" {
		t.Fatalf("团队应去空去重: %v", normalized.SubagentPool)
	}
	if normalized.UpdatedAt != 0 {
		t.Fatalf("负数时间应归零: %d", normalized.UpdatedAt)
	}
	withMode, _ := NormalizeComposerDraft(ComposerDraft{
		Text: "x", Mode: ComposerModeBuild, InitializeFromNewTask: true,
	})
	if withMode.InitializeFromNewTask {
		t.Fatal("已有合法模式时不能保留首次导入标记")
	}
}

func TestNormalizeComposerDraftLimits(t *testing.T) {
	oversized := ComposerDraft{Text: strings.Repeat("x", MaxDraftTextBytes+1)}
	if _, ok := NormalizeComposerDraft(oversized); ok {
		t.Fatal("超长正文更新应被拒绝")
	}
	pool := make([]string, 0, MaxDraftSubagentRoles+4)
	for index := 0; index < MaxDraftSubagentRoles+4; index++ {
		pool = append(pool, string(rune('a'+index)))
	}
	normalized, ok := NormalizeComposerDraft(ComposerDraft{SubagentPool: pool})
	if !ok || len(normalized.SubagentPool) != MaxDraftSubagentRoles {
		t.Fatalf("团队应按上限截断: %v", normalized.SubagentPool)
	}
}

func TestComposerDraftEmptyAndEqual(t *testing.T) {
	if !(ComposerDraft{PlanEnabled: true}).IsEmpty() {
		t.Fatal("仅 planEnabled 不构成草稿")
	}
	if !(ComposerDraft{Text: "   "}).IsEmpty() {
		t.Fatal("空白正文应视为空草稿")
	}
	if (ComposerDraft{Mode: ComposerModeBuild}).IsEmpty() {
		t.Fatal("有模式即已初始化，不是空草稿")
	}
	base := ComposerDraft{
		Text:           "hi",
		Mention:        &ComposerMention{ID: "m1", Category: "files"},
		ModelSelection: &DraftModelSelection{ProviderID: "p", ModelID: "m"},
		SubagentPool:   []string{"general-purpose"},
		UpdatedAt:      7,
	}
	clone := base.Clone()
	if !base.Equal(clone) {
		t.Fatal("克隆应相等")
	}
	clone.SubagentPool[0] = "planner"
	if base.Equal(clone) {
		t.Fatal("团队切片必须是深拷贝")
	}
	if (ComposerDraft{Text: "hi"}).Equal(ComposerDraft{Text: "hi", Mode: ComposerModeBuild}) {
		t.Fatal("字段不同不应相等")
	}
}
