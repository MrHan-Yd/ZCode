package transport

import (
	"context"
	"encoding/json"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// HooksClient 把原生 Hooks 分区映射到 Host `hooks` 服务。
type HooksClient struct{ caller capabilityCaller }

// NewHooksClientFrom 按需解析窗口 Host 连接。
func NewHooksClientFrom(source ports.ChannelSource) (*HooksClient, error) {
	caller, err := newCapabilityCaller(source, "Hooks")
	if err != nil {
		return nil, err
	}
	return &HooksClient{caller: caller}, nil
}

// Load 读取 Hook 列表、bundle snapshot 与 trust store 损坏标记。
func (c *HooksClient) Load(ctx context.Context, target contracts.CapabilityTarget) (contracts.HookListResult, error) {
	if err := target.Validate(); err != nil {
		return contracts.HookListResult{}, err
	}
	raw, err := c.caller.call(ctx, "hooks", "loadHooks", []any{capabilityTargetArgs(target)})
	if err != nil {
		return contracts.HookListResult{}, err
	}
	var result contracts.HookListResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return contracts.HookListResult{}, capabilityProtocolError("hooks.loadHooks", err)
	}
	if err := result.Validate(); err != nil {
		return contracts.HookListResult{}, capabilityProtocolError("hooks.loadHooks", err)
	}
	return result, nil
}

// Save 提交完整 Hook 列表；Host 负责按 editable/location 过滤落盘。
func (c *HooksClient) Save(ctx context.Context, target contracts.CapabilityTarget, hooks []contracts.HookView) error {
	if err := target.Validate(); err != nil {
		return err
	}
	args := capabilityTargetArgs(target)
	args["hooks"] = contracts.CloneHooks(hooks)
	_, err := c.caller.call(ctx, "hooks", "saveHooks", []any{args})
	return err
}

// GrantTrust 请求 Agent authority 预信任单个声明；原生不写 trust store。
func (c *HooksClient) GrantTrust(ctx context.Context, target contracts.CapabilityTarget, request contracts.HooksTrustRequest) (contracts.HooksTrustResult, error) {
	if err := target.Validate(); err != nil {
		return contracts.HooksTrustResult{}, err
	}
	if err := request.Validate(); err != nil {
		return contracts.HooksTrustResult{}, err
	}
	args := capabilityTargetArgs(target)
	args["bundleDigest"] = request.BundleDigest
	args["hookDeclarationDigest"] = request.HookDeclarationDigest
	raw, err := c.caller.call(ctx, "hooks", "grantWorkspaceHookTrust", []any{args})
	if err != nil {
		return contracts.HooksTrustResult{}, err
	}
	var result contracts.HooksTrustResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return contracts.HooksTrustResult{}, capabilityProtocolError("hooks.grantWorkspaceHookTrust", err)
	}
	if err := result.Validate(); err != nil {
		return contracts.HooksTrustResult{}, capabilityProtocolError("hooks.grantWorkspaceHookTrust", err)
	}
	return result, nil
}

var _ ports.HooksGateway = (*HooksClient)(nil)
