package controls

import (
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// SelectOptions 描述下拉选择的标签、状态与容器圆角层级。
type SelectOptions struct {
	Label        string
	Disabled     bool
	ParentRadius float64
	// Palette 非空时按语义色板绑定背景、文字与边框颜色。
	Palette *theme.Palette
}

// Select 构建选择一项字符串的下拉选择。
func Select(c *ui.Context, selected *string, options []string, opts SelectOptions) ui.Element {
	el := ui.Select(c, selected, options).
		Height(float32(tokens.ControlHeight8)).
		Radius(float32(tokens.ControlRadiusForParent(opts.ParentRadius))).
		FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize)))
	el = applySurface(el, paletteFor(c, opts.Palette), tokens.ColorInput, tokens.ColorForeground, tokens.ColorInputBorder)
	if opts.Label != "" {
		el = el.Label(opts.Label)
	}
	if opts.Disabled {
		el = el.Disabled(true)
	}
	return el
}
