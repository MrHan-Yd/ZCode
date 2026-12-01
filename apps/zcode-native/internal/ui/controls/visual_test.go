package controls

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// pixelAt 返回图像坐标处的 RGB。
func pixelAt(img *image.RGBA, x, y int) (uint8, uint8, uint8) {
	c := img.RGBAAt(x, y)
	return c.R, c.G, c.B
}

// sameRGB 比较图像像素与语义颜色。
func sameRGB(r, g, b uint8, c ui.Color) bool {
	return r == c.R && g == c.G && b == c.B
}

// countDiff 统计两张同尺寸图像在矩形内的不同像素数。
func countDiff(a, b *image.RGBA, r ui.Rect) int {
	n := 0
	x0, y0 := int(r.X), int(r.Y)
	x1, y1 := int(r.X+r.W), int(r.Y+r.H)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				n++
			}
		}
	}
	return n
}

// TestControlGeometryMatchesTokens 检查控件高度绑定 h-8（32px）。
func TestControlGeometryMatchesTokens(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		Button(c, ButtonOptions{Label: "发送"})
		TextInput(c, new(string), InputOptions{Label: "搜索"})
		Select(c, new(string), []string{"Free", "Pro"}, SelectOptions{Label: "计划"})
	}, 420, 260)
	tt.Frame()

	for _, name := range []string{"发送", "搜索", "计划"} {
		info, ok := tt.Access(name)
		if !ok {
			t.Fatalf("%s 未暴露可访问节点", name)
		}
		if got := info.Bounds.H; got < float32(tokens.ControlHeight8)-0.5 || got > float32(tokens.ControlHeight8)+0.5 {
			t.Fatalf("%s 高度=%v，期望 %v", name, got, tokens.ControlHeight8)
		}
	}
}

// TestButtonVariantsPaintPaletteColors 检查三种按钮变体的填充色都来自语义色板。
func TestButtonVariantsPaintPaletteColors(t *testing.T) {
	cases := []struct {
		name    string
		variant ButtonVariant
		role    tokens.ColorRole
	}{
		{"primary", ButtonPrimary, tokens.ColorPrimary},
		{"secondary", ButtonSecondary, tokens.ColorSecondary},
		{"destructive", ButtonDestructive, tokens.ColorDestructive},
	}
	for themeName, palette := range map[string]theme.Palette{
		"light": theme.ZaiLight(),
		"dark":  theme.ZaiDark(),
	} {
		for _, tc := range cases {
			p := palette
			tt := ui.NewTester(func(c *ui.Context) {
				Button(c, ButtonOptions{Label: "操作", Variant: tc.variant, Palette: &p})
			}, 320, 200)
			tt.Frame()
			info, ok := tt.Access("操作")
			if !ok {
				t.Fatalf("%s/%s 未暴露按钮", themeName, tc.name)
			}
			x := int(info.Bounds.X + info.Bounds.W/2)
			y := int(info.Bounds.Y + 2)
			r, g, b := pixelAt(tt.Image(), x, y)
			if !sameRGB(r, g, b, p.MustColor(tc.role)) {
				t.Fatalf("%s/%s 填充=(%d,%d,%d)，期望 %v", themeName, tc.name, r, g, b, p.MustColor(tc.role))
			}
		}
	}
}

// TestInputInvalidUsesDestructiveBorder 检查 Invalid 输入框用 destructive 边框，
// 有效输入框不出现红色边框。
func TestInputInvalidUsesDestructiveBorder(t *testing.T) {
	palette := theme.ZaiLight()
	render := func(invalid bool) int {
		p := palette
		tt := ui.NewTester(func(c *ui.Context) {
			TextInput(c, new(string), InputOptions{Label: "搜索", Invalid: invalid, Palette: &p})
		}, 320, 200)
		tt.Frame()
		info, ok := tt.Access("搜索")
		if !ok {
			t.Fatal("输入框未暴露可访问节点")
		}
		img := tt.Image()
		n := 0
		for y := int(info.Bounds.Y); y < int(info.Bounds.Y+info.Bounds.H); y++ {
			for x := int(info.Bounds.X); x < int(info.Bounds.X+info.Bounds.W); x++ {
				r, g, b := pixelAt(img, x, y)
				if int(r) > int(g)+60 && int(r) > int(b)+60 {
					n++
				}
			}
		}
		return n
	}
	if n := render(true); n == 0 {
		t.Fatal("Invalid 输入框没有 destructive 红色边框像素")
	}
	if n := render(false); n != 0 {
		t.Fatalf("有效输入框出现 %d 个红色像素", n)
	}
}

