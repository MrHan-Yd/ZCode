package workbench

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

const draftTestWorkspace = "/tmp/nd12-composer"

func setupDraftView(t *testing.T, configure func(*Deps)) (*View, *ui.Tester, contracts.WorkspaceScope) {
	t.Helper()
	deps := testDeps()
	scope := contracts.WorkspaceScope{
		WorkspacePath:    draftTestWorkspace,
		WorkspacePurpose: contracts.WorkspacePurposeProject,
	}
	if err := deps.Workspaces.AddScope(scope); err != nil {
		t.Fatalf("登记 workspace 失败: %v", err)
	}
	deps.Shortcuts = app.NewShortcutControllerForPlatform(nil, false)
	if configure != nil {
		configure(&deps)
	}
	view := New(deps)
	tester := ui.NewTester(view.Content, 1100, 900)
	tester.Frame()
	clickDraftInput(t, tester)
	return view, tester, scope
}

func draftSnapshot(deps Deps, scope contracts.WorkspaceScope) contracts.ComposerDraft {
	return deps.Drafts.Snapshot(contracts.NewDraftScope(
		contracts.PaneWorkspaceScope{WorkspacePath: scope.WorkspacePath}, ""))
}

func TestDraftEnterSendsOnceAndClears(t *testing.T) {
	var submitted []string
	view, tester, scope := setupDraftView(t, func(deps *Deps) {
		deps.SubmitDraft = func(draft contracts.ComposerDraft) error {
			submitted = append(submitted, draft.Text)
			return nil
		}
	})
	tester.Type("中文😀 mixed")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if len(submitted) != 1 || submitted[0] != "中文😀 mixed" {
		t.Fatalf("Enter 应发送一次完整正文: %v", submitted)
	}
	if got := draftSnapshot(view.deps, scope); got.Text != "" {
		t.Fatalf("发送成功后草稿应清空: %+v", got)
	}
}

func TestDraftShiftEnterBreaksLineWithoutSending(t *testing.T) {
	submits := 0
	view, tester, scope := setupDraftView(t, func(deps *Deps) {
		deps.SubmitDraft = func(contracts.ComposerDraft) error {
			submits++
			return nil
		}
	})
	tester.Type("第一行")
	tester.Frame()
	tester.Key(ui.Shift, ui.KeyEnter)
	tester.Frame()
	tester.Type("第二行")
	tester.Frame()
	if submits != 0 {
		t.Fatalf("Shift+Enter 不应发送，实际 %d", submits)
	}
	if got := draftSnapshot(view.deps, scope).Text; got != "第一行\n第二行" {
		t.Fatalf("Shift+Enter 应换行: %q", got)
	}
}

func TestDraftWhitespaceDoesNotSendOrBreakLine(t *testing.T) {
	submits := 0
	_, tester, _ := setupDraftView(t, func(deps *Deps) {
		deps.SubmitDraft = func(contracts.ComposerDraft) error {
			submits++
			return nil
		}
	})
	tester.Type("   ")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if submits != 0 {
		t.Fatalf("纯空白不应发送，实际 %d", submits)
	}
	if got := draftInputValue(t, tester); got != "   " {
		t.Fatalf("纯空白 Enter 不应换行也不应清空: %q", got)
	}
}

func TestDraftRejectsSendAndKeepsDraft(t *testing.T) {
	attempts := 0
	view, tester, scope := setupDraftView(t, func(deps *Deps) {
		deps.SubmitDraft = func(contracts.ComposerDraft) error {
			attempts++
			return errors.New("offline")
		}
	})
	tester.Type("保留我")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if attempts != 1 {
		t.Fatalf("应尝试发送一次，实际 %d", attempts)
	}
	if got := draftSnapshot(view.deps, scope).Text; got != "保留我" {
		t.Fatalf("发送失败应保留草稿: %q", got)
	}
}

