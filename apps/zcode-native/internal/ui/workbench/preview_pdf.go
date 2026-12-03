package workbench

import (
	"fmt"
	"image"
	"strconv"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND25 PDF 预览：单页渲染、页码/缩放导航、拖选/双击选词、Ctrl+C 复制与链接命中。
// 文档、页数与倍率由 app.FilePreviewController 拥有；这里只保留滚动、输入草稿与选区。

type pdfSelectionState struct {
	page     int
	version  uint64
	anchor   int
	focus    int
	dragging bool
	pressX   float32
	pressY   float32
	moved    bool
}

type pdfBitmapRuntime struct {
	version uint64
	bitmap  *ui.Bitmap
	err     string
}

func (v *View) pdfScrollState(tabID string) *ui.ScrollState {
	if state := v.state.preview.pdfScroll[tabID]; state != nil {
		return state
	}
	state := &ui.ScrollState{}
	v.state.preview.pdfScroll[tabID] = state
	return state
}

func (v *View) previewPDFPanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	view contracts.FilePreviewView) {
	if text := v.state.preview.pdfCopyPending[tab.ID]; text != "" {
		delete(v.state.preview.pdfCopyPending, tab.ID)
		c.WriteClipboard(text)
		c.Toast("已复制选中文本")
	}
	if url := v.state.preview.pdfLinkPending[tab.ID]; url != "" {
		delete(v.state.preview.pdfLinkPending, tab.ID)
		c.OpenURL(url)
	}
	if view.PDFError != "" {
		v.previewErrorState(c, palette, view.PDFErrKind, view.PDFError, func() {
			v.deps.Preview.ReloadSource(tab.WorkspaceKey, view.SourceType, tab.SourcePath)
		})
		return
	}
	if !view.PDFReady {
		v.hint(c, palette, "正在读取 PDF…")
		return
	}
	info := view.PDFPageInfo
	if info.WidthPoints <= 0 || info.HeightPoints <= 0 {
		v.hint(c, palette, "PDF 页信息不可用。")
		return
	}
	zoom := view.PDFZoom
	if zoom <= 0 {
		zoom = 1
	}
	pageWidth := float32(info.WidthPoints * zoom)
	pageHeight := float32(info.HeightPoints * zoom)
	scroll := v.pdfScrollState(tab.ID)
	selection := v.pdfSelection(tab.ID, view.PDFPage, view.PDFVersion, scroll)
	bitmap, decodeErr := v.pdfBitmap(tab.ID, view)

	ui.Column(c).Fill().FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		scrollEl := ui.ScrollBoth(c).Fill().FillWidth().TrackScroll(scroll).Children(func() {
			pageEl := ui.Column(c).Width(pageWidth).Height(pageHeight).
				Background(ui.RGBA(255, 255, 255, 1)).
				Label("PDF 页面").
				Focusable().FocusRing(false).
				Children(func() {
					if bitmap != nil {
						ui.Image(c, bitmap).Size(pageWidth, pageHeight).Fit(ui.FillBox)
					} else {
						ui.Column(c).Fill().FillWidth().Center().Children(func() {
							message := "正在渲染…"
							if view.PDFRenderError != "" {
								message = "渲染失败：" + view.PDFRenderError
							}
							v.hint(c, palette, message)
						})
					}
					v.pdfSelectionHighlights(c, view, selection, zoom)
					if decodeErr != "" {
						ui.Column(c).Absolute().Top(8).Left(8).Padding(6).
							Background(palette.MustColor(tokens.ColorCard)).
							Children(func() { v.hint(c, palette, "位图解码失败："+decodeErr) })
					}
				})
			pageEl.HandleInput(func(event ui.InputEvent) bool {
				return v.handlePDFInput(tab, view, selection, scroll, zoom, event)
			})
		})
		v.state.preview.pdfViewport[tab.ID] = scrollEl.Bounds()
		v.pdfControls(c, palette, tab, view, selection, scroll)
		if view.PDFRenderError != "" {
			v.hint(c, palette, "渲染失败："+view.PDFRenderError)
		} else if view.PDFRendering {
			v.hint(c, palette, "正在渲染…")
		}
		if view.PDFTextError != "" {
			v.hint(c, palette, "文本层不可用："+view.PDFTextError)
		}
		if view.PDFLinkError != "" {
			v.hint(c, palette, "链接层不可用："+view.PDFLinkError)
		}
	})
}

func (v *View) pdfSelection(tabID string, page int, version uint64, scroll *ui.ScrollState) *pdfSelectionState {
	state := v.state.preview.pdfSelection[tabID]
	if state == nil || state.page != page || state.version != version {
		pageChanged := state == nil || state.page != page
		state = &pdfSelectionState{page: page, version: version, anchor: -1, focus: -1}
		v.state.preview.pdfSelection[tabID] = state
		if pageChanged {
			scroll.X, scroll.Y = 0, 0
		}
	}
	return state
}

