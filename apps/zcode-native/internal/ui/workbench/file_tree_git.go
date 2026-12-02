package workbench

import (
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func (v *View) fileTreeGitControls(c *ui.Context, palette theme.Palette, key string, view contracts.FileTreeView) {
	if view.GitError != "" {
		v.hint(c, palette, "Git 变更读取失败："+view.GitError)
	}
	if view.GitLoading {
		v.hint(c, palette, "正在刷新 Git 变更…")
	}
	if !view.GitAvailable {
		return
	}
	onlyChanged := view.OnlyChanged
	before := onlyChanged
	controls.Toggle(c, &onlyChanged, controls.ToggleOptions{Label: "仅看变更", Disabled: view.GitLoading, ParentRadius: tokens.RadiusLG})
	if before != onlyChanged {
		v.deps.Files.SetOnlyChanged(key, onlyChanged)
	}
}

func (v *View) fileTreeGitBadge(c *ui.Context, palette theme.Palette, row contracts.FileTreeRow) {
	if row.GitStatus == "" {
		return
	}
	color := tokens.ColorWarning
	if row.GitStatus == "A" || row.GitStatus == "U" {
		color = tokens.ColorDiffAddedForeground
	}
	if row.GitStatus == "D" {
		color = tokens.ColorDiffRemovedForeground
	}
	if row.GitStatus == "!" {
		color = tokens.ColorDestructive
	}
	ui.Text(c, row.GitStatus).FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).TextColor(palette.MustColor(color))
	if row.Deleted {
		v.hint(c, palette, "已删除")
	}
}
