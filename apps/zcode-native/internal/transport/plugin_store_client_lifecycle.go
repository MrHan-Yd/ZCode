package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

func (c *PluginStoreClient) AddMarketplace(ctx context.Context, target contracts.PluginStoreTarget, source, operationID string) (contracts.PluginMarketplaceMutation, error) {
	source = strings.TrimSpace(source)
	if source == "" {
		return contracts.PluginMarketplaceMutation{}, fmt.Errorf("添加市场源缺少 source")
	}
	if err := target.Validate(); err != nil {
		return contracts.PluginMarketplaceMutation{}, err
	}
	args := pluginWorkspaceArgs(target)
	args["source"] = source
	if operationID = strings.TrimSpace(operationID); operationID != "" {
		args["operationId"] = operationID
	}
	return c.mutateMarketplace(ctx, "addPluginMarketplace", args)
}

func (c *PluginStoreClient) RemoveMarketplace(ctx context.Context, target contracts.PluginStoreTarget, marketplace string) (contracts.PluginMarketplaceMutation, error) {
	marketplace = strings.TrimSpace(marketplace)
	if marketplace == "" {
		return contracts.PluginMarketplaceMutation{}, fmt.Errorf("移除市场源缺少 marketplace")
	}
	if err := target.Validate(); err != nil {
		return contracts.PluginMarketplaceMutation{}, err
	}
	args := pluginWorkspaceArgs(target)
	args["marketplace"] = marketplace
	return c.mutateMarketplace(ctx, "removePluginMarketplace", args)
}

func (c *PluginStoreClient) UpdateMarketplace(ctx context.Context, target contracts.PluginStoreTarget, marketplace, operationID string) (contracts.PluginMarketplaceMutation, error) {
	if err := target.Validate(); err != nil {
		return contracts.PluginMarketplaceMutation{}, err
	}
	args := pluginWorkspaceArgs(target)
	if marketplace = strings.TrimSpace(marketplace); marketplace != "" {
		args["marketplace"] = marketplace
	}
	if operationID = strings.TrimSpace(operationID); operationID != "" {
		args["operationId"] = operationID
	}
	return c.mutateMarketplace(ctx, "updatePluginMarketplace", args)
}

func (c *PluginStoreClient) mutateMarketplace(ctx context.Context, method string, args map[string]any) (contracts.PluginMarketplaceMutation, error) {
	raw, err := c.call(ctx, method, []any{args})
	if err != nil {
		return contracts.PluginMarketplaceMutation{}, err
	}
	var result contracts.PluginMarketplaceMutation
	if err = json.Unmarshal(raw, &result); err != nil {
		return contracts.PluginMarketplaceMutation{}, fmt.Errorf("%w: 市场源结果无效: %v", contracts.ErrProtocol, err)
	}
	for _, marketplace := range result.Marketplaces {
		if err = marketplace.Validate(); err != nil {
			return contracts.PluginMarketplaceMutation{}, fmt.Errorf("%w: %v", contracts.ErrProtocol, err)
		}
	}
	return result, nil
}

func (c *PluginStoreClient) Install(ctx context.Context, target contracts.PluginStoreTarget, pluginName, marketplace, operationID string) (contracts.PluginInstallResult, error) {
	pluginName, marketplace = strings.TrimSpace(pluginName), strings.TrimSpace(marketplace)
	if pluginName == "" || marketplace == "" {
		return contracts.PluginInstallResult{}, fmt.Errorf("安装插件缺少 pluginName/marketplace")
	}
	if err := target.Validate(); err != nil {
		return contracts.PluginInstallResult{}, err
	}
	args := pluginWorkspaceArgs(target)
	args["pluginName"] = pluginName
	args["marketplace"] = marketplace
	args["scope"] = string(contracts.PluginScopeUser)
	if operationID = strings.TrimSpace(operationID); operationID != "" {
		args["operationId"] = operationID
	}
	return c.installResult(ctx, "installPlugin", args)
}

