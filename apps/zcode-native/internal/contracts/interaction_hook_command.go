package contracts

import (
	"fmt"
	"strings"
)

// 本文件是四条 Hook 信任命令的 target 与 payload 形状；审查载荷解码见 interaction_hook.go。

// HookReviewTarget 是不可变审查请求的命令 target。
type HookReviewTarget struct {
	SessionID         string `json:"sessionId"`
	TaskID            string `json:"taskId"`
	RunID             string `json:"runId"`
	RemoteSessionID   string `json:"remoteSessionId,omitempty"`
	WorkspaceIdentity string `json:"workspaceIdentity"`
	BundleDigest      string `json:"bundleDigest"`
	ReviewFlowID      string `json:"reviewFlowId"`
	Generation        int64  `json:"generation"`
	InteractionID     string `json:"interactionId"`
}

// Validate 校验 target 身份字段。
func (t HookReviewTarget) Validate() error {
	for _, field := range []struct{ name, value string }{
		{"sessionId", t.SessionID}, {"taskId", t.TaskID}, {"runId", t.RunID},
		{"workspaceIdentity", t.WorkspaceIdentity}, {"reviewFlowId", t.ReviewFlowID},
		{"interactionId", t.InteractionID},
	} {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("Hook 命令 target 缺少 %s", field.name)
		}
	}
	if t.Generation < 1 {
		return fmt.Errorf("Hook 命令 target generation 必须为正")
	}
	if !sha256DigestPattern.MatchString(t.BundleDigest) {
		return fmt.Errorf("Hook 命令 target bundleDigest 非法")
	}
	return nil
}

// TargetOf 从不可变审查请求构造命令 target，避免 UI 另拼身份。
func (r WorkspaceHookReview) TargetOf() HookReviewTarget {
	return HookReviewTarget{
		SessionID: r.SessionID, TaskID: r.TaskID, RunID: r.RunID,
		RemoteSessionID: r.RemoteSessionID, WorkspaceIdentity: r.WorkspaceIdentity,
		BundleDigest: r.BundleDigest, ReviewFlowID: r.ReviewFlowID,
		Generation: r.Generation, InteractionID: r.InteractionID,
	}
}

// WorkspaceHookReviewDecision 只支持 trust_selected。
type WorkspaceHookReviewDecision struct {
	Action        string   `json:"action"`
	ReviewItemIDs []string `json:"reviewItemIds"`
}

// RespondWorkspaceHookReviewPayload 是信任回执。
type RespondWorkspaceHookReviewPayload struct {
	HookReviewTarget
	Decision WorkspaceHookReviewDecision `json:"decision"`
}

// NewRespondWorkspaceHookReviewPayload 校验所选 id 均来自不可变 items。
func NewRespondWorkspaceHookReviewPayload(review WorkspaceHookReview, reviewItemIDs []string) (RespondWorkspaceHookReviewPayload, error) {
	payload := RespondWorkspaceHookReviewPayload{
		HookReviewTarget: review.TargetOf(),
		Decision:         WorkspaceHookReviewDecision{Action: "trust_selected"},
	}
	if err := payload.HookReviewTarget.Validate(); err != nil {
		return RespondWorkspaceHookReviewPayload{}, err
	}
	known := make(map[string]struct{}, len(review.Items))
	for _, item := range review.Items {
		known[item.ReviewItemID] = struct{}{}
	}
	seen := make(map[string]struct{}, len(reviewItemIDs))
	for _, id := range reviewItemIDs {
		if strings.TrimSpace(id) == "" {
			return RespondWorkspaceHookReviewPayload{}, fmt.Errorf("信任项 id 不能为空")
		}
		if _, ok := known[id]; !ok {
			return RespondWorkspaceHookReviewPayload{}, fmt.Errorf("信任项 %s 不在当前审查请求中", id)
		}
		if _, duplicate := seen[id]; duplicate {
			return RespondWorkspaceHookReviewPayload{}, fmt.Errorf("信任项 id 重复 %s", id)
		}
		seen[id] = struct{}{}
	}
	if len(seen) == 0 {
		return RespondWorkspaceHookReviewPayload{}, fmt.Errorf("至少选择一个信任项")
	}
	payload.Decision.ReviewItemIDs = append([]string(nil), reviewItemIDs...)
	return payload, nil
}

// ToggleWorkspaceHookReviewItemPayload 是审查项启停。
type ToggleWorkspaceHookReviewItemPayload struct {
	HookReviewTarget
	ReviewItemID string `json:"reviewItemId"`
	Enabled      bool   `json:"enabled"`
}

// NewToggleWorkspaceHookReviewItemPayload 校验 item 属于当前不可变请求。
func NewToggleWorkspaceHookReviewItemPayload(review WorkspaceHookReview, reviewItemID string, enabled bool) (ToggleWorkspaceHookReviewItemPayload, error) {
	found := false
	for _, item := range review.Items {
		if item.ReviewItemID == reviewItemID {
			found = true
			break
		}
	}
	if !found {
		return ToggleWorkspaceHookReviewItemPayload{}, fmt.Errorf("审查项 %s 不在当前请求中", reviewItemID)
	}
	payload := ToggleWorkspaceHookReviewItemPayload{
		HookReviewTarget: review.TargetOf(), ReviewItemID: reviewItemID, Enabled: enabled,
	}
	return payload, payload.HookReviewTarget.Validate()
}