func TestDraftWithoutSubmitFallsBackToNewline(t *testing.T) {
	view, tester, scope := setupDraftView(t, nil)
	tester.Type("a")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if got := draftSnapshot(view.deps, scope).Text; got != "a\n" {
		t.Fatalf("未接线发送时 Enter 应换行: %q", got)
	}
}

func TestDraftReboundF9SendsAndBareEnterFallsBack(t *testing.T) {
	submits := 0
	view, tester, scope := setupDraftView(t, func(deps *Deps) {
		deps.Shortcuts = app.NewShortcutControllerForPlatform(map[string][]string{
			string(contracts.ShortcutCommandComposerSend): {"F9"},
		}, false)
		deps.SubmitDraft = func(contracts.ComposerDraft) error {
			submits++
			return nil
		}
	})
	tester.Type("F9 发送")
	tester.Frame()
	tester.Key(0, ui.KeyF9)
	tester.Frame()
	if submits != 1 {
		t.Fatalf("F9 应发送，实际 %d", submits)
	}
	tester.Type("接着写")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if submits != 1 {
		t.Fatalf("改绑后裸 Enter 不应发送，实际 %d", submits)
	}
	if got := draftSnapshot(view.deps, scope).Text; got != "接着写\n" {
		t.Fatalf("改绑后裸 Enter 应换行: %q", got)
	}
}

func TestDraftComposingEnterDoesNotSend(t *testing.T) {
	var submitted []string
	view, tester, scope := setupDraftView(t, func(deps *Deps) {
		deps.SubmitDraft = func(draft contracts.ComposerDraft) error {
			submitted = append(submitted, draft.Text)
			return nil
		}
	})
	tester.Compose("中", 1)
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if len(submitted) != 0 {
		t.Fatalf("组合中 Enter 不应发送: %v", submitted)
	}
	tester.Type("中")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if len(submitted) != 1 || submitted[0] != "中" {
		t.Fatalf("提交后 Enter 应发送一次: %v", submitted)
	}
	if got := draftSnapshot(view.deps, scope).Text; got != "" {
		t.Fatalf("发送后草稿应清空: %q", got)
	}
}

func TestDraftComposingCtrlEnterDoesNotSend(t *testing.T) {
	submits := 0
	_, tester, _ := setupDraftView(t, func(deps *Deps) {
		deps.SubmitDraft = func(contracts.ComposerDraft) error {
			submits++
			return nil
		}
	})
	tester.Compose("に", 1)
	tester.Frame()
	tester.Key(ui.Ctrl, ui.KeyEnter)
	tester.Frame()
	if submits != 0 {
		t.Fatalf("组合中 Ctrl+Enter 不应发送，实际 %d", submits)
	}
	tester.Compose("", 0)
	tester.Frame()
}

func TestDraftHeldSendKeyDoesNotRepeat(t *testing.T) {
	attempts := 0
	_, tester, _ := setupDraftView(t, func(deps *Deps) {
		deps.SubmitDraft = func(contracts.ComposerDraft) error {
			attempts++
			return errors.New("busy")
		}
	})
	tester.Type("x")
	tester.Frame()
	tester.KeyRepeat(0, ui.KeyEnter)
	tester.Frame()
	if attempts != 0 {
		t.Fatalf("发送键 auto-repeat 不应提交，实际 %d", attempts)
	}
	tester.KeyDown(ui.KeyEnter)
	tester.KeyUp(ui.KeyEnter)
	tester.Frame()
	if attempts != 1 {
		t.Fatalf("按键释放后的一次按下应提交一次，实际 %d", attempts)
	}
}

