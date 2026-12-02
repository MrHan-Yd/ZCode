package workbench

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND21 左侧文件视图：搜索、刷新、外部打开与固定行高虚拟列表。
// 数据由 app.FileTreeController 持有；视图只读快照并按点击触发加载/展开。

type filesViewState struct {
	// files 为 true 时侧栏显示文件树，否则显示任务列表。
	files         bool
	search        string
	appliedQuery  string
	list          ui.ListState
	selectedIndex int
	editors       []contracts.EditorInfo
	editorsLoaded bool
	editorsErr    string
	actionMessage string
	actionFailed  bool
}

func (v *View) sidebarModeToggle(c *ui.Context, palette theme.Palette) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		if controls.Button(c, controls.ButtonOptions{
			Label: "任务", Name: "切换到任务列表",
			Variant:      buttonVariant(v.state.files.files, false),
			ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			if v.state.files.files && v.deps.Files != nil {
				if scope, ok := v.deps.Workspaces.ActiveScope(); ok {
					v.deps.Files.Suspend(scope.Key())
				}
			}
			v.state.files.files = false
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "文件", Name: "切换到文件列表",
			Variant:      buttonVariant(v.state.files.files, true),
			ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.state.files.files = true
		}
	})
}

func buttonVariant(active, value bool) controls.ButtonVariant {
	if active == value {
		return controls.ButtonPrimary
	}
	return controls.ButtonSecondary
}

func (v *View) fileTreePanel(c *ui.Context, palette theme.Palette) {
	if v.deps.Files == nil {
		v.hint(c, palette, "文件浏览未接线。")
		return
	}
	scope, ok := v.deps.Workspaces.ActiveScope()
	if !ok {
		v.hint(c, palette, "打开一个工作区查看文件。")
		return
	}
	key := scope.Key()
	if !v.deps.Files.Open(scope) {
		v.hint(c, palette, "文件数据面不可用。")
		return
	}
	view := v.deps.Files.View(key)
	v.fileTreeGitControls(c, palette, key, view)
	if v.state.files.search != view.SearchQuery {
		v.deps.Files.Search(key, v.state.files.search)
	}
	controls.TextInput(c, &v.state.files.search, controls.InputOptions{
		Label: "搜索文件", Placeholder: "按路径搜索工作区文件",
		ParentRadius: tokens.RadiusLG, Palette: &palette,
	})
	ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		if controls.Button(c, controls.ButtonOptions{
			Label: "刷新", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.deps.Files.Refresh(key)
			v.deps.Files.RefreshSearch(key)
		}
		selected := view.Selected
		if selected == "" {
			selected = scope.WorkspacePath
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "资源管理器", Tooltip: "在系统文件管理器中打开",
			ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.revealFile(selected)
		}
	})
	v.fileEditorButtons(c, palette, scope, selectedPath(view, scope))
	if v.state.files.actionMessage != "" {
		if v.state.files.actionFailed {
			v.hint(c, palette, "操作失败："+v.state.files.actionMessage)
		} else {
			v.hint(c, palette, v.state.files.actionMessage)
		}
	}
	rows := view.Rows
	if strings.TrimSpace(view.SearchQuery) != "" {
		rows = view.SearchRows
		v.fileSearchStatus(c, palette, key, view)
	}
	if len(rows) == 0 {
		v.fileTreeEmpty(c, palette, view)
		return
	}
	v.state.files.selectedIndex = rowIndex(rows, view.Selected)
	v.state.files.list.Key = func(index int) any { return rows[index].Path }
	v.state.files.list.Selected = &v.state.files.selectedIndex
	list := ui.List(c, &v.state.files.list, len(rows)).
		FillWidth().AlignItems(ui.Stretch).Fill()
	list.Rows(func(row ui.ListRow) { v.fileTreeRow(c, palette, row, rows, scope) })
	if list.Submitted() && v.state.files.selectedIndex >= 0 &&
		v.state.files.selectedIndex < len(rows) {
		v.activateFileRow(scope, rows[v.state.files.selectedIndex])
	}
}

