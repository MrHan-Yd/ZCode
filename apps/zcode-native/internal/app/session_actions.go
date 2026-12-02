package app

import (
	"context"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
)

// ND18 行目标动作与历史分页。
//
// 行目标命令走 CAS：baseRevision 与 baseLogEpoch 取当前投影，服务端拒绝 stale；
// 原生端不自造重试，也不把 stale 当成功。分页查询只补已加载窗口，
// 不改 revision，当前首行变化时整批丢弃。

// LoadOlderOutcome 是一次历史分页的结论。
type LoadOlderOutcome struct {
	Loaded  int
	HasMore bool
	Stale   bool
}

// LoadOlder 以当前窗口首行为游标向上拉一页历史行。
func (c *SessionCommandController) LoadOlder(ctx context.Context, target contracts.AttachmentTarget, limit int) (LoadOlderOutcome, error) {
	if c == nil || c.queries == nil {
		return LoadOlderOutcome{}, fmt.Errorf("历史分页未接线")
	}
	if limit <= 0 {
		limit = 50
	}
	sessionID := strings.TrimSpace(target.SessionID)
	if sessionID == "" {
		return LoadOlderOutcome{}, fmt.Errorf("历史分页缺少 sessionId")
	}
	c.mu.Lock()
	projection := c.projections[sessionID]
	var anchor *int64
	if projection != nil && projection.RowsFirstRowID != nil {
		value := *projection.RowsFirstRowID
		anchor = &value
	}
	c.mu.Unlock()
	if anchor == nil {
		return LoadOlderOutcome{HasMore: false}, nil
	}
	result, err := c.queries.RowsRange(ctx, target, contracts.RowsRangeParams{
		SessionID: sessionID, BeforeRowID: anchor, Limit: limit,
	})
	if err != nil {
		return LoadOlderOutcome{}, err
	}
	c.mu.Lock()
	projection = c.projections[sessionID]
	applied := false
	if projection != nil {
		applied = projection.ApplyOlderRows(*anchor, result.Rows)
	}
	c.mu.Unlock()
	if !applied {
		return LoadOlderOutcome{Stale: true, HasMore: result.HasMore}, nil
	}
	c.notifyNow()
	return LoadOlderOutcome{Loaded: len(result.Rows), HasMore: result.HasMore}, nil
}

// PreviewFileRewind 用当前投影的水位做文件回滚预检。
func (c *SessionCommandController) PreviewFileRewind(ctx context.Context, target contracts.AttachmentTarget, rowTarget contracts.ConversationRowTarget) (contracts.FileRewindPreview, error) {
	if err := rowTarget.Validate(); err != nil {
		return contracts.FileRewindPreview{}, err
	}
	revision, logEpoch, err := c.rowActionBasis(target)
	if err != nil {
		return contracts.FileRewindPreview{}, err
	}
	if c.queries == nil {
		return contracts.FileRewindPreview{}, fmt.Errorf("回滚预检未接线")
	}
	return c.queries.PreviewFileRewind(ctx, target, target.SessionID, rowTarget, revision, logEpoch)
}

// ForkAssistant 从稳定 assistant 行分叉会话。
func (c *SessionCommandController) ForkAssistant(ctx context.Context, target contracts.AttachmentTarget, rowTarget contracts.ConversationRowTarget) (SubmitOutcome, error) {
	if err := rowTarget.Validate(); err != nil {
		return SubmitOutcome{}, err
	}
	return c.submitRowCommand(ctx, target, contracts.CommandForkAssistant,
		contracts.RowTargetPayload{Target: rowTarget})
}

// RetryTurn 重试目标轮次。
func (c *SessionCommandController) RetryTurn(ctx context.Context, target contracts.AttachmentTarget, rowTarget contracts.ConversationRowTarget) (SubmitOutcome, error) {
	if err := rowTarget.Validate(); err != nil {
		return SubmitOutcome{}, err
	}
	return c.submitRowCommand(ctx, target, contracts.CommandRetryTurn,
		contracts.RowTargetPayload{Target: rowTarget})
}

// ApplyFileRewind 按轮恢复/删除文件，不截断聊天历史。
func (c *SessionCommandController) ApplyFileRewind(ctx context.Context, target contracts.AttachmentTarget, rowTarget contracts.ConversationRowTarget) (SubmitOutcome, error) {
	if err := rowTarget.Validate(); err != nil {
		return SubmitOutcome{}, err
	}
	return c.submitRowCommand(ctx, target, contracts.CommandApplyFileRewind,
		contracts.RowTargetPayload{Target: rowTarget})
}