func (c *PluginStoreClient) Update(ctx context.Context, target contracts.PluginStoreTarget, pluginID string) (contracts.PluginInstallResult, error) {
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" {
		return contracts.PluginInstallResult{}, fmt.Errorf("更新插件缺少 pluginId")
	}
	if err := target.Validate(); err != nil {
		return contracts.PluginInstallResult{}, err
	}
	args := pluginWorkspaceArgs(target)
	args["pluginId"] = pluginID
	return c.installResult(ctx, "updatePlugin", args)
}

func (c *PluginStoreClient) installResult(ctx context.Context, method string, args map[string]any) (contracts.PluginInstallResult, error) {
	raw, err := c.call(ctx, method, []any{args})
	if err != nil {
		return contracts.PluginInstallResult{}, err
	}
	var result contracts.PluginInstallResult
	if err = json.Unmarshal(raw, &result); err != nil {
		return contracts.PluginInstallResult{}, fmt.Errorf("%w: 插件安装结果无效: %v", contracts.ErrProtocol, err)
	}
	for _, plugin := range result.InstalledPlugins {
		if err = plugin.Validate(); err != nil {
			return contracts.PluginInstallResult{}, fmt.Errorf("%w: %v", contracts.ErrProtocol, err)
		}
	}
	return result, nil
}

func (c *PluginStoreClient) Uninstall(ctx context.Context, target contracts.PluginStoreTarget, pluginID string) (contracts.PluginUninstallResult, error) {
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" {
		return contracts.PluginUninstallResult{}, fmt.Errorf("卸载插件缺少 pluginId")
	}
	if err := target.Validate(); err != nil {
		return contracts.PluginUninstallResult{}, err
	}
	args := pluginWorkspaceArgs(target)
	args["pluginId"] = pluginID
	args["removeCache"] = true
	raw, err := c.call(ctx, "uninstallPlugin", []any{args})
	if err != nil {
		return contracts.PluginUninstallResult{}, err
	}
	var result contracts.PluginUninstallResult
	if err = json.Unmarshal(raw, &result); err != nil {
		return contracts.PluginUninstallResult{}, fmt.Errorf("%w: 插件卸载结果无效: %v", contracts.ErrProtocol, err)
	}
	if result.RemovedPlugin != nil {
		if err = result.RemovedPlugin.Validate(); err != nil {
			return contracts.PluginUninstallResult{}, fmt.Errorf("%w: %v", contracts.ErrProtocol, err)
		}
	}
	return result, nil
}

func (c *PluginStoreClient) RestoreBuiltin(ctx context.Context, target contracts.PluginStoreTarget, pluginID string) (contracts.PluginRestoreBuiltinResult, error) {
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" {
		return contracts.PluginRestoreBuiltinResult{}, fmt.Errorf("恢复内置插件缺少 pluginId")
	}
	if err := target.Validate(); err != nil {
		return contracts.PluginRestoreBuiltinResult{}, err
	}
	args := pluginWorkspaceArgs(target)
	args["pluginId"] = pluginID
	raw, err := c.call(ctx, "restoreBuiltinPlugin", []any{args})
	if err != nil {
		return contracts.PluginRestoreBuiltinResult{}, err
	}
	var result contracts.PluginRestoreBuiltinResult
	if err = json.Unmarshal(raw, &result); err != nil {
		return contracts.PluginRestoreBuiltinResult{}, fmt.Errorf("%w: 恢复内置结果无效: %v", contracts.ErrProtocol, err)
	}
	if strings.TrimSpace(result.PluginID) == "" {
		return contracts.PluginRestoreBuiltinResult{}, fmt.Errorf("%w: 恢复内置结果缺少 pluginId", contracts.ErrProtocol)
	}
	return result, nil
}

