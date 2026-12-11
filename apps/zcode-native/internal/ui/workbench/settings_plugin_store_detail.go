package workbench

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func (v *View) pluginDetailView(c *ui.Context, p theme.Palette, snapshot app.PluginStoreSnapshot, item contracts.PluginStoreItem) {
	s := &v.state.settings.plugins
	locale := v.settingsUILocale()
	name := contracts.PluginDisplayName(item, locale)
	busy := snapshot.Busy != ""
	if v.settingsButton(c, p, v.settingsText("返回商店", "Back to store"), "", false) {
		s.view = "store"
		s.detailID = ""
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		v.settingsLabel(c, p, name, tokens.UIFontLG)
		if item.Listing != nil && item.Listing.RequiresPaidPlan {
			v.settingsLabel(c, p, v.settingsText("需要付费套餐", "Requires a paid plan"), tokens.UIFontXS)
		}
	})
	if description := contracts.PluginDescription(item, locale); description != "" {
		v.settingsLabel(c, p, description, tokens.UIFontSM)
	}
	if prompts := contracts.PluginExamplePrompts(item, locale); len(prompts) > 0 {
		v.settingsLabel(c, p, v.settingsText("示例提示词", "Example prompts"), tokens.UIFontSM)
		for _, prompt := range prompts {
			if v.settingsNamedButton(c, p, prompt, "示例提示词 "+prompt, busy) {
				if item.Installed {
					v.pluginPrefillExamplePrompt(item, prompt)
				} else {
					// 未安装时先引导安装，和经典商店一致；不新建会话。
					v.deps.Plugins.Install(item.Name, item.Marketplace)
				}
			}
		}
	}
	if item.Orphaned {
		v.settingsLabel(c, p, v.settingsText(
			"来源已删除；插件仍可配置和卸载，但无法更新。",
			"The source was removed; the plugin can still be configured and uninstalled, but not updated."), tokens.UIFontSM)
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		switch {
		case item.Restorable:
			if v.settingsNamedButton(c, p, v.settingsText("恢复内置插件", "Restore builtin"), "", busy) {
				v.deps.Plugins.RestoreBuiltin(item.ID)
			}
		case item.Installed:
			if v.settingsNamedButton(c, p, v.settingsText("试用", "Try now"), "", busy) {
				v.pluginPrefillPrompt(item)
			}
			if contracts.CanUpdatePlugin(item) {
				if v.settingsNamedButton(c, p, v.settingsText("更新", "Update"), "", busy) {
					v.deps.Plugins.Update(item.ID)
				}
			}
			if v.settingsNamedButton(c, p, v.settingsText("卸载", "Uninstall"), "", busy) {
				s.uninstallID = item.ID
			}
		default:
			if v.settingsNamedButton(c, p, v.settingsText("安装", "Install"), "", busy) {
				v.deps.Plugins.Install(item.Name, item.Marketplace)
			}
		}
	})

	// 组件：已安装走权威 components；候选按需 describe。
	describe := snapshot.Describes[item.ID]
	if item.Info == nil && describe.Status == "" {
		v.deps.Plugins.Describe(item.ID, item.Name, item.Marketplace, false)
	}
	switch {
	case item.Info == nil && describe.Status == "loading":
		v.settingsLabel(c, p, v.settingsText("正在读取组件…", "Loading components…"), tokens.UIFontSM)
	case item.Info == nil && describe.Status == "error":
		v.settingsLabel(c, p, v.settingsText("读取组件失败：", "Failed to load components: ")+describe.Error, tokens.UIFontSM)
		if v.settingsButton(c, p, v.settingsText("重试", "Retry"), "", false) {
			v.deps.Plugins.Describe(item.ID, item.Name, item.Marketplace, true)
		}
	default:
		var describeResult *contracts.PluginDescribeResult
		if describe.Status == "loaded" {
			result := describe.Result
			describeResult = &result
		}
		for _, group := range contracts.PluginDetailComponentGroups(item.Info, describeResult) {
			v.settingsLabel(c, p, pluginComponentLabel(group.Kind, v.settingsText)+
				fmt.Sprintf("（%d）", len(group.Items)), tokens.UIFontBase)
			for _, component := range group.Items {
				line := component.Name
				if component.Description != "" {
					line += " — " + component.Description
				}
				v.settingsLabel(c, p, line, tokens.UIFontSM)
			}
		}
	}

	v.pluginInfoSection(c, p, item, snapshot.Overview.Marketplaces)
	v.pluginAdvancedSection(c, p, snapshot, item)
	if item.Installed && item.Info != nil {
		v.pluginConfigSection(c, p, snapshot, item)
	}
}

func (v *View) pluginInfoSection(c *ui.Context, p theme.Palette, item contracts.PluginStoreItem, marketplaces []contracts.PluginMarketplace) {
	rows := make([][2]string, 0)
	if author := contracts.PluginAuthor(item); author != "" {
		rows = append(rows, [2]string{v.settingsText("开发者", "Developer"), author})
	}
	if category := contracts.PluginCategory(item); category != "" {
		rows = append(rows, [2]string{v.settingsText("分类", "Category"), pluginCategoryLabel(category, v.settingsText)})
	}
	if version := pluginItemVersion(item); version != "" {
		rows = append(rows, [2]string{v.settingsText("版本", "Version"), version})
	}
	rows = append(rows, [2]string{v.settingsText("市场", "Marketplace"), contracts.MarketplaceDisplayName(item.Marketplace, marketplaces)})
	v.settingsLabel(c, p, v.settingsText("信息", "Info"), tokens.UIFontBase)
	for _, row := range rows {
		v.settingsLabel(c, p, row[0]+"："+row[1], tokens.UIFontSM)
	}
	if item.Listing != nil {
		for _, link := range []struct{ label, url string }{
			{v.settingsText("官网", "Website"), item.Listing.Homepage},
			{v.settingsText("隐私政策", "Privacy policy"), item.Listing.PrivacyPolicy},
			{v.settingsText("服务条款", "Terms of service"), item.Listing.TermsOfService},
		} {
			if strings.HasPrefix(link.url, "https://") {
				if v.settingsNamedButton(c, p, link.label, link.label+" "+item.ID, false) {
					c.OpenURL(link.url)
				}
			}
		}
	}
}

