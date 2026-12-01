package app

import (
	"slices"
	"testing"

	"zcode-native/internal/contracts"
)

func TestShortcutControllerDefaultsAndOverrides(t *testing.T) {
	controller := NewShortcutControllerForPlatform(nil, false)
	if action, ok := controller.ComposerAction(contracts.ShortcutEvent{Key: "Enter"}); !ok ||
		action != contracts.ComposerActionSend {
		t.Fatalf("默认 Enter 应发送: %v %v", action, ok)
	}
	if controller.BareEnterFallsThrough() {
		t.Fatal("默认表裸 Enter 不应回落")
	}

	controller.SetOverrides(map[string][]string{
		string(contracts.ShortcutCommandComposerSend): {"F9"},
	})
	if action, ok := controller.ComposerAction(contracts.ShortcutEvent{Key: "F9"}); !ok ||
		action != contracts.ComposerActionSend {
		t.Fatalf("F9 应发送: %v %v", action, ok)
	}
	if !controller.BareEnterFallsThrough() {
		t.Fatal("改绑后裸 Enter 应回落")
	}
	if got := controller.BindingsFor(contracts.ShortcutCommandComposerSend); !slices.Equal(got, []string{"F9"}) {
		t.Fatalf("生效绑定错误: %v", got)
	}
}

func TestShortcutControllerBindingsAreCopies(t *testing.T) {
	controller := NewShortcutControllerForPlatform(nil, false)
	bindings := controller.Bindings()
	bindings[contracts.ShortcutCommandComposerSend][0] = "F9"
	if got := controller.BindingsFor(contracts.ShortcutCommandComposerSend); !slices.Equal(got, []string{"Enter"}) {
		t.Fatalf("外部修改不应影响控制器: %v", got)
	}
	list := controller.BindingsFor(contracts.ShortcutCommandComposerNewline)
	list[0] = "F9"
	if got := controller.BindingsFor(contracts.ShortcutCommandComposerNewline); !slices.Equal(got, []string{"Shift+Enter"}) {
		t.Fatalf("列表副本不应影响控制器: %v", got)
	}
}

func TestShortcutControllerAppleSemantics(t *testing.T) {
	overrides := map[string][]string{
		string(contracts.ShortcutCommandComposerSend): {"CmdOrCtrl+Enter"},
	}
	apple := NewShortcutControllerForPlatform(overrides, true)
	if _, ok := apple.ComposerAction(contracts.ShortcutEvent{Key: "Enter", Meta: true}); !ok {
		t.Fatal("macOS 应由 Cmd 命中")
	}
	if _, ok := apple.ComposerAction(contracts.ShortcutEvent{Key: "Enter", Ctrl: true}); ok {
		t.Fatal("macOS 的 Ctrl 不应命中 CmdOrCtrl")
	}

	windows := NewShortcutControllerForPlatform(overrides, false)
	if _, ok := windows.ComposerAction(contracts.ShortcutEvent{Key: "Enter", Ctrl: true}); !ok {
		t.Fatal("Windows 应由 Ctrl 命中")
	}
	if _, ok := windows.ComposerAction(contracts.ShortcutEvent{Key: "Enter", Meta: true}); ok {
		t.Fatal("Windows 的 Super 不应命中 CmdOrCtrl")
	}
}
