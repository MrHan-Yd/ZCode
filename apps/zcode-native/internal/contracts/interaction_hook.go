package contracts

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// 本文件解码 workspaceHookReview 交互与 workspaceHookAdmission；
// 信任命令 payload 见 interaction_hook_command.go。

// 可授权的 Hook 信任状态。
var hookTrustableStates = map[string]struct{}{
	"pending_trust": {},
	"revoked":       {},
	"stale_digest":  {},
}

var sha256DigestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

// HookReviewItem 是一条不可变的 Hook 审查项。
type HookReviewItem struct {
	ReviewItemID           string
	Event                  string
	Matcher                string
	Type                   string
	DisplayName            string
	DisplayCommand         string
	SourcePath             string
	ResolvedTimeoutMs      int64
	ResolvedMaxOutputBytes int64
	ExecutionMode          string
	ConfiguredEnabled      bool
	Editable               bool
	TrustState             string
}

// Trustable 判断当前状态是否允许用户授权。
func (i HookReviewItem) Trustable() bool {
	_, ok := hookTrustableStates[i.TrustState]
	return ok
}

// HookReviewSourceFile 是审查请求携带的源文件。
type HookReviewSourceFile struct {
	Path        string
	DisplayPath string
	Editable    bool
}

// HookReviewSummary 是请求自报的计数。
type HookReviewSummary struct {
	EventCount   int
	HookCount    int
	PendingCount int
}

// WorkspaceHookReview 是 type=workspaceHookReview 的不可变载荷。
type WorkspaceHookReview struct {
	Kind              string
	ReviewFlowID      string
	Generation        int64
	InteractionID     string
	SessionID         string
	TaskID            string
	RunID             string
	WorkspaceIdentity string
	WorkspaceLabel    string
	RemoteSessionID   string
	BundleDigest      string
	CreatedAt         float64
	DeadlineAt        float64
	SourceFiles       []HookReviewSourceFile
	Summary           HookReviewSummary
	Items             []HookReviewItem
	WarningCode       string
}

type hookReviewItemWire struct {
	ReviewItemID           string `json:"reviewItemId"`
	Event                  string `json:"event"`
	Matcher                string `json:"matcher"`
	Type                   string `json:"type"`
	DisplayName            string `json:"displayName"`
	DisplayCommand         string `json:"displayCommand"`
	SourcePath             string `json:"sourcePath"`
	ResolvedTimeoutMs      int64  `json:"resolvedTimeoutMs"`
	ResolvedMaxOutputBytes int64  `json:"resolvedMaxOutputBytes"`
	ExecutionMode          string `json:"executionMode"`
	ConfiguredEnabled      bool   `json:"configuredEnabled"`
	Editable               bool   `json:"editable"`
	TrustState             string `json:"trustState"`
}

type hookReviewSourceFileWire struct {
	Path        string `json:"path"`
	DisplayPath string `json:"displayPath"`
	Editable    bool   `json:"editable"`
}

type workspaceHookReviewWire struct {
	Kind              string                     `json:"kind"`
	ReviewFlowID      string                     `json:"reviewFlowId"`
	Generation        int64                      `json:"generation"`
	InteractionID     string                     `json:"interactionId"`
	SessionID         string                     `json:"sessionId"`
	TaskID            string                     `json:"taskId"`
	RunID             string                     `json:"runId"`
	WorkspaceIdentity string                     `json:"workspaceIdentity"`
	WorkspaceLabel    string                     `json:"workspaceLabel"`
	RemoteSessionID   string                     `json:"remoteSessionId"`
	BundleDigest      string                     `json:"bundleDigest"`
	CreatedAt         *float64                   `json:"createdAt"`
	DeadlineAt        *float64                   `json:"deadlineAt"`
	SourceFiles       []hookReviewSourceFileWire `json:"sourceFiles"`
	Summary           struct {
		EventCount   int `json:"eventCount"`
		HookCount    int `json:"hookCount"`
		PendingCount int `json:"pendingCount"`
	} `json:"summary"`
	Items       []hookReviewItemWire `json:"items"`
	WarningCode string               `json:"warningCode"`
}

