package contracts

import "testing"

func TestParseShortcutBinding(t *testing.T) {
	valid := map[string]string{
		"Shift+CmdOrCtrl+p": "CmdOrCtrl+Shift+p",
		"CmdOrCtrl+k":       "CmdOrCtrl+k",
		"CmdOrCtrl+Shift+[": "CmdOrCtrl+Shift+[",
		"Ctrl+m":            "Ctrl+m",
		"AltGr+e":           "AltGr+e",
		"Plus":              "=",
		"Equal":             "=",
		"CmdOrCtrl+Minus":   "CmdOrCtrl+-",
		"Enter":             "Enter",
		"Shift+Enter":       "Shift+Enter",
		"CmdOrCtrl+=":       "CmdOrCtrl+=",
		"F9":                "F9",
	}
	for input, want := range valid {
		parsed, ok := ParseShortcutBinding(input)
		if !ok {
			t.Fatalf("应解析 %q", input)
		}
		got, ok := SerializeShortcutBinding(parsed)
		if !ok || got != want {
			t.Fatalf("%q 序列化为 %q，期望 %q", input, got, want)
		}
		if !IsValidShortcutBinding(want) {
			t.Fatalf("%q 应是合法规范形式", want)
		}
	}

	invalid := []string{
		"", "a+", "+", "CmdOrCtrl+", "Ctrl+Ctrl+k",
		"Meta+k", "Command+k", "A", "F13", "Shift+", "Shift+Shift+a",
	}
	for _, input := range invalid {
		if parsed, ok := ParseShortcutBinding(input); ok {
			t.Fatalf("%q 不应解析成功: %+v", input, parsed)
		}
	}
}

func TestMatchesShortcutBindingNonApple(t *testing.T) {
	cases := []struct {
		name    string
		event   ShortcutEvent
		binding string
		want    bool
	}{
		{"主修饰键", ShortcutEvent{Key: "k", Ctrl: true}, "CmdOrCtrl+k", true},
		{"Meta 不算主修饰键", ShortcutEvent{Key: "k", Meta: true}, "CmdOrCtrl+k", false},
		{"多余 Alt 不命中", ShortcutEvent{Key: "k", Ctrl: true, Alt: true}, "CmdOrCtrl+k", false},
		{"Shift 必须一致", ShortcutEvent{Key: "k", Ctrl: true, Shift: true}, "CmdOrCtrl+k", false},
		{"显式 Ctrl 与非 Apple 主修饰键同义", ShortcutEvent{Key: "m", Ctrl: true}, "Ctrl+m", true},
		{"裸键拒绝主修饰键", ShortcutEvent{Key: "Enter", Ctrl: true}, "Enter", false},
		{"裸键无修饰命中", ShortcutEvent{Key: "Enter"}, "Enter", true},
		{"Shift+Enter 精确", ShortcutEvent{Key: "Enter", Shift: true}, "Shift+Enter", true},
		{"Shift+Enter 不命中裸 Enter", ShortcutEvent{Key: "Enter", Shift: true}, "Enter", false},
		{"AltGr 等同 Ctrl+Alt", ShortcutEvent{Key: "e", Ctrl: true, Alt: true}, "AltGr+e", true},
		{"AltGr 需要 Alt", ShortcutEvent{Key: "e", Ctrl: true}, "AltGr+e", false},
	}
	for _, tc := range cases {
		if got := MatchesShortcutBinding(tc.event, tc.binding, false); got != tc.want {
			t.Fatalf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestMatchesShortcutBindingApple(t *testing.T) {
	cases := []struct {
		name    string
		event   ShortcutEvent
		binding string
		want    bool
	}{
		{"CmdOrCtrl 用 Cmd", ShortcutEvent{Key: "k", Meta: true}, "CmdOrCtrl+k", true},
		{"CmdOrCtrl 不用 Ctrl", ShortcutEvent{Key: "k", Ctrl: true}, "CmdOrCtrl+k", false},
		{"显式 Ctrl 保留", ShortcutEvent{Key: "m", Ctrl: true}, "Ctrl+m", true},
		{"显式 Ctrl 不接受 Cmd", ShortcutEvent{Key: "m", Meta: true}, "Ctrl+m", false},
		{"裸键拒绝 Cmd", ShortcutEvent{Key: "Enter", Meta: true}, "Enter", false},
	}
	for _, tc := range cases {
		if got := MatchesShortcutBinding(tc.event, tc.binding, true); got != tc.want {
			t.Fatalf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestShortcutNoiseNeverMatches(t *testing.T) {
	binding := "Ctrl+Enter"
	for name, event := range map[string]ShortcutEvent{
		"长按":      {Key: "Enter", Ctrl: true, Repeat: true},
		"组合中":     {Key: "Enter", Ctrl: true, Composing: true},
		"IME 事件":  {Key: "Enter", Ctrl: true, IMEEvent: true},
		"Process": {Key: "Process", Ctrl: true},
		"Dead":    {Key: "Dead", Ctrl: true},
	} {
		if MatchesShortcutBinding(event, binding, false) {
			t.Fatalf("%s 不应命中快捷键", name)
		}
	}
}
