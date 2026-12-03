package workbench

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// 浏览器 toolbar：导航、地址栏、viewport 模式与缩放偏好。

func (v *View) browserToolbar(c *ui.Context, palette theme.Palette, tabID string, view app.BrowserTabView) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		for _, action := range []struct {
			label string
			name  string
			kind  string
			allow bool
		}{
			{"←", "后退", "back", view.CanGoBack},
			{"→", "前进", "forward", view.CanGoForward},
			{"↻", "刷新", "reload", true},
		} {
			if controls.Button(c, controls.ButtonOptions{
				Label: action.label, Name: action.name, Disabled: !action.allow,
				ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.browserHistory(tabID, action.kind)
			}
		}
		draft := v.state.browser.address[tabID]
		focused := v.state.browser.addressFocused[tabID]
		if !focused {
			draft = displayBrowserURL(view.URL)
		}
		input := controls.TextInput(c, &draft, controls.InputOptions{
			Label: "浏览器地址", Placeholder: "输入网址", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}).FillWidth()
		v.state.browser.address[tabID] = draft
		v.state.browser.addressFocused[tabID] = input.Focused()
		if input.Submitted() {
			v.browserNavigate(tabID, draft)
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "打开", Name: "打开网址", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.browserNavigate(tabID, draft)
		}
	})
	ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Wrap().Children(func() {
		preference := view.Preference
		if controls.Button(c, controls.ButtonOptions{
			Label: "正常", Name: "正常视口", Variant: browserVariant(preference.Mode == "normal"),
			ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			preference.Mode = "normal"
			v.browserSetPreference(tabID, preference)
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "响应式", Name: "响应式视口", Variant: browserVariant(preference.Mode == "responsive"),
			ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			preference.Mode = "responsive"
			v.browserSetPreference(tabID, preference)
		}
		if preference.Mode == "responsive" {
			v.browserViewportDraft(c, palette, tabID, preference)
		} else if view.URL != "" && view.URL != "about:blank" {
			if controls.Button(c, controls.ButtonOptions{
				Label: "外部打开", Name: "在外部浏览器打开", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				c.OpenURL(view.URL)
			}
		}
		picking := v.state.browser.picking[tabID]
		if controls.Button(c, controls.ButtonOptions{
			Label: "选取元素", Name: "选取页面元素加入聊天",
			Variant: browserVariant(picking), ParentRadius: tokens.RadiusLG, Palette: &palette,
			Disabled: view.URL == "" || view.URL == "about:blank",
		}) {
			v.state.browser.picking[tabID] = !picking
		}
		if picking {
			v.hint(c, palette, "点击页面元素加入聊天草稿。")
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "设置", Name: "浏览器设置", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.state.browser.settingsOpen[tabID] = !v.state.browser.settingsOpen[tabID]
		}
		if view.Loading {
			v.hint(c, palette, "正在加载…")
		}
	})
}

func browserVariant(active bool) controls.ButtonVariant {
	if active {
		return controls.ButtonPrimary
	}
	return controls.ButtonSecondary
}

func (v *View) browserViewportDraft(c *ui.Context, palette theme.Palette, tabID string, preference app.BrowserViewportPreference) {
	widthDraft := v.state.browser.widthDraft[tabID]
	if !v.state.browser.widthFocused[tabID] {
		widthDraft = strconv.FormatFloat(preference.Width, 'f', 0, 64)
	}
	widthInput := controls.TextInput(c, &widthDraft, controls.InputOptions{
		Label: "视口宽度", ParentRadius: tokens.RadiusLG, Palette: &palette,
	}).Width(64)
	v.state.browser.widthDraft[tabID] = widthDraft
	v.state.browser.widthFocused[tabID] = widthInput.Focused()
	if widthInput.Submitted() {
		v.browserCommitViewport(tabID, preference, widthDraft, "")
	}
	heightDraft := v.state.browser.heightDraft[tabID]
	if !v.state.browser.heightFocused[tabID] {
		heightDraft = strconv.FormatFloat(preference.Height, 'f', 0, 64)
	}
	heightInput := controls.TextInput(c, &heightDraft, controls.InputOptions{
		Label: "视口高度", ParentRadius: tokens.RadiusLG, Palette: &palette,
	}).Width(64)
	v.state.browser.heightDraft[tabID] = heightDraft
	v.state.browser.heightFocused[tabID] = heightInput.Focused()
	if heightInput.Submitted() {
		v.browserCommitViewport(tabID, preference, "", heightDraft)
	}
	zoom := preference.Zoom
	if zoom == "" {
		zoom = "fit"
	}
	controls.Select(c, &zoom, []string{"fit", "50", "75", "100", "125", "150", "200"}, controls.SelectOptions{
		Label: "缩放", ParentRadius: tokens.RadiusLG, Palette: &palette,
	}).Width(72)
	if zoom != preference.Zoom {
		preference.Zoom = zoom
		v.browserSetPreference(tabID, preference)
	}
	if view := v.browserTab(tabID); view != nil && view.URL != "" && view.URL != "about:blank" {
		if controls.Button(c, controls.ButtonOptions{
			Label: "外部", Name: "在外部浏览器打开", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			c.OpenURL(view.URL)
		}
	}
}

func (v *View) browserCommitViewport(tabID string, preference app.BrowserViewportPreference, width, height string) {
	if width != "" {
		value, err := strconv.ParseFloat(strings.TrimSpace(width), 64)
		if err != nil || value < contracts.BrowserMinViewportWidth || value > contracts.BrowserMaxViewportWidth {
			return
		}
		preference.Width = value
	}
	if height != "" {
		value, err := strconv.ParseFloat(strings.TrimSpace(height), 64)
		if err != nil || value < contracts.BrowserMinViewportHeight || value > contracts.BrowserMaxViewportHeight {
			return
		}
		preference.Height = value
	}
	v.browserSetPreference(tabID, preference)
}

func (v *View) browserSetPreference(tabID string, preference app.BrowserViewportPreference) {
	if v.deps.Browser == nil {
		return
	}
	_ = v.deps.Browser.SetPreference(tabID, preference)
}

func (v *View) browserTab(tabID string) *app.BrowserTabView {
	if v.deps.Browser == nil {
		return nil
	}
	view, ok := v.deps.Browser.Tab(tabID)
	if !ok {
		return nil
	}
	return &view
}
