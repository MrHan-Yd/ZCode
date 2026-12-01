package app

import "zcode-native/internal/contracts"

// 本文件是 AttachmentController 的 scope 内操作：移除/清空、重试、发送门禁、
// 发送后 adopt 与会话已接管附件的恢复。所有写入仍回到控制器唯一锁。

// Remove 移除单项附件并取消其上传。
func (c *AttachmentController) Remove(scope contracts.DraftScope, id string) bool {
	return c.Clear(scope, []string{id})
}

// Clear 移除指定附件；ids 为空表示清空整个 scope。
func (c *AttachmentController) Clear(scope contracts.DraftScope, ids []string) bool {
	if c == nil || scope.Validate() != nil {
		return false
	}
	remove := map[string]struct{}{}
	for _, id := range ids {
		remove[id] = struct{}{}
	}
	key := scope.Key()
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	current := c.scopes[key]
	if len(current) == 0 {
		c.mu.Unlock()
		return false
	}
	kept := current[:0]
	removed := false
	for _, item := range current {
		_, target := remove[item.ID]
		if len(remove) > 0 && !target {
			kept = append(kept, item)
			continue
		}
		removed = true
		itemKey := itemKey(key, item.ID)
		if cancel := c.inflight[itemKey]; cancel != nil {
			cancel()
			delete(c.inflight, itemKey)
		}
		if timer := c.retryTimers[itemKey]; timer != nil {
			timer.Stop()
			delete(c.retryTimers, itemKey)
		}
		delete(c.inline, itemKey)
	}
	if !removed {
		c.mu.Unlock()
		return false
	}
	if len(kept) == 0 {
		delete(c.scopes, key)
		delete(c.targets, key)
	} else {
		c.scopes[key] = append([]AttachmentItem(nil), kept...)
	}
	c.queue = filterQueue(c.queue, key, remove)
	c.mu.Unlock()
	c.fireNotify()
	return true
}

// Retry 重试失败附件。
func (c *AttachmentController) Retry(scope contracts.DraftScope, id string) bool {
	if c == nil || scope.Validate() != nil {
		return false
	}
	target := targetFromScope(scope)
	key := scope.Key()
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	c.targets[key] = target
	items := c.scopes[key]
	changed := false
	for index := range items {
		if items[index].ID != id || items[index].Status != AttachmentStatusFailed ||
			items[index].ReferenceOwnership != AttachmentOwnershipComposer {
			continue
		}
		items[index].Progress = 0
		items[index].Error = ""
		items[index].ErrorKind = ""
		items[index].Ref = nil
		items[index].Staged = false
		items[index].Adopted = false
		items[index].ShowComplete = false
		items[index].AutoRetryCount = 0
		items[index].RuntimeRebuildRetryCount = 0
		if target.SessionReady() {
			items[index].Status = AttachmentStatusQueued
			c.queue = append(c.queue, attachmentQueueEntry{scopeKey: key, id: id})
		} else {
			items[index].Status = AttachmentStatusWaitingSession
		}
		changed = true
		break
	}
	c.pumpLocked()
	c.mu.Unlock()
	if changed {
		c.fireNotify()
	}
	return changed
}

// PrepareForSend 是发送前二次门禁：任一附件未就绪就返回 false。
func (c *AttachmentController) PrepareForSend(scope contracts.DraftScope) ([]contracts.AttachmentRef, bool) {
	items := c.Snapshot(scope)
	refs := make([]contracts.AttachmentRef, 0, len(items))
	for _, item := range items {
		if !item.Ready() {
			return nil, false
		}
		refs = append(refs, *item.Ref)
	}
	return refs, true
}

// AdoptSent 在 send accepted 后标记附件已移交；本地零拷贝不触发远端 adopt。
func (c *AttachmentController) AdoptSent(scope contracts.DraftScope, ids []string) {
	if c == nil || scope.Validate() != nil {
		return
	}
	target := map[string]struct{}{}
	for _, id := range ids {
		target[id] = struct{}{}
	}
	key := scope.Key()
	changed := false
	c.mu.Lock()
	items := c.scopes[key]
	for index := range items {
		if _, ok := target[items[index].ID]; !ok {
			continue
		}
		if items[index].Adopted {
			continue
		}
		items[index].Adopted = true
		changed = true
	}
	c.mu.Unlock()
	if changed {
		c.fireNotify()
	}
}

// RestoreSessionOwned 把权威队列撤回的 ref 恢复为 ready chip；不触发上传或 adopt。
func (c *AttachmentController) RestoreSessionOwned(scope contracts.DraftScope, refs []contracts.AttachmentRef) bool {
	if c == nil || scope.Validate() != nil {
		return false
	}
	if len(refs) == 0 {
		return true
	}
	key := scope.Key()
	c.mu.Lock()
	if c.closed || len(c.scopes[key]) > 0 {
		c.mu.Unlock()
		return false
	}
	items := make([]AttachmentItem, 0, len(refs))
	for _, ref := range refs {
		if ref.Validate() != nil {
			continue
		}
		refCopy := ref
		id := c.newID()
		items = append(items, AttachmentItem{
			ComposerAttachment: contracts.ComposerAttachment{
				ID: id, FileName: ref.FileName, MIMEType: ref.MIMEType, SizeBytes: ref.Bytes,
			},
			ReferenceOwnership: AttachmentOwnershipSession,
			Status:             AttachmentStatusReady,
			Progress:           100,
			Ref:                &refCopy,
			OperationID:        "session-owned-" + id,
			Adopted:            true,
		})
	}
	if len(items) == 0 {
		c.mu.Unlock()
		return false
	}
	c.scopes[key] = items
	c.targets[key] = targetFromScope(scope)
	c.mu.Unlock()
	c.fireNotify()
	return true
}
