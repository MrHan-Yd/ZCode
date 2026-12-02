package workbench

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func gitDiffLineColors(line string) (tokens.ColorRole, tokens.ColorRole) {
	switch {
	case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
		return tokens.ColorDiffAdded, tokens.ColorDiffAddedForeground
	case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
		return tokens.ColorDiffRemoved, tokens.ColorDiffRemovedForeground
	case strings.HasPrefix(line, "@@"):
		return tokens.ColorAccent, tokens.ColorForegroundSubtle
	default:
		return tokens.ColorBackground, tokens.ColorForeground
	}
}

func (v *View) gitDiff(c *ui.Context, palette theme.Palette, key string, source contracts.GitSourceID, file contracts.GitFileChange) {
	diff := v.deps.Git.Diff(key, source, file.Path)
	label := gitChangeLabel(file)
	if diff.Loading {
		v.hint(c, palette, "正在读取差异…")
		return
	}
	if diff.Error != "" {
		v.hint(c, palette, diff.Error)
		if gitButton(c, palette, "重试差异", "重试差异 "+label, false) {
			v.deps.Git.RetryDiff(key, source, file.Path)
		}
		return
	}
	result := diff.Result
	if result.Availability == "" {
		v.hint(c, palette, "差异尚未取得。")
		return
	}
	ui.Row(c).FillWidth().Children(func() {
		if gitButton(c, palette, "复制差异", "复制差异 "+label, result.Patch == nil) {
			v.state.conversation.copyText = contracts.GitString(result.Patch)
		}
	})
	switch result.Availability {
	case "binary":
		v.hint(c, palette, "二进制文件：不提供文本差异。")
		return
	case "truncated":
		v.hint(c, palette, "差异内容已截断，不能显示完整更改。")
	case "unavailable":
		v.hint(c, palette, "当前文件差异不可用。")
		return
	}
	if summary := contracts.GitString(result.Summary); summary != "" {
		v.hint(c, palette, summary)
	}
	if result.Patch == nil {
		return
	}
	lines := strings.Split(strings.ReplaceAll(*result.Patch, "\r\n", "\n"), "\n")
	state, fileKey := v.gitState(key), gitFileViewKey(source, file.Path)
	list := state.diffLists[fileKey]
	if list == nil {
		list = &ui.ListState{}
		state.diffLists[fileKey] = list
	}
	// 差异是只读绘制列表，不复用可写编辑器；颜色按 unified patch 的行语义决定。
	ui.List(c, list, len(lines)).FillWidth().Height(180).AlignItems(ui.Stretch).Rows(func(row ui.ListRow) {
		line := lines[row.Index]
		background, foreground := gitDiffLineColors(line)
		ui.Row(row.Context).FillWidth().Padding(float32(tokens.Space1)).Background(palette.MustColor(background)).Children(func() {
			if line == "" {
				line = " "
			}
			ui.Text(row.Context, line).Font("monospace").FontSize(float32(tokens.CodeDefaultFontSize)).TextColor(palette.MustColor(foreground))
		})
	})
}
