package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// SettingsClient 每次获取 base Host 的当前 channel，不缓存连接、设置事实或重放写操作。
type SettingsClient struct{ source ports.ChannelSource }

func NewSettingsClientFrom(source ports.ChannelSource) (*SettingsClient, error) {
	if source == nil {
		return nil, fmt.Errorf("settings client 需要原生 Host 连接来源")
	}
	return &SettingsClient{source: source}, nil
}
func (c *SettingsClient) call(ctx context.Context, method string, args []any) (json.RawMessage, error) {
	return c.channelCall(ctx, ChannelSetting, method, args)
}
func (c *SettingsClient) channelCall(ctx context.Context, channel, method string, args []any) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c == nil || c.source == nil {
		return nil, fmt.Errorf("settings client 未初始化")
	}
	conn, err := c.source.Channel()
	if err != nil {
		return nil, fmt.Errorf("设置 Host 连接不可用: %w", err)
	}
	if conn == nil {
		return nil, fmt.Errorf("设置 Host 尚未连接")
	}
	raw, err := conn.Call(ctx, channel, method, args)
	if err != nil {
		return nil, fmt.Errorf("%s.%s 失败: %w", channel, method, err)
	}
	return raw, nil
}
func (c *SettingsClient) Get(ctx context.Context) (contracts.AppSettings, error) {
	raw, err := c.call(ctx, "get", []any{})
	if err != nil {
		return contracts.AppSettings{}, err
	}
	var value contracts.AppSettings
	if err = json.Unmarshal(raw, &value); err != nil {
		return contracts.AppSettings{}, fmt.Errorf("%w: setting.get 无效: %v", contracts.ErrProtocol, err)
	}
	return value, nil
}
func (c *SettingsClient) Update(ctx context.Context, patch contracts.SettingsPatch) error {
	cloned, err := patch.Clone()
	if err != nil {
		return err
	}
	raw, err := c.call(ctx, "update", []any{cloned})
	if err != nil {
		return err
	}
	return settingsVoid(raw)
}
func (c *SettingsClient) UpdateDataBaseDir(ctx context.Context, path string) error {
	if err := contracts.ValidateSettingsDataBaseDir(path); err != nil {
		return err
	}
	raw, err := c.call(ctx, "updateDataBaseDir", []any{path})
	if err != nil {
		return err
	}
	return settingsVoid(raw)
}
func settingsVoid(raw json.RawMessage) error {
	if !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return fmt.Errorf("%w: setting 写入未返回 void ACK", contracts.ErrProtocol)
	}
	return nil
}

var _ ports.SettingsGateway = (*SettingsClient)(nil)