// RevokeWorkspaceHookTrustPayload 覆盖 flow 与 non-flow 两种 target。
type RevokeWorkspaceHookTrustPayload struct {
	SessionID              string   `json:"sessionId"`
	RemoteSessionID        string   `json:"remoteSessionId,omitempty"`
	WorkspaceIdentity      string   `json:"workspaceIdentity"`
	BundleDigest           string   `json:"bundleDigest"`
	ReviewItemIDs          []string `json:"reviewItemIds,omitempty"`
	HookDeclarationDigests []string `json:"hookDeclarationDigests,omitempty"`
	TaskID                 string   `json:"taskId,omitempty"`
	RunID                  string   `json:"runId,omitempty"`
	ReviewFlowID           string   `json:"reviewFlowId,omitempty"`
	InteractionID          string   `json:"interactionId,omitempty"`
	Generation             int64    `json:"generation,omitempty"`
}

// NewRevokeWorkspaceHookTrustPayload 构造 flow 形态的撤销。
func NewRevokeWorkspaceHookTrustPayload(review WorkspaceHookReview, reviewItemIDs []string) (RevokeWorkspaceHookTrustPayload, error) {
	if len(reviewItemIDs) == 0 {
		return RevokeWorkspaceHookTrustPayload{}, fmt.Errorf("撤销至少需要一个审查项")
	}
	payload := RevokeWorkspaceHookTrustPayload{
		SessionID: review.SessionID, RemoteSessionID: review.RemoteSessionID,
		WorkspaceIdentity: review.WorkspaceIdentity, BundleDigest: review.BundleDigest,
		ReviewItemIDs: append([]string(nil), reviewItemIDs...),
		TaskID:        review.TaskID, RunID: review.RunID, ReviewFlowID: review.ReviewFlowID,
		InteractionID: review.InteractionID, Generation: review.Generation,
	}
	if err := payload.Validate(); err != nil {
		return RevokeWorkspaceHookTrustPayload{}, err
	}
	return payload, nil
}

// NewRevokeWorkspaceHookTrustNonFlowPayload 构造 non-flow 形态的撤销。
func NewRevokeWorkspaceHookTrustNonFlowPayload(sessionID, remoteSessionID, workspaceIdentity, bundleDigest string, declarationDigests []string) (RevokeWorkspaceHookTrustPayload, error) {
	payload := RevokeWorkspaceHookTrustPayload{
		SessionID: sessionID, RemoteSessionID: remoteSessionID,
		WorkspaceIdentity: workspaceIdentity, BundleDigest: bundleDigest,
		HookDeclarationDigests: append([]string(nil), declarationDigests...),
	}
	if err := payload.Validate(); err != nil {
		return RevokeWorkspaceHookTrustPayload{}, err
	}
	return payload, nil
}

// Validate 校验两种 target 形态互斥且字段完整。
func (p RevokeWorkspaceHookTrustPayload) Validate() error {
	if strings.TrimSpace(p.SessionID) == "" || strings.TrimSpace(p.WorkspaceIdentity) == "" {
		return fmt.Errorf("撤销信任缺少 sessionId 或 workspaceIdentity")
	}
	if !sha256DigestPattern.MatchString(p.BundleDigest) {
		return fmt.Errorf("撤销信任 bundleDigest 非法")
	}
	flow := len(p.ReviewItemIDs) > 0
	nonFlow := len(p.HookDeclarationDigests) > 0
	if flow == nonFlow {
		return fmt.Errorf("撤销信任必须且只能选择一种 target 形态")
	}
	if flow {
		target := HookReviewTarget{
			SessionID: p.SessionID, TaskID: p.TaskID, RunID: p.RunID,
			RemoteSessionID: p.RemoteSessionID, WorkspaceIdentity: p.WorkspaceIdentity,
			BundleDigest: p.BundleDigest, ReviewFlowID: p.ReviewFlowID,
			Generation: p.Generation, InteractionID: p.InteractionID,
		}
		if err := target.Validate(); err != nil {
			return err
		}
		return uniqueNonEmpty(p.ReviewItemIDs, "reviewItemIds")
	}
	for _, digest := range p.HookDeclarationDigests {
		if !sha256DigestPattern.MatchString(digest) {
			return fmt.Errorf("hookDeclarationDigests 含非法摘要")
		}
	}
	return uniqueNonEmpty(p.HookDeclarationDigests, "hookDeclarationDigests")
}

// RequestWorkspaceHookReviewPayload 软门禁按需开审核 flow。
type RequestWorkspaceHookReviewPayload struct {
	SessionID         string `json:"sessionId"`
	RemoteSessionID   string `json:"remoteSessionId,omitempty"`
	WorkspaceIdentity string `json:"workspaceIdentity"`
	BundleDigest      string `json:"bundleDigest"`
}

// NewRequestWorkspaceHookReviewPayload 校验 target 身份。
func NewRequestWorkspaceHookReviewPayload(sessionID, remoteSessionID, workspaceIdentity, bundleDigest string) (RequestWorkspaceHookReviewPayload, error) {
	if strings.TrimSpace(sessionID) == "" || strings.TrimSpace(workspaceIdentity) == "" {
		return RequestWorkspaceHookReviewPayload{}, fmt.Errorf("请求 Hook 审查缺少 sessionId 或 workspaceIdentity")
	}
	if !sha256DigestPattern.MatchString(bundleDigest) {
		return RequestWorkspaceHookReviewPayload{}, fmt.Errorf("请求 Hook 审查 bundleDigest 非法")
	}
	return RequestWorkspaceHookReviewPayload{
		SessionID: sessionID, RemoteSessionID: remoteSessionID,
		WorkspaceIdentity: workspaceIdentity, BundleDigest: bundleDigest,
	}, nil
}

func uniqueNonEmpty(values []string, field string) error {
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s 含空值", field)
		}
		if _, duplicate := seen[value]; duplicate {
			return fmt.Errorf("%s 含重复值", field)
		}
		seen[value] = struct{}{}
	}
	return nil
}
