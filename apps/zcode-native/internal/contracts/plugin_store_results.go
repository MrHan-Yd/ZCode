package contracts

import "fmt"

type PluginMarketplaceMutation struct {
	Marketplace  *PluginMarketplace  `json:"marketplace,omitempty"`
	Marketplaces []PluginMarketplace `json:"marketplaces,omitempty"`
	Diagnostics  []PluginDiagnostic  `json:"diagnostics,omitempty"`
}

// PluginInstallResult 是安装/更新结果。
type PluginInstallResult struct {
	InstalledPlugins  []PluginInstalled  `json:"installedPlugins"`
	DependencyClosure []string           `json:"dependencyClosure"`
	Diagnostics       []PluginDiagnostic `json:"diagnostics"`
}

// PluginUninstallResult 是卸载结果。
type PluginUninstallResult struct {
	RemovedPlugin *PluginInstalled   `json:"removedPlugin,omitempty"`
	Diagnostics   []PluginDiagnostic `json:"diagnostics"`
}

// PluginRestoreBuiltinResult 是恢复内置插件结果。
type PluginRestoreBuiltinResult struct {
	PluginID    string             `json:"pluginId"`
	Diagnostics []PluginDiagnostic `json:"diagnostics"`
}

// PluginConfigureResult 是配置/重置结果。
type PluginConfigureResult struct {
	PluginID    string             `json:"pluginId"`
	Diagnostics []PluginDiagnostic `json:"diagnostics"`
}

// PluginSetEnabledResult 是启停结果。
type PluginSetEnabledResult struct {
	Plugin  PluginInfo `json:"plugin"`
	Enabled bool       `json:"enabled"`
}

// Validate 校验启停结果身份与状态一致。
func (r PluginSetEnabledResult) Validate() error {
	if err := r.Plugin.Validate(); err != nil {
		return err
	}
	if r.Plugin.Enabled != r.Enabled {
		return fmt.Errorf("插件 %s 启停结果不一致", r.Plugin.ID)
	}
	return nil
}

// PluginValidateResult 是来源/目录校验结果。
type PluginValidateResult struct {
	OK            bool               `json:"ok"`
	Diagnostics   []PluginDiagnostic `json:"diagnostics"`
	Compatibility struct {
		Runnable       []string `json:"runnable"`
		DiagnosticOnly []string `json:"diagnosticOnly"`
		Unsupported    []string `json:"unsupported"`
	} `json:"compatibility"`
}

// PluginDescribeMetadata 是 manifest 展示性回退字段。
type PluginDescribeMetadata struct {
	Author    string `json:"author,omitempty"`
	AuthorURL string `json:"authorUrl,omitempty"`
	Homepage  string `json:"homepage,omitempty"`
	Version   string `json:"version,omitempty"`
}

// PluginDescribeResult 是单插件组件按需枚举结果。
type PluginDescribeResult struct {
	Components  []PluginComponentGroup  `json:"components"`
	Diagnostics []PluginDiagnostic      `json:"diagnostics,omitempty"`
	Metadata    *PluginDescribeMetadata `json:"metadata,omitempty"`
}

// Validate 校验组件类型。
func (r PluginDescribeResult) Validate() error {
	for _, group := range r.Components {
		switch group.Kind {
		case "agent", "command", "skill", "hook", "mcp":
		default:
			return fmt.Errorf("describe 组件类型无效: %q", group.Kind)
		}
	}
	return nil
}

// PluginCancelResult 是取消操作回包。
type PluginCancelResult struct {
	OperationID string `json:"operationId"`
	Cancelled   bool   `json:"cancelled"`
}

// PluginProgressNotification 是操作进度事件。
type PluginProgressNotification struct {
	OperationID string `json:"operationId"`
	State       string `json:"state"`
}

// FirstErrorDiagnostic 返回第一条 error 诊断；没有时返回 false。
func FirstErrorDiagnostic(diagnostics []PluginDiagnostic) (PluginDiagnostic, bool) {
	for _, diagnostic := range diagnostics {
		if err := diagnostic.Validate(); err != nil {
			continue
		}
		if diagnostic.IsError() {
			return diagnostic, true
		}
	}
	return PluginDiagnostic{}, false
}