func (v *View) fileTreeRow(c *ui.Context, palette theme.Palette, row ui.ListRow,
	rows []contracts.FileTreeRow, scope contracts.WorkspaceScope) {
	item := rows[row.Index]
	background := palette.MustColor(tokens.ColorBackground)
	switch {
	case row.Selected():
		background = palette.MustColor(tokens.ColorCardSelected)
	case row.Hovered():
		background = palette.MustColor(tokens.ColorSurfaceHover)
	}
	element := ui.Row(row.Context).FillWidth().
		Padding(float32(tokens.Space1)).
		Gap(float32(tokens.Space1)).
		Background(background)
	element.Children(func() {
		if item.Depth > 0 {
			ui.Column(row.Context).Width(float32(item.Depth * 12))
		}
		glyph := "·"
		if item.IsDirectory() {
			glyph = "▸"
			if item.Expanded {
				glyph = "▾"
			}
		}
		ui.Text(row.Context, glyph).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		label := item.Name
		if item.Loading {
			label += " …"
		}
		ui.Text(row.Context, label).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground))
		v.fileTreeGitBadge(row.Context, palette, item)
		if item.Error != "" {
			ui.Text(row.Context, "加载失败").
				FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorDestructive)).
				Tooltip(item.Error)
		}
	})
	key := scope.Key()
	element.OnClick(func() {
		if item.Deleted {
			return
		}
		_ = v.deps.Files.Select(key, item.Path)
		if item.IsDirectory() {
			v.toggleFileDirectory(key, item)
			return
		}
		v.openFilePreview(scope, item.Path, 0)
	})
}

func (v *View) toggleFileDirectory(key string, item contracts.FileTreeRow) {
	if item.Expanded {
		paths := append([]string{item.Path}, item.CompactedPaths...)
		v.deps.Files.Collapse(key, paths...)
		return
	}
	v.deps.Files.Expand(key, item.Path)
}

func (v *View) activateFileRow(scope contracts.WorkspaceScope, item contracts.FileTreeRow) {
	if item.Deleted {
		return
	}
	_ = v.deps.Files.Select(scope.Key(), item.Path)
	if item.IsDirectory() {
		v.toggleFileDirectory(scope.Key(), item)
		return
	}
	v.openFilePreview(scope, item.Path, 0)
}

func (v *View) fileTreeEmpty(c *ui.Context, palette theme.Palette, view contracts.FileTreeView) {
	switch {
	case view.Searching:
		v.hint(c, palette, "正在搜索工作区文件…")
	case view.SearchError != "":
		v.hint(c, palette, "搜索失败："+view.SearchError)
	case strings.TrimSpace(view.SearchQuery) != "":
		v.hint(c, palette, "没有匹配的文件。")
	case view.RootLoading:
		v.hint(c, palette, "正在加载文件…")
	case view.RootError != "":
		v.hint(c, palette, "读取目录失败："+view.RootError)
	default:
		v.hint(c, palette, "工作区没有文件。")
	}
}

func (v *View) fileSearchStatus(c *ui.Context, palette theme.Palette, key string, view contracts.FileTreeView) {
	switch {
	case view.Searching:
		v.hint(c, palette, "正在搜索…")
	case view.SearchError != "":
		ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			v.hint(c, palette, "搜索失败："+view.SearchError)
			ui.Column(c).Fill()
			if controls.Button(c, controls.ButtonOptions{
				Label: "重试", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.deps.Files.RefreshSearch(key)
			}
		})
	case len(view.SearchRows) > 0:
		v.hint(c, palette, fmt.Sprintf("%d 个匹配", len(view.SearchRows)))
	}
}

