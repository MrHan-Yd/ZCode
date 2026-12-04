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

// ND30 run 详情：头部、lineage、结果、provenance、阶段 spine、待回答与产物。
//
// live workflowRuns 是实时权威；run 被淘汰/冷开时用 journal 摘要降级，
// 但不伪造阶段完成度。取消/恢复/配置一律回到命令面。

func (v *View) workflowRunPanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab) {
	sessionID := firstNonEmptyValue(tab.ParentSessionID, tab.SessionID)
	live, summary := v.workflowRunByID(sessionID, tab.RunID)
	if live == nil && summary == nil && v.deps.Workflow != nil {
		if target, ok := v.workflowTarget(sessionID); ok {
			key := tab.ID + ":runs"
			if v.state.workflow.triggers[key] == "" {
				v.state.workflow.triggers[key] = "initial"
				v.deps.Workflow.LoadRuns(target, nil)
			}
			view := v.deps.Workflow.RunsView(sessionID)
			if view.Loaded {
				for index := range view.Runs {
					if view.Runs[index].RunID == tab.RunID {
						summary = &view.Runs[index]
						break
					}
				}
			}
		}
	}
	meta := v.workflowLaunchForRun(sessionID, tab.RunID, tab.ToolCallID)
	title := workflowRunCardTitle(meta, live, summary)
	ui.Column(c).Fill().FillWidth().Gap(float32(tokens.Space2)).
		Padding(float32(tokens.Space2)).Children(func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Wrap().Children(func() {
			ui.Text(c, title).Bold().
				FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForeground))
			v.workflowRunActions(c, palette, tab, sessionID, meta, live, summary)
		})
		v.workflowRunSummaryLine(c, palette, live, summary)
		if notice := v.state.workflow.notices["run:"+tab.RunID]; notice != "" {
			v.hint(c, palette, notice)
		}
		if live == nil {
			v.hint(c, palette, "实时状态不可用（run 已被淘汰或冷开）；以下来自 journal。")
		}
		v.workflowRunLineage(c, palette, sessionID, live, summary)
		v.workflowRunResult(c, palette, live, summary)
		if live != nil {
			if notice := contracts.WorkflowRunTruncatedNotice(live); notice != "" {
				v.hint(c, palette, notice)
			}
		}
		v.workflowRunProvenance(c, palette, meta)
		if settings := v.state.workflow.settings[tab.ID]; settings != nil && settings.open {
			v.workflowRunSettingsForm(c, palette, tab, sessionID, live)
		}
		ui.Divider(c)
		ui.Scroll(c).Fill().FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			v.workflowRunTimeline(c, palette, tab, sessionID, live, meta)
			v.workflowRunArtifactsSection(c, palette, tab, sessionID, live)
		})
	})
}

