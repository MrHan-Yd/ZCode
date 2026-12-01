package contracts

import "testing"

func TestPromoteScopeRequiresSameWorkspaceRoot(t *testing.T) {
	root := draftScope("/tmp/demo", "", "")
	document, ok := EmptyDraftDocument().WithDraft(root, ComposerDraft{Text: "draft", Mode: ComposerModeBuild})
	if !ok {
		t.Fatal("写入 Root 草稿失败")
	}
	target := draftScope("/tmp/demo", "", "s1")
	next, ok := document.PromoteScope(root, target)
	if !ok {
		t.Fatal("Root 提升到 session 应成功")
	}
	if _, exists := next.Draft(root); exists {
		t.Fatal("提升后 Root 草稿应删除")
	}
	promoted, exists := next.Draft(target)
	if !exists || promoted.Text != "draft" || promoted.Mode != ComposerModeBuild {
		t.Fatalf("目标草稿不完整: %+v", promoted)
	}
	for name, pair := range map[string][2]DraftScope{
		"非 Root 来源":   {target, draftScope("/tmp/demo", "", "s2")},
		"目标 Root":     {root, root},
		"跨 workspace": {root, draftScope("/tmp/other", "", "s1")},
	} {
		if _, ok := document.PromoteScope(pair[0], pair[1]); ok {
			t.Fatalf("%s 不应提升", name)
		}
	}
	if _, ok := EmptyDraftDocument().PromoteScope(root, target); ok {
		t.Fatal("缺少来源草稿不应提升")
	}
}

func TestSeedImportedScope(t *testing.T) {
	root := draftScope("/tmp/demo", "", "")
	session := draftScope("/tmp/demo", "", "s1")
	document, _ := EmptyDraftDocument().WithDraft(root, ComposerDraft{
		Text:           "正文不进入分享",
		Mode:           ComposerModeBuild,
		PlanEnabled:    true,
		ModelSelection: &DraftModelSelection{ProviderID: "p", ModelID: "m"},
	})
	next, ok := document.SeedImportedScope(root, session, false)
	if !ok {
		t.Fatal("分享导入应准备目标草稿")
	}
	seeded, _ := next.Draft(session)
	if seeded.Text != "" || seeded.Mode != ComposerModeBuild || !seeded.PlanEnabled ||
		seeded.ModelSelection == nil || seeded.InitializeFromNewTask {
		t.Fatalf("目标草稿应只继承配置: %+v", seeded)
	}
	if _, ok := next.SeedImportedScope(root, session, false); ok {
		t.Fatal("已有目标草稿不应覆盖")
	}
	if _, ok := document.SeedImportedScope(root, session, true); ok {
		t.Fatal("复用会话不应写入")
	}

	emptyRoot := draftScope("/tmp/plain", "", "")
	plainSession := draftScope("/tmp/plain", "", "s2")
	plain, ok := EmptyDraftDocument().SeedImportedScope(emptyRoot, plainSession, false)
	if !ok {
		t.Fatal("Root 没有配置时也应准备初始化标记")
	}
	marker, _ := plain.Draft(plainSession)
	if !marker.InitializeFromNewTask || marker.Mode != "" || marker.Text != "" {
		t.Fatalf("应只标记首次导入初始化: %+v", marker)
	}
}

func TestTransferRootScope(t *testing.T) {
	source := PaneWorkspaceScope{WorkspacePath: "/tmp/project"}
	target := PaneWorkspaceScope{WorkspacePath: "/tmp/conversation"}
	from := NewDraftScope(source, "")
	to := NewDraftScope(target, "")
	document, _ := EmptyDraftDocument().WithDraft(from, ComposerDraft{
		Text:            "切换后保留",
		EditorStateJSON: `{"blocks":2}`,
		Mention:         &ComposerMention{ID: "m1", Category: "files", Markdown: "@a"},
	})
	next, ok := document.TransferRootScope(source, target)
	if !ok {
		t.Fatal("Root 转移应成功")
	}
	if _, exists := next.Draft(from); exists {
		t.Fatal("来源 Root 应删除")
	}
	moved, exists := next.Draft(to)
	if !exists || moved.Text != "切换后保留" || moved.EditorStateJSON != `{"blocks":2}` || moved.Mention == nil {
		t.Fatalf("目标草稿不完整: %+v", moved)
	}
	if _, ok := document.TransferRootScope(source, source); ok {
		t.Fatal("同 workspace 不应转移")
	}
	if _, ok := EmptyDraftDocument().TransferRootScope(source, target); ok {
		t.Fatal("缺少来源草稿不应转移")
	}
}

func TestDraftWorkspaceTransferMatchesIdentityKeys(t *testing.T) {
	request := DraftWorkspaceTransfer{
		Source: PaneWorkspaceScope{WorkspacePath: "/tmp/project", WorkspaceIdentity: "remote-a"},
		Target: PaneWorkspaceScope{WorkspacePath: "/tmp/conversation"},
	}
	same := DraftWorkspaceTransfer{
		Source: PaneWorkspaceScope{WorkspacePath: "/ignored", WorkspaceIdentity: "remote-a"},
		Target: PaneWorkspaceScope{WorkspacePath: "/tmp/conversation", WorkspaceIdentity: ""},
	}
	if !request.Matches(same) {
		t.Fatal("identity key 相同应匹配")
	}
	if request.Matches(DraftWorkspaceTransfer{
		Source: PaneWorkspaceScope{WorkspacePath: "/tmp/project"},
		Target: PaneWorkspaceScope{WorkspacePath: "/tmp/conversation"},
	}) {
		t.Fatal("同路径不同 identity 不应匹配")
	}
	if err := (DraftWorkspaceTransfer{
		Source: PaneWorkspaceScope{WorkspacePath: "/tmp/a"},
		Target: PaneWorkspaceScope{WorkspacePath: "/tmp/a"},
	}).Validate(); err == nil {
		t.Fatal("两端相同应失败")
	}
}
