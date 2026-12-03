package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
)

// ND15 提交执行：create/send 两段式、信封构造与 ACK 结论映射。

// CreateSession 显式创建一个空会话；创建成功不等于首发成功，调用方仍保留输入。
func (c *SessionCommandController) CreateSession(ctx context.Context, target contracts.AttachmentTarget, intent *contracts.SubmissionIntent) (SubmitOutcome, error) {
	if c == nil || c.gateway == nil {
		return SubmitOutcome{}, ErrCommandGatewayUnavailable
	}
	if strings.TrimSpace(target.SessionID) != "" {
		return SubmitOutcome{}, fmt.Errorf("创建会话时 sessionId 必须为空")
	}
	scope, err := commandScope(target)
	if err != nil {
		return SubmitOutcome{}, err
	}
	var config *contracts.CreateSessionConfig
	if intent != nil {
		if err := intent.Validate(); err != nil {
			return SubmitOutcome{}, err
		}
		planEnabled := intent.PlanEnabled
		config = &contracts.CreateSessionConfig{
			ModelSelection: &intent.ModelSelection,
			Mode:           intent.Mode,
			PlanEnabled:    &planEnabled,
			Orchestration:  intent.Orchestration,
		}
	}
	envelope, err := c.buildEnvelope(target, contracts.CommandCreateSession, contracts.CreateSessionPayload{
		WorkspaceID:            scope,
		Config:                 config,
		DynamicWorkflowEnabled: intent != nil && intent.DynamicWorkflowEnabled,
	}, nil, nil)
	if err != nil {
		return SubmitOutcome{}, err
	}
	c.recordPending(envelope, target)
	ack, callErr := c.gateway.SubmitCommand(ctx, target, envelope)
	if callErr != nil {
		outcome := SubmitOutcome{Status: SubmitUnknown, CommandID: envelope.CommandID, ReasonCode: "transport.error", Message: callErr.Error()}
		c.remember(scope, outcome)
		c.persist()
		c.fireNotify()
		return outcome, nil
	}
	outcome := c.applyAck(target, envelope, ack, nil)
	if outcome.Status == SubmitAccepted {
		outcome.Status = SubmitUnknown
		outcome.ReasonCode = "proto.invalidAck"
		outcome.Message = "createSession ACK 缺少 sessionId"
	}
	if outcome.Status == SubmitCreated {
		c.bindCreatedSession(outcome, ack)
	}
	c.remember(scope, outcome)
	c.notifyNow()
	return outcome, nil
}

func (c *SessionCommandController) submitNewSession(ctx context.Context, scope string, req SubmitRequest) SubmitOutcome {
	planEnabled := req.Intent.PlanEnabled
	selection := req.Intent.ModelSelection
	config := &contracts.CreateSessionConfig{
		ModelSelection: &selection,
		Mode:           req.Intent.Mode,
		PlanEnabled:    &planEnabled,
		Orchestration:  req.Intent.Orchestration,
	}
	withFirstInput := len(req.Attachments) == 0
	createPayload := contracts.CreateSessionPayload{
		WorkspaceID:            scope,
		Config:                 config,
		DynamicWorkflowEnabled: req.Intent.DynamicWorkflowEnabled,
	}
	if withFirstInput {
		createPayload.FirstInput = &contracts.CreateSessionFirstInput{
			Text:           req.Text,
			ModelSelection: &selection,
			Mode:           req.Intent.Mode,
			PlanEnabled:    &planEnabled,
		}
	}
	createEnvelope, err := c.buildEnvelope(req.Target, contracts.CommandCreateSession, createPayload, nil, nil)
	if err != nil {
		return SubmitOutcome{Status: SubmitUnknown, ReasonCode: "proto.invalidPayload", Message: err.Error()}
	}
	c.recordPending(createEnvelope, req.Target)
	ack, err := c.gateway.SubmitCommand(ctx, req.Target, createEnvelope)
	if err != nil {
		outcome := SubmitOutcome{Status: SubmitUnknown, CommandID: createEnvelope.CommandID, ReasonCode: "transport.error", Message: err.Error()}
		c.remember(scope, outcome)
		c.persist()
		c.fireNotify()
		return outcome
	}
	outcome := c.applyAck(req.Target, createEnvelope, ack, nil)
	if outcome.Status == SubmitAccepted {
		// accepted 但没有 createSession result/sessionId：不能把未知创建当成首发成功。
		outcome.Status = SubmitUnknown
		outcome.ReasonCode = "proto.invalidAck"
		outcome.Message = "createSession ACK 缺少 sessionId"
	}
	if outcome.Status != SubmitCreated || !withFirstInput {
		if outcome.Status == SubmitCreated {
			c.bindCreatedSession(outcome, ack)
			outcome = c.submitCreatedSessionSend(ctx, scope, req, outcome)
		}
		c.remember(scope, outcome)
		c.notifyNow()
		return outcome
	}
	c.bindCreatedSession(outcome, ack)
	c.remember(scope, outcome)
	c.notifyNow()
	return outcome
}

