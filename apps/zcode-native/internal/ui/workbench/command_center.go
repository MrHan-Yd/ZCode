package workbench

import (
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// scopeTabs 是命令中心的分区顺序。
var scopeTabs = []contracts.SearchScope{
	contracts.SearchScopeAll,
	contracts.SearchScopeCommands,
	contracts.SearchScopeConversations,
	contracts.SearchScopeFiles,
}

func (v *View) openCenter() {
	if v.deps.Center == nil {
		return
	}
	v.state.centerOpen = true
	v.state.centerQuery = ""
	v.state.centerSelection = 0
	v.state.centerList = ui.ListState{}
	v.state.expanded = map[string]bool{}
	v.state.manualScope = contracts.SearchScopeAll
	v.deps.Center.SetScope(contracts.SearchScopeAll)
}

func (v *View) closeCenter() {
	v.state.centerOpen = false
	v.state.centerQuery = ""
	v.state.centerSelection = 0
	v.state.centerList = ui.ListState{}
	v.state.expanded = map[string]bool{}
	v.state.manualScope = contracts.SearchScopeAll
	if v.deps.Center != nil {
		v.deps.Center.SetScope(contracts.SearchScopeAll)
	}
}

func (v *View) commandCenter(c *ui.Context, palette theme.Palette) {
	if v.deps.Center == nil {
		return
	}
	controls.Dialog(c, controls.DialogOptions{
		Open: &v.state.centerOpen, Title: "命令中心", Palette: &palette,
	}, func() {
		input := controls.TextInput(c, &v.state.centerQuery, controls.InputOptions{
			Label:        "搜索命令、会话或文件",
			Placeholder:  "> 命令   # 会话   @ 文件",
			AutoFocus:    true,
			ParentRadius: tokens.RadiusLG,
			Palette:      &palette,
		})
		if input.Changed() {
			v.state.centerSelection = 0
		}

		index := scopeIndex(v.state.manualScope)
		tabsEl := controls.Tabs(c, &index, []string{"全部", "命令", "会话", "文件"}, controls.TabsOptions{})
		if tabsEl.Changed() {
			v.applyScope(scopeAt(index))
		}

		view := v.deps.Center.View(v.state.centerQuery)
		rows := BuildCommandRows(view, v.state.expanded)
		if len(rows) == 0 {
			if !view.HasQuery {
				v.renderHistory(c, palette)
			} else if !view.TaskLoading && !view.FileLoading {
				v.hint(c, palette, "没有相关结果")
			}
			return
		}
		v.renderRows(c, palette, rows)
		if input.Submitted() {
			v.executeRow(rows, v.state.centerSelection)
		}
	})
	if !v.state.centerOpen {
		v.closeCenter()
	}
}

func (v *View) applyScope(scope contracts.SearchScope) {
	v.state.manualScope = scope
	if v.deps.Center != nil {
		v.deps.Center.SetScope(scope)
	}
	if resolved := contracts.ResolveQueryScope(v.state.centerQuery); resolved.Explicit {
		v.state.centerQuery = resolved.Query
	}
	v.state.centerSelection = 0
	v.state.centerList = ui.ListState{}
}

func (v *View) renderRows(c *ui.Context, palette theme.Palette, rows []Row) {
	v.state.centerList.Key = func(index int) any { return rowKey(rows[index]) }
	v.state.centerList.Label = func(index int) string { return rows[index].Label }
	v.state.centerList.Selected = &v.state.centerSelection

	list := ui.List(c, &v.state.centerList, len(rows)).
		Height(320).
		Width(600).
		Rows(func(r ui.ListRow) {
			row := rows[r.Index]
			background := palette.MustColor(tokens.ColorBackground)
			switch {
			case r.Selected():
				background = palette.MustColor(tokens.ColorCardSelected)
			case r.Hovered():
				background = palette.MustColor(tokens.ColorSurfaceHover)
			}
			rowContext := r.Context
			element := ui.Row(rowContext).FillWidth().
				Padding(float32(tokens.Space2)).
				Gap(float32(tokens.Space2)).
				Background(background)
			element.Children(func() {
				switch row.Kind {
				case RowHeader:
					v.sectionTitle(rowContext, palette, row.Label)
				case RowMore:
					ui.Text(rowContext, row.Label).
						TextColor(palette.MustColor(tokens.ColorBrand))
				default:
					label := row.Label
					if row.Detail != "" {
						label += "  " + row.Detail
					}
					ui.Text(rowContext, label).
						FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
						TextColor(palette.MustColor(tokens.ColorForeground))
					if row.Disabled {
						ui.Text(rowContext, "不可用").
							FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
							TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
					}
				}
			})
			if row.Kind != RowHeader && !row.Disabled {
				index := r.Index
				element.OnClick(func() { v.executeRow(rows, index) })
			}
		})
	if list.Submitted() {
		v.executeRow(rows, v.state.centerSelection)
	}
}

func (v *View) renderHistory(c *ui.Context, palette theme.Palette) {
	entries := v.deps.Center.History()
	if len(entries) == 0 {
		v.hint(c, palette, "输入关键词搜索命令、会话与文件")
		return
	}
	v.sectionTitle(c, palette, "最近搜索")
	limit := min(len(entries), 6)
	for _, entry := range entries[:limit] {
		if controls.Button(c, controls.ButtonOptions{
			Label: entry.Query, Tooltip: string(entry.Scope), ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.applyHistory(entry)
		}
	}
	if len(entries) > 6 {
		if controls.Button(c, controls.ButtonOptions{
			Label: "清空历史", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.deps.Center.ClearHistory()
		}
	}
}

func (v *View) applyHistory(entry contracts.SearchHistoryEntry) {
	v.state.manualScope = entry.Scope
	v.deps.Center.SetScope(entry.Scope)
	v.state.centerQuery = contracts.PrefixForScope(entry.Scope) + entry.Query
	v.state.centerSelection = 0
	v.state.centerList = ui.ListState{}
}

func (v *View) executeRow(rows []Row, index int) {
	if index < 0 || index >= len(rows) {
		return
	}
	row := rows[index]
	if row.Disabled {
		return
	}
	switch row.Kind {
	case RowMore:
		v.state.expanded[row.Section] = true
		v.state.centerSelection = 0
		v.state.centerList = ui.ListState{}
	case RowCommand:
		v.runCommand(row.CommandID)
	case RowTask:
		if err := v.deps.Navigation.VisitTask(row.Task.Address()); err == nil {
			v.rememberSearch()
			v.closeCenter()
		}
	case RowFile:
		v.state.previewPath = row.File.Path
		v.rememberSearch()
		v.closeCenter()
	}
}

func (v *View) runCommand(id string) {
	switch id {
	case "open-workspace":
		v.pickFolder()
	case "toggle-archived":
		v.state.archived = !v.state.archived
	case "navigate-back":
		if v.deps.Navigation != nil {
			_, _ = v.deps.Navigation.Back()
		}
	case "navigate-forward":
		if v.deps.Navigation != nil {
			_, _ = v.deps.Navigation.Forward()
		}
	default:
		return
	}
	v.closeCenter()
}

func (v *View) rememberSearch() {
	if v.deps.Center == nil || v.state.centerQuery == "" {
		return
	}
	v.deps.Center.RememberSearch(v.state.centerQuery)
}

func rowKey(row Row) string {
	return string(row.Kind) + "\x00" + row.Section + "\x00" + row.Label
}

func scopeIndex(scope contracts.SearchScope) int {
	for index, candidate := range scopeTabs {
		if candidate == scope {
			return index
		}
	}
	return 0
}

func scopeAt(index int) contracts.SearchScope {
	if index < 0 || index >= len(scopeTabs) {
		return contracts.SearchScopeAll
	}
	return scopeTabs[index]
}
