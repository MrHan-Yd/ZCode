package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// 本文件解码 V4 pendingInteractions 的外壳、permission 载荷与自动结束计时；
// userInput/elicitation 见 interaction_input.go，Hook 审查见 interaction_hook.go。

// InteractionKind 是阻塞交互类型。
type InteractionKind string

const (
	// InteractionPermission 是工具权限请求。
	InteractionPermission InteractionKind = "permission"
	// InteractionUserInput 是问答/elicitation/Plan 审批。
	InteractionUserInput InteractionKind = "userInput"
	// InteractionWorkspaceHookReview 是工作区 Hook 信任审查。
	InteractionWorkspaceHookReview InteractionKind = "workspaceHookReview"
)

// IsValidInteractionKind 判断类型是否属于协议闭合集合。
func IsValidInteractionKind(kind InteractionKind) bool {
	switch kind {
	case InteractionPermission, InteractionUserInput, InteractionWorkspaceHookReview:
		return true
	default:
		return false
	}
}

// PermissionOptionKind 是权限选项语义。
type PermissionOptionKind string

const (
	// PermissionAllowOnce 仅本次允许。
	PermissionAllowOnce PermissionOptionKind = "allowOnce"
	// PermissionAllowAlways 持久允许。
	PermissionAllowAlways PermissionOptionKind = "allowAlways"
	// PermissionDeny 拒绝。
	PermissionDeny PermissionOptionKind = "deny"
	// PermissionCustom 自定义（含 fullAccess 与工作流反馈）。
	PermissionCustom PermissionOptionKind = "custom"
)

// PermissionOption 是权限请求中的一个可提交选项。
type PermissionOption struct {
	OptionID string
	Label    string
	Kind     PermissionOptionKind
}

// InteractionOrigin 是子代理来源，仅服务展示。
type InteractionOrigin struct {
	Kind             string
	AgentID          string
	AgentType        string
	ChildSessionID   string
	ChildTurnID      string
	Description      string
	ParentSessionID  string
	ParentToolCallID string
	ParentTurnID     string
}

// PermissionRequest 是 type=permission 的载荷。
type PermissionRequest struct {
	Kind             string
	ToolCallID       string
	ToolName         string
	Summary          string
	Detail           json.RawMessage
	FreeText         bool
	Origin           *InteractionOrigin
	Display          json.RawMessage
	FullAccessOption *PermissionOption
	Options          []PermissionOption
}

// InteractionAutoResolutionState 是自动结束阶段。
type InteractionAutoResolutionState string

const (
	// AutoResolutionHiddenGrace 在宽限期内不显示倒计时。
	AutoResolutionHiddenGrace InteractionAutoResolutionState = "hiddenGrace"
	// AutoResolutionVisibleCountdown 显示倒计时。
	AutoResolutionVisibleCountdown InteractionAutoResolutionState = "visibleCountdown"
	// AutoResolutionSnoozed 用户已操作，本次自动结束永久暂停。
	AutoResolutionSnoozed InteractionAutoResolutionState = "snoozed"
)

// InteractionAutoResolution 是服务端下发的自动结束计时事实。
type InteractionAutoResolution struct {
	State      InteractionAutoResolutionState
	StartedAt  float64
	VisibleAt  float64
	DeadlineAt float64
	SnoozedAt  float64
}

// Remaining 返回距离自动结束的剩余时间；非倒计时返回 0。
func (a InteractionAutoResolution) Remaining(now time.Time) time.Duration {
	if a.State != AutoResolutionVisibleCountdown || a.DeadlineAt <= 0 {
		return 0
	}
	remaining := time.UnixMilli(int64(a.DeadlineAt)).Sub(now)
	if remaining < 0 {
		return 0
	}
	return remaining
}

// PendingInteraction 是一条阻塞交互；三类载荷只会有一个非空。
type PendingInteraction struct {
	InteractionID  string
	Kind           InteractionKind
	AnchorRowID    *int64
	CreatedAt      float64
	AutoResolution *InteractionAutoResolution
	Permission     *PermissionRequest
	UserInput      *UserInputRequest
	HookReview     *WorkspaceHookReview
}

// IsDialog 判断是否由通用弹层渲染；Hook 审查由提示条/审查面板承担。
func (p PendingInteraction) IsDialog() bool {
	return p.Kind == InteractionPermission || p.Kind == InteractionUserInput
}

