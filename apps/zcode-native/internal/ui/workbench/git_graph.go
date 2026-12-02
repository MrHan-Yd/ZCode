package workbench

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

const gitGraphRowHeight float32 = 48
const gitGraphLaneWidth float32 = 18

func (v *View) gitGraphFilters(key string, now time.Time) contracts.GitGraphFilters {
	state, view := v.gitState(key), v.deps.Git.View(key)
	filters := contracts.GitGraphFilters{}
	if state.graphSearch != "" {
		mode := "literal"
		if state.graphRegex {
			mode = "regex"
		}
		filters.Search = &contracts.GitGraphSearch{Value: state.graphSearch, Mode: mode, CaseSensitive: state.graphCase}
	}
	for _, branch := range view.Graph.Options.Branches {
		if branch.Name == state.graphBranch {
			filters.BranchRef = branch.Ref
			break
		}
	}
	for _, author := range view.Graph.Options.Authors {
		if gitGraphAuthorLabel(author) == state.graphAuthor {
			value := author
			filters.Author = &value
			break
		}
	}
	duration := time.Duration(0)
	switch state.graphDate {
	case "24 小时":
		duration = 24 * time.Hour
	case "7 天":
		duration = 7 * 24 * time.Hour
	case "30 天":
		duration = 30 * 24 * time.Hour
	}
	if duration > 0 {
		from := now.Add(-duration).UnixMilli()
		filters.Date = &contracts.GitGraphDate{FromMs: &from}
	}
	return filters
}

func gitGraphAuthorLabel(author contracts.GitGraphAuthor) string {
	if author.Email == "" {
		return author.Name
	}
	return author.Name + " <" + author.Email + ">"
}

func (v *View) queryGitGraph(key string) {
	state := v.gitState(key)
	state.graphList, state.graphSelected = ui.ListState{}, -1
	v.deps.Git.QueryGraph(key, v.gitGraphFilters(key, time.Now()))
}

func (v *View) gitGraphToolbar(c *ui.Context, palette theme.Palette, key string, view app.GitView) {
	state := v.gitState(key)
	branches, authors := []string{"全部分支"}, []string{"全部作者"}
	for _, branch := range view.Graph.Options.Branches {
		branches = append(branches, branch.Name)
	}
	for _, author := range view.Graph.Options.Authors {
		authors = append(authors, gitGraphAuthorLabel(author))
	}
	ui.Scroll(c).FillWidth().Height(float32(tokens.ControlHeight8+tokens.Space2)).ScrollbarAxes(true, false).Label("Git 图谱过滤栏").Children(func() {
		ui.Row(c).Width(720).Gap(float32(tokens.Space1)).Children(func() {
			controls.TextInput(c, &state.graphSearch, controls.InputOptions{Label: "搜索 Git 历史", Placeholder: "搜索历史", ParentRadius: tokens.RadiusXL, Palette: &palette}).Width(140)
			controls.Toggle(c, &state.graphRegex, controls.ToggleOptions{Label: ".*", ParentRadius: tokens.RadiusXL}).Width(32).Label("正则搜索")
			controls.Toggle(c, &state.graphCase, controls.ToggleOptions{Label: "Aa", ParentRadius: tokens.RadiusXL}).Width(32).Label("区分大小写")
			controls.Select(c, &state.graphBranch, branches, controls.SelectOptions{Label: "Git 历史分支", ParentRadius: tokens.RadiusXL, Palette: &palette}).Width(120)
			controls.Select(c, &state.graphAuthor, authors, controls.SelectOptions{Label: "Git 历史作者", ParentRadius: tokens.RadiusXL, Palette: &palette}).Width(160)
			controls.Select(c, &state.graphDate, []string{"全部时间", "24 小时", "7 天", "30 天"}, controls.SelectOptions{Label: "Git 历史日期", ParentRadius: tokens.RadiusXL, Palette: &palette}).Width(100)
			if gitButton(c, palette, "应用", "应用图谱过滤", view.Busy != "") {
				v.queryGitGraph(key)
			}
		})
	})
}

