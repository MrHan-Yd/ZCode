package workbench

import (
	"github.com/egoist/mygo/ui"
	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// 草稿/录制只属于 UI；持久事实和保存顺序始终属于 SettingsController。
type settingsViewState struct {
	open            bool
	section         string
	drafts          map[string]*settingsDraft
	query           string
	keySearch       bool
	keyFilter       string
	recording       *settingsRecording
	exclusive       bool
	composing       bool
	inputConsumed   bool
	conflict        *settingsConflict
	resetAll        bool
	notice          string
	error           string
	picking         bool
	generation      uint64
	followup        map[string]settingsFollowupSync
	followupResults chan settingsFollowupResult
	providers       providerSettingsUIState
	sync            syncConfigUIState
	plugins         pluginStoreUIState
	// ND35：四个 capability 设置分区的局部状态。
	skills    skillsUIState
	subagents subagentsUIState
	commands  commandsUIState
	mcp       mcpUIState
	// ND36：Hooks 与 workspace 信任分区的局部状态。
	hooks hooksUIState
	// ND37：记忆与提示词库分区的局部状态（搜索、选择、对话框、编辑器草稿）。
	memory        memoryUIState
	promptLibrary promptLibraryUIState
}
type settingsDraft struct {
	value    string
	baseline string
	focused  bool
	error    string
}
type settingsFolderResult struct {
	path       string
	ok         bool
	generation uint64
}

func newSettingsViewState() settingsViewState {
	return settingsViewState{
		section:       "general",
		drafts:        map[string]*settingsDraft{},
		sync:          newSyncConfigUIState(),
		plugins:       newPluginStoreUIState(),
		skills:        newSkillsUIState(),
		subagents:     newSubagentsUIState(),
		commands:      newCommandsUIState(),
		mcp:           newMCPUIState(),
		hooks:         newHooksUIState(),
		memory:        newMemoryUIState(),
		promptLibrary: newPromptLibraryUIState(),
	}
}
func (v *View) settingsSnapshot() app.SettingsSnapshot {
	if v.deps.Settings != nil {
		return v.deps.Settings.Snapshot()
	}
	return app.SettingsSnapshot{}
}
func (v *View) openSettings(section string) {
	if section == "" {
		section = v.settingsSnapshot().Preferences.LastSettingsSection
	}
	v.closeCenter()
	v.state.overviewOpen = false
	v.state.settings.open = true
	v.selectSettingsSection(section)
	if v.deps.Settings != nil {
		snapshot := v.settingsSnapshot()
		if !snapshot.Loaded && !snapshot.Loading {
			v.deps.Settings.Load()
		}
		v.deps.Settings.LoadCatalog()
	}
	if v.deps.ModelProvider != nil {
		v.deps.ModelProvider.EnsureLoaded()
	}
}
func (v *View) closeSettings() {
	v.releaseSettingsKeyboard()
	v.state.settings.open = false
	v.state.settings.drafts = map[string]*settingsDraft{}
	v.state.settings.providers = providerSettingsUIState{}
	v.state.settings.sync.reset()
	v.state.settings.plugins.reset()
	v.state.settings.skills.reset()
	v.state.settings.subagents.reset()
	v.state.settings.commands.reset()
	v.state.settings.mcp.reset()
	v.state.settings.hooks.reset()
	v.state.settings.memory.reset()
	v.state.settings.promptLibrary.reset()
	v.state.settings.generation++
	v.state.settings.picking = false
}
func (v *View) selectSettingsSection(section string) {
	v.releaseSettingsKeyboard()
	s := &v.state.settings
	s.section = contracts.ResolveSettingsSection(section, s.section)
	s.drafts = map[string]*settingsDraft{}
	s.providers = providerSettingsUIState{}
	// 切换分区即丢弃上一分区的局部弹窗/展开状态；Host 已发生的同步事实不受影响。
	s.sync.reset()
	s.plugins.reset()
	s.skills.reset()
	s.subagents.reset()
	s.commands.reset()
	s.mcp.reset()
	s.hooks.reset()
	s.memory.reset()
	s.promptLibrary.reset()
	s.conflict = nil
	s.resetAll = false
	s.error = ""
	s.generation++
	s.picking = false
	if s.section == "modelSmartConfig" && v.deps.SyncConfig != nil {
		// 分区首次进入（或重新进入）只补齐尚未加载的投影；控制器自身保证单飞。
		v.deps.SyncConfig.EnsureLoaded()
	}
	if v.deps.Settings != nil {
		snapshot := v.settingsSnapshot()
		if snapshot.PreferencesLoaded && snapshot.Preferences.LastSettingsSection != s.section {
			preferences := snapshot.Preferences
			preferences.LastSettingsSection = s.section
			v.deps.Settings.UpdatePreferences(preferences)
		}
	}
}
func (v *View) settingsText(zh, en string) string {
	snapshot := v.settingsSnapshot()
	if snapshot.Preferences.LocalePreference == "zh-CN" {
		return zh
	}
	if snapshot.Preferences.LocalePreference == "en-US" {
		return en
	}
	if v.deps.SystemLocale != nil {
		if contracts.ResolveSettingsLocale("system", v.deps.SystemLocale()) == "en-US" {
			return en
		}
		return zh
	}
	if snapshot.Settings.Locale == "en-US" {
		return en
	}
	return zh
}
func (v *View) uiFontSize(role tokens.UIFontRole) float64 {
	base := v.settingsSnapshot().Preferences.UIFontSizePx
	if base < 12 || base > 20 {
		base = int(tokens.DefaultUIFontSize)
	}
	return tokens.UIFontSize(role, float64(base))
}
func (v *View) settingsLabel(c *ui.Context, p theme.Palette, text string, role tokens.UIFontRole) {
	ui.Text(c, text).FontSize(float32(v.uiFontSize(role))).TextColor(p.MustColor(tokens.ColorForeground))
}
func (v *View) settingsButton(c *ui.Context, p theme.Palette, label, name string, disabled bool) bool {
	return ui.Button(c, label).Label(firstNonEmptyUI(name, label)).Height(float32(tokens.ControlHeight8)).
		Radius(float32(tokens.RadiusLG)).FontSize(float32(v.uiFontSize(tokens.UIFontBase))).
		Background(p.MustColor(tokens.ColorSecondary)).TextColor(p.MustColor(tokens.ColorForeground)).Disabled(disabled).Clicked()
}
func (v *View) settingsPage(c *ui.Context, p theme.Palette) {
	s := &v.state.settings
	ui.Row(c).Fill().FillWidth().Children(func() {
		ui.Column(c).Width(230).FillHeight().Padding(float32(tokens.Space3)).Gap(float32(tokens.Space1)).
			Background(p.MustColor(tokens.ColorSidebar)).Children(func() {
			if v.settingsButton(c, p, v.settingsText("返回工作台", "Back to workbench"), "", false) {
				v.closeSettings()
			}
			for _, group := range contracts.SettingsSectionGroups() {
				v.settingsLabel(c, p, settingsGroupLabel(group.ID, v.settingsText), tokens.UIFontSM)
				for _, section := range group.Sections {
					if v.settingsButton(c, p, settingsSectionLabel(section.ID, v.settingsText), "", false) {
						v.selectSettingsSection(section.ID)
					}
				}
			}
		})
		ui.Column(c).Width(1).FillHeight().Background(p.MustColor(tokens.ColorBorder))
		ui.Column(c).Fill().Padding(float32(tokens.Space4)).Gap(float32(tokens.Space3)).Children(func() {
			v.settingsLabel(c, p, v.settingsText("设置", "Settings")+" / "+settingsSectionLabel(s.section, v.settingsText), tokens.UIFontLG)
			snapshot := v.settingsSnapshot()
			for _, message := range []string{snapshot.Error, snapshot.PreferencesError, snapshot.OperationError, snapshot.SyncError, s.error} {
				if message != "" {
					ui.Text(c, message).FontSize(float32(v.uiFontSize(tokens.UIFontSM))).TextColor(p.MustColor(tokens.ColorDestructive))
				}
			}
			if snapshot.Persisted && snapshot.SyncError != "" {
				v.settingsLabel(c, p, v.settingsText("已保存、同步失败。", "Saved; synchronization failed."), tokens.UIFontSM)
			}
			if snapshot.RestartRequired {
				v.settingsLabel(c, p, v.settingsText("更改在下次启动生效，需要重启。", "Changes take effect on next launch; restart required."), tokens.UIFontSM)
			}
			if snapshot.Loading {
				v.settingsLabel(c, p, v.settingsText("正在加载…", "Loading…"), tokens.UIFontSM)
			}
			if snapshot.Saving {
				v.settingsLabel(c, p, v.settingsText("正在保存…", "Saving…"), tokens.UIFontSM)
			}
			if s.notice != "" {
				v.settingsLabel(c, p, s.notice, tokens.UIFontSM)
			}
			ui.Scroll(c).Fill().FillWidth().Children(func() {
				ui.Column(c).FillWidth().Gap(float32(tokens.Space3)).Children(func() {
					switch s.section {
					case "general":
						v.settingsFields(c, p, generalSettingsFields)
					case "appearance":
						v.settingsFields(c, p, appearanceSettingsFields)
						v.settingsCodePreview(c, p)
					case "shortcuts":
						v.settingsShortcuts(c, p)
					case "modelProvider":
						v.modelProviderSettings(c, p)
					case "modelSmartConfig":
						v.syncConfigSettings(c, p)
					case "plugin":
						v.pluginStoreSettings(c, p)
					case "skill":
						v.skillsSettings(c, p)
					case "subagents":
						v.subagentsSettings(c, p)
					case "commands":
						v.commandsSettings(c, p)
					case "mcp":
						v.mcpSettings(c, p)
					case "hooks":
						v.hooksSettings(c, p)
					case "memory":
						v.memorySettings(c, p)
					case "promptLibrary":
						v.promptLibrarySettings(c, p)
					case "browser":
						if v.deps.Browser != nil {
							v.browserSettingsPanel(c, p, "nd31-settings")
						} else {
							v.settingsLabel(c, p, v.settingsText("浏览器设置不可用。", "Browser settings unavailable."), tokens.UIFontSM)
						}
					default:
						v.settingsLabel(c, p, v.settingsText("此分区尚未交付。", "This section has not been delivered."), tokens.UIFontBase)
					}
				})
			})
		})
	})
	v.settingsShortcutDialogs(c, p)
}
func settingsGroupLabel(id string, tr func(string, string) string) string {
	switch id {
	case "basics":
		return tr("基础设置", "Basics")
	case "agentCapabilities":
		return tr("Agent 能力", "Agent capabilities")
	default:
		return tr("数据与统计", "Data and statistics")
	}
}
func settingsSectionLabel(id string, tr func(string, string) string) string {
	labels := map[string][2]string{"general": {"常规", "General"}, "appearance": {"外观", "Appearance"}, "modelProvider": {"模型供应商", "Model providers"}, "modelSmartConfig": {"同步配置", "Sync configuration"}, "browser": {"浏览器", "Browser"}, "shortcuts": {"快捷键", "Shortcuts"}, "memory": {"记忆", "Memory"}, "subagents": {"子代理", "Subagents"}, "plugin": {"插件", "Plugins"}, "mcp": {"MCP", "MCP"}, "skill": {"Skills", "Skills"}, "commands": {"命令", "Commands"}, "promptLibrary": {"提示词库", "Prompt library"}, "hooks": {"Hooks", "Hooks"}, "usage": {"用量", "Usage"}, "requestLogs": {"请求日志", "Request logs"}, "archive": {"归档", "Archive"}}
	if pair, ok := labels[id]; ok {
		return tr(pair[0], pair[1])
	}
	return id
}
