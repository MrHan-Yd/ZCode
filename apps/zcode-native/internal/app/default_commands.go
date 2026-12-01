package app

import "zcode-native/internal/contracts"

// DefaultCommands 返回 ND09 可用的命令注册表。
//
// 尚未实现的能力以 Disabled 保留可见，避免出现点了没反应的命令；
// 命令 ID 由 UI 的 handler 映射到具体动作。
func DefaultCommands() []contracts.Command {
	return []contracts.Command{
		{
			ID:       "open-workspace",
			Section:  contracts.CommandSectionSuggested,
			Title:    "打开文件夹",
			Keywords: []string{"open", "folder", "workspace", "目录", "项目"},
			Shortcut: "Ctrl+O",
		},
		{
			ID:       "toggle-archived",
			Section:  contracts.CommandSectionSuggested,
			Title:    "显示归档任务",
			Keywords: []string{"archive", "archived", "归档", "任务"},
		},
		{
			ID:       "new-task",
			Section:  contracts.CommandSectionChat,
			Title:    "新建任务",
			Keywords: []string{"new", "task", "chat", "新建", "会话"},
			Shortcut: "Ctrl+N",
			Disabled: true,
		},
		{
			ID:       "navigate-back",
			Section:  contracts.CommandSectionNavigation,
			Title:    "后退",
			Keywords: []string{"back", "previous", "后退", "返回"},
			Shortcut: "Ctrl+[",
		},
		{
			ID:       "navigate-forward",
			Section:  contracts.CommandSectionNavigation,
			Title:    "前进",
			Keywords: []string{"forward", "next", "前进"},
			Shortcut: "Ctrl+]",
		},
		{
			ID:       "open-settings",
			Section:  contracts.CommandSectionConfigure,
			Title:    "打开设置",
			Keywords: []string{"settings", "preferences", "设置"},
			Disabled: true,
		},
		{
			ID:       "open-automations",
			Section:  contracts.CommandSectionPanels,
			Title:    "自动化",
			Keywords: []string{"automations", "schedule", "自动化", "定时"},
			Disabled: true,
		},
	}
}
