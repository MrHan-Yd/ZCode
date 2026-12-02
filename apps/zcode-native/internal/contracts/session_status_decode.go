package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ND20 状态面严格解码。字段闭集与默认值对应 snapshot.ts/delta.ts；
// 非法状态拒绝整帧，未知可选字段保持向后兼容。

type modelSelectionWire struct {
	ProviderID string `json:"providerId"`
	ModelID    string `json:"modelId"`
	Options    *struct {
		ReasoningLevel string `json:"reasoningLevel"`
	} `json:"options"`
}

type sessionConfigWire struct {
	ModelSelection *modelSelectionWire `json:"modelSelection"`
	Provider       string              `json:"provider"`
	Model          string              `json:"model"`
	Thought        string              `json:"thought"`
	ThoughtLevels  []string            `json:"thoughtLevels"`
	FollowupMode   string              `json:"followupMode"`
	Mode           string              `json:"mode"`
	PlanEnabled    *bool               `json:"planEnabled"`
}

type actionAvailabilityWire struct {
	Allowed    bool   `json:"allowed"`
	ReasonCode string `json:"reasonCode"`
}

type availabilityWire struct {
	PauseGoal         actionAvailabilityWire `json:"pauseGoal"`
	ResumeGoal        actionAvailabilityWire `json:"resumeGoal"`
	SwitchModelConfig actionAvailabilityWire `json:"switchModelConfig"`
	SetFollowupMode   actionAvailabilityWire `json:"setFollowupMode"`
}

type activeWorkWire struct {
	Kind                  string  `json:"kind"`
	ForegroundExecutionID string  `json:"foregroundExecutionId"`
	StartedAt             float64 `json:"startedAt"`
}

type goalVerificationWire struct {
	Iteration   int64   `json:"iteration"`
	Outcome     string  `json:"outcome"`
	At          float64 `json:"at"`
	AnchorRowID *int64  `json:"anchorRowId"`
	Reason      string  `json:"reason"`
	NextAction  string  `json:"nextAction"`
}

type goalIterationWire struct {
	Iteration int64          `json:"iteration"`
	Items     []planItemWire `json:"items"`
	UpdatedAt float64        `json:"updatedAt"`
}

type goalWire struct {
	TargetID             string                 `json:"targetId"`
	Objective            string                 `json:"objective"`
	SummaryTitle         *string                `json:"summaryTitle"`
	TimeUsedSeconds      int64                  `json:"timeUsedSeconds"`
	ActiveRunStartedAtMs *int64                 `json:"activeRunStartedAtMs"`
	Status               string                 `json:"status"`
	Iteration            int64                  `json:"iteration"`
	Verifications        []goalVerificationWire `json:"verifications"`
	Iterations           []goalIterationWire    `json:"iterations"`
}

type planItemWire struct {
	ID      string `json:"id"`
	Content string `json:"content"`
	Status  string `json:"status"`
}

type planWire struct {
	Items     []planItemWire `json:"items"`
	UpdatedAt float64        `json:"updatedAt"`
}

type runningSubagentWire struct {
	ChildSessionID string   `json:"childSessionId"`
	AgentID        string   `json:"agentId"`
	ToolCallID     string   `json:"toolCallId"`
	SubagentType   string   `json:"subagentType"`
	Title          string   `json:"title"`
	Summary        string   `json:"summary"`
	Status         string   `json:"status"`
	StartedAt      *float64 `json:"startedAt"`
}

type subagentProjectionWire struct {
	Revision        int64                 `json:"revision"`
	ChildSessionIDs []string              `json:"childSessionIds"`
	Running         []runningSubagentWire `json:"running"`
	EndedTotal      int64                 `json:"endedTotal"`
}

type contextUsageWire struct {
	UsedTokens                 int64  `json:"usedTokens"`
	MaxTokens                  int64  `json:"maxTokens"`
	AutoCompactThresholdTokens *int64 `json:"autoCompactThresholdTokens"`
}

type usageWire struct {
	ContextWindow *contextUsageWire `json:"contextWindow"`
	Cumulative    struct {
		InputTokens  int64 `json:"inputTokens"`
		OutputTokens int64 `json:"outputTokens"`
		CacheRead    int64 `json:"cacheReadTokens"`
		CacheWrite   int64 `json:"cacheWriteTokens"`
	} `json:"cumulative"`
}

