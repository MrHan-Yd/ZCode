package ports

import (
	"context"

	"zcode-native/internal/contracts"
)

// AttachmentUploader 是 V4 附件上传事务的公开端口。
//
// begin/chunk/commit/abort 严格对应协议方法；Read 用于已发送附件的授权 range 预览。
// 实现由 transport 提供，app.AttachmentController 是唯一调用方。
type AttachmentUploader interface {
	BeginAttachment(ctx context.Context, params contracts.AttachmentBeginParams) (contracts.AttachmentBeginResult, error)
	ChunkAttachment(ctx context.Context, params contracts.AttachmentChunkParams) (contracts.AttachmentChunkResult, error)
	CommitAttachment(ctx context.Context, params contracts.AttachmentTerminalParams) (contracts.AttachmentCommitResult, error)
	AbortAttachment(ctx context.Context, params contracts.AttachmentTerminalParams) error
	ReadAttachment(ctx context.Context, params contracts.AttachmentReadParams) (contracts.AttachmentReadResult, error)
}

// AttachmentFiles 是附件内容读取与临时文件落盘端口；实现由 platform 提供。
//
// ReadFile 只在附件没有本地零拷贝引用时调用；WriteTemp 用于长文本/剪贴板图片，
// 目录与清理策略由实现负责。
type AttachmentFiles interface {
	ReadFile(path string) ([]byte, error)
	// WriteTemp 在隔离临时目录写入文件并返回绝对路径。
	WriteTemp(fileName string, data []byte) (string, error)
}
