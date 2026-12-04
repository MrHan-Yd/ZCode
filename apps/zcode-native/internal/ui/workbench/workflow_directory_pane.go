package workbench

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND30 工作流目录：运行中/已结束分组；实时投影优先，journal 枚举补全冷开与淘汰。

func (v *View) workflowDirectoryPanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab) {
	sessionID := tab.SessionID
	ui.Column(c).Fill().FillWidth().Gap(float32(tokens.Space2)).
		Padding(float32(tokens.Space2)).Children(func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Text(c, "工作流目录").Bold().
				FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForeground))
			ui.Column(c).Fill()
			if controls.Button(c, controls.ButtonOptions{
				Label: "刷新", Name: "刷新工作流目录", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				if v.deps.Workflow != nil {
					if target, ok := v.workflowTarget(sessionID); ok {
						v.state.workflow.triggers[tab.ID] = "manual"
						v.deps.Workflow.LoadRuns(target, nil)
					}
				}
			}
		})
		if sessionID == "" {
			v.hint(c, palette, "该标签没有关联会话。")
			return
		}
		view := app.WorkflowRunsView{Unavailable: v.deps.Workflow == nil}
		if v.deps.Workflow != nil {
			view = v.deps.Workflow.RunsView(sessionID)
		}
		if !view.Loaded && !view.Loading && !view.Unavailable {
			if target, ok := v.workflowTarget(sessionID); ok {
				v.workflowEnsure(tab.ID, "initial", func() { v.deps.Workflow.LoadRuns(target, nil) })
			}
		}
		runs := mergeWorkflowRunList(view, liveWorkflowRuns(v, sessionID))
		if len(runs) == 0 {
			switch {
			case view.Loading:
				v.hint(c, palette, "正在读取 run 目录…")
			case view.Unavailable:
				v.hint(c, palette, "工作流目录能力不可用。")
			case view.Error != "":
				v.hint(c, palette, "读取 run 目录失败："+view.Error)
			default:
				v.hint(c, palette, "当前会话没有工作流运行。")
			}
		}
		var running, ended []contracts.WorkflowRunSummary
		for _, run := range runs {
			if run.Status == "running" || run.Status == "pending" {
				running = append(running, run)
			} else {
				ended = append(ended, run)
			}
		}
		render := func(title string, items []contracts.WorkflowRunSummary) {
			if len(items) == 0 {
				return
			}
			ui.Text(c, title).Bold().
				FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
			for _, run := range items {
				v.workflowDirectoryRow(c, palette, sessionID, run)
			}
		}
		ui.Scroll(c).Fill().FillWidth().Children(func() {
			render("运行中", running)
			render("已结束", ended)
		})
		if len(runs) >= contracts.WorkflowRunsQueryMax {
			v.hint(c, palette, "目录已截断，仅显示最近 64 条。")
		}
		if view.Error != "" && view.Loaded {
			v.hint(c, palette, "读取失败："+view.Error)
		}
	})
}

func (v *View) workflowDirectoryRow(c *ui.Context, palette theme.Palette, sessionID string, run contracts.WorkflowRunSummary) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, contracts.WorkflowRunStatusLabel(run.Status)).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(workflowRunStatusColor(run.Status)))
		label := run.Label
		if strings.TrimSpace(label) == "" {
			label = run.RunID
		}
		ui.Text(c, label).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground))
		detail := ""
		if run.StopReason != "" {
			detail = contracts.WorkflowStopReasonLabel(run.StopReason)
		} else if run.FailureCode != "" {
			detail = run.FailureCode
		}
		if detail != "" {
			v.hint(c, palette, detail)
		}
		ui.Column(c).Fill()
		if controls.Button(c, controls.ButtonOptions{
			Label: "打开", Name: "打开工作流 " + label, ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.openWorkflowRunTab(sessionID, run.RunID, run.ToolCallID, run.Label)
		}
	})
}

// liveWorkflowRuns 把实时投影转换成目录行，状态与 lineage 以实时为准。
func liveWorkflowRuns(v *View, sessionID string) []contracts.WorkflowRunSummary {
	if v.deps.Commands == nil {
		return nil
	}
	state := v.deps.Commands.WorkflowRuns(sessionID)
	if state == nil {
		return nil
	}
	runs := make([]contracts.WorkflowRunSummary, 0, len(state.Runs))
	for _, run := range state.Runs {
		runs = append(runs, contracts.WorkflowRunSummary{
			RunID: run.RunID, ToolCallID: run.ToolCallID, Status: run.Status,
			StopReason: run.StopReason, ResumedFrom: run.ResumedFrom,
			SupersededBy: run.SupersededBy, Resumable: run.Resumable,
		})
	}
	return runs
}

func mergeWorkflowRunList(journal app.WorkflowRunsView, live []contracts.WorkflowRunSummary) []contracts.WorkflowRunSummary {
	merged := make([]contracts.WorkflowRunSummary, 0, len(journal.Runs)+len(live))
	index := map[string]int{}
	for _, run := range live {
		index[run.RunID] = len(merged)
		merged = append(merged, run)
	}
	for _, run := range journal.Runs {
		if position, ok := index[run.RunID]; ok {
			existing := &merged[position]
			existing.Status = run.Status
			existing.StopReason = run.StopReason
			existing.Resumable = run.Resumable
			existing.FailureCode = run.FailureCode
			existing.FailureMessage = run.FailureMessage
			if existing.Label == "" {
				existing.Label = run.Label
			}
			if existing.ToolCallID == "" {
				existing.ToolCallID = run.ToolCallID
			}
			continue
		}
		index[run.RunID] = len(merged)
		merged = append(merged, run)
	}
	sort.SliceStable(merged, func(i, j int) bool {
		left, right := workflowRunRank(merged[i]), workflowRunRank(merged[j])
		if left != right {
			return left < right
		}
		leftTime, rightTime := int64Value(merged[i].UpdatedAt), int64Value(merged[j].UpdatedAt)
		if leftTime != rightTime {
			return leftTime > rightTime
		}
		return merged[i].RunID < merged[j].RunID
	})
	return merged
}

func workflowRunRank(run contracts.WorkflowRunSummary) int {
	if run.Status == "running" || run.Status == "pending" {
		return 0
	}
	return 1
}
