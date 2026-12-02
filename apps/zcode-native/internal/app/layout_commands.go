package app

import (
	"time"

	"zcode-native/internal/contracts"
)

// SplitPane 在 anchor 后拆出 draft 或已绑定 session 的 pane。
func (c *LayoutController) SplitPane(anchorPaneID string, direction contracts.SplitDirection, scope contracts.PaneWorkspaceScope, sessionID string) bool {
	return c.mutateLayout(func(layout contracts.PaneLayoutSnapshot) contracts.PaneLayoutSnapshot {
		if scope.Validate() != nil || !contracts.IsValidSplitDirection(direction) {
			return layout
		}
		return contracts.SplitPaneAt(layout, anchorPaneID, direction, contracts.PaneBinding{
			WorkspaceScope: scope, SessionID: sessionID,
		})
	})
}

// SplitPaneAtSide 按方位拆出 pane。
func (c *LayoutController) SplitPaneAtSide(anchorPaneID string, side contracts.PaneSplitSide, scope contracts.PaneWorkspaceScope, sessionID string) bool {
	return c.mutateLayout(func(layout contracts.PaneLayoutSnapshot) contracts.PaneLayoutSnapshot {
		if scope.Validate() != nil || !contracts.IsValidPaneSplitSide(side) {
			return layout
		}
		return contracts.SplitPaneAtSide(layout, anchorPaneID, side, contracts.PaneBinding{
			WorkspaceScope: scope, SessionID: sessionID,
		})
	})
}

// FocusPane 聚焦 pane。
func (c *LayoutController) FocusPane(paneID string) bool {
	return c.mutateLayout(func(layout contracts.PaneLayoutSnapshot) contracts.PaneLayoutSnapshot {
		return contracts.FocusPane(layout, paneID)
	})
}

// ClosePane 关闭 pane；主面板与未知 pane no-op。
func (c *LayoutController) ClosePane(paneID string) bool {
	return c.mutateLayout(func(layout contracts.PaneLayoutSnapshot) contracts.PaneLayoutSnapshot {
		return contracts.ClosePane(layout, paneID)
	})
}

// SetSplitRatio 更新分割占比。
func (c *LayoutController) SetSplitRatio(splitID string, ratio float64) bool {
	return c.mutateLayout(func(layout contracts.PaneLayoutSnapshot) contracts.PaneLayoutSnapshot {
		return contracts.SetSplitNodeRatio(layout, splitID, ratio)
	})
}

// BindPaneSession 给 draft pane 绑定首发后的 session。
func (c *LayoutController) BindPaneSession(paneID, sessionID string) bool {
	return c.mutateLayout(func(layout contracts.PaneLayoutSnapshot) contracts.PaneLayoutSnapshot {
		return contracts.BindPaneSession(layout, paneID, sessionID)
	})
}

// BindDraftLeafSession 给尚无 binding 的叶 pane（初始 primary 或新拆 draft）绑定首发 session。
func (c *LayoutController) BindDraftLeafSession(paneID string, scope contracts.PaneWorkspaceScope, sessionID string) bool {
	return c.mutateLayout(func(layout contracts.PaneLayoutSnapshot) contracts.PaneLayoutSnapshot {
		if scope.Validate() != nil || sessionID == "" {
			return layout
		}
		return contracts.BindDraftLeafSession(layout, paneID, contracts.PaneBinding{
			WorkspaceScope: scope, SessionID: sessionID,
		})
	})
}

// ReplacePaneBinding 原位替换 pane 的 workspace/session。
func (c *LayoutController) ReplacePaneBinding(paneID string, scope contracts.PaneWorkspaceScope, sessionID string) bool {
	return c.mutateLayout(func(layout contracts.PaneLayoutSnapshot) contracts.PaneLayoutSnapshot {
		if scope.Validate() != nil {
			return layout
		}
		return contracts.ReplacePaneBinding(layout, paneID, contracts.PaneBinding{
			WorkspaceScope: scope, SessionID: sessionID,
		})
	})
}

