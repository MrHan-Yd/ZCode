package transport

import (
	"context"
	"encoding/json"
	"fmt"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// ModelSmartConfigClient 只访问窗口 base Host 的 model-smart-config 服务。
//
// Read 只投影本地文件；SyncFromRemote 才会联网，二者都不在原生侧缓存规则。
type ModelSmartConfigClient struct{ source ports.ChannelSource }

func NewModelSmartConfigClientFrom(source ports.ChannelSource) (*ModelSmartConfigClient, error) {
	if source == nil {
		return nil, fmt.Errorf("model-smart-config client 需要原生 Host 连接来源")
	}
	return &ModelSmartConfigClient{source: source}, nil
}

func (c *ModelSmartConfigClient) call(ctx context.Context, method string) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c == nil || c.source == nil {
		return nil, fmt.Errorf("model-smart-config client 未初始化")
	}
	conn, err := c.source.Channel()
	if err != nil {
		return nil, fmt.Errorf("模型智能配置 Host 连接不可用: %w", err)
	}
	if conn == nil {
		return nil, fmt.Errorf("模型智能配置 Host 尚未连接")
	}
	raw, err := conn.Call(ctx, ChannelModelSmartConfig, method, []any{})
	if err != nil {
		// 不拼接响应体：本地文件内容不得出现在错误文本里。
		return nil, fmt.Errorf("model-smart-config.%s 失败: %w", method, err)
	}
	return raw, nil
}

func (c *ModelSmartConfigClient) decodeView(raw json.RawMessage) (contracts.ModelSmartConfigView, error) {
	var view contracts.ModelSmartConfigView
	if err := json.Unmarshal(raw, &view); err != nil {
		return contracts.ModelSmartConfigView{}, fmt.Errorf("%w: 模型智能配置视图无效: %v", contracts.ErrProtocol, err)
	}
	if err := view.Validate(); err != nil {
		return contracts.ModelSmartConfigView{}, fmt.Errorf("%w: %v", contracts.ErrProtocol, err)
	}
	return view, nil
}

func (c *ModelSmartConfigClient) Read(ctx context.Context) (contracts.ModelSmartConfigView, error) {
	raw, err := c.call(ctx, "read")
	if err != nil {
		return contracts.ModelSmartConfigView{}, err
	}
	return c.decodeView(raw)
}

func (c *ModelSmartConfigClient) SyncFromRemote(ctx context.Context) (contracts.ModelSmartConfigView, error) {
	raw, err := c.call(ctx, "syncFromRemote")
	if err != nil {
		return contracts.ModelSmartConfigView{}, err
	}
	return c.decodeView(raw)
}

var _ ports.ModelSmartConfigGateway = (*ModelSmartConfigClient)(nil)