func (v *View) pdfBitmap(tabID string, view contracts.FilePreviewView) (*ui.Bitmap, string) {
	if view.PDFBitmapVersion == 0 || len(view.PDFBitmap.Pix) == 0 {
		return nil, ""
	}
	if entry := v.state.preview.pdfBitmaps[tabID]; entry != nil && entry.version == view.PDFBitmapVersion {
		return entry.bitmap, entry.err
	}
	entry := &pdfBitmapRuntime{version: view.PDFBitmapVersion}
	if err := view.PDFBitmap.Validate(); err != nil {
		entry.err = err.Error()
	} else {
		picture := &image.RGBA{
			Pix:    view.PDFBitmap.Pix,
			Stride: view.PDFBitmap.Stride,
			Rect:   image.Rect(0, 0, view.PDFBitmap.Width, view.PDFBitmap.Height),
		}
		entry.bitmap = ui.NewBitmap(picture)
	}
	v.state.preview.pdfBitmaps[tabID] = entry
	return entry.bitmap, entry.err
}

func (v *View) pdfControls(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	view contracts.FilePreviewView, selection *pdfSelectionState, scroll *ui.ScrollState) {
	zoom := view.PDFZoom
	if zoom <= 0 {
		zoom = 1
	}
	if v.state.preview.pdfInputPage[tab.ID] != view.PDFPage {
		v.state.preview.pdfPageInput[tab.ID] = strconv.Itoa(view.PDFPage)
		v.state.preview.pdfInputPage[tab.ID] = view.PDFPage
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Wrap().Children(func() {
		if controls.Button(c, controls.ButtonOptions{
			Label: "上一页", ParentRadius: tokens.RadiusMD, Palette: &palette,
			Disabled: view.PDFPage <= 1,
		}) {
			v.setPDFPage(tab, view, view.PDFPage-1)
		}
		input := v.state.preview.pdfPageInput[tab.ID]
		inputElement := controls.TextInput(c, &input, controls.InputOptions{
			Label: "页码", ParentRadius: tokens.RadiusMD, Palette: &palette,
		}).Width(56)
		v.state.preview.pdfPageInput[tab.ID] = input
		focused := inputElement.Focused()
		if wasFocused := v.state.preview.pdfInputFocus[tab.ID]; wasFocused && !focused {
			v.commitPDFPageInput(tab, view, input)
		}
		v.state.preview.pdfInputFocus[tab.ID] = focused
		if inputElement.Submitted() {
			v.commitPDFPageInput(tab, view, input)
		}
		v.hint(c, palette, fmt.Sprintf("/ %d", view.PDFPageCount))
		if controls.Button(c, controls.ButtonOptions{
			Label: "下一页", ParentRadius: tokens.RadiusMD, Palette: &palette,
			Disabled: view.PDFPage >= view.PDFPageCount,
		}) {
			v.setPDFPage(tab, view, view.PDFPage+1)
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "缩小", ParentRadius: tokens.RadiusMD, Palette: &palette,
			Disabled: zoom <= contracts.PDFMinScale,
		}) {
			v.zoomPDFByStep(tab, view, scroll, -contracts.PDFZoomStep)
		}
		v.hint(c, palette, fmt.Sprintf("%d%%", int(zoom*100+0.5)))
		if controls.Button(c, controls.ButtonOptions{
			Label: "放大", ParentRadius: tokens.RadiusMD, Palette: &palette,
			Disabled: zoom >= contracts.PDFMaxScale,
		}) {
			v.zoomPDFByStep(tab, view, scroll, contracts.PDFZoomStep)
		}
		if start, end := contracts.PDFNormalizeSelection(selection.anchor, selection.focus,
			len(view.PDFText.Chars)); start >= 0 && contracts.PDFSelectedText(view.PDFText.Chars, start, end) != "" {
			if controls.Button(c, controls.ButtonOptions{
				Label: "复制选中", ParentRadius: tokens.RadiusMD, Palette: &palette,
			}) {
				v.copyPDFSelection(tab, view, selection)
			}
		}
	})
}

func (v *View) commitPDFPageInput(tab contracts.SidePaneTab, view contracts.FilePreviewView, input string) {
	page, err := strconv.Atoi(input)
	if err != nil {
		v.resetPDFPageInput(tab, view)
		return
	}
	if page < 1 {
		page = 1
	}
	if page > view.PDFPageCount {
		page = view.PDFPageCount
	}
	if v.deps.Preview == nil {
		return
	}
	v.deps.Preview.SetPDFPage(tab.WorkspaceKey, view.SourceType, tab.SourcePath, page)
}

func (v *View) resetPDFPageInput(tab contracts.SidePaneTab, view contracts.FilePreviewView) {
	v.state.preview.pdfPageInput[tab.ID] = strconv.Itoa(view.PDFPage)
	v.state.preview.pdfInputPage[tab.ID] = view.PDFPage
}
