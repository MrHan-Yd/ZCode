package contracts

import (
	"fmt"
	"strings"
)

// DraftScope 是一个草稿作用域：workspace 身份 + session（未首发为 __draft__）。
type DraftScope struct {
	WorkspacePath     string
	WorkspaceIdentity string
	RemoteSessionID   string
	SessionID         string
}

// NewDraftScope 从 pane scope 构造草稿 scope；空 session 归一为 Root。
func NewDraftScope(scope PaneWorkspaceScope, sessionID string) DraftScope {
	return DraftScope{
		WorkspacePath:     scope.WorkspacePath,
		WorkspaceIdentity: scope.WorkspaceIdentity,
		RemoteSessionID:   scope.RemoteSessionID,
		SessionID:         strings.TrimSpace(sessionID),
	}
}

// WorkspaceKey 返回身份 key。
func (s DraftScope) WorkspaceKey() string {
	return IdentityKey(s.WorkspaceIdentity, s.WorkspacePath)
}

// ScopeID 返回归一后的 scope id。
func (s DraftScope) ScopeID() string {
	if trimmed := strings.TrimSpace(s.SessionID); trimmed != "" {
		return trimmed
	}
	return DraftScopeRoot
}

// Key 返回 workspace key::scope id，用于文档与 revision 索引。
func (s DraftScope) Key() string {
	return s.WorkspaceKey() + "::" + s.ScopeID()
}

// IsRoot 判断是否为未首发草稿。
func (s DraftScope) IsRoot() bool { return s.ScopeID() == DraftScopeRoot }

// Validate 校验路径必填与远程身份的约束。
func (s DraftScope) Validate() error {
	if strings.TrimSpace(s.WorkspacePath) == "" {
		return fmt.Errorf("草稿 scope 缺少 workspacePath")
	}
	if s.RemoteSessionID != "" && strings.TrimSpace(s.WorkspaceIdentity) == "" {
		return fmt.Errorf("远程草稿 scope 需要 workspaceIdentity")
	}
	return nil
}

// Equal 按身份 key 与 scope id 比较。
func (s DraftScope) Equal(other DraftScope) bool { return s.Key() == other.Key() }

// DraftWorkspaceTransfer 是一次待处理的 workspace 转移请求。
type DraftWorkspaceTransfer struct {
	Source PaneWorkspaceScope
	Target PaneWorkspaceScope
}

// Validate 校验两端 scope 且 key 不同。
func (t DraftWorkspaceTransfer) Validate() error {
	if err := t.Source.Validate(); err != nil {
		return err
	}
	if err := t.Target.Validate(); err != nil {
		return err
	}
	if t.Source.Key() == t.Target.Key() {
		return fmt.Errorf("草稿转移两端 workspace 相同")
	}
	return nil
}

// Matches 按身份 key 比较两端。
func (t DraftWorkspaceTransfer) Matches(other DraftWorkspaceTransfer) bool {
	return t.Source.Key() == other.Source.Key() && t.Target.Key() == other.Target.Key()
}
