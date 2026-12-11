package transport

import (
	"context"
	"encoding/json"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// CommandsSettingsClient 把原生命令分区映射到 Host `commands` 服务。
type CommandsSettingsClient struct{ caller capabilityCaller }

// NewCommandsSettingsClientFrom 按需解析窗口 Host 连接。
func NewCommandsSettingsClientFrom(source ports.ChannelSource) (*CommandsSettingsClient, error) {
	caller, err := newCapabilityCaller(source, "Commands")
	if err != nil {
		return nil, err
	}
	return &CommandsSettingsClient{caller: caller}, nil
}

func (c *CommandsSettingsClient) List(ctx context.Context, target contracts.CapabilityTarget) (contracts.CommandsListResult, error) {
	if err := target.Validate(); err != nil {
		return contracts.CommandsListResult{}, err
	}
	args := capabilityTargetArgs(target)
	args["agentSource"] = contracts.CapabilityCommandAgentSource
	raw, err := c.caller.call(ctx, "commands", "list", []any{args})
	if err != nil {
		return contracts.CommandsListResult{}, err
	}
	var result contracts.CommandsListResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return contracts.CommandsListResult{}, capabilityProtocolError("commands.list", err)
	}
	if err := result.Validate(); err != nil {
		return contracts.CommandsListResult{}, capabilityProtocolError("commands.list", err)
	}
	return result, nil
}

func (c *CommandsSettingsClient) Create(ctx context.Context, target contracts.CapabilityTarget, storageLevel string, config contracts.CommandConfig) (contracts.CommandView, error) {
	if err := config.Validate(); err != nil {
		return contracts.CommandView{}, err
	}
	level, err := contracts.NormalizeCommandStorage(storageLevel)
	if err != nil {
		return contracts.CommandView{}, err
	}
	args := capabilityTargetArgs(target)
	args["agentSource"] = contracts.CapabilityCommandAgentSource
	args["storageLevel"] = level
	args["config"] = config
	return c.writeCommand(ctx, "writeCommandFile", args)
}

func (c *CommandsSettingsClient) Update(ctx context.Context, target contracts.CapabilityTarget, storageLevel, commandID, oldFilePath string, config contracts.CommandConfig) (contracts.CommandView, error) {
	if err := config.Validate(); err != nil {
		return contracts.CommandView{}, err
	}
	level, err := contracts.NormalizeCommandStorage(storageLevel)
	if err != nil {
		return contracts.CommandView{}, err
	}
	args := capabilityTargetArgs(target)
	args["agentSource"] = contracts.CapabilityCommandAgentSource
	args["storageLevel"] = level
	args["commandId"] = strings.TrimSpace(commandID)
	if oldFilePath = strings.TrimSpace(oldFilePath); oldFilePath != "" {
		args["oldFilePath"] = oldFilePath
	}
	args["config"] = config
	return c.writeCommand(ctx, "updateCommandFile", args)
}

func (c *CommandsSettingsClient) writeCommand(ctx context.Context, method string, args map[string]any) (contracts.CommandView, error) {
	raw, err := c.caller.call(ctx, "commands", method, []any{args})
	if err != nil {
		return contracts.CommandView{}, err
	}
	var result struct {
		Command contracts.CommandView `json:"command"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return contracts.CommandView{}, capabilityProtocolError("commands."+method, err)
	}
	if err := result.Command.Validate(); err != nil {
		return contracts.CommandView{}, capabilityProtocolError("commands."+method, err)
	}
	return result.Command, nil
}

func (c *CommandsSettingsClient) Delete(ctx context.Context, commandID, filePath string) error {
	_, err := c.caller.call(ctx, "commands", "deleteCommandFile", []any{map[string]any{
		"commandId":   strings.TrimSpace(commandID),
		"filePath":    strings.TrimSpace(filePath),
		"agentSource": contracts.CapabilityCommandAgentSource,
	}})
	return err
}

func (c *CommandsSettingsClient) SetEnabled(ctx context.Context, commandID, filePath string, enabled bool) error {
	_, err := c.caller.call(ctx, "commands", "setCommandEnabled", []any{map[string]any{
		"commandId":   strings.TrimSpace(commandID),
		"filePath":    strings.TrimSpace(filePath),
		"enabled":     enabled,
		"agentSource": contracts.CapabilityCommandAgentSource,
	}})
	return err
}

var _ ports.CommandsGateway = (*CommandsSettingsClient)(nil)
