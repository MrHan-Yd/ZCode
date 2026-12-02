package app

import (
	"context"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
)

// ND16 交互命令：权限/问答/elicitation 应答、自动结束暂停与 Hook 信任。
//
// 事实仍以会话投影的 pendingInteractions 为准；本层只在用户操作时提交一次命令，
// 不把交互应答写入可重放账本（应答可能含权限或敏感文本），也不自动重试。

// InteractionStatus 是一次交互命令的结论。
type InteractionStatus string

const (
	// InteractionAccepted 表示服务端已接纳（含 duplicate/noop 的幂等收口）。
	InteractionAccepted InteractionStatus = "accepted"
	// InteractionRejected 表示请求仍在，可修正后重试。
	InteractionRejected InteractionStatus = "rejected"
	// InteractionStale 表示交互已换代或目标已过期。
	InteractionStale InteractionStatus = "stale"
	// InteractionFailed 表示终态失败。
	InteractionFailed InteractionStatus = "failed"
	// InteractionUnknown 表示结果未知，必须等待投影收敛。
	InteractionUnknown InteractionStatus = "unknown"
)

// InteractionOutcome 是交互命令结论；UI 只读该快照。
type InteractionOutcome struct {
	Status        InteractionStatus
	InteractionID string
	CommandID     string
	ReasonCode    string
	Message       string
}

