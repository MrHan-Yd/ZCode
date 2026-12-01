package ui

import (
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/ui/tokens"
)

// TitleBar 绘制可拖动标题栏，并为系统窗口控件让出空间。
// 仅用于隐藏系统标题栏的窗口（WindowOptions.TitleBarStyle = hidden）。
func TitleBar(c *ui.Context, title string) {
	bar := c.TitleBar()
	height := float32(bar.Height)
	if height < float32(tokens.ControlHeight8) {
		height = float32(tokens.ControlHeight8)
	}
	ui.Row(c).
		Height(height).
		PaddingStart(bar.Left).
		PaddingEnd(bar.Right).
		DragWindow().
		Children(func() {
			ui.Text(c, title).
				FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
				Bold()
		})
}