// EditUserQuery 用新文本替换该轮用户输入；attachments 为 nil 时保留 canonical 原附件。
func (c *SessionCommandController) EditUserQuery(ctx context.Context, target contracts.AttachmentTarget, rowTarget contracts.ConversationRowTarget, newText string, attachments *[]contracts.AttachmentRef, workspaceMode string) (SubmitOutcome, error) {
	if err := rowTarget.Validate(); err != nil {
		return SubmitOutcome{}, err
	}
	if strings.TrimSpace(newText) == "" && (attachments == nil || len(*attachments) == 0) {
		return SubmitOutcome{}, fmt.Errorf("编辑内容不能为空")
	}
	if workspaceMode == "" {
		workspaceMode = "preserve"
	}
	if workspaceMode != "preserve" && workspaceMode != "rewind" {
		return SubmitOutcome{}, fmt.Errorf("workspaceMode 非法 %q", workspaceMode)
	}
	if attachments != nil {
		for _, attachment := range *attachments {
			if err := attachment.Validate(); err != nil {
				return SubmitOutcome{}, err
			}
		}
	}
	return c.submitRowCommand(ctx, target, contracts.CommandEditUserQuery,
		contracts.EditUserQueryPayload{
			Target: rowTarget, NewText: newText, Attachments: attachments,
			WorkspaceMode: workspaceMode,
		})
}

// SetAssistantFeedback 点赞/点踩；feedback 为 nil 表示取消。
func (c *SessionCommandController) SetAssistantFeedback(ctx context.Context, target contracts.AttachmentTarget, rowTarget contracts.ConversationRowTarget, feedback *string) (SubmitOutcome, error) {
	if err := rowTarget.Validate(); err != nil {
		return SubmitOutcome{}, err
	}
	if feedback != nil && *feedback != "like" && *feedback != "dislike" {
		return SubmitOutcome{}, fmt.Errorf("反馈值非法 %q", *feedback)
	}
	return c.submitRowCommand(ctx, target, contracts.CommandSetAssistantFeedback,
		contracts.SetAssistantFeedbackPayload{Target: rowTarget, Feedback: feedback})
}

func (c *SessionCommandController) submitRowCommand(ctx context.Context, target contracts.AttachmentTarget, typ contracts.CommandType, payload any) (SubmitOutcome, error) {
	if c == nil || c.gateway == nil {
		return SubmitOutcome{}, ErrCommandGatewayUnavailable
	}
	if strings.TrimSpace(target.SessionID) == "" {
		return SubmitOutcome{}, fmt.Errorf("行目标缺少 sessionId")
	}
	revision, logEpoch, err := c.rowActionBasis(target)
	if err != nil {
		return SubmitOutcome{}, err
	}
	envelope, err := c.buildRowEnvelope(target, typ, payload, revision, logEpoch)
	if err != nil {
		return SubmitOutcome{}, err
	}
	ack, err := c.gateway.SubmitCommand(ctx, target, envelope)
	if err != nil {
		return SubmitOutcome{Status: SubmitUnknown, SessionID: target.SessionID,
			CommandID: envelope.CommandID, ReasonCode: "transport.error", Message: err.Error()}, nil
	}
	outcome := outcomeForAck(envelope, ack)
	if ack.Result != nil {
		if ack.Result.SessionID != "" {
			outcome.SessionID = ack.Result.SessionID
		}
		outcome.Disposition = ack.Result.Disposition
		outcome.Applied = ack.Result.Applied
		outcome.Response = ack.Result.Response
		outcome.Preview = ack.Result.Preview
	}
	c.notifyNow()
	return outcome, nil
}

// rowActionBasis 读取当前投影的 CAS 水位；没有投影时拒绝动作而不是猜测。
func (c *SessionCommandController) rowActionBasis(target contracts.AttachmentTarget) (int64, string, error) {
	sessionID := strings.TrimSpace(target.SessionID)
	if sessionID == "" {
		return 0, "", fmt.Errorf("行目标缺少 sessionId")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	projection := c.projections[sessionID]
	if projection == nil {
		return 0, "", ErrSessionStateUnavailable
	}
	logEpoch := strings.TrimSpace(projection.State.LogEpoch)
	if logEpoch == "" {
		return 0, "", fmt.Errorf("会话投影缺少 logEpoch，无法安全提交行目标命令")
	}
	return projection.State.Revision, logEpoch, nil
}

func (c *SessionCommandController) buildRowEnvelope(target contracts.AttachmentTarget, typ contracts.CommandType, payload any, revision int64, logEpoch string) (contracts.CommandEnvelope, error) {
	sessionID := strings.TrimSpace(target.SessionID)
	if sessionID == "" {
		return contracts.CommandEnvelope{}, fmt.Errorf("%s 需要 sessionId", typ)
	}
	session := sessionID
	baseRevision := revision
	epoch := logEpoch
	now := c.now()
	return contracts.NewCommandEnvelope(contracts.CommandEnvelopeInput{
		CommandID:    c.newID(),
		ClientID:     c.clientID,
		SessionID:    &session,
		BaseRevision: &baseRevision,
		BaseLogEpoch: &epoch,
		Type:         typ,
		Payload:      payload,
		IssuedAt:     now.UnixMilli(),
	})
}
