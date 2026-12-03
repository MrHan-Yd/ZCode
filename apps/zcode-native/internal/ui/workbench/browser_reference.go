package workbench

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// 浏览器引用、危险下载确认与元素 picker。

// browserPendingDownloads 对危险扩展名的下载先询问；确认后才写入用户下载目录。
func (v *View) browserPendingDownloads(c *ui.Context, palette theme.Palette, tabID string) {
	if v.deps.Browser == nil {
		return
	}
	for _, pending := range v.deps.Browser.PendingDownloads() {
		if pending.TabID != tabID {
			continue
		}
		ui.Column(c).FillWidth().Padding(float32(tokens.Space2)).
			Background(palette.MustColor(tokens.ColorCard)).
			Radius(float32(tokens.RadiusMD)).Gap(float32(tokens.Space1)).
			Children(func() {
				v.hint(c, palette, "下载可能不安全："+pending.Filename)
				ui.Row(c).Gap(float32(tokens.Space1)).Children(func() {
					if controls.Button(c, controls.ButtonOptions{
						Label: "保留", Name: "保留下载", ParentRadius: tokens.RadiusLG, Palette: &palette,
					}) {
						v.deps.Browser.ResolveDownload(pending.Path, true)
					}
					if controls.Button(c, controls.ButtonOptions{
						Label: "放弃", Name: "放弃下载", ParentRadius: tokens.RadiusLG, Palette: &palette,
					}) {
						v.deps.Browser.ResolveDownload(pending.Path, false)
					}
				})
			})
	}
}

// pickBrowserElement 把点击命中的 DOM 元素写成 web-element 引用；不把像素矩形当元素身份。
func (v *View) pickBrowserElement(tabID string, view app.BrowserTabView, cssX, cssY float64) {
	if v.deps.Browser == nil || v.deps.Drafts == nil {
		return
	}
	scope, ok := v.draftScopeForWorkspace(view.WorkspaceKey)
	if !ok {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		raw, err := v.deps.Browser.ElementInfo(ctx, tabID, cssX, cssY)
		if err != nil || len(raw) == 0 {
			return
		}
		var element struct {
			Tag      string `json:"tag"`
			Role     string `json:"role"`
			Name     string `json:"name"`
			Text     string `json:"text"`
			Selector string `json:"selector"`
		}
		if json.Unmarshal(raw, &element) != nil {
			return
		}
		tag := strings.ToLower(strings.TrimSpace(element.Tag))
		if tag == "" {
			return
		}
		label := tag
		if name := firstNonEmptyUI(element.Name, element.Text, view.Title); name != "" {
			label = tag + " · " + name
		}
		v.deps.Drafts.AddReference(scope, contracts.DraftReference{
			Kind: contracts.ReferenceKindWebElement, Label: label, Destination: view.URL,
			Context: &contracts.ReferenceContext{
				PageURL: view.URL, PageTitle: view.Title, TagName: tag, Role: element.Role,
				AccessibleName: element.Name, Selector: element.Selector, Text: element.Text,
			},
		})
	}()
}

func firstNonEmptyUI(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func (v *View) browserSettingsPanel(c *ui.Context, palette theme.Palette, tabID string) {
	if v.deps.Browser == nil {
		return
	}
	ui.Column(c).FillWidth().Padding(float32(tokens.Space2)).
		Background(palette.MustColor(tokens.ColorCard)).
		Radius(float32(tokens.RadiusMD)).Gap(float32(tokens.Space1)).
		Children(func() {
			ui.Text(c, "浏览器设置").Bold().TextColor(palette.MustColor(tokens.ColorForeground))
			agent := "已启用"
			if !v.deps.Browser.UseAgentBrowser() {
				agent = "已停用"
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "Agent 浏览器：" + agent, Name: "切换 Agent 浏览器",
				ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				_ = v.deps.Browser.SetUseAgentBrowser(!v.deps.Browser.UseAgentBrowser())
			}
			cert := "系统校验"
			if v.deps.Browser.CertificateMode() == "accept-all" {
				cert = "接受全部证书"
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "证书：" + cert, Name: "切换证书策略",
				ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				mode := "accept-all"
				if v.deps.Browser.CertificateMode() == "accept-all" {
					mode = "system"
				}
				go func() {
					_ = v.deps.Browser.SetCertificateMode(mode)
				}()
			}
			ui.Row(c).Gap(float32(tokens.Space1)).Wrap().Children(func() {
				if controls.Button(c, controls.ButtonOptions{
					Label: "清缓存", Name: "清除浏览器缓存", ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					go func() {
						ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
						defer cancel()
						_ = v.deps.Browser.ClearBrowserData(ctx, false)
					}()
				}
				label := "清全部"
				if v.state.browser.clearAllArmed[tabID] {
					label = "确认清全部"
				}
				if controls.Button(c, controls.ButtonOptions{
					Label: label, Name: "清除浏览器全部数据", ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					if !v.state.browser.clearAllArmed[tabID] {
						v.state.browser.clearAllArmed[tabID] = true
					} else {
						delete(v.state.browser.clearAllArmed, tabID)
						go func() {
							ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
							defer cancel()
							_ = v.deps.Browser.ClearBrowserData(ctx, true)
						}()
					}
				}
				if controls.Button(c, controls.ButtonOptions{
					Label: "导入 Chrome", Name: "从 Chrome 导入 Cookie", ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					go func() {
						ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
						defer cancel()
						_, _ = v.deps.Browser.ImportChromeData(ctx)
					}()
				}
				if controls.Button(c, controls.ButtonOptions{
					Label: "关闭", Name: "关闭浏览器设置", ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					delete(v.state.browser.settingsOpen, tabID)
				}
			})
		})
}
