package workbench

import (
	"fmt"
	"strings"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/tokens"
)

// ND30 工作流视图：run 卡、侧栏标签打开/身份与本地展开态。
//
// 实时 run 来自 ND29 workflowRuns 投影；journal 查询只补全冷开/淘汰后的
// 详情与产物。这里不解析脚本，也不在 UI 侧推导 resumable/primary。

type workflowViewState struct {
	sections map[string]map[string]bool
	version  map[string]int64
	expanded map[string]bool
	notices  map[string]string
	triggers map[string]string
	settings map[string]*workflowSettingsViewState
}

type workflowSettingsViewState struct {
	open               bool
	initialized        bool
	model              string
	initialModel       string
	concurrency        string
	initialConcurrency string
	busy               bool
	notice             string
}

func newWorkflowViewState() workflowViewState {
	return workflowViewState{
		sections: map[string]map[string]bool{},
		version:  map[string]int64{},
		expanded: map[string]bool{},
		notices:  map[string]string{},
		triggers: map[string]string{},
		settings: map[string]*workflowSettingsViewState{},
	}
}

func (v *View) workflowSectionOpen(tabID, section string, fallback bool) bool {
	if values, ok := v.state.workflow.sections[tabID]; ok {
		if value, exists := values[section]; exists {
			return value
		}
	}
	return fallback
}

func (v *View) setWorkflowSectionOpen(tabID, section string, open bool) {
	if v.state.workflow.sections[tabID] == nil {
		v.state.workflow.sections[tabID] = map[string]bool{}
	}
	v.state.workflow.sections[tabID][section] = open
}

// workflowEnsure 只在触发键变化时发起一次查询，避免每帧重复请求。
func (v *View) workflowEnsure(key, trigger string, load func()) {
	if v.state.workflow.triggers[key] == trigger {
		return
	}
	v.state.workflow.triggers[key] = trigger
	load()
}

func (v *View) workflowRunTabID(sessionID, runID string) string {
	return "workflow-run:" + sessionID + ":" + runID
}

func (v *View) openWorkflowRunTab(sessionID, runID, toolCallID, title string) {
	if v.deps.Layout == nil || strings.TrimSpace(sessionID) == "" || strings.TrimSpace(runID) == "" {
		return
	}
	workspaceKey, _, ok := v.activeSidePaneScope()
	if !ok {
		return
	}
	if title == "" {
		title = "工作流运行"
	} else {
		title = "工作流 · " + title
	}
	v.deps.Layout.OpenSidePaneTab(workspaceKey, contracts.SidePaneTab{
		ID: v.workflowRunTabID(sessionID, runID), Type: contracts.SidePaneWorkflowRun,
		OwnerTaskID: sessionID, WorkspaceKey: workspaceKey, ParentSessionID: sessionID,
		SessionID: sessionID, RunID: runID, ToolCallID: toolCallID, Title: title,
	})
}

func (v *View) openWorkflowDirectoryTab(sessionID string) {
	if v.deps.Layout == nil || strings.TrimSpace(sessionID) == "" {
		return
	}
	workspaceKey, _, ok := v.activeSidePaneScope()
	if !ok {
		return
	}
	v.deps.Layout.OpenSidePaneTab(workspaceKey, contracts.SidePaneTab{
		ID: "workflow-run-directory:" + sessionID, Type: contracts.SidePaneWorkflowRunDir,
		OwnerTaskID: sessionID, WorkspaceKey: workspaceKey, ParentSessionID: sessionID,
		SessionID: sessionID, Title: "工作流目录",
	})
}

func (v *View) openWorkflowActorTab(sessionID, runID, siteID string, ordinal int64, actorSessionID, name string) {
	if v.deps.Layout == nil || strings.TrimSpace(sessionID) == "" || strings.TrimSpace(runID) == "" ||
		strings.TrimSpace(siteID) == "" {
		return
	}
	workspaceKey, _, ok := v.activeSidePaneScope()
	if !ok {
		return
	}
	label := "工作流 Actor"
	if name != "" {
		label = "Actor · " + name
	}
	v.deps.Layout.OpenSidePaneTab(workspaceKey, contracts.SidePaneTab{
		ID:   "workflow-actor:" + sessionID + ":" + runID + ":" + actorSiteKey(siteID, ordinal),
		Type: contracts.SidePaneWorkflowActor, OwnerTaskID: sessionID, WorkspaceKey: workspaceKey,
		ParentSessionID: sessionID, SessionID: actorSessionID, RunID: runID,
		WorkflowSiteID: siteID, WorkflowOrdinal: ordinal, Title: label,
	})
}

func (v *View) openWorkflowWorkspaceTab(sessionID, runID, focusPhase string) {
	if v.deps.Layout == nil || strings.TrimSpace(sessionID) == "" || strings.TrimSpace(runID) == "" {
		return
	}
	workspaceKey, _, ok := v.activeSidePaneScope()
	if !ok {
		return
	}
	v.deps.Layout.OpenSidePaneTab(workspaceKey, contracts.SidePaneTab{
		ID: "workflow-workspace:" + sessionID + ":" + runID, Type: contracts.SidePaneWorkflowWorkspace,
		OwnerTaskID: sessionID, WorkspaceKey: workspaceKey, ParentSessionID: sessionID,
		SessionID: sessionID, RunID: runID, FocusPhaseID: focusPhase, Title: "工作流 Workspace",
	})
}

