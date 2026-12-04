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

// 文本/代码/Markdown/SVG 正文与行评论；数据来自 FilePreviewController 快照。

func (v *View) previewTextPanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	scope contracts.WorkspaceScope, view contracts.FilePreviewView) {
	if view.SourceType == contracts.PreviewSourceText && view.Path == "" {
		v.hint(c, palette, "内联文本来源随会话内容视图接线；文件文本请从文件树打开。")
		return
	}
	if view.Loading && !view.Loaded {
		v.hint(c, palette, "正在读取文件…")
		return
	}
	if view.Error != "" {
		v.previewErrorState(c, palette, view.ErrorKind, view.Error, func() {
			v.deps.Preview.ReloadSource(scope.Key(), view.SourceType, tab.SourcePath)
		})
		return
	}
	if view.Slice.IsBinary {
		v.hint(c, palette, "二进制文件不支持文本预览。")
		return
	}
	if view.Slice.Truncated {
		v.hint(c, palette, fmt.Sprintf("文件较大，仅显示前 %s。",
			formatFileSize(int64(view.Slice.BytesRead))))
	}
	if view.Slice.Content == "" {
		v.hint(c, palette, "文件为空。")
		return
	}
	if v.previewMode(tab.ID) == 0 {
		if contracts.IsMarkdownPreviewPath(view.Path) {
			v.previewMarkdown(c, palette, tab, view)
			return
		}
		if contracts.IsSVGPreviewPath(view.Path) {
			v.previewSVG(c, palette, view.Slice.Content)
			return
		}
	}
	lines := view.Slice.Lines()
	if len(lines) == 0 {
		v.hint(c, palette, "文件为空。")
		return
	}
	v.previewLineList(c, palette, tab, view, lines)
	if view.SourceType != contracts.PreviewSourceCodeReview {
		v.previewCommentEditor(c, palette, tab, scope, view)
	}
}

func (v *View) previewMarkdown(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	view contracts.FilePreviewView) {
	ui.Scroll(c).Fill().FillWidth().Children(func() {
		v.markdownBlocks(c, palette, parseMarkdown(view.Slice.Content), markdownOptions{
			Size: float64(v.previewFontSize(tab.ID)),
		})
	})
}

func (v *View) previewSVG(c *ui.Context, palette theme.Palette, content string) {
	svg, err := ui.ParseSVG([]byte(content))
	if err != nil || svg == nil {
		v.hint(c, palette, "SVG 解析失败，可切换到源码查看。")
		return
	}
	ui.ScrollBoth(c).Fill().FillWidth().Children(func() {
		ui.Image(c, svg).Fit(ui.Contain).Fill()
	})
}

func (v *View) previewErrorState(c *ui.Context, palette theme.Palette, kind contracts.PreviewErrorKind,
	message string, retry func()) {
	text := message
	switch kind {
	case contracts.PreviewErrorMissing:
		text = "文件不存在或已移动。"
	case contracts.PreviewErrorTooLarge:
		text = "文件超过预览大小上限。"
	case contracts.PreviewErrorUnsupported:
		text = "该文件不支持此预览。"
	case contracts.PreviewErrorEngine:
		text = "PDF 引擎未安装，请先运行 scripts/native/fetch-pdfium.sh。"
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Wrap().Children(func() {
		v.hint(c, palette, text)
		if controls.Button(c, controls.ButtonOptions{
			Label: "重试", ParentRadius: tokens.RadiusMD, Palette: &palette,
		}) {
			retry()
		}
	})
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
	palette = v.codePalette(palette)
	size := v.previewFontSize(tab.ID)
	wrap := v.previewWrap(tab.ID)
	row := ui.Row(c).FillWidth().
		Padding(float32(tokens.Space1)).
		Gap(float32(tokens.Space2)).
		Background(background)
	row.Children(func() {
		if v.codeSettings().ShowLineNumbers {
			ui.Text(c, fmt.Sprintf("%5d", line)).
				FontSize(float32(size)).
				TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		}
		if text == "" {
			ui.Text(c, " ").FontSize(float32(size))
			return
		}
		textElement := ui.RichText(c, highlightCode(view.Language, text, palette)...).
			FontSize(float32(size))
		if !wrap {
			textElement = textElement.NoWrap()
		}
	})
	row.OnClick(func() {
		mods := row.ClickModifiers()
		v.selectCodeLine(tab, view.SourceType, line, mods&ui.Shift != 0)
	})
}

func (v *View) selectCodeLine(tab contracts.SidePaneTab, sourceType contracts.PreviewSourceType,
	line int, extend bool) {
	if v.deps.Preview == nil {
		return
	}
	key := tab.WorkspaceKey
	current := v.deps.Preview.ViewSource(key, sourceType, tab.SourcePath)
	if extend && current.HasSelection() {
		v.deps.Preview.SelectLinesSource(key, sourceType, tab.SourcePath, current.SelectionStart, line)
		return
	}
	v.deps.Preview.SelectLinesSource(key, sourceType, tab.SourcePath, line, line)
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
	ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Wrap().Children(func() {
		if controls.Button(c, controls.ButtonOptions{
			Label: "加入聊天", Variant: controls.ButtonPrimary,
			ParentRadius: tokens.RadiusMD, Palette: &palette,
		}) {
			v.addPreviewComment(tab, scope, view.SourceType, buffer.String())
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
			v.deps.Preview.SelectLinesSource(scope.Key(), view.SourceType, tab.SourcePath, 0, 0)
		}
	})
	for _, comment := range view.Comments {
		v.previewCommentRow(c, palette, tab, scope, view.SourceType, comment)
	}
}

func (v *View) previewCommentRow(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	scope contracts.WorkspaceScope, sourceType contracts.PreviewSourceType, comment contracts.CodeComment) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, "L"+comment.LineLabel()+" · "+comment.Comment).
			FontSize(float32(v.uiFontSize(tokens.UIFontSM))).
			TextColor(palette.MustColor(tokens.ColorForeground))
		ui.Column(c).Fill()
		if controls.Button(c, controls.ButtonOptions{
			Label: "移除", ParentRadius: tokens.RadiusMD, Palette: &palette,
		}) {
			v.deps.Preview.RemoveCommentSource(scope.Key(), sourceType, tab.SourcePath, comment.ID)
		}
	})
}

func (v *View) addPreviewComment(tab contracts.SidePaneTab, scope contracts.WorkspaceScope,
	sourceType contracts.PreviewSourceType, comment string) {
	trimmed := strings.TrimSpace(comment)
	if trimmed == "" {
		v.state.preview.commentError = "评论内容为空"
		return
	}
	record, err := v.deps.Preview.AddCommentSource(scope.Key(), sourceType, tab.SourcePath, trimmed)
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
	v.deps.Preview.SelectLinesSource(scope.Key(), sourceType, tab.SourcePath, 0, 0)
}

func (v *View) previewCommentBuffer(tabID string) *ui.TextBuffer {
	if v.state.preview.comment == nil || v.state.preview.commentTab != tabID {
		v.state.preview.comment = ui.NewTextBuffer("")
		v.state.preview.commentTab = tabID
		v.state.preview.commentError = ""
	}
	return v.state.preview.comment
}
