package workbench

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND28 浏览器面板：toolbar + 地址栏 + viewport/zoom + 帧表面 + dialog。
// tab 壳、页面运行态与 Agent 命令归 app.BrowserController；这里只保留输入草稿与帧缓存。

func (v *View) reconcileBrowser(c *ui.Context) {
	if v.deps.Browser == nil || v.deps.Layout == nil {
		return
	}
	workspaceKey, scope, ok := v.activeSidePaneScope()
	if !ok {
		v.deps.Browser.SetVisible("")
		return
	}
	tabs := v.deps.Browser.Tabs(workspaceKey)
	state := v.deps.Layout.SidePane(workspaceKey)
	existing := map[string]bool{}
	if state != nil {
		for _, tab := range state.Tabs {
			if tab.Type == contracts.SidePaneBrowser || tab.Type == contracts.SidePaneBrowserUse {
				existing[tab.ID] = true
			}
		}
	}
	live := map[string]bool{}
	for _, tab := range tabs {
		tabID := "browser:" + tab.ID
		live[tabID] = true
		if existing[tabID] {
			continue
		}
		tabType := contracts.SidePaneBrowser
		if tab.Origin == "agent" {
			tabType = contracts.SidePaneBrowserUse
		}
		v.deps.Layout.OpenSidePaneTab(workspaceKey, contracts.SidePaneTab{
			ID: tabID, Type: tabType, OwnerTaskID: tab.SessionID, WorkspaceKey: workspaceKey,
			SessionID: tab.SessionID, Title: sidePaneTypeLabel(tabType),
		})
	}
	if state != nil {
		for _, tab := range state.Tabs {
			if (tab.Type == contracts.SidePaneBrowser || tab.Type == contracts.SidePaneBrowserUse) &&
				strings.HasPrefix(tab.ID, "browser:") && !live[tab.ID] {
				v.deps.Layout.CloseSidePaneTab(workspaceKey, tab.ID, false)
			}
		}
	}
	if focus := v.deps.Browser.TakeFocusRequest(); focus != "" {
		v.deps.Layout.ActivateSidePaneTab(workspaceKey, "browser:"+focus)
	}
	latest := v.deps.Layout.SidePane(workspaceKey)
	activeID := contracts.ResolveActiveSidePaneTabID(latest, scope, "")
	visible := ""
	if latest != nil {
		for _, tab := range latest.Tabs {
			if tab.ID == activeID && (tab.Type == contracts.SidePaneBrowser || tab.Type == contracts.SidePaneBrowserUse) &&
				strings.HasPrefix(tab.ID, "browser:") {
				visible = strings.TrimPrefix(tab.ID, "browser:")
				break
			}
		}
	}
	v.deps.Browser.SetVisible(visible)
	if failure := v.deps.Browser.TakeOpenError(); failure != "" {
		c.Toast("浏览器打开失败：" + failure)
	}
	for _, notice := range v.deps.Browser.TakeDownloadNotices() {
		message := "已下载 " + notice.Filename
		if notice.Path != "" {
			message += " · " + notice.Path
		}
		c.Toast(message)
	}
}

func (v *View) browserPanel(c *ui.Context, palette theme.Palette, active contracts.SidePaneTab) {
	if v.deps.Browser == nil {
		v.hint(c, palette, "浏览器内容引擎不可用。")
		return
	}
	tabID := strings.TrimPrefix(active.ID, "browser:")
	view, ok := v.deps.Browser.Tab(tabID)
	if !ok {
		v.hint(c, palette, "页面已关闭。")
		return
	}
	ui.Column(c).Fill().FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		v.browserToolbar(c, palette, tabID, view)
		if notice := v.deps.Browser.TakeSettingsNotice(); notice != "" {
			v.hint(c, palette, notice)
		}
		if view.Error != "" {
			v.hint(c, palette, "导航失败："+view.Error)
		}
		if view.Crashed {
			v.browserCrashState(c, palette, tabID, view)
			return
		}
		v.browserSurface(c, palette, tabID, view)
		v.browserPendingDownloads(c, palette, tabID)
	})
	if dialog, has := v.deps.Browser.Dialog(tabID); has {
		v.browserDialog(c, palette, tabID, dialog)
	}
	if v.state.browser.settingsOpen[tabID] {
		v.browserSettingsPanel(c, palette, tabID)
	}
}

