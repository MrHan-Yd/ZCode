package contracts

import (
	"fmt"
	"strings"
)

// 本文件是 ND10 右侧辅助面板的纯状态模型，对应
// packages/ui/src/lib/workspaceSidePane.ts 与 app-shell/sidePaneLayout.ts。
// 状态按 workspace 隔离；会话生命周期仍由 runtime 拥有，关闭标签不等于停止任务。

// SidePaneTabType 是右侧面板标签类型。
type SidePaneTabType string

const (
	SidePaneBashOutput        SidePaneTabType = "bash-output"
	SidePaneBrowser           SidePaneTabType = "browser"
	SidePaneGit               SidePaneTabType = "git"
	SidePaneCodeViewer        SidePaneTabType = "code-viewer"
	SidePaneTreemapping       SidePaneTabType = "treemapping"
	SidePaneWhiteboard        SidePaneTabType = "whiteboard"
	SidePaneModelTrajectory   SidePaneTabType = "model-trajectory"
	SidePaneDeveloperTools    SidePaneTabType = "developer-tools"
	SidePaneTerminal          SidePaneTabType = "terminal"
	SidePaneBrowserUse        SidePaneTabType = "browser-use"
	SidePaneSubagentSession   SidePaneTabType = "subagent-session"
	SidePaneSubagentDirectory SidePaneTabType = "subagent-directory"
	SidePaneSelectionSideChat SidePaneTabType = "selection-side-chat"
	SidePanePlanDetail        SidePaneTabType = "plan-detail"
	SidePaneWorkflowRun       SidePaneTabType = "workflow-run"
	SidePaneWorkflowRunDir    SidePaneTabType = "workflow-run-directory"
	SidePaneWorkflowActor     SidePaneTabType = "workflow-actor-session"
	SidePaneWorkflowWorkspace SidePaneTabType = "workflow-workspace"
	SidePaneWorkflowArtifact  SidePaneTabType = "workflow-artifact"
)

// IsValidSidePaneTabType 判断标签类型是否属于当前合同。
func IsValidSidePaneTabType(tabType SidePaneTabType) bool {
	switch tabType {
	case SidePaneBashOutput, SidePaneBrowser, SidePaneGit, SidePaneCodeViewer, SidePaneTreemapping,
		SidePaneWhiteboard, SidePaneModelTrajectory, SidePaneDeveloperTools, SidePaneTerminal,
		SidePaneBrowserUse, SidePaneSubagentSession, SidePaneSubagentDirectory,
		SidePaneSelectionSideChat, SidePanePlanDetail, SidePaneWorkflowRun,
		SidePaneWorkflowRunDir, SidePaneWorkflowActor, SidePaneWorkflowWorkspace,
		SidePaneWorkflowArtifact:
		return true
	default:
		return false
	}
}

// SidePaneTab 是标签的最小状态；具体内容由后续 ND 任务实现。
type SidePaneTab struct {
	ID              string          `json:"id"`
	Type            SidePaneTabType `json:"type"`
	OwnerTaskID     string          `json:"ownerTaskId,omitempty"`
	WorkspaceKey    string          `json:"workspaceKey,omitempty"`
	RemoteSessionID string          `json:"remoteSessionId,omitempty"`
	SessionID       string          `json:"sessionId,omitempty"`
	RootSessionID   string          `json:"rootSessionId,omitempty"`
	ParentSessionID string          `json:"parentSessionId,omitempty"`
	Title           string          `json:"title,omitempty"`
	// SourcePath 是 code-viewer 等来源标签的只读来源路径；空表示占位标签。
	SourcePath string `json:"sourcePath,omitempty"`
	// SourceType 是 ND24 来源判别；空表示按 SourcePath 推断（兼容旧布局）。
	SourceType PreviewSourceType `json:"sourceType,omitempty"`
	// LineAnchor 是打开时的定位行（1-based）；0 表示不定位。
	LineAnchor int `json:"lineAnchor,omitempty"`
	// WorkID 是 bash-output 标签指向的后台 work；标签只保存引用，不复制 work 状态。
	WorkID   string `json:"workId,omitempty"`
	OpenedAt int64  `json:"openedAt,omitempty"`
	Ordinal  int    `json:"ordinal,omitempty"`

	// ND30 workflow 标签身份：run/actor/artifact 是身份的一部分，不只是工具行。
	RunID           string `json:"runId,omitempty"`
	ToolCallID      string `json:"toolCallId,omitempty"`
	ArtifactID      string `json:"artifactId,omitempty"`
	WorkflowSiteID  string `json:"workflowSiteId,omitempty"`
	WorkflowOrdinal int64  `json:"workflowOrdinal,omitempty"`
	// FocusPhaseID 只用于打开时滚动到指定阶段，不参与身份。
	FocusPhaseID string `json:"focusPhaseId,omitempty"`
	// WorkflowVersion 是产物的初始版本；0 表示最新版，不参与身份。
	WorkflowVersion int64 `json:"workflowVersion,omitempty"`
}

