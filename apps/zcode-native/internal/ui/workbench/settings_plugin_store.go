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

// pluginStoreUIState 是插件商店页的局部状态；关闭设置或切换分区即丢弃。
type pluginStoreUIState struct {
	view           string
	detailID       string
	segment        string
	query          string
	filter         string
	sourcesOpen    bool
	addSourceOpen  bool
	addSource      string
	addSourceError string
	uninstallID    string
	configDrafts   map[string]map[string]*string
	configClears   map[string]map[string]bool
	expanded       map[string]bool
	targetKey      string
	autoRefresh    bool
}

func newPluginStoreUIState() pluginStoreUIState {
	return pluginStoreUIState{
		view:         "store",
		segment:      "public",
		filter:       "all",
		configDrafts: map[string]map[string]*string{},
		configClears: map[string]map[string]bool{},
		expanded:     map[string]bool{},
	}
}

func (s *pluginStoreUIState) reset() { *s = newPluginStoreUIState() }

func (s *pluginStoreUIState) configDraft(pluginID, key, fallback string) *string {
	if values, ok := s.configDrafts[pluginID]; ok {
		if value, exists := values[key]; exists {
			return value
		}
	}
	if s.configDrafts[pluginID] == nil {
		s.configDrafts[pluginID] = map[string]*string{}
	}
	value := fallback
	s.configDrafts[pluginID][key] = &value
	return &value
}

func (s *pluginStoreUIState) configValue(pluginID, key string) string {
	if values, ok := s.configDrafts[pluginID]; ok {
		if value, exists := values[key]; exists && value != nil {
			return *value
		}
	}
	return ""
}

func (s *pluginStoreUIState) clearPending(pluginID, key string) bool {
	return s.configClears[pluginID][key]
}

func (s *pluginStoreUIState) toggleClear(pluginID, key string) {
	if s.configClears[pluginID] == nil {
		s.configClears[pluginID] = map[string]bool{}
	}
	s.configClears[pluginID][key] = !s.configClears[pluginID][key]
}

// pluginStoreSettings 渲染 ND34「插件」分区。
func (v *View) pluginStoreSettings(c *ui.Context, p theme.Palette) {
	if v.deps.Plugins == nil {
		v.settingsLabel(c, p, v.settingsText("插件服务不可用。", "Plugin service is unavailable."), tokens.UIFontBase)
		return
	}
	target, ok := v.activePluginTarget()
	if !ok {
		v.settingsLabel(c, p, v.settingsText("打开工作区后可管理插件。", "Open a workspace to manage plugins."), tokens.UIFontBase)
		return
	}
	s := &v.state.settings.plugins
	if s.targetKey != target.Key() {
		// resetTargetState 会重建整个局部状态，必须先重置再记录新的身份 key。
		s.resetTargetState()
		s.targetKey = target.Key()
		v.deps.Plugins.EnsureLoaded(target)
	}
	snapshot := v.deps.Plugins.Snapshot()
	if snapshot.Loaded && !s.autoRefresh {
		// 进入商店页的目录自动刷新只触发一次；控制器自身负责 10 分钟节流。
		s.autoRefresh = true
		v.deps.Plugins.AutoRefreshOfficial()
	}
	v.pluginStoreHeader(c, p, snapshot)
	if s.sourcesOpen {
		v.pluginSourcesDialog(c, p, snapshot)
	}
	if s.addSourceOpen {
		v.pluginAddSourceDialog(c, p, snapshot)
	}
	if s.uninstallID != "" {
		v.pluginUninstallDialog(c, p, snapshot)
	}
	for _, message := range []string{snapshot.Error, snapshot.OperationError} {
		if strings.TrimSpace(message) != "" {
			ui.Text(c, message).FontSize(float32(v.uiFontSize(tokens.UIFontSM))).TextColor(p.MustColor(tokens.ColorDestructive))
		}
	}
	if snapshot.Notice != "" {
		v.settingsLabel(c, p, snapshot.Notice, tokens.UIFontSM)
	}
	if !snapshot.Loaded && snapshot.Loading {
		v.settingsLabel(c, p, v.settingsText("正在加载插件…", "Loading plugins…"), tokens.UIFontSM)
		return
	}
	if snapshot.Loaded && !snapshot.Overview.Capability.Supported {
		reason := strings.TrimSpace(snapshot.Overview.Capability.Reason)
		message := v.settingsText("当前 Host 不支持插件管理。", "This Host does not support plugin management.")
		if reason != "" {
			message += " " + reason
		}
		v.settingsLabel(c, p, message, tokens.UIFontSM)
		return
	}
	if !snapshot.Loaded {
		if v.settingsButton(c, p, v.settingsText("重新加载", "Reload"), "", false) {
			v.deps.Plugins.Reload()
		}
		return
	}
	items := contracts.BuildPluginStoreItems(snapshot.Overview, snapshot.MarketplaceAvailabilityKnown)
	byID := make(map[string]contracts.PluginStoreItem, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	if s.view == "detail" {
		item, exists := byID[s.detailID]
		if !exists {
			s.view = "store"
			s.detailID = ""
		} else {
			v.pluginDetailView(c, p, snapshot, item)
			return
		}
	}
	if s.view == "manage" {
		v.pluginManageView(c, p, snapshot, items)
		return
	}
	v.pluginListView(c, p, snapshot, items)
}

func (v *View) activePluginTarget() (contracts.PluginStoreTarget, bool) {
	scope, ok := v.activePaneScope()
	if !ok {
		return contracts.PluginStoreTarget{}, false
	}
	return contracts.PluginStoreTarget{WorkspacePath: scope.WorkspacePath, WorkspaceIdentity: scope.WorkspaceIdentity}, true
}

func (s *pluginStoreUIState) resetTargetState() {
	*s = newPluginStoreUIState()
}

func (v *View) pluginStoreHeader(c *ui.Context, p theme.Palette, snapshot app.PluginStoreSnapshot) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Column(c).Fill().Gap(float32(tokens.Space1)).Children(func() {
			v.settingsLabel(c, p, v.settingsText("插件商店", "Plugin store"), tokens.UIFontBase)
			v.settingsLabel(c, p, v.settingsText(
				"浏览官方与个人来源，安装、配置、启停和更新插件。",
				"Browse official and personal sources; install, configure, enable and update plugins."), tokens.UIFontSM)
		})
		busy := snapshot.Busy != "" || snapshot.Loading || snapshot.Refreshing
		if v.settingsButton(c, p, v.settingsText("刷新", "Refresh"), "", busy) {
			v.deps.Plugins.RefreshAll()
		}
		if v.settingsButton(c, p, v.settingsText("市场源", "Sources"), "", false) {
			s := &v.state.settings.plugins
			s.sourcesOpen = !s.sourcesOpen
			s.addSourceOpen = false
		}
		if v.settingsButton(c, p, v.settingsText("新建市场源", "New source"), "", false) {
			s := &v.state.settings.plugins
			s.addSourceOpen = !s.addSourceOpen
			s.sourcesOpen = false
			s.addSourceError = ""
		}
		if snapshot.Busy != "" && strings.TrimSpace(snapshot.OperationID) != "" {
			if v.settingsButton(c, p, v.settingsText("取消操作", "Cancel"), "", snapshot.CancelRequested) {
				v.deps.Plugins.Cancel()
			}
		}
	})
	if snapshot.Refreshing {
		v.settingsLabel(c, p, v.settingsText("正在刷新目录…", "Refreshing catalog…"), tokens.UIFontSM)
	}
}

