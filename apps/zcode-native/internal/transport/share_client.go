package transport

import (
	"context"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// ShareClient 把 ND19 会话分享映射到 Host 的 conversation-share channel。
//
// 服务端负责发布/导入业务；客户端只做参数形状、严格解码与动态进度订阅。
type ShareClient struct {
	conn   ports.ChannelConn
	source ports.ChannelSource
}

// NewShareClient 用已握手连接构造客户端。
func NewShareClient(conn ports.ChannelConn) (*ShareClient, error) {
	if conn == nil {
		return nil, fmt.Errorf("share client 需要已握手的 channel")
	}
	return &ShareClient{conn: conn}, nil
}

// NewShareClientFrom 按需解析窗口 Host 连接。
func NewShareClientFrom(source ports.ChannelSource) (*ShareClient, error) {
	if source == nil {
		return nil, fmt.Errorf("share client 需要 Host 连接来源")
	}
	return &ShareClient{source: source}, nil
}

func (c *ShareClient) channel() (ports.ChannelConn, error) {
	if c.conn != nil {
		return c.conn, nil
	}
	return c.source.Channel()
}

// GetCapabilities 调用 getCapabilities。
func (c *ShareClient) GetCapabilities(ctx context.Context) (contracts.ShareCapabilities, error) {
	conn, err := c.channel()
	if err != nil {
		return contracts.ShareCapabilities{}, err
	}
	raw, err := conn.Call(ctx, ChannelConversationShare, "getCapabilities", []any{})
	if err != nil {
		return contracts.ShareCapabilities{}, fmt.Errorf("读取分享能力失败: %w", err)
	}
	capabilities, _, _, err := contracts.ParseShareCapabilities(raw)
	if err != nil {
		return contracts.ShareCapabilities{}, err
	}
	return capabilities, nil
}

// Preflight 调用 preflight。
func (c *ShareClient) Preflight(ctx context.Context, params contracts.PreflightParams) (contracts.SharePreflight, error) {
	if err := params.Target.Validate(); err != nil {
		return contracts.SharePreflight{}, err
	}
	args, err := preflightArgs(params)
	if err != nil {
		return contracts.SharePreflight{}, err
	}
	conn, err := c.channel()
	if err != nil {
		return contracts.SharePreflight{}, err
	}
	raw, err := conn.Call(ctx, ChannelConversationShare, "preflight", []any{args})
	if err != nil {
		return contracts.SharePreflight{}, fmt.Errorf("分享预检失败: %w", err)
	}
	return contracts.ParseSharePreflight(raw)
}

func preflightArgs(params contracts.PreflightParams) (map[string]any, error) {
	selection, err := params.Selection.ToWire()
	if err != nil {
		return nil, err
	}
	return shareTargetArgs(params.Target, "selection", selection), nil
}

// Publish 调用 publish(input, operationId)。
func (c *ShareClient) Publish(ctx context.Context, params contracts.PublishParams, operationID string) (contracts.ShareRecord, error) {
	if err := params.Validate(); err != nil {
		return contracts.ShareRecord{}, err
	}
	if strings.TrimSpace(operationID) == "" {
		return contracts.ShareRecord{}, fmt.Errorf("发布缺少 operationId")
	}
	selection, err := params.Selection.ToWire()
	if err != nil {
		return contracts.ShareRecord{}, err
	}
	args := shareTargetArgs(params.Target, "selection", selection)
	args["title"] = strings.TrimSpace(params.Title)
	args["accessMode"] = string(params.AccessMode)
	args["clientRequestId"] = strings.TrimSpace(params.ClientRequestID)
	args["disclosureAcceptedAt"] = params.DisclosureAcceptedAt
	if locale := strings.TrimSpace(params.Locale); locale != "" {
		args["locale"] = locale
	}
	conn, err := c.channel()
	if err != nil {
		return contracts.ShareRecord{}, err
	}
	raw, err := conn.Call(ctx, ChannelConversationShare, "publish", []any{args, operationID})
	if err != nil {
		return contracts.ShareRecord{}, fmt.Errorf("发布分享失败: %w", err)
	}
	return contracts.ParseShareRecord(raw)
}

// ImportShare 调用 importShare(input, operationId)。
func (c *ShareClient) ImportShare(ctx context.Context, params contracts.ImportParams, operationID string) (contracts.ShareImportResult, error) {
	if err := params.Validate(); err != nil {
		return contracts.ShareImportResult{}, err
	}
	if strings.TrimSpace(operationID) == "" {
		return contracts.ShareImportResult{}, fmt.Errorf("导入缺少 operationId")
	}
	args := map[string]any{
		"shareCode":       strings.TrimSpace(params.ShareCode),
		"clientRequestId": strings.TrimSpace(params.ClientRequestID),
	}
	if path := strings.TrimSpace(params.TargetWorkspacePath); path != "" {
		args["targetWorkspacePath"] = path
	}
	if identity := strings.TrimSpace(params.TargetWorkspaceIdentity); identity != "" {
		args["targetWorkspaceIdentity"] = identity
	}
	if kind := strings.TrimSpace(params.TargetWorkspaceKind); kind != "" {
		args["targetWorkspaceKind"] = kind
	}
	if locale := strings.TrimSpace(params.Locale); locale != "" {
		args["locale"] = locale
	}
	conn, err := c.channel()
	if err != nil {
		return contracts.ShareImportResult{}, err
	}
	raw, err := conn.Call(ctx, ChannelConversationShare, "importShare", []any{args, operationID})
	if err != nil {
		return contracts.ShareImportResult{}, fmt.Errorf("导入分享失败: %w", err)
	}
	return contracts.ParseShareImportResult(raw)
}

// GetPreview 调用 getPreview(shareCode)。
func (c *ShareClient) GetPreview(ctx context.Context, shareCode string) (contracts.SharePreview, error) {
	code := strings.TrimSpace(shareCode)
	if code == "" {
		return contracts.SharePreview{}, fmt.Errorf("分享码不能为空")
	}
	conn, err := c.channel()
	if err != nil {
		return contracts.SharePreview{}, err
	}
	raw, err := conn.Call(ctx, ChannelConversationShare, "getPreview", []any{code})
	if err != nil {
		return contracts.SharePreview{}, fmt.Errorf("读取分享预览失败: %w", err)
	}
	return contracts.ParseSharePreview(raw)
}

// GetImportedConversation 调用 getImportedConversation({workspacePath, contextId})。
func (c *ShareClient) GetImportedConversation(ctx context.Context, workspacePath, contextID string) (*contracts.ImportedShareConversation, error) {
	path := strings.TrimSpace(workspacePath)
	id := strings.TrimSpace(contextID)
	if path == "" || id == "" {
		return nil, fmt.Errorf("读取导入分享需要 workspacePath 与 contextId")
	}
	conn, err := c.channel()
	if err != nil {
		return nil, err
	}
	raw, err := conn.Call(ctx, ChannelConversationShare, "getImportedConversation",
		[]any{map[string]any{"workspacePath": path, "contextId": id}})
	if err != nil {
		return nil, fmt.Errorf("读取导入分享副本失败: %w", err)
	}
	return contracts.ParseImportedShareConversation(raw)
}

// ListenPublishProgress 订阅发布进度。
func (c *ShareClient) ListenPublishProgress(ctx context.Context, operationID string) (ports.EventStream, error) {
	return c.listen(ctx, "onDynamicPublishProgress", operationID)
}

// ListenImportProgress 订阅导入进度。
func (c *ShareClient) ListenImportProgress(ctx context.Context, operationID string) (ports.EventStream, error) {
	return c.listen(ctx, "onDynamicImportProgress", operationID)
}

func (c *ShareClient) listen(ctx context.Context, event, operationID string) (ports.EventStream, error) {
	conn, err := c.channel()
	if err != nil {
		return nil, err
	}
	return conn.Listen(ctx, ChannelConversationShare, event, strings.TrimSpace(operationID))
}

func shareTargetArgs(target contracts.ShareWorkspaceTarget, selectionKey string, selection map[string]any) map[string]any {
	args := map[string]any{
		"workspacePath": target.WorkspacePath,
		"sessionId":     target.SessionID,
	}
	if identity := strings.TrimSpace(target.WorkspaceIdentity); identity != "" {
		args["workspaceIdentity"] = identity
	}
	if remote := strings.TrimSpace(target.RemoteSessionID); remote != "" {
		args["remoteSessionId"] = remote
	}
	args[selectionKey] = selection
	return args
}

var _ ports.ShareGateway = (*ShareClient)(nil)
