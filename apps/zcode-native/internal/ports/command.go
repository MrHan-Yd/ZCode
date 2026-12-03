package ports

import (
	"context"

	"zcode-native/internal/contracts"
)

// CommandGateway 是 V4 命令提交与未知结果查询的公开端口。
//
// 只提交已构造好的信封并原样返回 ACK；状态机、重试与账本属于 app 层。
type CommandGateway interface {
	// SubmitCommand 调用 sendConversationCommandV4。
	SubmitCommand(ctx context.Context, target contracts.AttachmentTarget, envelope contracts.CommandEnvelope) (contracts.CommandAck, error)
	// QueryCommands 调用 queryConversationCommandsV4。
	QueryCommands(ctx context.Context, target contracts.AttachmentTarget, params contracts.CommandsQueryParams) (contracts.CommandsQueryResult, error)
}

// ConversationQueryGateway 是会话语义只读查询端口（历史分页、回滚预检、编排状态）。
//
// 查询不推进 revision、不写入投影；与命令网关可共用同一 Host 连接。
type ConversationQueryGateway interface {
	// RowsRange 调用 v4/conversation/rowsRange；beforeRowID 缺省从尾部向前。
	RowsRange(ctx context.Context, target contracts.AttachmentTarget, params contracts.RowsRangeParams) (contracts.RowsRangeResult, error)
	// PreviewFileRewind 调用 v4/conversation/fileRewindPreview。
	PreviewFileRewind(ctx context.Context, target contracts.AttachmentTarget, sessionID string, rowTarget contracts.ConversationRowTarget, baseRevision int64, baseLogEpoch string) (contracts.FileRewindPreview, error)
	// OrchestrationState 调用 v4/conversation/orchestrationState；旧 runtime 可能没有该方法。
	OrchestrationState(ctx context.Context, target contracts.AttachmentTarget, params contracts.OrchestrationStateParams) (contracts.OrchestrationStateResult, error)
}

// PendingCommandStore 是待对账账本的持久化端口。
//
// Load 在文件不存在时返回 nil, nil；Save 必须原子替换，避免半截 JSON。
type PendingCommandStore interface {
	Load(ctx context.Context) ([]byte, error)
	Save(ctx context.Context, data []byte) error
}

// ChannelSource 按需返回当前窗口 Host 连接；Host 重启后调用方自动拿到新连接。
type ChannelSource interface {
	Channel() (ChannelConn, error)
}

// ConversationProjectionSource 是会话投影订阅端口。
//
// DecodeFrame 接收 onDynamicConversationFrame 的原始候选帧，完成物理帧校验与分片重组，
// 只返回属于指定 session 的完整逻辑帧；未集齐的分片返回 nil, nil。
type ConversationProjectionSource interface {
	Subscribe(ctx context.Context, target contracts.AttachmentTarget) (string, error)
	Frames(ctx context.Context, target contracts.AttachmentTarget) (EventStream, error)
	Unsubscribe(ctx context.Context, target contracts.AttachmentTarget, subscriptionID string) error
	DecodeFrame(raw []byte, sessionID string) ([]byte, error)
}
