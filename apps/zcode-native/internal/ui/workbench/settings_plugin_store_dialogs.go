package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func (v *View) pluginSourcesDialog(c *ui.Context, p theme.Palette, snapshot app.PluginStoreSnapshot) {
	v.pluginDialogCard(c, p, func() {
		ui.Row(c).FillWidth().Children(func() {
			v.settingsLabel(c, p, v.settingsText("市场源", "Marketplace sources"), tokens.UIFontBase)
			ui.Column(c).Fill()
			if v.settingsButton(c, p, v.settingsText("关闭", "Close"), "", false) {
				v.state.settings.plugins.sourcesOpen = false
			}
		})
		sources := append([]contracts.PluginMarketplace(nil), snapshot.Overview.Marketplaces...)
		contracts.SortMarketplaceSources(sources)
		if len(sources) == 0 {
			v.settingsLabel(c, p, v.settingsText("尚未配置市场源。", "No marketplace sources configured."), tokens.UIFontSM)
			return
		}
		busy := snapshot.Busy != ""
		for _, source := range sources {
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				meta := fmt.Sprintf("%s · %d", source.Name, source.PluginCount)
				if source.LastUpdated != "" {
					meta += " · " + source.LastUpdated
				}
				v.settingsLabel(c, p, meta, tokens.UIFontSM)
				if source.RefreshFailure != nil {
					v.settingsLabel(c, p, v.settingsText("刷新失败：", "Refresh failed: ")+source.RefreshFailure.Message, tokens.UIFontXS)
				}
				ui.Column(c).Fill()
				if v.settingsNamedButton(c, p, v.settingsText("刷新", "Refresh"), "刷新市场 "+source.ID, busy) {
					v.deps.Plugins.RefreshMarketplace(source.ID)
				}
				if !contracts.IsPublicPluginMarketplace(source.ID) {
					if v.settingsNamedButton(c, p, v.settingsText("移除", "Remove"), "移除市场 "+source.ID, busy) {
						v.deps.Plugins.RemoveMarketplace(source.ID)
					}
				}
			})
		}
	})
}

func (v *View) pluginAddSourceDialog(c *ui.Context, p theme.Palette, snapshot app.PluginStoreSnapshot) {
	s := &v.state.settings.plugins
	v.pluginDialogCard(c, p, func() {
		v.settingsLabel(c, p, v.settingsText("新建市场源", "New marketplace source"), tokens.UIFontBase)
		v.settingsLabel(c, p, v.settingsText(
			"支持 git/GitHub 地址、URL 或本地目录。",
			"Accepts a git/GitHub address, URL or local directory."), tokens.UIFontSM)
		controls.TextInput(c, &s.addSource, controls.InputOptions{
			Label:       v.settingsText("市场源地址", "Marketplace source"),
			Placeholder: v.settingsText("https://… 或本地目录", "https://… or a local directory"),
			Palette:     &p,
		})
		if s.addSourceError != "" {
			v.settingsLabel(c, p, s.addSourceError, tokens.UIFontSM)
		}
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			busy := snapshot.Busy != ""
			if v.settingsButton(c, p, v.settingsText("添加", "Add"), "", busy || strings.TrimSpace(s.addSource) == "") {
				if strings.TrimSpace(s.addSource) != "" {
					v.deps.Plugins.AddMarketplace(s.addSource)
					s.addSource = ""
					s.addSourceOpen = false
					s.addSourceError = ""
				}
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", false) {
				s.addSourceOpen = false
				s.addSourceError = ""
			}
		})
	})
}

func (v *View) pluginUninstallDialog(c *ui.Context, p theme.Palette, snapshot app.PluginStoreSnapshot) {
	s := &v.state.settings.plugins
	items := contracts.BuildPluginStoreItems(snapshot.Overview, snapshot.MarketplaceAvailabilityKnown)
	var target *contracts.PluginStoreItem
	for index := range items {
		if items[index].ID == s.uninstallID {
			target = &items[index]
			break
		}
	}
	v.pluginDialogCard(c, p, func() {
		if target == nil {
			v.settingsLabel(c, p, v.settingsText("插件已不存在。", "The plugin no longer exists."), tokens.UIFontSM)
			if v.settingsButton(c, p, v.settingsText("关闭", "Close"), "", false) {
				s.uninstallID = ""
			}
			return
		}
		name := contracts.PluginDisplayName(*target, v.settingsUILocale())
		v.settingsLabel(c, p, v.settingsText("卸载插件", "Uninstall plugin"), tokens.UIFontBase)
		v.settingsLabel(c, p, v.settingsText("确定卸载 ", "Uninstall ")+name+"？", tokens.UIFontSM)
		busy := snapshot.Busy != ""
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("确认卸载", "Uninstall"), "", busy) {
				v.deps.Plugins.Uninstall(target.ID)
				s.uninstallID = ""
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", false) {
				s.uninstallID = ""
			}
		})
	})
}

func (v *View) pluginDialogCard(c *ui.Context, p theme.Palette, build func()) {
	ui.Column(c).FillWidth().Padding(float32(tokens.Space4)).Gap(float32(tokens.Space2)).
		Radius(float32(tokens.RadiusXL)).Background(p.MustColor(tokens.ColorCard)).Children(build)
}

// pluginPrefillPrompt 关闭设置并把 canonical plugin mention 写入当前 workspace
// 的 root 草稿；只预填，不发送。
func (v *View) pluginPrefillPrompt(item contracts.PluginStoreItem) {
	v.pluginPrefillText(item, "")
}

// pluginPrefillExamplePrompt 是示例提示词入口：mention + 该条提示词。
func (v *View) pluginPrefillExamplePrompt(item contracts.PluginStoreItem, prompt string) {
	v.pluginPrefillText(item, prompt)
}

func (v *View) pluginPrefillText(item contracts.PluginStoreItem, prompt string) {
	if v.deps.Drafts == nil {
		return
	}
	scope, ok := v.activePaneScope()
	if !ok {
		return
	}
	root := contracts.NewDraftScope(scope, "")
	name := contracts.PluginDisplayName(item, v.settingsUILocale())
	text := contracts.BuildPluginMentionMarkdown(name, item.ID)
	if trimmed := strings.TrimSpace(prompt); trimmed != "" {
		text += " " + trimmed
	}
	v.deps.Drafts.Update(root, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		existing := strings.TrimSpace(draft.Text)
		if existing == "" {
			draft.Text = text
		} else {
			draft.Text = text + "\n" + existing
		}
		return draft
	})
	v.closeSettings()
}