func (v *View) pluginAdvancedSection(c *ui.Context, p theme.Palette, snapshot app.PluginStoreSnapshot, item contracts.PluginStoreItem) {
	if item.Info == nil {
		return
	}
	warnings := contracts.PluginWarnings(snapshot.Overview.Diagnostics, item.ID)
	for _, warning := range warnings {
		v.settingsLabel(c, p, v.settingsText("警告：", "Warning: ")+warning.Message, tokens.UIFontXS)
	}
	if item.Info.RootPath != "" {
		v.settingsLabel(c, p, v.settingsText("插件目录：", "Plugin root: ")+item.Info.RootPath, tokens.UIFontXS)
	}
	if len(item.Info.HookDetails) > 0 {
		v.settingsLabel(c, p, v.settingsText("Hooks", "Hooks"), tokens.UIFontSM)
		for _, hook := range item.Info.HookDetails {
			line := hook.Event
			if hook.Matcher != "" {
				line += " [" + hook.Matcher + "]"
			}
			line += " · " + hook.Command
			if !hook.Runnable {
				line += " · " + v.settingsText("仅诊断", "diagnostic only")
			}
			v.settingsLabel(c, p, line, tokens.UIFontXS)
		}
	}
}

func (v *View) pluginConfigSection(c *ui.Context, p theme.Palette, snapshot app.PluginStoreSnapshot, item contracts.PluginStoreItem) {
	s := &v.state.settings.plugins
	name := contracts.PluginDisplayName(item, v.settingsUILocale())
	config := item.Info.UserConfig
	if len(config) == 0 {
		return
	}
	v.settingsLabel(c, p, v.settingsText("插件配置", "Plugin configuration"), tokens.UIFontBase)
	keys := make([]string, 0, len(config))
	for key := range config {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	saved := item.Info.ConfiguredOptions
	busy := snapshot.Busy != ""
	for _, key := range keys {
		option := config[key]
		label := option.Title
		if label == "" {
			label = key
		}
		value := ""
		if saved != nil {
			if savedValue, ok := saved[key]; ok {
				value = fmt.Sprint(savedValue)
			}
		}
		if value == "" && option.Default != nil {
			value = fmt.Sprint(option.Default)
		}
		draft := s.configDraft(item.ID, key, value)
		clear := s.clearPending(item.ID, key)
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			v.settingsLabel(c, p, label, tokens.UIFontSM)
			if clear {
				v.settingsLabel(c, p, v.settingsText("（保存后清空）", "(will be cleared)"), tokens.UIFontXS)
			}
			ui.Column(c).Fill()
			switch {
			case option.Type == "boolean":
				state := v.settingsText("关", "Off")
				if *draft == "true" {
					state = v.settingsText("开", "On")
				}
				if v.settingsNamedButton(c, p, state, "切换 "+key, busy) {
					next := "true"
					if *draft == "true" {
						next = "false"
					}
					*draft = next
				}
			case option.Sensitive:
				ui.TextInput(c, draft).Height(float32(tokens.ControlHeight8)).
					Radius(float32(tokens.RadiusLG)).FontSize(float32(v.uiFontSize(tokens.UIFontBase))).
					Label(v.settingsText("配置项 ", "Config ") + key).Password()
			default:
				ui.TextInput(c, draft).Height(float32(tokens.ControlHeight8)).
					Radius(float32(tokens.RadiusLG)).FontSize(float32(v.uiFontSize(tokens.UIFontBase))).
					Label(v.settingsText("配置项 ", "Config ") + key)
			}
			if v.settingsNamedButton(c, p, v.settingsText("清除", "Clear"), "清除 "+key, busy) {
				s.toggleClear(item.ID, key)
			}
		})
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		if v.settingsNamedButton(c, p, v.settingsText("保存配置", "Save configuration"), "保存配置 "+name, busy) {
			options, clearKeys := v.pluginConfigPayload(item)
			v.deps.Plugins.Configure(item.ID, options, clearKeys)
			// 保存后草稿以 Host 重新读取的事实为准。
			s.configDrafts[item.ID] = map[string]*string{}
			s.configClears[item.ID] = map[string]bool{}
		}
		if v.settingsNamedButton(c, p, v.settingsText("重置配置", "Reset configuration"), "重置配置 "+name, busy) {
			v.deps.Plugins.ResetConfig(item.ID)
			s.configDrafts[item.ID] = map[string]*string{}
			s.configClears[item.ID] = map[string]bool{}
		}
	})
}

func (v *View) pluginConfigPayload(item contracts.PluginStoreItem) (map[string]any, []string) {
	s := &v.state.settings.plugins
	options := map[string]any{}
	clearKeys := make([]string, 0)
	for key, option := range item.Info.UserConfig {
		if s.clearPending(item.ID, key) {
			clearKeys = append(clearKeys, key)
			continue
		}
		raw := s.configValue(item.ID, key)
		switch option.Type {
		case "boolean":
			options[key] = raw == "true"
		case "number":
			if number, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); err == nil {
				options[key] = number
			}
		default:
			options[key] = raw
		}
	}
	return options, clearKeys
}
