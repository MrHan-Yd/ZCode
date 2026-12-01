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
	// MinLines/MaxLines 让多行输入按内容自动高度；MaxLines 为 0 时用固定高度。
	MinLines int
	MaxLines int
	// OnPaste 在粘贴前决定是否接受文本；true 表示已处理/拒绝。
	OnPaste func(text string) bool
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

// TextArea 构建多行文本输入，复用 TextInput 的标签、占位、状态与色板。
func TextArea(c *ui.Context, value *ui.TextBuffer, opts InputOptions) ui.Element {
	el := ui.TextAreaBuffer(c, value).
		FillWidth().
		Radius(float32(tokens.ControlRadiusForParent(opts.ParentRadius))).
		FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize)))
	border := tokens.ColorInputBorder
	if opts.Invalid {
		border = tokens.ColorDestructive
	}
	el = applySurface(el, paletteFor(c, opts.Palette), tokens.ColorInput, tokens.ColorForeground, border)
	if opts.MaxLines > 0 {
		el = el.Lines(opts.MinLines, opts.MaxLines)
	}
	if opts.OnPaste != nil {
		el = el.OnPaste(opts.OnPaste)
	}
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
