package contracts

import "strings"

// 本文件对应 packages/ui/src/v4/workbenchSessionPlacement.ts：
// 把「在分屏打开某个 session」解析为聚焦、拆进现有 group、提升布局或新建 group。
// 只做纯判定，不修改任何状态。

// WorkbenchPlacementMode 区分右键/菜单与拖拽入口。
type WorkbenchPlacementMode string

const (
	// WorkbenchPlacementContextMenu 允许聚焦已存在目标。
	WorkbenchPlacementContextMenu WorkbenchPlacementMode = "context-menu"
	// WorkbenchPlacementDrag 只允许产生新拆分，已存在目标直接拒绝。
	WorkbenchPlacementDrag WorkbenchPlacementMode = "drag"
)

// WorkbenchSessionTarget 是待放置的 session。
type WorkbenchSessionTarget struct {
	WorkspaceScope PaneWorkspaceScope `json:"workspaceScope"`
	SessionID      string             `json:"sessionId"`
}

// Binding 返回 target 对应的 group 绑定。
func (t WorkbenchSessionTarget) Binding() WorkbenchSessionBinding {
	return WorkbenchSessionBinding{WorkspaceScope: t.WorkspaceScope, SessionID: t.SessionID}
}

// WorkbenchPlacementKind 是放置解析结果。
type WorkbenchPlacementKind string

const (
	PlacementBlocked         WorkbenchPlacementKind = "blocked"
	PlacementFocusGroup      WorkbenchPlacementKind = "focus-group"
	PlacementFocusPane       WorkbenchPlacementKind = "focus-pane"
	PlacementSplitGroup      WorkbenchPlacementKind = "split-group"
	PlacementSplitDraft      WorkbenchPlacementKind = "split-draft"
	PlacementCreateGroup     WorkbenchPlacementKind = "create-group"
	PlacementPromoteAndSplit WorkbenchPlacementKind = "promote-and-split"
)

// WorkbenchPlacement 是一次放置判定；PrimaryBinding 只在建组/提升时存在。
type WorkbenchPlacement struct {
	Kind           WorkbenchPlacementKind
	Binding        WorkbenchSessionBinding
	AnchorPaneID   string
	Side           PaneSplitSide
	PaneID         string
	PrimaryBinding *WorkbenchSessionBinding
}

// Allowed 判断该判定在给定入口模式下是否可执行。
func (p WorkbenchPlacement) Allowed(mode WorkbenchPlacementMode) bool {
	if p.Kind == PlacementBlocked {
		return false
	}
	if mode == WorkbenchPlacementDrag && strings.HasPrefix(string(p.Kind), "focus") {
		return false
	}
	return true
}

// ResolveWorkbenchPlacement 按当前 group 与 draft 布局解析放置路径。
func ResolveWorkbenchPlacement(groups WorkbenchGroupSnapshot, layout PaneLayoutSnapshot, shellBinding *WorkbenchSessionBinding, target WorkbenchSessionTarget, mode WorkbenchPlacementMode, anchorPaneID string, side PaneSplitSide) WorkbenchPlacement {
	binding := target.Binding()
	activeGroup, hasGroup := groups.ActiveGroup()
	focusedPaneID := EffectiveFocusedPaneID(layout)
	if hasGroup {
		focusedPaneID = EffectiveFocusedGroupPaneID(activeGroup)
	}
	if anchorPaneID == "" {
		anchorPaneID = focusedPaneID
	}
	placement := WorkbenchPlacement{
		Kind:         PlacementBlocked,
		Binding:      binding,
		AnchorPaneID: anchorPaneID,
		Side:         side,
	}

	var focusedBinding *WorkbenchSessionBinding
	if hasGroup {
		if active, ok := activeGroup.ActiveBinding(); ok {
			focusedBinding = &active
		}
	} else if focusedPaneID != PrimaryPaneID {
		if paneBinding, ok := layout.Panes[focusedPaneID]; ok && paneBinding.SessionID != "" {
			converted := WorkbenchSessionBinding{
				WorkspaceScope: paneBinding.WorkspaceScope,
				SessionID:      paneBinding.SessionID,
			}
			focusedBinding = &converted
		}
	}
	if focusedBinding == nil {
		focusedBinding = shellBinding
	}
	if focusedBinding != nil && focusedBinding.MatchesSession(target.WorkspaceScope, target.SessionID) {
		return placement
	}
	if groups.GroupIDForSession(target.WorkspaceScope, target.SessionID) != "" {
		placement.Kind = PlacementFocusGroup
		return placement
	}
	if paneID := FindPaneIDForSession(layout, target.WorkspaceScope, target.SessionID); paneID != "" {
		placement.Kind = PlacementFocusPane
		placement.PaneID = paneID
		return placement
	}
	if hasGroup && !workbenchGroupCanAddPane(activeGroup) {
		return placement
	}
	if !hasGroup && !CanAddPane(layout) {
		return placement
	}
	if hasGroup {
		placement.Kind = PlacementSplitGroup
		return placement
	}
	if shellBinding == nil || draftPrimaryOwnsLayout(layout, shellBinding) {
		placement.Kind = PlacementSplitDraft
		return placement
	}
	if len(layout.Panes) > 0 {
		placement.Kind = PlacementPromoteAndSplit
		placement.PrimaryBinding = shellBinding
		return placement
	}
	placement.Kind = PlacementCreateGroup
	placement.AnchorPaneID = PrimaryPaneID
	placement.PrimaryBinding = shellBinding
	return placement
}

func workbenchGroupCanAddPane(group WorkbenchGroup) bool {
	return CountPanes(paneLayoutOfGroup(group)) < MaxWorkbenchPanes
}

func draftPrimaryOwnsLayout(layout PaneLayoutSnapshot, shellBinding *WorkbenchSessionBinding) bool {
	if len(layout.Panes) == 0 {
		return false
	}
	if shellBinding == nil {
		return true
	}
	for _, binding := range layout.Panes {
		if binding.MatchesSession(shellBinding.WorkspaceScope, shellBinding.SessionID) {
			return true
		}
	}
	return false
}
