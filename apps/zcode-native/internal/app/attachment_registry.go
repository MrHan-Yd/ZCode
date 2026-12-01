package app

import (
	"strings"
	"sync"

	"zcode-native/internal/contracts"
)

// AttachmentHandle 是登记 attachment 时附带的一次性释放函数。
type AttachmentHandle func()

type attachmentEntry struct {
	attachment contracts.Attachment
	dispose    AttachmentHandle
	disposed   bool
}

// AttachmentRegistry 是 attachment 登记与路由的唯一所有者。
//
// 以 attachmentId 为 key；同 id 重挂先释放旧端口；远程按 remoteSessionId/generation 清理。
type AttachmentRegistry struct {
	mu      sync.Mutex
	entries map[string]*attachmentEntry
}

// NewAttachmentRegistry 构造空 registry。
func NewAttachmentRegistry() *AttachmentRegistry {
	return &AttachmentRegistry{entries: make(map[string]*attachmentEntry)}
}

// Attach 登记一条 attachment；校验失败不改变同 id 的现有登记。
func (r *AttachmentRegistry) Attach(attachment contracts.Attachment, dispose AttachmentHandle) error {
	if err := attachment.Validate(); err != nil {
		return err
	}
	entry := &attachmentEntry{attachment: attachment, dispose: dispose}
	r.mu.Lock()
	previous := r.entries[attachment.AttachmentID]
	r.entries[attachment.AttachmentID] = entry
	r.mu.Unlock()
	disposeEntry(previous)
	return nil
}

// Detach 按 id 释放一条 attachment；重复调用幂等。
func (r *AttachmentRegistry) Detach(attachmentID string) {
	r.mu.Lock()
	entry := r.entries[attachmentID]
	delete(r.entries, attachmentID)
	r.mu.Unlock()
	disposeEntry(entry)
}

// DetachRemoteSession 释放某远程 session 的全部 attachment。
func (r *AttachmentRegistry) DetachRemoteSession(remoteSessionID string) {
	for _, entry := range r.takeWhere(func(entry *attachmentEntry) bool {
		return entry.attachment.Scope.Kind == contracts.ScopeRemote &&
			entry.attachment.Scope.RemoteSessionID == remoteSessionID
	}) {
		disposeEntry(entry)
	}
}

// DetachStaleRemoteSession 只释放某远程 session 中 generation 与当前不一致的 attachment。
func (r *AttachmentRegistry) DetachStaleRemoteSession(remoteSessionID string, currentGeneration int) {
	for _, entry := range r.takeWhere(func(entry *attachmentEntry) bool {
		scope := entry.attachment.Scope
		return scope.Kind == contracts.ScopeRemote &&
			scope.RemoteSessionID == remoteSessionID &&
			entry.attachment.Generation != currentGeneration
	}) {
		disposeEntry(entry)
	}
}

// RouteByIdentity 返回身份 key 匹配的远程 attachment；同路径不同 identity 不串线。
func (r *AttachmentRegistry) RouteByIdentity(identityKey string) []contracts.Attachment {
	key := strings.TrimSpace(identityKey)
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make([]contracts.Attachment, 0)
	for _, entry := range r.entries {
		if entry.attachment.Scope.Kind != contracts.ScopeRemote {
			continue
		}
		if entry.attachment.Scope.ScopeIdentityKey() == key {
			result = append(result, entry.attachment)
		}
	}
	return result
}

// List 返回全部 attachment 快照。
func (r *AttachmentRegistry) List() []contracts.Attachment {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make([]contracts.Attachment, 0, len(r.entries))
	for _, entry := range r.entries {
		result = append(result, entry.attachment)
	}
	return result
}

// Size 返回当前登记数量。
func (r *AttachmentRegistry) Size() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.entries)
}

// Dispose 释放全部 attachment；重复调用幂等。
func (r *AttachmentRegistry) Dispose() {
	r.mu.Lock()
	entries := make([]*attachmentEntry, 0, len(r.entries))
	for _, entry := range r.entries {
		entries = append(entries, entry)
	}
	r.entries = make(map[string]*attachmentEntry)
	r.mu.Unlock()
	for _, entry := range entries {
		disposeEntry(entry)
	}
}

// takeWhere 在锁内移除匹配的条目并返回，释放动作由调用方在锁外执行。
func (r *AttachmentRegistry) takeWhere(pred func(*attachmentEntry) bool) []*attachmentEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	taken := make([]*attachmentEntry, 0)
	for id, entry := range r.entries {
		if pred(entry) {
			taken = append(taken, entry)
			delete(r.entries, id)
		}
	}
	return taken
}

func disposeEntry(entry *attachmentEntry) {
	if entry == nil || entry.disposed {
		return
	}
	entry.disposed = true
	if entry.dispose != nil {
		entry.dispose()
	}
}