func (v *View) browserSurface(c *ui.Context, palette theme.Palette, tabID string, view app.BrowserTabView) {
	source, decodeErr := v.browserFrameSource(tabID, view)
	preference := view.Preference
	last := v.state.browser.surfaces[tabID]
	surfaceW, surfaceH := last.surfaceW, last.surfaceH
	if surfaceW <= 0 || surfaceH <= 0 {
		surfaceW, surfaceH = 600, 400
	}
	cssW, cssH := surfaceW, surfaceH
	displayW, displayH := surfaceW, surfaceH
	if preference.Mode == "responsive" && preference.Width > 0 && preference.Height > 0 {
		cssW, cssH = float32(preference.Width), float32(preference.Height)
		scale := float32(1)
		if preference.Zoom == "" || preference.Zoom == "fit" {
			scale = minFloat(surfaceW/cssW, surfaceH/cssH)
		} else if percent, err := strconv.ParseFloat(preference.Zoom, 32); err == nil {
			scale = float32(percent) / 100
		}
		displayW, displayH = cssW*scale, cssH*scale
	}
	geom := browserSurfaceGeom{
		surfaceW: surfaceW, surfaceH: surfaceH, displayW: displayW, displayH: displayH,
		offsetX: 0, offsetY: 0, cssW: cssW, cssH: cssH,
	}
	var surface ui.Element
	ui.Column(c).Fill().FillWidth().
		Background(palette.MustColor(tokens.ColorSurface)).
		Radius(float32(tokens.RadiusMD)).
		Children(func() {
			if source != nil {
				surface = ui.Column(c).Fill().FillWidth().Children(func() {
					ui.Image(c, source).Size(displayW, displayH).Fit(ui.FillBox)
				})
			} else {
				surface = ui.Column(c).Fill().FillWidth().Center().Children(func() {
					message := "正在加载页面…"
					if decodeErr != "" {
						message = "帧解码失败：" + decodeErr
					}
					v.hint(c, palette, message)
				})
			}
			surface.Focusable().FocusRing(false).HandleInput(func(event ui.InputEvent) bool {
				if v.state.browser.picking[tabID] && event.Kind == ui.InputPointerDown {
					delete(v.state.browser.picking, tabID)
					surface.Focus()
					cssX, cssY := browserCSSPoint(event.X, event.Y, geom)
					v.pickBrowserElement(tabID, view, cssX, cssY)
					return true
				}
				events, ok := browserInputBatch(event, geom)
				if !ok {
					return false
				}
				if event.Kind == ui.InputPointerDown {
					surface.Focus()
				}
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer cancel()
					_ = v.deps.Browser.SendInput(ctx, tabID, events)
				}()
				return true
			})
		})
	bounds := surface.Bounds()
	if bounds.W > 0 && bounds.H > 0 {
		next := geom
		next.surfaceW, next.surfaceH = bounds.W, bounds.H
		if preference.Mode == "responsive" && preference.Width > 0 && preference.Height > 0 {
			cssW, cssH = float32(preference.Width), float32(preference.Height)
			scale := float32(1)
			if preference.Zoom == "" || preference.Zoom == "fit" {
				scale = minFloat(bounds.W/cssW, bounds.H/cssH)
			} else if percent, err := strconv.ParseFloat(preference.Zoom, 32); err == nil {
				scale = float32(percent) / 100
			}
			next.displayW, next.displayH = cssW*scale, cssH*scale
		} else {
			next.displayW, next.displayH = bounds.W, bounds.H
		}
		next.cssW, next.cssH = cssW, cssH
		if preference.Mode != "responsive" {
			next.cssW, next.cssH = bounds.W, bounds.H
		}
		v.state.browser.surfaces[tabID] = next
		v.applyBrowserViewport(tabID, next, view)
	}
}

// applyBrowserViewport 只在 CSS 尺寸变化时下发，避免每帧请求内容进程。
func (v *View) applyBrowserViewport(tabID string, geom browserSurfaceGeom, view app.BrowserTabView) {
	if geom.cssW <= 0 || geom.cssH <= 0 {
		return
	}
	viewport := contracts.BrowserViewport{Width: float64(geom.cssW), Height: float64(geom.cssH), DPR: 1}
	if view.Viewport.Width == viewport.Width && view.Viewport.Height == viewport.Height && view.Viewport.DPR == viewport.DPR {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = v.deps.Browser.SetViewport(ctx, tabID, viewport)
	}()
}

