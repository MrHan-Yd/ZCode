package workbench

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
)

// ND31 正式 headless 场景：只切换可见页面，不移除 workspace/layout owner。
func TestSettingsHeadlessNavigationAndReturn(t *testing.T) {
	deps := testDeps()
	scope := contracts.WorkspaceScope{WorkspacePath: "/tmp/nd31-workspace", WorkspacePurpose: contracts.WorkspacePurposeProject}
	if err := deps.Workspaces.AddScope(scope); err != nil {
		t.Fatal(err)
	}
	view := New(deps)
	tester := ui.NewTester(view.Content, 1200, 900)
	tester.Frame()
	if err := tester.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	for _, name := range []string{"返回工作台", "基础设置", "Agent 能力", "数据与统计", "常规", "外观", "快捷键", "浏览器"} {
		if _, ok := tester.Find(name); !ok {
			t.Fatalf("设置缺少 %q", name)
		}
	}
	if err := tester.Click("外观"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if view.state.settings.section != "appearance" {
		t.Fatal("外观导航未生效")
	}
	if _, ok := tester.Find("界面字号"); !ok {
		t.Fatal("没有独立界面字号控件")
	}
	if err := tester.Click("模型供应商"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if _, ok := tester.Find("模型供应商服务不可用。"); !ok {
		t.Fatal("未接线时模型供应商分区应明确提示不可用")
	}
	if err := tester.Click("返回工作台"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if view.state.settings.open {
		t.Fatal("返回没有关闭设置页面")
	}
	if active, ok := deps.Workspaces.ActiveScope(); !ok || active.Key() != scope.Key() {
		t.Fatal("返回不应停止/替换 workspace owner")
	}
}

func TestSettingsControlsMatchND31Ledger(t *testing.T) {
	if got := len(generalSettingsFields); got != 27 {
		t.Fatalf("常规控件=%d，期望27", got)
	}
	if got := len(appearanceSettingsFields); got != 7 {
		t.Fatalf("外观字段=%d，期望7", got)
	}
	if got := len(visibleSettingsShortcutCommands()); got != 22 {
		t.Fatalf("快捷键可见行=%d，期望22", got)
	}
	if len(contracts.ShortcutCommands) != 24 {
		t.Fatal("隐藏的两条必须保留注册")
	}
}

func TestSettingsShortcutExclusiveNoiseAndRelease(t *testing.T) {
	view := New(testDeps())
	view.openSettings("shortcuts")
	view.startSettingsRecording(contracts.ShortcutCommandOpenSettings, 0)
	for _, event := range []ui.InputEvent{
		{Kind: ui.InputKeyDown, Key: ui.KeyK, Mods: ui.Ctrl, Repeat: true},
		{Kind: ui.InputKeyDown, Key: ui.KeyUnknown},
	} {
		if !view.handleSettingsShortcutInput(event) {
			t.Fatal("独占录制应吞掉噪声")
		}
		if !view.settingsKeyboardExclusive() {
			t.Fatal("噪声不能结束录制")
		}
	}
	if !view.handleSettingsShortcutInput(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyEscape}) {
		t.Fatal("Escape应被独占")
	}
	if view.settingsKeyboardExclusive() {
		t.Fatal("Escape未释放录制")
	}
	view.startSettingsRecording(contracts.ShortcutCommandOpenSettings, 0)
	view.armSettingsKeySearch()
	if view.state.settings.recording != nil || !view.state.settings.keySearch {
		t.Fatal("录制和组合键搜索必须互斥")
	}
	view.handleSettingsShortcutInput(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyJ, Mods: ui.Ctrl})
	if view.settingsKeyboardExclusive() || view.state.settings.keyFilter != "CmdOrCtrl+j" {
		t.Fatal("捕获搜索键后应释放独占并保留过滤")
	}
	view.startSettingsRecording(contracts.ShortcutCommandOpenSettings, 0)
	view.selectSettingsSection("general")
	if view.settingsKeyboardExclusive() {
		t.Fatal("切换分区未释放独占")
	}
	view.armSettingsKeySearch()
	view.closeSettings()
	if view.settingsKeyboardExclusive() {
		t.Fatal("关闭页面未释放独占")
	}
}

func TestSettingsHeadlessKeyboardSearchDoesNotExecuteGlobalCommands(t *testing.T) {
	view := New(testDeps())
	view.openSettings("shortcuts")
	tester := ui.NewTester(view.Content, 1200, 900)
	tester.Frame()
	if err := tester.Click("按组合键搜索"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	tester.Key(ui.Ctrl, ui.KeyK)
	tester.Frame()
	if view.state.centerOpen {
		t.Fatal("组合键搜索期间不得执行命令中心快捷键")
	}
	if view.state.settings.keyFilter != "CmdOrCtrl+k" {
		t.Fatalf("搜索捕获失败: %q", view.state.settings.keyFilter)
	}
}

func TestSettingsOfficeHeaderDoesNotStopExistingWorkspace(t *testing.T) {
	service := newSettingsUIService()
	service.preferences.InterfaceMode = contracts.InterfaceModeOffice
	controller := settingsUITestController(t, service)
	deps := testDeps()
	deps.Settings = controller
	scope := contracts.WorkspaceScope{WorkspacePath: "/tmp/office", WorkspacePurpose: contracts.WorkspacePurposeProject}
	deps.Workspaces.AddScope(scope)
	view := New(deps)
	tester := ui.NewTester(view.Content, 1200, 900)
	tester.Frame()
	if _, ok := tester.Find("打开开发者工具"); ok {
		t.Fatal("Office不应显示创建开发入口")
	}
	if _, ok := tester.Find("打开设置页"); !ok {
		t.Fatal("Office仍需设置入口")
	}
	preferences := controller.Snapshot().Preferences
	preferences.InterfaceMode = contracts.InterfaceModeCoding
	controller.UpdatePreferences(preferences)
	settingsUIWaitSave(t, controller)
	tester.Frame()
	if _, ok := tester.Find("打开开发者工具"); !ok {
		t.Fatal("Coding未恢复开发入口")
	}
	if active, ok := deps.Workspaces.ActiveScope(); !ok || active.Key() != scope.Key() {
		t.Fatal("界面模式改变运行owner")
	}
}
