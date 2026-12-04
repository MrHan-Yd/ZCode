package controls

import (
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/ui/tokens"
)

// ToggleOptions 描述切换按钮的标签与状态。
type ToggleOptions struct {
	// Label 是可见且可访问的名称；纯图标切换留空并另设可访问名。
	Label          string
	Disabled       bool
	AccessDisabled bool
	ParentRadius   float64
}

// Toggle 构建保持按下状态的切换按钮。
func Toggle(c *ui.Context, on *bool, opts ToggleOptions) ui.Element {
	el := ui.Toggle(c, on, opts.Label).FontSize(float32(fontSize(c, tokens.UIFontBase))).
		Radius(float32(tokens.ControlRadiusForParent(opts.ParentRadius)))
	if opts.Disabled {
		el = el.Disabled(true)
	}
	if opts.AccessDisabled {
		el = el.AccessDisabled(true)
	}
	return el
}
