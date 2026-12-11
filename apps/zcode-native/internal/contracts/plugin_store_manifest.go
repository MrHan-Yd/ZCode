package contracts

import (
	"fmt"
	"strings"
)

type PluginHookDetail struct {
	Event         string   `json:"event"`
	Matcher       string   `json:"matcher,omitempty"`
	Type          string   `json:"type"`
	Command       string   `json:"command"`
	Args          []string `json:"args,omitempty"`
	Async         *bool    `json:"async,omitempty"`
	Shell         any      `json:"shell,omitempty"`
	Timeout       float64  `json:"timeout,omitempty"`
	TimeoutMs     int      `json:"timeoutMs,omitempty"`
	StatusMessage string   `json:"statusMessage,omitempty"`
	SourcePath    string   `json:"sourcePath"`
	Runnable      bool     `json:"runnable"`
}

// PluginComponentItem 是组件名称与可选描述。
type PluginComponentItem struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// PluginComponentGroup 是按 kind 分组的组件清单。
type PluginComponentGroup struct {
	Kind  string                `json:"kind"`
	Items []PluginComponentItem `json:"items"`
}

// PluginUserConfigOption 是 manifest 声明的用户配置项。
type PluginUserConfigOption struct {
	Default     any    `json:"default,omitempty"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
	Sensitive   bool   `json:"sensitive,omitempty"`
	Title       string `json:"title,omitempty"`
	Type        string `json:"type,omitempty"`
}

// PluginInfo 是运行时插件信息。
type PluginInfo struct {
	ID                 string                            `json:"id"`
	Name               string                            `json:"name"`
	Description        string                            `json:"description,omitempty"`
	Version            string                            `json:"version,omitempty"`
	Enabled            bool                              `json:"enabled"`
	Source             string                            `json:"source"`
	Marketplace        string                            `json:"marketplace"`
	Author             string                            `json:"author,omitempty"`
	AuthorURL          string                            `json:"authorUrl,omitempty"`
	Homepage           string                            `json:"homepage,omitempty"`
	SkillCount         int                               `json:"skillCount,omitempty"`
	SkillRootCount     int                               `json:"skillRootCount"`
	CommandRootCount   int                               `json:"commandRootCount"`
	Components         []PluginComponentGroup            `json:"components,omitempty"`
	DeclaredMCPServers []string                          `json:"declaredMcpServerNames,omitempty"`
	HostMCPServers     []string                          `json:"hostMcpServerNames,omitempty"`
	MCPServerNames     []string                          `json:"mcpServerNames,omitempty"`
	HookDetails        []PluginHookDetail                `json:"hookDetails,omitempty"`
	RootPath           string                            `json:"rootPath"`
	UserConfig         map[string]PluginUserConfigOption `json:"userConfig,omitempty"`
	ConfiguredOptions  map[string]any                    `json:"configuredOptions,omitempty"`
	PackageStatus      string                            `json:"packageStatus,omitempty"`
	RootSource         PluginScope                       `json:"rootSource,omitempty"`
	EnabledSource      PluginScope                       `json:"enabledSource,omitempty"`
	OptionSources      map[string]PluginScope            `json:"optionSources,omitempty"`
}

// IsPackageMissing 表示配置行存在但目标 Host 尚未物化插件包。
func (p PluginInfo) IsPackageMissing() bool { return p.PackageStatus == "missing" }

// Validate 校验插件身份与作用域来源。
func (p PluginInfo) Validate() error {
	if strings.TrimSpace(p.ID) == "" || strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Marketplace) == "" {
		return fmt.Errorf("插件缺少 id/name/marketplace")
	}
	for _, scope := range []PluginScope{p.RootSource, p.EnabledSource} {
		if scope != "" {
			if err := scope.Validate(); err != nil {
				return err
			}
		}
	}
	for key, scope := range p.OptionSources {
		if err := scope.Validate(); err != nil {
			return fmt.Errorf("配置项 %s: %w", key, err)
		}
	}
	for _, group := range p.Components {
		switch group.Kind {
		case "agent", "command", "skill", "hook", "mcp":
		default:
			return fmt.Errorf("插件 %s 的组件类型无效: %q", p.ID, group.Kind)
		}
	}
	return nil
}

// PluginInstalled 是已安装记录概览。
type PluginInstalled struct {
	ID             string              `json:"id"`
	Name           string              `json:"name"`
	Marketplace    string              `json:"marketplace"`
	Description    string              `json:"description,omitempty"`
	Version        string              `json:"version,omitempty"`
	Enabled        bool                `json:"enabled"`
	Scope          PluginScope         `json:"scope"`
	InstallPath    string              `json:"installPath,omitempty"`
	InstalledAt    string              `json:"installedAt,omitempty"`
	ComponentTypes []string            `json:"componentTypes,omitempty"`
	HookDetails    []PluginHookDetail  `json:"hookDetails,omitempty"`
	UpdateStatus   string              `json:"updateStatus,omitempty"`
	LatestVersion  string              `json:"latestVersion,omitempty"`
	Listing        *PluginStoreListing `json:"listing,omitempty"`
}

// Validate 校验已安装记录身份、作用域与更新状态。
func (p PluginInstalled) Validate() error {
	if strings.TrimSpace(p.ID) == "" || strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Marketplace) == "" {
		return fmt.Errorf("已安装插件缺少 id/name/marketplace")
	}
	if err := p.Scope.Validate(); err != nil {
		return err
	}
	switch p.UpdateStatus {
	case "", "none", "update-available", "version-changed":
	default:
		return fmt.Errorf("插件 %s 的更新状态无效: %q", p.ID, p.UpdateStatus)
	}
	return nil
}

// PluginCapability 是 Host 是否支持插件管理。
