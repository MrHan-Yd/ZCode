package contracts

import (
	"fmt"
	"strings"
)

// ND20 会话状态面：配置、可用性、目标、计划、子代理、用量与活动执行。
// 全部字段来自 conversation snapshot/delta 的权威投影；本文件只做纯模型与校验，
// 不推导第二份运行事实。

// SessionConfig 是会话投影的运行配置。
//
// provider/model/thought 是 UI effective 投影；ModelSelection 是用户选择意图。
// UI 的“下一次提交意图”不得回写这里。
type SessionConfig struct {
	ModelSelection *DraftModelSelection
	Provider       string
	Model          string
	Thought        string
	ThoughtLevels  []string
	FollowupMode   FollowupMode
	Mode           string
	PlanEnabled    *bool
}

// Validate 校验配置闭集；空字段代表旧快照缺省。
func (c SessionConfig) Validate() error {
	if c.FollowupMode != "" && !IsValidFollowupMode(c.FollowupMode) {
		return fmt.Errorf("非法 followup 模式 %q", c.FollowupMode)
	}
	if c.Mode != "" && c.Mode != "auto" && !IsValidComposerMode(ComposerMode(c.Mode)) {
		return fmt.Errorf("非法会话模式 %q", c.Mode)
	}
	return nil
}

// EffectiveSelection 返回下一次提交可直接复用的选择：优先显式意图，其次运行配置。
// 缺少 provider/model 时返回 nil，不伪造默认模型。
func (c SessionConfig) EffectiveSelection() *CommandModelSelection {
	if c.ModelSelection != nil {
		selection := CommandModelSelection{
			ProviderID: c.ModelSelection.ProviderID,
			ModelID:    c.ModelSelection.ModelID,
		}
		if level := strings.TrimSpace(c.ModelSelection.ReasoningLevel); level != "" {
			selection.Options = &CommandSelectionOptions{ReasoningLevel: level}
		}
		if selection.Validate() == nil {
			return &selection
		}
	}
	if strings.TrimSpace(c.Provider) == "" || strings.TrimSpace(c.Model) == "" {
		return nil
	}
	selection := CommandModelSelection{ProviderID: c.Provider, ModelID: c.Model}
	if level := strings.TrimSpace(c.Thought); level != "" {
		selection.Options = &CommandSelectionOptions{ReasoningLevel: level}
	}
	return &selection
}

// ActionAvailability 是单个会话动作的可用性。
type ActionAvailability struct {
	Allowed    bool
	ReasonCode string
}

// Availability 是命令面关心的会话动作可用性。
type Availability struct {
	PauseGoal         ActionAvailability
	ResumeGoal        ActionAvailability
	SwitchModelConfig ActionAvailability
	SetFollowupMode   ActionAvailability
}

// Allows 判断动作是否放行；未知动作默认拒绝。
func (a Availability) Allows(action string) bool {
	switch action {
	case "pauseGoal":
		return a.PauseGoal.Allowed
	case "resumeGoal":
		return a.ResumeGoal.Allowed
	case "switchModelConfig":
		return a.SwitchModelConfig.Allowed
	case "setFollowupMode":
		return a.SetFollowupMode.Allowed
	default:
		return false
	}
}

// GoalStatus 是目标状态闭集。
type GoalStatus string

const (
	GoalActive       GoalStatus = "active"
	GoalPaused       GoalStatus = "paused"
	GoalVerifying    GoalStatus = "verifying"
	GoalVerified     GoalStatus = "verified"
	GoalNotSatisfied GoalStatus = "notSatisfied"
	GoalFailed       GoalStatus = "failed"
)

// IsValidGoalStatus 判断目标状态。
func IsValidGoalStatus(status GoalStatus) bool {
	switch status {
	case GoalActive, GoalPaused, GoalVerifying, GoalVerified, GoalNotSatisfied, GoalFailed:
		return true
	default:
		return false
	}
}

