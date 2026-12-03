package workbench

import (
	"math"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
)

// ND25 PDF 输入：拖选/双击选词、复制、缩放锚点、链接命中与翻页。

func (v *View) pdfSelectionHighlights(c *ui.Context, view contracts.FilePreviewView,
	selection *pdfSelectionState, zoom float64) {
	start, end := contracts.PDFNormalizeSelection(selection.anchor, selection.focus, len(view.PDFText.Chars))
	if start < 0 {
		return
	}
	for _, rect := range contracts.PDFSelectionRects(view.PDFText.Chars, start, end) {
		width := float32((rect[2] - rect[0]) * zoom)
		height := float32((rect[3] - rect[1]) * zoom)
		if width <= 0 || height <= 0 {
			continue
		}
		ui.Column(c).Absolute().
			Left(float32(rect[0]*zoom)).Top(float32(rect[1]*zoom)).
			Size(width, height).
			Background(ui.RGBA(64, 120, 255, 0.28))
	}
}

func (v *View) handlePDFInput(tab contracts.SidePaneTab,
	view contracts.FilePreviewView, selection *pdfSelectionState, scroll *ui.ScrollState,
	zoom float64, event ui.InputEvent) bool {
	switch event.Kind {
	case ui.InputPointerDown:
		if event.Button != 0 {
			return false
		}
		index := contracts.PDFCharIndexAt(view.PDFText.Chars, float64(event.X/float32(zoom)), float64(event.Y/float32(zoom)))
		selection.anchor, selection.focus = index, index
		selection.dragging = true
		selection.pressX, selection.pressY = event.X, event.Y
		selection.moved = false
		if event.Clicks >= 2 && index >= 0 {
			start, end := contracts.PDFWordRange(view.PDFText.Chars, index)
			if start >= 0 {
				selection.anchor, selection.focus = start, end
			}
		}
		return true
	case ui.InputPointerMove:
		if !selection.dragging {
			return false
		}
		if math.Hypot(float64(event.X-selection.pressX), float64(event.Y-selection.pressY)) > 3 {
			selection.moved = true
		}
		selection.focus = contracts.PDFCharIndexAt(view.PDFText.Chars,
			float64(event.X/float32(zoom)), float64(event.Y/float32(zoom)))
		return true
	case ui.InputPointerUp:
		if !selection.dragging {
			return false
		}
		selection.dragging = false
		if !selection.moved {
			v.openPDFLinkAt(tab, view, float64(event.X/float32(zoom)), float64(event.Y/float32(zoom)))
			selection.anchor, selection.focus = -1, -1
		}
		return true
	case ui.InputScroll:
		if event.Mods&ui.Cmd == 0 || event.DY == 0 {
			return false
		}
		factor := math.Exp(-float64(event.DY) * 0.002)
		v.zoomPDF(tab, view, scroll, v.currentPDFZoom(tab, view)*factor, event.X, event.Y)
		return true
	case ui.InputZoom:
		if event.Scale <= 0 {
			return false
		}
		v.zoomPDF(tab, view, scroll, v.currentPDFZoom(tab, view)*float64(event.Scale), event.X, event.Y)
		return true
	case ui.InputKeyDown:
		if event.Mods&ui.Cmd != 0 {
			switch event.Key {
			case ui.KeyC:
				v.copyPDFSelection(tab, view, selection)
				return true
			case ui.KeyA:
				if len(view.PDFText.Chars) > 0 {
					selection.anchor, selection.focus = 0, len(view.PDFText.Chars)-1
				}
				return true
			}
		}
		switch event.Key {
		case ui.KeyLeft:
			v.setPDFPage(tab, view, view.PDFPage-1)
			return true
		case ui.KeyRight:
			v.setPDFPage(tab, view, view.PDFPage+1)
			return true
		case ui.KeyEscape:
			selection.anchor, selection.focus = -1, -1
			return true
		}
		return false
	case ui.InputCommand:
		switch event.Text {
		case "copy":
			v.copyPDFSelection(tab, view, selection)
			return true
		case "selectAll":
			if len(view.PDFText.Chars) > 0 {
				selection.anchor, selection.focus = 0, len(view.PDFText.Chars)-1
			}
			return true
		}
		return false
	default:
		return false
	}
}

// currentPDFZoom 读取控制器最新倍率；连续滚轮事件在同一帧内也能累加。
func (v *View) currentPDFZoom(tab contracts.SidePaneTab, view contracts.FilePreviewView) float64 {
	if v.deps.Preview != nil {
		current := v.deps.Preview.ViewSource(tab.WorkspaceKey, view.SourceType, tab.SourcePath)
		if current.PDFZoom > 0 {
			return current.PDFZoom
		}
	}
	if view.PDFZoom > 0 {
		return view.PDFZoom
	}
	return 1
}

func (v *View) zoomPDF(tab contracts.SidePaneTab, view contracts.FilePreviewView,
	scroll *ui.ScrollState, target float64, anchorX, anchorY float32) {
	if v.deps.Preview == nil {
		return
	}
	oldZoom := v.currentPDFZoom(tab, view)
	target = contracts.ClampPDFZoom(target)
	if target == oldZoom {
		return
	}
	pageX := (scroll.X + anchorX) / float32(oldZoom)
	pageY := (scroll.Y + anchorY) / float32(oldZoom)
	if !v.deps.Preview.SetPDFZoom(tab.WorkspaceKey, view.SourceType, tab.SourcePath, target) {
		return
	}
	scroll.X = pageX*float32(target) - anchorX
	scroll.Y = pageY*float32(target) - anchorY
	if scroll.X < 0 {
		scroll.X = 0
	}
	if scroll.Y < 0 {
		scroll.Y = 0
	}
}

func (v *View) zoomPDFByStep(tab contracts.SidePaneTab, view contracts.FilePreviewView,
	scroll *ui.ScrollState, delta float64) {
	viewport := v.state.preview.pdfViewport[tab.ID]
	v.zoomPDF(tab, view, scroll, v.currentPDFZoom(tab, view)+delta, viewport.W/2, viewport.H/2)
}

func (v *View) setPDFPage(tab contracts.SidePaneTab, view contracts.FilePreviewView, page int) {
	if v.deps.Preview == nil {
		return
	}
	v.deps.Preview.SetPDFPage(tab.WorkspaceKey, view.SourceType, tab.SourcePath, page)
}

func (v *View) copyPDFSelection(tab contracts.SidePaneTab, view contracts.FilePreviewView, selection *pdfSelectionState) {
	start, end := contracts.PDFNormalizeSelection(selection.anchor, selection.focus, len(view.PDFText.Chars))
	if start < 0 {
		return
	}
	text := contracts.PDFSelectedText(view.PDFText.Chars, start, end)
	if text == "" {
		return
	}
	// 输入回调不在构建帧内，Context.WriteClipboard 会被静默忽略；
	// 记录意图，由下一次构建的 previewPDFPanel 执行。
	v.state.preview.pdfCopyPending[tab.ID] = text
}

func (v *View) openPDFLinkAt(tab contracts.SidePaneTab, view contracts.FilePreviewView, x, y float64) {
	if len(view.PDFLinks) == 0 {
		return
	}
	link, ok := contracts.PDFLinkAt(view.PDFLinks, x, y)
	if !ok {
		return
	}
	if link.URI != "" && contracts.IsSafePDFLink(link.URI) {
		v.state.preview.pdfLinkPending[tab.ID] = link.URI
		return
	}
	if link.PageIndex >= 0 {
		v.setPDFPage(tab, view, link.PageIndex+1)
	}
}