func (v *View) browserFrameSource(tabID string, view app.BrowserTabView) (ui.ImageSource, string) {
	entry := v.state.browser.frames[tabID]
	if entry != nil && entry.seq == view.FrameSeq {
		return entry.source, entry.err
	}
	entry = &browserFrameEntry{seq: view.FrameSeq}
	if _, jpeg, ok := v.deps.Browser.Frame(tabID); ok {
		source, err := ui.DecodeImage(jpeg)
		if err != nil || source == nil {
			entry.err = fmt.Sprintf("%v", err)
		} else {
			entry.source = source
		}
	}
	v.state.browser.frames[tabID] = entry
	return entry.source, entry.err
}

func (v *View) browserCrashState(c *ui.Context, palette theme.Palette, tabID string, view app.BrowserTabView) {
	v.hint(c, palette, "页面已崩溃。")
	ui.Row(c).Gap(float32(tokens.Space1)).Children(func() {
		if controls.Button(c, controls.ButtonOptions{
			Label: "重新加载", Name: "重新加载页面", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.browserNavigate(tabID, view.URL)
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "关闭", Name: "关闭页面", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = v.deps.Browser.CloseTab(ctx, tabID)
			}()
		}
	})
}

func (v *View) browserDialog(c *ui.Context, palette theme.Palette, tabID string, dialog contracts.BrowserDialog) {
	ui.Column(c).FillWidth().Padding(float32(tokens.Space2)).
		Background(palette.MustColor(tokens.ColorCard)).
		Radius(float32(tokens.RadiusMD)).
		Gap(float32(tokens.Space1)).
		Children(func() {
			title := "页面提示"
			switch dialog.Type {
			case "confirm":
				title = "页面确认"
			case "prompt":
				title = "页面输入"
			case "beforeunload":
				title = "离开页面？"
			}
			ui.Text(c, title).Bold().TextColor(palette.MustColor(tokens.ColorForeground))
			v.hint(c, palette, dialog.Message)
			prompt := v.state.browser.promptDraft[tabID]
			if dialog.Type == "prompt" {
				if prompt == "" {
					prompt = dialog.DefaultPrompt
				}
				controls.TextInput(c, &prompt, controls.InputOptions{
					Label: "弹窗输入", ParentRadius: tokens.RadiusLG, Palette: &palette,
				}).FillWidth()
				v.state.browser.promptDraft[tabID] = prompt
			}
			ui.Row(c).Gap(float32(tokens.Space1)).Children(func() {
				if controls.Button(c, controls.ButtonOptions{
					Label: "接受", Name: "接受弹窗", ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					text := ""
					if dialog.Type == "prompt" {
						text = prompt
					}
					delete(v.state.browser.promptDraft, tabID)
					go func() {
						ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
						defer cancel()
						_ = v.deps.Browser.HandleDialog(ctx, tabID, true, text)
					}()
				}
				if controls.Button(c, controls.ButtonOptions{
					Label: "取消", Name: "取消弹窗", ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					delete(v.state.browser.promptDraft, tabID)
					go func() {
						ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
						defer cancel()
						_ = v.deps.Browser.HandleDialog(ctx, tabID, false, "")
					}()
				}
			})
		})
}

func (v *View) browserNavigate(tabID, address string) {
	target := normalizeBrowserAddress(address)
	if target == "" || v.deps.Browser == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), contracts.BrowserCommandTimeout)
		defer cancel()
		_, _ = v.deps.Browser.Navigate(ctx, tabID, target)
	}()
}

func (v *View) browserHistory(tabID, action string) {
	if v.deps.Browser == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), contracts.BrowserCommandTimeout)
		defer cancel()
		_, _ = v.deps.Browser.History(ctx, tabID, action)
	}()
}

func displayBrowserURL(raw string) string {
	if raw == "about:blank" {
		return ""
	}
	return raw
}

func normalizeBrowserAddress(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	if strings.Contains(value, "://") || strings.HasPrefix(value, "about:") {
		return value
	}
	return "https://" + value
}

func minFloat(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}
