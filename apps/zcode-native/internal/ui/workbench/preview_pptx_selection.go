package workbench

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func (v *View) pptxSelectionHighlights(c *ui.Context, palette theme.Palette,
	presentation contracts.PptxPreviewView, runtime *pptxViewRuntime, scale float64) {
	chars := presentation.PageRender.Chars
	start, end := contracts.PDFNormalizeSelection(runtime.selection.anchor, runtime.selection.focus, len(chars))
	if start < 0 {
		return
	}
	for _, rect := range contracts.PDFSelectionRects(chars, start, end) {
		width := float32((rect[2] - rect[0]) * scale)
		height := float32((rect[3] - rect[1]) * scale)
		if width <= 0 || height <= 0 {
			continue
		}
		ui.Column(c).Absolute().Left(float32(rect[0]*scale)).Top(float32(rect[1]*scale)).
			Size(width, height).Background(palette.MustColor(tokens.ColorSelected).Alpha(0.35))
	}
}

func (v *View) pptxElementHighlight(c *ui.Context, palette theme.Palette,
	presentation contracts.PptxPreviewView, runtime *pptxViewRuntime, scale float64) {
	if runtime.selected == nil {
		return
	}
	pageIndex := presentation.CurrentPage()
	if pageIndex < 0 || pageIndex >= len(presentation.Model.Pages) {
		return
	}
	if !pptxElementOnPage(presentation.Model.Pages[pageIndex], *runtime.selected) {
		return
	}
	bounds := runtime.selected.Bounds
	ui.Column(c).Absolute().Left(float32(bounds.X*scale)).Top(float32(bounds.Y*scale)).
		Size(float32(bounds.Width*scale), float32(bounds.Height*scale)).
		Background(palette.MustColor(tokens.ColorSelected).Alpha(0.18))
}

func pptxElementOnPage(page contracts.PptxPageInfo, element contracts.PptxElement) bool {
	for _, candidate := range page.Elements {
		if pptxElementKey(candidate) == pptxElementKey(element) {
			return true
		}
	}
	return false
}

func pptxElementKey(element contracts.PptxElement) string {
	return fmt.Sprintf("%s|%s|%d|%d", element.NodeID, element.NodeType, element.RowIndex, element.CellIndex)
}

func (v *View) pptxStatus(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	presentation contracts.PptxPreviewView) {
	runtime := v.pptxRuntime(tab.ID)
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Wrap().Padding(float32(tokens.Space1)).
		Children(func() {
			if presentation.Rendering {
				v.hint(c, palette, "正在渲染页面…")
			}
			if presentation.RenderError != "" {
				v.hint(c, palette, "渲染失败："+presentation.RenderError)
			}
			v.hint(c, palette, fmt.Sprintf("%d 页 · 只读", len(presentation.Model.Pages)))
			if presentation.ReferenceChanged {
				v.hint(c, palette, "源文件已变化，引用位置可能不同。")
			}
			if runtime.notice != "" {
				v.hint(c, palette, runtime.notice)
			}
			if presentation.ExportNotice != "" {
				v.hint(c, palette, presentation.ExportNotice)
			}
			if presentation.ExportError != "" {
				v.hint(c, palette, "导出失败："+presentation.ExportError)
			}
			if runtime.elementError != "" {
				v.hint(c, palette, runtime.elementError)
			}
		})
}

func (v *View) pptxElementActions(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	presentation contracts.PptxPreviewView, runtime *pptxViewRuntime) {
	ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Padding(float32(tokens.Space2)).
		Background(palette.MustColor(tokens.ColorCard)).Radius(float32(tokens.RadiusMD)).
		Children(func() {
			if runtime.selected == nil {
				v.hint(c, palette, "点击幻灯片中的形状、图片、图表或表格单元格开始选取。")
				return
			}
			element := *runtime.selected
			title := element.NodeName
			if strings.TrimSpace(title) == "" {
				title = string(element.NodeType)
			}
			v.hint(c, palette, fmt.Sprintf("已选：%s · 第 %d 页 · %s",
				title, element.SlideIndex+1, element.NodeType))
			if text := strings.TrimSpace(element.Text); text != "" {
				v.hint(c, palette, pptxTruncateLabel(text, 80))
			}
			if runtime.aiEditing {
				ui.TextAreaBuffer(c, runtime.comment).FillWidth().Height(60)
				ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
					if controls.Button(c, controls.ButtonOptions{
						Label: "取消", ParentRadius: tokens.RadiusMD, Palette: &palette,
					}) {
						runtime.aiEditing = false
						runtime.comment.Set("")
					}
					if controls.Button(c, controls.ButtonOptions{
						Label: "加入对话", Variant: controls.ButtonPrimary,
						ParentRadius: tokens.RadiusMD, Palette: &palette,
					}) {
						v.addPptxElementReference(tab, presentation, runtime)
					}
				})
				return
			}
			ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
				if controls.Button(c, controls.ButtonOptions{
					Label: "AI 编辑", ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					runtime.aiEditing = true
					runtime.elementError = ""
				}
				if controls.Button(c, controls.ButtonOptions{
					Label: "退出选取", ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					runtime.selectionMode = false
					runtime.selected = nil
					runtime.aiEditing = false
					runtime.comment.Set("")
				}
			})
		})
}

