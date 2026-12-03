package workbench

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND27 PPTX 预览：页/倍率/元素/文字/链接/评论与导出。
// app.FilePreviewController 拥有文档、页面渲染与导出结果；这里只持有
// tab 局部的滚动、输入草稿、选中元素与选区。输入回调不直接调用 IO，
// 复制/外链/跳页意图排到下一次构建帧执行。

type pptxSelection struct {
	anchor   int
	focus    int
	dragging bool
	pressX   float32
	pressY   float32
	moved    bool
}

type pptxThumbBitmap struct {
	source  ui.ImageSource
	dataLen int
	err     string
}

type pptxViewRuntime struct {
	version       uint64
	renderVersion uint64
	bitmap        ui.ImageSource
	bitmapErr     string
	scroll        ui.ScrollState
	thumbScroll   ui.ScrollState
	thumbBitmaps  map[int]*pptxThumbBitmap
	viewport      ui.Rect
	thumbViewport ui.Rect
	pageInput     string
	pageInputPage int
	selectionMode bool
	selected      *contracts.PptxElement
	aiEditing     bool
	comment       *ui.TextBuffer
	selection     pptxSelection
	copyPending   string
	copyQueued    bool
	linkPending   string
	targetPage    int
	notice        string
	elementError  string
}

func newPptxRuntime(version uint64) *pptxViewRuntime {
	return &pptxViewRuntime{version: version, thumbBitmaps: map[int]*pptxThumbBitmap{},
		comment: ui.NewTextBuffer(""), selection: pptxSelection{anchor: -1, focus: -1}}
}

func (v *View) pptxRuntime(tabID string) *pptxViewRuntime {
	if v.state.preview.pptx == nil {
		v.state.preview.pptx = map[string]*pptxViewRuntime{}
	}
	entry := v.state.preview.pptx[tabID]
	if entry == nil {
		entry = newPptxRuntime(0)
		v.state.preview.pptx[tabID] = entry
	}
	return entry
}

func (v *View) releasePptxRuntime(tabID string) {
	delete(v.state.preview.pptx, tabID)
}

func (v *View) previewPptxPanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	view contracts.FilePreviewView) {
	presentation := view.Presentation
	runtime := v.pptxRuntime(tab.ID)
	if runtime.version != presentation.Version {
		// 重载推进文档代际：旧选区/元素/缩略图与未执行意图不能套用到新文档。
		runtime.version = presentation.Version
		runtime.renderVersion = 0
		runtime.bitmap = nil
		runtime.bitmapErr = ""
		runtime.thumbBitmaps = map[int]*pptxThumbBitmap{}
		runtime.pageInput = ""
		runtime.pageInputPage = 0
		runtime.selectionMode = false
		runtime.selected = nil
		runtime.aiEditing = false
		runtime.comment = ui.NewTextBuffer("")
		runtime.selection = pptxSelection{anchor: -1, focus: -1}
		runtime.copyPending, runtime.copyQueued = "", false
		runtime.linkPending, runtime.targetPage = "", 0
		runtime.notice, runtime.elementError = "", ""
	}
	if runtime.copyQueued {
		text := runtime.copyPending
		runtime.copyPending, runtime.copyQueued = "", false
		c.WriteClipboard(text)
		c.Toast("已复制选中文本")
	}
	if href := runtime.linkPending; href != "" {
		runtime.linkPending = ""
		if safe := contracts.SanitizeOfficeHref(href); safe != "" && !strings.HasPrefix(safe, "#") {
			c.OpenURL(safe)
		}
	}
	if runtime.targetPage > 0 {
		target := runtime.targetPage
		runtime.targetPage = 0
		if v.deps.Preview != nil {
			v.deps.Preview.SetPresentationPage(tab.WorkspaceKey, tab.SourcePath, target)
		}
	}
	if presentation.Error != "" {
		v.pptxErrorState(c, palette, tab, presentation)
		return
	}
	if presentation.Loading {
		v.hint(c, palette, "正在读取 PPTX 文档…")
		return
	}
	if !presentation.Ready {
		v.hint(c, palette, "PPTX 文档尚未就绪。")
		return
	}
	pageIndex := presentation.CurrentPage()
	if pageIndex < 0 {
		v.hint(c, palette, "PPTX 没有可显示的页面。")
		return
	}
	ui.Column(c).Grow(1).FillWidth().Justify(ui.Start).Gap(float32(tokens.Space1)).Children(func() {
		ui.Row(c).Grow(1).FillWidth().AlignItems(ui.Stretch).Gap(float32(tokens.Space2)).Children(func() {
			v.pptxThumbnailColumn(c, palette, tab, presentation)
			ui.Column(c).Grow(1).Children(func() {
				v.pptxMainPage(c, palette, tab, presentation, pageIndex, runtime)
			})
		})
	})
}

