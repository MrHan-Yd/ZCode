package transport

import (
	"context"
	"fmt"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// WorkflowClient 把 ND30 工作流 journal 查询映射到 Host 的 zcode-agent V4 方法。
//
// 只做参数形状、编码与错误包装；缓存、分页合并与能力缺席分类属于 app 层。
type WorkflowClient struct {
	conn   ports.ChannelConn
	source ports.ChannelSource
}

// NewWorkflowClient 用已握手连接构造客户端。
func NewWorkflowClient(conn ports.ChannelConn) (*WorkflowClient, error) {
	if conn == nil {
		return nil, fmt.Errorf("workflow client 需要已握手的 channel")
	}
	return &WorkflowClient{conn: conn}, nil
}

// NewWorkflowClientFrom 按需解析窗口 Host 连接；Host 重启后自动使用新连接。
func NewWorkflowClientFrom(source ports.ChannelSource) (*WorkflowClient, error) {
	if source == nil {
		return nil, fmt.Errorf("workflow client 需要 Host 连接来源")
	}
	return &WorkflowClient{source: source}, nil
}

func (c *WorkflowClient) channel() (ports.ChannelConn, error) {
	if c.conn != nil {
		return c.conn, nil
	}
	return c.source.Channel()
}

// WorkflowRunEvents 调用 conversationWorkflowRunEventsV4。
func (c *WorkflowClient) WorkflowRunEvents(ctx context.Context, target contracts.AttachmentTarget, params contracts.WorkflowRunEventsParams) (contracts.WorkflowRunEventsResult, error) {
	if err := params.Validate(); err != nil {
		return contracts.WorkflowRunEventsResult{}, err
	}
	conn, err := c.channel()
	if err != nil {
		return contracts.WorkflowRunEventsResult{}, err
	}
	args := commandTargetArgs(target)
	args["sessionId"] = params.SessionID
	args["runId"] = params.RunID
	if params.AfterSequence != nil {
		args["afterSequence"] = *params.AfterSequence
	}
	if params.Limit != nil {
		args["limit"] = *params.Limit
	}
	raw, err := conn.Call(ctx, ChannelAgent, "conversationWorkflowRunEventsV4", []any{args})
	if err != nil {
		return contracts.WorkflowRunEventsResult{}, fmt.Errorf("查询工作流事件失败: %w", err)
	}
	return contracts.ParseWorkflowRunEventsResult(raw)
}

// WorkflowRunsQuery 调用 conversationWorkflowRunsV4。
func (c *WorkflowClient) WorkflowRunsQuery(ctx context.Context, target contracts.AttachmentTarget, params contracts.WorkflowRunsQueryParams) (contracts.WorkflowRunsQueryResult, error) {
	if err := params.Validate(); err != nil {
		return contracts.WorkflowRunsQueryResult{}, err
	}
	conn, err := c.channel()
	if err != nil {
		return contracts.WorkflowRunsQueryResult{}, err
	}
	args := commandTargetArgs(target)
	args["sessionId"] = params.SessionID
	if params.Limit != nil {
		args["limit"] = *params.Limit
	}
	raw, err := conn.Call(ctx, ChannelAgent, "conversationWorkflowRunsV4", []any{args})
	if err != nil {
		return contracts.WorkflowRunsQueryResult{}, fmt.Errorf("查询工作流目录失败: %w", err)
	}
	return contracts.ParseWorkflowRunsQueryResult(raw)
}

// WorkflowRunArtifacts 调用 conversationWorkflowRunArtifactsV4。
func (c *WorkflowClient) WorkflowRunArtifacts(ctx context.Context, target contracts.AttachmentTarget, params contracts.WorkflowRunArtifactsParams) (contracts.WorkflowRunArtifactsResult, error) {
	if err := params.Validate(); err != nil {
		return contracts.WorkflowRunArtifactsResult{}, err
	}
	conn, err := c.channel()
	if err != nil {
		return contracts.WorkflowRunArtifactsResult{}, err
	}
	args := commandTargetArgs(target)
	args["sessionId"] = params.SessionID
	args["runId"] = params.RunID
	raw, err := conn.Call(ctx, ChannelAgent, "conversationWorkflowRunArtifactsV4", []any{args})
	if err != nil {
		return contracts.WorkflowRunArtifactsResult{}, fmt.Errorf("查询工作流产物失败: %w", err)
	}
	return contracts.ParseWorkflowRunArtifactsResult(raw)
}

// WorkflowRunArtifactData 调用 conversationWorkflowRunArtifactDataV4。
func (c *WorkflowClient) WorkflowRunArtifactData(ctx context.Context, target contracts.AttachmentTarget, params contracts.WorkflowRunArtifactDataParams) (contracts.WorkflowRunArtifactDataResult, error) {
	if err := params.Validate(); err != nil {
		return contracts.WorkflowRunArtifactDataResult{}, err
	}
	conn, err := c.channel()
	if err != nil {
		return contracts.WorkflowRunArtifactDataResult{}, err
	}
	args := commandTargetArgs(target)
	args["sessionId"] = params.SessionID
	args["runId"] = params.RunID
	args["artifactId"] = params.ArtifactID
	if params.AfterSequence != nil {
		args["afterSequence"] = *params.AfterSequence
	}
	if params.Limit != nil {
		args["limit"] = *params.Limit
	}
	raw, err := conn.Call(ctx, ChannelAgent, "conversationWorkflowRunArtifactDataV4", []any{args})
	if err != nil {
		return contracts.WorkflowRunArtifactDataResult{}, fmt.Errorf("查询产物数据失败: %w", err)
	}
	return contracts.ParseWorkflowRunArtifactDataResult(raw)
}

// WorkflowRunArtifactRead 调用 conversationWorkflowRunArtifactReadV4。
func (c *WorkflowClient) WorkflowRunArtifactRead(ctx context.Context, target contracts.AttachmentTarget, params contracts.WorkflowRunArtifactReadParams) (contracts.WorkflowRunArtifactReadResult, error) {
	if err := params.Validate(); err != nil {
		return contracts.WorkflowRunArtifactReadResult{}, err
	}
	conn, err := c.channel()
	if err != nil {
		return contracts.WorkflowRunArtifactReadResult{}, err
	}
	args := commandTargetArgs(target)
	args["sessionId"] = params.SessionID
	args["runId"] = params.RunID
	args["artifactId"] = params.ArtifactID
	args["version"] = params.Version
	args["offset"] = params.Offset
	args["limit"] = params.Limit
	raw, err := conn.Call(ctx, ChannelAgent, "conversationWorkflowRunArtifactReadV4", []any{args})
	if err != nil {
		return contracts.WorkflowRunArtifactReadResult{}, fmt.Errorf("读取产物字节失败: %w", err)
	}
	return contracts.ParseWorkflowRunArtifactReadResult(raw)
}

// WorkflowRunWorkspace 调用 conversationWorkflowRunWorkspaceV4。
func (c *WorkflowClient) WorkflowRunWorkspace(ctx context.Context, target contracts.AttachmentTarget, params contracts.WorkflowRunWorkspaceParams) (contracts.WorkflowRunWorkspaceResult, error) {
	if err := params.Validate(); err != nil {
		return contracts.WorkflowRunWorkspaceResult{}, err
	}
	conn, err := c.channel()
	if err != nil {
		return contracts.WorkflowRunWorkspaceResult{}, err
	}
	args := commandTargetArgs(target)
	args["sessionId"] = params.SessionID
	args["runId"] = params.RunID
	raw, err := conn.Call(ctx, ChannelAgent, "conversationWorkflowRunWorkspaceV4", []any{args})
	if err != nil {
		return contracts.WorkflowRunWorkspaceResult{}, fmt.Errorf("查询工作区清单失败: %w", err)
	}
	return contracts.ParseWorkflowRunWorkspaceResult(raw)
}

// WorkflowRunNodeResult 调用 conversationWorkflowRunNodeResultV4。
func (c *WorkflowClient) WorkflowRunNodeResult(ctx context.Context, target contracts.AttachmentTarget, params contracts.WorkflowRunNodeResultParams) (contracts.WorkflowRunNodeResult, error) {
	if err := params.Validate(); err != nil {
		return contracts.WorkflowRunNodeResult{}, err
	}
	conn, err := c.channel()
	if err != nil {
		return contracts.WorkflowRunNodeResult{}, err
	}
	args := commandTargetArgs(target)
	args["sessionId"] = params.SessionID
	args["runId"] = params.RunID
	args["siteId"] = params.SiteID
	args["ordinal"] = params.Ordinal
	if params.MaxBytes != nil {
		args["maxBytes"] = *params.MaxBytes
	}
	raw, err := conn.Call(ctx, ChannelAgent, "conversationWorkflowRunNodeResultV4", []any{args})
	if err != nil {
		return contracts.WorkflowRunNodeResult{}, fmt.Errorf("查询节点正文失败: %w", err)
	}
	return contracts.ParseWorkflowRunNodeResult(raw)
}

var _ ports.WorkflowQueryGateway = (*WorkflowClient)(nil)
