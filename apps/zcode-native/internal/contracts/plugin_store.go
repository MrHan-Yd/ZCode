package contracts

import (
	"fmt"
	"strings"
)

// ND34 插件商店严格 DTO。
//
// Host 的 plugins/* 协议已由 shared 的 zod schema 校验；原生侧仍保留 Validate，
// 只拒绝会让 UI 或生命周期决策失真的空身份/非法枚举，不复制 Host 的业务校验。

// PluginScope 是插件安装/配置/启停的作用域。
type PluginScope string

const (
	PluginScopeUser      PluginScope = "user"
	PluginScopeWorkspace PluginScope = "workspace"
)

// Validate 校验作用域枚举。
func (s PluginScope) Validate() error {
	switch s {
	case PluginScopeUser, PluginScopeWorkspace:
		return nil
	default:
		return fmt.Errorf("插件作用域无效: %q", s)
	}
}

// PluginStoreTarget 是概览与写操作携带的 workspace 身份。
// 商店只管理本机 user inventory；WorkspaceIdentity 仅用于 Host 路由与隔离。
type PluginStoreTarget struct {
	WorkspacePath     string `json:"workspacePath"`
	WorkspaceIdentity string `json:"workspaceIdentity,omitempty"`
}

// Validate 要求 workspacePath 非空。
func (t PluginStoreTarget) Validate() error {
	if strings.TrimSpace(t.WorkspacePath) == "" {
		return fmt.Errorf("插件商店缺少 workspacePath")
	}
	return nil
}

// Key 返回 workspace 身份键，复用 ND01 的 identity || path 规则。
func (t PluginStoreTarget) Key() string {
	if identity := strings.TrimSpace(t.WorkspaceIdentity); identity != "" {
		return identity
	}
	return strings.TrimSpace(t.WorkspacePath)
}

// PluginDiagnostic 是 Host 返回的插件诊断。
type PluginDiagnostic struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Severity string `json:"severity,omitempty"`
	PluginID string `json:"pluginId,omitempty"`
}

// Validate 校验诊断严重度；Code/Message 允许为空以兼容旧 Host。
func (d PluginDiagnostic) Validate() error {
	switch d.Severity {
	case "", "warning", "error":
		return nil
	default:
		return fmt.Errorf("插件诊断严重度无效: %q", d.Severity)
	}
}

// IsError 判断阻断性诊断。
func (d PluginDiagnostic) IsError() bool { return d.Severity == "error" }

// PluginRefreshFailure 是市场源最近一次刷新失败。
type PluginRefreshFailure struct {
	Code     string `json:"code"`
	FailedAt string `json:"failedAt"`
	Message  string `json:"message"`
}

// PluginStoreListing 是目录条目的展示元数据；全部可选。
type PluginStoreListing struct {
	DisplayName        string              `json:"displayName,omitempty"`
	DisplayNameI18n    map[string]string   `json:"displayNameI18n,omitempty"`
	DescriptionI18n    map[string]string   `json:"descriptionI18n,omitempty"`
	Icon               string              `json:"icon,omitempty"`
	Category           string              `json:"category,omitempty"`
	Author             string              `json:"author,omitempty"`
	AuthorURL          string              `json:"authorUrl,omitempty"`
	Homepage           string              `json:"homepage,omitempty"`
	PrivacyPolicy      string              `json:"privacyPolicy,omitempty"`
	TermsOfService     string              `json:"termsOfService,omitempty"`
	HeroImage          string              `json:"heroImage,omitempty"`
	ExamplePrompts     []string            `json:"examplePrompts,omitempty"`
	ExamplePromptsI18n map[string][]string `json:"examplePromptsI18n,omitempty"`
	RequiresPaidPlan   bool                `json:"requiresPaidPlan,omitempty"`
}

