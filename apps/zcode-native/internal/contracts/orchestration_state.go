package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ND29 编排只读状态查询，对应
// packages/shared/src/zcode-protocol-v4/orchestration-state.ts。
//
// run/step 的写入权威仍是 CLI 的 OrchestrationRunStore；这里只是 UI 投影。

// OrchestrationRunStatusProjection 是 run 状态闭集。
type OrchestrationRunStatusProjection string

const (
	OrchestrationRunPending     OrchestrationRunStatusProjection = "pending"
	OrchestrationRunRunning     OrchestrationRunStatusProjection = "running"
	OrchestrationRunCompleted   OrchestrationRunStatusProjection = "completed"
	OrchestrationRunFailed      OrchestrationRunStatusProjection = "failed"
	OrchestrationRunCancelled   OrchestrationRunStatusProjection = "cancelled"
	OrchestrationRunInterrupted OrchestrationRunStatusProjection = "interrupted"
)

func isValidOrchestrationRunStatus(status string) bool {
	switch OrchestrationRunStatusProjection(status) {
	case OrchestrationRunPending, OrchestrationRunRunning, OrchestrationRunCompleted,
		OrchestrationRunFailed, OrchestrationRunCancelled, OrchestrationRunInterrupted:
		return true
	default:
		return false
	}
}

func isValidOrchestrationStepStatus(status string) bool {
	switch status {
	case "pending", "running", "completed", "failed", "blocked", "cancelled", "interrupted":
		return true
	default:
		return false
	}
}

// OrchestrationConfigState 是会话运行时编排配置。
type OrchestrationConfigState struct {
	Enabled        bool     `json:"enabled"`
	Team           []string `json:"team"`
	MaxConcurrency int      `json:"maxConcurrency"`
}

// Validate 校验配置形状；空团队允许（经典模式），上限与协议一致。
func (c OrchestrationConfigState) Validate() error {
	if len(c.Team) > OrchestrationMaxTeamSize {
		return fmt.Errorf("编排配置团队超过 %d 个角色", OrchestrationMaxTeamSize)
	}
	for _, role := range c.Team {
		name := strings.TrimSpace(role)
		if name == "" || len(name) > OrchestrationMaxRoleLength {
			return fmt.Errorf("编排配置包含非法角色")
		}
	}
	if c.MaxConcurrency < 1 || c.MaxConcurrency > OrchestrationMaxConcurrency {
		return fmt.Errorf("编排配置并发必须在 1..%d 之间", OrchestrationMaxConcurrency)
	}
	return nil
}

// OrchestrationStepProjection 是一个 step 的只读状态。
type OrchestrationStepProjection struct {
	StepID         string   `json:"stepId"`
	Title          string   `json:"title"`
	Role           string   `json:"role"`
	Status         string   `json:"status"`
	DependsOn      []string `json:"dependsOn"`
	Attempts       int64    `json:"attempts"`
	StartedAt      *int64   `json:"startedAt,omitempty"`
	EndedAt        *int64   `json:"endedAt,omitempty"`
	Error          string   `json:"error,omitempty"`
	ChildSessionID string   `json:"childSessionId,omitempty"`
	ArtifactURI    string   `json:"artifactUri,omitempty"`
}

// OrchestrationRunProjection 是一条编排 run。
type OrchestrationRunProjection struct {
	RunID          string                        `json:"runId"`
	PlanID         string                        `json:"planId"`
	Revision       int64                         `json:"revision"`
	Generation     int64                         `json:"generation"`
	Status         string                        `json:"status"`
	Team           []string                      `json:"team"`
	MaxConcurrency int                           `json:"maxConcurrency"`
	StartedAt      int64                         `json:"startedAt"`
	UpdatedAt      int64                         `json:"updatedAt"`
	Active         bool                          `json:"active"`
	Steps          []OrchestrationStepProjection `json:"steps"`
}

// OrchestrationStateResult 是 v4/conversation/orchestrationState 的结果。
type OrchestrationStateResult struct {
	Config OrchestrationConfigState     `json:"config"`
	Runs   []OrchestrationRunProjection `json:"runs"`
}

// OrchestrationStateParams 是查询入参。
type OrchestrationStateParams struct {
	SessionID string `json:"sessionId"`
	Limit     *int   `json:"limit,omitempty"`
}

// Validate 校验 sessionId 与限额。
func (p OrchestrationStateParams) Validate() error {
	if strings.TrimSpace(p.SessionID) == "" {
		return fmt.Errorf("编排状态查询缺少 sessionId")
	}
	if p.Limit != nil && (*p.Limit < 1 || *p.Limit > MaxOrchestrationStateLimit) {
		return fmt.Errorf("编排状态查询 limit 必须在 1..%d 之间", MaxOrchestrationStateLimit)
	}
	return nil
}

type orchestrationRunWire struct {
	RunID          string                        `json:"runId"`
	PlanID         string                        `json:"planId"`
	Revision       int64                         `json:"revision"`
	Generation     int64                         `json:"generation"`
	Status         string                        `json:"status"`
	Team           []string                      `json:"team"`
	MaxConcurrency int                           `json:"maxConcurrency"`
	StartedAt      int64                         `json:"startedAt"`
	UpdatedAt      int64                         `json:"updatedAt"`
	Active         bool                          `json:"active"`
	Steps          []OrchestrationStepProjection `json:"steps"`
}

