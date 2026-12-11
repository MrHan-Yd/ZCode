package ports

import (
	"context"

	"zcode-native/internal/contracts"
)

// ND36 Hooks 设置端口。文件与 trust store 的事实都在 Host；原生只读取投影并发送写命令。

// HooksGateway 访问 Host `hooks` 服务。
//
// Save 提交完整 Hook 列表，由 Host 按 editable/location 过滤后写盘；
// GrantTrust 由 Host 转发给 Agent authority 重新发现 canonical snapshot，
// 原生不得直接写 trust store。
type HooksGateway interface {
	Load(ctx context.Context, target contracts.CapabilityTarget) (contracts.HookListResult, error)
	Save(ctx context.Context, target contracts.CapabilityTarget, hooks []contracts.HookView) error
	GrantTrust(ctx context.Context, target contracts.CapabilityTarget, request contracts.HooksTrustRequest) (contracts.HooksTrustResult, error)
}
