package contracts

import (
	"fmt"
	"strings"
)

// ShareWorkspaceTarget 是分享请求的会话定位。
type ShareWorkspaceTarget struct {
	WorkspacePath     string
	WorkspaceIdentity string
	RemoteSessionID   string
	SessionID         string
}

// Validate 校验目标形状。
func (t ShareWorkspaceTarget) Validate() error {
	if strings.TrimSpace(t.WorkspacePath) == "" {
		return fmt.Errorf("分享请求缺少 workspacePath")
	}
	if strings.TrimSpace(t.SessionID) == "" {
		return fmt.Errorf("分享请求缺少 sessionId")
	}
	return nil
}

// PreflightParams 是发布前预检输入。
type PreflightParams struct {
	Target    ShareWorkspaceTarget
	Selection ShareSelection
}

// PublishParams 是发布输入；披露确认与 clientRequestId 由 UI 显式提供。
type PublishParams struct {
	Target               ShareWorkspaceTarget
	Title                string
	AccessMode           ShareAccessMode
	Selection            ShareSelection
	ClientRequestID      string
	DisclosureAcceptedAt int64
	Locale               string
}

// Validate 校验发布请求完整，避免 UI 绕过预检直接发布。
func (p PublishParams) Validate() error {
	if err := p.Target.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(p.Title) == "" {
		return fmt.Errorf("分享标题不能为空")
	}
	if !IsValidShareAccessMode(p.AccessMode) {
		return fmt.Errorf("分享访问模式非法")
	}
	if err := p.Selection.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(p.ClientRequestID) == "" {
		return fmt.Errorf("分享请求缺少 clientRequestId")
	}
	if p.DisclosureAcceptedAt <= 0 {
		return fmt.Errorf("分享前必须确认披露")
	}
	return nil
}

// ImportParams 是导入分享输入；目标 workspace 缺省时由 service 回落默认工作区。
type ImportParams struct {
	ShareCode               string
	ClientRequestID         string
	TargetWorkspacePath     string
	TargetWorkspaceIdentity string
	TargetWorkspaceKind     string
	Locale                  string
}

// Validate 校验导入请求。
func (p ImportParams) Validate() error {
	if strings.TrimSpace(p.ShareCode) == "" {
		return fmt.Errorf("分享码不能为空")
	}
	if strings.TrimSpace(p.ClientRequestID) == "" {
		return fmt.Errorf("导入请求缺少 clientRequestId")
	}
	if kind := strings.TrimSpace(p.TargetWorkspaceKind); kind != "" && kind != "local" && kind != "remote" {
		return fmt.Errorf("目标工作区类型非法 %q", kind)
	}
	return nil
}
