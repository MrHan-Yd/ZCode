package app

import (
	"context"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
)

func (c *PluginStoreController) RefreshAll() {
	c.runOperation("marketplace:update:__all__", true, func(ctx context.Context, target contracts.PluginStoreTarget, operationID string) operationOutcome {
		result, err := c.gateway.UpdateMarketplace(ctx, target, "", operationID)
		return operationOutcome{diagnostics: result.Diagnostics, err: err}
	})
}

// AutoRefreshOfficial 是进入商店页时的官方市场节流刷新。
func (c *PluginStoreController) AutoRefreshOfficial() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed || c.gateway == nil || !c.snapshot.Loaded || c.snapshot.Busy != "" || c.snapshot.Loading {
		c.mu.Unlock()
		return
	}
	official := ""
	for _, marketplace := range c.snapshot.Overview.Marketplaces {
		if contracts.IsPublicPluginMarketplace(marketplace.ID) {
			official = marketplace.ID
			break
		}
	}
	if official == "" {
		c.mu.Unlock()
		return
	}
	now := c.now()
	if !c.autoRefreshAt.IsZero() && now.Sub(c.autoRefreshAt) < pluginAutoRefreshWindow {
		c.mu.Unlock()
		return
	}
	c.autoRefreshAt = now
	c.mu.Unlock()
	c.RefreshMarketplace(official)
}

// RefreshMarketplace 刷新单个市场源；空 id 表示全部。
func (c *PluginStoreController) RefreshMarketplace(marketplace string) {
	marketplace = strings.TrimSpace(marketplace)
	c.runOperation(pluginBusyKey("marketplace:update", marketplace), true, func(ctx context.Context, target contracts.PluginStoreTarget, operationID string) operationOutcome {
		result, err := c.gateway.UpdateMarketplace(ctx, target, marketplace, operationID)
		return operationOutcome{diagnostics: result.Diagnostics, err: err}
	})
}

// AddMarketplace 新增市场源。
func (c *PluginStoreController) AddMarketplace(source string) {
	source = strings.TrimSpace(source)
	if source == "" {
		c.setOperationError(fmt.Errorf("请输入市场源地址"))
		return
	}
	c.runOperation(pluginBusyKey("marketplace:add", source), true, func(ctx context.Context, target contracts.PluginStoreTarget, operationID string) operationOutcome {
		result, err := c.gateway.AddMarketplace(ctx, target, source, operationID)
		return operationOutcome{diagnostics: result.Diagnostics, err: err, notice: "已添加市场源"}
	})
}

// RemoveMarketplace 移除市场源；不卸载已有插件。
func (c *PluginStoreController) RemoveMarketplace(marketplace string) {
	marketplace = strings.TrimSpace(marketplace)
	if marketplace == "" {
		c.setOperationError(fmt.Errorf("缺少市场源"))
		return
	}
	c.runOperation(pluginBusyKey("marketplace:remove", marketplace), false, func(ctx context.Context, target contracts.PluginStoreTarget, _ string) operationOutcome {
		result, err := c.gateway.RemoveMarketplace(ctx, target, marketplace)
		return operationOutcome{diagnostics: result.Diagnostics, err: err, notice: "已移除市场源"}
	})
}

// Install 安装目录插件。
func (c *PluginStoreController) Install(pluginName, marketplace string) {
	pluginName, marketplace = strings.TrimSpace(pluginName), strings.TrimSpace(marketplace)
	if pluginName == "" || marketplace == "" {
		c.setOperationError(fmt.Errorf("安装缺少插件身份"))
		return
	}
	c.runOperation(pluginBusyKey("plugin:install", pluginName), true, func(ctx context.Context, target contracts.PluginStoreTarget, operationID string) operationOutcome {
		result, err := c.gateway.Install(ctx, target, pluginName, marketplace, operationID)
		return operationOutcome{diagnostics: result.Diagnostics, err: err, notice: "已安装插件"}
	})
}