func (v *View) gitGraph(c *ui.Context, palette theme.Palette, key string, view app.GitView) {
	state := v.gitState(key)
	v.gitGraphToolbar(c, palette, key, view)
	if view.Graph.Error != "" {
		v.hint(c, palette, view.Graph.Error)
	}
	if view.Graph.Loading {
		v.hint(c, palette, "正在读取提交图谱…")
	}
	if len(view.Graph.Commits) == 0 && !view.Graph.Loading {
		v.hint(c, palette, "当前查询没有提交。")
	}
	rows := contracts.BuildGitGraphRows(view.Graph.Commits)
	laneCount := 1
	state.graphSelected = -1
	for index, row := range rows {
		if row.LaneCount > laneCount {
			laneCount = row.LaneCount
		}
		if row.Commit.Hash == view.Graph.SelectedHash {
			state.graphSelected = index
		}
	}
	state.graphList.Key = func(index int) any { return rows[index].Commit.Hash }
	state.graphList.Label = func(index int) string { return rows[index].Commit.Subject }
	state.graphList.Selected = &state.graphSelected
	list := ui.List(c, &state.graphList, len(rows)).Height(320).FillWidth().AlignItems(ui.Stretch).Rows(func(listRow ui.ListRow) {
		v.gitGraphRow(listRow.Context, palette, key, rows[listRow.Index], laneCount, listRow.Selected())
	})
	if list.Changed() && state.graphSelected >= 0 && state.graphSelected < len(rows) {
		v.gitResult(key, v.deps.Git.SelectCommit(key, rows[state.graphSelected].Commit.Hash))
	}
	if view.Graph.HasMore && gitButton(c, palette, "加载更多", "加载更多提交", view.Graph.Loading || view.Busy != "") {
		v.deps.Git.MoreGraph(key)
	}
	for _, commit := range view.Graph.Commits {
		if commit.Hash == view.Graph.SelectedHash {
			v.gitCommitMetadata(c, palette, commit)
			break
		}
	}
}

func (v *View) gitGraphRow(c *ui.Context, palette theme.Palette, key string, row contracts.GitGraphRow, laneCount int, selected bool) {
	background := tokens.ColorBackground
	if selected {
		background = tokens.ColorCardSelected
	}
	ui.Row(c).FillWidth().Height(gitGraphRowHeight).Gap(float32(tokens.Space1)).Background(palette.MustColor(background)).Label("查看提交 " + row.Commit.Hash).Children(func() {
		ui.Box(c).Width(float32(laneCount)*gitGraphLaneWidth + 8).Height(gitGraphRowHeight).Draw(func(p *ui.Painter, rect ui.Rect) { drawGitGraphLane(p, rect, palette, row) })
		ui.Column(c).Fill().Gap(float32(tokens.Space1)).Children(func() {
			ui.Text(c, row.Commit.Subject).FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).TextColor(palette.MustColor(tokens.ColorForeground))
			var refs []string
			for _, ref := range row.Commit.Refs {
				refs = append(refs, ref.Name)
			}
			meta := row.Commit.Hash
			if len(meta) > 8 {
				meta = meta[:8]
			}
			if len(refs) > 0 {
				meta += " · " + strings.Join(refs, ", ")
			}
			v.hint(c, palette, meta)
		})
	}).OnClick(func() { v.gitResult(key, v.deps.Git.SelectCommit(key, row.Commit.Hash)) })
}

func drawGitGraphLane(p *ui.Painter, rect ui.Rect, palette theme.Palette, row contracts.GitGraphRow) {
	x := func(lane int) float32 { return rect.X + 8 + float32(lane)*gitGraphLaneWidth }
	middle := rect.Y + rect.H/2
	for _, edge := range row.Edges {
		color := palette.MustColor(tokens.ColorForegroundSubtle)
		start := rect.Y
		if edge.From == row.Lane {
			start = middle
		}
		p.Line(x(edge.From), start, x(edge.From), middle, 1.5, color)
		p.Line(x(edge.From), middle, x(edge.To), rect.Y+rect.H, 1.5, color)
	}
	// 节点和父边都来自 BuildGitGraphRows；未加载父节点仍延伸到行底部，绝不伪造历史。
	p.Fill(ui.Rect{X: x(row.Lane) - 4, Y: middle - 4, W: 8, H: 8}, palette.MustColor(tokens.ColorBrand), 4)
}

func (v *View) gitCommitMetadata(c *ui.Context, palette theme.Palette, commit contracts.GitGraphCommit) {
	ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Padding(float32(tokens.Space2)).Background(palette.MustColor(tokens.ColorSurface)).Children(func() {
		ui.Text(c, commit.Subject).FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).Bold().TextColor(palette.MustColor(tokens.ColorForeground))
		v.hint(c, palette, "提交："+commit.Hash)
		v.hint(c, palette, "父提交："+strings.Join(commit.Parents, ", "))
		v.hint(c, palette, "作者："+contracts.GitString(commit.AuthorName)+" "+contracts.GitString(commit.AuthorEmail))
		if commit.AuthoredAtMs != nil {
			v.hint(c, palette, "时间："+time.UnixMilli(*commit.AuthoredAtMs).Format("2006-01-02 15:04:05"))
		}
		for _, ref := range commit.Refs {
			v.hint(c, palette, fmt.Sprintf("%s：%s", ref.Kind, ref.Name))
		}
		if gitButton(c, palette, "复制 hash", "复制提交 hash", false) {
			v.state.conversation.copyText = commit.Hash
		}
	})
}
