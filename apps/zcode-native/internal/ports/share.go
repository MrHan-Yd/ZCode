package ports

import (
	"context"

	"zcode-native/internal/contracts"
)

// ShareGateway 是会话分享服务（conversation-share channel）的公开端口。
//
// 发布/导入的完整业务由 Node service 承担；本端口只做严格参数、结果解码与
// 动态进度事件订阅。失败载荷由 transport 保留为 BridgeError。
type ShareGateway interface {
	// GetCapabilities 读取服务端能力发现（访问模式、上限、结果物白名单）。
	GetCapabilities(ctx context.Context) (contracts.ShareCapabilities, error)
	// Preflight 在发布前检查运行中轮次、附件、链接与结果物。
	Preflight(ctx context.Context, params contracts.PreflightParams) (contracts.SharePreflight, error)
	// Publish 发布已确认的分享；operationID 用于订阅进度。
	Publish(ctx context.Context, params contracts.PublishParams, operationID string) (contracts.ShareRecord, error)
	// ImportShare 导入分享；service 按 shareCode + workspace 去重。
	ImportShare(ctx context.Context, params contracts.ImportParams, operationID string) (contracts.ShareImportResult, error)
	// GetPreview 读取公开只读投影。
	GetPreview(ctx context.Context, shareCode string) (contracts.SharePreview, error)
	// GetImportedConversation 读取导入时落盘的公开 rows；不存在返回 nil。
	GetImportedConversation(ctx context.Context, workspacePath, contextID string) (*contracts.ImportedShareConversation, error)
	// ListenPublishProgress 订阅 onDynamicPublishProgress(operationID)。
	ListenPublishProgress(ctx context.Context, operationID string) (EventStream, error)
	// ListenImportProgress 订阅 onDynamicImportProgress(operationID)。
	ListenImportProgress(ctx context.Context, operationID string) (EventStream, error)
}
