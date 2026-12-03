package workbench

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// 媒体预览：播放器按 tab 常驻；隐藏只停止绘制，不销毁位置/音量等状态。

// MediaPlayer 是视频/音频共用的最小播放控制面；由引擎适配器实现。
type MediaPlayer interface {
	Play()
	Pause()
	Playing() bool
	Position() time.Duration
	Duration() time.Duration
	Seek(time.Duration)
	SetVolume(float64)
	Volume() float64
	SetMuted(bool)
	Muted() bool
	Err() error
	Size() (int, int)
	Close()
	// VideoPlayer 只为视频返回底层播放器；音频返回 nil。
	VideoPlayer() *ui.VideoPlayer
}

// MediaPlayerFactory 创建播放器；测试可注入 fake。
type MediaPlayerFactory func(contracts.MediaPreviewPreparation, contracts.PreviewMediaKind) (MediaPlayer, error)

type previewMediaRuntime struct {
	key       string
	kind      contracts.PreviewMediaKind
	player    MediaPlayer
	err       string
	scrub     float64
	scrubInit bool
	volume    float64
	volInit   bool
}

// Close 释放播放器；重复调用安全。
func (r *previewMediaRuntime) Close() {
	if r != nil && r.player != nil {
		r.player.Close()
		r.player = nil
	}
}

func (v *View) previewMediaPanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	view contracts.FilePreviewView) {
	if view.MediaLoading && !view.MediaReady {
		v.hint(c, palette, "正在准备媒体…")
		return
	}
	if view.MediaError != "" {
		v.previewErrorState(c, palette, view.MediaErrKind, view.MediaError, func() {
			v.deps.Preview.ReloadSource(tab.WorkspaceKey, view.SourceType, tab.SourcePath)
		})
		return
	}
	if !view.MediaReady {
		v.hint(c, palette, "媒体尚未就绪。")
		return
	}
	runtime := v.previewMediaRuntime(tab.ID, view)
	if runtime.err != "" {
		v.hint(c, palette, "播放器不可用："+runtime.err)
		return
	}
	ui.Column(c).Fill().FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		if runtime.kind == contracts.PreviewMediaVideo && runtime.player.VideoPlayer() != nil {
			ui.Column(c).Fill().FillWidth().
				Background(palette.MustColor(tokens.ColorSurface)).
				Radius(float32(tokens.RadiusMD)).Children(func() {
				ui.Video(c, runtime.player.VideoPlayer()).Fill().Fit(ui.Contain)
			})
		} else {
			v.audioMediaCard(c, palette, view)
		}
		v.mediaControls(c, palette, runtime)
		v.mediaMetadata(c, palette, view, runtime)
	})
	if runtime.player.Playing() {
		c.After(200 * time.Millisecond)
	}
}

