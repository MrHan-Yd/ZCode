package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// capabilityCaller 是 ND35 四个能力客户端的公共调用壳。
type capabilityCaller struct {
	source ports.ChannelSource
	label  string
}

func newCapabilityCaller(source ports.ChannelSource, label string) (capabilityCaller, error) {
	if source == nil {
		return capabilityCaller{}, fmt.Errorf("%s client 需要原生 Host 连接来源", label)
	}
	return capabilityCaller{source: source, label: label}, nil
}

func (c capabilityCaller) call(ctx context.Context, channel, method string, args []any) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.source == nil {
		return nil, fmt.Errorf("%s client 未初始化", c.label)
	}
	conn, err := c.source.Channel()
	if err != nil {
		return nil, fmt.Errorf("%s Host 连接不可用: %w", c.label, err)
	}
	if conn == nil {
		return nil, fmt.Errorf("%s Host 尚未连接", c.label)
	}
	raw, err := conn.Call(ctx, channel, method, args)
	if err != nil {
		return nil, fmt.Errorf("%s.%s 失败: %w", channel, method, err)
	}
	return raw, nil
}

// capabilityTargetArgs 生成 workspace 目标参数；用户级空路径也会显式发送。
func capabilityTargetArgs(target contracts.CapabilityTarget) map[string]any {
	args := map[string]any{"workspacePath": strings.TrimSpace(target.WorkspacePath)}
	if identity := strings.TrimSpace(target.WorkspaceIdentity); identity != "" {
		args["workspaceIdentity"] = identity
	}
	return args
}

func capabilityProtocolError(label string, err error) error {
	return fmt.Errorf("%w: %s 结果无效: %v", contracts.ErrProtocol, label, err)
}
