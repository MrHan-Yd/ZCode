package ports

import (
	"context"

	"zcode-native/internal/contracts"
)

// GithubAuthGateway 只访问窗口 base Host 的 github-auth 服务。
//
// Host 是 OAuth token 的唯一所有者；原生只消费状态投影与设备码流程结果，
// 不读取、不缓存、不落盘 access/refresh token。
type GithubAuthGateway interface {
	// BeginDeviceAuth 发起设备码授权；网络/超时以 RPC 错误返回，GitHub 可预期错误用带内状态。
	BeginDeviceAuth(ctx context.Context) (contracts.GithubAuthBeginResult, error)
	// PollDeviceAuth 轮询一次设备码；interval 为上次使用的间隔（秒），<=0 时不发送该字段。
	PollDeviceAuth(ctx context.Context, deviceCode string, interval int) (contracts.GithubAuthPollResult, error)
	// GetAccount 读取本机连接态；connected 只表示凭据存在，不代表 token 在线有效。
	GetAccount(ctx context.Context) (contracts.GithubAuthAccountState, error)
	// SignOut 清理本机凭据；失败时调用方应保持已连接展示。
	SignOut(ctx context.Context) error
}

// ModelSmartConfigGateway 只访问窗口 base Host 的 model-smart-config 服务。
//
// Read 只读本地文件、绝不联网；SyncFromRemote 才会联网，失败时本地文件保持不变。
type ModelSmartConfigGateway interface {
	Read(ctx context.Context) (contracts.ModelSmartConfigView, error)
	SyncFromRemote(ctx context.Context) (contracts.ModelSmartConfigView, error)
}

// ProviderConfigSyncGateway 是 provider-settings 中个人 Provider 配置与 GitHub 私有 gist 同步的端口。
//
// 与 ModelProviderGateway 共用同一条 base Host 连接，不接收 workspace 参数；
// 作用域、凭据与远端访问由 Host 决定，原生只消费状态与结果信封。
type ProviderConfigSyncGateway interface {
	ConfigSyncStatus(ctx context.Context) (contracts.ConfigSyncStatus, error)
	ListConfigSyncBackups(ctx context.Context) (contracts.ConfigSyncBackupList, error)
	RestoreConfigSyncBackup(ctx context.Context, backupDir string) (contracts.ConfigSyncRestoreOutcome, error)
	SyncConfigToGist(ctx context.Context, confirmSecretUpload bool) (contracts.ConfigSyncUploadOutcome, error)
	PreviewConfigFromGist(ctx context.Context) (contracts.ConfigSyncPreviewOutcome, error)
	ApplyConfigFromGist(ctx context.Context, strategy string, expectedRemoteRevision int, confirmReplace bool) (contracts.ConfigSyncApplyOutcome, error)
}
