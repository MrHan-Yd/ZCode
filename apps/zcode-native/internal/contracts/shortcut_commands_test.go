package contracts

import (
	"slices"
	"testing"
)

func TestShortcutCommandDefaults(t *testing.T) {
	if len(ShortcutCommands) != 24 {
		t.Fatalf("命令表应有 24 条，实际 %d", len(ShortcutCommands))
	}
	effective := DefaultShortcutBindings()
	if got := effective.Bindings(ShortcutCommandComposerSend); !slices.Equal(got, []string{"Enter"}) {
		t.Fatalf("composerSend 默认绑定错误: %v", got)
	}
	if got := effective.Bindings(ShortcutCommandComposerNewline); !slices.Equal(got, []string{"Shift+Enter"}) {
		t.Fatalf("composerInsertNewline 默认绑定错误: %v", got)
	}
	if got := effective.Bindings(ShortcutCommandOpenCommandCenter); !slices.Equal(got, []string{"CmdOrCtrl+k", "CmdOrCtrl+Shift+p"}) {
		t.Fatalf("openCommandCenter 默认绑定错误: %v", got)
	}
	for _, command := range ShortcutCommands {
		for _, binding := range command.Defaults {
			if !IsValidShortcutBinding(binding) {
				t.Fatalf("%s 的默认绑定 %q 不规范", command.ID, binding)
			}
		}
		if command.Channel == ShortcutChannelMenu && command.DispatchScope() != ShortcutScopeMenu {
			t.Fatalf("%s 的菜单通道应归菜单作用域", command.ID)
		}
	}
}

func TestResolveEffectiveShortcutBindings(t *testing.T) {
	overrides := map[string][]string{
		string(ShortcutCommandComposerSend):      {"F9"},
		string(ShortcutCommandComposerNewline):   {},
		string(ShortcutCommandOpenCommandCenter): {"Meta+K"},
		string(ShortcutCommandToggleSidebar):     {"CmdOrCtrl+b", "bogus"},
		string(ShortcutCommandToggleTerminal):    {"Shift+CmdOrCtrl+j"},
		string("unknown"):                        {"F8"},
	}
	effective := ResolveEffectiveShortcutBindings(overrides)
	if got := effective.Bindings(ShortcutCommandComposerSend); !slices.Equal(got, []string{"F9"}) {
		t.Fatalf("覆盖应整组替换: %v", got)
	}
	if got := effective.Bindings(ShortcutCommandComposerNewline); len(got) != 0 {
		t.Fatalf("显式空数组应保持未设置: %v", got)
	}
	if got := effective.Bindings(ShortcutCommandOpenCommandCenter); !slices.Equal(got, []string{"CmdOrCtrl+k", "CmdOrCtrl+Shift+p"}) {
		t.Fatalf("全部非法覆盖应回退默认: %v", got)
	}
	if got := effective.Bindings(ShortcutCommandToggleSidebar); !slices.Equal(got, []string{"CmdOrCtrl+b"}) {
		t.Fatalf("部分非法应只丢非法项: %v", got)
	}
	if got := effective.Bindings(ShortcutCommandToggleTerminal); !slices.Equal(got, []string{"Shift+CmdOrCtrl+j"}) {
		t.Fatalf("顺序不敏感的可解析覆盖应保留: %v", got)
	}
	if _, ok := effective[ShortcutCommandID("unknown")]; ok {
		t.Fatal("未知命令覆盖应被忽略")
	}
}

func TestResolveComposerKeyAction(t *testing.T) {
	effective := DefaultShortcutBindings()
	enter := ShortcutEvent{Key: "Enter"}
	if action, ok := ResolveComposerKeyAction(enter, effective, false); !ok || action != ComposerActionSend {
		t.Fatalf("裸 Enter 默认应发送: %v %v", action, ok)
	}
	if action, ok := ResolveComposerKeyAction(ShortcutEvent{Key: "Enter", Shift: true}, effective, false); !ok || action != ComposerActionNewline {
		t.Fatalf("Shift+Enter 应换行: %v %v", action, ok)
	}

	// 换行优先：同一组合同时配成发送与换行时取换行。
	priority := ResolveEffectiveShortcutBindings(map[string][]string{
		string(ShortcutCommandComposerSend):    {"Shift+Enter"},
		string(ShortcutCommandComposerNewline): {"Shift+Enter"},
	})
	if action, ok := ResolveComposerKeyAction(ShortcutEvent{Key: "Enter", Shift: true}, priority, false); !ok || action != ComposerActionNewline {
		t.Fatalf("换行应优先: %v %v", action, ok)
	}

	// 非 Enter 改绑。
	rebound := ResolveEffectiveShortcutBindings(map[string][]string{
		string(ShortcutCommandComposerSend): {"F9"},
	})
	if action, ok := ResolveComposerKeyAction(ShortcutEvent{Key: "F9"}, rebound, false); !ok || action != ComposerActionSend {
		t.Fatalf("F9 应发送: %v %v", action, ok)
	}
	if _, ok := ResolveComposerKeyAction(ShortcutEvent{Key: "Enter"}, rebound, false); ok {
		t.Fatal("改绑后裸 Enter 不应再命中发送")
	}
	if !BareEnterFallsThroughToNewline(rebound) {
		t.Fatal("改绑后裸 Enter 应回落换行")
	}
	if BareEnterFallsThroughToNewline(effective) {
		t.Fatal("默认表裸 Enter 不应回落")
	}

	// 显式清空发送绑定：裸 Enter 回落。
	cleared := ResolveEffectiveShortcutBindings(map[string][]string{
		string(ShortcutCommandComposerSend): {},
	})
	if _, ok := ResolveComposerKeyAction(enter, cleared, false); ok {
		t.Fatal("清空发送后裸 Enter 不应命中")
	}
	if !BareEnterFallsThroughToNewline(cleared) {
		t.Fatal("清空发送后裸 Enter 应回落换行")
	}

	// CmdOrCtrl 绑定按平台匹配。
	cmdEnter := ResolveEffectiveShortcutBindings(map[string][]string{
		string(ShortcutCommandComposerSend): {"CmdOrCtrl+Enter"},
	})
	if _, ok := ResolveComposerKeyAction(ShortcutEvent{Key: "Enter", Meta: true}, cmdEnter, true); !ok {
		t.Fatal("macOS Cmd+Enter 应命中")
	}
	if _, ok := ResolveComposerKeyAction(ShortcutEvent{Key: "Enter", Ctrl: true}, cmdEnter, false); !ok {
		t.Fatal("Windows Ctrl+Enter 应命中")
	}
}

func TestShortcutNoiseBlocksComposerAction(t *testing.T) {
	effective := DefaultShortcutBindings()
	for name, event := range map[string]ShortcutEvent{
		"长按":     {Key: "Enter", Repeat: true},
		"组合中":    {Key: "Enter", Composing: true},
		"IME 事件": {Key: "Enter", IMEEvent: true},
	} {
		if action, ok := ResolveComposerKeyAction(event, effective, false); ok {
			t.Fatalf("%s 不应产生 composer 动作: %v", name, action)
		}
	}
}
