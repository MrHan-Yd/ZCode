package workbench

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func (v *View) conversationWorkflowCards(c *ui.Context, palette theme.Palette, sessionID string, turn conversationTurn) {
	seen := map[string]struct{}{}
	render := func(row contracts.ConversationRow) {
		meta := row.WorkflowLaunch
		if meta == nil {
			return
		}
		if _, ok := seen[meta.ToolCallID]; ok {
			return
		}
		seen[meta.ToolCallID] = struct{}{}
		if meta.IsSettingsAmendment() {
			v.workflowSettingsCard(c, palette, sessionID, meta)
			return
		}
		live, summary, _ := v.workflowRunForToolCall(sessionID, meta.ToolCallID)
		v.workflowRunCard(c, palette, sessionID, meta, live, summary)
	}
	if turn.Header != nil {
		render(*turn.Header)
	}
	for _, row := range turn.Inputs {
		render(row)
	}
}

func (v *View) workflowRunCard(c *ui.Context, palette theme.Palette, sessionID string,
	meta *contracts.WorkflowLaunchMeta, live *contracts.WorkflowRunState, summary *contracts.WorkflowRunSummary) {
	status := ""
	if live != nil {
		status = live.Status
	} else if summary != nil {
		status = summary.Status
	}
	ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).
		Padding(float32(tokens.Space2)).Radius(float32(tokens.RadiusMD)).
		Background(palette.MustColor(tokens.ColorSurface)).Children(func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Text(c, "工作流").Bold().
				FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForeground))
			ui.Text(c, workflowRunCardTitle(meta, live, summary)).
				FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForeground))
			if status != "" {
				v.hint(c, palette, contracts.WorkflowRunStatusLabel(status))
			}
			ui.Column(c).Fill()
			v.workflowRunCardActions(c, palette, sessionID, meta, live, summary)
		})
		if live != nil {
			total, settled := contracts.WorkflowRunStepCounts(live)
			line := fmt.Sprintf("%d/%d 步", settled, total)
			if live.CurrentPhase != "" {
				line += " · " + live.CurrentPhase
			}
			if len(live.Artifacts) > 0 {
				line += fmt.Sprintf(" · %d 个产物", len(live.Artifacts))
			}
			if len(live.PendingQuestions) > 0 {
				line += fmt.Sprintf(" · %d 个待回答", len(live.PendingQuestions))
			}
			v.hint(c, palette, line)
		} else {
			v.hint(c, palette, "实时状态不可用，详情从 journal 读取。")
		}
	})
}

func (v *View) workflowSettingsCard(c *ui.Context, palette theme.Palette, sessionID string, meta *contracts.WorkflowLaunchMeta) {
	changes := meta.SettingChanges()
	ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).
		Padding(float32(tokens.Space2)).Radius(float32(tokens.RadiusMD)).
		Background(palette.MustColor(tokens.ColorSurface)).Children(func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Text(c, "工作流配置已修订").Bold().
				FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForeground))
			for _, change := range changes {
				v.hint(c, palette, change.Label+"："+contracts.FormatWorkflowSettingChange(change))
			}
			ui.Column(c).Fill()
			target := meta.RunID
			if meta.Amend != nil && meta.Amend.PredecessorRunID != "" {
				target = meta.Amend.PredecessorRunID
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "查看运行", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.openWorkflowRunTab(sessionID, target, meta.ToolCallID, "")
			}
		})
	})
}

func (v *View) workflowRunCardActions(c *ui.Context, palette theme.Palette, sessionID string,
	meta *contracts.WorkflowLaunchMeta, live *contracts.WorkflowRunState, summary *contracts.WorkflowRunSummary) {
	runID := ""
	toolCallID := ""
	title := ""
	if meta != nil {
		runID, toolCallID, title = meta.RunID, meta.ToolCallID, meta.Name
	}
	status := ""
	if live != nil {
		runID = live.RunID
		status = live.Status
	} else if summary != nil {
		runID = summary.RunID
		status = summary.Status
	}
	if runID == "" {
		return
	}
	if controls.Button(c, controls.ButtonOptions{
		Label: "详情", Name: "打开工作流详情", ParentRadius: tokens.RadiusLG, Palette: &palette,
	}) {
		v.openWorkflowRunTab(sessionID, runID, toolCallID, title)
	}
	if live != nil && len(live.Artifacts) > 0 {
		primary := live.Artifacts[0]
		for _, artifact := range live.Artifacts {
			if artifact.Primary {
				primary = artifact
				break
			}
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "产物", Name: "打开工作流产物", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.openWorkflowArtifactTab(sessionID, runID, primary.ID, 0, primary.Title)
		}
	}
	if status == string(contracts.WorkflowRunRunning) && v.deps.Commands != nil {
		if controls.Button(c, controls.ButtonOptions{
			Label: "停止", Name: "停止工作流运行", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.workflowCancelRun(sessionID, runID)
		}
	}
}

func (v *View) workflowCancelRun(sessionID, runID string) {
	target, ok := v.workflowTarget(sessionID)
	if !ok {
		return
	}
	key := "run:" + runID
	v.state.workflow.notices[key] = "正在取消…"
	v.redraw()
	go func() {
		outcome, err := v.deps.Commands.CancelBackgroundWork(context.Background(), target, runID)
		v.state.workflow.notices[key] = workflowOutcomeNotice("取消", outcome, err)
		v.redraw()
	}()
}

func workflowOutcomeNotice(action string, outcome app.SubmitOutcome, err error) string {
	switch {
	case err != nil:
		return action + "失败：" + err.Error()
	case outcome.Status == app.SubmitAccepted || outcome.Status == app.SubmitCreated:
		return action + "已提交"
	case outcome.Status == app.SubmitNoop:
		return action + "无需处理"
	default:
		detail := outcome.Message
		if detail == "" {
			detail = outcome.ReasonCode
		}
		return action + "被拒绝：" + detail
	}
}

// conversationToolWorkflowCard 在 CreateWorkflow 工具行下方按 toolCallId 联接 run 卡。
func (v *View) conversationToolWorkflowCard(c *ui.Context, palette theme.Palette,
	sessionID string, row contracts.ConversationRow) {
	if row.Display == nil || row.Display.Kind != "create_workflow" || row.ToolCallID == "" {
		return
	}
	live, summary, ok := v.workflowRunForToolCall(sessionID, row.ToolCallID)
	if !ok {
		return
	}
	meta := &contracts.WorkflowLaunchMeta{ToolCallID: row.ToolCallID}
	if live != nil {
		meta.RunID = live.RunID
	} else {
		meta.RunID = summary.RunID
	}
	v.workflowRunCard(c, palette, sessionID, meta, live, summary)
}
