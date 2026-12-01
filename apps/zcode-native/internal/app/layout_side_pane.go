package app

import (
	"strings"

	"zcode-native/internal/contracts"
)

// 侧栏标签按 workspace 隔离并保存在内存中；与原版一致，不跨进程持久化。
// 单个 workspace 的最近关闭标签也在这里维护，重开只影响视图。

const maxSidePaneMemoryWorkspaces = 50

// SidePane 返回 workspace 的侧栏标签快照。
func (c *LayoutController) SidePane(workspaceKey string) *contracts.SidePaneState {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.sidePanes[workspaceKey]
	if state == nil {
		return nil
	}
	tabs := append([]contracts.SidePaneTab(nil), state.Tabs...)
	return &contracts.SidePaneState{Tabs: tabs, ActiveTabID: state.ActiveTabID}
}

// RecentClosedSidePaneTabs 返回 workspace 的最近关闭标签。
func (c *LayoutController) RecentClosedSidePaneTabs(workspaceKey string) []contracts.RecentClosedSidePaneTab {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]contracts.RecentClosedSidePaneTab(nil), c.recentClosed[workspaceKey]...)
}

// OpenSidePaneTab 打开或替换并激活标签；treemapping 当前隐藏，拒绝打开。
func (c *LayoutController) OpenSidePaneTab(workspaceKey string, tab contracts.SidePaneTab) bool {
	if tab.Type == contracts.SidePaneTreemapping {
		return false
	}
	if err := tab.Validate(); err != nil || strings.TrimSpace(workspaceKey) == "" {
		return false
	}
	tab.WorkspaceKey = firstNonEmpty(tab.WorkspaceKey, workspaceKey)
	if tab.OpenedAt == 0 {
		tab.OpenedAt = nowMillis()
	}
	return c.mutateSidePane(workspaceKey, func(state *contracts.SidePaneState) *contracts.SidePaneState {
		return contracts.ActivateSidePaneTab(state, tab)
	})
}

// ActivateSidePaneTab 切换 active 标签。
func (c *LayoutController) ActivateSidePaneTab(workspaceKey, tabID string) bool {
	return c.mutateSidePane(workspaceKey, func(state *contracts.SidePaneState) *contracts.SidePaneState {
		return contracts.SetActiveSidePaneTab(state, tabID)
	})
}

// CloseSidePaneTab 关闭标签并记录最近关闭；不停止会话或 PTY。
func (c *LayoutController) CloseSidePaneTab(workspaceKey, tabID string, remember bool) bool {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	state := c.sidePanes[workspaceKey]
	if state == nil || !sidePaneHasTab(state, tabID) {
		c.mu.Unlock()
		return false
	}
	var closing contracts.SidePaneTab
	for _, tab := range state.Tabs {
		if tab.ID == tabID {
			closing = tab
			break
		}
	}
	next := contracts.CloseSidePaneTab(state, tabID)
	if next == state {
		c.mu.Unlock()
		return false
	}
	if next == nil {
		delete(c.sidePanes, workspaceKey)
	} else {
		c.sidePanes[workspaceKey] = next
	}
	if remember && closing.ID != "" {
		c.recentClosed[workspaceKey] = contracts.RememberClosedSidePaneTabs(
			c.recentClosed[workspaceKey], []contracts.SidePaneTab{closing},
			nowMillis(), contracts.MaxRecentClosedSidePaneTabs,
		)
	}
	c.touchSidePaneLocked(workspaceKey)
	notify := c.notify
	c.mu.Unlock()
	if notify != nil {
		notify()
	}
	return true
}

// CloseOtherSidePaneTabs 关闭当前范围内其他标签。
func (c *LayoutController) CloseOtherSidePaneTabs(workspaceKey, tabID string, scope contracts.SidePaneVisibilityScope) bool {
	return c.mutateSidePane(workspaceKey, func(state *contracts.SidePaneState) *contracts.SidePaneState {
		return contracts.CloseOtherSidePaneTabs(state, tabID, scope)
	})
}

