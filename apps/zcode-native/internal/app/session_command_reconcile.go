package app

import (
	"context"

	"zcode-native/internal/contracts"
)

// ND15 待对账：按 commandId 查询、静默收口 unknown、显式重发与恢复条状态。

// LastOutcome 返回该 workspace 最近一次提交结论。
func (c *SessionCommandController) LastOutcome(target contracts.AttachmentTarget) (SubmitOutcome, bool) {
	if c == nil {
		return SubmitOutcome{}, false
	}
	scope, err := commandScope(target)
	if err != nil {
		return SubmitOutcome{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	outcome, ok := c.last[outcomeKey(scope, target.SessionID)]
	return outcome, ok
}

// PendingFor 返回某 session（nil 表示全局 create 桶）的待对账条目。
func (c *SessionCommandController) PendingFor(target contracts.AttachmentTarget, sessionID *string) []contracts.PendingCommand {
	return c.entriesFor(target, sessionID, false)
}

// RecoverableFor 返回某 session 需要用户决策的条目。
func (c *SessionCommandController) RecoverableFor(target contracts.AttachmentTarget, sessionID *string) []contracts.PendingCommand {
	return c.entriesFor(target, sessionID, true)
}

// RecoverableForScope 返回该 workspace 全部需要用户决策的条目。
func (c *SessionCommandController) RecoverableForScope(target contracts.AttachmentTarget) []contracts.PendingCommand {
	c.mu.Lock()
	defer c.mu.Unlock()
	scope := contracts.IdentityKey(target.WorkspaceIdentity, target.WorkspacePath)
	now := c.now()
	list := make([]contracts.PendingCommand, 0)
	for _, entry := range c.pending {
		if entry.Expired(now) || !entry.Recoverable() {
			continue
		}
		if contracts.IdentityKey(entry.WorkspaceIdentity, entry.WorkspacePath) == scope {
			list = append(list, entry)
		}
	}
	return sortPending(list)
}

func (c *SessionCommandController) entriesFor(target contracts.AttachmentTarget, sessionID *string, recoverableOnly bool) []contracts.PendingCommand {
	if c == nil {
		return nil
	}
	scope := contracts.IdentityKey(target.WorkspaceIdentity, target.WorkspacePath)
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	list := make([]contracts.PendingCommand, 0)
	for _, entry := range c.pending {
		if entry.Expired(now) {
			continue
		}
		if contracts.IdentityKey(entry.WorkspaceIdentity, entry.WorkspacePath) != scope {
			continue
		}
		if sessionID == nil {
			if entry.SessionID != nil {
				continue
			}
		} else if entry.SessionID == nil || *entry.SessionID != *sessionID {
			continue
		}
		if recoverableOnly && !entry.Recoverable() {
			continue
		}
		list = append(list, entry)
	}
	return sortPending(list)
}

func sortPending(list []contracts.PendingCommand) []contracts.PendingCommand {
	for left := 1; left < len(list); left++ {
		for index := left; index > 0 && list[index].IssuedAt < list[index-1].IssuedAt; index-- {
			list[index], list[index-1] = list[index-1], list[index]
		}
	}
	return list
}

// Reconcile 查询该 workspace 的全部待对账条目；unknown 静默收口，查询故障保留。
func (c *SessionCommandController) Reconcile(ctx context.Context, target contracts.AttachmentTarget) error {
	if c == nil || c.gateway == nil {
		return ErrCommandGatewayUnavailable
	}
	scope, err := commandScope(target)
	if err != nil {
		return err
	}
	c.mu.Lock()
	now := c.now()
	entries := make([]contracts.PendingCommand, 0, len(c.pending))
	for _, entry := range c.pending {
		if entry.Expired(now) {
			continue
		}
		if contracts.IdentityKey(entry.WorkspaceIdentity, entry.WorkspacePath) == scope {
			entries = append(entries, entry)
		}
	}
	c.mu.Unlock()
	entries = sortPending(entries)
	if len(entries) == 0 {
		return nil
	}
	groups := make(map[string][]contracts.PendingCommand)
	for _, entry := range entries {
		groups[entry.RemoteSessionID] = append(groups[entry.RemoteSessionID], entry)
	}
	for _, group := range groups {
		group = sortPending(group)
		for offset := 0; offset < len(group); offset += contracts.MaxCommandsQueryBatch {
			end := offset + contracts.MaxCommandsQueryBatch
			if end > len(group) {
				end = len(group)
			}
			batch := group[offset:end]
			keys := make([]contracts.CommandKey, 0, len(batch))
			for _, entry := range batch {
				keys = append(keys, entry.Key())
			}
			params := contracts.CommandsQueryParams{Commands: keys}
			if err := params.Validate(); err != nil {
				return err
			}
			result, queryErr := c.gateway.QueryCommands(ctx, queryTargetOf(batch[0]), params)
			if queryErr != nil {
				return queryErr
			}
			for _, item := range result.Results {
				c.applyQueryItem(scope, item)
			}
		}
	}
	c.persist()
	c.fireNotify()
	return nil
}

func (c *SessionCommandController) applyQueryItem(scope string, item contracts.CommandQueryItem) {
	c.mu.Lock()
	var matchKey string
	var entry contracts.PendingCommand
	for key, candidate := range c.pending {
		if candidate.CommandID != item.Key.CommandID {
			continue
		}
		if contracts.IdentityKey(candidate.WorkspaceIdentity, candidate.WorkspacePath) != scope {
			continue
		}
		if !sameSession(candidate.SessionID, item.Key.SessionID) {
			continue
		}
		matchKey, entry = key, candidate
		break
	}
	c.mu.Unlock()
	if matchKey == "" {
		return
	}
	settle, remapped := entry.ApplyQueryItem(item)
	c.mu.Lock()
	delete(c.pending, matchKey)
	if !settle {
		c.pending[pendingKey(entry.WorkspacePath, entry.WorkspaceIdentity, entry.RemoteSessionID, entry.SessionID, entry.CommandID)] = entry
	}
	c.mu.Unlock()
	if remapped || !settle {
		c.learnRecoveredSession(entry)
	}
}

func (c *SessionCommandController) learnRecoveredSession(entry contracts.PendingCommand) {
	if entry.SessionID == nil {
		return
	}
	c.mu.Lock()
	if _, ok := c.states[*entry.SessionID]; !ok {
		c.states[*entry.SessionID] = contracts.SessionCommandState{SessionID: *entry.SessionID}
	}
	c.mu.Unlock()
}

// Resend 是唯一的重放入口：消费恢复条目并用新 commandId 重新提交。
func (c *SessionCommandController) Resend(ctx context.Context, target contracts.AttachmentTarget, commandID string) (SubmitOutcome, bool, error) {
	if c == nil || c.gateway == nil {
		return SubmitOutcome{}, false, ErrCommandGatewayUnavailable
	}
	scope, err := commandScope(target)
	if err != nil {
		return SubmitOutcome{}, false, err
	}
	c.mu.Lock()
	var matchKey string
	var entry contracts.PendingCommand
	for key, candidate := range c.pending {
		if candidate.CommandID != commandID {
			continue
		}
		if contracts.IdentityKey(candidate.WorkspaceIdentity, candidate.WorkspacePath) != scope {
			continue
		}
		matchKey, entry = key, candidate
		break
	}
	if matchKey == "" {
		c.mu.Unlock()
		return SubmitOutcome{}, false, ErrPendingCommandNotFound
	}
	if !entry.Recoverable() || entry.Replay == nil {
		c.mu.Unlock()
		return SubmitOutcome{}, true, ErrPendingCommandNotReplayable
	}
	replay := entry.Replay
	replayTarget := contracts.AttachmentTarget{
		WorkspacePath:     entry.WorkspacePath,
		WorkspaceIdentity: entry.WorkspaceIdentity,
		RemoteSessionID:   entry.RemoteSessionID,
	}
	if entry.SessionID != nil {
		replayTarget.SessionID = *entry.SessionID
	}
	now := c.now()
	envelope, buildErr := contracts.NewCommandEnvelope(contracts.CommandEnvelopeInput{
		CommandID:    c.newID(),
		ClientID:     entry.ClientID,
		SessionID:    entry.SessionID,
		BaseRevision: replay.BaseRevision,
		Type:         replay.Type,
		Payload:      append([]byte(nil), replay.Payload...),
		IssuedAt:     now.UnixMilli(),
	})
	if buildErr != nil {
		c.mu.Unlock()
		return SubmitOutcome{}, true, buildErr
	}
	delete(c.pending, matchKey)
	fresh := contracts.NewPendingCommand(envelope, replayTarget, now, nil)
	c.pending[pendingKey(fresh.WorkspacePath, fresh.WorkspaceIdentity, fresh.RemoteSessionID, fresh.SessionID, fresh.CommandID)] = fresh
	c.mu.Unlock()
	c.persist()

	ack, callErr := c.gateway.SubmitCommand(ctx, replayTarget, envelope)
	if callErr != nil {
		outcome := SubmitOutcome{Status: SubmitUnknown, SessionID: replayTarget.SessionID, CommandID: envelope.CommandID, ReasonCode: "transport.error", Message: callErr.Error()}
		c.remember(scope, outcome)
		c.fireNotify()
		return outcome, true, nil
	}
	outcome := c.applyAck(replayTarget, envelope, ack, nil)
	if outcome.Status == SubmitCreated {
		c.bindCreatedSession(outcome, ack)
	}
	c.remember(scope, outcome)
	c.notifyNow()
	return outcome, true, nil
}

// DismissRecovery 隐藏恢复条但保留账本条目。
func (c *SessionCommandController) DismissRecovery(target contracts.AttachmentTarget, commandID string) bool {
	if c == nil {
		return false
	}
	scope, err := commandScope(target)
	if err != nil {
		return false
	}
	c.mu.Lock()
	changed := false
	for key, entry := range c.pending {
		if entry.CommandID != commandID {
			continue
		}
		if contracts.IdentityKey(entry.WorkspaceIdentity, entry.WorkspacePath) != scope {
			continue
		}
		if !entry.Recoverable() {
			continue
		}
		entry.RecoveryDismissed = true
		c.pending[key] = entry
		changed = true
	}
	c.mu.Unlock()
	if changed {
		c.persist()
		c.fireNotify()
	}
	return changed
}

func queryTargetOf(entry contracts.PendingCommand) contracts.AttachmentTarget {
	return contracts.AttachmentTarget{
		WorkspacePath:     entry.WorkspacePath,
		WorkspaceIdentity: entry.WorkspaceIdentity,
		RemoteSessionID:   entry.RemoteSessionID,
	}
}

func sameSession(left, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}
