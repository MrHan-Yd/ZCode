package contracts

import "testing"

func TestDefaultWindowSpec(t *testing.T) {
	spec := DefaultWindowSpec("")
	if spec.Title != AppName || spec.StateKey != MainWindowStateKey {
		t.Fatalf("默认窗口规格错误: %+v", spec)
	}
	if spec.Width != DefaultWindowWidth || spec.Height != DefaultWindowHeight {
		t.Fatalf("默认尺寸错误: %dx%d", spec.Width, spec.Height)
	}
	if spec.MinWidth != MinWindowWidth || spec.MinHeight != MinWindowHeight {
		t.Fatalf("最小尺寸错误: %dx%d", spec.MinWidth, spec.MinHeight)
	}
	if spec.Chrome != ChromeCustom || !spec.CloseToTray || !spec.TrayEnabled {
		t.Fatalf("默认窗口能力错误: %+v", spec)
	}
	if err := spec.Validate(); err != nil {
		t.Fatalf("默认规格应通过校验: %v", err)
	}
}

func TestWindowSpecValidateRejectsInvalid(t *testing.T) {
	valid := DefaultWindowSpec("ZCode Native")
	cases := map[string]func(WindowSpec) WindowSpec{
		"空标题":      func(s WindowSpec) WindowSpec { s.Title = "  "; return s },
		"空状态key":   func(s WindowSpec) WindowSpec { s.StateKey = ""; return s },
		"最小尺寸非正":   func(s WindowSpec) WindowSpec { s.MinWidth = 0; return s },
		"尺寸小于最小":   func(s WindowSpec) WindowSpec { s.Width = s.MinWidth - 1; return s },
		"未知窗口壳":    func(s WindowSpec) WindowSpec { s.Chrome = "frameless"; return s },
		"关闭到托盘无托盘": func(s WindowSpec) WindowSpec { s.TrayEnabled = false; return s },
	}
	for name, mutate := range cases {
		if err := mutate(valid).Validate(); err == nil {
			t.Fatalf("%s: 应校验失败", name)
		}
	}
}

func TestDecideWindowClose(t *testing.T) {
	spec := DefaultWindowSpec("ZCode Native")
	noTray := spec
	noTray.TrayEnabled = false
	cases := []struct {
		name string
		in   CloseInput
		want CloseOutcome
	}{
		{
			name: "Windows 托盘可用隐藏",
			in:   CloseInput{GOOS: "windows", Spec: spec, LastWindow: true, TrayAvailable: true},
			want: CloseHideToTray,
		},
		{
			name: "Windows 托盘不可用退出",
			in:   CloseInput{GOOS: "windows", Spec: spec, LastWindow: true},
			want: CloseRequestQuit,
		},
		{
			name: "Windows 强制退出允许关闭",
			in:   CloseInput{GOOS: "windows", Spec: spec, LastWindow: true, TrayAvailable: true, ForceQuit: true},
			want: CloseAllow,
		},
		{
			name: "Windows 显式退出请求退出",
			in:   CloseInput{GOOS: "windows", Spec: spec, LastWindow: true, TrayAvailable: true, ExplicitQuit: true},
			want: CloseRequestQuit,
		},
		{
			name: "非最后窗口允许关闭",
			in:   CloseInput{GOOS: "linux", Spec: spec, LastWindow: false, TrayAvailable: true},
			want: CloseAllow,
		},
		{
			name: "Linux 最后窗口退出",
			in:   CloseInput{GOOS: "linux", Spec: spec, LastWindow: true},
			want: CloseRequestQuit,
		},
		{
			name: "macOS 隐藏窗口",
			in:   CloseInput{GOOS: "darwin", Spec: spec, LastWindow: true},
			want: CloseHideWindow,
		},
		{
			name: "macOS 强制退出允许关闭",
			in:   CloseInput{GOOS: "darwin", Spec: spec, LastWindow: true, ForceQuit: true},
			want: CloseAllow,
		},
		{
			name: "托盘能力关闭时不隐藏",
			in:   CloseInput{GOOS: "windows", Spec: noTray, LastWindow: true, TrayAvailable: true},
			want: CloseRequestQuit,
		},
	}
	for _, testCase := range cases {
		if got := DecideWindowClose(testCase.in); got != testCase.want {
			t.Fatalf("%s: got %s want %s", testCase.name, got, testCase.want)
		}
	}
	if CloseAllow.PreventsClose() {
		t.Fatalf("允许关闭不应阻止默认行为")
	}
	for _, outcome := range []CloseOutcome{CloseHideToTray, CloseHideWindow, CloseRequestQuit} {
		if !outcome.PreventsClose() {
			t.Fatalf("%s 应阻止默认关闭", outcome)
		}
	}
}

func TestDefaultTrayItems(t *testing.T) {
	items := DefaultTrayItems("")
	if len(items) != 2 {
		t.Fatalf("托盘菜单项 = %d", len(items))
	}
	if items[0].Command != TrayShowWindow || items[1].Command != TrayQuit {
		t.Fatalf("托盘命令顺序错误: %+v", items)
	}
	for _, item := range items {
		if item.Label == "" {
			t.Fatalf("托盘菜单缺少标签: %+v", item)
		}
	}
}
