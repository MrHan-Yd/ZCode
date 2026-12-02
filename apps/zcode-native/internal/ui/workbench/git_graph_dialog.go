package workbench

import (
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func (v *View) gitGraphDialog(c *ui.Context, palette theme.Palette, key string) {
	state := v.gitState(key)
	width, height := c.Size()
	width -= 80
	height -= 160
	if width > 1000 {
		width = 1000
	}
	if height > 720 {
		height = 720
	}
	controls.Dialog(c, controls.DialogOptions{Open: &state.graphOpen, Title: "Git 提交图谱", Palette: &palette}, func() {
		ui.Column(c).Width(width).Height(height).Gap(float32(tokens.Space2)).Children(func() {
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				if gitButton(c, palette, "关闭", "关闭提交图谱", false) {
					state.graphOpen = false
				}
				ui.Column(c).Fill()
				if gitButton(c, palette, "刷新", "刷新提交图谱", v.deps.Git.View(key).Graph.Loading) {
					v.queryGitGraph(key)
				}
			})
			v.gitGraph(c, palette, key, v.deps.Git.View(key))
		})
	}).Background(palette.MustColor(tokens.ColorPopover))
}
