package controls

import (
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/ui/tokens"
)

// TabsOptions 描述标签页的状态。
type TabsOptions struct {
	Disabled bool
}

// Tabs 构建一排标签页，selected 为选中索引。
func Tabs(c *ui.Context, selected *int, labels []string, opts TabsOptions) ui.Element {
	el := ui.Tabs(c, selected, labels...).
		FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize)))
	if opts.Disabled {
		el = el.Disabled(true)
	}
	return el
}