func (v *View) audioMediaCard(c *ui.Context, palette theme.Palette, view contracts.FilePreviewView) {
	ui.Column(c).FillWidth().Height(160).
		Background(palette.MustColor(tokens.ColorSurface)).
		Radius(float32(tokens.RadiusMD)).Center().Children(func() {
		ui.Text(c, "音频").
			FontSize(float32(tokens.UIFontSize(tokens.UIFontLG, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground))
		ui.Text(c, languageLabel(view.MediaPreparation.MediaType)).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
	})
}

func (v *View) mediaControls(c *ui.Context, palette theme.Palette, runtime *previewMediaRuntime) {
	player := runtime.player
	position := player.Position().Seconds()
	duration := player.Duration().Seconds()
	if duration < 0 {
		duration = 0
	}
	if !runtime.scrubInit {
		runtime.scrub = position
		runtime.scrubInit = true
	}
	if math.Abs(runtime.scrub-position) <= 0.3 {
		runtime.scrub = position
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Wrap().Children(func() {
		label := "播放"
		if player.Playing() {
			label = "暂停"
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: label, ParentRadius: tokens.RadiusMD, Palette: &palette,
		}) {
			if player.Playing() {
				player.Pause()
			} else {
				player.Play()
			}
		}
		ui.Text(c, formatMediaTime(player.Position())).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		ui.Slider(c, &runtime.scrub, 0, math.Max(duration, 0.01)).
			Width(220).Height(20)
		ui.Text(c, formatMediaTime(player.Duration())).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		if math.Abs(runtime.scrub-position) > 0.3 {
			player.Seek(time.Duration(runtime.scrub * float64(time.Second)))
		}
	})
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Wrap().Children(func() {
		if !runtime.volInit {
			runtime.volume = player.Volume()
			runtime.volInit = true
		}
		ui.Text(c, "音量").
			FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		ui.Slider(c, &runtime.volume, 0, 1).Width(120).Height(20)
		if math.Abs(runtime.volume-player.Volume()) > 0.01 {
			player.SetVolume(runtime.volume)
		}
		muted := player.Muted()
		controls.Toggle(c, &muted, controls.ToggleOptions{
			Label: "静音", ParentRadius: tokens.RadiusMD,
		})
		if muted != player.Muted() {
			player.SetMuted(muted)
			runtime.volume = player.Volume()
		}
	})
	if runtime.player.Err() != nil {
		v.hint(c, palette, "播放失败："+runtime.player.Err().Error())
	}
}

func (v *View) mediaMetadata(c *ui.Context, palette theme.Palette, view contracts.FilePreviewView,
	runtime *previewMediaRuntime) {
	details := fmt.Sprintf("%s · %s · %s",
		languageLabel(string(view.MediaKind)),
		languageLabel(view.MediaPreparation.MediaType),
		formatFileSize(view.MediaPreparation.Size))
	if width, height := runtime.player.Size(); width > 0 && height > 0 {
		details += fmt.Sprintf(" · %d×%d", width, height)
	}
	v.hint(c, palette, details)
}

func (v *View) previewMediaRuntime(tabID string, view contracts.FilePreviewView) *previewMediaRuntime {
	preparation := view.MediaPreparation
	key := fmt.Sprintf("%d|%s|%s|%d|%d", view.MediaVersion, preparation.Kind, preparation.Path,
		len(preparation.Data), preparation.Size)
	if entry := v.state.preview.media[tabID]; entry != nil {
		if entry.key == key {
			return entry
		}
		entry.Close()
		delete(v.state.preview.media, tabID)
	}
	entry := &previewMediaRuntime{key: key, kind: view.MediaKind}
	factory := v.deps.NewMediaPlayer
	if factory == nil {
		factory = newDefaultMediaPlayer
	}
	player, err := factory(preparation, view.MediaKind)
	if err != nil {
		entry.err = err.Error()
	} else {
		entry.player = player
	}
	v.state.preview.media[tabID] = entry
	return entry
}

func formatMediaTime(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	seconds := int(d / time.Second)
	minutes := seconds / 60
	seconds %= 60
	hours := minutes / 60
	minutes %= 60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}
	return fmt.Sprintf("%d:%02d", minutes, seconds)
}

// SetToggleFullscreen 注入窗口全屏动作；窗口创建后由入口接线。
func (v *View) SetToggleFullscreen(fn func()) {
	if v != nil {
		v.deps.ToggleFullscreen = fn
	}
}

// togglePreviewImmersive 切换预览沉浸布局并同步窗口全屏。
func (v *View) togglePreviewImmersive(tabID string) {
	v.state.preview.immersive[tabID] = !v.state.preview.immersive[tabID]
	if v.deps.ToggleFullscreen != nil {
		v.deps.ToggleFullscreen()
	}
}

// releaseCodeViewerTab 关闭预览标签：释放读取状态、图片缓存与播放器。
func (v *View) releaseCodeViewerTab(tab contracts.SidePaneTab) {
	if v.deps.Preview != nil && tab.SourcePath != "" {
		v.deps.Preview.CloseSource(tab.WorkspaceKey, tab.SourceType, tab.SourcePath)
	}
	if v.state.preview.immersive[tab.ID] {
		v.state.preview.immersive[tab.ID] = false
		if v.deps.ToggleFullscreen != nil {
			v.deps.ToggleFullscreen()
		}
	}
	v.releasePreviewRuntimes(tab.ID)
}

// releasePreviewRuntimes 释放指定 tab 的图片缓存与播放器；隐藏标签不调用。
func (v *View) releasePreviewRuntimes(tabID string) {
	v.releaseOfficeRuntime(tabID)
	v.releasePptxRuntime(tabID)
	if entry := v.state.preview.media[tabID]; entry != nil {
		entry.Close()
		delete(v.state.preview.media, tabID)
	}
	delete(v.state.preview.images, tabID)
	delete(v.state.preview.modes, tabID)
	delete(v.state.preview.wrap, tabID)
	delete(v.state.preview.fontSize, tabID)
	delete(v.state.preview.zoom, tabID)
	delete(v.state.preview.immersive, tabID)
	delete(v.state.preview.lists, tabID)
	delete(v.state.preview.anchorApplied, tabID)
	delete(v.state.preview.pdfScroll, tabID)
	delete(v.state.preview.pdfPageInput, tabID)
	delete(v.state.preview.pdfInputPage, tabID)
	delete(v.state.preview.pdfInputFocus, tabID)
	delete(v.state.preview.pdfSelection, tabID)
	delete(v.state.preview.pdfBitmaps, tabID)
	delete(v.state.preview.pdfViewport, tabID)
	delete(v.state.preview.pdfCopyPending, tabID)
	delete(v.state.preview.pdfLinkPending, tabID)
}