func parseSessionConfig(raw json.RawMessage) (SessionConfig, error) {
	if isEmptyRaw(raw) {
		return SessionConfig{}, nil
	}
	var wire sessionConfigWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return SessionConfig{}, fmt.Errorf("解析会话配置失败: %w", err)
	}
	config := SessionConfig{
		Provider:      strings.TrimSpace(wire.Provider),
		Model:         strings.TrimSpace(wire.Model),
		Thought:       strings.TrimSpace(wire.Thought),
		ThoughtLevels: append([]string(nil), wire.ThoughtLevels...),
		FollowupMode:  FollowupMode(wire.FollowupMode),
		Mode:          strings.TrimSpace(wire.Mode),
		PlanEnabled:   wire.PlanEnabled,
	}
	if config.Mode == "" {
		config.Mode = "build"
	}
	if wire.ModelSelection != nil {
		selection := DraftModelSelection{
			ProviderID: strings.TrimSpace(wire.ModelSelection.ProviderID),
			ModelID:    strings.TrimSpace(wire.ModelSelection.ModelID),
		}
		if wire.ModelSelection.Options != nil {
			selection.ReasoningLevel = strings.TrimSpace(wire.ModelSelection.Options.ReasoningLevel)
		}
		if selection.Validate() == nil {
			config.ModelSelection = &selection
		}
	}
	if err := config.Validate(); err != nil {
		return SessionConfig{}, err
	}
	return config, nil
}

func parseAvailability(raw json.RawMessage) (Availability, error) {
	if isEmptyRaw(raw) {
		// 旧快照没有可用性面：只放行非目标动作，目标动作保持禁用。
		return Availability{
			SwitchModelConfig: ActionAvailability{Allowed: true},
			SetFollowupMode:   ActionAvailability{Allowed: true},
		}, nil
	}
	var wire availabilityWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return Availability{}, fmt.Errorf("解析动作可用性失败: %w", err)
	}
	convert := func(item actionAvailabilityWire) ActionAvailability {
		return ActionAvailability{Allowed: item.Allowed, ReasonCode: item.ReasonCode}
	}
	return Availability{
		PauseGoal:         convert(wire.PauseGoal),
		ResumeGoal:        convert(wire.ResumeGoal),
		SwitchModelConfig: convert(wire.SwitchModelConfig),
		SetFollowupMode:   convert(wire.SetFollowupMode),
	}, nil
}

func parseGoalState(raw json.RawMessage) (*GoalState, error) {
	if isEmptyRaw(raw) || isJSONNull(raw) {
		return nil, nil
	}
	var wire goalWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, fmt.Errorf("解析目标状态失败: %w", err)
	}
	goal := &GoalState{
		TargetID:             wire.TargetID,
		Objective:            wire.Objective,
		TimeUsedSeconds:      wire.TimeUsedSeconds,
		ActiveRunStartedAtMs: wire.ActiveRunStartedAtMs,
		Status:               GoalStatus(wire.Status),
		Iteration:            wire.Iteration,
	}
	if wire.SummaryTitle != nil {
		goal.SummaryTitle = *wire.SummaryTitle
	}
	for _, verification := range wire.Verifications {
		switch verification.Outcome {
		case "pass", "notSatisfied", "failed":
		default:
			return nil, fmt.Errorf("非法目标验证结果 %q", verification.Outcome)
		}
		goal.Verifications = append(goal.Verifications, GoalVerification{
			Iteration: verification.Iteration, Outcome: verification.Outcome,
			At: verification.At, AnchorRowID: verification.AnchorRowID,
			Reason: verification.Reason, NextAction: verification.NextAction,
		})
	}
	for _, iteration := range wire.Iterations {
		items, err := planItemsOf(iteration.Items)
		if err != nil {
			return nil, err
		}
		goal.Iterations = append(goal.Iterations, GoalIteration{
			Iteration: iteration.Iteration, Items: items, UpdatedAt: iteration.UpdatedAt,
		})
	}
	if err := goal.Validate(); err != nil {
		return nil, err
	}
	return goal, nil
}

