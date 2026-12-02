package app

import (
	"context"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
)

// ND20 目标/运行配置/协作模式/后台取消命令。
//
// 目标发送是输入型命令，进入待对账账本；配置与取消类命令不进入账本，
// 只按 ACK 收敛本地 revision 与最近结论。

// SendGoal 发送 /goal 目标；模型/模式/Plan 随本次提交冻结。
func (c *SessionCommandController) SendGoal(ctx context.Context, target contracts.AttachmentTarget, objective, displayText string, intent contracts.SubmissionIntent, decision *contracts.HeldQueueDecision) (SubmitOutcome, error) {
	if c == nil || c.gateway == nil {
		return SubmitOutcome{}, ErrCommandGatewayUnavailable
	}
	if strings.TrimSpace(objective) == "" {
		return SubmitOutcome{}, fmt.Errorf("目标内容不能为空")
	}
	if err := intent.ModelSelection.Validate(); err != nil {
		return SubmitOutcome{}, err
	}
	if decision != nil {
		if err := decision.ValidateShape(); err != nil {
			return SubmitOutcome{}, err
		}
	}
	state, ok := c.requireSessionState(target)
	if !ok {
		return SubmitOutcome{}, ErrSessionStateUnavailable
	}
	scope, err := commandScope(target)
	if err != nil {
		return SubmitOutcome{}, err
	}
	if err := contracts.ValidateHeldQueue(state.Routing, state.Queue.Items, decision); err != nil {
		outcome := SubmitOutcome{
			Status:       SubmitConfirmationRequired,
			SessionID:    target.SessionID,
			ReasonCode:   heldQueueReason(err),
			Message:      err.Error(),
			QueueItemIDs: state.Queue.QueueItemIDs(),
		}
		c.remember(scope, outcome)
		c.fireNotify()
		return outcome, nil
	}
	if state.Routing == contracts.RoutingReject {
		return SubmitOutcome{}, contracts.ErrInputRejected
	}
	planEnabled := intent.PlanEnabled
	payload := contracts.SendGoalPayload{
		Text:           objective,
		DisplayText:    strings.TrimSpace(displayText),
		ModelSelection: &intent.ModelSelection,
		Mode:           intent.Mode,
		PlanEnabled:    &planEnabled,
	}
	if decision != nil {
		payload.HeldQueueDisposition = decision.Disposition
		payload.ExpectedHeldQueueItemIDs = append([]string(nil), decision.ExpectedQueueItemIDs...)
	}
	envelope, err := c.buildEnvelope(target, contracts.CommandSendGoal, payload, nil, nil)
	if err != nil {
		return SubmitOutcome{Status: SubmitUnknown, SessionID: target.SessionID, ReasonCode: "proto.invalidPayload", Message: err.Error()}, nil
	}
	c.recordPending(envelope, target)
	ack, callErr := c.gateway.SubmitCommand(ctx, target, envelope)
	if callErr != nil {
		outcome := SubmitOutcome{Status: SubmitUnknown, SessionID: target.SessionID, CommandID: envelope.CommandID, ReasonCode: "transport.error", Message: callErr.Error()}
		c.remember(scope, outcome)
		c.fireNotify()
		return outcome, nil
	}
	outcome := c.applyAck(target, envelope, ack, nil)
	c.remember(scope, outcome)
	c.notifyNow()
	return outcome, nil
}

// Stop 停止当前前台执行；expectedForegroundExecutionId 来自投影 activeWorks。
func (c *SessionCommandController) Stop(ctx context.Context, target contracts.AttachmentTarget) (SubmitOutcome, error) {
	state, ok := c.requireSessionState(target)
	if !ok {
		return SubmitOutcome{}, ErrSessionStateUnavailable
	}
	if !state.CanStop {
		return SubmitOutcome{Status: SubmitNoop, SessionID: target.SessionID, ReasonCode: "session.noActiveExecution"}, nil
	}
	payload := contracts.StopPayload{ExpectedForegroundExecutionID: c.ForegroundExecutionID(target.SessionID)}
	return c.submitControl(ctx, target, contracts.CommandStop, payload, false)
}

