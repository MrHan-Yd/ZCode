package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

type wordBitmap struct {
	source  ui.ImageSource
	err     string
	dataLen int
}

type wordSelection struct {
	anchorPage int
	anchorChar int
	focusPage  int
	focusChar  int
	dragging   bool
	pressX     float32
	pressY     float32
	moved      bool
}

type wordViewRuntime struct {
	version   uint64
	scroll    ui.ScrollState
	selection wordSelection
	bitmaps   map[int]*wordBitmap
	viewport  ui.Rect
	width     float32
	scale     float64
	offsets   []float64
}

func newWordRuntime(version uint64) *wordViewRuntime {
	return &wordViewRuntime{version: version, bitmaps: map[int]*wordBitmap{},
		selection: wordSelection{anchorPage: -1, anchorChar: -1, focusPage: -1, focusChar: -1}}
}

func (v *View) previewWordPanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab, view contracts.FilePreviewView) {
	o := v.officeRuntime(tab.ID)
	if o.word == nil || o.word.version != view.Office.Version {
		o.word = newWordRuntime(view.Office.Version)
	}
	runtime := o.word
	pages := view.Office.Model.Pages
	if len(pages) == 0 {
		v.hint(c, palette, "Word 没有可显示的页面。")
		return
	}
	width := float64(0)
	for _, page := range pages {
		width = max(width, page.Width)
	}
	available := float64(runtime.viewport.W - 16)
	if available <= 0 {
		available = width
	}
	runtime.scale = contracts.OfficeFitScale(available, width)
	scale := runtime.scale
	runtime.width = float32(width * scale)
	runtime.offsets = make([]float64, len(pages))
	height := float64(8)
	for i, page := range pages {
		runtime.offsets[i] = height
		height += page.Height*scale + 16
	}

	ui.Column(c).Fill().FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		scroll := ui.ScrollBoth(c).Fill().FillWidth().TrackScroll(&runtime.scroll).Children(func() {
			content := ui.Column(c).Width(runtime.width + 16).Height(float32(height)).Label("Word 文档").Focusable().FocusRing(false).Children(func() {
				viewportHeight := runtime.viewport.H
				if viewportHeight <= 0 {
					viewportHeight = 900
				}
				for i, page := range pages {
					top := runtime.offsets[i]
					if top+page.Height*scale < float64(runtime.scroll.Y)-128 || top > float64(runtime.scroll.Y+viewportHeight)+128 {
						continue
					}
					left := 8 + (width-page.Width)*scale/2
					v.deps.Preview.RequestOfficePage(tab.WorkspaceKey, tab.SourcePath, i)
					render, ready := view.Office.PageRenders[i]
					entry := runtime.bitmaps[i]
					if ready && (entry == nil || entry.dataLen != len(render.PNG)) {
						entry = &wordBitmap{dataLen: len(render.PNG)}
						entry.source, _ = ui.DecodeImage(render.PNG)
						if entry.source == nil {
							entry.err = "Word 页面解码失败"
						}
						runtime.bitmaps[i] = entry
					}
					ui.Column(c).Absolute().Left(float32(left)).Top(float32(top)).Size(float32(page.Width*scale), float32(page.Height*scale)).
						Background(ui.RGBA(255, 255, 255, 1)).Label(fmt.Sprintf("Word 第 %d 页", i+1)).Children(func() {
						if ready && entry != nil && entry.source != nil {
							ui.Image(c, entry.source).Size(float32(page.Width*scale), float32(page.Height*scale)).Fit(ui.FillBox)
						} else {
							message := "正在排版页面…"
							if err := view.Office.PageErrors[i]; err != "" {
								message = err
							}
							v.hint(c, palette, message)
						}
						v.wordHighlights(c, palette, page, i, &runtime.selection, scale)
					})
				}
			})
			content.HandleInput(func(event ui.InputEvent) bool { return v.handleWordInput(tab, view, runtime, event) })
		})
		runtime.viewport = scroll.Bounds()
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			v.hint(c, palette, fmt.Sprintf("%d 页 · 只读 · 适应宽度 %d%%", len(pages), int(scale*100+0.5)))
			if text := wordSelectedText(pages, runtime.selection); text != "" {
				if ui.Button(c, "复制选中").Clicked() {
					o.copyPending = text
					o.copyQueued = true
				}
			}
		})
	})
	for index := range runtime.bitmaps {
		if _, ok := view.Office.PageRenders[index]; !ok {
			delete(runtime.bitmaps, index)
		}
	}
}

func (v *View) wordHighlights(c *ui.Context, palette theme.Palette, page contracts.OfficePageInfo, index int, selection *wordSelection, scale float64) {
	start, end := wordPageSelection(index, len(page.Chars), *selection)
	if start < 0 {
		return
	}
	for _, rect := range contracts.PDFSelectionRects(page.Chars, start, end) {
		ui.Column(c).Absolute().Left(float32(rect[0]*scale)).Top(float32(rect[1]*scale)).
			Size(float32((rect[2]-rect[0])*scale), float32((rect[3]-rect[1])*scale)).Background(palette.MustColor(tokens.ColorSelected).Alpha(0.4))
	}
}

func wordSelectionEndpoints(s wordSelection) (int, int, int, int) {
	ap, ac, fp, fc := s.anchorPage, s.anchorChar, s.focusPage, s.focusChar
	if ap < 0 || ac < 0 || fp < 0 || fc < 0 {
		return -1, -1, -1, -1
	}
	if ap > fp || ap == fp && ac > fc {
		ap, ac, fp, fc = fp, fc, ap, ac
	}
	return ap, ac, fp, fc
}

func wordPageSelection(index, count int, s wordSelection) (int, int) {
	ap, ac, fp, fc := wordSelectionEndpoints(s)
	if ap < 0 || index < ap || index > fp || count == 0 {
		return -1, -1
	}
	start, end := 0, count-1
	if index == ap {
		start = min(ac, count-1)
	}
	if index == fp {
		end = min(fc, count-1)
	}
	return start, end
}

func wordSelectedText(pages []contracts.OfficePageInfo, s wordSelection) string {
	ap, _, fp, _ := wordSelectionEndpoints(s)
	if ap < 0 || fp >= len(pages) {
		return ""
	}
	var result strings.Builder
	for index := ap; index <= fp; index++ {
		// 引擎已给出正文换行；纸张边界不是新的文本段落，不能再补换行。
		start, end := wordPageSelection(index, len(pages[index].Chars), s)
		if start < 0 {
			continue
		}
		for _, ch := range pages[index].Chars[start : end+1] {
			if ch.Rune != 0 {
				result.WriteRune(ch.Rune)
			}
		}
	}
	return result.String()
}