// PendingInteractions 返回会话投影中的阻塞交互快照。
func (c *SessionCommandController) PendingInteractions(sessionID string) []contracts.PendingInteraction {
	if c == nil || strings.TrimSpace(sessionID) == "" {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	projection, ok := c.projections[sessionID]
	if !ok || projection == nil {
		return nil
	}
	return append([]contracts.PendingInteraction(nil), projection.Interactions...)
}

// HookAdmission 返回软门禁提示条状态；无提示时返回 nil。
func (c *SessionCommandController) HookAdmission(sessionID string) *contracts.WorkspaceHookAdmission {
	if c == nil || strings.TrimSpace(sessionID) == "" {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	projection, ok := c.projections[sessionID]
	if !ok || projection == nil || projection.HookAdmission == nil {
		return nil
	}
	admission := *projection.HookAdmission
	return &admission
}

// ResolveInteraction 提交一次阻塞交互应答。
func (c *SessionCommandController) ResolveInteraction(
	ctx context.Context,
	target contracts.AttachmentTarget,
	interactionID string,
	answer contracts.InteractionAnswer,
) (InteractionOutcome, error) {
	payload := contracts.ResolveInteractionPayload{InteractionID: interactionID, Answer: answer}
	if err := payload.Validate(); err != nil {
		return InteractionOutcome{}, err
	}
	return c.submitInteraction(ctx, target, contracts.CommandResolveInteraction, payload, interactionID)
}

// SnoozeInteractionAutoResolution 永久暂停本次 AskUserQuestion 自动结束。
func (c *SessionCommandController) SnoozeInteractionAutoResolution(
	ctx context.Context,
	target contracts.AttachmentTarget,
	interactionID string,
) (InteractionOutcome, error) {
	if strings.TrimSpace(interactionID) == "" {
		return InteractionOutcome{}, fmt.Errorf("暂停自动结束缺少 interactionId")
	}
	return c.submitInteraction(ctx, target, contracts.CommandSnoozeInteractionAutoResolution,
		contracts.SnoozeInteractionAutoResolutionPayload{InteractionID: interactionID}, interactionID)
}

// RespondWorkspaceHookReview 提交 Hook 信任回执；只接受当前审查请求中的 itemId。
func (c *SessionCommandController) RespondWorkspaceHookReview(
	ctx context.Context,
	target contracts.AttachmentTarget,
	review contracts.WorkspaceHookReview,
	reviewItemIDs []string,
) (InteractionOutcome, error) {
	if target.SessionID != review.SessionID {
		return InteractionOutcome{}, fmt.Errorf("Hook 审查与目标会话不一致")
	}
	payload, err := contracts.NewRespondWorkspaceHookReviewPayload(review, reviewItemIDs)
	if err != nil {
		return InteractionOutcome{}, err
	}
	return c.submitInteraction(ctx, target, contracts.CommandRespondWorkspaceHookReview, payload, review.InteractionID)
}

// ToggleWorkspaceHookReviewItem 启停当前审查请求中的一项。
func (c *SessionCommandController) ToggleWorkspaceHookReviewItem(
	ctx context.Context,
	target contracts.AttachmentTarget,
	review contracts.WorkspaceHookReview,
	reviewItemID string,
	enabled bool,
) (InteractionOutcome, error) {
	if target.SessionID != review.SessionID {
		return InteractionOutcome{}, fmt.Errorf("Hook 审查与目标会话不一致")
	}
	payload, err := contracts.NewToggleWorkspaceHookReviewItemPayload(review, reviewItemID, enabled)
	if err != nil {
		return InteractionOutcome{}, err
	}
	return c.submitInteraction(ctx, target, contracts.CommandToggleWorkspaceHookReviewItem, payload, review.InteractionID)
}

// RevokeWorkspaceHookTrust 撤销信任；payload 已按 flow/non-flow 形态校验。
func (c *SessionCommandController) RevokeWorkspaceHookTrust(
	ctx context.Context,
	target contracts.AttachmentTarget,
	payload contracts.RevokeWorkspaceHookTrustPayload,
) (InteractionOutcome, error) {
	if target.SessionID != payload.SessionID {
		return InteractionOutcome{}, fmt.Errorf("Hook 撤销与目标会话不一致")
	}
	if err := payload.Validate(); err != nil {
		return InteractionOutcome{}, err
	}
	return c.submitInteraction(ctx, target, contracts.CommandRevokeWorkspaceHookTrust, payload, payload.InteractionID)
}

// RequestWorkspaceHookReview 软门禁按需打开审核 flow。
func (c *SessionCommandController) RequestWorkspaceHookReview(
	ctx context.Context,
	target contracts.AttachmentTarget,
	workspaceIdentity, bundleDigest string,
) (InteractionOutcome, error) {
	payload, err := contracts.NewRequestWorkspaceHookReviewPayload(
		target.SessionID, target.RemoteSessionID, workspaceIdentity, bundleDigest)
	if err != nil {
		return InteractionOutcome{}, err
	}
	return c.submitInteraction(ctx, target, contracts.CommandRequestWorkspaceHookReview, payload, "")
}

// submitInteraction 构造信封并提交；传输错误一律视为结果未知。
func (c *SessionCommandController) submitInteraction(
	ctx context.Context,
	target contracts.AttachmentTarget,
	typ contracts.CommandType,
	payload any,
	interactionID string,
) (InteractionOutcome, error) {
	if c == nil || c.gateway == nil {
		return InteractionOutcome{}, ErrCommandGatewayUnavailable
	}
	if strings.TrimSpace(target.SessionID) == "" {
		return InteractionOutcome{}, fmt.Errorf("交互命令需要 sessionId")
	}
	if _, err := commandScope(target); err != nil {
		return InteractionOutcome{}, err
	}
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return InteractionOutcome{}, fmt.Errorf("命令控制器已关闭")
	}
	envelope, err := c.buildEnvelope(target, typ, payload, nil, nil)
	if err != nil {
		return InteractionOutcome{}, err
	}
	ack, callErr := c.gateway.SubmitCommand(ctx, target, envelope)
	if callErr != nil {
		return InteractionOutcome{
			Status: InteractionUnknown, InteractionID: interactionID,
			CommandID: envelope.CommandID, ReasonCode: "transport.error", Message: callErr.Error(),
		}, nil
	}
	return interactionOutcomeOf(interactionID, envelope, ack), nil
}

func interactionOutcomeOf(interactionID string, envelope contracts.CommandEnvelope, ack contracts.CommandAck) InteractionOutcome {
	outcome := InteractionOutcome{
		InteractionID: interactionID, CommandID: envelope.CommandID,
		ReasonCode: ack.ReasonCode, Message: ack.Message,
	}
	switch ack.Status {
	case contracts.AckAccepted, contracts.AckDuplicate, contracts.AckNoop:
		// noop 是晚到/幂等应答的官方收口语义，按成功处理。
		outcome.Status = InteractionAccepted
	case contracts.AckRejected:
		outcome.Status = InteractionRejected
	case contracts.AckStale:
		outcome.Status = InteractionStale
	default:
		outcome.Status = InteractionFailed
	}
	return outcome
}
