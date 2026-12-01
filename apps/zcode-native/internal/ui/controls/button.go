// Package controls 把 MyGo 基础控件封装为 ZCode 语义控件。
//
// 负责绑定设计 token（高度、圆角、字号）与可访问性名称/状态；
// 具体颜色由主题适配层提供，控件不写死色值。
package controls

import (
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ButtonVariant 是按钮的语义变体。
type ButtonVariant int

const (
	// ButtonPrimary 是主操作按钮。
	ButtonPrimary ButtonVariant = iota
	// ButtonSecondary 是次要操作按钮。
	ButtonSecondary
	// ButtonDestructive 是破坏性操作按钮。
	ButtonDestructive
)

// ButtonOptions 描述按钮的标签、状态与所在容器的圆角层级。
type ButtonOptions struct {
	// Label 是可见文本；纯图标按钮留空并设置 Name。
	Label string
	// Name 是纯图标按钮的可访问名称；为空时用 Label。
	Name string
	// Variant 决定按钮的语义变体。
	Variant ButtonVariant
	// Disabled 使按钮不可达、不可点击。
	Disabled bool
	// AccessDisabled 只告知辅助技术不可用，仍保持可聚焦。
	AccessDisabled bool
	// Loading 使按钮进入忙碌状态并阻止重复提交。
	Loading bool
	// Tooltip 是悬停说明，也作为可访问描述。
	Tooltip string
	// ParentRadius 是最近圆角父容器，用于推导控件圆角。
	ParentRadius float64
	// Palette 非空时按语义色板绑定背景与文字颜色。
	Palette *theme.Palette
}

// Button 构建按钮并返回本帧是否被点击。
func Button(c *ui.Context, opts ButtonOptions) bool {
	var el ui.Element
	switch opts.Variant {
	case ButtonPrimary:
		el = ui.PrimaryButton(c, opts.Label)
	default:
		el = ui.Button(c, opts.Label)
	}
	el = el.
		Height(float32(tokens.ControlHeight8)).
		Radius(float32(tokens.ControlRadiusForParent(opts.ParentRadius))).
		FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize)))
	bg, fg := buttonColors(opts.Variant)
	el = applySurface(el, paletteFor(c, opts.Palette), bg, fg, "")
	name := opts.Name
	if name == "" {
		name = opts.Label
	}
	if name != "" {
		el = el.Label(name)
	}
	if opts.Tooltip != "" {
		el = el.Tooltip(opts.Tooltip)
	}
	if opts.AccessDisabled {
		el = el.AccessDisabled(true)
	}
	if opts.Disabled || opts.Loading {
		el = el.Disabled(true)
	}
	if opts.Loading {
		el = el.Busy(true)
	}
	return el.Clicked()
}

func buttonColors(variant ButtonVariant) (tokens.ColorRole, tokens.ColorRole) {
	switch variant {
	case ButtonPrimary:
		return tokens.ColorPrimary, tokens.ColorPrimaryForeground
	case ButtonDestructive:
		return tokens.ColorDestructive, tokens.ColorDestructiveForeground
	default:
		return tokens.ColorSecondary, tokens.ColorForeground
	}
}
