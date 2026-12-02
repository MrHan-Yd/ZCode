package app

import (
	"strings"

	"zcode-native/internal/contracts"
)

// ND20 状态面只读访问器：全部来自 ConversationProjection，不建立第二份缓存。
// 视图只在渲染线程读取，写路径仍由 SessionCommandController 统一持有。

func (c *SessionCommandController) projectionOf(sessionID string) *contracts.ConversationProjection {
	if c == nil || strings.TrimSpace(sessionID) == "" {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.projections[sessionID]
}

// SessionConfig 返回会话运行配置；缺失时 ok=false。
func (c *SessionCommandController) SessionConfig(sessionID string) (contracts.SessionConfig, bool) {
	if projection := c.projectionOf(sessionID); projection != nil {
		return projection.Config, true
	}
	return contracts.SessionConfig{}, false
}

// SessionAvailability 返回会话动作可用性。
func (c *SessionCommandController) SessionAvailability(sessionID string) (contracts.Availability, bool) {
	if projection := c.projectionOf(sessionID); projection != nil {
		return projection.Availability, true
	}
	return contracts.Availability{}, false
}

// Goal 返回当前目标；nil 表示没有目标。
func (c *SessionCommandController) Goal(sessionID string) *contracts.GoalState {
	projection := c.projectionOf(sessionID)
	if projection == nil || projection.Goal == nil {
		return nil
	}
	copied := *projection.Goal
	return &copied
}

// Plan 返回当前计划；nil 表示没有计划。
func (c *SessionCommandController) Plan(sessionID string) *contracts.PlanState {
	projection := c.projectionOf(sessionID)
	if projection == nil || projection.Plan == nil {
		return nil
	}
	copied := *projection.Plan
	copied.Items = append([]contracts.PlanItem(nil), projection.Plan.Items...)
	return &copied
}

// Subagents 返回子代理投影；nil 表示旧投影缺省。
func (c *SessionCommandController) Subagents(sessionID string) *contracts.SubagentProjection {
	projection := c.projectionOf(sessionID)
	if projection == nil || projection.Subagents == nil {
		return nil
	}
	copied := *projection.Subagents
	copied.ChildSessionIDs = append([]string(nil), projection.Subagents.ChildSessionIDs...)
	copied.Running = append([]contracts.RunningSubagent(nil), projection.Subagents.Running...)
	return &copied
}

// Usage 返回 token 用量快照。
func (c *SessionCommandController) Usage(sessionID string) contracts.Usage {
	if projection := c.projectionOf(sessionID); projection != nil {
		return projection.Usage
	}
	return contracts.Usage{}
}

// ActiveWorks 返回活动执行事实。
func (c *SessionCommandController) ActiveWorks(sessionID string) []contracts.ActiveWork {
	projection := c.projectionOf(sessionID)
	if projection == nil {
		return nil
	}
	return append([]contracts.ActiveWork(nil), projection.ActiveWorks...)
}

// ForegroundExecutionID 返回停止命令应携带的执行 id。
func (c *SessionCommandController) ForegroundExecutionID(sessionID string) string {
	return contracts.ForegroundExecutionID(c.ActiveWorks(sessionID))
}
