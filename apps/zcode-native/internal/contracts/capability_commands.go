package contracts

import (
	"fmt"
	"sort"
	"strings"
)

// SettingsDirectoryLocation 对应 classic 位置元数据。
type SettingsDirectoryLocation struct {
	Source        string `json:"source"`
	Scope         string `json:"scope"`
	DirectoryPath string `json:"directoryPath"`
	ProjectPath   string `json:"projectPath,omitempty"`
}

// CommandView 是 commands.list 的单条投影。
type CommandView struct {
	ID                string                     `json:"id"`
	Name              string                     `json:"name"`
	Prompt            string                     `json:"prompt"`
	Content           string                     `json:"content"`
	FilePath          string                     `json:"filePath"`
	Description       string                     `json:"description,omitempty"`
	ArgumentHint      string                     `json:"argumentHint,omitempty"`
	Source            string                     `json:"source"`
	AgentSource       string                     `json:"agentSource,omitempty"`
	Location          *SettingsDirectoryLocation `json:"location,omitempty"`
	Enabled           bool                       `json:"enabled"`
	Scope             string                     `json:"scope"`
	ProjectPath       string                     `json:"projectPath,omitempty"`
	PluginName        string                     `json:"pluginName,omitempty"`
	PluginMarketplace string                     `json:"pluginMarketplace,omitempty"`
	PluginEnabled     bool                       `json:"pluginEnabled,omitempty"`
}

// CommandsCapability 表示 Host 是否允许用户级命令。
type CommandsCapability struct {
	UserScopeAvailable bool   `json:"userScopeAvailable"`
	UserScopeReason    string `json:"userScopeReason,omitempty"`
}

// CommandsListResult 是 commands.list 的严格投影。
type CommandsListResult struct {
	Commands       []CommandView      `json:"commands"`
	UserCommands   []CommandView      `json:"userCommands"`
	PluginCommands []CommandView      `json:"pluginCommands"`
	Capability     CommandsCapability `json:"capability"`
}

// IsPluginCommand 判断是否插件命令（只读）。
func (c CommandView) IsPluginCommand() bool { return c.Source == "plugin" }

// Validate 校验命令条目的必填字段与来源。
func (c CommandView) Validate() error {
	if strings.TrimSpace(c.ID) == "" || strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("命令缺少 id/name")
	}
	if strings.TrimSpace(c.FilePath) == "" {
		return fmt.Errorf("命令缺少 filePath")
	}
	switch c.Source {
	case "user", "plugin":
	default:
		return fmt.Errorf("未知命令 source %q", c.Source)
	}
	if c.Scope != "" && c.Scope != "global" && c.Scope != "project" {
		return fmt.Errorf("未知命令 scope %q", c.Scope)
	}
	return nil
}

// Validate 校验列表结果。
func (r CommandsListResult) Validate() error {
	for _, group := range [][]CommandView{r.Commands, r.UserCommands, r.PluginCommands} {
		for _, command := range group {
			if err := command.Validate(); err != nil {
				return err
			}
		}
	}
	return nil
}

// CommandStorageLevel 只允许 user/project；空值按 user。
func NormalizeCommandStorage(raw string) (string, error) {
	switch strings.TrimSpace(raw) {
	case "", "user":
		return "user", nil
	case "project":
		return "project", nil
	default:
		return "", fmt.Errorf("未知命令存储级别 %q", raw)
	}
}

// FilterCommands 按分段、query 与 source 过滤。
func FilterCommands(commands []CommandView, query, tab, source string) []CommandView {
	filtered := make([]CommandView, 0, len(commands))
	for _, command := range commands {
		if tab == "workspace" {
			if command.Source == "plugin" {
				continue
			}
			if command.Scope != "project" {
				continue
			}
		}
		if tab == "user" && command.Scope == "project" {
			continue
		}
		if source != "" && source != "all" && command.Source != source {
			continue
		}
		if !capabilitySearchMatch(query, command.Name, command.Description, command.ID, command.FilePath, command.PluginName) {
			continue
		}
		filtered = append(filtered, command)
	}
	return filtered
}

// SortCommands 稳定排序：user 先于 plugin，全局先于项目，再按名称。
func SortCommands(commands []CommandView) {
	sort.SliceStable(commands, func(i, j int) bool {
		left, right := commands[i], commands[j]
		if left.Source != right.Source {
			return left.Source == "user"
		}
		if left.Scope != right.Scope {
			return left.Scope != "project"
		}
		if nameLeft, nameRight := strings.ToLower(left.Name), strings.ToLower(right.Name); nameLeft != nameRight {
			return nameLeft < nameRight
		}
		return left.ID < right.ID
	})
}

// CommandConfig 是 create/update 的写入配置。
type CommandConfig struct {
	Name         string `json:"name"`
	Prompt       string `json:"prompt"`
	Description  string `json:"description,omitempty"`
	ArgumentHint string `json:"argumentHint,omitempty"`
}

// Validate 校验名称与 prompt；名称不包含路径分隔符，避免越界写文件。
func (c CommandConfig) Validate() error {
	name := strings.TrimSpace(c.Name)
	if name == "" {
		return fmt.Errorf("命令名称不能为空")
	}
	if strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return fmt.Errorf("命令名称不能包含路径分隔符")
	}
	if len(name) > 128 {
		return fmt.Errorf("命令名称过长")
	}
	if strings.TrimSpace(c.Prompt) == "" {
		return fmt.Errorf("命令 prompt 不能为空")
	}
	return validateCapabilityText("命令 prompt", c.Prompt, true)
}
