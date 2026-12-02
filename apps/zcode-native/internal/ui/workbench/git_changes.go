package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func gitSourceLabel(source contracts.GitSourceID) string {
	switch source {
	case contracts.GitSourceStaged:
		return "已暂存"
	case contracts.GitSourceBranch:
		return "分支对比"
	case contracts.GitSourceLastTurn:
		return "上一轮"
	default:
		return "未暂存"
	}
}

func gitChangeLabel(file contracts.GitFileChange) string {
	if file.WorkspaceRelativePath != "" {
		return file.WorkspaceRelativePath
	}
	return file.RepoRelativePath
}

func gitFileViewKey(source contracts.GitSourceID, path string) string {
	return string(source) + "\x00" + contracts.NormalizePathKey(path)
}

func (v *View) gitChanges(c *ui.Context, palette theme.Palette, scope contracts.WorkspaceScope, view app.GitView) {
	key, state := scope.Key(), v.gitState(scope.Key())
	ui.Scroll(c).FillWidth().ScrollbarAxes(true, false).Children(func() {
		ui.Row(c).Gap(float32(tokens.Space1)).Children(func() {
			for _, source := range []contracts.GitSourceID{contracts.GitSourceUnstaged, contracts.GitSourceStaged, contracts.GitSourceBranch, contracts.GitSourceLastTurn} {
				label := fmt.Sprintf("%s %d", gitSourceLabel(source), len(view.Datasets[source].Changes))
				variant := controls.ButtonSecondary
				if source == view.Source {
					variant = controls.ButtonPrimary
				}
				if controls.Button(c, controls.ButtonOptions{Label: label, Name: "Git源 " + string(source), Variant: variant, ParentRadius: tokens.RadiusXL, Palette: &palette}) {
					v.deps.Git.SetSource(key, source)
					state.filesList = ui.ListState{}
				}
			}
		})
	})
	controls.TextInput(c, &state.search, controls.InputOptions{Label: "搜索 Git 文件", Placeholder: "搜索路径", ParentRadius: tokens.RadiusXL, Palette: &palette}).FillWidth()
	if !view.Source.Writable() {
		v.hint(c, palette, "只读数据源")
	}
	if view.Source == contracts.GitSourceLastTurn {
		v.hint(c, palette, "上一轮更改目前为空")
		return
	}
	var files []contracts.GitFileChange
	added, removed := 0, 0
	for _, file := range view.Datasets[view.Source].Changes {
		if state.search != "" && !strings.Contains(strings.ToLower(gitChangeLabel(file)), strings.ToLower(state.search)) {
			continue
		}
		files = append(files, file)
		added += file.Added
		removed += file.Removed
	}
	v.hint(c, palette, fmt.Sprintf("%d 个文件 · +%d −%d", len(files), added, removed))
	if len(files) == 0 {
		v.hint(c, palette, "当前数据源没有匹配的更改。")
		return
	}
	state.filesList.Key = func(index int) any { return gitFileViewKey(view.Source, files[index].Path) }
	ui.List(c, &state.filesList, len(files)).Fill().FillWidth().AlignItems(ui.Stretch).Rows(func(row ui.ListRow) {
		v.gitFileCard(row.Context, palette, scope, view, files[row.Index])
	})
}

func (v *View) gitFileCard(c *ui.Context, palette theme.Palette, scope contracts.WorkspaceScope, view app.GitView, file contracts.GitFileChange) {
	key, label := scope.Key(), gitChangeLabel(file)
	state, fileKey := v.gitState(key), gitFileViewKey(view.Source, file.Path)
	ui.Column(c).FillWidth().Padding(float32(tokens.Space2)).Gap(float32(tokens.Space1)).
		Radius(float32(tokens.RadiusXL)).Background(palette.MustColor(tokens.ColorCard)).Children(func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			ui.Text(c, file.StatusLabel()).FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
			ui.Text(c, label).Font("monospace").FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).TextColor(palette.MustColor(tokens.ColorForeground))
		})
		v.hint(c, palette, fmt.Sprintf("+%d −%d", file.Added, file.Removed))
		ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			expandLabel, expandName := "差异", "展开差异 "+label
			if state.expanded[fileKey] {
				expandLabel, expandName = "收起", "收起差异 "+label
			}
			if gitButton(c, palette, expandLabel, expandName, false) {
				state.expanded[fileKey] = !state.expanded[fileKey]
				if state.expanded[fileKey] {
					v.deps.Git.RequestDiff(key, view.Source, file.Path)
				}
			}
			if gitButton(c, palette, "复制路径", "复制路径 "+label, false) {
				v.state.conversation.copyText = file.Path
			}
			if gitButton(c, palette, "定位", "定位文件 "+label, v.deps.Preview == nil || file.Kind == "deleted") {
				v.openFilePreview(scope, file.Path, 0)
			}
		})
		ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			writeDisabled := view.Busy != "" || view.Loading || !view.Source.Writable()
			if view.Source == contracts.GitSourceStaged {
				if gitButton(c, palette, "取消暂存", "取消暂存 "+label, writeDisabled) {
					v.gitResult(key, v.deps.Git.Unstage(key, view.Source, file.Path))
				}
			} else {
				if gitButton(c, palette, "暂存", "暂存 "+label, writeDisabled) {
					v.gitResult(key, v.deps.Git.Stage(key, view.Source, file.Path))
				}
				// 原版只丢弃已跟踪文件的未暂存更改；不能把 staged 或新增文件交给 discard。
				discardDisabled := writeDisabled || view.Source != contracts.GitSourceUnstaged || file.IsUntracked || file.Kind == "added"
				if controls.Button(c, controls.ButtonOptions{Label: "丢弃", Name: "丢弃更改 " + label, Disabled: discardDisabled, Variant: controls.ButtonDestructive, ParentRadius: tokens.RadiusXL, Palette: &palette}) {
					v.gitResult(key, v.deps.Git.RequestDiscard(key, view.Source, file.Path))
					state.discardOpen = v.deps.Git.View(key).Discard != nil
					state.discardSubmitting = false
				}
			}
		})
		if state.expanded[fileKey] {
			v.deps.Git.RequestDiff(key, view.Source, file.Path)
			v.gitDiff(c, palette, key, view.Source, file)
		}
	})
}