func (c *PluginStoreClient) SetEnabled(ctx context.Context, target contracts.PluginStoreTarget, pluginID string, enabled bool, operationID string) (contracts.PluginSetEnabledResult, error) {
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" {
		return contracts.PluginSetEnabledResult{}, fmt.Errorf("插件启停缺少 pluginId")
	}
	if err := target.Validate(); err != nil {
		return contracts.PluginSetEnabledResult{}, err
	}
	args := pluginWorkspaceArgs(target)
	args["pluginId"] = pluginID
	args["enabled"] = enabled
	args["scope"] = string(contracts.PluginScopeUser)
	if operationID = strings.TrimSpace(operationID); operationID != "" {
		args["operationId"] = operationID
	}
	raw, err := c.call(ctx, "setPluginEnabled", []any{args})
	if err != nil {
		return contracts.PluginSetEnabledResult{}, err
	}
	var result contracts.PluginSetEnabledResult
	if err = json.Unmarshal(raw, &result); err != nil {
		return contracts.PluginSetEnabledResult{}, fmt.Errorf("%w: 插件启停结果无效: %v", contracts.ErrProtocol, err)
	}
	if err = result.Validate(); err != nil {
		return contracts.PluginSetEnabledResult{}, fmt.Errorf("%w: %v", contracts.ErrProtocol, err)
	}
	return result, nil
}

func (c *PluginStoreClient) Configure(ctx context.Context, target contracts.PluginStoreTarget, pluginID string, options map[string]any, clearKeys []string) (contracts.PluginConfigureResult, error) {
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" {
		return contracts.PluginConfigureResult{}, fmt.Errorf("配置插件缺少 pluginId")
	}
	if err := target.Validate(); err != nil {
		return contracts.PluginConfigureResult{}, err
	}
	if options == nil {
		options = map[string]any{}
	}
	args := pluginWorkspaceArgs(target)
	args["pluginId"] = pluginID
	args["options"] = options
	args["scope"] = string(contracts.PluginScopeUser)
	if len(clearKeys) > 0 {
		args["clearOptionKeys"] = clearKeys
	}
	return c.configureResult(ctx, "configurePlugin", args)
}

func (c *PluginStoreClient) ResetConfig(ctx context.Context, target contracts.PluginStoreTarget, pluginID string) (contracts.PluginConfigureResult, error) {
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" {
		return contracts.PluginConfigureResult{}, fmt.Errorf("重置插件配置缺少 pluginId")
	}
	if err := target.Validate(); err != nil {
		return contracts.PluginConfigureResult{}, err
	}
	args := pluginWorkspaceArgs(target)
	args["pluginId"] = pluginID
	args["scope"] = string(contracts.PluginScopeUser)
	return c.configureResult(ctx, "resetPluginConfig", args)
}

func (c *PluginStoreClient) configureResult(ctx context.Context, method string, args map[string]any) (contracts.PluginConfigureResult, error) {
	raw, err := c.call(ctx, method, []any{args})
	if err != nil {
		return contracts.PluginConfigureResult{}, err
	}
	var result contracts.PluginConfigureResult
	if err = json.Unmarshal(raw, &result); err != nil {
		return contracts.PluginConfigureResult{}, fmt.Errorf("%w: 插件配置结果无效: %v", contracts.ErrProtocol, err)
	}
	if strings.TrimSpace(result.PluginID) == "" {
		return contracts.PluginConfigureResult{}, fmt.Errorf("%w: 插件配置结果缺少 pluginId", contracts.ErrProtocol)
	}
	return result, nil
}

