package transport

import (
	"context"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// CommandClient 把 ND15 命令面映射到 Host 的 zcode-agent V4 方法。
//
// 只做参数形状、编码与错误包装；提交状态机、账本与对账属于 app 层。
type CommandClient struct {
	conn   ports.ChannelConn
	source ports.ChannelSource
}

// NewCommandClient 用已握手连接构造客户端。
func NewCommandClient(conn ports.ChannelConn) (*CommandClient, error) {
	if conn == nil {
		return nil, fmt.Errorf("command client 需要已握手的 channel")
	}
	return &CommandClient{conn: conn}, nil
}

// NewCommandClientFrom 按需解析窗口 Host 连接；Host 重启后自动使用新连接。
func NewCommandClientFrom(source ports.ChannelSource) (*CommandClient, error) {
	if source == nil {
		return nil, fmt.Errorf("command client 需要 Host 连接来源")
	}
	return &CommandClient{source: source}, nil
}

func (c *CommandClient) channel() (ports.ChannelConn, error) {
	if c.conn != nil {
		return c.conn, nil
	}
	return c.source.Channel()
}

// SubmitCommand 调用 sendConversationCommandV4。
func (c *CommandClient) SubmitCommand(ctx context.Context, target contracts.AttachmentTarget, envelope contracts.CommandEnvelope) (contracts.CommandAck, error) {
	if err := envelope.Validate(); err != nil {
		return contracts.CommandAck{}, err
	}
	conn, err := c.channel()
	if err != nil {
		return contracts.CommandAck{}, err
	}
	args := commandTargetArgs(target)
	args["envelope"] = envelope
	raw, err := conn.Call(ctx, ChannelAgent, "sendConversationCommandV4", []any{args})
	if err != nil {
		return contracts.CommandAck{}, fmt.Errorf("提交命令 %s 失败: %w", envelope.Type, err)
	}
	ack, err := contracts.ParseCommandAck(raw)
	if err != nil {
		// 无法解析的 ACK 与传输错误同属“结果未知”，交给调用方查询对账。
		return contracts.CommandAck{}, fmt.Errorf("解析命令 %s ACK 失败: %w", envelope.Type, err)
	}
	if ack.CommandID != envelope.CommandID {
		return contracts.CommandAck{}, fmt.Errorf("ACK commandId 与请求不一致: %s != %s", ack.CommandID, envelope.CommandID)
	}
	return ack, nil
}

// QueryCommands 调用 queryConversationCommandsV4。
func (c *CommandClient) QueryCommands(ctx context.Context, target contracts.AttachmentTarget, params contracts.CommandsQueryParams) (contracts.CommandsQueryResult, error) {
	if err := params.Validate(); err != nil {
		return contracts.CommandsQueryResult{}, err
	}
	conn, err := c.channel()
	if err != nil {
		return contracts.CommandsQueryResult{}, err
	}
	args := commandTargetArgs(target)
	args["commands"] = params.Commands
	if params.Clock {
		args["clock"] = true
	}
	raw, err := conn.Call(ctx, ChannelAgent, "queryConversationCommandsV4", []any{args})
	if err != nil {
		return contracts.CommandsQueryResult{}, fmt.Errorf("查询命令结果失败: %w", err)
	}
	result, err := contracts.ParseCommandsQueryResult(raw)
	if err != nil {
		return contracts.CommandsQueryResult{}, err
	}
	return result, nil
}

// RowsRange 调用 v4/conversation/rowsRange（宿主 zcode-agent 的 V4 方法名）。
func (c *CommandClient) RowsRange(ctx context.Context, target contracts.AttachmentTarget, params contracts.RowsRangeParams) (contracts.RowsRangeResult, error) {
	if err := params.Validate(); err != nil {
		return contracts.RowsRangeResult{}, err
	}
	conn, err := c.channel()
	if err != nil {
		return contracts.RowsRangeResult{}, err
	}
	args := commandTargetArgs(target)
	args["sessionId"] = params.SessionID
	args["limit"] = params.Limit
	if params.BeforeRowID != nil {
		args["beforeRowId"] = *params.BeforeRowID
	}
	raw, err := conn.Call(ctx, ChannelAgent, "conversationRowsRangeV4", []any{args})
	if err != nil {
		return contracts.RowsRangeResult{}, fmt.Errorf("拉取历史行失败: %w", err)
	}
	return contracts.ParseRowsRangeResult(raw)
}

// PreviewFileRewind 调用 v4/conversation/fileRewindPreview。
func (c *CommandClient) PreviewFileRewind(ctx context.Context, target contracts.AttachmentTarget, sessionID string, rowTarget contracts.ConversationRowTarget, baseRevision int64, baseLogEpoch string) (contracts.FileRewindPreview, error) {
	if err := rowTarget.Validate(); err != nil {
		return contracts.FileRewindPreview{}, err
	}
	if strings.TrimSpace(sessionID) == "" || strings.TrimSpace(baseLogEpoch) == "" || baseRevision < 0 {
		return contracts.FileRewindPreview{}, fmt.Errorf("文件回滚预检缺少会话/纪元/revision")
	}
	conn, err := c.channel()
	if err != nil {
		return contracts.FileRewindPreview{}, err
	}
	args := commandTargetArgs(target)
	args["sessionId"] = sessionID
	args["target"] = rowTarget
	args["baseRevision"] = baseRevision
	args["baseLogEpoch"] = baseLogEpoch
	raw, err := conn.Call(ctx, ChannelAgent, "conversationFileRewindPreviewV4", []any{args})
	if err != nil {
		return contracts.FileRewindPreview{}, fmt.Errorf("文件回滚预检失败: %w", err)
	}
	return contracts.ParseFileRewindPreview(raw)
}

// OrchestrationState 调用 v4/conversation/orchestrationState。
func (c *CommandClient) OrchestrationState(ctx context.Context, target contracts.AttachmentTarget, params contracts.OrchestrationStateParams) (contracts.OrchestrationStateResult, error) {
	if err := params.Validate(); err != nil {
		return contracts.OrchestrationStateResult{}, err
	}
	conn, err := c.channel()
	if err != nil {
		return contracts.OrchestrationStateResult{}, err
	}
	args := commandTargetArgs(target)
	args["sessionId"] = params.SessionID
	if params.Limit != nil {
		args["limit"] = *params.Limit
	}
	raw, err := conn.Call(ctx, ChannelAgent, "conversationOrchestrationStateV4", []any{args})
	if err != nil {
		return contracts.OrchestrationStateResult{}, fmt.Errorf("查询编排状态失败: %w", err)
	}
	return contracts.ParseOrchestrationStateResult(raw)
}

func commandTargetArgs(target contracts.AttachmentTarget) map[string]any {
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
	return args
}

var (
	_ ports.CommandGateway           = (*CommandClient)(nil)
	_ ports.ConversationQueryGateway = (*CommandClient)(nil)
)
