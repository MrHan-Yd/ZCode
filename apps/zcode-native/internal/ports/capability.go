package ports

import (
	"context"

	"zcode-native/internal/contracts"
)

// ND35 capability 设置端口。四个服务的事实都在 Host；原生只读取投影并发送写命令。

// SkillsGateway 访问 Host `skills` 服务。
type SkillsGateway interface {
	List(ctx context.Context, target contracts.CapabilityTarget) (contracts.SkillsListResult, error)
	SetEnabled(ctx context.Context, target contracts.CapabilityTarget, change contracts.SkillEnabledChange) error
	CopyToCommon(ctx context.Context, target contracts.CapabilityTarget, skillID string) (string, error)
	RemoveFromCommon(ctx context.Context, target contracts.CapabilityTarget, skillID string) error
	Delete(ctx context.Context, target contracts.CapabilityTarget, skillID string) error
}

// SubagentsGateway 访问 Host `subagents` 服务。
type SubagentsGateway interface {
	List(ctx context.Context, target contracts.CapabilityTarget, mode string) (contracts.SubagentsListResult, error)
	SetEnabled(ctx context.Context, agentID string, enabled bool) error
	Create(ctx context.Context, target contracts.CapabilityTarget, scope string, config contracts.SubagentConfig) (contracts.AgentView, error)
	Update(ctx context.Context, target contracts.CapabilityTarget, scope, agentID, oldFilePath string, config contracts.SubagentConfig) (contracts.AgentView, error)
	Delete(ctx context.Context, agentID, filePath string) error
}

// CommandsGateway 访问 Host `commands` 服务。
type CommandsGateway interface {
	List(ctx context.Context, target contracts.CapabilityTarget) (contracts.CommandsListResult, error)
	Create(ctx context.Context, target contracts.CapabilityTarget, storageLevel string, config contracts.CommandConfig) (contracts.CommandView, error)
	Update(ctx context.Context, target contracts.CapabilityTarget, storageLevel, commandID, oldFilePath string, config contracts.CommandConfig) (contracts.CommandView, error)
	Delete(ctx context.Context, commandID, filePath string) error
	SetEnabled(ctx context.Context, commandID, filePath string, enabled bool) error
}

// MCPSettingsGateway 访问 Host `mcp-sync` 服务。
type MCPSettingsGateway interface {
	Load(ctx context.Context, target contracts.CapabilityTarget) (contracts.MCPListResult, error)
	Statuses(ctx context.Context, target contracts.CapabilityTarget) (map[string]contracts.MCPStatusSnapshot, error)
	Save(ctx context.Context, request contracts.MCPSaveRequest) error
}
