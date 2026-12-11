package workbench

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func (v *View) pluginManageView(c *ui.Context, p theme.Palette, snapshot app.PluginStoreSnapshot, items []contracts.PluginStoreItem) {
	s := &v.state.settings.plugins
	locale := v.settingsUILocale()
	if v.settingsButton(c, p, v.settingsText("返回商店", "Back to store"), "", false) {
		s.view = "store"
		s.filter = "all"
	}
	v.settingsLabel(c, p, v.settingsText("管理已安装", "Manage installed"), tokens.UIFontBase)
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		for _, filter := range []struct{ key, zh, en string }{
			{"all", "全部", "All"},
			{"enabled", "已启用", "Enabled"},
			{"disabled", "已停用", "Disabled"},
		} {
			label := v.settingsText(filter.zh, filter.en)
			if s.filter == filter.key {
				label = "● " + label
			}
			if v.settingsButton(c, p, label, "", false) {
				s.filter = filter.key
			}
		}
	})
	installed := make([]contracts.PluginStoreItem, 0)
	for _, item := range items {
		if !item.Installed {
			continue
		}
		enabled := contracts.PluginItemEnabled(item)
		switch s.filter {
		case "enabled":
			if !enabled {
				continue
			}
		case "disabled":
			if enabled {
				continue
			}
		}
		installed = append(installed, item)
	}
	if len(installed) == 0 {
		v.settingsLabel(c, p, v.settingsText("没有符合筛选的已安装插件。", "No installed plugins match this filter."), tokens.UIFontSM)
		return
	}
	busy := snapshot.Busy != ""
	for _, item := range installed {
		name := contracts.PluginDisplayName(item, locale)
		enabled := contracts.PluginItemEnabled(item)
		ui.Column(c).FillWidth().Padding(float32(tokens.Space3)).Gap(float32(tokens.Space1)).
			Radius(float32(tokens.RadiusLG)).Background(p.MustColor(tokens.ColorCard)).Children(func() {
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				if v.settingsNamedButton(c, p, name, "查看 "+name, false) {
					s.view = "detail"
					s.detailID = item.ID
				}
				state := v.settingsText("已停用", "Disabled")
				if enabled {
					state = v.settingsText("已启用", "Enabled")
				}
				v.settingsLabel(c, p, state, tokens.UIFontSM)
				ui.Column(c).Fill()
				toggle := v.settingsText("停用", "Disable")
				if !enabled {
					toggle = v.settingsText("启用", "Enable")
				}
				if v.settingsNamedButton(c, p, toggle, toggle+" "+name, busy) {
					v.deps.Plugins.SetEnabled(item.ID, !enabled)
				}
				if contracts.CanUpdatePlugin(item) {
					if v.settingsNamedButton(c, p, v.settingsText("更新", "Update"), "更新 "+name, busy) {
						v.deps.Plugins.Update(item.ID)
					}
				}
				if v.settingsNamedButton(c, p, v.settingsText("卸载", "Uninstall"), "卸载 "+name, busy) {
					s.uninstallID = item.ID
				}
			})
			meta := v.settingsText("来源：", "Source: ") + contracts.MarketplaceDisplayName(item.Marketplace, snapshot.Overview.Marketplaces)
			if version := pluginItemVersion(item); version != "" {
				meta += " · " + v.settingsText("版本：", "Version: ") + version
			}
			if item.InstalledMeta != nil {
				meta += " · " + v.settingsText("作用域：", "Scope: ") + string(item.InstalledMeta.Scope)
			}
			v.settingsLabel(c, p, meta, tokens.UIFontXS)
		})
	}
}

func pluginItemVersion(item contracts.PluginStoreItem) string {
	if item.Info != nil && strings.TrimSpace(item.Info.Version) != "" {
		return item.Info.Version
	}
	if item.InstalledMeta != nil && strings.TrimSpace(item.InstalledMeta.Version) != "" {
		return item.InstalledMeta.Version
	}
	if item.Summary != nil && strings.TrimSpace(item.Summary.Version) != "" {
		return item.Summary.Version
	}
	return ""
}

func pluginCategoryLabel(category string, tr func(string, string) string) string {
	switch category {
	case "productivity":
		return tr("效率", "Productivity")
	case "developer-tools":
		return tr("开发者工具", "Developer tools")
	case "utilities":
		return tr("实用工具", "Utilities")
	case "finance":
		return tr("财务", "Finance")
	case "legal":
		return tr("法务", "Legal")
	case "template":
		return tr("模板", "Templates")
	case "other":
		return tr("其他", "Other")
	default:
		return category
	}
}

func pluginComponentLabel(kind string, tr func(string, string) string) string {
	switch kind {
	case "mcp":
		return "MCP"
	case "skill":
		return tr("技能", "Skills")
	case "command":
		return tr("命令", "Commands")
	case "agent":
		return tr("子智能体", "Subagents")
	case "hook":
		return "Hooks"
	default:
		return kind
	}
}

// settingsNamedButton 渲染可见文本固定、可访问名称唯一的按钮，供多行列表定位。
func (v *View) settingsNamedButton(c *ui.Context, p theme.Palette, label, name string, disabled bool) bool {
	return ui.Button(c, label).Label(name).Height(float32(tokens.ControlHeight8)).
		Radius(float32(tokens.RadiusLG)).FontSize(float32(v.uiFontSize(tokens.UIFontBase))).
		Background(p.MustColor(tokens.ColorSecondary)).TextColor(p.MustColor(tokens.ColorForeground)).
		Disabled(disabled).Clicked()
}

// settingsUILocale 返回与 settingsText 一致的展示 locale，用于 listing i18n 解析。
func (v *View) settingsUILocale() string {
	snapshot := v.settingsSnapshot()
	switch snapshot.Preferences.LocalePreference {
	case "zh-CN":
		return "zh-CN"
	case "en-US":
		return "en-US"
	}
	if v.deps.SystemLocale != nil {
		return contracts.ResolveSettingsLocale("system", v.deps.SystemLocale())
	}
	if snapshot.Settings.Locale == "en-US" {
		return "en-US"
	}
	return "zh-CN"
}
