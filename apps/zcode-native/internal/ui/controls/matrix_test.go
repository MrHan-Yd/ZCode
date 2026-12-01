package controls

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// contains 报告 texts 中是否包含 want。
func contains(texts []string, want string) bool {
	for _, text := range texts {
		if text == want {
			return true
		}
	}
	return false
}

// TestTabOrderSkipsDisabledKeepsAccessDisabled 覆盖键盘焦点顺序：
// disabled 控件不进入 Tab 链，access-disabled 仍可聚焦，Shift+Tab 反向回到上一个。
func TestTabOrderSkipsDisabledKeepsAccessDisabled(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		Button(c, ButtonOptions{Label: "禁用", Disabled: true})
		Button(c, ButtonOptions{Label: "普通"})
		Button(c, ButtonOptions{Label: "可聚焦禁用", AccessDisabled: true})
	}, 420, 240)
	tt.Frame()

	// 第一次 Tab 应跳过 disabled，落到普通按钮。
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if tt.Focused("禁用") {
		t.Fatal("Tab 进入了 disabled 按钮")
	}
	if !tt.Focused("普通") {
		t.Fatal("Tab 未落到第一个可聚焦按钮")
	}

	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if !tt.Focused("可聚焦禁用") {
		t.Fatal("Tab 未进入 access-disabled 按钮")
	}

	tt.Key(ui.Shift, ui.KeyTab)
	tt.Frame()
	if !tt.Focused("普通") {
		t.Fatal("Shift+Tab 未回到上一个按钮")
	}
}

// TestTabsArrowKeysMoveSelection 覆盖 Tabs 的左右方向键与 Home/End：
// 焦点在标签页上时方向键切换选中项，焦点跟随选中项。
func TestTabsArrowKeysMoveSelection(t *testing.T) {
	selected := 0
	tt := ui.NewTester(func(c *ui.Context) {
		Tabs(c, &selected, []string{"概览", "设置", "高级"}, TabsOptions{})
	}, 420, 200)
	tt.Frame()

	tt.Key(0, ui.KeyTab)
	tt.Frame()

	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if selected != 1 {
		t.Fatalf("右方向键后选中索引=%d，期望 1", selected)
	}
	if info, ok := tt.Access("设置"); !ok || !info.Selected {
		t.Fatalf("右方向键后「设置」未标记选中: ok=%v selected=%v", ok, info.Selected)
	}

	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	if selected != 2 {
		t.Fatalf("End 后选中索引=%d，期望 2", selected)
	}

	tt.Key(0, ui.KeyHome)
	tt.Frame()
	if selected != 0 {
		t.Fatalf("Home 后选中索引=%d，期望 0", selected)
	}
}

// TestSelectKeyboardOpensChoosesAndCancels 覆盖 Select 的键盘路径：
// Down 打开并高亮当前值，再 Down 移动高亮，Enter 选择，Escape 关闭且不改变值。
func TestSelectKeyboardOpensChoosesAndCancels(t *testing.T) {
	selected := "Free"
	tt := ui.NewTester(func(c *ui.Context) {
		Select(c, &selected, []string{"Free", "Pro", "Team"}, SelectOptions{Label: "计划"})
		Button(c, ButtonOptions{Label: "确认"})
	}, 400, 260)
	tt.Frame()

	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if info, ok := tt.Access("计划"); !ok || !info.Focused {
		t.Fatalf("Tab 后选择器未获得焦点: ok=%v focused=%v", ok, info.Focused)
	}

	// 第一次 Down 打开弹层，高亮停留在当前值。
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if !tt.HasText("Team") {
		t.Fatal("Down 未打开选择器弹层")
	}
	if info, ok := tt.Access("计划"); !ok || !info.Expanded {
		t.Fatalf("弹层打开后选择器未暴露 expanded: ok=%v expanded=%v", ok, info.Expanded)
	}

	// 第二次 Down 把高亮移到下一项，Enter 选择。
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if selected != "Pro" {
		t.Fatalf("Enter 后选中值=%q，期望 Pro", selected)
	}
	if tt.HasText("Team") {
		t.Fatal("Enter 后弹层未关闭")
	}

	// 重新打开后用 Escape 关闭，不改变值。
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if selected != "Pro" {
		t.Fatalf("Escape 改动了选中值: %q", selected)
	}
	if tt.HasText("Team") {
		t.Fatal("Escape 后弹层未关闭")
	}
}

// TestDialogEscapeReturnsFocusToTrigger 覆盖对话框关闭后的焦点回收。
func TestDialogEscapeReturnsFocusToTrigger(t *testing.T) {
	open := false
	tt := ui.NewTester(func(c *ui.Context) {
		if Button(c, ButtonOptions{Label: "打开"}) {
			open = true
		}
		Dialog(c, DialogOptions{Open: &open, Title: "确认"}, func() {
			ui.Text(c, "确认删除")
			Button(c, ButtonOptions{Label: "取消"})
		})
	}, 420, 320)
	tt.Frame()

	if err := tt.Click("打开"); err != nil {
		t.Fatalf("打开对话框失败: %v", err)
	}
	tt.Frame()
	if !open {
		t.Fatal("对话框未打开")
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if open {
		t.Fatal("Escape 未关闭对话框")
	}
	if !tt.Focused("打开") {
		t.Fatal("对话框关闭后焦点未返回触发按钮")
	}
}

// TestPopoverEscapeReturnsFocusToPrevious 覆盖 Popover 关闭后的焦点回收。
func TestPopoverEscapeReturnsFocusToPrevious(t *testing.T) {
	open := false
	tt := ui.NewTester(func(c *ui.Context) {
		if Button(c, ButtonOptions{Label: "打开"}) {
			open = true
		}
		anchor := ui.Button(c, "锚点")
		Popover(c, anchor, &open, func() { ui.Text(c, "弹出内容") })
	}, 420, 300)
	tt.Frame()

	if err := tt.Click("打开"); err != nil {
		t.Fatalf("打开 Popover 失败: %v", err)
	}
	tt.Frame()
	if !open {
		t.Fatal("Popover 未打开")
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if open {
		t.Fatal("Escape 未关闭 Popover")
	}
	if !tt.Focused("打开") {
		t.Fatal("Popover 关闭后焦点未返回之前的按钮")
	}
}

// TestToastAnnouncedOnceByScreenReader 覆盖 Toast 的 live region：
// 读屏开启后新出现的 Toast 只朗读一次，不重复。
func TestToastAnnouncedOnceByScreenReader(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		if Button(c, ButtonOptions{Label: "保存"}) {
			Notify(c, "已保存")
		}
	}, 400, 300)
	tt.Frame()

	tt.UseScreenReader()
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存失败: %v", err)
	}
	tt.Frame()

	if ann := tt.Announcements(); !contains(ann, "已保存") {
		t.Fatalf("读屏未朗读 Toast: %v", ann)
	}
	if ann := tt.Announcements(); len(ann) != 0 {
		t.Fatalf("Toast 被重复朗读: %v", ann)
	}
}