func (c *PluginStoreClient) ValidateSource(ctx context.Context, target contracts.PluginStoreTarget, source string) (contracts.PluginValidateResult, error) {
	source = strings.TrimSpace(source)
	if source == "" {
		return contracts.PluginValidateResult{}, fmt.Errorf("校验市场源缺少 source")
	}
	if err := target.Validate(); err != nil {
		return contracts.PluginValidateResult{}, err
	}
	args := pluginWorkspaceArgs(target)
	args["source"] = source
	raw, err := c.call(ctx, "validatePlugin", []any{args})
	if err != nil {
		return contracts.PluginValidateResult{}, err
	}
	var result contracts.PluginValidateResult
	if err = json.Unmarshal(raw, &result); err != nil {
		return contracts.PluginValidateResult{}, fmt.Errorf("%w: 市场源校验结果无效: %v", contracts.ErrProtocol, err)
	}
	for _, diagnostic := range result.Diagnostics {
		if err = diagnostic.Validate(); err != nil {
			return contracts.PluginValidateResult{}, fmt.Errorf("%w: %v", contracts.ErrProtocol, err)
		}
	}
	return result, nil
}

func (c *PluginStoreClient) Describe(ctx context.Context, target contracts.PluginStoreTarget, pluginName, marketplace string) (contracts.PluginDescribeResult, error) {
	pluginName, marketplace = strings.TrimSpace(pluginName), strings.TrimSpace(marketplace)
	if pluginName == "" || marketplace == "" {
		return contracts.PluginDescribeResult{}, fmt.Errorf("describe 缺少 pluginName/marketplace")
	}
	if err := target.Validate(); err != nil {
		return contracts.PluginDescribeResult{}, err
	}
	args := pluginWorkspaceArgs(target)
	args["pluginName"] = pluginName
	args["marketplace"] = marketplace
	raw, err := c.call(ctx, "describePlugin", []any{args})
	if err != nil {
		return contracts.PluginDescribeResult{}, err
	}
	var result contracts.PluginDescribeResult
	if err = json.Unmarshal(raw, &result); err != nil {
		return contracts.PluginDescribeResult{}, fmt.Errorf("%w: 插件详情无效: %v", contracts.ErrProtocol, err)
	}
	if err = result.Validate(); err != nil {
		return contracts.PluginDescribeResult{}, fmt.Errorf("%w: %v", contracts.ErrProtocol, err)
	}
	for _, diagnostic := range result.Diagnostics {
		if err = diagnostic.Validate(); err != nil {
			return contracts.PluginDescribeResult{}, fmt.Errorf("%w: %v", contracts.ErrProtocol, err)
		}
	}
	return result, nil
}

func (c *PluginStoreClient) CancelOperation(ctx context.Context, operationID string) (bool, error) {
	operationID = strings.TrimSpace(operationID)
	if operationID == "" {
		return false, fmt.Errorf("取消插件操作缺少 operationId")
	}
	raw, err := c.call(ctx, "cancelPluginOperation", []any{map[string]any{"operationId": operationID}})
	if err != nil {
		return false, err
	}
	var result contracts.PluginCancelResult
	if err = json.Unmarshal(raw, &result); err != nil {
		return false, fmt.Errorf("%w: 取消结果无效: %v", contracts.ErrProtocol, err)
	}
	return result.Cancelled, nil
}

func (c *PluginStoreClient) WatchProgress(ctx context.Context, operationID string) (ports.EventStream, error) {
	operationID = strings.TrimSpace(operationID)
	if operationID == "" {
		return nil, fmt.Errorf("订阅插件进度缺少 operationId")
	}
	if c == nil || c.source == nil {
		return nil, fmt.Errorf("插件商店 client 未初始化")
	}
	conn, err := c.source.Channel()
	if err != nil {
		return nil, fmt.Errorf("插件 Host 连接不可用: %w", err)
	}
	if conn == nil {
		return nil, fmt.Errorf("插件 Host 尚未连接")
	}
	stream, err := conn.Listen(ctx, ChannelPluginManagement, "onDynamicPluginOperationProgress", operationID)
	if err != nil {
		return nil, fmt.Errorf("订阅插件操作进度失败: %w", err)
	}
	return stream, nil
}

var _ ports.PluginStoreGateway = (*PluginStoreClient)(nil)
