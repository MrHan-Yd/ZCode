package app

import (
	"context"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
)

// ND19 侧聊与分享上下文命令：都属于普通（非 CAS）命令，仍走同一账本与 ACK 映射。

// CreateSelectionSideSession 从父会话派生一个侧聊 child。
//
// 父会话由 target.SessionID 指定；服务端继承完整运行配置。
func (c *SessionCommandController) CreateSelectionSideSession(
	ctx context.Context,
	target contracts.AttachmentTarget,
	payload contracts.CreateSelectionSideSessionPayload,
) (SubmitOutcome, error) {
	if c == nil || c.gateway == nil {
		return SubmitOutcome{}, ErrCommandGatewayUnavailable
	}
	if strings.TrimSpace(target.SessionID) == "" {
		return SubmitOutcome{}, fmt.Errorf("创建侧聊需要父会话 sessionId")
	}
	if err := payload.Validate(); err != nil {
		return SubmitOutcome{}, err
	}
	scope, err := commandScope(target)
	if err != nil {
		return SubmitOutcome{}, err
	}
	envelope, err := c.buildEnvelope(target, contracts.CommandCreateSelectionSideSession, payload, nil, nil)
	if err != nil {
		return SubmitOutcome{}, err
	}
	c.recordPending(envelope, target)
	ack, callErr := c.gateway.SubmitCommand(ctx, target, envelope)
	if callErr != nil {
		outcome := SubmitOutcome{
			Status: SubmitUnknown, SessionID: target.SessionID, CommandID: envelope.CommandID,
			ReasonCode: "transport.error", Message: callErr.Error(),
		}
		c.remember(scope, outcome)
		c.persist()
		c.fireNotify()
		return outcome, nil
	}
	outcome := c.applyAck(target, envelope, ack, nil)
	if outcome.Status == SubmitAccepted {
		outcome.Status = SubmitUnknown
		outcome.ReasonCode = "proto.invalidAck"
		outcome.Message = "createSelectionSideSession ACK 缺少 sessionId"
	}
	if outcome.Status == SubmitCreated {
		c.bindCreatedSession(outcome, ack)
	}
	c.settleDefinitive(target, envelope, outcome)
	c.remember(scope, outcome)
	c.notifyNow()
	return outcome, nil
}

// DiscardSharedContext 丢弃导入的分享上下文；后续发送不再附加。
func (c *SessionCommandController) DiscardSharedContext(
	ctx context.Context,
	target contracts.AttachmentTarget,
	contextID string,
) (SubmitOutcome, error) {
	if c == nil || c.gateway == nil {
		return SubmitOutcome{}, ErrCommandGatewayUnavailable
	}
	if strings.TrimSpace(target.SessionID) == "" {
		return SubmitOutcome{}, fmt.Errorf("丢弃分享上下文需要 sessionId")
	}
	payload := contracts.DiscardSharedContextPayload{ContextID: contextID}
	if err := payload.Validate(); err != nil {
		return SubmitOutcome{}, err
	}
	scope, err := commandScope(target)
	if err != nil {
		return SubmitOutcome{}, err
	}
	envelope, err := c.buildEnvelope(target, contracts.CommandDiscardSharedContext, payload, nil, nil)
	if err != nil {
		return SubmitOutcome{}, err
	}
	c.recordPending(envelope, target)
	ack, callErr := c.gateway.SubmitCommand(ctx, target, envelope)
	if callErr != nil {
		outcome := SubmitOutcome{
			Status: SubmitUnknown, SessionID: target.SessionID, CommandID: envelope.CommandID,
			ReasonCode: "transport.error", Message: callErr.Error(),
		}
		c.remember(scope, outcome)
		c.persist()
		c.fireNotify()
		return outcome, nil
	}
	outcome := c.applyAck(target, envelope, ack, nil)
	c.settleDefinitive(target, envelope, outcome)
	c.remember(scope, outcome)
	c.notifyNow()
	return outcome, nil
}

// settleDefinitive 删除已有终局结论的账本条目。
//
// 侧聊创建与丢弃上下文都不产生后续输入结算（结果已由 ACK 返回），
// 不能像 send 一样等会话 sourceCommandId 对账。
func (c *SessionCommandController) settleDefinitive(
	target contracts.AttachmentTarget,
	envelope contracts.CommandEnvelope,
	outcome SubmitOutcome,
) {
	switch outcome.Status {
	case SubmitCreated, SubmitAccepted, SubmitNoop, SubmitRejected, SubmitStale, SubmitFailed:
	default:
		return
	}
	c.mu.Lock()
	c.settleSessionCommandLocked(target.SessionID, envelope.CommandID)
	c.mu.Unlock()
	c.persist()
}