// RestoreBuiltin 恢复被卸载的内置插件。
func (c *PluginStoreController) RestoreBuiltin(pluginID string) {
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" {
		c.setOperationError(fmt.Errorf("恢复内置插件缺少 pluginId"))
		return
	}
	c.runOperation(pluginBusyKey("plugin:restore", pluginID), false, func(ctx context.Context, target contracts.PluginStoreTarget, _ string) operationOutcome {
		result, err := c.gateway.RestoreBuiltin(ctx, target, pluginID)
		return operationOutcome{diagnostics: result.Diagnostics, err: err, notice: "已恢复内置插件"}
	})
}

// Update 更新已安装插件。
func (c *PluginStoreController) Update(pluginID string) {
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" {
		c.setOperationError(fmt.Errorf("更新插件缺少 pluginId"))
		return
	}
	c.runOperation(pluginBusyKey("plugin:update", pluginID), true, func(ctx context.Context, target contracts.PluginStoreTarget, _ string) operationOutcome {
		result, err := c.gateway.Update(ctx, target, pluginID)
		return operationOutcome{diagnostics: result.Diagnostics, err: err, notice: "已更新插件"}
	})
}

// Uninstall 卸载插件并移除缓存。
func (c *PluginStoreController) Uninstall(pluginID string) {
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" {
		c.setOperationError(fmt.Errorf("卸载插件缺少 pluginId"))
		return
	}
	c.runOperation(pluginBusyKey("plugin:uninstall", pluginID), false, func(ctx context.Context, target contracts.PluginStoreTarget, _ string) operationOutcome {
		result, err := c.gateway.Uninstall(ctx, target, pluginID)
		return operationOutcome{diagnostics: result.Diagnostics, err: err, notice: "已卸载插件"}
	})
}

// SetEnabled 启用/停用插件。
func (c *PluginStoreController) SetEnabled(pluginID string, enabled bool) {
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" {
		c.setOperationError(fmt.Errorf("插件启停缺少 pluginId"))
		return
	}
	c.runOperation(pluginBusyKey("plugin:enable", pluginID), true, func(ctx context.Context, target contracts.PluginStoreTarget, operationID string) operationOutcome {
		result, err := c.gateway.SetEnabled(ctx, target, pluginID, enabled, operationID)
		notice := "已停用插件"
		if enabled {
			notice = "已启用插件"
		}
		return operationOutcome{diagnostics: nil, err: err, notice: notice, validate: func() error { return result.Validate() }}
	})
}

// Configure 保存插件用户配置；clearKeys 在本次提交中清空。
func (c *PluginStoreController) Configure(pluginID string, options map[string]any, clearKeys []string) {
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" {
		c.setOperationError(fmt.Errorf("插件配置缺少 pluginId"))
		return
	}
	c.runOperation(pluginBusyKey("plugin:configure", pluginID), false, func(ctx context.Context, target contracts.PluginStoreTarget, _ string) operationOutcome {
		result, err := c.gateway.Configure(ctx, target, pluginID, options, clearKeys)
		return operationOutcome{diagnostics: result.Diagnostics, err: err, notice: "已保存插件配置"}
	})
}

// ResetConfig 重置插件用户配置。
func (c *PluginStoreController) ResetConfig(pluginID string) {
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" {
		c.setOperationError(fmt.Errorf("重置插件配置缺少 pluginId"))
		return
	}
	c.runOperation(pluginBusyKey("plugin:reset", pluginID), false, func(ctx context.Context, target contracts.PluginStoreTarget, _ string) operationOutcome {
		result, err := c.gateway.ResetConfig(ctx, target, pluginID)
		return operationOutcome{diagnostics: result.Diagnostics, err: err, notice: "已重置插件配置"}
	})
}

// Describe 按需枚举未安装候选的组件；force 跳过缓存重试。
