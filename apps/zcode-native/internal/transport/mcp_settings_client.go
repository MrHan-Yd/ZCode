package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// MCPSettingsClient 把原生 MCP 分区映射到 Host `mcp-sync` 服务。
type MCPSettingsClient struct{ caller capabilityCaller }

// NewMCPSettingsClientFrom 按需解析窗口 Host 连接。
func NewMCPSettingsClientFrom(source ports.ChannelSource) (*MCPSettingsClient, error) {
	caller, err := newCapabilityCaller(source, "MCP")
	if err != nil {
		return nil, err
	}
	return &MCPSettingsClient{caller: caller}, nil
}

func (c *MCPSettingsClient) Load(ctx context.Context, target contracts.CapabilityTarget) (contracts.MCPListResult, error) {
	args := map[string]any{}
	if path := strings.TrimSpace(target.WorkspacePath); path != "" {
		args["workspacePath"] = path
	}
	raw, err := c.caller.call(ctx, "mcp-sync", "loadMcpFromUserDirectory", []any{args})
	if err != nil {
		return contracts.MCPListResult{}, err
	}
	var result contracts.MCPListResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return contracts.MCPListResult{}, capabilityProtocolError("mcp-sync.loadMcpFromUserDirectory", err)
	}
	if err := result.Validate(); err != nil {
		return contracts.MCPListResult{}, capabilityProtocolError("mcp-sync.loadMcpFromUserDirectory", err)
	}
	return result, nil
}

func (c *MCPSettingsClient) Statuses(ctx context.Context, target contracts.CapabilityTarget) (map[string]contracts.MCPStatusSnapshot, error) {
	path := strings.TrimSpace(target.WorkspacePath)
	if path == "" {
		// 用户级页面没有 workspace 时不做运行态探测；返回空状态由 UI 显示 unknown。
		return map[string]contracts.MCPStatusSnapshot{}, nil
	}
	args := map[string]any{"workspacePath": path, "mode": "status"}
	if identity := strings.TrimSpace(target.WorkspaceIdentity); identity != "" {
		args["workspaceIdentity"] = identity
	}
	raw, err := c.caller.call(ctx, "mcp-sync", "listWorkspaceMcpServerStatuses", []any{args})
	if err != nil {
		return nil, err
	}
	var result contracts.MCPStatusResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, capabilityProtocolError("mcp-sync.listWorkspaceMcpServerStatuses", err)
	}
	statuses := make(map[string]contracts.MCPStatusSnapshot, len(result.Statuses))
	for name, snapshot := range result.Statuses {
		if snapshot.ToolCount < 0 {
			return nil, capabilityProtocolError("mcp-sync.listWorkspaceMcpServerStatuses", fmt.Errorf("toolCount 不能为负"))
		}
		if snapshot.Validate() != nil {
			// 新状态值只降级当前 server，不让整页状态读取失败。
			snapshot.Status = "unknown"
		}
		statuses[name] = snapshot
	}
	return statuses, nil
}

func (c *MCPSettingsClient) Save(ctx context.Context, request contracts.MCPSaveRequest) error {
	if err := request.Validate(); err != nil {
		return err
	}
	payload := map[string]any{
		"action": request.Action,
		"source": "zcodeagentmcp",
		"name":   strings.TrimSpace(request.Name),
	}
	if request.Config != nil {
		payload["config"] = request.Config
	}
	if request.Enabled != nil {
		payload["enabled"] = *request.Enabled
	}
	if projectPath := strings.TrimSpace(request.ProjectPath); projectPath != "" {
		payload["projectPath"] = projectPath
	}
	if request.Location != nil {
		payload["location"] = request.Location
	}
	_, err := c.caller.call(ctx, "mcp-sync", "saveMcpToUserDirectory", []any{payload})
	return err
}

var _ ports.MCPSettingsGateway = (*MCPSettingsClient)(nil)