// RebindPaneSession 原位切换 pane 会话（含 primary），用于分叉后进入 child。
func (c *LayoutController) RebindPaneSession(paneID string, scope contracts.PaneWorkspaceScope, sessionID string) bool {
	return c.mutateLayout(func(layout contracts.PaneLayoutSnapshot) contracts.PaneLayoutSnapshot {
		if scope.Validate() != nil || sessionID == "" {
			return layout
		}
		return contracts.RebindPaneSession(layout, paneID, contracts.PaneBinding{
			WorkspaceScope: scope, SessionID: sessionID,
		})
	})
}

// OpenSessionInNewPane 已存在则聚焦，否则拆分焦点 pane。
func (c *LayoutController) OpenSessionInNewPane(scope contracts.PaneWorkspaceScope, sessionID string) bool {
	return c.mutateLayout(func(layout contracts.PaneLayoutSnapshot) contracts.PaneLayoutSnapshot {
		if scope.Validate() != nil || sessionID == "" {
			return layout
		}
		return contracts.OpenSessionInNewPane(layout, scope, sessionID)
	})
}

// ConfirmRestoredPane 清除恢复待验证标记；需由真实 session 事实驱动。
func (c *LayoutController) ConfirmRestoredPane(paneID string) bool {
	return c.mutateLayout(func(layout contracts.PaneLayoutSnapshot) contracts.PaneLayoutSnapshot {
		return contracts.ConfirmRestoredPaneSession(layout, paneID)
	})
}

// FocusGroupPane 聚焦 group 内 pane 并激活该 group。
func (c *LayoutController) FocusGroupPane(groupID, paneID string) bool {
	return c.mutateGroups(func(groups contracts.WorkbenchGroupSnapshot) contracts.WorkbenchGroupSnapshot {
		group, ok := groups.Group(groupID)
		if !ok {
			return groups
		}
		focused := contracts.FocusWorkbenchGroupPane(group, paneID, nowMillis())
		if focused.FocusedPaneID == group.FocusedPaneID && groups.ActiveGroupID == groupID {
			return groups
		}
		return contracts.ReplaceWorkbenchGroupInSnapshot(groups, focused)
	})
}

// CloseGroupPane 关闭 group 内 pane；外壳不足两个 pane 时解散。
func (c *LayoutController) CloseGroupPane(groupID, paneID string) bool {
	return c.mutateGroups(func(groups contracts.WorkbenchGroupSnapshot) contracts.WorkbenchGroupSnapshot {
		group, ok := groups.Group(groupID)
		if !ok {
			return groups
		}
		next, keep := contracts.CloseWorkbenchGroupPane(group, paneID, nowMillis())
		if !keep {
			return contracts.RemoveWorkbenchGroupInSnapshot(groups, groupID)
		}
		if next.Root == group.Root {
			return groups
		}
		return contracts.ReplaceWorkbenchGroupInSnapshot(groups, next)
	})
}

// BindGroupPaneSession 给 group 内 pane 绑定 session。
func (c *LayoutController) BindGroupPaneSession(groupID, paneID, sessionID string) bool {
	return c.mutateGroups(func(groups contracts.WorkbenchGroupSnapshot) contracts.WorkbenchGroupSnapshot {
		return contracts.BindPaneSessionInSnapshot(groups, groupID, paneID, sessionID, nowMillis())
	})
}

// ConfirmRestoredGroupPane 清除 group 的恢复待验证标记。
func (c *LayoutController) ConfirmRestoredGroupPane(groupID, paneID string) bool {
	return c.mutateGroups(func(groups contracts.WorkbenchGroupSnapshot) contracts.WorkbenchGroupSnapshot {
		group, ok := groups.Group(groupID)
		if !ok {
			return groups
		}
		confirmed := contracts.ConfirmRestoredWorkbenchGroupPane(group, paneID)
		if confirmed.PrimaryBinding == group.PrimaryBinding && groups.ActiveGroupID == groupID {
			return groups
		}
		return contracts.ReplaceWorkbenchGroupInSnapshot(groups, confirmed)
	})
}

