package workbench

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
)

func testLayoutDeps(t *testing.T) Deps {
	t.Helper()
	deps := testDeps()
	if err := deps.Workspaces.AddScope(contracts.WorkspaceScope{
		WorkspacePath:    "/tmp/layout-workspace",
		WorkspacePurpose: contracts.WorkspacePurposeProject,
	}); err != nil {
		t.Fatalf("登记 workspace 失败: %v", err)
	}
	return deps
}

func TestViewSplitsPaneAndFocuses(t *testing.T) {
	deps := testLayoutDeps(t)
	view := New(deps)
	tester := ui.NewTester(view.Content, 1100, 760)
	tester.Frame()
	if _, ok := tester.Find("草稿"); !ok {
		t.Fatal("应显示主面板草稿")
	}
	if err := tester.Click("右拆"); err != nil {
		t.Fatalf("点击右拆失败: %v", err)
	}
	tester.Frame()
	if contracts.CountPanes(deps.Layout.PaneLayout()) != 2 {
		t.Fatalf("应拆出两个 pane: %d", contracts.CountPanes(deps.Layout.PaneLayout()))
	}
	if _, ok := tester.Find("关闭"); !ok {
		t.Fatal("非主面板应显示关闭按钮")
	}
	if err := tester.Click("关闭"); err != nil {
		t.Fatalf("关闭 pane 失败: %v", err)
	}
	tester.Frame()
	if contracts.CountPanes(deps.Layout.PaneLayout()) != 1 {
		t.Fatalf("关闭后应回到单 pane: %d", contracts.CountPanes(deps.Layout.PaneLayout()))
	}
}

func TestViewDragsSplitRatioAndCancelKeepsLayout(t *testing.T) {
	deps := testLayoutDeps(t)
	view := New(deps)
	tester := ui.NewTester(view.Content, 1100, 760)
	tester.Frame()
	if err := tester.Click("右拆"); err != nil {
		t.Fatalf("点击右拆失败: %v", err)
	}
	tester.Frame()
	layout := deps.Layout.PaneLayout()
	splitID := layout.Root.SplitID
	initial := layout.Root.Ratio

	rect, ok := tester.Find("调整分屏比例")
	if !ok {
		t.Fatal("应显示比例拖动条")
	}
	x, y := rect.X+rect.W/2, rect.Y+rect.H/2
	tester.Press(x, y)
	tester.Frame()
	tester.Move(x+120, y)
	tester.Frame()
	tester.Release(x+120, y)
	tester.Frame()
	committed := deps.Layout.PaneLayout().Root.Ratio
	if committed <= initial {
		t.Fatalf("向右拖动应增大 first 占比: %f -> %f", initial, committed)
	}

	tester.Press(x, y)
	tester.Frame()
	tester.Move(x-200, y)
	tester.Frame()
	tester.CancelPress()
	tester.Frame()
	if after := deps.Layout.PaneLayout().Root.Ratio; after != committed {
		t.Fatalf("取消拖动不应改变布局: %f -> %f", committed, after)
	}
	_ = splitID
}

func TestViewSidePaneOpenCloseAndReopen(t *testing.T) {
	deps := testLayoutDeps(t)
	view := New(deps)
	tester := ui.NewTester(view.Content, 1100, 760)
	tester.Frame()
	workspaceKey := deps.Workspaces.Scopes()[0].Key()

	if err := tester.Click("终端"); err != nil {
		t.Fatalf("打开终端标签失败: %v", err)
	}
	tester.Frame()
	state := deps.Layout.SidePane(workspaceKey)
	if state == nil || len(state.Tabs) != 1 || state.Tabs[0].Type != contracts.SidePaneTerminal {
		t.Fatalf("侧栏标签未打开: %+v", state)
	}
	if _, ok := tester.Find("总览"); !ok {
		t.Fatal("应显示标签总览入口")
	}
	if err := tester.Click("总览"); err != nil {
		t.Fatalf("打开总览失败: %v", err)
	}
	tester.Frame()
	if _, ok := tester.Find("右侧面板标签"); !ok {
		t.Fatal("总览对话框应显示标题")
	}
	if err := tester.Click("终端"); err != nil {
		t.Fatalf("总览中选择标签失败: %v", err)
	}
	tester.Frame()

	if err := tester.Click("关闭"); err != nil {
		t.Fatalf("关闭标签失败: %v", err)
	}
	tester.Frame()
	if state := deps.Layout.SidePane(workspaceKey); state != nil {
		t.Fatalf("关闭后应清空标签: %+v", state)
	}
	if _, ok := tester.Find("重开"); !ok {
		t.Fatal("应显示重开入口")
	}
	if err := tester.Click("重开"); err != nil {
		t.Fatalf("重开失败: %v", err)
	}
	tester.Frame()
	if state := deps.Layout.SidePane(workspaceKey); state == nil || state.ActiveTabID == "" {
		t.Fatalf("重开后应激活标签: %+v", state)
	}
}