func (c *SessionCommandController) submitCreatedSessionSend(ctx context.Context, scope string, req SubmitRequest, created SubmitOutcome) SubmitOutcome {
	selection := req.Intent.ModelSelection
	planEnabled := req.Intent.PlanEnabled
	payload := contracts.SendTextPayload{
		Text:               req.Text,
		Attachments:        req.Attachments,
		ModelSelection:     &selection,
		Mode:               req.Intent.Mode,
		PlanEnabled:        &planEnabled,
		OrchestrationInput: req.OrchestrationInput,
	}
	target := req.Target
	target.SessionID = created.SessionID
	envelope, err := c.buildEnvelope(target, contracts.CommandSendText, payload, nil, nil)
	if err != nil {
		return SubmitOutcome{Status: SubmitUnknown, SessionID: created.SessionID, ReasonCode: "proto.invalidPayload", Message: err.Error()}
	}
	c.recordPending(envelope, target)
	ack, err := c.gateway.SubmitCommand(ctx, target, envelope)
	if err != nil {
		return SubmitOutcome{Status: SubmitUnknown, SessionID: created.SessionID, CommandID: envelope.CommandID, ReasonCode: "transport.error", Message: err.Error()}
	}
	return c.applyAck(target, envelope, ack, nil)
}

func (c *SessionCommandController) submitSendText(ctx context.Context, scope string, req SubmitRequest, delivery contracts.Delivery) SubmitOutcome {
	payload := contracts.SendTextPayload{
		Text:               req.Text,
		Attachments:        req.Attachments,
		ModelSelection:     &req.Intent.ModelSelection,
		Mode:               req.Intent.Mode,
		PlanEnabled:        planBool(req.Intent.PlanEnabled),
		OrchestrationInput: req.OrchestrationInput,
	}
	if len(req.ContextRefs) > 0 {
		payload.ContextRefs = append([]contracts.SharedContextRef(nil), req.ContextRefs...)
	}
	if req.RequestedDelivery != "" {
		payload.RequestedDelivery = req.RequestedDelivery
	}
	if req.HeldQueue != nil {
		payload.HeldQueueDisposition = req.HeldQueue.Disposition
		payload.ExpectedHeldQueueItemIDs = append([]string(nil), req.HeldQueue.ExpectedQueueItemIDs...)
	}
	envelope, err := c.buildEnvelope(req.Target, contracts.CommandSendText, payload, nil, nil)
	if err != nil {
		return SubmitOutcome{Status: SubmitUnknown, SessionID: req.Target.SessionID, ReasonCode: "proto.invalidPayload", Message: err.Error()}
	}
	c.recordPending(envelope, req.Target)
	ack, err := c.gateway.SubmitCommand(ctx, req.Target, envelope)
	if err != nil {
		outcome := SubmitOutcome{Status: SubmitUnknown, SessionID: req.Target.SessionID, CommandID: envelope.CommandID, ReasonCode: "transport.error", Message: err.Error()}
		c.remember(scope, outcome)
		c.persist()
		c.fireNotify()
		return outcome
	}
	outcome := c.applyAck(req.Target, envelope, ack, nil)
	if outcome.Status == SubmitAccepted && outcome.Delivery == "" {
		outcome.Delivery = delivery
	}
	c.remember(scope, outcome)
	c.notifyNow()
	return outcome
}

// buildEnvelope 生成新 commandId 并校验信封；baseRevision 为 nil 时表示非 CAS。
func (c *SessionCommandController) buildEnvelope(target contracts.AttachmentTarget, typ contracts.CommandType, payload any, baseRevision *int64, payloadOverride []byte) (contracts.CommandEnvelope, error) {
	sessionID := strings.TrimSpace(target.SessionID)
	var session *string
	if sessionID != "" {
		session = &sessionID
	}
	now := c.now()
	input := contracts.CommandEnvelopeInput{
		CommandID:    c.newID(),
		ClientID:     c.clientID,
		SessionID:    session,
		BaseRevision: baseRevision,
		Type:         typ,
		Payload:      payload,
		IssuedAt:     now.UnixMilli(),
	}
	if len(payloadOverride) > 0 {
		input.Payload = payloadOverride
	}
	return contracts.NewCommandEnvelope(input)
}