func TestDraftWindowShortcutUsesEffectiveBindings(t *testing.T) {
	deps := testDeps()
	scope := contracts.WorkspaceScope{WorkspacePath: draftTestWorkspace, WorkspacePurpose: contracts.WorkspacePurposeProject}
	if err := deps.Workspaces.AddScope(scope); err != nil {
		t.Fatalf("登记 workspace 失败: %v", err)
	}
	deps.Shortcuts = app.NewShortcutControllerForPlatform(map[string][]string{
		string(contracts.ShortcutCommandOpenCommandCenter): {"Ctrl+Shift+p"},
	}, false)
	view := New(deps)
	tester := ui.NewTester(view.Content, 1100, 900)
	tester.Frame()

	tester.Key(ui.Ctrl, ui.KeyK)
	tester.Frame()
	if tester.HasText("搜索命令、会话或文件") {
		t.Fatal("旧绑定 Ctrl+K 不应再打开命令中心")
	}
	tester.Key(ui.Ctrl|ui.Shift, ui.KeyP)
	tester.Frame()
	if !tester.HasText("搜索命令、会话或文件") {
		t.Fatal("生效表绑定 Ctrl+Shift+P 应打开命令中心")
	}
}

func TestDraftOverlayInterceptsSendKeys(t *testing.T) {
	submits := 0
	_, tester, _ := setupDraftView(t, func(deps *Deps) {
		deps.SubmitDraft = func(contracts.ComposerDraft) error {
			submits++
			return nil
		}
	})
	tester.Type("草稿正文")
	tester.Frame()
	tester.Key(ui.Cmd, ui.KeyK)
	tester.Frame()
	if !tester.HasText("搜索命令、会话或文件") {
		t.Fatal("命令中心应打开")
	}
	tester.Type("设置")
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if submits != 0 {
		t.Fatalf("覆盖层内 Enter 不应发送草稿，实际 %d", submits)
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	clickDraftInput(t, tester)
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if submits != 1 {
		t.Fatalf("关闭覆盖层后 Enter 应发送一次，实际 %d", submits)
	}
}

func TestDraftPanesConsumeKeysOnlyWhenFocused(t *testing.T) {
	submits := 0
	deps := testDeps()
	scope := contracts.WorkspaceScope{
		WorkspacePath:    draftTestWorkspace,
		WorkspacePurpose: contracts.WorkspacePurposeProject,
	}
	if err := deps.Workspaces.AddScope(scope); err != nil {
		t.Fatalf("登记 workspace 失败: %v", err)
	}
	deps.Shortcuts = app.NewShortcutControllerForPlatform(nil, false)
	deps.SubmitDraft = func(contracts.ComposerDraft) error {
		submits++
		return nil
	}
	paneScope := contracts.PaneWorkspaceScope{WorkspacePath: scope.WorkspacePath}
	deps.Layout.SplitPaneAtSide(contracts.PrimaryPaneID, contracts.PaneSplitRight, paneScope, "")

	view := New(deps)
	tester := ui.NewTester(view.Content, 1200, 900)
	tester.Frame()
	inputs := draftInputBounds(tester)
	if len(inputs) < 2 {
		t.Fatalf("分屏后应有两个草稿输入，实际 %d", len(inputs))
	}

	// 点击右侧 pane 的输入框：只有它接收按键。
	tester.ClickAt(inputs[1].X+inputs[1].W/2, inputs[1].Y+inputs[1].H/2)
	tester.Frame()
	tester.Type("右侧")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if submits != 1 {
		t.Fatalf("右侧焦点 Enter 应发送一次，实际 %d", submits)
	}

	// 点击左侧 pane 的输入框：再发送一次，而不是两个输入框各发一次。
	tester.ClickAt(inputs[0].X+inputs[0].W/2, inputs[0].Y+inputs[0].H/2)
	tester.Frame()
	tester.Type("左侧")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if submits != 2 {
		t.Fatalf("左侧焦点 Enter 应只再发送一次，实际 %d", submits)
	}
}

func draftInputBounds(tester *ui.Tester) []ui.Rect {
	var bounds []ui.Rect
	for _, info := range tester.AccessAll() {
		if info.Name == "新任务草稿" {
			bounds = append(bounds, info.Bounds)
		}
	}
	return bounds
}