func (v *View) pluginListView(c *ui.Context, p theme.Palette, snapshot app.PluginStoreSnapshot, items []contracts.PluginStoreItem) {
	s := &v.state.settings.plugins
	locale := v.settingsUILocale()
	controls.TextInput(c, &s.query, controls.InputOptions{
		Label:       v.settingsText("搜索插件", "Search plugins"),
		Placeholder: v.settingsText("搜索名称、市场或作者", "Search name, marketplace or author"),
		Palette:     &p,
	})
	installed := make([]contracts.PluginStoreItem, 0)
	for _, item := range items {
		if item.Installed {
			installed = append(installed, item)
		}
	}
	if len(installed) > 0 {
		contracts.SortInstalledStripItems(installed, locale)
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			v.settingsLabel(c, p, fmt.Sprintf("%s（%d）", v.settingsText("已安装", "Installed"), len(installed)), tokens.UIFontBase)
			ui.Column(c).Fill()
			if v.settingsButton(c, p, v.settingsText("管理已安装", "Manage installed"), "", false) {
				s.view = "manage"
				s.detailID = ""
			}
		})
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			for _, item := range installed {
				name := contracts.PluginDisplayName(item, locale)
				if v.settingsNamedButton(c, p, name, "打开 "+name, false) {
					s.view = "detail"
					s.detailID = item.ID
				}
				if contracts.CanUpdatePlugin(item) {
					if v.settingsNamedButton(c, p, v.settingsText("更新", "Update"), "更新 "+name, snapshot.Busy != "") {
						v.deps.Plugins.Update(item.ID)
					}
				}
			}
		})
	}

	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		if s.segment == "public" {
			v.settingsButton(c, p, "● "+v.settingsText("公开", "Public"), "", false)
		} else if v.settingsButton(c, p, v.settingsText("公开", "Public"), "", false) {
			s.segment = "public"
		}
		if s.segment == "personal" {
			v.settingsButton(c, p, "● "+v.settingsText("个人", "Personal"), "", false)
		} else if v.settingsButton(c, p, v.settingsText("个人", "Personal"), "", false) {
			s.segment = "personal"
		}
	})

	if strings.TrimSpace(s.query) != "" {
		results := contracts.FilterPluginItems(items, s.query, locale)
		v.settingsLabel(c, p, fmt.Sprintf("%s（%d）", v.settingsText("搜索结果", "Search results"), len(results)), tokens.UIFontBase)
		if len(results) == 0 {
			v.settingsLabel(c, p, v.settingsText("没有匹配的插件。", "No matching plugins."), tokens.UIFontSM)
			return
		}
		for _, item := range results {
			v.pluginStoreCard(c, p, snapshot, item)
		}
		return
	}

	if s.segment == "public" {
		public := make([]contracts.PluginStoreItem, 0)
		for _, item := range items {
			if contracts.IsPublicPluginMarketplace(item.Marketplace) {
				public = append(public, item)
			}
		}
		featured := contracts.SelectFeaturedPluginItems(public, snapshot.Overview.Marketplaces)
		if len(featured) > 0 {
			v.settingsLabel(c, p, v.settingsText("精选", "Featured"), tokens.UIFontBase)
			for _, item := range featured {
				v.pluginStoreCard(c, p, snapshot, item)
			}
		}
		groups := contracts.GroupPluginItemsByCategory(public, locale)
		if len(groups) == 0 {
			v.settingsLabel(c, p, v.settingsText("官方市场暂无插件目录。", "The official marketplace has no catalog yet."), tokens.UIFontSM)
			return
		}
		for _, group := range groups {
			v.settingsLabel(c, p, pluginCategoryLabel(group.Category, v.settingsText), tokens.UIFontBase)
			visible := group.Items
			expanded := s.expanded[group.Category]
			if !expanded && len(group.Items) > 6 {
				visible = group.Items[:6]
			}
			for _, item := range visible {
				v.pluginStoreCard(c, p, snapshot, item)
			}
			if len(group.Items) > 6 {
				label := v.settingsText("展开更多", "Show more")
				name := "展开更多 " + group.Category
				if expanded {
					label = v.settingsText("收起", "Show less")
					name = "收起 " + group.Category
				}
				if v.settingsNamedButton(c, p, label, name, false) {
					s.expanded[group.Category] = !expanded
				}
			}
		}
		return
	}

	personal := make([]contracts.PluginStoreItem, 0)
	for _, item := range items {
		if !contracts.IsPublicPluginMarketplace(item.Marketplace) {
			personal = append(personal, item)
		}
	}
	groups := contracts.GroupPersonalPluginItems(personal, snapshot.Overview.Marketplaces)
	if len(groups) == 0 {
		v.settingsLabel(c, p, v.settingsText("尚未添加个人市场源。", "No personal marketplace sources yet."), tokens.UIFontSM)
		return
	}
	for _, group := range groups {
		v.settingsLabel(c, p, group.Title, tokens.UIFontBase)
		for _, item := range group.Items {
			v.pluginStoreCard(c, p, snapshot, item)
		}
	}
}

