package app

import (
	"testing"

	"zcode-native/internal/contracts"
)

type fakeSurface struct {
	visible    bool
	fullScreen bool
	showCount  int
	hideCount  int
	focusCount int
	closeCount int
}

func (s *fakeSurface) Show()  { s.showCount++; s.visible = true }
func (s *fakeSurface) Hide()  { s.hideCount++; s.visible = false }
func (s *fakeSurface) Focus() { s.focusCount++ }
func (s *fakeSurface) IsVisible() bool {
	return s.visible
}
func (s *fakeSurface) Close()                        { s.closeCount++ }
func (s *fakeSurface) IsFullScreen() bool            { return s.fullScreen }
func (s *fakeSurface) SetFullScreen(fullScreen bool) { s.fullScreen = fullScreen }

func newWindowManagerForTest(t *testing.T, goos string) (*WindowManager, *fakeSurface) {
	t.Helper()
	surface := &fakeSurface{visible: true}
	manager, err := NewWindowManager(contracts.DefaultWindowSpec("ZCode Native"), surface, goos)
	if err != nil {
		t.Fatalf("创建窗口管理器失败: %v", err)
	}
	return manager, surface
}

func TestNewWindowManagerValidation(t *testing.T) {
	spec := contracts.DefaultWindowSpec("ZCode Native")
	if _, err := NewWindowManager(spec, nil, "windows"); err == nil {
		t.Fatalf("缺少窗口表面应报错")
	}
	invalid := spec
	invalid.Title = ""
	if _, err := NewWindowManager(invalid, &fakeSurface{}, "windows"); err == nil {
		t.Fatalf("非法规格应报错")
	}
}

func TestWindowManagerWindowsClose(t *testing.T) {
	manager, surface := newWindowManagerForTest(t, "windows")
	if outcome := manager.HandleCloseRequest(true); outcome != contracts.CloseRequestQuit {
		t.Fatalf("无托盘时应请求退出: %s", outcome)
	}
	if surface.hideCount != 0 {
		t.Fatalf("无托盘不得隐藏")
	}

	manager.SetTrayAvailable(true)
	if outcome := manager.HandleCloseRequest(true); outcome != contracts.CloseHideToTray {
		t.Fatalf("托盘可用应隐藏: %s", outcome)
	}
	if surface.hideCount != 1 || surface.visible {
		t.Fatalf("关闭到托盘应隐藏窗口: %+v", surface)
	}

	manager.MarkForceQuit()
	if outcome := manager.HandleCloseRequest(true); outcome != contracts.CloseAllow {
		t.Fatalf("强制退出应允许关闭: %s", outcome)
	}
}

func TestWindowManagerExplicitQuitSkipsTray(t *testing.T) {
	manager, surface := newWindowManagerForTest(t, "windows")
	manager.SetTrayAvailable(true)
	manager.MarkExplicitQuit()
	if outcome := manager.HandleCloseRequest(true); outcome != contracts.CloseRequestQuit {
		t.Fatalf("显式退出应请求退出: %s", outcome)
	}
	if surface.hideCount != 0 {
		t.Fatalf("显式退出不得隐藏到托盘")
	}
}

func TestWindowManagerDarwinClose(t *testing.T) {
	manager, surface := newWindowManagerForTest(t, "darwin")
	if outcome := manager.HandleCloseRequest(true); outcome != contracts.CloseHideWindow {
		t.Fatalf("macOS 关闭应隐藏窗口: %s", outcome)
	}
	if surface.hideCount != 1 || surface.visible {
		t.Fatalf("macOS 应隐藏窗口: %+v", surface)
	}

	surface.fullScreen = true
	if outcome := manager.HandleCloseRequest(true); outcome != contracts.CloseHideWindow {
		t.Fatalf("全屏关闭应退出全屏: %s", outcome)
	}
	if surface.fullScreen {
		t.Fatalf("全屏状态应被清除")
	}

	manager.MarkForceQuit()
	if outcome := manager.HandleCloseRequest(true); outcome != contracts.CloseAllow {
		t.Fatalf("强制退出应允许关闭: %s", outcome)
	}
}

