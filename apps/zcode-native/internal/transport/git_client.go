package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// GitClient 只映射 ND22 的公开 RPC；Git 事实属于 Node，查询代际和草稿属于 app。
// 不缓存连接/仓库事实，不自动重放写操作，也不为一次性生成伪造事件流。
type GitClient struct {
	conn   ports.ChannelConn
	source ports.ChannelSource
}

func NewGitClient(conn ports.ChannelConn) (*GitClient, error) {
	if conn == nil {
		return nil, fmt.Errorf("git client 需要已握手的 channel")
	}
	return &GitClient{conn: conn}, nil
}

// NewGitClientFrom 每条 RPC 都获取当前窗口 Host 连接，重连后不复用旧连接。
func NewGitClientFrom(source ports.ChannelSource) (*GitClient, error) {
	if source == nil {
		return nil, fmt.Errorf("git client 需要 Host 连接来源")
	}
	return &GitClient{source: source}, nil
}

func (c *GitClient) channel() (ports.ChannelConn, error) {
	if c == nil {
		return nil, fmt.Errorf("git client 未初始化")
	}
	if c.conn != nil {
		return c.conn, nil
	}
	if c.source == nil {
		return nil, fmt.Errorf("git client 缺少 Host 连接来源")
	}
	conn, err := c.source.Channel()
	if err != nil {
		return nil, err
	}
	if conn == nil {
		return nil, fmt.Errorf("Git Host 尚未连接")
	}
	return conn, nil
}

func (c *GitClient) call(ctx context.Context, channel, method string, args []any) (json.RawMessage, error) {
	conn, err := c.channel()
	if err != nil {
		return nil, fmt.Errorf("解析 %s.%s 连接失败: %w", channel, method, err)
	}
	raw, err := conn.Call(ctx, channel, method, args)
	if err != nil {
		// 保留 BridgeError 本身及 Data 中的字符串 code，不能改写成无代码的普通错误。
		return nil, fmt.Errorf("%s.%s 失败: %w", channel, method, err)
	}
	return raw, nil
}

func (c *GitClient) gitCall(ctx context.Context, method string, params map[string]any) (json.RawMessage, error) {
	return c.call(ctx, ChannelGit, method, []any{params})
}

func gitQuery[T any](c *GitClient, ctx context.Context, target contracts.GitTarget, method string, includeIdentity bool, fields map[string]any, rule gitWireRule) (T, error) {
	var zero T
	params, err := gitTargetParams(target, includeIdentity)
	if err != nil {
		return zero, err
	}
	for name, value := range fields {
		params[name] = value
	}
	raw, err := c.gitCall(ctx, method, params)
	if err != nil {
		return zero, err
	}
	return gitDecode[T](raw, rule)
}

func gitTargetParams(target contracts.GitTarget, includeIdentity bool) (map[string]any, error) {
	// 当前公开 channel 仅路由到窗口本地 Host；丢弃 remote 会把远端同名路径交给本地 Git。
	// 非空（包括空白）remote 必须在连接解析、只读空结果或写操作之前 fail-closed。
	if target.RemoteSessionID != "" {
		return nil, contracts.NewDeniedError("ND22 尚未建立远程 Git Host 路由")
	}
	if err := target.Validate(); err != nil {
		return nil, err
	}
	if strings.ContainsRune(target.WorkspaceIdentity, 0) {
		return nil, fmt.Errorf("Git workspaceIdentity 不能包含 NUL")
	}
	params := map[string]any{"workspacePath": target.WorkspacePath}
	if identity := strings.TrimSpace(target.WorkspaceIdentity); includeIdentity && identity != "" {
		params["workspaceIdentity"] = identity
	}
	return params, nil
}

func gitInputText(value, name string) error {
	if strings.TrimSpace(value) == "" || strings.ContainsRune(value, 0) {
		return fmt.Errorf("Git %s 无效", name)
	}
	return nil
}

func gitInputPaths(paths []string, requireNonempty bool) error {
	if requireNonempty && len(paths) == 0 {
		return fmt.Errorf("Git 操作需要明确的文件路径")
	}
	for _, path := range paths {
		if err := gitInputText(path, "文件路径"); err != nil {
			return err
		}
	}
	return nil
}

func gitDecodeVoid(raw json.RawMessage) error {
	// Channel 把 Promise<void> 的 undefined 规范为 null；其它结果不是成功 ACK。
	if !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return fmt.Errorf("%w: Git void RPC 返回了非 null 结果", contracts.ErrProtocol)
	}
	return nil
}

// GetGitHostPlatform 读取目标 Host 而非 frontend 平台；调用方在未知/Linux 时只监听元数据。
func (c *GitClient) GetGitHostPlatform(ctx context.Context) (string, error) {
	raw, err := c.call(ctx, ChannelSystem, "info", []any{})
	if err != nil {
		return "", err
	}
	info, err := gitDecode[struct {
		Platform string `json:"platform"`
	}](raw, gitWireObject(map[string]gitWireRule{"homedir": gitWireString, "platform": gitWireName}))
	if err != nil {
		return "", err
	}
	return info.Platform, nil
}

var (
	_ ports.GitService       = (*GitClient)(nil)
	_ ports.GitWatchPlatform = (*GitClient)(nil)
)