// ParseWorkspaceHookReviewPayload 严格解析 Hook 审查载荷。
func ParseWorkspaceHookReviewPayload(raw []byte) (*WorkspaceHookReview, error) {
	var wire workspaceHookReviewWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, fmt.Errorf("解析 Hook 审查载荷失败: %w", err)
	}
	if wire.Kind != string(InteractionWorkspaceHookReview) {
		return nil, fmt.Errorf("Hook 审查 kind 非法 %q", wire.Kind)
	}
	if wire.WarningCode != "workspace_hooks_execute_code" {
		return nil, fmt.Errorf("Hook 审查 warningCode 非法 %q", wire.WarningCode)
	}
	if wire.CreatedAt == nil || wire.DeadlineAt == nil {
		return nil, fmt.Errorf("Hook 审查缺少时间字段")
	}
	if *wire.DeadlineAt < *wire.CreatedAt {
		return nil, fmt.Errorf("Hook 审查 deadline 早于 createdAt")
	}
	for _, field := range []struct{ name, value string }{
		{"reviewFlowId", wire.ReviewFlowID}, {"interactionId", wire.InteractionID},
		{"sessionId", wire.SessionID}, {"taskId", wire.TaskID}, {"runId", wire.RunID},
		{"workspaceIdentity", wire.WorkspaceIdentity}, {"workspaceLabel", wire.WorkspaceLabel},
	} {
		if strings.TrimSpace(field.value) == "" {
			return nil, fmt.Errorf("Hook 审查缺少 %s", field.name)
		}
	}
	if wire.Generation < 1 {
		return nil, fmt.Errorf("Hook 审查 generation 必须为正")
	}
	if !sha256DigestPattern.MatchString(wire.BundleDigest) {
		return nil, fmt.Errorf("Hook 审查 bundleDigest 非法")
	}
	review := &WorkspaceHookReview{
		Kind: wire.Kind, ReviewFlowID: wire.ReviewFlowID, Generation: wire.Generation,
		InteractionID: wire.InteractionID, SessionID: wire.SessionID, TaskID: wire.TaskID,
		RunID: wire.RunID, WorkspaceIdentity: wire.WorkspaceIdentity, WorkspaceLabel: wire.WorkspaceLabel,
		RemoteSessionID: wire.RemoteSessionID, BundleDigest: wire.BundleDigest,
		CreatedAt: *wire.CreatedAt, DeadlineAt: *wire.DeadlineAt, WarningCode: wire.WarningCode,
	}
	for _, file := range wire.SourceFiles {
		if strings.TrimSpace(file.Path) == "" || strings.TrimSpace(file.DisplayPath) == "" {
			return nil, fmt.Errorf("Hook 审查源文件字段非法")
		}
		review.SourceFiles = append(review.SourceFiles, HookReviewSourceFile{
			Path: file.Path, DisplayPath: file.DisplayPath, Editable: file.Editable,
		})
	}
	seen := make(map[string]struct{}, len(wire.Items))
	events := make(map[string]struct{})
	for _, item := range wire.Items {
		converted, err := hookReviewItemOf(item)
		if err != nil {
			return nil, err
		}
		if _, duplicate := seen[converted.ReviewItemID]; duplicate {
			return nil, fmt.Errorf("Hook 审查项 id 重复 %s", converted.ReviewItemID)
		}
		seen[converted.ReviewItemID] = struct{}{}
		events[converted.Event] = struct{}{}
		review.Items = append(review.Items, converted)
	}
	review.Summary = HookReviewSummary{
		EventCount: wire.Summary.EventCount, HookCount: wire.Summary.HookCount,
		PendingCount: wire.Summary.PendingCount,
	}
	if review.Summary.HookCount != len(review.Items) {
		return nil, fmt.Errorf("Hook 审查 hookCount 与 items 不一致")
	}
	if review.Summary.EventCount != len(events) {
		return nil, fmt.Errorf("Hook 审查 eventCount 与 items 不一致")
	}
	pending := 0
	for _, item := range review.Items {
		if item.Trustable() {
			pending++
		}
	}
	if review.Summary.PendingCount != pending {
		return nil, fmt.Errorf("Hook 审查 pendingCount 与 items 不一致")
	}
	return review, nil
}

