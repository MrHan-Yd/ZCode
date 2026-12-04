package workbench

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND30 阶段 spine、待回答问题与产物清单。

func (v *View) workflowRunTimeline(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	sessionID string, live *contracts.WorkflowRunState, meta *contracts.WorkflowLaunchMeta) {
	if live == nil {
		v.hint(c, palette, "阶段与节点需要实时 run 投影；当前只能查看 Workspace 与产物。")
		return
	}
	graph := v.workflowGraphForRun(sessionID, live.ToolCallID, meta)
	if graph == nil && live.ResumedFrom != "" {
		// 设置轮的新 run 从被修订的 run 继承同一个脚本因果图。
		if predecessor := v.workflowLaunchForRun(sessionID, live.ResumedFrom, ""); predecessor != nil &&
			predecessor.Display != nil {
			graph = predecessor.Display.Graph
		}
	}
	model := contracts.BuildWorkflowTimeline(live, graph)
	v.workflowRunGraphSection(c, palette, tab, graph)
	for index := range model.Stations {
		station := &model.Stations[index]
		key := "phase:" + station.ID
		open := v.workflowSectionOpen(tab.ID, key, station.Visited || station.Status == contracts.WorkflowStepRunning)
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Text(c, contracts.WorkflowTimelineStatusLabel(station.Status)).
				FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(workflowTimelineColor(station.Status)))
			ui.Text(c, station.Name).Bold().
				FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForeground))
			counts := fmt.Sprintf("%d/%d 个 Actor", station.Settled, station.Total)
			if station.UnlistedActors > 0 {
				counts += fmt.Sprintf("（另有 %d 未列出）", station.UnlistedActors)
			}
			v.hint(c, palette, counts)
			if station.Rounds > 1 {
				v.hint(c, palette, fmt.Sprintf("⟳ %d", station.Rounds))
			}
			ui.Column(c).Fill()
			if len(station.Actors) > 0 || station.HasWorkspace {
				label := "展开"
				if open {
					label = "收起"
				}
				if controls.Button(c, controls.ButtonOptions{
					Label: label, Name: "展开阶段 " + station.Name, ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					v.setWorkflowSectionOpen(tab.ID, key, !open)
				}
			}
		})
		if !open {
			continue
		}
		if len(station.Actors) > 0 || station.HasWorkspace {
			ui.Row(c).FillWidth().Wrap().Gap(float32(tokens.Space1)).Children(func() {
				for _, actor := range station.Actors {
					label := actor.Name
					if label == "" {
						label = actorSiteKey(actor.SiteID, actor.Ordinal)
					}
					if actor.Asking {
						label += " ?"
					}
					if controls.Button(c, controls.ButtonOptions{
						Label: label, Name: "打开 Actor " + label, ParentRadius: tokens.RadiusLG,
						Variant: controls.ButtonSecondary, Palette: &palette,
					}) {
						v.openWorkflowActorTab(sessionID, live.RunID, actor.SiteID, actor.Ordinal,
							actor.SessionID, actor.Name)
					}
				}
				if station.HasWorkspace {
					if controls.Button(c, controls.ButtonOptions{
						Label: fmt.Sprintf("workspace · %d", station.WorkspaceNodes),
						Name:  "打开阶段 Workspace", ParentRadius: tokens.RadiusLG,
						Variant: controls.ButtonSecondary, Palette: &palette,
					}) {
						v.openWorkflowWorkspaceTab(sessionID, live.RunID, station.Name)
					}
				}
			})
		}
		v.workflowStationNodes(c, palette, tab, live, *station)
		for _, question := range station.Questions {
			v.workflowQuestionRow(c, palette, question, "")
		}
	}
	if len(model.OrphanQuestions) > 0 {
		ui.Divider(c)
		v.hint(c, palette, "未匹配 Actor 的问题")
		for _, question := range model.OrphanQuestions {
			asker := ""
			if question.ActorSiteID != "" && question.ActorOrdinal != nil {
				asker = actorSiteKey(question.ActorSiteID, *question.ActorOrdinal)
			}
			v.workflowQuestionRow(c, palette, question, asker)
		}
	}
}

func (v *View) workflowQuestionRow(c *ui.Context, palette theme.Palette,
	question contracts.WorkflowRunPendingQuestion, asker string) {
	ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).
		Padding(float32(tokens.Space2)).Radius(float32(tokens.RadiusMD)).
		Background(palette.MustColor(tokens.ColorSurface)).Children(func() {
		ui.Text(c, question.Question).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground))
		if question.Context != "" {
			v.hint(c, palette, truncateRunes(question.Context, 240))
		}
		line := "qid " + question.QID
		if asker != "" {
			line = asker + " · " + line
		} else if question.ActorName != "" {
			line = question.ActorName + " · " + line
		}
		if wait := workflowQuestionWaitLabel(question.AskedAt); wait != "" {
			line += " · " + wait
		}
		v.hint(c, palette, line)
		v.hint(c, palette, "由主代理回答；该面板只读。")
	})
}

func workflowQuestionWaitLabel(askedAt *int64) string {
	if askedAt == nil || *askedAt <= 0 {
		return ""
	}
	elapsed := time.Since(time.UnixMilli(*askedAt))
	if elapsed < 0 {
		elapsed = 0
	}
	switch {
	case elapsed < time.Minute:
		return "刚刚提问"
	case elapsed < time.Hour:
		return fmt.Sprintf("等待 %d 分钟", int(elapsed.Minutes()))
	case elapsed < 24*time.Hour:
		return fmt.Sprintf("等待 %d 小时", int(elapsed.Hours()))
	default:
		return fmt.Sprintf("等待 %d 天", int(elapsed.Hours()/24))
	}
}

