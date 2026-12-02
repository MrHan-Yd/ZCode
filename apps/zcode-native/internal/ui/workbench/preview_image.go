package workbench

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// 图片预览：解码缓存按 tab + ImageVersion 失效；缩放只改变显示倍率，不改文件。

type previewImageRuntime struct {
	version uint64
	source  ui.ImageSource
	err     string
}

func (v *View) previewImagePanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	view contracts.FilePreviewView) {
	if view.ImageLoading && !view.ImageLoaded {
		v.hint(c, palette, "正在读取图片…")
		return
	}
	if view.ImageError != "" {
		v.previewErrorState(c, palette, view.ImageErrKind, view.ImageError, func() {
			v.deps.Preview.ReloadSource(tab.WorkspaceKey, view.SourceType, tab.SourcePath)
		})
		return
	}
	if !view.ImageLoaded {
		v.hint(c, palette, "图片尚未加载。")
		return
	}
	runtime := v.previewImageRuntime(tab.ID, view)
	if runtime.err != "" {
		v.hint(c, palette, "图片解码失败："+runtime.err)
		return
	}
	width, height := ui.ImageSize(runtime.source)
	zoom := v.state.preview.zoom[tab.ID]
	ui.Column(c).Fill().FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		ui.Column(c).Fill().FillWidth().
			Background(palette.MustColor(tokens.ColorSurface)).
			Radius(float32(tokens.RadiusMD)).Children(func() {
			if zoom <= 0 {
				ui.Image(c, runtime.source).Fill().Fit(ui.Contain)
				return
			}
			ui.ScrollBoth(c).Fill().FillWidth().Children(func() {
				ui.Image(c, runtime.source).
					Size(width*zoom, height*zoom).
					Fit(ui.FillBox)
			})
		})
		v.hint(c, palette, fmt.Sprintf("%.0f×%.0f · %s · %s",
			width, height, formatFileSize(view.ImageTotalBytes), languageLabel(view.ImageMediaType)))
	})
}

func (v *View) previewImageRuntime(tabID string, view contracts.FilePreviewView) *previewImageRuntime {
	entry := v.state.preview.images[tabID]
	if entry != nil && entry.version == view.ImageVersion {
		return entry
	}
	entry = &previewImageRuntime{version: view.ImageVersion}
	source, err := ui.DecodeImage(view.ImageData)
	if err != nil || source == nil {
		message := "未知错误"
		if err != nil {
			message = err.Error()
		}
		entry.err = message
	} else {
		entry.source = source
	}
	v.state.preview.images[tabID] = entry
	return entry
}

func (v *View) previewZoomActions(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	view contracts.FilePreviewView) {
	zoom := v.state.preview.zoom[tab.ID]
	label := "适应"
	if zoom > 0 {
		label = fmt.Sprintf("%d%%", int(zoom*100+0.5))
	}
	ui.Text(c, "缩放 "+label).
		FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
		TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
	if controls.Button(c, controls.ButtonOptions{
		Label: "适应", ParentRadius: tokens.RadiusMD, Palette: &palette, Disabled: zoom <= 0,
	}) {
		v.state.preview.zoom[tab.ID] = 0
	}
	if controls.Button(c, controls.ButtonOptions{
		Label: "100%", ParentRadius: tokens.RadiusMD, Palette: &palette, Disabled: zoom == 1,
	}) {
		v.state.preview.zoom[tab.ID] = 1
	}
	if controls.Button(c, controls.ButtonOptions{
		Label: "缩小", ParentRadius: tokens.RadiusMD, Palette: &palette, Disabled: zoom > 0 && zoom <= 0.25,
	}) {
		v.state.preview.zoom[tab.ID] = clampPreviewZoom(zoom - 0.25)
	}
	if controls.Button(c, controls.ButtonOptions{
		Label: "放大", ParentRadius: tokens.RadiusMD, Palette: &palette, Disabled: zoom >= 4,
	}) {
		v.state.preview.zoom[tab.ID] = clampPreviewZoom(zoom + 0.25)
	}
}

func clampPreviewZoom(zoom float32) float32 {
	if zoom < 0.25 {
		return 0.25
	}
	if zoom > 4 {
		return 4
	}
	return zoom
}