func (v *View) fileEditorButtons(c *ui.Context, palette theme.Palette,
	scope contracts.WorkspaceScope, path string) {
	if v.deps.Preview == nil {
		return
	}
	v.ensureEditors()
	if v.state.files.editorsErr != "" {
		v.hint(c, palette, "编辑器探测失败："+v.state.files.editorsErr)
		return
	}
	editors := make([]contracts.EditorInfo, 0, len(v.state.files.editors))
	for _, editor := range v.state.files.editors {
		if !editor.IsFileManager {
			editors = append(editors, editor)
		}
	}
	if len(editors) == 0 {
		if v.state.files.editorsLoaded {
			v.hint(c, palette, "未检测到外部编辑器。")
		}
		return
	}
	if strings.TrimSpace(path) == "" {
		return
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		for _, editor := range editors {
			editorID := editor.ID
			if controls.Button(c, controls.ButtonOptions{
				Label: "用 " + editor.Name + " 打开", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.openInEditor(editorID, path)
			}
		}
	})
}

func (v *View) ensureEditors() {
	if v.deps.Preview == nil || v.state.files.editorsLoaded {
		return
	}
	v.state.files.editorsLoaded = true
	go func() {
		editors, err := v.deps.Preview.Editors(context.Background())
		if err != nil {
			v.state.files.editorsErr = err.Error()
		} else {
			v.state.files.editors = editors
		}
		v.redraw()
	}()
}

func (v *View) openInEditor(editorID, path string) {
	if v.deps.Preview == nil || strings.TrimSpace(path) == "" {
		return
	}
	go func() {
		if err := v.deps.Preview.OpenInEditor(context.Background(), editorID, path); err != nil {
			v.state.files.actionMessage = err.Error()
			v.state.files.actionFailed = true
		} else {
			v.state.files.actionMessage = ""
			v.state.files.actionFailed = false
		}
		v.redraw()
	}()
}

func (v *View) revealFile(path string) {
	if v.deps.Preview == nil || strings.TrimSpace(path) == "" {
		return
	}
	go func() {
		if err := v.deps.Preview.RevealInFileSystem(context.Background(), path); err != nil {
			v.state.files.actionMessage = err.Error()
			v.state.files.actionFailed = true
		} else {
			v.state.files.actionMessage = ""
			v.state.files.actionFailed = false
		}
		v.redraw()
	}()
}

func (v *View) openFilePreview(scope contracts.WorkspaceScope, path string, line int) {
	normalized := contracts.NormalizePathKey(path)
	if normalized == "" {
		return
	}
	if v.deps.Preview == nil || v.deps.Layout == nil {
		v.state.files.actionMessage = "预览未接线"
		v.state.files.actionFailed = true
		return
	}
	// ND24：按路径保留 source 判别（file/image/media/pdf/pptx），同一路径复用原 tab id。
	sourceType := contracts.InferPreviewSourceType(normalized)
	v.deps.Preview.OpenSource(scope, sourceType, normalized, line)
	workspaceKey := scope.Key()
	tab := contracts.SidePaneTab{
		ID:           "code-viewer:" + workspaceKey + ":" + normalized,
		Type:         contracts.SidePaneCodeViewer,
		WorkspaceKey: workspaceKey,
		Title:        contracts.PathLeaf(normalized),
		SourcePath:   normalized,
		SourceType:   sourceType,
		LineAnchor:   line,
	}
	if task, ok := v.deps.Workspaces.ActiveTask(workspaceKey); ok {
		tab.OwnerTaskID = task.TaskID
	}
	v.deps.Layout.OpenSidePaneTab(workspaceKey, tab)
}

func rowIndex(rows []contracts.FileTreeRow, path string) int {
	normalized := contracts.NormalizePathKey(path)
	for index, row := range rows {
		if contracts.NormalizePathKey(row.Path) == normalized {
			return index
		}
	}
	return -1
}

func selectedPath(view contracts.FileTreeView, scope contracts.WorkspaceScope) string {
	if strings.TrimSpace(view.Selected) != "" {
		return view.Selected
	}
	return scope.WorkspacePath
}
