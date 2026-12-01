package ports

import (
	"context"

	"zcode-native/internal/contracts"
)

// WorkbenchSource 是 ND09 工作台使用的 Host 数据面。
//
// 任务事实真相源是 Host 侧 tasks-index；原生只查询与变更，不新增写入路径。
type WorkbenchSource interface {
	// ListTaskList 按 scope 聚合查询任务列表；失败时由调用方保留上次结果。
	ListTaskList(ctx context.Context, query contracts.TaskListQuery) (contracts.TaskListResult, error)
	// MutateTask 提交一次任务变更；返回变更后的任务事实。
	MutateTask(ctx context.Context, address contracts.TaskAddress, mutation contracts.TaskMutation) (contracts.TaskMeta, error)
	// SearchWorkspaceFiles 在当前 workspace 内做有界文件候选匹配。
	SearchWorkspaceFiles(ctx context.Context, rootPath, workspaceIdentity, query string, limit int) ([]contracts.FileEntry, error)
	// LoadWorkspaceSettings 读取 recentProjects 等设置投影。
	LoadWorkspaceSettings(ctx context.Context) (contracts.WorkspaceSettings, error)
	// SaveRecentProjects 写回最近项目列表。
	SaveRecentProjects(ctx context.Context, recent []string) error
	// SubscribeWorkspaceEvents 订阅 workspace 级变更通知；事件只用于失效，不承载事实。
	SubscribeWorkspaceEvents(ctx context.Context, scope contracts.WorkspaceScope) (EventStream, error)
}

// WorkspaceDirectoryChecker 检查 workspace 目录可用性；实现由 platform 提供。
type WorkspaceDirectoryChecker interface {
	Check(path string) contracts.WorkspaceAvailability
}