// CloseAllSidePaneTabs 关闭当前范围内全部标签。
func (c *LayoutController) CloseAllSidePaneTabs(workspaceKey string, scope contracts.SidePaneVisibilityScope) bool {
	return c.mutateSidePane(workspaceKey, func(state *contracts.SidePaneState) *contracts.SidePaneState {
		return contracts.CloseAllSidePaneTabs(state, scope)
	})
}

// ReorderSidePaneTab 把 active 移到 over 的位置。
func (c *LayoutController) ReorderSidePaneTab(workspaceKey, activeTabID, overTabID string) bool {
	return c.mutateSidePane(workspaceKey, func(state *contracts.SidePaneState) *contracts.SidePaneState {
		return contracts.ReorderSidePaneTab(state, activeTabID, overTabID)
	})
}

// RestoreRecentClosedSidePaneTab 从最近关闭恢复标签。
func (c *LayoutController) RestoreRecentClosedSidePaneTab(workspaceKey, tabID string) bool {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	state := c.sidePanes[workspaceKey]
	restored, recent := contracts.RestoreRecentClosedSidePaneTab(state, c.recentClosed[workspaceKey], tabID)
	if restored == state {
		c.mu.Unlock()
		return false
	}
	c.sidePanes[workspaceKey] = restored
	if len(recent) == 0 {
		delete(c.recentClosed, workspaceKey)
	} else {
		c.recentClosed[workspaceKey] = recent
	}
	c.touchSidePaneLocked(workspaceKey)
	notify := c.notify
	c.mu.Unlock()
	if notify != nil {
		notify()
	}
	return true
}

// ResolveActiveSidePaneTabID 返回当前范围应激活的标签。
func (c *LayoutController) ResolveActiveSidePaneTabID(workspaceKey string, scope contracts.SidePaneVisibilityScope, preferredTabID string) string {
	if c == nil {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return contracts.ResolveActiveSidePaneTabID(c.sidePanes[workspaceKey], scope, preferredTabID)
}

func (c *LayoutController) mutateSidePane(workspaceKey string, apply func(*contracts.SidePaneState) *contracts.SidePaneState) bool {
	if strings.TrimSpace(workspaceKey) == "" {
		return false
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	current := c.sidePanes[workspaceKey]
	next := contracts.NormalizeSidePaneState(apply(current))
	if sidePaneEqual(current, next) {
		c.mu.Unlock()
		return false
	}
	if next == nil {
		delete(c.sidePanes, workspaceKey)
	} else {
		c.sidePanes[workspaceKey] = next
	}
	c.touchSidePaneLocked(workspaceKey)
	notify := c.notify
	c.mu.Unlock()
	if notify != nil {
		notify()
	}
	return true
}

func (c *LayoutController) touchSidePaneLocked(workspaceKey string) {
	kept := make([]string, 0, len(c.sideOrder)+1)
	kept = append(kept, workspaceKey)
	for _, key := range c.sideOrder {
		if key != workspaceKey {
			kept = append(kept, key)
		}
	}
	for len(kept) > maxSidePaneMemoryWorkspaces {
		oldest := kept[len(kept)-1]
		kept = kept[:len(kept)-1]
		delete(c.sidePanes, oldest)
		delete(c.recentClosed, oldest)
	}
	c.sideOrder = kept
}

func sidePaneHasTab(state *contracts.SidePaneState, tabID string) bool {
	for _, tab := range state.Tabs {
		if tab.ID == tabID {
			return true
		}
	}
	return false
}

func sidePaneEqual(a, b *contracts.SidePaneState) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil || a.ActiveTabID != b.ActiveTabID || len(a.Tabs) != len(b.Tabs) {
		return false
	}
	for index := range a.Tabs {
		if a.Tabs[index] != b.Tabs[index] {
			return false
		}
	}
	return true
}

func firstNonEmpty(value, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}
