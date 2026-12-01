package app

import "zcode-native/internal/contracts"

// 本文件是 AttachmentController 的 scope 生命周期：Root→session 提升、
// 跨 workspace 转移、runtime 换代失效、唤醒与关闭。

// Promote 在 Root 草稿提升为真实会话后移动附件，并重试等待中的上传。
func (c *AttachmentController) Promote(from, to contracts.DraftScope) bool {
	return c.transferScope(from, to)
}

// Transfer 在跨 workspace 转移后移动附件。
func (c *AttachmentController) Transfer(from, to contracts.DraftScope) bool {
	return c.transferScope(from, to)
}

func (c *AttachmentController) transferScope(from, to contracts.DraftScope) bool {
	if c == nil || from.Validate() != nil || to.Validate() != nil || from.Key() == to.Key() {
		return false
	}
	fromKey, toKey := from.Key(), to.Key()
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	items := c.scopes[fromKey]
	if len(items) == 0 {
		c.mu.Unlock()
		return false
	}
	delete(c.scopes, fromKey)
	for index := range items {
		oldKey := itemKey(fromKey, items[index].ID)
		newKey := itemKey(toKey, items[index].ID)
		if data, ok := c.inline[oldKey]; ok {
			c.inline[newKey] = data
			delete(c.inline, oldKey)
		}
		items[index].Status = AttachmentStatusWaitingSession
		if items[index].LocalZeroCopy || items[index].ReferenceOwnership == AttachmentOwnershipSession {
			items[index].Status = AttachmentStatusReady
		}
	}
	c.scopes[toKey] = append(c.scopes[toKey], items...)
	target := targetFromScope(to)
	c.targets[toKey] = target
	delete(c.targets, fromKey)
	if target.SessionReady() {
		for _, item := range items {
			if item.ReferenceOwnership == AttachmentOwnershipComposer && item.Status == AttachmentStatusWaitingSession {
				c.queue = append(c.queue, attachmentQueueEntry{scopeKey: toKey, id: item.ID})
			}
		}
	}
	c.pumpLocked()
	c.mu.Unlock()
	c.fireNotify()
	return true
}

// RuntimeUnavailable 作废 composer 自有的在途上传，降回 waitingSession。
func (c *AttachmentController) RuntimeUnavailable() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	changed := false
	for key, items := range c.scopes {
		for index := range items {
			item := &items[index]
			if item.ReferenceOwnership != AttachmentOwnershipComposer ||
				item.LocalZeroCopy || item.Status == AttachmentStatusFailed {
				continue
			}
			itemKey := itemKey(key, item.ID)
			if cancel := c.inflight[itemKey]; cancel != nil {
				cancel()
				delete(c.inflight, itemKey)
			}
			item.Progress = 0
			item.Ref = nil
			item.Staged = false
			item.Adopted = false
			item.ShowComplete = false
			if item.RuntimeRebuildRetryCount >= attachmentRuntimeRetryLimit {
				item.Status = AttachmentStatusFailed
				item.ErrorKind = AttachmentErrorRuntimeRestarted
				item.Error = "运行时已重启，附件重传次数用尽"
			} else {
				item.Status = AttachmentStatusWaitingSession
				item.ErrorKind = AttachmentErrorRuntimeRestarted
				item.Error = "运行时已重启，等待会话恢复后重传"
				item.RuntimeRebuildRetryCount++
			}
			changed = true
		}
		c.scopes[key] = items
	}
	c.queue = nil
	c.mu.Unlock()
	if changed {
		c.fireNotify()
	}
}

// Wake 在会话可用后把 waitingSession 附件重新入队。
func (c *AttachmentController) Wake() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	for key, items := range c.scopes {
		for index := range items {
			if items[index].ReferenceOwnership != AttachmentOwnershipComposer ||
				items[index].Status != AttachmentStatusWaitingSession {
				continue
			}
			items[index].Status = AttachmentStatusQueued
			c.queue = append(c.queue, attachmentQueueEntry{scopeKey: key, id: items[index].ID})
		}
		c.scopes[key] = items
	}
	c.pumpLocked()
	c.mu.Unlock()
	c.fireNotify()
}

// Close 取消所有在途操作并标记关闭；退出前调用。
func (c *AttachmentController) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	for key, cancel := range c.inflight {
		cancel()
		delete(c.inflight, key)
	}
	for key, timer := range c.retryTimers {
		timer.Stop()
		delete(c.retryTimers, key)
	}
	c.queue = nil
	c.mu.Unlock()
	c.cancel()
}

func (c *AttachmentController) fireNotify() {
	c.mu.Lock()
	notify := c.notify
	c.mu.Unlock()
	if notify != nil {
		notify()
	}
}

func targetFromScope(scope contracts.DraftScope) contracts.AttachmentTarget {
	return contracts.AttachmentTarget{
		WorkspacePath:     scope.WorkspacePath,
		WorkspaceIdentity: scope.WorkspaceIdentity,
		RemoteSessionID:   scope.RemoteSessionID,
		SessionID:         scope.SessionID,
	}
}

func filterQueue(queue []attachmentQueueEntry, scopeKey string, ids map[string]struct{}) []attachmentQueueEntry {
	filtered := make([]attachmentQueueEntry, 0, len(queue))
	for _, entry := range queue {
		if entry.scopeKey != scopeKey {
			filtered = append(filtered, entry)
			continue
		}
		if len(ids) == 0 {
			continue
		}
		if _, remove := ids[entry.id]; remove {
			continue
		}
		filtered = append(filtered, entry)
	}
	return filtered
}

func itemKey(scopeKey, id string) string { return scopeKey + "\x00" + id }