func (c *SessionCommandController) bindCreatedSession(outcome SubmitOutcome, ack contracts.CommandAck) {
	if outcome.SessionID == "" {
		return
	}
	c.mu.Lock()
	if _, ok := c.states[outcome.SessionID]; !ok {
		c.states[outcome.SessionID] = contracts.SessionCommandState{
			SessionID: outcome.SessionID,
			Revision:  ack.RevisionAtDecision,
		}
	}
	c.mu.Unlock()
}

// applyAck 更新账本并生成结论；create 被接纳时把条目重映射到新 session。
func (c *SessionCommandController) applyAck(target contracts.AttachmentTarget, envelope contracts.CommandEnvelope, ack contracts.CommandAck, outcomeQueue []string) SubmitOutcome {
	c.mu.Lock()
	key := pendingKey(target.WorkspacePath, target.WorkspaceIdentity, target.RemoteSessionID, envelope.SessionID, envelope.CommandID)
	entry, ok := c.pending[key]
	if ok {
		settle, remapped := entry.ApplyAck(ack)
		if remapped {
			delete(c.pending, key)
			entry.CommandID = envelope.CommandID
			c.pending[pendingKey(entry.WorkspacePath, entry.WorkspaceIdentity, entry.RemoteSessionID, entry.SessionID, entry.CommandID)] = entry
		}
		if settle {
			delete(c.pending, key)
			if remapped {
				delete(c.pending, pendingKey(entry.WorkspacePath, entry.WorkspaceIdentity, entry.RemoteSessionID, entry.SessionID, entry.CommandID))
			}
		}
	}
	c.mu.Unlock()
	outcome := outcomeForAck(envelope, ack)
	if outcome.Status == SubmitConfirmationRequired {
		outcome.QueueItemIDs = append([]string(nil), outcomeQueue...)
	}
	c.persist()
	c.fireNotify()
	return outcome
}

func outcomeForAck(envelope contracts.CommandEnvelope, ack contracts.CommandAck) SubmitOutcome {
	outcome := SubmitOutcome{
		CommandID:  envelope.CommandID,
		ReasonCode: ack.ReasonCode,
		Message:    ack.Message,
	}
	if envelope.SessionID != nil {
		outcome.SessionID = *envelope.SessionID
	}
	switch ack.Status {
	case contracts.AckAccepted, contracts.AckDuplicate:
		if ack.Result != nil && (ack.Result.Type == "createSession" ||
			ack.Result.Type == "createSelectionSideSession") {
			outcome.Status = SubmitCreated
			outcome.SessionID = ack.Result.SessionID
		} else {
			outcome.Status = SubmitAccepted
		}
	case contracts.AckRejected:
		outcome.Status = SubmitRejected
	case contracts.AckStale:
		outcome.Status = SubmitStale
	case contracts.AckNoop:
		outcome.Status = SubmitNoop
	default:
		outcome.Status = SubmitFailed
	}
	if ack.Result != nil {
		if delivery := ack.Result.InputDelivery(); delivery != "" {
			outcome.Delivery = delivery
		}
		if ack.Result.Disposition != "" {
			outcome.Disposition = ack.Result.Disposition
		}
		outcome.RunID = ack.Result.RunID
		outcome.ToolCallID = ack.Result.ToolCallID
		outcome.SupersededRunID = ack.Result.SupersededRunID
	}
	if ack.NeedsHeldQueueConfirmation() {
		outcome.Status = SubmitConfirmationRequired
	}
	if ack.Status == contracts.AckFailed && ack.ReasonCode == contracts.ReasonInputDiscardedOnRestart {
		if ack.Result == nil || ack.Result.Type != "inputDisposition" ||
			(ack.Result.Delivery != contracts.DeliveryQueue && ack.Result.Delivery != contracts.DeliveryGuide) {
			outcome.Recovery = true
		}
	}
	return outcome
}

func heldQueueReason(err error) string {
	switch {
	case errors.Is(err, contracts.ErrHeldQueueConfirmationStale):
		return contracts.ReasonHeldQueueConfirmationStale
	case errors.Is(err, contracts.ErrHeldQueueConfirmationRequired):
		return contracts.ReasonHeldQueueDispositionRequired
	default:
		return "heldQueue.invalid"
	}
}

func planBool(value bool) *bool { return &value }
