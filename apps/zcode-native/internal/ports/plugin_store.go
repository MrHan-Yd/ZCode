package ports

import (
	"context"

	"zcode-native/internal/contracts"
)

// PluginStoreGateway 只访问窗口 base Host 的 plugin-management 服务。
//
// 插件目录、安装记录、播种抑制与操作取消的事实都在 Host；原生只发命令并读取投影。
type PluginStoreGateway interface {
	// Overview 读取插件概览；第二个返回值表示来源存在性是否已知。
	// 概览失败但 list 成功时返回仅运行时插件、known=false，不把“来源未知”伪装成“全部删除”。
	Overview(ctx context.Context, target contracts.PluginStoreTarget) (contracts.PluginOverview, bool, error)
	AddMarketplace(ctx context.Context, target contracts.PluginStoreTarget, source, operationID string) (contracts.PluginMarketplaceMutation, error)
	RemoveMarketplace(ctx context.Context, target contracts.PluginStoreTarget, marketplace string) (contracts.PluginMarketplaceMutation, error)
	UpdateMarketplace(ctx context.Context, target contracts.PluginStoreTarget, marketplace, operationID string) (contracts.PluginMarketplaceMutation, error)
	Install(ctx context.Context, target contracts.PluginStoreTarget, pluginName, marketplace, operationID string) (contracts.PluginInstallResult, error)
	Uninstall(ctx context.Context, target contracts.PluginStoreTarget, pluginID string) (contracts.PluginUninstallResult, error)
	Update(ctx context.Context, target contracts.PluginStoreTarget, pluginID string) (contracts.PluginInstallResult, error)
	RestoreBuiltin(ctx context.Context, target contracts.PluginStoreTarget, pluginID string) (contracts.PluginRestoreBuiltinResult, error)
	SetEnabled(ctx context.Context, target contracts.PluginStoreTarget, pluginID string, enabled bool, operationID string) (contracts.PluginSetEnabledResult, error)
	Configure(ctx context.Context, target contracts.PluginStoreTarget, pluginID string, options map[string]any, clearKeys []string) (contracts.PluginConfigureResult, error)
	ResetConfig(ctx context.Context, target contracts.PluginStoreTarget, pluginID string) (contracts.PluginConfigureResult, error)
	ValidateSource(ctx context.Context, target contracts.PluginStoreTarget, source string) (contracts.PluginValidateResult, error)
	Describe(ctx context.Context, target contracts.PluginStoreTarget, pluginName, marketplace string) (contracts.PluginDescribeResult, error)
	CancelOperation(ctx context.Context, operationID string) (bool, error)
	WatchProgress(ctx context.Context, operationID string) (EventStream, error)
}
