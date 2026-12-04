package contracts

// SettingsSection 是只读导航定义；未交付分区可见但不得虚构业务能力。
type SettingsSection struct {
	ID, GroupID, TitleID string
	Implemented          bool
}
type SettingsSectionGroup struct {
	ID, TitleID string
	Sections    []SettingsSection
}

func SettingsSections() []SettingsSection {
	return []SettingsSection{
		{"general", "basics", "settings.systemTitle", true},
		{"appearance", "basics", "settings.appearanceTitle", true},
		{"modelProvider", "basics", "settings.modelProviderTitle", false},
		{"modelSmartConfig", "basics", "settings.syncConfig.title", false},
		{"memory", "agentCapabilities", "settings.memory", false},
		{"subagents", "agentCapabilities", "settings.subagents.title", false},
		{"plugin", "agentCapabilities", "settings.plugins.title", false},
		{"mcp", "agentCapabilities", "settings.mcpTitle", false},
		{"skill", "agentCapabilities", "settings.skills.title", false},
		{"commands", "agentCapabilities", "settings.commands.title", false},
		{"promptLibrary", "agentCapabilities", "settings.promptLibrary.title", false},
		{"hooks", "agentCapabilities", "settings.hooks.title", false},
		{"browser", "basics", "settings.browser.title", true},
		{"shortcuts", "basics", "settings.shortcuts.title", true},
		{"usage", "dataAndStats", "settings.usageTitle", false},
		{"requestLogs", "dataAndStats", "settings.requestLogs.title", false},
		{"archive", "dataAndStats", "settings.archiveTitle", false},
	}
}
func SettingsSectionGroups() []SettingsSectionGroup {
	groups := []SettingsSectionGroup{{ID: "basics", TitleID: "settings.sidebar.group.basics"}, {ID: "agentCapabilities", TitleID: "settings.sidebar.group.agentCapabilities"}, {ID: "dataAndStats", TitleID: "settings.sidebar.group.dataAndStats"}}
	for i := range groups {
		for _, section := range SettingsSections() {
			if section.GroupID == groups[i].ID {
				groups[i].Sections = append(groups[i].Sections, section)
			}
		}
	}
	return groups
}
func ResolveSettingsSection(raw, fallback string) string {
	switch raw {
	case "plugins":
		raw = "plugin"
	case "skills":
		raw = "skill"
	case "codePreview":
		raw = "appearance"
	}
	for _, section := range SettingsSections() {
		if section.ID == raw {
			return raw
		}
	}
	for _, section := range SettingsSections() {
		if section.ID == fallback {
			return fallback
		}
	}
	return "general"
}
