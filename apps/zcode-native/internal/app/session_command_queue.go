package app

import (
	"context"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
)

// ND15 队列命令组：delete/edit/reorder/sendQueuedNow/setAutoDrain/setFollowupMode。
// 全部只调用既有 V4 命令；不在本地接纳 accepted 输入、不修改权威队列。

// DeleteQueueItem 删除队列项；未命中由服务端回 noop。
func (c *SessionCommandController) DeleteQueueItem(ctx context.Context, target contracts.AttachmentTarget, queueItemID string) (SubmitOutcome, error) {
	if strings.TrimSpace(queueItemID) == "" {
		return SubmitOutcome{}, fmt.Errorf("队列项 id 不能为空")
	}
	return c.submitQueueCommand(ctx, target, contracts.CommandDeleteQueueItem, contracts.DeleteQueueItemPayload{QueueItemID: queueItemID})
}

// EditQueueItem 原地编辑队列项。
func (c *SessionCommandController) EditQueueItem(ctx context.Context, target contracts.AttachmentTarget, queueItemID, newText string) (SubmitOutcome, error) {
	if strings.TrimSpace(queueItemID) == "" || strings.TrimSpace(newText) == "" {
		return SubmitOutcome{}, fmt.Errorf("队列编辑需要 id 与非空正文")
	}
	return c.submitQueueCommand(ctx, target, contracts.CommandEditQueueItem, contracts.EditQueueItemPayload{QueueItemID: queueItemID, NewText: newText})
}

// MoveQueueItem 重排队列项；beforeQueueItemID 为 nil 表示移到队尾。
func (c *SessionCommandController) MoveQueueItem(ctx context.Context, target contracts.AttachmentTarget, queueItemID string, beforeQueueItemID *string) (SubmitOutcome, error) {
	if strings.TrimSpace(queueItemID) == "" {
		return SubmitOutcome{}, fmt.Errorf("队列项 id 不能为空")
	}
	if beforeQueueItemID != nil {
		if strings.TrimSpace(*beforeQueueItemID) == "" {
			return SubmitOutcome{}, fmt.Errorf("重排目标不能为空")
		}
		if *beforeQueueItemID == queueItemID {
			return SubmitOutcome{}, fmt.Errorf("不能移动到自身之前")
		}
	}
	return c.submitQueueCommand(ctx, target, contracts.CommandReorderQueueItem, contracts.ReorderQueueItemPayload{
		QueueItemID: queueItemID, BeforeQueueItemID: beforeQueueItemID,
	})
}

// SendQueuedNow 立即发送队列项；reserve/stop/promote 由 CLI 裁决。
func (c *SessionCommandController) SendQueuedNow(ctx context.Context, target contracts.AttachmentTarget, queueItemID string) (SubmitOutcome, error) {
	if strings.TrimSpace(queueItemID) == "" {
		return SubmitOutcome{}, fmt.Errorf("队列项 id 不能为空")
	}
	return c.submitQueueCommand(ctx, target, contracts.CommandSendQueuedNow, contracts.SendQueuedNowPayload{QueueItemID: queueItemID})
}

// ResumeQueue 恢复暂停队列；已开启或空队列不发起命令。
func (c *SessionCommandController) ResumeQueue(ctx context.Context, target contracts.AttachmentTarget) (SubmitOutcome, error) {
	state, ok := c.requireSessionState(target)
	if !ok {
		return SubmitOutcome{}, ErrSessionStateUnavailable
	}
	if state.Queue.AutoDrain || len(state.Queue.Items) == 0 {
		return SubmitOutcome{Status: SubmitNoop, SessionID: target.SessionID, ReasonCode: "queue.autoDrainAlreadyActive"}, nil
	}
	return c.submitQueueCommand(ctx, target, contracts.CommandSetAutoDrain, contracts.SetAutoDrainPayload{AutoDrain: true})
}

// SetFollowupMode 设置会话后续输入默认投递方式。
func (c *SessionCommandController) SetFollowupMode(ctx context.Context, target contracts.AttachmentTarget, mode contracts.FollowupMode) (SubmitOutcome, error) {
	if !contracts.IsValidFollowupMode(mode) {
		return SubmitOutcome{}, fmt.Errorf("非法 followup 模式 %q", mode)
	}
	if outcome, blocked := c.blockedByAvailability(target, "setFollowupMode"); blocked {
		return outcome, nil
	}
	return c.submitQueueCommand(ctx, target, contracts.CommandSetFollowupMode, contracts.SetFollowupModePayload{Mode: string(mode)})
}

func (c *SessionCommandController) requireSessionState(target contracts.AttachmentTarget) (contracts.SessionCommandState, bool) {
	if c == nil || strings.TrimSpace(target.SessionID) == "" {
		return contracts.SessionCommandState{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	state, ok := c.states[target.SessionID]
	return state, ok
}

func (c *SessionCommandController) submitQueueCommand(ctx context.Context, target contracts.AttachmentTarget, typ contracts.CommandType, payload any) (SubmitOutcome, error) {
	if c == nil || c.gateway == nil {
		return SubmitOutcome{}, ErrCommandGatewayUnavailable
	}
	state, ok := c.requireSessionState(target)
	if !ok {
		return SubmitOutcome{}, ErrSessionStateUnavailable
	}
	scope, err := commandScope(target)
	if err != nil {
		return SubmitOutcome{}, err
	}
	revision := state.Revision
	envelope, err := c.buildEnvelope(target, typ, payload, &revision, nil)
	if err != nil {
		return SubmitOutcome{}, err
	}
	ack, callErr := c.gateway.SubmitCommand(ctx, target, envelope)
	if callErr != nil {
		outcome := SubmitOutcome{Status: SubmitUnknown, SessionID: target.SessionID, CommandID: envelope.CommandID, ReasonCode: "transport.error", Message: callErr.Error()}
		c.remember(scope, outcome)
		c.fireNotify()
		return outcome, nil
	}
	outcome := outcomeForAck(envelope, ack)
	c.learnRevision(target.SessionID, ack.RevisionAtDecision)
	c.remember(scope, outcome)
	c.fireNotify()
	return outcome, nil
}

// learnRevision 用 ACK 的 revisionAtDecision 收敛本地 CAS 基线；只增不减。
func (c *SessionCommandController) learnRevision(sessionID string, revision int64) {
	if c == nil || sessionID == "" || revision <= 0 {
		return
	}
	c.mu.Lock()
	state, ok := c.states[sessionID]
	if ok && revision > state.Revision {
		state.Revision = revision
		c.states[sessionID] = state
	}
	c.mu.Unlock()
}