// GoalVerification 是一次目标验证结果。
type GoalVerification struct {
	Iteration   int64
	Outcome     string
	At          float64
	AnchorRowID *int64
	Reason      string
	NextAction  string
}

// GoalIteration 是一轮计划快照。
type GoalIteration struct {
	Iteration int64
	Items     []PlanItem
	UpdatedAt float64
}

// GoalState 是会话目标投影。
type GoalState struct {
	TargetID             string
	Objective            string
	SummaryTitle         string
	TimeUsedSeconds      int64
	ActiveRunStartedAtMs *int64
	Status               GoalStatus
	Iteration            int64
	Verifications        []GoalVerification
	Iterations           []GoalIteration
}

// Validate 校验目标闭集与计数。
func (g GoalState) Validate() error {
	if !IsValidGoalStatus(g.Status) {
		return fmt.Errorf("非法目标状态 %q", g.Status)
	}
	if g.TimeUsedSeconds < 0 || g.Iteration < 0 {
		return fmt.Errorf("目标计数不能为负")
	}
	return nil
}

// Pausable 判断当前是否可按“暂停”。
func (g GoalState) Pausable() bool {
	return g.Status == GoalActive || g.Status == GoalVerifying || g.Status == GoalNotSatisfied
}

// Paused 判断当前是否已暂停。
func (g GoalState) Paused() bool {
	return g.Status == GoalPaused
}

// PlanItemStatus 是计划项状态闭集。
type PlanItemStatus string

const (
	PlanPending    PlanItemStatus = "pending"
	PlanInProgress PlanItemStatus = "inProgress"
	PlanCompleted  PlanItemStatus = "completed"
)

// PlanItem 是计划中的一项。
type PlanItem struct {
	ID      string
	Content string
	Status  PlanItemStatus
}

// PlanState 是当前 TodoWrite 计划投影；顺序即权威展示顺序。
type PlanState struct {
	Items     []PlanItem
	UpdatedAt float64
}

// Validate 校验计划项字段与状态。
func (p PlanState) Validate() error {
	for _, item := range p.Items {
		if strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.Content) == "" {
			return fmt.Errorf("计划项缺少 id 或内容")
		}
		switch item.Status {
		case PlanPending, PlanInProgress, PlanCompleted:
		default:
			return fmt.Errorf("非法计划项状态 %q", item.Status)
		}
	}
	return nil
}

// RunningSubagent 是当前运行中的子代理。
type RunningSubagent struct {
	ChildSessionID string
	AgentID        string
	ToolCallID     string
	SubagentType   string
	Title          string
	Summary        string
	Status         string
	StartedAt      *float64
}

// CancelWorkID 返回可停止句柄：agentId 是 runtime taskId；缺失时为空。
func (s RunningSubagent) CancelWorkID() string {
	return strings.TrimSpace(s.AgentID)
}

// SubagentProjection 是子代理权威投影。
type SubagentProjection struct {
	Revision        int64
	ChildSessionIDs []string
	Running         []RunningSubagent
	EndedTotal      int64
}

// ContextUsage 是上下文窗口用量。
type ContextUsage struct {
	UsedTokens                 int64
	MaxTokens                  int64
	AutoCompactThresholdTokens *int64
}

// Usage 是会话 token 统计。
type Usage struct {
	ContextWindow *ContextUsage
	InputTokens   int64
	OutputTokens  int64
	CacheRead     int64
	CacheWrite    int64
}

// ActiveWork 是对外可见的活动执行。
type ActiveWork struct {
	Kind                  string
	ForegroundExecutionID string
	StartedAt             float64
}

// ForegroundExecutionID 返回投影中第一个非空前台执行 id。
func ForegroundExecutionID(works []ActiveWork) string {
	for _, work := range works {
		if id := strings.TrimSpace(work.ForegroundExecutionID); id != "" {
			return id
		}
	}
	return ""
}