type permissionOptionWire struct {
	OptionID string `json:"optionId"`
	Label    string `json:"label"`
	Kind     string `json:"kind"`
}

type interactionOriginWire struct {
	Kind             string `json:"kind"`
	AgentID          string `json:"agentId"`
	AgentType        string `json:"agentType"`
	ChildSessionID   string `json:"childSessionId"`
	ChildTurnID      string `json:"childTurnId"`
	Description      string `json:"description"`
	ParentSessionID  string `json:"parentSessionId"`
	ParentToolCallID string `json:"parentToolCallId"`
	ParentTurnID     string `json:"parentTurnId"`
}

type permissionRequestWire struct {
	Kind             string                 `json:"kind"`
	ToolCallID       string                 `json:"toolCallId"`
	ToolName         string                 `json:"toolName"`
	Summary          string                 `json:"summary"`
	Detail           json.RawMessage        `json:"detail"`
	FreeText         bool                   `json:"freeText"`
	Origin           *interactionOriginWire `json:"origin"`
	Display          json.RawMessage        `json:"display"`
	FullAccessOption *permissionOptionWire  `json:"fullAccessOption"`
	Options          []permissionOptionWire `json:"options"`
}

type autoResolutionWire struct {
	State      string   `json:"state"`
	StartedAt  *float64 `json:"startedAt"`
	VisibleAt  *float64 `json:"visibleAt"`
	DeadlineAt *float64 `json:"deadlineAt"`
	SnoozedAt  *float64 `json:"snoozedAt"`
}

type pendingInteractionWire struct {
	InteractionID  string              `json:"interactionId"`
	Kind           string              `json:"kind"`
	AnchorRowID    *int64              `json:"anchorRowId"`
	CreatedAt      *float64            `json:"createdAt"`
	AutoResolution *autoResolutionWire `json:"autoResolution"`
	Payload        json.RawMessage     `json:"payload"`
}

// ParsePendingInteractions 严格解码投影中的交互数组；任一非法项整体失败。
func ParsePendingInteractions(raw []byte) ([]PendingInteraction, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var wire []pendingInteractionWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, fmt.Errorf("解析 pendingInteractions 失败: %w", err)
	}
	result := make([]PendingInteraction, 0, len(wire))
	for _, item := range wire {
		interaction, err := parsePendingInteraction(item)
		if err != nil {
			return nil, err
		}
		result = append(result, interaction)
	}
	return result, nil
}

func parsePendingInteraction(wire pendingInteractionWire) (PendingInteraction, error) {
	if strings.TrimSpace(wire.InteractionID) == "" {
		return PendingInteraction{}, fmt.Errorf("交互缺少 interactionId")
	}
	kind := InteractionKind(wire.Kind)
	if !IsValidInteractionKind(kind) {
		return PendingInteraction{}, fmt.Errorf("交互 %s 类型非法 %q", wire.InteractionID, wire.Kind)
	}
	if wire.CreatedAt == nil {
		return PendingInteraction{}, fmt.Errorf("交互 %s 缺少 createdAt", wire.InteractionID)
	}
	interaction := PendingInteraction{
		InteractionID: wire.InteractionID,
		Kind:          kind,
		AnchorRowID:   wire.AnchorRowID,
		CreatedAt:     *wire.CreatedAt,
	}
	autoResolution, err := parseAutoResolution(wire.AutoResolution)
	if err != nil {
		return PendingInteraction{}, fmt.Errorf("交互 %s: %w", wire.InteractionID, err)
	}
	interaction.AutoResolution = autoResolution
	if len(wire.Payload) == 0 {
		return PendingInteraction{}, fmt.Errorf("交互 %s 缺少 payload", wire.InteractionID)
	}
	switch kind {
	case InteractionPermission:
		payload, parseErr := parsePermissionPayload(wire.Payload)
		if parseErr != nil {
			return PendingInteraction{}, parseErr
		}
		if payload.Kind != string(InteractionPermission) {
			return PendingInteraction{}, fmt.Errorf("交互 %s kind 与 payload 不一致", wire.InteractionID)
		}
		interaction.Permission = payload
	case InteractionUserInput:
		payload, parseErr := parseUserInputPayload(wire.Payload)
		if parseErr != nil {
			return PendingInteraction{}, parseErr
		}
		if payload.Kind != string(InteractionUserInput) {
			return PendingInteraction{}, fmt.Errorf("交互 %s kind 与 payload 不一致", wire.InteractionID)
		}
		interaction.UserInput = payload
	case InteractionWorkspaceHookReview:
		if autoResolution != nil {
			return PendingInteraction{}, fmt.Errorf("交互 %s 的 Hook 审查不允许 autoResolution", wire.InteractionID)
		}
		payload, parseErr := ParseWorkspaceHookReviewPayload(wire.Payload)
		if parseErr != nil {
			return PendingInteraction{}, parseErr
		}
		if payload.Kind != string(InteractionWorkspaceHookReview) {
			return PendingInteraction{}, fmt.Errorf("交互 %s kind 与 payload 不一致", wire.InteractionID)
		}
		if payload.InteractionID != wire.InteractionID {
			return PendingInteraction{}, fmt.Errorf("交互 %s 与 Hook 审查 payload id 不一致", wire.InteractionID)
		}
		interaction.HookReview = payload
	}
	return interaction, nil
}

