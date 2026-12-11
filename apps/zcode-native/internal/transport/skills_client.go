package transport

import (
	"context"
	"encoding/json"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// SkillsClient 把原生 Skills 分区映射到 Host `skills` 服务。
type SkillsClient struct{ caller capabilityCaller }

// NewSkillsClientFrom 按需解析窗口 Host 连接。
func NewSkillsClientFrom(source ports.ChannelSource) (*SkillsClient, error) {
	caller, err := newCapabilityCaller(source, "Skills")
	if err != nil {
		return nil, err
	}
	return &SkillsClient{caller: caller}, nil
}

func (c *SkillsClient) List(ctx context.Context, target contracts.CapabilityTarget) (contracts.SkillsListResult, error) {
	if err := target.Validate(); err != nil {
		return contracts.SkillsListResult{}, err
	}
	args := capabilityTargetArgs(target)
	args["provider"] = contracts.CapabilityProvider
	raw, err := c.caller.call(ctx, "skills", "list", []any{args})
	if err != nil {
		return contracts.SkillsListResult{}, err
	}
	var result contracts.SkillsListResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return contracts.SkillsListResult{}, capabilityProtocolError("skills.list", err)
	}
	if err := result.Validate(); err != nil {
		return contracts.SkillsListResult{}, capabilityProtocolError("skills.list", err)
	}
	return result, nil
}

func (c *SkillsClient) SetEnabled(ctx context.Context, target contracts.CapabilityTarget, change contracts.SkillEnabledChange) error {
	if err := target.Validate(); err != nil {
		return err
	}
	if err := change.Validate(); err != nil {
		return err
	}
	args := capabilityTargetArgs(target)
	args["provider"] = contracts.CapabilityProvider
	args["skillId"] = strings.TrimSpace(change.SkillID)
	args["enabled"] = change.Enabled
	if scope := strings.TrimSpace(change.Scope); scope != "" {
		args["scope"] = scope
	}
	_, err := c.caller.call(ctx, "skills", "setEnabled", []any{args})
	return err
}

func (c *SkillsClient) CopyToCommon(ctx context.Context, target contracts.CapabilityTarget, skillID string) (string, error) {
	if err := target.Validate(); err != nil {
		return "", err
	}
	args := capabilityTargetArgs(target)
	args["skillId"] = strings.TrimSpace(skillID)
	raw, err := c.caller.call(ctx, "skills", "copyToCommon", []any{args})
	if err != nil {
		return "", err
	}
	var result struct {
		NewPath string `json:"newPath"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", capabilityProtocolError("skills.copyToCommon", err)
	}
	return result.NewPath, nil
}

func (c *SkillsClient) RemoveFromCommon(ctx context.Context, target contracts.CapabilityTarget, skillID string) error {
	if err := target.Validate(); err != nil {
		return err
	}
	args := capabilityTargetArgs(target)
	args["skillId"] = strings.TrimSpace(skillID)
	_, err := c.caller.call(ctx, "skills", "removeFromCommon", []any{args})
	return err
}

func (c *SkillsClient) Delete(ctx context.Context, target contracts.CapabilityTarget, skillID string) error {
	if err := target.Validate(); err != nil {
		return err
	}
	args := capabilityTargetArgs(target)
	args["skillId"] = strings.TrimSpace(skillID)
	_, err := c.caller.call(ctx, "skills", "deleteSkill", []any{args})
	return err
}

var _ ports.SkillsGateway = (*SkillsClient)(nil)
