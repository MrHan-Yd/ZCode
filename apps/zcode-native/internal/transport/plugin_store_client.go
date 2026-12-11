package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// PluginStoreClient 把原生插件商店映射到 Host 的 plugin-management 服务。
//
// 只做参数形状、结果解析与错误包装；busy 单飞、代际与自动刷新节流属于 app 层。
type PluginStoreClient struct{ source ports.ChannelSource }

// NewPluginStoreClientFrom 按需解析窗口 Host 连接；Host 重启后自动使用新连接。
func NewPluginStoreClientFrom(source ports.ChannelSource) (*PluginStoreClient, error) {
	if source == nil {
		return nil, fmt.Errorf("插件商店 client 需要原生 Host 连接来源")
	}
	return &PluginStoreClient{source: source}, nil
}

func (c *PluginStoreClient) call(ctx context.Context, method string, args []any) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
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
	raw, err := conn.Call(ctx, ChannelPluginManagement, method, args)
	if err != nil {
		return nil, fmt.Errorf("plugin-management.%s 失败: %w", method, err)
	}
	return raw, nil
}

// pluginWorkspaceArgs 构造 plugin-management 服务使用的 workspace 目标。
// 商店固定管理 user inventory，configScope 不由调用方覆盖。
func pluginWorkspaceArgs(target contracts.PluginStoreTarget) map[string]any {
	args := map[string]any{
		"workspacePath": strings.TrimSpace(target.WorkspacePath),
		"configScope":   string(contracts.PluginScopeUser),
	}
	if identity := strings.TrimSpace(target.WorkspaceIdentity); identity != "" {
		args["workspaceIdentity"] = identity
	}
	return args
}

func (c *PluginStoreClient) Overview(ctx context.Context, target contracts.PluginStoreTarget) (contracts.PluginOverview, bool, error) {
	if err := target.Validate(); err != nil {
		return contracts.PluginOverview{}, false, err
	}
	base := pluginWorkspaceArgs(target)
	type overviewResult struct {
		overview contracts.PluginOverview
		err      error
	}
	type listResult struct {
		plugins     []contracts.PluginInfo
		diagnostics []contracts.PluginDiagnostic
		err         error
	}
	overviewChannel := make(chan overviewResult, 1)
	listChannel := make(chan listResult, 1)
	go func() {
		raw, err := c.call(ctx, "getPluginsOverview", []any{base})
		if err != nil {
			overviewChannel <- overviewResult{err: err}
			return
		}
		var overview contracts.PluginOverview
		if err := json.Unmarshal(raw, &overview); err != nil {
			overviewChannel <- overviewResult{err: fmt.Errorf("%w: 插件概览无效: %v", contracts.ErrProtocol, err)}
			return
		}
		if err := overview.Validate(); err != nil {
			overviewChannel <- overviewResult{err: fmt.Errorf("%w: %v", contracts.ErrProtocol, err)}
			return
		}
		overviewChannel <- overviewResult{overview: overview}
	}()
	go func() {
		plugins, diagnostics, err := c.listPlugins(ctx, base)
		listChannel <- listResult{plugins: plugins, diagnostics: diagnostics, err: err}
	}()
	overviewOutcome := <-overviewChannel
	listOutcome := <-listChannel

	if overviewOutcome.err == nil && listOutcome.err == nil {
		overview := overviewOutcome.overview
		overview.RuntimeInfos = listOutcome.plugins
		overview.Diagnostics = append(append([]contracts.PluginDiagnostic(nil), listOutcome.diagnostics...), overview.Diagnostics...)
		return overview, true, nil
	}
	// overview 失败时按 list 降级：来源存在性未知，不能推导孤立状态。
	if listOutcome.err == nil {
		return contracts.PluginOverview{
			RuntimeInfos: listOutcome.plugins,
			Diagnostics:  listOutcome.diagnostics,
		}, false, nil
	}
	if overviewOutcome.err != nil {
		return contracts.PluginOverview{}, false, overviewOutcome.err
	}
	return contracts.PluginOverview{}, false, listOutcome.err
}

func (c *PluginStoreClient) listPlugins(ctx context.Context, base map[string]any) (plugins []contracts.PluginInfo, diagnostics []contracts.PluginDiagnostic, err error) {
	raw, err := c.call(ctx, "listPlugins", []any{base})
	if err != nil {
		return nil, nil, err
	}
	var result struct {
		Plugins     []contracts.PluginInfo       `json:"plugins"`
		Diagnostics []contracts.PluginDiagnostic `json:"diagnostics"`
	}
	if err = json.Unmarshal(raw, &result); err != nil {
		return nil, nil, fmt.Errorf("%w: 插件列表无效: %v", contracts.ErrProtocol, err)
	}
	for _, plugin := range result.Plugins {
		if err = plugin.Validate(); err != nil {
			return nil, nil, fmt.Errorf("%w: %v", contracts.ErrProtocol, err)
		}
	}
	return result.Plugins, result.Diagnostics, nil
}

var _ ports.PluginStoreGateway = (*PluginStoreClient)(nil)
