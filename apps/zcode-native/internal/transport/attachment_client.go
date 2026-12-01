package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// AttachmentClient 把 ND14 附件事务映射到 Host 的 zcode-agent V4 方法。
//
// 只做参数形状、编码与错误包装；状态机、重试、队列与临时文件属于 app 层。
type AttachmentClient struct {
	conn ports.ChannelConn
}

// NewAttachmentClient 用已握手连接构造客户端。
func NewAttachmentClient(conn ports.ChannelConn) (*AttachmentClient, error) {
	if conn == nil {
		return nil, fmt.Errorf("attachment client 需要已握手的 channel")
	}
	return &AttachmentClient{conn: conn}, nil
}

// BeginAttachment 调用 attachmentBeginV4。
func (c *AttachmentClient) BeginAttachment(ctx context.Context, params contracts.AttachmentBeginParams) (contracts.AttachmentBeginResult, error) {
	if err := params.Validate(); err != nil {
		return contracts.AttachmentBeginResult{}, err
	}
	args := attachmentTargetArgs(params.Target)
	args["uploadId"] = params.UploadID
	args["fileName"] = params.FileName
	args["mime"] = params.MIMEType
	args["totalBytes"] = params.TotalBytes
	args["totalChunks"] = params.TotalChunks
	args["checksum"] = params.Checksum
	raw, err := c.conn.Call(ctx, ChannelAgent, "attachmentBeginV4", []any{args})
	if err != nil {
		return contracts.AttachmentBeginResult{}, fmt.Errorf("附件 begin 失败: %w", err)
	}
	var result contracts.AttachmentBeginResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return contracts.AttachmentBeginResult{}, fmt.Errorf("解析附件 begin 结果失败: %w", err)
	}
	if err := result.Validate(); err != nil {
		return contracts.AttachmentBeginResult{}, err
	}
	return result, nil
}

// ChunkAttachment 调用 attachmentChunkV4。
func (c *AttachmentClient) ChunkAttachment(ctx context.Context, params contracts.AttachmentChunkParams) (contracts.AttachmentChunkResult, error) {
	if err := params.Validate(); err != nil {
		return contracts.AttachmentChunkResult{}, err
	}
	args := attachmentTargetArgs(params.Target)
	args["uploadId"] = params.UploadID
	args["sessionId"] = params.SessionID
	args["chunkIndex"] = params.ChunkIndex
	args["dataBase64"] = params.DataBase64
	raw, err := c.conn.Call(ctx, ChannelAgent, "attachmentChunkV4", []any{args})
	if err != nil {
		return contracts.AttachmentChunkResult{}, fmt.Errorf("附件分片上传失败: %w", err)
	}
	var result contracts.AttachmentChunkResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return contracts.AttachmentChunkResult{}, fmt.Errorf("解析附件分片结果失败: %w", err)
	}
	return result, nil
}

// CommitAttachment 调用 attachmentCommitV4。
func (c *AttachmentClient) CommitAttachment(ctx context.Context, params contracts.AttachmentTerminalParams) (contracts.AttachmentCommitResult, error) {
	if err := params.Validate(); err != nil {
		return contracts.AttachmentCommitResult{}, err
	}
	args := attachmentTargetArgs(params.Target)
	args["uploadId"] = params.UploadID
	args["sessionId"] = params.SessionID
	raw, err := c.conn.Call(ctx, ChannelAgent, "attachmentCommitV4", []any{args})
	if err != nil {
		return contracts.AttachmentCommitResult{}, fmt.Errorf("附件 commit 失败: %w", err)
	}
	var result contracts.AttachmentCommitResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return contracts.AttachmentCommitResult{}, fmt.Errorf("解析附件 commit 结果失败: %w", err)
	}
	if err := result.Validate(); err != nil {
		return contracts.AttachmentCommitResult{}, err
	}
	return result, nil
}

// AbortAttachment 调用 attachmentAbortV4；失败由调用方记录，不覆盖原始错误。
func (c *AttachmentClient) AbortAttachment(ctx context.Context, params contracts.AttachmentTerminalParams) error {
	if err := params.Validate(); err != nil {
		return err
	}
	args := attachmentTargetArgs(params.Target)
	args["uploadId"] = params.UploadID
	args["sessionId"] = params.SessionID
	if _, err := c.conn.Call(ctx, ChannelAgent, "attachmentAbortV4", []any{args}); err != nil {
		return fmt.Errorf("附件 abort 失败: %w", err)
	}
	return nil
}

// ReadAttachment 调用 attachmentReadV4 读取已授权 range。
func (c *AttachmentClient) ReadAttachment(ctx context.Context, params contracts.AttachmentReadParams) (contracts.AttachmentReadResult, error) {
	if err := params.Validate(); err != nil {
		return contracts.AttachmentReadResult{}, err
	}
	args := attachmentTargetArgs(params.Target)
	args["sessionId"] = params.SessionID
	args["ref"] = params.Ref
	if len(params.TargetRow) > 0 {
		args["target"] = params.TargetRow
	}
	if params.AttachmentIndex != nil {
		args["attachmentIndex"] = *params.AttachmentIndex
	}
	args["offset"] = params.Offset
	args["limit"] = params.Limit
	raw, err := c.conn.Call(ctx, ChannelAgent, "attachmentReadV4", []any{args})
	if err != nil {
		return contracts.AttachmentReadResult{}, fmt.Errorf("附件读取失败: %w", err)
	}
	var result contracts.AttachmentReadResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return contracts.AttachmentReadResult{}, fmt.Errorf("解析附件读取结果失败: %w", err)
	}
	if err := result.Validate(); err != nil {
		return contracts.AttachmentReadResult{}, err
	}
	return result, nil
}

func attachmentTargetArgs(target contracts.AttachmentTarget) map[string]any {
	args := map[string]any{}
	if path := strings.TrimSpace(target.WorkspacePath); path != "" {
		args["workspacePath"] = path
	}
	if identity := strings.TrimSpace(target.WorkspaceIdentity); identity != "" {
		args["workspaceIdentity"] = identity
	}
	if remote := strings.TrimSpace(target.RemoteSessionID); remote != "" {
		args["remoteSessionId"] = remote
	}
	if session := strings.TrimSpace(target.SessionID); session != "" {
		args["sessionId"] = session
	}
	return args
}

var _ ports.AttachmentUploader = (*AttachmentClient)(nil)