// SplitSessionIntoGroup 把 session 拆进 active group 或新建 group。
func (c *LayoutController) SplitSessionIntoGroup(anchorPaneID string, side contracts.PaneSplitSide, binding contracts.WorkbenchSessionBinding, fallback *contracts.WorkbenchSessionBinding) bool {
	return c.mutateGroups(func(groups contracts.WorkbenchGroupSnapshot) contracts.WorkbenchGroupSnapshot {
		return contracts.SplitSessionIntoSnapshot(groups, anchorPaneID, side, binding, fallback, nowMillis())
	})
}

// PromotePaneLayoutToGroup 把当前 draft 布局提升为 group。
func (c *LayoutController) PromotePaneLayoutToGroup(primary contracts.WorkbenchSessionBinding) bool {
	c.mu.Lock()
	layout := copyPaneLayout(c.layout)
	groups := copyGroups(c.groups)
	c.mu.Unlock()
	next := contracts.PromotePaneLayoutToGroupSnapshot(groups, primary, layout, nowMillis())
	if sameGroups(groups, next) {
		return false
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	c.groups = next
	c.layout = contracts.InitialPaneLayout()
	c.mutated = true
	notify := c.notify
	c.mu.Unlock()
	c.signalSave()
	if notify != nil {
		notify()
	}
	return true
}

// DeactivateActiveGroup 清除 active group，不删除 group。
func (c *LayoutController) DeactivateActiveGroup() bool {
	return c.mutateGroups(func(groups contracts.WorkbenchGroupSnapshot) contracts.WorkbenchGroupSnapshot {
		if groups.ActiveGroupID == "" {
			return groups
		}
		groups.ActiveGroupID = ""
		return groups
	})
}

// PlaceSession 按原版入口规则把 session 放入分屏。
func (c *LayoutController) PlaceSession(shellBinding *contracts.WorkbenchSessionBinding, target contracts.WorkbenchSessionTarget, mode contracts.WorkbenchPlacementMode, anchorPaneID string, side contracts.PaneSplitSide) bool {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	placement := contracts.ResolveWorkbenchPlacement(c.groups, c.layout, shellBinding, target, mode, anchorPaneID, side)
	if !placement.Allowed(mode) {
		c.mu.Unlock()
		return false
	}
	layout := c.layout
	groups := c.groups
	switch placement.Kind {
	case contracts.PlacementFocusGroup:
		groups = contracts.FocusSessionInSnapshot(groups, placement.Binding, nowMillis())
	case contracts.PlacementFocusPane:
		layout = contracts.FocusPane(layout, placement.PaneID)
		groups = contracts.FocusSessionInSnapshot(groups, placement.Binding, nowMillis())
	case contracts.PlacementSplitGroup:
		groups = contracts.SplitSessionIntoSnapshot(groups, placement.AnchorPaneID, placement.Side, placement.Binding, nil, nowMillis())
	case contracts.PlacementSplitDraft:
		layout = contracts.SplitPaneAtSide(layout, placement.AnchorPaneID, placement.Side, contracts.PaneBinding{
			WorkspaceScope: placement.Binding.WorkspaceScope, SessionID: placement.Binding.SessionID,
		})
	case contracts.PlacementPromoteAndSplit:
		groups = contracts.PromotePaneLayoutToGroupSnapshot(groups, *placement.PrimaryBinding, layout, nowMillis())
		if sameGroups(groups, c.groups) {
			c.mu.Unlock()
			return false
		}
		layout = contracts.InitialPaneLayout()
		groups = contracts.SplitSessionIntoSnapshot(groups, placement.AnchorPaneID, placement.Side, placement.Binding, nil, nowMillis())
	case contracts.PlacementCreateGroup:
		groups = contracts.SplitSessionIntoSnapshot(groups, placement.AnchorPaneID, placement.Side, placement.Binding, placement.PrimaryBinding, nowMillis())
	default:
		c.mu.Unlock()
		return false
	}
	c.layout = layout
	c.groups = groups
	c.mutated = true
	notify := c.notify
	c.mu.Unlock()
	c.signalSave()
	if notify != nil {
		notify()
	}
	return true
}

func nowMillis() int64 { return time.Now().UnixMilli() }