// PluginMarketplace 是市场来源概览。
type PluginMarketplace struct {
	ID             string                `json:"id"`
	Name           string                `json:"name"`
	Description    string                `json:"description,omitempty"`
	LastUpdated    string                `json:"lastUpdated,omitempty"`
	PluginCount    int                   `json:"pluginCount"`
	IsOfficial     bool                  `json:"isOfficial,omitempty"`
	Featured       []string              `json:"featured,omitempty"`
	RefreshFailure *PluginRefreshFailure `json:"refreshFailure,omitempty"`
}

// Validate 校验市场源身份与计数。
func (m PluginMarketplace) Validate() error {
	if strings.TrimSpace(m.ID) == "" {
		return fmt.Errorf("市场源缺少 id")
	}
	if strings.TrimSpace(m.Name) == "" {
		return fmt.Errorf("市场源 %s 缺少 name", m.ID)
	}
	if m.PluginCount < 0 {
		return fmt.Errorf("市场源 %s 的 pluginCount 为负", m.ID)
	}
	return nil
}

// PluginAvailable 是目录中的可安装插件。
type PluginAvailable struct {
	ID             string              `json:"id"`
	Name           string              `json:"name"`
	Marketplace    string              `json:"marketplace"`
	Description    string              `json:"description,omitempty"`
	Version        string              `json:"version,omitempty"`
	Installed      bool                `json:"installed"`
	ComponentTypes []string            `json:"componentTypes,omitempty"`
	Listing        *PluginStoreListing `json:"listing,omitempty"`
}

// Validate 校验可安装条目身份。
func (p PluginAvailable) Validate() error {
	if strings.TrimSpace(p.ID) == "" || strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Marketplace) == "" {
		return fmt.Errorf("可安装插件缺少 id/name/marketplace")
	}
	return nil
}

// PluginHookDetail 是插件声明的 Hook 明细。

type PluginCapability struct {
	Supported bool   `json:"supported"`
	Reason    string `json:"reason,omitempty"`
}

// PluginOverview 是商店页唯一数据源。
type PluginOverview struct {
	Marketplaces       []PluginMarketplace `json:"marketplaces"`
	AvailablePlugins   []PluginAvailable   `json:"availablePlugins"`
	InstalledPlugins   []PluginInstalled   `json:"installedPlugins"`
	RestorableBuiltins []PluginAvailable   `json:"restorableBuiltins"`
	Diagnostics        []PluginDiagnostic  `json:"diagnostics"`
	Capability         PluginCapability    `json:"capability"`
	// RuntimeInfos 是 transport 在同一次概览中附带读取的 plugins/list 运行时信息；
	// 不参与 overview 的 JSON 编解码，避免把两个 Host 方法混成一个协议形状。
	RuntimeInfos []PluginInfo `json:"-"`
}

// Validate 校验概览中所有条目的关键身份。
func (o PluginOverview) Validate() error {
	for _, marketplace := range o.Marketplaces {
		if err := marketplace.Validate(); err != nil {
			return err
		}
	}
	for _, plugin := range o.AvailablePlugins {
		if err := plugin.Validate(); err != nil {
			return err
		}
	}
	for _, plugin := range o.InstalledPlugins {
		if err := plugin.Validate(); err != nil {
			return err
		}
	}
	for _, plugin := range o.RestorableBuiltins {
		if err := plugin.Validate(); err != nil {
			return err
		}
	}
	for _, diagnostic := range o.Diagnostics {
		if err := diagnostic.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Clone 返回切片副本，避免控制器快照与后续替换共享可变 header。
func (o PluginOverview) Clone() PluginOverview {
	clone := o
	clone.Marketplaces = append([]PluginMarketplace(nil), o.Marketplaces...)
	clone.AvailablePlugins = append([]PluginAvailable(nil), o.AvailablePlugins...)
	clone.InstalledPlugins = append([]PluginInstalled(nil), o.InstalledPlugins...)
	clone.RestorableBuiltins = append([]PluginAvailable(nil), o.RestorableBuiltins...)
	clone.Diagnostics = append([]PluginDiagnostic(nil), o.Diagnostics...)
	clone.RuntimeInfos = append([]PluginInfo(nil), o.RuntimeInfos...)
	return clone
}

// PluginMarketplaceMutation 是来源新增/移除/刷新结果。