func parsePlanState(raw json.RawMessage) (*PlanState, error) {
	if isEmptyRaw(raw) || isJSONNull(raw) {
		return nil, nil
	}
	var wire planWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, fmt.Errorf("解析计划状态失败: %w", err)
	}
	items, err := planItemsOf(wire.Items)
	if err != nil {
		return nil, err
	}
	plan := &PlanState{Items: items, UpdatedAt: wire.UpdatedAt}
	if err := plan.Validate(); err != nil {
		return nil, err
	}
	return plan, nil
}

func planItemsOf(wires []planItemWire) ([]PlanItem, error) {
	items := make([]PlanItem, 0, len(wires))
	for _, item := range wires {
		items = append(items, PlanItem{
			ID: strings.TrimSpace(item.ID), Content: item.Content, Status: PlanItemStatus(item.Status),
		})
	}
	return items, nil
}

func parseSubagents(raw json.RawMessage) (*SubagentProjection, error) {
	if isEmptyRaw(raw) || isJSONNull(raw) {
		return nil, nil
	}
	var wire subagentProjectionWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, fmt.Errorf("解析子代理投影失败: %w", err)
	}
	if wire.Revision < 0 || wire.EndedTotal < 0 {
		return nil, fmt.Errorf("子代理投影计数不能为负")
	}
	projection := &SubagentProjection{
		Revision:        wire.Revision,
		ChildSessionIDs: append([]string(nil), wire.ChildSessionIDs...),
		EndedTotal:      wire.EndedTotal,
	}
	for _, running := range wire.Running {
		switch running.Status {
		case "running", "waiting", "blocked":
		default:
			return nil, fmt.Errorf("非法子代理状态 %q", running.Status)
		}
		if strings.TrimSpace(running.ChildSessionID) == "" {
			return nil, fmt.Errorf("运行中子代理缺少 childSessionId")
		}
		projection.Running = append(projection.Running, RunningSubagent{
			ChildSessionID: running.ChildSessionID, AgentID: running.AgentID,
			ToolCallID: running.ToolCallID, SubagentType: running.SubagentType,
			Title: running.Title, Summary: running.Summary, Status: running.Status,
			StartedAt: running.StartedAt,
		})
	}
	return projection, nil
}

func parseUsage(raw json.RawMessage) (Usage, error) {
	if isEmptyRaw(raw) {
		return Usage{}, nil
	}
	var wire usageWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return Usage{}, fmt.Errorf("解析会话用量失败: %w", err)
	}
	usage := Usage{
		InputTokens: wire.Cumulative.InputTokens, OutputTokens: wire.Cumulative.OutputTokens,
		CacheRead: wire.Cumulative.CacheRead, CacheWrite: wire.Cumulative.CacheWrite,
	}
	if wire.ContextWindow != nil {
		if wire.ContextWindow.UsedTokens < 0 || wire.ContextWindow.MaxTokens < 0 {
			return Usage{}, fmt.Errorf("上下文用量不能为负")
		}
		usage.ContextWindow = &ContextUsage{
			UsedTokens: wire.ContextWindow.UsedTokens, MaxTokens: wire.ContextWindow.MaxTokens,
			AutoCompactThresholdTokens: wire.ContextWindow.AutoCompactThresholdTokens,
		}
	}
	return usage, nil
}

func parseActiveWorks(raw json.RawMessage) ([]ActiveWork, error) {
	if isEmptyRaw(raw) {
		return nil, nil
	}
	var wires []activeWorkWire
	if err := json.Unmarshal(raw, &wires); err != nil {
		return nil, fmt.Errorf("解析活动执行失败: %w", err)
	}
	works := make([]ActiveWork, 0, len(wires))
	for _, wire := range wires {
		works = append(works, ActiveWork{
			Kind: wire.Kind, ForegroundExecutionID: wire.ForegroundExecutionID, StartedAt: wire.StartedAt,
		})
	}
	return works, nil
}

func isEmptyRaw(raw json.RawMessage) bool {
	return len(raw) == 0 || strings.TrimSpace(string(raw)) == ""
}

func isJSONNull(raw json.RawMessage) bool {
	return strings.TrimSpace(string(raw)) == "null"
}
