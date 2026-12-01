package controls

import (
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// InputOptions 描述文本输入的标签、状态与容器圆角层级。
type InputOptions struct {
	Label        string
	Placeholder  string
	ReadOnly     bool
	Invalid      bool
	AutoFocus    bool
	ParentRadius float64
	// Palette 非空时按语义色板绑定背景、文字与边框颜色。
	Palette *theme.Palette
}

// TextInput 构建带可访问名称与状态的文本输入。
func TextInput(c *ui.Context, value *string, opts InputOptions) ui.Element {
	el := ui.TextInput(c, value).
		Height(float32(tokens.ControlHeight8)).
		Radius(float32(tokens.ControlRadiusForParent(opts.ParentRadius))).
		FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize)))
	border := tokens.ColorInputBorder
	if opts.Invalid {
		border = tokens.ColorDestructive
	}
	el = applySurface(el, paletteFor(c, opts.Palette), tokens.ColorInput, tokens.ColorForeground, border)
	if opts.Label != "" {
		el = el.Label(opts.Label)
	}
	if opts.Placeholder != "" {
		el = el.Placeholder(opts.Placeholder)
	}
	if opts.AutoFocus {
		el = el.AutoFocus()
	}
	if opts.ReadOnly {
		el = el.ReadOnly(true)
	}
	if opts.Invalid {
		el = el.Invalid(true)
	}
	return el
}
