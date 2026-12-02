package workbench

import (
	"fmt"
	"strings"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/tokens"
)

// ND20 状态面板格式化：标签、计时与计划前缀。
// 纯函数，不持有视图状态。

func statusSummary(goal *contracts.GoalState, plan *contracts.PlanState, subagents *contracts.SubagentProjection, usage contracts.Usage) string {
	parts := make([]string, 0, 4)
	if goal != nil {
		parts = append(parts, "目标："+goalStatusLabel(goal.Status))
	}
	if plan != nil {
		done := 0
		for _, item := range plan.Items {
			if item.Status == contracts.PlanCompleted {
				done++
			}
		}
		parts = append(parts, fmt.Sprintf("计划 %d/%d", done, len(plan.Items)))
	}
	if subagents != nil && len(subagents.Running) > 0 {
		parts = append(parts, fmt.Sprintf("智能体 %d 运行", len(subagents.Running)))
	}
	if usage.ContextWindow != nil {
		parts = append(parts, fmt.Sprintf("上下文 %d/%d", usage.ContextWindow.UsedTokens, usage.ContextWindow.MaxTokens))
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " · ")
}

func goalElapsedSeconds(goal contracts.GoalState) int64 {
	elapsed := goal.TimeUsedSeconds
	if goal.ActiveRunStartedAtMs == nil {
		return elapsed
	}
	delta := (time.Now().UnixMilli() - *goal.ActiveRunStartedAtMs) / 1000
	if delta > 0 {
		elapsed += delta
	}
	return elapsed
}

func formatSeconds(seconds int64) string {
	if seconds < 60 {
		return fmt.Sprintf("%d 秒", seconds)
	}
	return fmt.Sprintf("%d 分 %d 秒", seconds/60, seconds%60)
}

func goalStatusLabel(status contracts.GoalStatus) string {
	switch status {
	case contracts.GoalActive:
		return "进行中"
	case contracts.GoalPaused:
		return "已暂停"
	case contracts.GoalVerifying:
		return "校验中"
	case contracts.GoalVerified:
		return "已完成"
	case contracts.GoalNotSatisfied:
		return "未完成"
	case contracts.GoalFailed:
		return "失败"
	default:
		return string(status)
	}
}

func goalVerificationLabel(outcome string) string {
	switch outcome {
	case "pass":
		return "通过"
	case "notSatisfied":
		return "未满足"
	case "failed":
		return "失败"
	default:
		return outcome
	}
}

func subagentStatusLabel(status string) string {
	switch status {
	case "running":
		return "运行中"
	case "waiting":
		return "等待"
	case "blocked":
		return "阻塞"
	default:
		return status
	}
}

func planItemPrefix(status contracts.PlanItemStatus) string {
	switch status {
	case contracts.PlanCompleted:
		return "[x] "
	case contracts.PlanInProgress:
		return "[>] "
	default:
		return "[ ] "
	}
}

func planItemColor(status contracts.PlanItemStatus) tokens.ColorRole {
	switch status {
	case contracts.PlanCompleted:
		return tokens.ColorSuccess
	case contracts.PlanInProgress:
		return tokens.ColorWarning
	default:
		return tokens.ColorForeground
	}
}

func availabilityHint(item contracts.ActionAvailability, known bool) string {
	if !known {
		return "会话状态未就绪"
	}
	if item.Allowed {
		return ""
	}
	if item.ReasonCode != "" {
		return item.ReasonCode
	}
	return "当前状态不允许"
}
