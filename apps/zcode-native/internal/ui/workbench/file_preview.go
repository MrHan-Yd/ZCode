package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND21 只读代码预览：面包屑、行号 gutter、行选区与代码评论。
// 预览内容来自 app.FilePreviewController；评论通过草稿引用加入聊天，不直接发送。

type previewViewState struct {
	lists         map[string]*ui.ListState
	comment       *ui.TextBuffer
	commentTab    string
	commentError  string
	anchorApplied map[string]int
	notice        string
}

func newPreviewViewState() previewViewState {
	return previewViewState{
		lists:         map[string]*ui.ListState{},
		anchorApplied: map[string]int{},
	}
}

func (v *View) previewList(tabID string) *ui.ListState {
	if v.state.preview.lists == nil {
		v.state.preview.lists = map[string]*ui.ListState{}
	}
	list := v.state.preview.lists[tabID]
	if list == nil {
		list = &ui.ListState{}
		v.state.preview.lists[tabID] = list
	}
	return list
}

func (v *View) filePreviewPanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab) {
	if v.deps.Preview == nil {
		v.hint(c, palette, "代码预览未接线。")
		return
	}
	scope, ok := v.scopeForKey(tab.WorkspaceKey)
	if !ok {
		v.hint(c, palette, "找不到该文件的 workspace。")
		return
	}
	view := v.deps.Preview.View(scope.Key(), tab.SourcePath)
	if view.Path == "" && view.Error == "" && !view.Loading {
		// 布局恢复出的标签没有预览状态：按来源路径重新打开一次。
		v.deps.Preview.Open(scope, tab.SourcePath, tab.LineAnchor)
		view = v.deps.Preview.View(scope.Key(), tab.SourcePath)
	}
	ui.Column(c).Fill().FillWidth().Gap(float32(tokens.Space2)).
		Padding(float32(tokens.Space2)).Children(func() {
		v.previewHeader(c, palette, tab, scope, view)
		if view.Loading && !view.Loaded {
			v.hint(c, palette, "正在读取文件…")
			return
		}
		if view.Error != "" {
			v.hint(c, palette, "读取失败："+view.Error)
			if controls.Button(c, controls.ButtonOptions{
				Label: "重试", ParentRadius: tokens.RadiusMD, Palette: &palette,
			}) {
				v.deps.Preview.Reload(scope.Key(), tab.SourcePath)
			}
			return
		}
		if view.Slice.IsBinary {
			v.hint(c, palette, "二进制文件不支持文本预览。")
			return
		}
		if view.Slice.Truncated {
			v.hint(c, palette, fmt.Sprintf("文件较大，仅显示前 %s。", formatFileSize(int64(view.Slice.BytesRead))))
		}
		lines := view.Slice.Lines()
		if len(lines) == 0 {
			v.hint(c, palette, "文件为空。")
			return
		}
		v.previewLineList(c, palette, tab, view, lines)
		v.previewCommentEditor(c, palette, tab, scope, view)
	})
}

func (v *View) previewHeader(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	scope contracts.WorkspaceScope, view contracts.FilePreviewView) {
	breadcrumb := strings.Join(view.Breadcrumbs, " / ")
	if breadcrumb == "" {
		breadcrumb = view.Title
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, breadcrumb).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground)).
			Tooltip(view.Path)
		ui.Column(c).Fill()
		if controls.Button(c, controls.ButtonOptions{
			Label: "重新加载", ParentRadius: tokens.RadiusMD, Palette: &palette,
		}) {
			v.deps.Preview.Reload(scope.Key(), tab.SourcePath)
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "复制路径", ParentRadius: tokens.RadiusMD, Palette: &palette,
		}) {
			c.WriteClipboard(view.Path)
			c.Toast("路径已复制")
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "资源管理器", ParentRadius: tokens.RadiusMD, Palette: &palette,
		}) {
			v.revealFile(view.Path)
		}
	})
	if view.Loaded {
		v.hint(c, palette, fmt.Sprintf("%d 行 · %s · %s",
			view.Slice.LineCount(), formatFileSize(view.Slice.TotalBytes), languageLabel(view.Language)))
	}
	if view.LineAnchor > 0 {
		v.hint(c, palette, fmt.Sprintf("已定位到第 %d 行", view.LineAnchor))
	}
	if v.state.preview.notice != "" {
		v.hint(c, palette, v.state.preview.notice)
	}
}

