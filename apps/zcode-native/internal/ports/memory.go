package ports

import (
	"context"

	"zcode-native/internal/contracts"
)

// MemoryGateway 是窗口 base Host memory 服务的只读 catalog/roots/正文与删除端口。
//
// 不携带 workspace 目标参数：Memory 固定读写本机 profile 的数据根，
// 即使激活远端 workspace 也不能改连远端 Host 或读取远端 home。
type MemoryGateway interface {
	ListProjectMemories(ctx context.Context) ([]contracts.ProjectMemoryWorkspaceSummary, error)
	DescribeProjectMemoryRoots(ctx context.Context) (contracts.ProjectMemoryRootsDescription, error)
	ReadProjectMemoryFile(ctx context.Context, workspaceID, fileName string) (contracts.ProjectMemoryFileContent, error)
	DeleteProjectMemoryFile(ctx context.Context, workspaceID, fileName string) error
}