// TestHighContrastStrengthensInputBorder 检查 HighContrast 偏好下控件边框更强。
func TestHighContrastStrengthensInputBorder(t *testing.T) {
	palette := theme.ZaiLight()
	bg := palette.MustColor(tokens.ColorBackground)
	render := func(highContrast bool) (*ui.Tester, ui.AccessInfo) {
		p := palette
		tt := ui.NewTesterWith(func(c *ui.Context) {
			ui.Column(c).Fill().Background(bg).Children(func() {
				TextInput(c, new(string), InputOptions{Label: "搜索", Palette: &p})
			})
		}, 320, 200, ui.TesterOptions{Preferences: ui.Preferences{HighContrast: highContrast}})
		tt.Frame()
		info, ok := tt.Access("搜索")
		if !ok {
			t.Fatal("输入框未暴露可访问节点")
		}
		return tt, info
	}
	weakness := func(tt *ui.Tester, info ui.AccessInfo) int {
		img := tt.Image()
		y := int(info.Bounds.Y + info.Bounds.H/2)
		worst := 0
		for x := int(info.Bounds.X); x < int(info.Bounds.X+3); x++ {
			r, g, b := pixelAt(img, x, y)
			dr := int(r) - int(bg.R)
			dg := int(g) - int(bg.G)
			db := int(b) - int(bg.B)
			if d := dr*dr + dg*dg + db*db; d > worst {
				worst = d
			}
		}
		return worst
	}
	normalTT, normalInfo := render(false)
	strongTT, strongInfo := render(true)
	if weakness(strongTT, strongInfo) <= weakness(normalTT, normalInfo) {
		t.Fatalf("HighContrast 边框未增强: normal=%d strong=%d", weakness(normalTT, normalInfo), weakness(strongTT, strongInfo))
	}
}

// TestKeyboardFocusRingIsVisible 检查键盘聚焦后按钮周围出现可见焦点环。
func TestKeyboardFocusRingIsVisible(t *testing.T) {
	palette := theme.ZaiDark()
	p := palette
	tt := ui.NewTester(func(c *ui.Context) {
		Button(c, ButtonOptions{Label: "聚焦", Palette: &p})
	}, 320, 200)
	tt.Frame()

	info, ok := tt.Access("聚焦")
	if !ok {
		t.Fatal("按钮未暴露可访问节点")
	}
	before := tt.Image()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	after := tt.Image()

	ring := ui.Rect{X: info.Bounds.X - 8, Y: info.Bounds.Y - 8, W: info.Bounds.W + 16, H: info.Bounds.H + 16}
	if n := countDiff(before, after, ring); n == 0 {
		t.Fatal("键盘聚焦后按钮周围没有像素变化")
	}
}

// TestMenuPanelUsesPaletteBackground 检查菜单面板背景使用 menu 角色。
func TestMenuPanelUsesPaletteBackground(t *testing.T) {
	palette := theme.ZaiDark()
	p := palette
	tt := ui.NewTester(func(c *ui.Context) {
		Menu(c, MenuOptions{
			Label:   "更多",
			Palette: &p,
			Items:   []MenuItem{{Label: "重命名"}},
		})
	}, 400, 300)
	tt.Frame()
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("打开菜单失败: %v", err)
	}
	tt.Frame()
	item, ok := tt.Access("重命名")
	if !ok {
		t.Fatal("菜单项未出现")
	}
	x := int(item.Bounds.X - 2)
	y := int(item.Bounds.Y + item.Bounds.H/2)
	r, g, b := pixelAt(tt.Image(), x, y)
	if !sameRGB(r, g, b, palette.MustColor(tokens.ColorMenu)) {
		t.Fatalf("菜单面板像素=(%d,%d,%d)，期望 %v", r, g, b, palette.MustColor(tokens.ColorMenu))
	}
}