// ParseOrchestrationStateResult 严格解析查询结果。
func ParseOrchestrationStateResult(raw []byte) (OrchestrationStateResult, error) {
	var wire struct {
		Config OrchestrationConfigState `json:"config"`
		Runs   []orchestrationRunWire   `json:"runs"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return OrchestrationStateResult{}, fmt.Errorf("解析编排状态失败: %w", err)
	}
	if err := wire.Config.Validate(); err != nil {
		return OrchestrationStateResult{}, err
	}
	if len(wire.Runs) > MaxOrchestrationStateRuns {
		return OrchestrationStateResult{}, fmt.Errorf("编排状态超过 %d 条 run", MaxOrchestrationStateRuns)
	}
	result := OrchestrationStateResult{Config: wire.Config, Runs: make([]OrchestrationRunProjection, 0, len(wire.Runs))}
	seen := make(map[string]struct{}, len(wire.Runs))
	for _, item := range wire.Runs {
		run := OrchestrationRunProjection{
			RunID: item.RunID, PlanID: item.PlanID, Revision: item.Revision,
			Generation: item.Generation, Status: item.Status, Team: item.Team,
			MaxConcurrency: item.MaxConcurrency, StartedAt: item.StartedAt,
			UpdatedAt: item.UpdatedAt, Active: item.Active, Steps: item.Steps,
		}
		if err := run.validate(); err != nil {
			return OrchestrationStateResult{}, err
		}
		if _, ok := seen[run.RunID]; ok {
			return OrchestrationStateResult{}, fmt.Errorf("编排状态包含重复 runId %s", run.RunID)
		}
		seen[run.RunID] = struct{}{}
		result.Runs = append(result.Runs, run)
	}
	return result, nil
}

// CloneOrchestrationStateResult 深拷贝查询结果，避免 UI 读取与查询更新竞争。
func CloneOrchestrationStateResult(result OrchestrationStateResult) OrchestrationStateResult {
	clone := result
	clone.Config.Team = append([]string(nil), result.Config.Team...)
	clone.Runs = make([]OrchestrationRunProjection, len(result.Runs))
	for i, run := range result.Runs {
		clone.Runs[i] = run
		clone.Runs[i].Team = append([]string(nil), run.Team...)
		clone.Runs[i].Steps = make([]OrchestrationStepProjection, len(run.Steps))
		for j, step := range run.Steps {
			clone.Runs[i].Steps[j] = step
			clone.Runs[i].Steps[j].DependsOn = append([]string(nil), step.DependsOn...)
			if step.StartedAt != nil {
				value := *step.StartedAt
				clone.Runs[i].Steps[j].StartedAt = &value
			}
			if step.EndedAt != nil {
				value := *step.EndedAt
				clone.Runs[i].Steps[j].EndedAt = &value
			}
		}
	}
	return clone
}

func (r OrchestrationRunProjection) validate() error {
	if strings.TrimSpace(r.RunID) == "" || strings.TrimSpace(r.PlanID) == "" {
		return fmt.Errorf("编排 run 缺少身份")
	}
	if r.Revision < 0 || r.Generation < 0 || r.StartedAt < 0 || r.UpdatedAt < 0 {
		return fmt.Errorf("编排 run %s 数值非法", r.RunID)
	}
	if !isValidOrchestrationRunStatus(r.Status) {
		return fmt.Errorf("编排 run %s 状态非法 %q", r.RunID, r.Status)
	}
	if len(r.Team) > OrchestrationMaxTeamSize ||
		r.MaxConcurrency < 1 || r.MaxConcurrency > OrchestrationMaxConcurrency {
		return fmt.Errorf("编排 run %s 团队或并发非法", r.RunID)
	}
	if len(r.Steps) > MaxOrchestrationStateStepCount {
		return fmt.Errorf("编排 run %s step 超过上限", r.RunID)
	}
	seen := make(map[string]struct{}, len(r.Steps))
	for _, step := range r.Steps {
		if strings.TrimSpace(step.StepID) == "" || strings.TrimSpace(step.Title) == "" ||
			strings.TrimSpace(step.Role) == "" {
			return fmt.Errorf("编排 run %s step 缺少身份", r.RunID)
		}
		if !isValidOrchestrationStepStatus(step.Status) {
			return fmt.Errorf("编排 run %s step %s 状态非法", r.RunID, step.StepID)
		}
		if step.Attempts < 0 || len(step.Error) > MaxOrchestrationStateErrorMessageLen {
			return fmt.Errorf("编排 run %s step %s 字段非法", r.RunID, step.StepID)
		}
		if step.StartedAt != nil && *step.StartedAt < 0 {
			return fmt.Errorf("编排 run %s step %s startedAt 非法", r.RunID, step.StepID)
		}
		if step.EndedAt != nil && *step.EndedAt < 0 {
			return fmt.Errorf("编排 run %s step %s endedAt 非法", r.RunID, step.StepID)
		}
		if _, ok := seen[step.StepID]; ok {
			return fmt.Errorf("编排 run %s 重复 stepId %s", r.RunID, step.StepID)
		}
		seen[step.StepID] = struct{}{}
	}
	return nil
}
