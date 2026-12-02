package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// ProjectionClient 订阅 ND15 会话投影所需的最小帧面。
//
// 订阅/unsubscribe 直接映射 Host 的 V4 服务；帧流走 workspace 级
// onDynamicConversationFrame，按 topic 过滤并复用 ND05 的分片重组与 CRC 校验。
type ProjectionClient struct {
	conn      ports.ChannelConn
	source    ports.ChannelSource
	assembler *Assembler
}

// NewProjectionClient 用已握手连接构造客户端。
func NewProjectionClient(conn ports.ChannelConn) (*ProjectionClient, error) {
	if conn == nil {
		return nil, fmt.Errorf("projection client 需要已握手的 channel")
	}
	return &ProjectionClient{conn: conn, assembler: NewAssembler(AssemblerConfig{})}, nil
}

// NewProjectionClientFrom 按需解析窗口 Host 连接。
func NewProjectionClientFrom(source ports.ChannelSource) (*ProjectionClient, error) {
	if source == nil {
		return nil, fmt.Errorf("projection client 需要 Host 连接来源")
	}
	return &ProjectionClient{source: source, assembler: NewAssembler(AssemblerConfig{})}, nil
}

func (c *ProjectionClient) channel() (ports.ChannelConn, error) {
	if c.conn != nil {
		return c.conn, nil
	}
	return c.source.Channel()
}

// Subscribe 调用 subscribeConversationV4 并返回 subscriptionId。
func (c *ProjectionClient) Subscribe(ctx context.Context, target contracts.AttachmentTarget) (string, error) {
	if strings.TrimSpace(target.SessionID) == "" {
		return "", fmt.Errorf("会话订阅缺少 sessionId")
	}
	conn, err := c.channel()
	if err != nil {
		return "", err
	}
	args := commandTargetArgs(target)
	args["sessionId"] = target.SessionID
	raw, err := conn.Call(ctx, ChannelAgent, "subscribeConversationV4", []any{args})
	if err != nil {
		return "", fmt.Errorf("订阅会话投影失败: %w", err)
	}
	var result struct {
		Ack struct {
			SubscriptionID string `json:"subscriptionId"`
		} `json:"ack"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", fmt.Errorf("解析会话订阅结果失败: %w", err)
	}
	if strings.TrimSpace(result.Ack.SubscriptionID) == "" {
		return "", fmt.Errorf("会话订阅缺少 subscriptionId")
	}
	return result.Ack.SubscriptionID, nil
}

// Frames 订阅 workspace 级会话帧流。
func (c *ProjectionClient) Frames(ctx context.Context, target contracts.AttachmentTarget) (ports.EventStream, error) {
	conn, err := c.channel()
	if err != nil {
		return nil, err
	}
	stream, err := conn.Listen(ctx, ChannelAgent, "onDynamicConversationFrame", commandTargetArgs(target))
	if err != nil {
		return nil, fmt.Errorf("订阅会话帧失败: %w", err)
	}
	return stream, nil
}

// Unsubscribe 取消会话订阅；失败由调用方记录，不覆盖原始错误。
func (c *ProjectionClient) Unsubscribe(ctx context.Context, target contracts.AttachmentTarget, subscriptionID string) error {
	if strings.TrimSpace(subscriptionID) == "" {
		return nil
	}
	conn, err := c.channel()
	if err != nil {
		return err
	}
	args := commandTargetArgs(target)
	args["subscriptionId"] = subscriptionID
	if _, err := conn.Call(ctx, ChannelAgent, "unsubscribeConversationV4", []any{args}); err != nil {
		return fmt.Errorf("取消会话订阅失败: %w", err)
	}
	return nil
}

// DecodeFrame 校验物理帧、重组分片并只交付目标 session 的逻辑帧。
func (c *ProjectionClient) DecodeFrame(raw []byte, sessionID string) ([]byte, error) {
	frame, err := DecodeTopicWireFrame(raw)
	if err != nil {
		return nil, err
	}
	assembled, fault := c.assembler.Accept(frame)
	if fault != nil {
		return nil, fault
	}
	if assembled == nil {
		return nil, nil
	}
	if assembled.Topic != "conversation/"+sessionID {
		return nil, nil
	}
	return assembled.LogicalBytes, nil
}

var _ ports.ConversationProjectionSource = (*ProjectionClient)(nil)