// TestAccessibilityTreeCoversGalleryStates 检查辅助技术树暴露名称、角色与状态，
// 作为 Narrator/NVDA 动作矩阵的树层证据。
func TestAccessibilityTreeCoversGalleryStates(t *testing.T) {
	on := false
	selected := 0
	value := "Free"
	plan := "Free"
	tt := ui.NewTester(func(c *ui.Context) {
		Button(c, ButtonOptions{Label: "发送", Variant: ButtonPrimary})
		TextInput(c, new(string), InputOptions{Label: "搜索", Invalid: true})
		Toggle(c, &on, ToggleOptions{Label: "启用"})
		Tabs(c, &selected, []string{"概览", "设置"}, TabsOptions{})
		Select(c, &plan, []string{"Free", "Pro"}, SelectOptions{Label: "计划"})
		Menu(c, MenuOptions{Label: "更多", Items: []MenuItem{{Label: "重命名"}}})
		ui.Text(c, value)
	}, 520, 360)
	tt.Frame()

	if info, ok := tt.Access("发送"); !ok || info.Role != ui.RoleButton {
		t.Fatalf("按钮树: ok=%v role=%v", ok, info.Role)
	}
	if info, ok := tt.Access("搜索"); !ok || info.Role != ui.RoleTextField || !info.Invalid {
		t.Fatalf("输入框树: ok=%v role=%v invalid=%v", ok, info.Role, info.Invalid)
	}
	if err := tt.Click("启用"); err != nil {
		t.Fatalf("点击切换失败: %v", err)
	}
	tt.Frame()
	if info, ok := tt.Access("启用"); !ok || !info.Checked || !info.Focusable {
		t.Fatalf("切换树: ok=%v checked=%v focusable=%v", ok, info.Checked, info.Focusable)
	}
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("点击标签失败: %v", err)
	}
	tt.Frame()
	if info, ok := tt.Access("设置"); !ok || !info.Selected {
		t.Fatalf("标签树: ok=%v selected=%v", ok, info.Selected)
	}
	if info, ok := tt.Access("计划"); !ok || info.Value != "Free" {
		t.Fatalf("选择器树: ok=%v value=%q", ok, info.Value)
	}
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("打开菜单失败: %v", err)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleMenuItem, "重命名"); !ok {
		t.Fatal("菜单树缺少 menuitem")
	}
}

// TestThemedDialogPaintsPaletteBackground 检查对话框面板背景来自色板，
// 并保持 Esc 关闭语义。
func TestThemedDialogPaintsPaletteBackground(t *testing.T) {
	palette := theme.ZaiDark()
	open := true
	tt := ui.NewTester(func(c *ui.Context) {
		Dialog(c, DialogOptions{Open: &open, Title: "确认", Palette: &palette}, func() {
			ui.Text(c, "确认删除")
		})
	}, 480, 320)
	tt.Frame()

	info, ok := tt.AccessByRole(ui.RoleDialog, "")
	if !ok {
		t.Fatal("对话框未暴露 dialog 角色")
	}
	x := int(info.Bounds.X + info.Bounds.W/2)
	y := int(info.Bounds.Y + 2)
	r, g, b := pixelAt(tt.Image(), x, y)
	if !sameRGB(r, g, b, palette.MustColor(tokens.ColorBackground)) {
		t.Fatalf("对话框面板像素=(%d,%d,%d)，期望 %v", r, g, b, palette.MustColor(tokens.ColorBackground))
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if open {
		t.Fatal("Escape 未关闭色板对话框")
	}
}