func (v *View) addPptxElementReference(tab contracts.SidePaneTab,
	presentation contracts.PptxPreviewView, runtime *pptxViewRuntime) {
	if runtime.selected == nil {
		return
	}
	if v.deps.Drafts == nil {
		runtime.elementError = "草稿未接线"
		return
	}
	scope, ok := v.draftScopeForWorkspace(tab.WorkspaceKey)
	if !ok {
		runtime.elementError = "当前没有可写入的草稿"
		return
	}
	element := *runtime.selected
	reference, err := contracts.NewPptxElementReference(contracts.ReferenceScope{
		WorkspacePath:     scope.WorkspacePath,
		WorkspaceIdentity: scope.WorkspaceIdentity,
		RemoteSessionID:   scope.RemoteSessionID,
	}, contracts.PptxElementReferenceInput{
		SourcePath:        tab.SourcePath,
		SourceTitle:       tab.Title,
		SourceFingerprint: presentation.SourceFingerprint,
		Element:           element,
		SelectedText:      pptxElementSelectedText(presentation.PageRender.Chars, element, runtime.selection),
		Comment:           runtime.comment.String(),
	})
	if err != nil {
		runtime.elementError = err.Error()
		return
	}
	if !v.deps.Drafts.AddReference(scope, reference) {
		runtime.elementError = "写入草稿失败"
		return
	}
	runtime.elementError = ""
	runtime.notice = "元素已加入聊天草稿"
	runtime.aiEditing = false
	runtime.comment.Set("")
}

func pptxElementSelectedText(chars []contracts.PDFCharBox, element contracts.PptxElement,
	selection pptxSelection) string {
	start, end := contracts.PDFNormalizeSelection(selection.anchor, selection.focus, len(chars))
	if start < 0 {
		return ""
	}
	filtered := make([]contracts.PDFCharBox, 0, end-start+1)
	for index := start; index <= end; index++ {
		character := chars[index]
		centerX := (character.Left + character.Right) / 2
		centerY := (character.Top + character.Bottom) / 2
		if centerX >= element.Bounds.X && centerX <= element.Bounds.X+element.Bounds.Width &&
			centerY >= element.Bounds.Y && centerY <= element.Bounds.Y+element.Bounds.Height {
			filtered = append(filtered, character)
		}
	}
	if len(filtered) == 0 {
		return ""
	}
	return contracts.PDFSelectedText(filtered, 0, len(filtered)-1)
}

func pptxTruncateLabel(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}

func (v *View) setPptxPage(tab contracts.SidePaneTab, page int) {
	if v.deps.Preview != nil {
		v.deps.Preview.SetPresentationPage(tab.WorkspaceKey, tab.SourcePath, page)
	}
}

func (v *View) commitPptxPageInput(tab contracts.SidePaneTab, presentation contracts.PptxPreviewView,
	runtime *pptxViewRuntime) {
	parsed, err := strconv.Atoi(strings.TrimSpace(runtime.pageInput))
	if err != nil || parsed < 1 {
		runtime.pageInput = strconv.Itoa(presentation.Page)
		return
	}
	v.setPptxPage(tab, parsed)
	runtime.pageInput = strconv.Itoa(contracts.ClampPptxPageNumber(parsed, len(presentation.Model.Pages)))
}

func (v *View) setPptxZoom(tab contracts.SidePaneTab, presentation contracts.PptxPreviewView, delta int) {
	if v.deps.Preview == nil {
		return
	}
	target := contracts.ClampPptxZoomPercent(presentation.ZoomPercent + delta)
	v.deps.Preview.SetPresentationZoom(tab.WorkspaceKey, tab.SourcePath, target)
}

func (v *View) pptxErrorState(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	presentation contracts.PptxPreviewView) {
	message := presentation.Error
	switch presentation.ErrorKind {
	case contracts.PreviewErrorMissing:
		message = "PPTX 文件不存在或已移动。"
	case contracts.PreviewErrorTooLarge:
		message = "PPTX 文件超过预览资源上限。"
	case contracts.PreviewErrorUnsupported:
		message = "该文件或当前连接不支持 PPTX 预览。"
	case contracts.PreviewErrorEngine:
		message = "PPTX 内容引擎未安装。"
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Wrap().Children(func() {
		v.hint(c, palette, message)
		if presentation.Error != "" && presentation.Error != message {
			v.hint(c, palette, presentation.Error)
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "重试", ParentRadius: tokens.RadiusMD, Palette: &palette,
		}) && v.deps.Preview != nil {
			v.deps.Preview.ReloadSource(tab.WorkspaceKey, contracts.PreviewSourcePptx, tab.SourcePath)
		}
	})
}
