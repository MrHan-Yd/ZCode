package ports

import (
	"context"

	"zcode-native/internal/contracts"
)

// PromptLibraryGateway 只访问窗口 base Host 的 prompt-library 服务。
//
// Host 是提示词 JSON、损坏隔离、同步元数据/gist 与备份的唯一所有者；
// 原生只发命令、消费投影，不写本地 JSON、不保存 token 或 revision。
// 八个核心方法缺失以 RPC 错误表达；六个同步方法缺失时由控制器用
// contracts.IsServiceMethodUnavailable 降级。
type PromptLibraryGateway interface {
	List(ctx context.Context) (contracts.PromptLibraryListResult, error)
	Get(ctx context.Context, id string) (contracts.PromptLibraryMutationResult, error)
	Create(ctx context.Context, input contracts.PromptTemplateInput) (contracts.PromptLibraryMutationResult, error)
	Update(ctx context.Context, id string, input contracts.PromptTemplateInput, expectedUpdatedAt *float64) (contracts.PromptLibraryMutationResult, error)
	Remove(ctx context.Context, id string) (contracts.PromptLibraryMutationResult, error)
	SetPinned(ctx context.Context, id string, pinned bool) (contracts.PromptLibraryMutationResult, error)
	// RecordUsage 是 best-effort；失败不影响 composer 插入。
	RecordUsage(ctx context.Context, id string) error
	Reset(ctx context.Context) (contracts.PromptLibraryMutationResult, error)

	SyncStatus(ctx context.Context) (contracts.ConfigSyncStatus, error)
	Upload(ctx context.Context, confirmSecretUpload bool) (contracts.ConfigSyncUploadResult, error)
	PreviewDownload(ctx context.Context) (contracts.ConfigSyncDownloadPlan, error)
	ApplyDownload(ctx context.Context, strategy string, expectedRemoteRevision int, confirmReplace bool) (contracts.ConfigSyncDownloadResult, error)
	ListSyncBackups(ctx context.Context) (contracts.ConfigSyncBackupList, error)
	RestoreSyncBackup(ctx context.Context, backupDir string) (contracts.ConfigSyncRestoreResult, error)
}
