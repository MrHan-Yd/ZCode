package controls

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMenuListsAndChoosesItem(t *testing.T) {
	chosen := ""
	tt := ui.NewTester(func(c *ui.Context) {
		Menu(c, MenuOptions{
			Label: "更多",
			Items: []MenuItem{
				{Label: "重命名", OnSelect: func() { chosen = "重命名" }},
				{Separator: true},
				{
					Label:        "删除",
					ShortcutMods: ui.Ctrl,
					ShortcutKey:  ui.KeyDelete,
					OnSelect:     func() { chosen = "删除" },
				},
			},
		})
	}, 400, 300)
	tt.Frame()

	if !tt.HasText("更多") {
		t.Fatal("菜单按钮未出现")
	}
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("打开菜单失败: %v", err)
	}
	tt.Frame()
	if !tt.HasText("重命名") {
		t.Fatal("菜单项未出现")
	}
	if err := tt.ChooseMenuItem("重命名"); err != nil {
		t.Fatalf("选择菜单项失败: %v", err)
	}
	tt.Frame()
	if chosen != "重命名" {
		t.Fatalf("选择结果=%q，期望 重命名", chosen)
	}
}

func TestDialogOpensAndEscapeCloses(t *testing.T) {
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
	if !tt.HasText("确认删除") {
		t.Fatal("对话框内容未出现")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if open {
		t.Fatal("Escape 未关闭对话框")
	}
}

func TestPopoverShowsAndEscapeCloses(t *testing.T) {
	open := true
	tt := ui.NewTester(func(c *ui.Context) {
		anchor := ui.Button(c, "菜单")
		Popover(c, anchor, &open, func() { ui.Text(c, "弹出内容") })
	}, 400, 300)
	tt.Frame()

	if !tt.HasText("弹出内容") {
		t.Fatal("Popover 内容未出现")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if open {
		t.Fatal("Escape 未关闭 Popover")
	}
}

func TestToastShowsMessage(t *testing.T) {
	shown := false
	tt := ui.NewTester(func(c *ui.Context) {
		if !shown {
			Notify(c, "已保存")
			shown = true
		}
		ui.Text(c, "内容")
	}, 400, 300)
	tt.Frame()
	tt.Frame()

	if !tt.HasText("已保存") {
		t.Fatal("Toast 消息未出现在窗口")
	}
}

func TestDescribeSetsAccessibleDescription(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		Describe(ui.Button(c, "分享"), "分享给他人")
	}, 400, 200)
	tt.Frame()

	info, ok := tt.Access("分享")
	if !ok {
		t.Fatal("按钮不存在")
	}
	if info.Description != "分享给他人" {
		t.Fatalf("描述=%q，期望 分享给他人", info.Description)
	}
}