func TestWindowManagerNonLastWindowAllowed(t *testing.T) {
	manager, surface := newWindowManagerForTest(t, "linux")
	manager.SetTrayAvailable(true)
	if outcome := manager.HandleCloseRequest(false); outcome != contracts.CloseAllow {
		t.Fatalf("非最后窗口应允许关闭: %s", outcome)
	}
	if surface.hideCount != 0 {
		t.Fatalf("非最后窗口不得隐藏")
	}
}

func TestWindowManagerSetCloseToTrayDynamicPolicy(t *testing.T) {
	for _, tray := range []bool{false, true} {
		for _, enabled := range []bool{false, true} {
			for _, force := range []bool{false, true} {
				manager, surface := newWindowManagerForTest(t, "windows")
				manager.SetTrayAvailable(tray)
				manager.SetCloseToTray(!enabled)
				manager.SetCloseToTray(enabled)
				manager.SetCloseToTray(enabled)
				if force {
					manager.MarkForceQuit()
				}
				want := contracts.CloseRequestQuit
				if force {
					want = contracts.CloseAllow
				} else if tray && enabled {
					want = contracts.CloseHideToTray
				}
				if got := manager.HandleCloseRequest(true); got != want {
					t.Fatalf("tray=%t enabled=%t force=%t got=%s want=%s", tray, enabled, force, got, want)
				}
				if manager.Spec().CloseToTray != enabled {
					t.Fatal("dynamic spec not updated")
				}
				wantHide := 0
				if want == contracts.CloseHideToTray {
					wantHide = 1
				}
				if surface.hideCount != wantHide {
					t.Fatalf("unexpected hide: %d", surface.hideCount)
				}
			}
		}
	}
}

func TestWindowManagerSetCloseToTrayDoesNotCreateTrayOrOverrideExplicitQuit(t *testing.T) {
	manager, surface := newWindowManagerForTest(t, "windows")
	manager.SetTrayAvailable(true)
	manager.SetCloseToTray(false)
	manager.SetCloseToTray(true)
	manager.MarkExplicitQuit()
	if got := manager.HandleCloseRequest(true); got != contracts.CloseRequestQuit {
		t.Fatalf("explicit quit: %s", got)
	}
	if surface.hideCount != 0 {
		t.Fatal("explicit quit hidden")
	}
	spec := contracts.DefaultWindowSpec("No tray")
	spec.TrayEnabled, spec.CloseToTray = false, false
	manager, err := NewWindowManager(spec, surface, "windows")
	if err != nil {
		t.Fatal(err)
	}
	manager.SetCloseToTray(true)
	manager.SetTrayAvailable(true)
	if got := manager.HandleCloseRequest(true); got != contracts.CloseRequestQuit {
		t.Fatalf("disabled tray: %s", got)
	}
	if manager.Spec().TrayEnabled {
		t.Fatal("setter fabricated tray capability")
	}
}

func TestWindowManagerSetCloseToTrayKeepsPlatformPolicy(t *testing.T) {
	for _, goos := range []string{"darwin", "linux"} {
		manager, _ := newWindowManagerForTest(t, goos)
		manager.SetTrayAvailable(true)
		for _, enabled := range []bool{false, true} {
			manager.SetCloseToTray(enabled)
			want := contracts.CloseRequestQuit
			if goos == "darwin" {
				want = contracts.CloseHideWindow
			}
			if got := manager.HandleCloseRequest(true); got != want {
				t.Fatalf("%s enabled=%t: %s", goos, enabled, got)
			}
		}
	}
}

func TestWindowManagerShowAndFocus(t *testing.T) {
	manager, surface := newWindowManagerForTest(t, "windows")
	surface.visible = false
	manager.ShowFromTray()
	if surface.showCount != 1 || surface.focusCount != 1 || !surface.visible {
		t.Fatalf("托盘显示应显示并聚焦: %+v", surface)
	}

	surface.focusCount = 0
	surface.showCount = 0
	manager.FocusForLaunch()
	if surface.showCount != 0 || surface.focusCount != 1 {
		t.Fatalf("可见窗口只应聚焦: %+v", surface)
	}

	surface.visible = false
	manager.FocusForLaunch()
	if surface.showCount != 1 || surface.focusCount != 2 {
		t.Fatalf("隐藏窗口应显示并聚焦: %+v", surface)
	}
	if !manager.Visible() {
		t.Fatalf("Visible 应为真")
	}
}
