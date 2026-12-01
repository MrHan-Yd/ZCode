package contracts

import (
	"fmt"
	"strings"
)

// 本文件定义窗口级 attachment 的纯合同：scope、clientMode、登记信息与身份 key。
// 只依赖标准库；不含 IO、进程或服务实现。

// ClientMode 是 attachment 数据面的语义。
type ClientMode string

const (
	// ClientModeDesktopContinuous 是桌面连续实时链路。
	ClientModeDesktopContinuous ClientMode = "desktop-continuous"
	// ClientModeWebRemoteReplayable 是手机/远端的可恢复链路。
	ClientModeWebRemoteReplayable ClientMode = "web-remote-replayable"
)

// IsValidClientMode 判断 clientMode 是否属于当前合同。
func IsValidClientMode(mode ClientMode) bool {
	switch mode {
	case ClientModeDesktopContinuous, ClientModeWebRemoteReplayable:
		return true
	default:
		return false
	}
}

// AttachmentScopeKind 区分本地与远程 attachment。
type AttachmentScopeKind string

const (
	// ScopeLocal 表示本地 workspace，共享窗口 Host。
	ScopeLocal AttachmentScopeKind = "local"
	// ScopeRemote 表示远程 logical session。
	ScopeRemote AttachmentScopeKind = "remote"
)

// AttachmentScope 描述 attachment 的路由范围。
//
// local 只允许 {kind}；remote 必须带 remoteSessionId、workspacePath、workspaceIdentity，
// 与 packages/shared/src/validation.ts 的 windowHostAttachmentScopeSchema 对齐。
type AttachmentScope struct {
	Kind              AttachmentScopeKind `json:"kind"`
	RemoteSessionID   string              `json:"remoteSessionId,omitempty"`
	WorkspacePath     string              `json:"workspacePath,omitempty"`
	WorkspaceIdentity string              `json:"workspaceIdentity,omitempty"`
}

// Validate 校验 scope 形状；remote 缺字段或未知 kind 直接报错。
func (s AttachmentScope) Validate() error {
	switch s.Kind {
	case ScopeLocal:
		if s.RemoteSessionID != "" || s.WorkspacePath != "" || s.WorkspaceIdentity != "" {
			return fmt.Errorf("本地 attachment scope 不应带远程字段")
		}
		return nil
	case ScopeRemote:
		if strings.TrimSpace(s.RemoteSessionID) == "" {
			return fmt.Errorf("远程 attachment scope 缺少 remoteSessionId")
		}
		if strings.TrimSpace(s.WorkspacePath) == "" {
			return fmt.Errorf("远程 attachment scope 缺少 workspacePath")
		}
		if strings.TrimSpace(s.WorkspaceIdentity) == "" {
			return fmt.Errorf("远程 attachment scope 缺少 workspaceIdentity")
		}
		return nil
	default:
		return fmt.Errorf("未知 attachment scope kind %q", s.Kind)
	}
}

// IdentityKey 统一身份 key：workspaceIdentity.trim() || workspacePath。
//
// 与 AGENTS.md「Workspace Identity」一致，用于去重、绑定、缓存与请求关联。
func IdentityKey(workspaceIdentity, workspacePath string) string {
	if trimmed := strings.TrimSpace(workspaceIdentity); trimmed != "" {
		return trimmed
	}
	return strings.TrimSpace(workspacePath)
}

// ScopeIdentityKey 返回该 scope 的身份 key；local 无路径时为空。
func (s AttachmentScope) ScopeIdentityKey() string {
	return IdentityKey(s.WorkspaceIdentity, s.WorkspacePath)
}

// Attachment 是一条 attachment 的登记信息。
type Attachment struct {
	RequestID    string          `json:"requestId"`
	AttachmentID string          `json:"attachmentId"`
	ClientMode   ClientMode      `json:"clientMode"`
	Scope        AttachmentScope `json:"scope"`
	Generation   int             `json:"generation"`
}

// Validate 校验 attachment 的必填字段、clientMode、scope 与 generation。
func (a Attachment) Validate() error {
	if strings.TrimSpace(a.RequestID) == "" {
		return fmt.Errorf("attachment 缺少 requestId")
	}
	if strings.TrimSpace(a.AttachmentID) == "" {
		return fmt.Errorf("attachment 缺少 attachmentId")
	}
	if !IsValidClientMode(a.ClientMode) {
		return fmt.Errorf("未知 clientMode %q", a.ClientMode)
	}
	if err := a.Scope.Validate(); err != nil {
		return err
	}
	if a.Scope.Kind == ScopeRemote && a.Generation <= 0 {
		return fmt.Errorf("远程 attachment 的 generation 必须为正整数")
	}
	return nil
}
