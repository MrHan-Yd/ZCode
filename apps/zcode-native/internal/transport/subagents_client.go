package transport

import (
	"context"
	"encoding/json"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// SubagentsClient 把原生子代理分区映射到 Host `subagents` 服务。
type SubagentsClient struct{ caller capabilityCaller }

// NewSubagentsClientFrom 按需解析窗口 Host 连接。
func NewSubagentsClientFrom(source ports.ChannelSource) (*SubagentsClient, error) {
	caller, err := newCapabilityCaller(source, "Subagents")
	if err != nil {
		return nil, err
	}
	return &SubagentsClient{caller: caller}, nil
}

// List 读取子代理；mode 为空时交给 Host 默认值。
func (c *SubagentsClient) List(ctx context.Context, target contracts.CapabilityTarget, mode string) (contracts.SubagentsListResult, error) {
	if err := target.Validate(); err != nil {
		return contracts.SubagentsListResult{}, err
	}
	args := capabilityTargetArgs(target)
	args["provider"] = contracts.CapabilityProvider
	if strings.TrimSpace(mode) != "" {
		args["mode"] = strings.TrimSpace(mode)
	}
	raw, err := c.caller.call(ctx, "subagents", "list", []any{args})
	if err != nil {
		return contracts.SubagentsListResult{}, err
	}
	var result contracts.SubagentsListResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return contracts.SubagentsListResult{}, capabilityProtocolError("subagents.list", err)
	}
	if err := result.Validate(); err != nil {
		return contracts.SubagentsListResult{}, capabilityProtocolError("subagents.list", err)
	}
	return result, nil
}

func (c *SubagentsClient) SetEnabled(ctx context.Context, agentID string, enabled bool) error {
	_, err := c.caller.call(ctx, "subagents", "setEnabled", []any{map[string]any{
		"agentId": strings.TrimSpace(agentID),
		"enabled": enabled,
	}})
	return err
}

func (c *SubagentsClient) Create(ctx context.Context, target contracts.CapabilityTarget, scope string, config contracts.SubagentConfig) (contracts.AgentView, error) {
	if err := config.Validate(); err != nil {
		return contracts.AgentView{}, err
	}
	args := capabilityTargetArgs(target)
	args["provider"] = contracts.CapabilityProvider
	args["scope"] = strings.TrimSpace(scope)
	args["config"] = config
	return c.writeAgent(ctx, "createAgent", args)
}

func (c *SubagentsClient) Update(ctx context.Context, target contracts.CapabilityTarget, scope, agentID, oldFilePath string, config contracts.SubagentConfig) (contracts.AgentView, error) {
	if err := config.Validate(); err != nil {
		return contracts.AgentView{}, err
	}
	args := capabilityTargetArgs(target)
	args["provider"] = contracts.CapabilityProvider
	args["scope"] = strings.TrimSpace(scope)
	args["agentId"] = strings.TrimSpace(agentID)
	if oldFilePath = strings.TrimSpace(oldFilePath); oldFilePath != "" {
		args["oldFilePath"] = oldFilePath
	}
	args["config"] = config
	return c.writeAgent(ctx, "updateAgent", args)
}

func (c *SubagentsClient) writeAgent(ctx context.Context, method string, args map[string]any) (contracts.AgentView, error) {
	raw, err := c.caller.call(ctx, "subagents", method, []any{args})
	if err != nil {
		return contracts.AgentView{}, err
	}
	var result struct {
		Agent contracts.AgentView `json:"agent"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return contracts.AgentView{}, capabilityProtocolError("subagents."+method, err)
	}
	if err := result.Agent.Validate(); err != nil {
		return contracts.AgentView{}, capabilityProtocolError("subagents."+method, err)
	}
	return result.Agent, nil
}

func (c *SubagentsClient) Delete(ctx context.Context, agentID, filePath string) error {
	_, err := c.caller.call(ctx, "subagents", "deleteAgent", []any{map[string]any{
		"agentId":  strings.TrimSpace(agentID),
		"filePath": strings.TrimSpace(filePath),
	}})
	return err
}

var _ ports.SubagentsGateway = (*SubagentsClient)(nil)