func (v *View) pptxThumbnailColumn(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	presentation contracts.PptxPreviewView) {
	runtime := v.pptxRuntime(tab.ID)
	const thumbWidth float32 = 88
	if presentation.Model.Width <= 0 {
		return
	}
	scale := float64(thumbWidth) / presentation.Model.Width
	imageHeight := float32(scale * presentation.Model.Height)
	itemHeight := imageHeight + 24
	ui.Column(c).Width(float32(112)).Grow(1).
		Background(palette.MustColor(tokens.ColorSurface)).Children(func() {
		scroll := ui.Scroll(c).Grow(1).FillWidth().TrackScroll(&runtime.thumbScroll).Children(func() {
			ui.Column(c).FillWidth().Padding(float32(tokens.Space2)).
				Gap(float32(tokens.Space1)).Children(func() {
				viewport := runtime.thumbViewport.H
				if viewport <= 0 {
					viewport = 900
				}
				start := int(math.Max(0, float64(runtime.thumbScroll.Y-200)/float64(itemHeight)))
				end := int(math.Min(float64(len(presentation.Model.Pages)),
					float64(runtime.thumbScroll.Y+viewport+200)/float64(itemHeight)+1))
				for index := start; index < end; index++ {
					v.pptxThumbnailItem(c, palette, tab, presentation, runtime, index,
						thumbWidth, imageHeight, itemHeight, scale)
				}
			})
		})
		runtime.thumbViewport = scroll.Bounds()
	})
}

func (v *View) pptxThumbnailItem(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	presentation contracts.PptxPreviewView, runtime *pptxViewRuntime, index int,
	width, imageHeight, itemHeight float32, scale float64) {
	selected := index == presentation.Page-1
	background := palette.MustColor(tokens.ColorCard)
	if selected {
		background = palette.MustColor(tokens.ColorSelected)
	}
	if v.deps.Preview != nil {
		v.deps.Preview.RequestPresentationThumbnail(tab.WorkspaceKey, tab.SourcePath, index, scale)
	}
	entry := runtime.thumbBitmaps[index]
	if render, ok := presentation.Thumbnails[index]; ok &&
		(entry == nil || entry.dataLen != len(render.PNG)) {
		entry = &pptxThumbBitmap{dataLen: len(render.PNG)}
		entry.source, _ = ui.DecodeImage(render.PNG)
		if entry.source == nil {
			entry.err = "缩略图解码失败"
		}
		runtime.thumbBitmaps[index] = entry
	}
	ui.Column(c).Width(width).Height(itemHeight).Padding(float32(tokens.Space1)).
		Radius(float32(tokens.RadiusMD)).Background(background).
		OnClick(func() {
			if v.deps.Preview != nil {
				v.deps.Preview.SetPresentationPage(tab.WorkspaceKey, tab.SourcePath, index+1)
			}
		}).Children(func() {
		if entry != nil && entry.source != nil {
			ui.Image(c, entry.source).Size(width-8, imageHeight).Fit(ui.FillBox)
		} else {
			message := fmt.Sprint(index + 1)
			if messageText, ok := presentation.ThumbErrors[index]; ok {
				message = "渲染失败"
				_ = messageText
			}
			ui.Column(c).Width(width - 8).Height(imageHeight).
				Background(palette.MustColor(tokens.ColorSurface)).Center().Children(func() {
				v.hint(c, palette, message)
			})
		}
		ui.Text(c, strconv.Itoa(index+1)).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
	})
}

func (v *View) pptxToolbar(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	presentation contracts.PptxPreviewView, width float32) {
	runtime := v.pptxRuntime(tab.ID)
	page := presentation.Page
	pageCount := len(presentation.Model.Pages)
	if runtime.pageInput == "" || runtime.pageInputPage != page {
		runtime.pageInput = strconv.Itoa(page)
		runtime.pageInputPage = page
	}
	ui.Column(c).Width(width).Padding(float32(tokens.Space1)).
		Gap(float32(tokens.Space1)).Children(func() {
		ui.Row(c).Width(width).Gap(float32(tokens.Space1)).Children(func() {
			if controls.Button(c, controls.ButtonOptions{
				Label: "上一页", ParentRadius: tokens.RadiusMD, Palette: &palette, Disabled: page <= 1,
			}) {
				v.setPptxPage(tab, page-1)
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "下一页", ParentRadius: tokens.RadiusMD, Palette: &palette, Disabled: page >= pageCount,
			}) {
				v.setPptxPage(tab, page+1)
			}
		})
		ui.Row(c).Width(width).Gap(float32(tokens.Space1)).Children(func() {
			ui.TextInput(c, &runtime.pageInput).Width(48)
			if controls.Button(c, controls.ButtonOptions{
				Label: "跳转", ParentRadius: tokens.RadiusMD, Palette: &palette,
			}) {
				v.commitPptxPageInput(tab, presentation, runtime)
			}
			v.hint(c, palette, fmt.Sprintf("/ %d", pageCount))
		})
		ui.Row(c).Width(width).Gap(float32(tokens.Space1)).Children(func() {
			if controls.Button(c, controls.ButtonOptions{
				Label: "−", Name: "缩小", ParentRadius: tokens.RadiusMD, Palette: &palette,
				Disabled: presentation.ZoomPercent <= contracts.PptxMinZoomPercent,
			}) {
				v.setPptxZoom(tab, presentation, -contracts.PptxZoomStepPercent)
			}
			v.hint(c, palette, fmt.Sprintf("%d%%", presentation.ZoomPercent))
			if controls.Button(c, controls.ButtonOptions{
				Label: "+", Name: "放大", ParentRadius: tokens.RadiusMD, Palette: &palette,
				Disabled: presentation.ZoomPercent >= contracts.PptxMaxZoomPercent,
			}) {
				v.setPptxZoom(tab, presentation, contracts.PptxZoomStepPercent)
			}
		})
		ui.Row(c).Width(width).Gap(float32(tokens.Space1)).Children(func() {
			label := "元素选取"
			if runtime.selectionMode {
				label = "退出选取"
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: label, ParentRadius: tokens.RadiusMD, Palette: &palette,
			}) {
				runtime.selectionMode = !runtime.selectionMode
				runtime.selected = nil
				runtime.aiEditing = false
				runtime.elementError = ""
			}
			exportLabel := "导出 PDF"
			if presentation.Exporting {
				exportLabel = "导出中…"
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: exportLabel, ParentRadius: tokens.RadiusMD, Palette: &palette,
				Disabled: presentation.Exporting,
			}) {
				if v.deps.Preview != nil {
					v.deps.Preview.ExportPresentationPDF(tab.WorkspaceKey, tab.SourcePath)
				}
			}
		})
	})
}

