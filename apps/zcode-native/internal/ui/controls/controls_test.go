package controls

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/ui/theme"
)

func TestButtonAccessibleAndClickable(t *testing.T) {
	clicks := 0
	tt := ui.NewTester(func(c *ui.Context) {
		if Button(c, ButtonOptions{Label: "发送", Variant: ButtonPrimary}) {
			clicks++
		}
	}, 320, 200)
	tt.Frame()

	info, ok := tt.Access("发送")
	if !ok || info.Role != ui.RoleButton {
		t.Fatalf("按钮: ok=%v role=%v", ok, info.Role)
	}
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("点击失败: %v", err)
	}
	tt.Frame()
	if clicks != 1 {
		t.Fatalf("点击次数=%d，期望 1", clicks)
	}
}

func TestButtonDisabledBlocksClick(t *testing.T) {
	clicks := 0
	tt := ui.NewTester(func(c *ui.Context) {
		if Button(c, ButtonOptions{Label: "保存", Disabled: true}) {
			clicks++
		}
	}, 320, 200)
	tt.Frame()

	info, ok := tt.Access("保存")
	if !ok || !info.Disabled {
		t.Fatalf("禁用按钮: ok=%v disabled=%v", ok, info.Disabled)
	}
	_ = tt.Click("保存")
	tt.Frame()
	if clicks != 0 {
		t.Fatalf("禁用按钮被点击 %d 次", clicks)
	}
}

func TestButtonLoadingIsBusyAndDisabled(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		Button(c, ButtonOptions{Label: "提交", Loading: true})
	}, 320, 200)
	tt.Frame()

	info, ok := tt.Access("提交")
	if !ok || !info.Busy || !info.Disabled {
		t.Fatalf("加载按钮: ok=%v busy=%v disabled=%v", ok, info.Busy, info.Disabled)
	}
}

func TestButtonAccessDisabledRemainsFocusable(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		Button(c, ButtonOptions{Label: "提交", AccessDisabled: true})
	}, 320, 200)
	tt.Frame()

	info, ok := tt.Access("提交")
	if !ok || !info.Disabled || !info.Focusable {
		t.Fatalf("access-disabled: ok=%v disabled=%v focusable=%v", ok, info.Disabled, info.Focusable)
	}
}

func TestTextInputExposesLabelInvalidAndPlaceholder(t *testing.T) {
	var value string
	tt := ui.NewTester(func(c *ui.Context) {
		TextInput(c, &value, InputOptions{Label: "搜索", Placeholder: "搜索…", Invalid: true})
	}, 360, 200)
	tt.Frame()

	info, ok := tt.Access("搜索")
	if !ok || info.Role != ui.RoleTextField {
		t.Fatalf("输入框: ok=%v role=%v", ok, info.Role)
	}
	if !info.Invalid {
		t.Fatal("输入框未暴露 invalid 状态")
	}
	if info.Placeholder != "搜索…" {
		t.Fatalf("placeholder=%q", info.Placeholder)
	}
}

func TestToggleReportsPressedState(t *testing.T) {
	on := false
	tt := ui.NewTester(func(c *ui.Context) {
		Toggle(c, &on, ToggleOptions{Label: "启用"})
	}, 300, 200)
	tt.Frame()

	before, ok := tt.Access("启用")
	if !ok || before.Checked {
		t.Fatalf("初始切换: ok=%v checked=%v", ok, before.Checked)
	}
	if err := tt.Click("启用"); err != nil {
		t.Fatalf("点击失败: %v", err)
	}
	tt.Frame()
	if !on {
		t.Fatal("切换后 on 仍为 false")
	}
	after, ok := tt.Access("启用")
	if !ok || !after.Checked {
		t.Fatalf("切换后状态: ok=%v checked=%v", ok, after.Checked)
	}
}

func TestTabsSelectsTab(t *testing.T) {
	selected := 0
	tt := ui.NewTester(func(c *ui.Context) {
		Tabs(c, &selected, []string{"概览", "设置"}, TabsOptions{})
	}, 400, 200)
	tt.Frame()

	first, ok := tt.Access("概览")
	if !ok || !first.Selected {
		t.Fatalf("首个标签: ok=%v selected=%v", ok, first.Selected)
	}
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("点击标签失败: %v", err)
	}
	tt.Frame()
	if selected != 1 {
		t.Fatalf("选中索引=%d，期望 1", selected)
	}
}

func TestSelectShowsValueAndName(t *testing.T) {
	selected := "Free"
	tt := ui.NewTester(func(c *ui.Context) {
		Select(c, &selected, []string{"Free", "Pro"}, SelectOptions{Label: "计划"})
	}, 320, 200)
	tt.Frame()

	info, ok := tt.Access("计划")
	if !ok {
		t.Fatal("选择器未暴露可访问名称")
	}
	if info.Value != "Free" {
		t.Fatalf("选择器值=%q，期望 Free", info.Value)
	}
}

func TestThemedButtonRemainsInteractive(t *testing.T) {
	palette := theme.ZaiDark()
	clicks := 0
	tt := ui.NewTester(func(c *ui.Context) {
		if Button(c, ButtonOptions{Label: "发送", Variant: ButtonPrimary, Palette: &palette}) {
			clicks++
		}
	}, 320, 200)
	tt.Frame()

	info, ok := tt.Access("发送")
	if !ok || info.Role != ui.RoleButton {
		t.Fatalf("主题按钮: ok=%v role=%v", ok, info.Role)
	}
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("主题按钮点击失败: %v", err)
	}
	tt.Frame()
	if clicks != 1 {
		t.Fatalf("主题按钮点击次数=%d，期望 1", clicks)
	}
}

func TestThemedInputKeepsInvalidState(t *testing.T) {
	palette := theme.ZaiLight()
	var value string
	tt := ui.NewTester(func(c *ui.Context) {
		TextInput(c, &value, InputOptions{Label: "搜索", Invalid: true, Palette: &palette})
	}, 360, 200)
	tt.Frame()

	info, ok := tt.Access("搜索")
	if !ok || info.Role != ui.RoleTextField || !info.Invalid {
		t.Fatalf("主题输入框: ok=%v role=%v invalid=%v", ok, info.Role, info.Invalid)
	}
}