// PauseGoal 暂停目标；受 availability.pauseGoal 约束。
func (c *SessionCommandController) PauseGoal(ctx context.Context, target contracts.AttachmentTarget) (SubmitOutcome, error) {
	if outcome, blocked := c.blockedByAvailability(target, "pauseGoal"); blocked {
		return outcome, nil
	}
	return c.submitControl(ctx, target, contracts.CommandPauseGoal, contracts.EmptyPayload{}, true)
}

// ResumeGoal 恢复目标；受 availability.resumeGoal 约束。
func (c *SessionCommandController) ResumeGoal(ctx context.Context, target contracts.AttachmentTarget) (SubmitOutcome, error) {
	if outcome, blocked := c.blockedByAvailability(target, "resumeGoal"); blocked {
		return outcome, nil
	}
	return c.submitControl(ctx, target, contracts.CommandResumeGoal, contracts.EmptyPayload{}, true)
}

// SwitchModelConfig 切换会话运行配置；不影响草稿中的下一次提交意图。
func (c *SessionCommandController) SwitchModelConfig(ctx context.Context, target contracts.AttachmentTarget, provider, model, thought string) (SubmitOutcome, error) {
	payload := contracts.SwitchModelConfigPayload{
		Provider: strings.TrimSpace(provider), Model: strings.TrimSpace(model), Thought: strings.TrimSpace(thought),
	}
	if err := payload.Validate(); err != nil {
		return SubmitOutcome{}, err
	}
	if outcome, blocked := c.blockedByAvailability(target, "switchModelConfig"); blocked {
		return outcome, nil
	}
	return c.submitControl(ctx, target, contracts.CommandSwitchModelConfig, payload, true)
}

// SwitchCollaborationMode 切换 agent 协作模式。
func (c *SessionCommandController) SwitchCollaborationMode(ctx context.Context, target contracts.AttachmentTarget, mode string) (SubmitOutcome, error) {
	payload := contracts.SwitchCollaborationModePayload{Mode: strings.TrimSpace(mode)}
	if err := payload.Validate(); err != nil {
		return SubmitOutcome{}, err
	}
	return c.submitControl(ctx, target, contracts.CommandSwitchCollaborationMode, payload, true)
}

// CancelBackgroundWork 取消后台 work；子代理 workId 优先取精确匹配的 background work。
func (c *SessionCommandController) CancelBackgroundWork(ctx context.Context, target contracts.AttachmentTarget, workID string) (SubmitOutcome, error) {
	payload := contracts.CancelBackgroundWorkPayload{WorkID: strings.TrimSpace(workID)}
	if err := payload.Validate(); err != nil {
		return SubmitOutcome{}, err
	}
	return c.submitControl(ctx, target, contracts.CommandCancelBackgroundWork, payload, false)
}

// blockedByAvailability 在投影明确拒绝时本地短路，避免无意义命令。
func (c *SessionCommandController) blockedByAvailability(target contracts.AttachmentTarget, action string) (SubmitOutcome, bool) {
	projection := c.projectionOf(target.SessionID)
	if projection == nil {
		return SubmitOutcome{}, false
	}
	availability := projection.Availability
	if availability.Allows(action) {
		return SubmitOutcome{}, false
	}
	reason := availabilityReason(availability, action)
	return SubmitOutcome{
		Status: SubmitRejected, SessionID: target.SessionID,
		ReasonCode: reason, Message: "当前会话状态不允许该操作",
	}, true
}

func availabilityReason(availability contracts.Availability, action string) string {
	var item contracts.ActionAvailability
	switch action {
	case "pauseGoal":
		item = availability.PauseGoal
	case "resumeGoal":
		item = availability.ResumeGoal
	case "switchModelConfig":
		item = availability.SwitchModelConfig
	case "setFollowupMode":
		item = availability.SetFollowupMode
	}
	if strings.TrimSpace(item.ReasonCode) != "" {
		return item.ReasonCode
	}
	return "guard." + action + "Unavailable"
}

// submitControl 发送非输入型控制命令；CAS 命令带当前 revision。
func (c *SessionCommandController) submitControl(ctx context.Context, target contracts.AttachmentTarget, typ contracts.CommandType, payload any, cas bool) (SubmitOutcome, error) {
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
	var revision *int64
	if cas {
		value := state.Revision
		revision = &value
	}
	envelope, err := c.buildEnvelope(target, typ, payload, revision, nil)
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
