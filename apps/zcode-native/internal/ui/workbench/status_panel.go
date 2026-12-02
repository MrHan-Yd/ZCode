package workbench

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND20 会话状态面板：目标/计划/智能体/用量。
//
// 面板只读 app.SessionCommandController 的投影快照，折叠与自动展开是纯视图状态；
// 关闭面板不发送任何停止命令。自动展开规则对应 statusPanelSendAutoOpen.ts。

type statusPanelViewState struct {
	open     map[string]bool
	sections map[string]map[string]bool
	autoOpen map[string]bool
	notices  map[string]string
}

func newStatusPanelViewState() statusPanelViewState {
	return statusPanelViewState{
		open:     map[string]bool{},
		sections: map[string]map[string]bool{},
		autoOpen: map[string]bool{},
		notices:  map[string]string{},
	}
}

func statusKey(paneID, sessionID string) string {
	return paneID + "::" + sessionID
}

// markStatusAutoOpen 在提交被接纳后登记一次自动展开机会。
func (v *View) markStatusAutoOpen(paneID, sessionID string) {
	if paneID == "" || sessionID == "" {
		return
	}
	v.state.status.autoOpen[statusKey(paneID, sessionID)] = true
}

func statusAutoSections(goal *contracts.GoalState, plan *contracts.PlanState, subagents *contracts.SubagentProjection) map[string]bool {
	sections := map[string]bool{}
	if goal != nil && (goal.Status == contracts.GoalActive || goal.Status == contracts.GoalVerifying ||
		goal.Status == contracts.GoalNotSatisfied) {
		sections["goal"] = true
	}
	if plan != nil {
		for _, item := range plan.Items {
			if item.Status != contracts.PlanCompleted {
				sections["plan"] = true
				break
			}
		}
	}
	if subagents != nil && len(subagents.Running) > 0 {
		sections["agent"] = true
	}
	return sections
}

func (v *View) statusSectionOpen(key, section string, fallback bool) bool {
	if values, ok := v.state.status.sections[key]; ok {
		if value, exists := values[section]; exists {
			return value
		}
	}
	return fallback
}

func (v *View) setStatusSectionOpen(key, section string, open bool) {
	if v.state.status.sections[key] == nil {
		v.state.status.sections[key] = map[string]bool{}
	}
	v.state.status.sections[key][section] = open
}

// statusPanel 渲染状态卡片；无目标/计划/智能体/用量时不显示。
func (v *View) statusPanel(c *ui.Context, palette theme.Palette, paneID string, scope contracts.DraftScope, sessionID string, focused bool) {
	commands := v.deps.Commands
	if commands == nil || strings.TrimSpace(sessionID) == "" {
		return
	}
	goal := commands.Goal(sessionID)
	plan := commands.Plan(sessionID)
	subagents := commands.Subagents(sessionID)
	usage := commands.Usage(sessionID)
	if goal == nil && plan == nil && len(statusAutoSections(goal, plan, subagents)) == 0 &&
		usage.ContextWindow == nil {
		return
	}
	key := statusKey(paneID, sessionID)
	if v.state.status.autoOpen[key] {
		if len(statusAutoSections(goal, plan, subagents)) > 0 {
			v.state.status.open[key] = true
			delete(v.state.status.autoOpen, key)
		}
	}
	open := v.state.status.open[key]
	ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).
		Padding(float32(tokens.Space2)).
		Radius(float32(tokens.RadiusMD)).
		Background(palette.MustColor(tokens.ColorSurface)).Children(func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Text(c, "状态").Bold().
				FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForeground))
			v.hint(c, palette, statusSummary(goal, plan, subagents, usage))
			ui.Column(c).Fill()
			label := "展开"
			if open {
				label = "收起"
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: label, Name: "展开状态面板", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.state.status.open[key] = !open
			}
		})
		if !open {
			return
		}
		if notice := v.state.status.notices[key]; notice != "" {
			v.hint(c, palette, notice)
		}
		target := v.targetFor(scope)
		v.goalSection(c, palette, key, target, goal)
		v.planSection(c, palette, key, plan)
		v.subagentSection(c, palette, key, target, sessionID, subagents)
		v.usageSection(c, palette, usage)
	})
}

