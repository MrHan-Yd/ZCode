package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// GithubAuthClient 只访问窗口 base Host 的 github-auth 服务。
//
// access/refresh token 由 Host 凭据服务独占；原生只传设备码与状态投影，
// 不缓存 token，也不把响应原文拼进错误。
type GithubAuthClient struct{ source ports.ChannelSource }

func NewGithubAuthClientFrom(source ports.ChannelSource) (*GithubAuthClient, error) {
	if source == nil {
		return nil, fmt.Errorf("github-auth client 需要原生 Host 连接来源")
	}
	return &GithubAuthClient{source: source}, nil
}

func (c *GithubAuthClient) call(ctx context.Context, method string, args []any) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c == nil || c.source == nil {
		return nil, fmt.Errorf("github-auth client 未初始化")
	}
	conn, err := c.source.Channel()
	if err != nil {
		return nil, fmt.Errorf("GitHub 授权 Host 连接不可用: %w", err)
	}
	if conn == nil {
		return nil, fmt.Errorf("GitHub 授权 Host 尚未连接")
	}
	raw, err := conn.Call(ctx, ChannelGithubAuth, method, args)
	if err != nil {
		// 设备码与 token 不得出现在错误文本里；只保留方法名与可读原因。
		return nil, fmt.Errorf("github-auth.%s 失败: %w", method, err)
	}
	return raw, nil
}

func (c *GithubAuthClient) BeginDeviceAuth(ctx context.Context) (contracts.GithubAuthBeginResult, error) {
	raw, err := c.call(ctx, "beginDeviceAuth", []any{})
	if err != nil {
		return contracts.GithubAuthBeginResult{}, err
	}
	var result contracts.GithubAuthBeginResult
	if err = json.Unmarshal(raw, &result); err != nil {
		return contracts.GithubAuthBeginResult{}, fmt.Errorf("%w: GitHub 授权发起结果无效: %v", contracts.ErrProtocol, err)
	}
	if err = result.Validate(); err != nil {
		return contracts.GithubAuthBeginResult{}, fmt.Errorf("%w: %v", contracts.ErrProtocol, err)
	}
	return result, nil
}

func (c *GithubAuthClient) PollDeviceAuth(ctx context.Context, deviceCode string, interval int) (contracts.GithubAuthPollResult, error) {
	deviceCode = strings.TrimSpace(deviceCode)
	if deviceCode == "" {
		// Host 无状态；空设备码没有可轮询的对象，本地拒绝以免无效网络请求。
		return contracts.GithubAuthPollResult{}, fmt.Errorf("GitHub 轮询缺少 deviceCode")
	}
	payload := map[string]any{"deviceCode": deviceCode}
	if interval > 0 {
		payload["interval"] = interval
	}
	raw, err := c.call(ctx, "pollDeviceAuth", []any{payload})
	if err != nil {
		return contracts.GithubAuthPollResult{}, err
	}
	var result contracts.GithubAuthPollResult
	if err = json.Unmarshal(raw, &result); err != nil {
		return contracts.GithubAuthPollResult{}, fmt.Errorf("%w: GitHub 轮询结果无效: %v", contracts.ErrProtocol, err)
	}
	if err = result.Validate(); err != nil {
		return contracts.GithubAuthPollResult{}, fmt.Errorf("%w: %v", contracts.ErrProtocol, err)
	}
	return result, nil
}

func (c *GithubAuthClient) GetAccount(ctx context.Context) (contracts.GithubAuthAccountState, error) {
	raw, err := c.call(ctx, "getAccount", []any{})
	if err != nil {
		return contracts.GithubAuthAccountState{}, err
	}
	var state contracts.GithubAuthAccountState
	if err = json.Unmarshal(raw, &state); err != nil {
		return contracts.GithubAuthAccountState{}, fmt.Errorf("%w: GitHub 账号态无效: %v", contracts.ErrProtocol, err)
	}
	if err = state.Validate(); err != nil {
		return contracts.GithubAuthAccountState{}, fmt.Errorf("%w: %v", contracts.ErrProtocol, err)
	}
	return state, nil
}

func (c *GithubAuthClient) SignOut(ctx context.Context) error {
	_, err := c.call(ctx, "signOut", []any{})
	return err
}

var _ ports.GithubAuthGateway = (*GithubAuthClient)(nil)