func (v *View) pptxMainPage(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	presentation contracts.PptxPreviewView, pageIndex int, runtime *pptxViewRuntime) {
	model := presentation.Model
	if model.Width <= 0 || model.Height <= 0 {
		v.hint(c, palette, "PPTX 幻灯片尺寸无效。")
		return
	}
	scale := v.pptxDisplayScale(model, runtime.viewport, presentation.ZoomPercent)
	width := float32(model.Width * scale)
	height := float32(model.Height * scale)
	if runtime.renderVersion != presentation.RenderVersion {
		runtime.renderVersion = presentation.RenderVersion
		runtime.bitmap = nil
		runtime.bitmapErr = ""
		if len(presentation.PageRender.PNG) > 0 {
			source, err := ui.DecodeImage(presentation.PageRender.PNG)
			if err != nil || source == nil {
				runtime.bitmapErr = "位图解码失败"
			} else {
				runtime.bitmap = source
			}
		}
	}
	contentWidth := width
	if runtime.viewport.W > contentWidth {
		contentWidth = runtime.viewport.W
	}
	scrollEl := ui.ScrollBoth(c).Grow(1).FillWidth().TrackScroll(&runtime.scroll).Children(func() {
		ui.Column(c).Width(contentWidth).Gap(float32(tokens.Space1)).Children(func() {
			v.pptxToolbar(c, palette, tab, presentation, contentWidth)
			if runtime.selectionMode {
				v.pptxElementActions(c, palette, tab, presentation, runtime)
			}
			page := ui.Column(c).Width(width).Height(height).
				Background(ui.RGBA(255, 255, 255, 1)).
				Label(fmt.Sprintf("PPTX 第 %d 页", pageIndex+1)).
				Focusable().FocusRing(false).Children(func() {
				if runtime.bitmap != nil {
					ui.Image(c, runtime.bitmap).Size(width, height).Fit(ui.FillBox)
				} else {
					message := "正在渲染页面…"
					if presentation.RenderError != "" {
						message = "渲染失败：" + presentation.RenderError
					} else if runtime.bitmapErr != "" {
						message = runtime.bitmapErr
					}
					ui.Column(c).Fill().FillWidth().Center().Children(func() { v.hint(c, palette, message) })
				}
				v.pptxSelectionHighlights(c, palette, presentation, runtime, scale)
				v.pptxElementHighlight(c, palette, presentation, runtime, scale)
			})
			page.HandleInput(func(event ui.InputEvent) bool {
				return v.handlePptxInput(tab, presentation, runtime, scale, event)
			})
			v.pptxStatus(c, palette, tab, presentation)
		})
	})
	if bounds := scrollEl.Bounds(); bounds.W > 0 && bounds.H > 0 {
		runtime.viewport = bounds
	}
}

func (v *View) pptxDisplayScale(model contracts.PptxModel, viewport ui.Rect, zoomPercent int) float64 {
	width, height := float64(viewport.W), float64(viewport.H)
	if width <= 0 {
		width = 900
	}
	if height <= 0 {
		height = 700
	}
	availableWidth := math.Max(1, width-16)
	availableHeight := math.Max(1, height-16)
	fit := math.Min(availableWidth/model.Width, availableHeight/model.Height)
	if fit <= 0 || math.IsNaN(fit) || math.IsInf(fit, 0) {
		fit = 1
	}
	return fit * float64(contracts.ClampPptxZoomPercent(zoomPercent)) / 100
}