func (v *View) pluginStoreCard(c *ui.Context, p theme.Palette, snapshot app.PluginStoreSnapshot, item contracts.PluginStoreItem) {
	s := &v.state.settings.plugins
	locale := v.settingsUILocale()
	name := contracts.PluginDisplayName(item, locale)
	busy := snapshot.Busy != ""
	ui.Column(c).FillWidth().Padding(float32(tokens.Space3)).Gap(float32(tokens.Space1)).
		Radius(float32(tokens.RadiusLG)).Background(p.MustColor(tokens.ColorCard)).Children(func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if v.settingsNamedButton(c, p, name, "查看 "+name, false) {
				s.view = "detail"
				s.detailID = item.ID
			}
			status := v.settingsText("可安装", "Available")
			switch {
			case item.Installed:
				status = v.settingsText("已安装", "Installed")
			case item.Restorable:
				status = v.settingsText("可恢复内置", "Restorable builtin")
			}
			v.settingsLabel(c, p, status, tokens.UIFontSM)
			ui.Column(c).Fill()
			switch {
			case item.Restorable:
				if v.settingsNamedButton(c, p, v.settingsText("恢复", "Restore"), "恢复 "+name, busy) {
					v.deps.Plugins.RestoreBuiltin(item.ID)
				}
			case item.Installed && contracts.CanUpdatePlugin(item):
				if v.settingsNamedButton(c, p, v.settingsText("更新", "Update"), "更新 "+name, busy) {
					v.deps.Plugins.Update(item.ID)
				}
			case !item.Installed:
				if v.settingsNamedButton(c, p, v.settingsText("安装", "Install"), "安装 "+name, busy) {
					v.deps.Plugins.Install(item.Name, item.Marketplace)
				}
			}
		})
		if description := contracts.PluginDescription(item, locale); description != "" {
			v.settingsLabel(c, p, description, tokens.UIFontSM)
		}
		meta := []string{contracts.MarketplaceDisplayName(item.Marketplace, snapshot.Overview.Marketplaces)}
		if category := contracts.PluginCategory(item); category != "" {
			meta = append(meta, pluginCategoryLabel(category, v.settingsText))
		}
		if author := contracts.PluginAuthor(item); author != "" {
			meta = append(meta, author)
		}
		v.settingsLabel(c, p, strings.Join(meta, " · "), tokens.UIFontXS)
		if item.Orphaned {
			v.settingsLabel(c, p, v.settingsText(
				"来源已删除；插件仍可启停、配置和卸载，但无法更新。",
				"The source was removed; the plugin can still be enabled, configured and uninstalled, but not updated."), tokens.UIFontXS)
		}
	})
}