// Validate 校验 id、类型与非草稿标签的必要归属。
func (t SidePaneTab) Validate() error {
	if strings.TrimSpace(t.ID) == "" {
		return fmt.Errorf("side pane 标签缺少 id")
	}
	if !IsValidSidePaneTabType(t.Type) {
		return fmt.Errorf("未知 side pane 标签类型 %q", t.Type)
	}
	return nil
}

// SidePaneState 是一个 workspace 的标签条状态。
type SidePaneState struct {
	Tabs        []SidePaneTab `json:"tabs"`
	ActiveTabID string        `json:"activeTabId"`
}

// SidePaneDraftOwnerKey 是草稿态的 owner key。
const SidePaneDraftOwnerKey = "__draft__"

// SidePaneOwnerKey 归一 owner：空 task 视为草稿。
func SidePaneOwnerKey(taskID string) string {
	if taskID == "" {
		return SidePaneDraftOwnerKey
	}
	return taskID
}

// SidePaneVisibilityScope 是当前 workspace 与 owner 的可见范围。
type SidePaneVisibilityScope struct {
	WorkspaceKey string
	OwnerTaskID  string
}

// IsWorkspaceGlobalSidePaneTab 判断标签是否跨 owner 共享。
func IsWorkspaceGlobalSidePaneTab(tab SidePaneTab) bool {
	switch tab.Type {
	case SidePaneGit, SidePaneDeveloperTools, SidePaneTreemapping:
		return true
	default:
		return false
	}
}

func sidePaneTabMatchesWorkspace(tab SidePaneTab, workspaceKey string) bool {
	return tab.WorkspaceKey == "" || tab.WorkspaceKey == workspaceKey
}

// IsSidePaneTabVisible 按原版 owner 规则判断标签是否属于当前范围。
func IsSidePaneTabVisible(tab SidePaneTab, scope SidePaneVisibilityScope) bool {
	if !sidePaneTabMatchesWorkspace(tab, scope.WorkspaceKey) {
		return false
	}
	if IsWorkspaceGlobalSidePaneTab(tab) {
		return true
	}
	switch tab.Type {
	case SidePaneBrowserUse:
		return tab.SessionID != "" && tab.SessionID == scope.OwnerTaskID
	case SidePaneSubagentSession, SidePaneSubagentDirectory, SidePaneBashOutput:
		return tab.RootSessionID == scope.OwnerTaskID
	case SidePaneSelectionSideChat, SidePanePlanDetail, SidePaneWorkflowRun,
		SidePaneWorkflowActor, SidePaneWorkflowWorkspace, SidePaneWorkflowArtifact:
		return tab.ParentSessionID == scope.OwnerTaskID
	default:
		return SidePaneOwnerKey(tab.OwnerTaskID) == SidePaneOwnerKey(scope.OwnerTaskID)
	}
}

// VisibleSidePaneTabs 返回当前范围内可见标签，保持原顺序。
func VisibleSidePaneTabs(tabs []SidePaneTab, scope SidePaneVisibilityScope) []SidePaneTab {
	visible := make([]SidePaneTab, 0, len(tabs))
	for _, tab := range tabs {
		if IsSidePaneTabVisible(tab, scope) {
			visible = append(visible, tab)
		}
	}
	return visible
}

// NormalizeSidePaneState 过滤隐藏类型并修正 active/ordinal；空状态返回 nil。
func NormalizeSidePaneState(state *SidePaneState) *SidePaneState {
	if state == nil {
		return nil
	}
	tabs := make([]SidePaneTab, 0, len(state.Tabs))
	for _, tab := range state.Tabs {
		// Treemapping 入口当前隐藏；恢复时在状态边界过滤。
		if tab.Type == SidePaneTreemapping {
			continue
		}
		tabs = append(tabs, tab)
	}
	if len(tabs) == 0 {
		return nil
	}
	tabs = migrateSelectionOrdinals(tabs)
	active := state.ActiveTabID
	if active != "" && !sidePaneContainsTab(tabs, active) {
		active = tabs[len(tabs)-1].ID
	}
	return &SidePaneState{Tabs: tabs, ActiveTabID: active}
}

func migrateSelectionOrdinals(tabs []SidePaneTab) []SidePaneTab {
	used := make(map[string]map[int]struct{})
	groupKey := func(tab SidePaneTab) string {
		return tab.WorkspaceKey + "\x00" + tab.ParentSessionID
	}
	for _, tab := range tabs {
		if tab.Type != SidePaneSelectionSideChat || tab.Ordinal <= 0 {
			continue
		}
		key := groupKey(tab)
		if used[key] == nil {
			used[key] = map[int]struct{}{}
		}
		used[key][tab.Ordinal] = struct{}{}
	}
	changed := false
	migrated := make([]SidePaneTab, len(tabs))
	for index, tab := range tabs {
		if tab.Type == SidePaneSelectionSideChat && tab.Ordinal <= 0 {
			key := groupKey(tab)
			if used[key] == nil {
				used[key] = map[int]struct{}{}
			}
			ordinal := 1
			for {
				if _, taken := used[key][ordinal]; !taken {
					break
				}
				ordinal++
			}
			used[key][ordinal] = struct{}{}
			tab.Ordinal = ordinal
			changed = true
		}
		migrated[index] = tab
	}
	if !changed {
		return tabs
	}
	return migrated
}