func (v *View) previewLineList(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	view contracts.FilePreviewView, lines []string) {
	list := v.previewList(tab.ID)
	list.Key = func(index int) any { return index + 1 }
	if view.LineAnchor > 0 && v.state.preview.anchorApplied[tab.ID] != view.LineAnchor {
		anchor := view.LineAnchor
		if anchor > len(lines) {
			anchor = len(lines)
		}
		if anchor > 0 {
			list.ScrollIntoView(anchor - 1)
			v.state.preview.anchorApplied[tab.ID] = view.LineAnchor
		}
	}
	ui.List(c, list, len(lines), func(index int) {
		v.codeLineRow(c, palette, tab, view, index, lines[index])
	}).FillWidth().AlignItems(ui.Stretch).Fill()
}

func (v *View) codeLineRow(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	view contracts.FilePreviewView, index int, text string) {
	line := index + 1
	selected := view.HasSelection() && line >= view.SelectionStart && line <= view.SelectionEnd
	background := palette.MustColor(tokens.ColorBackground)
	if selected {
		background = palette.MustColor(tokens.ColorCardSelected)
	}
	row := ui.Row(c).FillWidth().
		Padding(float32(tokens.Space1)).
		Gap(float32(tokens.Space2)).
		Background(background)
	row.Children(func() {
		ui.Text(c, fmt.Sprintf("%5d", line)).
			FontSize(float32(tokens.CodeDefaultFontSize - 1)).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		if text == "" {
			ui.Text(c, " ").FontSize(float32(tokens.CodeDefaultFontSize))
			return
		}
		ui.RichText(c, highlightCode(view.Language, text, palette)...).
			FontSize(float32(tokens.CodeDefaultFontSize))
	})
	row.OnClick(func() {
		mods := row.ClickModifiers()
		v.selectCodeLine(tab, line, mods&ui.Shift != 0)
	})
}

func (v *View) selectCodeLine(tab contracts.SidePaneTab, line int, extend bool) {
	if v.deps.Preview == nil {
		return
	}
	key := tab.WorkspaceKey
	current := v.deps.Preview.View(key, tab.SourcePath)
	if extend && current.HasSelection() {
		v.deps.Preview.SelectLines(key, tab.SourcePath, current.SelectionStart, line)
		return
	}
	v.deps.Preview.SelectLines(key, tab.SourcePath, line, line)
}

func (v *View) previewCommentEditor(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	scope contracts.WorkspaceScope, view contracts.FilePreviewView) {
	if !view.HasSelection() {
		v.hint(c, palette, "点击行号选择代码范围后添加评论。")
		return
	}
	v.hint(c, palette, fmt.Sprintf("已选择第 %d-%d 行", view.SelectionStart, view.SelectionEnd))
	buffer := v.previewCommentBuffer(tab.ID)
	controls.TextArea(c, buffer, controls.InputOptions{
		Label: "代码评论", Placeholder: "说明需要修改或确认的地方", MinLines: 2, MaxLines: 5,
		ParentRadius: tokens.RadiusMD, Palette: &palette,
	})
	if v.state.preview.commentError != "" {
		v.hint(c, palette, v.state.preview.commentError)
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		if controls.Button(c, controls.ButtonOptions{
			Label: "加入聊天", Variant: controls.ButtonPrimary,
			ParentRadius: tokens.RadiusMD, Palette: &palette,
		}) {
			v.addPreviewComment(tab, scope, buffer.String())
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "复制选中代码", ParentRadius: tokens.RadiusMD, Palette: &palette,
		}) {
			c.WriteClipboard(view.SelectedCode())
			c.Toast("代码已复制")
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "取消选择", ParentRadius: tokens.RadiusMD, Palette: &palette,
		}) {
			v.deps.Preview.SelectLines(scope.Key(), tab.SourcePath, 0, 0)
		}
	})
	for _, comment := range view.Comments {
		v.previewCommentRow(c, palette, tab, scope, comment)
	}
}

