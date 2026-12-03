package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
)

// ND29 编排与动态工作流命令/查询的 app 层适配。
//
// 这些命令没有 CAS、不进入 ND15 的输入待对账账本（没有投影结算标记可消费），
// 传输失败只返回 unknown 并保留 commandId；是否重试由调用方决定，绝不自动重放。

// ErrOrchestrationStateUnavailable 表示编排状态查询端口未装配或不可用。
var ErrOrchestrationStateUnavailable = errors.New("编排状态查询不可用")

// SetOrchestration 更新会话编排配置；活动 run 不受影响，下一轮 turn 生效。
func (c *SessionCommandController) SetOrchestration(ctx context.Context, target contracts.AttachmentTarget, payload contracts.SetOrchestrationPayload) (SubmitOutcome, error) {
	if err := payload.Validate(); err != nil {
		return SubmitOutcome{}, err
	}
	return c.submitDirect(ctx, target, contracts.CommandSetOrchestration, payload)
}

// CancelOrchestrationRun 按 runId 取消指定编排 run。
func (c *SessionCommandController) CancelOrchestrationRun(ctx context.Context, target contracts.AttachmentTarget, runID string) (SubmitOutcome, error) {
	payload := contracts.CancelOrchestrationRunPayload{RunID: runID}
	if err := payload.Validate(); err != nil {
		return SubmitOutcome{}, err
	}
	return c.submitDirect(ctx, target, contracts.CommandCancelOrchestrationRun, payload)
}

// ResumeWorkflowRun 恢复可恢复的 dwf run；拒绝 reasonCode 原样返回。
func (c *SessionCommandController) ResumeWorkflowRun(ctx context.Context, target contracts.AttachmentTarget, workID string, name *string) (SubmitOutcome, error) {
	payload := contracts.ResumeWorkflowRunPayload{WorkID: workID, Name: name}
	if err := payload.Validate(); err != nil {
		return SubmitOutcome{}, err
	}
	return c.submitDirect(ctx, target, contracts.CommandResumeWorkflowRun, payload)
}

// StartSavedWorkflow 直接启动已保存工作流。
func (c *SessionCommandController) StartSavedWorkflow(ctx context.Context, target contracts.AttachmentTarget, payload contracts.StartSavedWorkflowPayload) (SubmitOutcome, error) {
	if err := payload.Validate(); err != nil {
		return SubmitOutcome{}, err
	}
	return c.submitDirect(ctx, target, contracts.CommandStartSavedWorkflow, payload)
}

// AmendWorkflowRunSettings 以三态载荷修订一个 run 的设置。
func (c *SessionCommandController) AmendWorkflowRunSettings(ctx context.Context, target contracts.AttachmentTarget, payload contracts.AmendWorkflowRunSettingsPayload) (SubmitOutcome, error) {
	if err := payload.Validate(); err != nil {
		return SubmitOutcome{}, err
	}
	return c.submitDirect(ctx, target, contracts.CommandAmendWorkflowRunSettings, payload)
}

// OrchestrationState 查询会话编排配置与最近 run；成功结果按 session 缓存。
func (c *SessionCommandController) OrchestrationState(ctx context.Context, target contracts.AttachmentTarget, limit *int) (contracts.OrchestrationStateResult, error) {
	if c == nil || c.queries == nil {
		return contracts.OrchestrationStateResult{}, ErrOrchestrationStateUnavailable
	}
	sessionID := strings.TrimSpace(target.SessionID)
	params := contracts.OrchestrationStateParams{SessionID: sessionID, Limit: limit}
	if err := params.Validate(); err != nil {
		return contracts.OrchestrationStateResult{}, err
	}
	result, err := c.queries.OrchestrationState(ctx, target, params)
	if err != nil {
		// 查询失败不能继续把旧配置当权威。
		c.mu.Lock()
		delete(c.orchestrationStates, sessionID)
		c.mu.Unlock()
		var serviceErr *contracts.BridgeError
		if errors.As(err, &serviceErr) && serviceErr.Code == contracts.ProtocolErrorMethodNotFound {
			return contracts.OrchestrationStateResult{}, ErrOrchestrationStateUnavailable
		}
		return contracts.OrchestrationStateResult{}, err
	}
	c.mu.Lock()
	c.orchestrationStates[sessionID] = result
	c.mu.Unlock()
	return result, nil
}

// CachedOrchestrationState 返回最近一次成功查询；不触发网络。
func (c *SessionCommandController) CachedOrchestrationState(sessionID string) (contracts.OrchestrationStateResult, bool) {
	if c == nil || strings.TrimSpace(sessionID) == "" {
		return contracts.OrchestrationStateResult{}, false
	}
	c.mu.Lock()
	result, ok := c.orchestrationStates[sessionID]
	c.mu.Unlock()
	if !ok {
		return contracts.OrchestrationStateResult{}, false
	}
	return contracts.CloneOrchestrationStateResult(result), true
}

// ActiveOrchestrationRunCount 返回缓存中的活动编排 run 数；未查询过时为 0。
func (c *SessionCommandController) ActiveOrchestrationRunCount(sessionID string) int {
	result, ok := c.CachedOrchestrationState(sessionID)
	if !ok {
		return 0
	}
	count := 0
	for _, run := range result.Runs {
		if run.Active {
			count++
		}
	}
	return count
}

// WorkflowRuns 返回 workflowRuns 只读深拷贝；nil 表示旧 CLI 未携带该键。
func (c *SessionCommandController) WorkflowRuns(sessionID string) *contracts.WorkflowRunsState {
	projection := c.projectionOf(sessionID)
	if projection == nil {
		return nil
	}
	return contracts.CloneWorkflowRunsState(projection.WorkflowRuns)
}

// submitDirect 构造并提交一条非输入型会话命令。
func (c *SessionCommandController) submitDirect(ctx context.Context, target contracts.AttachmentTarget, typ contracts.CommandType, payload any) (SubmitOutcome, error) {
	if c == nil || c.gateway == nil {
		return SubmitOutcome{}, ErrCommandGatewayUnavailable
	}
	sessionID := strings.TrimSpace(target.SessionID)
	if sessionID == "" {
		return SubmitOutcome{}, fmt.Errorf("%s 需要 sessionId", typ)
	}
	target.SessionID = sessionID
	envelope, err := c.buildEnvelope(target, typ, payload, nil, nil)
	if err != nil {
		return SubmitOutcome{}, err
	}
	ack, err := c.gateway.SubmitCommand(ctx, target, envelope)
	if err != nil {
		return SubmitOutcome{
			Status:     SubmitUnknown,
			SessionID:  sessionID,
			CommandID:  envelope.CommandID,
			ReasonCode: "transport.error",
			Message:    err.Error(),
		}, nil
	}
	return outcomeForAck(envelope, ack), nil
}