func (v *View) openWorkflowArtifactTab(sessionID, runID, artifactID string, version int64, title string) {
	if v.deps.Layout == nil || strings.TrimSpace(sessionID) == "" || strings.TrimSpace(runID) == "" ||
		strings.TrimSpace(artifactID) == "" {
		return
	}
	workspaceKey, _, ok := v.activeSidePaneScope()
	if !ok {
		return
	}
	label := "工作流产物"
	if title != "" {
		label = "产物 · " + title
	}
	v.deps.Layout.OpenSidePaneTab(workspaceKey, contracts.SidePaneTab{
		ID:   "workflow-artifact:" + sessionID + ":" + runID + ":" + artifactID,
		Type: contracts.SidePaneWorkflowArtifact, OwnerTaskID: sessionID, WorkspaceKey: workspaceKey,
		ParentSessionID: sessionID, SessionID: sessionID, RunID: runID,
		ArtifactID: artifactID, WorkflowVersion: version, Title: label,
	})
}

func actorSiteKey(siteID string, ordinal int64) string {
	return siteID + "@" + formatOrdinal(ordinal)
}

func formatOrdinal(value int64) string {
	return fmt.Sprintf("%d", value)
}

// workflowRunStatusColor 把 run 五值状态映射到语义色。
func workflowRunStatusColor(status string) tokens.ColorRole {
	switch status {
	case "completed":
		return tokens.ColorSuccess
	case "errored", "stopped":
		return tokens.ColorDestructive
	case "running", "pending":
		return tokens.ColorWarning
	default:
		return tokens.ColorForegroundSubtle
	}
}

// workflowTimelineColor 把站点/药丸状态映射到语义色。
func workflowTimelineColor(status contracts.WorkflowTimelineStatus) tokens.ColorRole {
	switch status {
	case contracts.WorkflowStepDone:
		return tokens.ColorSuccess
	case contracts.WorkflowStepFailed:
		return tokens.ColorDestructive
	case contracts.WorkflowStepRunning:
		return tokens.ColorWarning
	default:
		return tokens.ColorForegroundSubtle
	}
}

func (v *View) workflowRunForToolCall(sessionID, toolCallID string) (*contracts.WorkflowRunState, *contracts.WorkflowRunSummary, bool) {
	if strings.TrimSpace(sessionID) == "" || strings.TrimSpace(toolCallID) == "" {
		return nil, nil, false
	}
	if v.deps.Commands != nil {
		if runs := v.deps.Commands.WorkflowRuns(sessionID); runs != nil {
			for index := range runs.Runs {
				run := &runs.Runs[index]
				if run.ToolCallID == toolCallID {
					return run, nil, true
				}
			}
		}
	}
	if v.deps.Workflow != nil {
		view := v.deps.Workflow.RunsView(sessionID)
		for index := range view.Runs {
			summary := &view.Runs[index]
			if summary.ToolCallID == toolCallID {
				return nil, summary, true
			}
		}
	}
	return nil, nil, false
}

func (v *View) workflowRunByID(sessionID, runID string) (*contracts.WorkflowRunState, *contracts.WorkflowRunSummary) {
	if v.deps.Commands != nil {
		if runs := v.deps.Commands.WorkflowRuns(sessionID); runs != nil {
			for index := range runs.Runs {
				if runs.Runs[index].RunID == runID {
					return &runs.Runs[index], nil
				}
			}
		}
	}
	if v.deps.Workflow != nil {
		view := v.deps.Workflow.RunsView(sessionID)
		for index := range view.Runs {
			if view.Runs[index].RunID == runID {
				return nil, &view.Runs[index]
			}
		}
	}
	return nil, nil
}

func workflowRunCardTitle(meta *contracts.WorkflowLaunchMeta, live *contracts.WorkflowRunState, summary *contracts.WorkflowRunSummary) string {
	if meta != nil && strings.TrimSpace(meta.Name) != "" {
		return meta.Name
	}
	if summary != nil && strings.TrimSpace(summary.Label) != "" {
		return summary.Label
	}
	if live != nil && strings.TrimSpace(live.RunID) != "" {
		return live.RunID
	}
	if meta != nil {
		return meta.RunID
	}
	return "工作流运行"
}

// conversationWorkflowCards 在工作流启动轮/设置轮渲染 run 卡。
func (v *View) workflowTarget(sessionID string) (contracts.AttachmentTarget, bool) {
	if strings.TrimSpace(sessionID) == "" {
		return contracts.AttachmentTarget{}, false
	}
	scope, ok := v.deps.Workspaces.ActiveScope()
	if !ok {
		return contracts.AttachmentTarget{}, false
	}
	return contracts.AttachmentTarget{
		WorkspacePath: scope.WorkspacePath, WorkspaceIdentity: scope.WorkspaceIdentity,
		SessionID: sessionID,
	}, true
}

// formatEpoch 把 journal 的 epoch 毫秒渲染成本地时间。
func formatEpoch(milliseconds int64) string {
	if milliseconds <= 0 {
		return ""
	}
	return time.UnixMilli(milliseconds).Format("2006-01-02 15:04")
}
