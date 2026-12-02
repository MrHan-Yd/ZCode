package workbench

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
)

func testDeps() Deps {
	workspaces := app.NewWorkspaceController(nil, nil, nil)
	tasks := app.NewTaskListController(nil, nil)
	return Deps{
		Workspaces: workspaces,
		Tasks:      tasks,
		Navigation: app.NewNavigationController(workspaces, tasks, nil),
		Center:     app.NewCommandCenterController(nil, tasks, workspaces, nil, app.DefaultCommands(), nil),
		Layout:     app.NewLayoutController(nil, nil),
		Drafts:     app.NewDraftController(nil, nil),
		Palette:    func() theme.Palette { return theme.ZaiLight() },
		Redraw:     func() {},
	}
}

func TestViewShowsEmptyWorkbench(t *testing.T) {
	view := New(testDeps())
	tester := ui.NewTester(view.Content, 1000, 700)
	tester.Frame()
	for _, label := range []string{"命令中心", "打开一个工作区开始", "打开文件夹"} {
		if _, ok := tester.Find(label); !ok {
			t.Fatalf("缺少标签 %q", label)
		}
	}
}

func TestViewShowsWorkspaceAndCommandCenter(t *testing.T) {
	deps := testDeps()
	if err := deps.Workspaces.AddScope(contracts.WorkspaceScope{
		WorkspacePath:    "/tmp/demo-workspace",
		WorkspacePurpose: contracts.WorkspacePurposeProject,
	}); err != nil {
		t.Fatalf("登记 workspace 失败: %v", err)
	}
	view := New(deps)
	tester := ui.NewTester(view.Content, 1000, 700)
	tester.Frame()
	if _, ok := tester.Find("demo-workspace"); !ok {
		t.Fatal("侧栏应显示 workspace")
	}
	if _, ok := tester.Find("从左侧选择一个任务。"); !ok {
		t.Fatal("主区应提示选择任务")
	}

	if err := tester.Click("命令中心"); err != nil {
		t.Fatalf("点击命令中心失败: %v", err)
	}
	tester.Frame()
	if _, ok := tester.Find("新建任务"); !ok {
		t.Fatal("命令中心应打开并列出命令")
	}
	if _, ok := tester.Find("命令"); !ok {
		t.Fatal("命令中心应显示分区标题")
	}
}
