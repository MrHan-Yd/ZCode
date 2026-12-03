package workbench

import (
	"math"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
)

// ND27 PPTX 输入：拖选/双击选词、复制、缩放、元素命中、链接与翻页。
// 与 PDF 一样，回调内只记录意图，复制/外链/跳页由下一次构建帧执行。

func (v *View) handlePptxInput(tab contracts.SidePaneTab, presentation contracts.PptxPreviewView,
	runtime *pptxViewRuntime, scale float64, event ui.InputEvent) bool {
	if scale <= 0 {
		return false
	}
	pageIndex := presentation.CurrentPage()
	if pageIndex < 0 || pageIndex >= len(presentation.Model.Pages) {
		return false
	}
	page := presentation.Model.Pages[pageIndex]
	chars := presentation.PageRender.Chars
	toPage := func(x, y float32) (float64, float64) {
		return float64(x) / scale, float64(y) / scale
	}
	switch event.Kind {
	case ui.InputPointerDown:
		if event.Button != 0 {
			return false
		}
		x, y := toPage(event.X, event.Y)
		if runtime.selectionMode {
			if hit, ok := contracts.PptxElementAt(page.Elements, x, y); ok {
				runtime.selected = &hit
				runtime.aiEditing = false
				runtime.elementError = ""
			}
		}
		index := contracts.PDFCharIndexAt(chars, x, y)
		runtime.selection.anchor, runtime.selection.focus = index, index
		runtime.selection.dragging = true
		runtime.selection.pressX, runtime.selection.pressY = event.X, event.Y
		runtime.selection.moved = false
		if event.Clicks >= 2 && index >= 0 {
			start, end := contracts.PDFWordRange(chars, index)
			if start >= 0 {
				runtime.selection.anchor, runtime.selection.focus = start, end
			}
		}
		return true
	case ui.InputPointerMove:
		if !runtime.selection.dragging {
			return false
		}
		if math.Hypot(float64(event.X-runtime.selection.pressX),
			float64(event.Y-runtime.selection.pressY)) > 3 {
			runtime.selection.moved = true
		}
		x, y := toPage(event.X, event.Y)
		runtime.selection.focus = contracts.PDFCharIndexAt(chars, x, y)
		return true
	case ui.InputPointerUp:
		if !runtime.selection.dragging {
			return false
		}
		runtime.selection.dragging = false
		if !runtime.selection.moved {
			x, y := toPage(event.X, event.Y)
			if !runtime.selectionMode {
				v.openPptxLinkAt(presentation, runtime, x, y)
			}
			runtime.selection.anchor, runtime.selection.focus = -1, -1
		}
		return true
	case ui.InputScroll:
		if event.Mods&ui.Cmd == 0 || event.DY == 0 {
			return false
		}
		factor := math.Exp(-float64(event.DY) * 0.002)
		v.zoomPptxByFactor(tab, presentation, factor)
		return true
	case ui.InputZoom:
		if event.Scale <= 0 {
			return false
		}
		v.zoomPptxByFactor(tab, presentation, float64(event.Scale))
		return true
	case ui.InputKeyDown:
		if event.Mods&ui.Cmd != 0 {
			switch event.Key {
			case ui.KeyC:
				v.copyPptxSelection(tab, presentation, runtime)
				return true
			case ui.KeyA:
				if len(chars) > 0 {
					runtime.selection.anchor, runtime.selection.focus = 0, len(chars)-1
				}
				return true
			}
		}
		switch event.Key {
		case ui.KeyLeft:
			v.setPptxPage(tab, presentation.Page-1)
			return true
		case ui.KeyRight:
			v.setPptxPage(tab, presentation.Page+1)
			return true
		case ui.KeyEscape:
			if runtime.aiEditing {
				runtime.aiEditing = false
				runtime.comment.Set("")
				return true
			}
			if runtime.selectionMode {
				runtime.selectionMode = false
				runtime.selected = nil
				runtime.selection.anchor, runtime.selection.focus = -1, -1
				return true
			}
			runtime.selection.anchor, runtime.selection.focus = -1, -1
			return true
		}
		return false
	case ui.InputCommand:
		switch event.Text {
		case "copy":
			v.copyPptxSelection(tab, presentation, runtime)
			return true
		case "selectAll":
			if len(chars) > 0 {
				runtime.selection.anchor, runtime.selection.focus = 0, len(chars)-1
			}
			return true
		}
		return false
	default:
		return false
	}
}

func (v *View) zoomPptxByFactor(tab contracts.SidePaneTab, presentation contracts.PptxPreviewView, factor float64) {
	if v.deps.Preview == nil || factor <= 0 {
		return
	}
	target := contracts.ClampPptxZoomPercent(
		int(math.Round(float64(presentation.ZoomPercent) * factor)))
	v.deps.Preview.SetPresentationZoom(tab.WorkspaceKey, tab.SourcePath, target)
}

func (v *View) copyPptxSelection(tab contracts.SidePaneTab, presentation contracts.PptxPreviewView,
	runtime *pptxViewRuntime) {
	chars := presentation.PageRender.Chars
	start, end := contracts.PDFNormalizeSelection(runtime.selection.anchor, runtime.selection.focus, len(chars))
	if start < 0 {
		return
	}
	text := contracts.PDFSelectedText(chars, start, end)
	if text == "" {
		return
	}
	runtime.copyPending = text
	runtime.copyQueued = true
}

func (v *View) openPptxLinkAt(presentation contracts.PptxPreviewView, runtime *pptxViewRuntime, x, y float64) {
	link, ok := contracts.PptxLinkAt(presentation.PageRender.Links, x, y)
	if !ok {
		return
	}
	if link.TargetSlide != nil {
		runtime.targetPage = *link.TargetSlide + 1
		return
	}
	if link.IsExternal() {
		if safe := contracts.SanitizeOfficeHref(link.Href); safe != "" && safe == link.Href {
			runtime.linkPending = safe
		}
	}
}