func (v *View) previewCommentRow(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	scope contracts.WorkspaceScope, comment contracts.CodeComment) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, "L"+comment.LineLabel()+" · "+comment.Comment).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground))
		ui.Column(c).Fill()
		if controls.Button(c, controls.ButtonOptions{
			Label: "移除", ParentRadius: tokens.RadiusMD, Palette: &palette,
		}) {
			v.deps.Preview.RemoveComment(scope.Key(), tab.SourcePath, comment.ID)
		}
	})
}

func (v *View) addPreviewComment(tab contracts.SidePaneTab, scope contracts.WorkspaceScope, comment string) {
	trimmed := strings.TrimSpace(comment)
	if trimmed == "" {
		v.state.preview.commentError = "评论内容为空"
		return
	}
	record, err := v.deps.Preview.AddComment(scope.Key(), tab.SourcePath, trimmed)
	if err != nil {
		v.state.preview.commentError = err.Error()
		return
	}
	draftScope, ok := v.draftScopeForWorkspace(scope.Key())
	if !ok || v.deps.Drafts == nil {
		v.state.preview.commentError = "当前没有可写入的草稿"
		return
	}
	reference, refErr := contracts.NewCodeCommentReference(contracts.ReferenceScope{
		WorkspacePath:     draftScope.WorkspacePath,
		WorkspaceIdentity: draftScope.WorkspaceIdentity,
		RemoteSessionID:   draftScope.RemoteSessionID,
	}, record)
	if refErr != nil {
		v.state.preview.commentError = refErr.Error()
		return
	}
	if !v.deps.Drafts.AddReference(draftScope, reference) {
		v.state.preview.commentError = "写入草稿失败"
		return
	}
	v.state.preview.commentError = ""
	v.state.preview.notice = "评论已加入聊天草稿"
	if v.state.preview.comment != nil {
		v.state.preview.comment.Set("")
	}
	v.deps.Preview.SelectLines(scope.Key(), tab.SourcePath, 0, 0)
}

func (v *View) previewCommentBuffer(tabID string) *ui.TextBuffer {
	if v.state.preview.comment == nil || v.state.preview.commentTab != tabID {
		v.state.preview.comment = ui.NewTextBuffer("")
		v.state.preview.commentTab = tabID
		v.state.preview.commentError = ""
	}
	return v.state.preview.comment
}

func (v *View) scopeForKey(key string) (contracts.WorkspaceScope, bool) {
	for _, scope := range v.deps.Workspaces.Scopes() {
		if scope.Key() == key {
			return scope, true
		}
	}
	return contracts.WorkspaceScope{}, false
}

// draftScopeForWorkspace 优先使用同 workspace 的聚焦 pane 会话；否则退回未绑定会话的草稿。
func (v *View) draftScopeForWorkspace(workspaceKey string) (contracts.DraftScope, bool) {
	if v.deps.Layout != nil {
		layout := v.deps.Layout.PaneLayout()
		if binding, ok := layout.Panes[layout.FocusedPaneID]; ok &&
			binding.WorkspaceScope.Validate() == nil && binding.WorkspaceScope.Key() == workspaceKey {
			return contracts.NewDraftScope(binding.WorkspaceScope, binding.SessionID), true
		}
		for _, binding := range layout.Panes {
			if binding.WorkspaceScope.Validate() == nil && binding.WorkspaceScope.Key() == workspaceKey {
				return contracts.NewDraftScope(binding.WorkspaceScope, binding.SessionID), true
			}
		}
	}
	scope, ok := v.scopeForKey(workspaceKey)
	if !ok {
		return contracts.DraftScope{}, false
	}
	return contracts.NewDraftScope(contracts.PaneWorkspaceScope{
		WorkspacePath:     scope.WorkspacePath,
		WorkspaceIdentity: scope.WorkspaceIdentity,
	}, ""), true
}

func formatFileSize(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	if bytes < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(bytes)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
}

func languageLabel(language string) string {
	if strings.TrimSpace(language) == "" {
		return "纯文本"
	}
	return language
}