func hookReviewItemOf(wire hookReviewItemWire) (HookReviewItem, error) {
	switch wire.Event {
	case "SessionStart", "UserPromptSubmit", "PreToolUse", "PermissionRequest",
		"PostToolUse", "PostToolUseFailure", "Stop":
	default:
		return HookReviewItem{}, fmt.Errorf("Hook 审查 event 非法 %q", wire.Event)
	}
	if wire.Type != "command" && wire.Type != "process" {
		return HookReviewItem{}, fmt.Errorf("Hook 审查 type 非法 %q", wire.Type)
	}
	if wire.ExecutionMode != "foreground" && wire.ExecutionMode != "background" {
		return HookReviewItem{}, fmt.Errorf("Hook 审查 executionMode 非法 %q", wire.ExecutionMode)
	}
	if _, ok := hookTrustableStates[wire.TrustState]; !ok {
		switch wire.TrustState {
		case "not_applicable", "trusted_persistent", "blocked_untrusted", "blocked_policy":
		default:
			return HookReviewItem{}, fmt.Errorf("Hook 审查 trustState 非法 %q", wire.TrustState)
		}
	}
	if strings.TrimSpace(wire.ReviewItemID) == "" || strings.TrimSpace(wire.DisplayName) == "" ||
		strings.TrimSpace(wire.DisplayCommand) == "" || strings.TrimSpace(wire.SourcePath) == "" {
		return HookReviewItem{}, fmt.Errorf("Hook 审查项字段缺失")
	}
	if wire.ResolvedTimeoutMs <= 0 || wire.ResolvedMaxOutputBytes <= 0 {
		return HookReviewItem{}, fmt.Errorf("Hook 审查项限额非法")
	}
	return HookReviewItem{
		ReviewItemID: wire.ReviewItemID, Event: wire.Event, Matcher: wire.Matcher, Type: wire.Type,
		DisplayName: wire.DisplayName, DisplayCommand: wire.DisplayCommand, SourcePath: wire.SourcePath,
		ResolvedTimeoutMs: wire.ResolvedTimeoutMs, ResolvedMaxOutputBytes: wire.ResolvedMaxOutputBytes,
		ExecutionMode: wire.ExecutionMode, ConfiguredEnabled: wire.ConfiguredEnabled,
		Editable: wire.Editable, TrustState: wire.TrustState,
	}, nil
}

// WorkspaceHookAdmission 是软门禁提示条状态；pendingCount=0 时投影为 null。
type WorkspaceHookAdmission struct {
	PendingCount      int
	BundleDigest      string
	WorkspaceIdentity string
}

// ParseWorkspaceHookAdmission 解析 nullable admission；null 返回 nil。
func ParseWorkspaceHookAdmission(raw []byte) (*WorkspaceHookAdmission, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var wire struct {
		PendingCount      *int   `json:"pendingCount"`
		BundleDigest      string `json:"bundleDigest"`
		WorkspaceIdentity string `json:"workspaceIdentity"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, fmt.Errorf("解析 Hook 软门禁状态失败: %w", err)
	}
	if wire.PendingCount == nil || *wire.PendingCount < 0 {
		return nil, fmt.Errorf("Hook 软门禁 pendingCount 非法")
	}
	return &WorkspaceHookAdmission{
		PendingCount: *wire.PendingCount, BundleDigest: wire.BundleDigest,
		WorkspaceIdentity: wire.WorkspaceIdentity,
	}, nil
}