func (v *View) workflowRunArtifactsSection(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	sessionID string, live *contracts.WorkflowRunState) {
	open := v.workflowSectionOpen(tab.ID, "artifacts", true)
	artifacts := []contracts.WorkflowRunArtifactSummary(nil)
	if live != nil {
		artifacts = live.Artifacts
	}
	if len(artifacts) == 0 && v.deps.Workflow != nil {
		if target, ok := v.workflowTarget(sessionID); ok {
			key := tab.ID + ":artifacts"
			trigger := "initial"
			if live != nil {
				trigger = fmt.Sprintf("seq:%d", live.LastEventSequence)
			}
			if v.state.workflow.triggers[key] != trigger {
				v.state.workflow.triggers[key] = trigger
				v.deps.Workflow.LoadArtifacts(target, tab.RunID)
			}
		}
		metadata := v.deps.Workflow.ArtifactsView(sessionID, tab.RunID)
		if metadata.Unavailable {
			v.hint(c, palette, "产物查询能力不可用。")
			return
		}
		if metadata.Error != "" {
			v.hint(c, palette, "读取产物失败："+metadata.Error)
		}
		if metadata.Loaded && len(metadata.Artifacts) > 0 {
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				ui.Text(c, fmt.Sprintf("产物 · %d", len(metadata.Artifacts))).Bold().
					FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
					TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
				ui.Column(c).Fill()
				label := "展开"
				if open {
					label = "收起"
				}
				if controls.Button(c, controls.ButtonOptions{
					Label: label, Name: "切换产物", ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					v.setWorkflowSectionOpen(tab.ID, "artifacts", !open)
				}
			})
			if open {
				for _, artifact := range metadata.Artifacts {
					v.workflowArtifactRow(c, palette, sessionID, tab.RunID, artifact.ID,
						workflowArtifactTitle(artifact), artifact.Kind, artifact.Version, artifact.ItemCount)
				}
			}
		}
		return
	}
	if len(artifacts) == 0 {
		return
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, fmt.Sprintf("产物 · %d", len(artifacts))).Bold().
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		ui.Column(c).Fill()
		label := "展开"
		if open {
			label = "收起"
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: label, Name: "切换产物", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.setWorkflowSectionOpen(tab.ID, "artifacts", !open)
		}
	})
	if !open {
		if primary := workflowPrimaryArtifact(artifacts); primary != nil {
			v.hint(c, palette, "交付物："+workflowArtifactSummaryTitle(*primary))
		}
		return
	}
	for _, artifact := range artifacts {
		v.workflowArtifactRow(c, palette, sessionID, tab.RunID, artifact.ID,
			workflowArtifactSummaryTitle(artifact), artifact.Kind, artifact.Version, int64Value(artifact.ItemCount))
	}
}

func (v *View) workflowArtifactRow(c *ui.Context, palette theme.Palette, sessionID, runID,
	artifactID, title, kind string, version, itemCount int64) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, workflowArtifactKindLabel(kind)).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		ui.Text(c, title).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground))
		detail := fmt.Sprintf("v%d", version)
		if itemCount > 0 {
			detail += fmt.Sprintf(" · %d 条", itemCount)
		}
		v.hint(c, palette, detail)
		ui.Column(c).Fill()
		if controls.Button(c, controls.ButtonOptions{
			Label: "打开", Name: "打开产物 " + title, ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.openWorkflowArtifactTab(sessionID, runID, artifactID, 0, title)
		}
	})
}

func workflowPrimaryArtifact(artifacts []contracts.WorkflowRunArtifactSummary) *contracts.WorkflowRunArtifactSummary {
	for index := range artifacts {
		if artifacts[index].Primary {
			return &artifacts[index]
		}
	}
	if len(artifacts) == 1 {
		return &artifacts[0]
	}
	return nil
}

func workflowArtifactSummaryTitle(artifact contracts.WorkflowRunArtifactSummary) string {
	if strings.TrimSpace(artifact.Title) != "" {
		return artifact.Title
	}
	return artifact.ID
}

// workflowLaunchForRun 在会话行中按 toolCallId / runId 找启动或设置轮元数据。
func (v *View) workflowLaunchForRun(sessionID, runID, toolCallID string) *contracts.WorkflowLaunchMeta {
	if v.deps.Commands == nil {
		return nil
	}
	rows, _, _ := v.deps.Commands.ConversationRows(sessionID)
	for _, row := range rows {
		meta := row.WorkflowLaunch
		if meta == nil {
			continue
		}
		if meta.RunID == runID || (toolCallID != "" && meta.ToolCallID == toolCallID) {
			return meta
		}
		if meta.Amend != nil && meta.Amend.PredecessorRunID == runID {
			return meta
		}
	}
	return nil
}

// workflowGraphForRun 先取启动元数据的图，再回落到 create_workflow 工具行。
func (v *View) workflowGraphForRun(sessionID, toolCallID string,
	meta *contracts.WorkflowLaunchMeta) *contracts.WorkflowCausalityGraph {
	if meta != nil && meta.Display != nil && meta.Display.Graph != nil {
		return meta.Display.Graph
	}
	if toolCallID == "" || v.deps.Commands == nil {
		return nil
	}
	rows, _, _ := v.deps.Commands.ConversationRows(sessionID)
	for _, row := range rows {
		if row.ToolCallID != toolCallID || row.Display == nil {
			continue
		}
		if row.Display.CausalityGraph != nil {
			return row.Display.CausalityGraph
		}
	}
	return nil
}
