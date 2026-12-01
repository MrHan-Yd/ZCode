package controls

import (
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// paletteFor 返回按当前桌面偏好适配后的色板；未提供色板时返回 nil。
func paletteFor(c *ui.Context, palette *theme.Palette) *theme.Palette {
	if palette == nil {
		return nil
	}
	adapted := palette.Adapt(c.Preferences().HighContrast)
	return &adapted
}

// applySurface 在提供主题时给元素绑定背景、文本与边框颜色。
// 空的角色表示不设置该属性。
func applySurface(el ui.Element, palette *theme.Palette, bg, fg, border tokens.ColorRole) ui.Element {
	if palette == nil {
		return el
	}
	if c, ok := palette.Color(bg); ok {
		el = el.Background(c)
	}
	if fg != "" {
		if c, ok := palette.Color(fg); ok {
			el = el.TextColor(c)
		}
	}
	if border != "" {
		if c, ok := palette.Color(border); ok {
			el = el.Border(1, c)
		}
	}
	return el
}
