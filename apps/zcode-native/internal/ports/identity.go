package ports

import (
	"context"

	"zcode-native/internal/contracts"
)

// RootPathResolver 解析原生应用的身份与根布局。
type RootPathResolver interface {
	ResolveRootPaths() (contracts.RootPaths, error)
}

// InstanceGuard 持有单实例锁；同一身份第二次获取必须失败。
type InstanceGuard interface {
	Acquire() error
	Release() error
}

// LegacyProbe 只读盘点原版数据根。
type LegacyProbe interface {
	ProbeLegacy() (contracts.LegacyReport, error)
}

// Importer 预检并执行显式导入；源目录始终只读。
type Importer interface {
	Plan(sourceRoot string, selection []contracts.ArtifactID, policy contracts.ConflictPolicy) (contracts.ImportPlan, error)
	Execute(ctx context.Context, plan contracts.ImportPlan) (contracts.ImportResult, error)
}
