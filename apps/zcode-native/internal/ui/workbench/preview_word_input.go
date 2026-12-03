package workbench

import (
	"math"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
)

func wordPointAt(pages []contracts.OfficePageInfo, runtime *wordViewRuntime, x, y float32) (int, int, float64, float64) {
	for i, page := range pages {
		top := runtime.offsets[i]
		if float64(y) < top || float64(y) > top+page.Height*runtime.scale {
			continue
		}
		left := 8 + (float64(runtime.width)-page.Width*runtime.scale)/2
		px, py := (float64(x)-left)/runtime.scale, (float64(y)-top)/runtime.scale
		return i, contracts.PDFCharIndexAt(page.Chars, px, py), px, py
	}
	if len(pages) == 0 {
		return -1, -1, 0, 0
	}
	index := 0
	if float64(y) > runtime.offsets[len(pages)-1] {
		index = len(pages) - 1
	}
	page := pages[index]
	return index, contracts.PDFCharIndexAt(page.Chars, float64(x)/runtime.scale, float64(y)/runtime.scale), 0, 0
}

func (v *View) handleWordInput(tab contracts.SidePaneTab, view contracts.FilePreviewView, runtime *wordViewRuntime, event ui.InputEvent) bool {
	selection := &runtime.selection
	pages := view.Office.Model.Pages
	o := v.officeRuntime(tab.ID)
	copy := func() {
		text := wordSelectedText(pages, *selection)
		if text != "" {
			o.copyPending = text
			o.copyQueued = true
		}
	}
	selectAll := func() {
		first, last := -1, -1
		for i, page := range pages {
			if len(page.Chars) > 0 {
				if first < 0 {
					first = i
				}
				last = i
			}
		}
		if first >= 0 {
			selection.anchorPage, selection.anchorChar, selection.focusPage, selection.focusChar = first, 0, last, len(pages[last].Chars)-1
		}
	}
	switch event.Kind {
	case ui.InputPointerDown:
		if event.Button != 0 {
			return false
		}
		page, index, _, _ := wordPointAt(pages, runtime, event.X, event.Y)
		if event.Mods&ui.Shift == 0 || selection.anchorPage < 0 {
			selection.anchorPage, selection.anchorChar = page, index
		}
		selection.focusPage, selection.focusChar = page, index
		selection.dragging = true
		selection.pressX, selection.pressY = event.X, event.Y
		selection.moved = false
		if event.Clicks >= 2 && index >= 0 && page >= 0 {
			start, end := contracts.PDFWordRange(pages[page].Chars, index)
			selection.anchorPage, selection.anchorChar, selection.focusPage, selection.focusChar = page, start, page, end
			selection.moved = true
		}
		return true
	case ui.InputPointerMove:
		if !selection.dragging {
			return false
		}
		if math.Hypot(float64(event.X-selection.pressX), float64(event.Y-selection.pressY)) > 3 {
			selection.moved = true
		}
		selection.focusPage, selection.focusChar, _, _ = wordPointAt(pages, runtime, event.X, event.Y)
		if event.Y-runtime.scroll.Y < 0 {
			runtime.scroll.Y = max(0, runtime.scroll.Y-20)
		} else if event.Y-runtime.scroll.Y > runtime.viewport.H {
			runtime.scroll.Y += 20
		}
		return true
	case ui.InputPointerUp:
		if !selection.dragging {
			return false
		}
		selection.dragging = false
		if event.Canceled {
			selection.anchorPage, selection.anchorChar, selection.focusPage, selection.focusChar = -1, -1, -1, -1
			return true
		}
		if !selection.moved {
			page, _, x, y := wordPointAt(pages, runtime, event.X, event.Y)
			if page >= 0 {
				v.openWordLink(pages, runtime, o, page, x, y)
			}
			selection.anchorPage, selection.anchorChar, selection.focusPage, selection.focusChar = -1, -1, -1, -1
		}
		return true
	case ui.InputKeyDown:
		if event.Mods&ui.Cmd != 0 {
			switch event.Key {
			case ui.KeyC:
				copy()
				return true
			case ui.KeyA:
				selectAll()
				return true
			}
		}
		switch event.Key {
		case ui.KeyEscape:
			// Escape 终止按下手势；随后到来的松手不能再被当作点击打开链接。
			selection.dragging = false
			selection.anchorPage, selection.anchorChar, selection.focusPage, selection.focusChar = -1, -1, -1, -1
			return true
		case ui.KeyHome:
			runtime.scroll.Y = 0
			return true
		case ui.KeyEnd:
			runtime.scroll.Y = math.MaxFloat32
			return true
		case ui.KeyPageUp:
			runtime.scroll.Y = max(0, runtime.scroll.Y-runtime.viewport.H)
			return true
		case ui.KeyPageDown:
			runtime.scroll.Y += runtime.viewport.H
			return true
		}
	case ui.InputCommand:
		switch event.Text {
		case "copy":
			copy()
			return true
		case "selectAll":
			selectAll()
			return true
		}
	}
	return false
}

func (v *View) openWordLink(pages []contracts.OfficePageInfo, runtime *wordViewRuntime, o *officeViewRuntime, page int, x, y float64) {
	for i := len(pages[page].Links) - 1; i >= 0; i-- {
		link := pages[page].Links[i]
		if x < link.Left || x > link.Right || y < link.Top || y > link.Bottom {
			continue
		}
		href := contracts.SanitizeOfficeHref(link.Href)
		if href == "" {
			return
		}
		if !strings.HasPrefix(href, "#") {
			o.linkPending = href
			return
		}
		id := strings.TrimPrefix(href, "#")
		for index, target := range pages {
			for _, anchor := range target.Anchors {
				if anchor.ID == id {
					runtime.scroll.Y = float32(runtime.offsets[index] + anchor.Top*runtime.scale)
					return
				}
			}
		}
		return
	}
}
