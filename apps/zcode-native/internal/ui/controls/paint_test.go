package controls

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// TestThemedButtonPaintsPaletteBackground 检查色板不只写入可访问状态，
// 而是实际绘制到画布：按钮内部像素等于主题的 primary 背景色。
func TestThemedButtonPaintsPaletteBackground(t *testing.T) {
	for name, palette := range map[string]theme.Palette{
		"light": theme.ZaiLight(),
		"dark":  theme.ZaiDark(),
	} {
		p := palette
		tt := ui.NewTester(func(c *ui.Context) {
			Button(c, ButtonOptions{Label: "发送", Variant: ButtonPrimary, Palette: &p})
		}, 320, 200)
		tt.Frame()

		info, ok := tt.Access("发送")
		if !ok {
			t.Fatalf("%s: 主题按钮未暴露可访问节点", name)
		}
		// 取按钮顶部中间的像素，避开文字与圆角。
		x := int(info.Bounds.X + info.Bounds.W/2)
		y := int(info.Bounds.Y + 2)
		got := tt.Image().RGBAAt(x, y)
		want := p.MustColor(tokens.ColorPrimary)
		if got.R != want.R || got.G != want.G || got.B != want.B {
			t.Fatalf("%s: 按钮像素=%v，期望 primary 背景 %v", name, got, want)
		}
	}
}
