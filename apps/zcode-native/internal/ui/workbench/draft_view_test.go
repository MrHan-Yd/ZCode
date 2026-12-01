package workbench

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
)

func clickDraftInput(t *testing.T, tester *ui.Tester) {
	t.Helper()
	info, ok := tester.Access("新任务草稿")
	if !ok {
		t.Fatal("找不到新任务草稿输入")
	}
	tester.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tester.Frame()
}

func draftInputValue(t *testing.T, tester *ui.Tester) string {
	t.Helper()
	info, ok := tester.Access("新任务草稿")
	if !ok {
		t.Fatal("找不到新任务草稿输入")
	}
	return info.Value
}

func TestViewDraftInputRestoresPerWorkspace(t *testing.T) {
	deps := testDeps()
	first := contracts.WorkspaceScope{WorkspacePath: "/tmp/draft-a", WorkspacePurpose: contracts.WorkspacePurposeProject}
	second := contracts.WorkspaceScope{WorkspacePath: "/tmp/draft-b", WorkspacePurpose: contracts.WorkspacePurposeProject}
	for _, scope := range []contracts.WorkspaceScope{first, second} {
		if err := deps.Workspaces.AddScope(scope); err != nil {
			t.Fatalf("登记 workspace 失败: %v", err)
		}
	}
	view := New(deps)
	tester := ui.NewTester(view.Content, 1000, 700)
	tester.Frame()

	clickDraftInput(t, tester)
	tester.Type("第一个工作区草稿")
	tester.Frame()
	firstDraft := deps.Drafts.Snapshot(contracts.NewDraftScope(contracts.PaneWorkspaceScope{WorkspacePath: first.WorkspacePath}, ""))
	if firstDraft.Text != "第一个工作区草稿" {
		t.Fatalf("输入应写入当前 workspace 草稿: %+v", firstDraft)
	}

	if !deps.Workspaces.SetActive(second.Key()) {
		t.Fatal("切换 workspace 失败")
	}
	tester.Frame()
	if value := draftInputValue(t, tester); value != "" {
		t.Fatalf("新 workspace 应显示空草稿: %q", value)
	}
	clickDraftInput(t, tester)
	tester.Type("第二个工作区草稿")
	tester.Frame()

	if !deps.Workspaces.SetActive(first.Key()) {
		t.Fatal("切回 workspace 失败")
	}
	tester.Frame()
	if value := draftInputValue(t, tester); value != "第一个工作区草稿" {
		t.Fatalf("切回后应恢复原草稿: %q", value)
	}
}