func parseAutoResolution(wire *autoResolutionWire) (*InteractionAutoResolution, error) {
	if wire == nil {
		return nil, nil
	}
	state := InteractionAutoResolutionState(wire.State)
	result := &InteractionAutoResolution{State: state}
	switch state {
	case AutoResolutionHiddenGrace, AutoResolutionVisibleCountdown:
		if wire.StartedAt == nil || wire.VisibleAt == nil || wire.DeadlineAt == nil {
			return nil, fmt.Errorf("自动结束 %s 缺少计时字段", state)
		}
		result.StartedAt, result.VisibleAt, result.DeadlineAt = *wire.StartedAt, *wire.VisibleAt, *wire.DeadlineAt
		if result.DeadlineAt < result.VisibleAt || result.VisibleAt < result.StartedAt {
			return nil, fmt.Errorf("自动结束计时顺序非法")
		}
	case AutoResolutionSnoozed:
		if wire.StartedAt == nil || wire.SnoozedAt == nil {
			return nil, fmt.Errorf("自动结束 snoozed 缺少计时字段")
		}
		result.StartedAt, result.SnoozedAt = *wire.StartedAt, *wire.SnoozedAt
	default:
		return nil, fmt.Errorf("自动结束状态非法 %q", wire.State)
	}
	return result, nil
}

func parsePermissionPayload(raw []byte) (*PermissionRequest, error) {
	var wire permissionRequestWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, fmt.Errorf("解析权限载荷失败: %w", err)
	}
	options := make([]PermissionOption, 0, len(wire.Options))
	for _, option := range wire.Options {
		converted, err := permissionOptionOf(option)
		if err != nil {
			return nil, err
		}
		options = append(options, converted)
	}
	request := &PermissionRequest{
		Kind:       wire.Kind,
		ToolCallID: wire.ToolCallID,
		ToolName:   wire.ToolName,
		Summary:    wire.Summary,
		Detail:     wire.Detail,
		FreeText:   wire.FreeText,
		Origin:     originOf(wire.Origin),
		Display:    wire.Display,
		Options:    options,
	}
	if wire.FullAccessOption != nil {
		option, err := permissionOptionOf(*wire.FullAccessOption)
		if err != nil {
			return nil, err
		}
		request.FullAccessOption = &option
	}
	return request, nil
}

func permissionOptionOf(wire permissionOptionWire) (PermissionOption, error) {
	switch PermissionOptionKind(wire.Kind) {
	case PermissionAllowOnce, PermissionAllowAlways, PermissionDeny, PermissionCustom:
	default:
		return PermissionOption{}, fmt.Errorf("权限选项 kind 非法 %q", wire.Kind)
	}
	if strings.TrimSpace(wire.OptionID) == "" {
		return PermissionOption{}, fmt.Errorf("权限选项缺少 optionId")
	}
	return PermissionOption{OptionID: wire.OptionID, Label: wire.Label, Kind: PermissionOptionKind(wire.Kind)}, nil
}

func originOf(wire *interactionOriginWire) *InteractionOrigin {
	if wire == nil {
		return nil
	}
	return &InteractionOrigin{
		Kind: wire.Kind, AgentID: wire.AgentID, AgentType: wire.AgentType,
		ChildSessionID: wire.ChildSessionID, ChildTurnID: wire.ChildTurnID,
		Description: wire.Description, ParentSessionID: wire.ParentSessionID,
		ParentToolCallID: wire.ParentToolCallID, ParentTurnID: wire.ParentTurnID,
	}
}