func (v *View) goalSection(c *ui.Context, palette theme.Palette, key string, target contracts.AttachmentTarget, goal *contracts.GoalState) {
	if goal == nil {
		return
	}
	open := v.statusSectionOpen(key, "goal", true)
	v.sectionHeader(c, palette, key, "goal", "目标", goalStatusLabel(goal.Status), open)
	if !open {
		return
	}
	ui.Text(c, goal.Objective).
		FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
		TextColor(palette.MustColor(tokens.ColorForeground))
	details := fmt.Sprintf("第 %d 轮 · 用时 %s", goal.Iteration, formatSeconds(goalElapsedSeconds(*goal)))
	if len(goal.Verifications) > 0 {
		last := goal.Verifications[len(goal.Verifications)-1]
		details += " · 最近验证 " + goalVerificationLabel(last.Outcome)
	}
	v.hint(c, palette, details)
	availability, hasAvailability := v.deps.Commands.SessionAvailability(target.SessionID)
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		if goal.Pausable() {
			allowed := hasAvailability && availability.PauseGoal.Allowed
			if controls.Button(c, controls.ButtonOptions{
				Label: "暂停目标", Name: "暂停目标", Disabled: !allowed,
				Tooltip:      availabilityHint(availability.PauseGoal, hasAvailability),
				ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.controlAction(key, "暂停目标", func(ctx context.Context) (app.SubmitOutcome, error) {
					return v.deps.Commands.PauseGoal(ctx, target)
				})
			}
		}
		if goal.Paused() {
			allowed := hasAvailability && availability.ResumeGoal.Allowed
			if controls.Button(c, controls.ButtonOptions{
				Label: "恢复目标", Name: "恢复目标", Disabled: !allowed,
				Tooltip:      availabilityHint(availability.ResumeGoal, hasAvailability),
				ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.controlAction(key, "恢复目标", func(ctx context.Context) (app.SubmitOutcome, error) {
					return v.deps.Commands.ResumeGoal(ctx, target)
				})
			}
		}
		if v.canStop(target.SessionID) {
			if controls.Button(c, controls.ButtonOptions{
				Label: "停止", Name: "停止当前执行", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.controlAction(key, "停止", func(ctx context.Context) (app.SubmitOutcome, error) {
					return v.deps.Commands.Stop(ctx, target)
				})
			}
		}
		ui.Column(c).Fill()
	})
}

func (v *View) planSection(c *ui.Context, palette theme.Palette, key string, plan *contracts.PlanState) {
	if plan == nil {
		return
	}
	open := v.statusSectionOpen(key, "plan", true)
	v.sectionHeader(c, palette, key, "plan", "计划", fmt.Sprintf("%d 项", len(plan.Items)), open)
	if !open {
		return
	}
	for _, item := range plan.Items {
		ui.Text(c, planItemPrefix(item.Status)+item.Content).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(planItemColor(item.Status)))
	}
}

func (v *View) subagentSection(c *ui.Context, palette theme.Palette, key string, target contracts.AttachmentTarget, sessionID string, subagents *contracts.SubagentProjection) {
	if subagents == nil || (len(subagents.Running) == 0 && subagents.EndedTotal == 0) {
		return
	}
	open := v.statusSectionOpen(key, "agent", false)
	label := fmt.Sprintf("%d 运行", len(subagents.Running))
	v.sectionHeader(c, palette, key, "agent", "智能体", label, open)
	if !open {
		return
	}
	for _, running := range subagents.Running {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Text(c, running.Title).
				FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForeground))
			v.hint(c, palette, running.SubagentType+" · "+subagentStatusLabel(running.Status))
			ui.Column(c).Fill()
			if controls.Button(c, controls.ButtonOptions{
				Label: "查看", Name: "查看子会话 " + running.Title, ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.openSubagentTab(sessionID, running.ChildSessionID, running.SubagentType, running.Title)
			}
			if running.CancelWorkID() != "" {
				if controls.Button(c, controls.ButtonOptions{
					Label: "停止", Name: "停止子代理 " + running.Title, ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					workID := running.CancelWorkID()
					v.controlAction(key, "停止子代理", func(ctx context.Context) (app.SubmitOutcome, error) {
						return v.deps.Commands.CancelBackgroundWork(ctx, target, workID)
					})
				}
			}
		})
	}
	if subagents.EndedTotal > 0 {
		v.hint(c, palette, fmt.Sprintf("已结束 %d 个子代理", subagents.EndedTotal))
	}
	if controls.Button(c, controls.ButtonOptions{
		Label: "子代理目录", Name: "打开子代理目录", ParentRadius: tokens.RadiusLG, Palette: &palette,
	}) {
		v.openSubagentDirectory(sessionID)
	}
}

func (v *View) usageSection(c *ui.Context, palette theme.Palette, usage contracts.Usage) {
	if usage.ContextWindow == nil {
		return
	}
	window := usage.ContextWindow
	percent := float64(0)
	if window.MaxTokens > 0 {
		percent = float64(window.UsedTokens) / float64(window.MaxTokens) * 100
	}
	ui.Text(c, fmt.Sprintf("上下文 %d / %d tokens（%.1f%%）", window.UsedTokens, window.MaxTokens, percent)).
		FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
		TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
}

func (v *View) sectionHeader(c *ui.Context, palette theme.Palette, key, section, title, trailing string, open bool) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, title).Bold().
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground))
		v.hint(c, palette, trailing)
		ui.Column(c).Fill()
		label := "展开"
		if open {
			label = "收起"
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: label, Name: "切换" + title, ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.setStatusSectionOpen(key, section, !open)
		}
	})
}

func (v *View) controlAction(key, label string, run func(context.Context) (app.SubmitOutcome, error)) {
	if v.deps.Commands == nil {
		return
	}
	v.state.status.notices[key] = label + "…"
	v.redraw()
	go func() {
		outcome, err := run(context.Background())
		switch {
		case err != nil:
			v.state.status.notices[key] = label + "失败：" + err.Error()
		case outcome.Status == app.SubmitAccepted || outcome.Status == app.SubmitCreated:
			v.state.status.notices[key] = label + "已提交"
		case outcome.Status == app.SubmitNoop:
			v.state.status.notices[key] = label + "无需处理"
		default:
			detail := outcome.Message
			if detail == "" {
				detail = outcome.ReasonCode
			}
			v.state.status.notices[key] = label + "被拒绝：" + detail
		}
		v.redraw()
	}()
}

func (v *View) canStop(sessionID string) bool {
	state, ok := v.deps.Commands.SessionState(sessionID)
	return ok && state.CanStop
}