func (v *View) workflowRunActions(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	sessionID string, meta *contracts.WorkflowLaunchMeta, live *contracts.WorkflowRunState,
	summary *contracts.WorkflowRunSummary) {
	configurable := live != nil && workflowRunConfigurable(live)
	if configurable {
		if controls.Button(c, controls.ButtonOptions{
			Label: "配置", Name: "配置工作流运行", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			settings := v.workflowSettingsState(tab.ID, live)
			settings.open = !settings.open
		}
	}
	resumable := false
	if live != nil {
		resumable = live.Resumable
	} else if summary != nil {
		resumable = summary.Resumable
	}
	if resumable {
		if controls.Button(c, controls.ButtonOptions{
			Label: "恢复", Name: "恢复工作流运行", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.workflowResumeRun(sessionID, tab.RunID, meta)
		}
	}
	if live != nil && live.Status == string(contracts.WorkflowRunRunning) {
		if controls.Button(c, controls.ButtonOptions{
			Label: "停止", Name: "停止工作流运行", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.workflowCancelRun(sessionID, tab.RunID)
		}
	}
	if controls.Button(c, controls.ButtonOptions{
		Label: "Workspace", Name: "打开工作流 Workspace", ParentRadius: tokens.RadiusLG, Palette: &palette,
	}) {
		v.openWorkflowWorkspaceTab(sessionID, tab.RunID, "")
	}
	if controls.Button(c, controls.ButtonOptions{
		Label: "全部运行", Name: "打开工作流目录", ParentRadius: tokens.RadiusLG, Palette: &palette,
	}) {
		v.openWorkflowDirectoryTab(sessionID)
	}
}

func (v *View) workflowSettingsState(tabID string, live *contracts.WorkflowRunState) *workflowSettingsViewState {
	state := v.state.workflow.settings[tabID]
	if state == nil {
		state = &workflowSettingsViewState{}
		v.state.workflow.settings[tabID] = state
	}
	if !state.initialized && live != nil {
		state.initialValues(live)
	}
	return state
}

func workflowRunConfigurable(live *contracts.WorkflowRunState) bool {
	if live == nil {
		return false
	}
	switch contracts.WorkflowRunStatus(live.Status) {
	case contracts.WorkflowRunPending, contracts.WorkflowRunRunning, contracts.WorkflowRunErrored:
		return true
	case contracts.WorkflowRunStopped:
		return live.SupersededBy == "" && live.StopReason != "superseded"
	default:
		return false
	}
}

func (v *View) workflowRunSummaryLine(c *ui.Context, palette theme.Palette,
	live *contracts.WorkflowRunState, summary *contracts.WorkflowRunSummary) {
	status, stopReason, runID := "", "", ""
	if live != nil {
		status, stopReason, runID = live.Status, live.StopReason, live.RunID
	} else if summary != nil {
		status, stopReason, runID = summary.Status, summary.StopReason, summary.RunID
	}
	if runID == "" {
		v.hint(c, palette, "未找到该工作流运行。")
		return
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Wrap().Children(func() {
		ui.Text(c, contracts.WorkflowRunStatusLabel(status)).Bold().
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(workflowRunStatusColor(status)))
		if reason := contracts.WorkflowStopReasonLabel(stopReason); reason != "" {
			v.hint(c, palette, reason)
		}
		if live != nil {
			total, settled := contracts.WorkflowRunStepCounts(live)
			v.hint(c, palette, fmt.Sprintf("%d/%d 步 · %d tokens", settled, total, live.Usage.SpentTokens))
			if label := contracts.WorkflowConcurrencyLabel(live); label != "" {
				v.hint(c, palette, label)
			}
		} else if summary != nil && summary.FailureCode != "" {
			v.hint(c, palette, summary.FailureCode)
		}
	})
	if stopReason == "superseded" && live != nil && live.SupersededBy != "" {
		v.hint(c, palette, "已被 run "+shortID(live.SupersededBy)+" 替代。")
	}
}

func (v *View) workflowRunLineage(c *ui.Context, palette theme.Palette, sessionID string,
	live *contracts.WorkflowRunState, summary *contracts.WorkflowRunSummary) {
	resumedFrom, supersededBy := "", ""
	if live != nil {
		resumedFrom, supersededBy = live.ResumedFrom, live.SupersededBy
	} else if summary != nil {
		resumedFrom, supersededBy = summary.ResumedFrom, summary.SupersededBy
	}
	if resumedFrom != "" {
		ui.Row(c).Gap(float32(tokens.Space2)).Children(func() {
			v.hint(c, palette, "修订自 "+shortID(resumedFrom))
			if controls.Button(c, controls.ButtonOptions{
				Label: "查看前驱", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.openWorkflowRunTab(sessionID, resumedFrom, "", "")
			}
		})
	}
	if supersededBy != "" {
		ui.Row(c).Gap(float32(tokens.Space2)).Children(func() {
			v.hint(c, palette, "已被 "+shortID(supersededBy)+" 替代")
			if controls.Button(c, controls.ButtonOptions{
				Label: "查看后继", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.openWorkflowRunTab(sessionID, supersededBy, "", "")
			}
		})
	}
}

func (v *View) workflowRunResult(c *ui.Context, palette theme.Palette,
	live *contracts.WorkflowRunState, summary *contracts.WorkflowRunSummary) {
	if live == nil {
		if summary != nil && summary.FailureMessage != "" {
			v.hint(c, palette, "失败："+truncateRunes(summary.FailureMessage, 400))
		}
		return
	}
	switch contracts.WorkflowRunStatus(live.Status) {
	case contracts.WorkflowRunCompleted:
		if live.ResultPreview != "" {
			v.hint(c, palette, "结果："+truncateRunes(live.ResultPreview, 400))
		} else {
			v.hint(c, palette, "运行已完成。")
		}
	case contracts.WorkflowRunErrored, contracts.WorkflowRunStopped:
		message := live.Error
		if message == "" {
			message = contracts.WorkflowStopReasonLabel(live.StopReason)
		}
		if message != "" {
			v.hint(c, palette, "错误："+truncateRunes(message, 400))
		}
	}
}

func (v *View) workflowRunProvenance(c *ui.Context, palette theme.Palette, meta *contracts.WorkflowLaunchMeta) {
	if meta == nil {
		return
	}
	if meta.IsSettingsAmendment() {
		v.hint(c, palette, "由你在设置中修订")
		for _, change := range meta.SettingChanges() {
			v.hint(c, palette, change.Label+"："+contracts.FormatWorkflowSettingChange(change))
		}
		return
	}
	caption := "由你发起"
	if meta.Scope == "global" {
		caption += " · 全局"
	} else if meta.Scope == "project" {
		caption += " · 项目"
	}
	v.hint(c, palette, caption)
	if meta.Description != "" {
		v.hint(c, palette, meta.Description)
	}
	for _, row := range contracts.FormatWorkflowArgs(meta.Args) {
		v.hint(c, palette, row[0]+"："+row[1])
	}
}

func (v *View) workflowResumeRun(sessionID, runID string, meta *contracts.WorkflowLaunchMeta) {
	target, ok := v.workflowTarget(sessionID)
	if !ok || v.deps.Commands == nil {
		return
	}
	var name *string
	if meta != nil && strings.TrimSpace(meta.Name) != "" {
		value := meta.Name
		name = &value
	}
	v.state.workflow.notices["run:"+runID] = "正在恢复…"
	v.redraw()
	go func() {
		outcome, err := v.deps.Commands.ResumeWorkflowRun(context.Background(), target, runID, name)
		notice := workflowOutcomeNotice("恢复", outcome, err)
		if outcome.Status == app.SubmitAccepted && outcome.RunID != "" && outcome.RunID != runID {
			notice += "，新 run " + shortID(outcome.RunID)
		}
		v.state.workflow.notices["run:"+runID] = notice
		v.redraw()
	}()
}
