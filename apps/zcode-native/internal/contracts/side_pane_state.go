package contracts

// 侧栏标签的状态转移：激活、关闭、重排与最近关闭。

// ActivateSidePaneTab 插入或替换标签并激活。
func ActivateSidePaneTab(state *SidePaneState, tab SidePaneTab) *SidePaneState {
	tabs := make([]SidePaneTab, 0, len(sidePaneTabs(state))+1)
	replaced := false
	for _, existing := range sidePaneTabs(state) {
		if existing.ID == tab.ID {
			tabs = append(tabs, tab)
			replaced = true
			continue
		}
		tabs = append(tabs, existing)
	}
	if !replaced {
		tabs = append(tabs, tab)
	}
	return &SidePaneState{Tabs: tabs, ActiveTabID: tab.ID}
}

// SetActiveSidePaneTab 只切换 active；标签不存在时 no-op。
func SetActiveSidePaneTab(state *SidePaneState, tabID string) *SidePaneState {
	if state == nil || !sidePaneContainsTab(state.Tabs, tabID) || state.ActiveTabID == tabID {
		return state
	}
	return &SidePaneState{Tabs: state.Tabs, ActiveTabID: tabID}
}

// CloseSidePaneTab 关闭标签；关闭 active 时回退到最近下标。
func CloseSidePaneTab(state *SidePaneState, tabID string) *SidePaneState {
	if state == nil {
		return nil
	}
	index := sidePaneTabIndex(state.Tabs, tabID)
	if index < 0 {
		return state
	}
	tabs := make([]SidePaneTab, 0, len(state.Tabs)-1)
	tabs = append(tabs, state.Tabs[:index]...)
	tabs = append(tabs, state.Tabs[index+1:]...)
	if len(tabs) == 0 {
		return nil
	}
	active := state.ActiveTabID
	if active == tabID {
		active = tabs[minInt(index, len(tabs)-1)].ID
	}
	return &SidePaneState{Tabs: tabs, ActiveTabID: active}
}

// CloseOtherSidePaneTabs 关闭当前范围内其他标签；active 保持目标。
func CloseOtherSidePaneTabs(state *SidePaneState, tabID string, scope SidePaneVisibilityScope) *SidePaneState {
	if state == nil {
		return nil
	}
	visible := VisibleSidePaneTabs(state.Tabs, scope)
	targetFound := false
	closing := make(map[string]struct{}, len(visible))
	for _, tab := range visible {
		if tab.ID == tabID {
			targetFound = true
			continue
		}
		closing[tab.ID] = struct{}{}
	}
	if !targetFound {
		return state
	}
	tabs := make([]SidePaneTab, 0, len(state.Tabs))
	for _, tab := range state.Tabs {
		if _, remove := closing[tab.ID]; !remove {
			tabs = append(tabs, tab)
		}
	}
	return &SidePaneState{Tabs: tabs, ActiveTabID: tabID}
}

// CloseAllSidePaneTabs 关闭当前范围内全部标签。
func CloseAllSidePaneTabs(state *SidePaneState, scope SidePaneVisibilityScope) *SidePaneState {
	if state == nil {
		return nil
	}
	closing := make(map[string]struct{})
	for _, tab := range VisibleSidePaneTabs(state.Tabs, scope) {
		closing[tab.ID] = struct{}{}
	}
	tabs := make([]SidePaneTab, 0, len(state.Tabs))
	for _, tab := range state.Tabs {
		if _, remove := closing[tab.ID]; !remove {
			tabs = append(tabs, tab)
		}
	}
	if len(tabs) == 0 {
		return nil
	}
	return &SidePaneState{Tabs: tabs, ActiveTabID: ""}
}

// ResolveActiveSidePaneTabID 为范围选择 active：偏好 → 当前 → 末尾可见。
func ResolveActiveSidePaneTabID(state *SidePaneState, scope SidePaneVisibilityScope, preferredTabID string) string {
	if state == nil {
		return ""
	}
	visible := VisibleSidePaneTabs(state.Tabs, scope)
	if len(visible) == 0 {
		return ""
	}
	if preferredTabID != "" && sidePaneContainsTab(visible, preferredTabID) {
		return preferredTabID
	}
	if sidePaneContainsTab(visible, state.ActiveTabID) {
		return state.ActiveTabID
	}
	return visible[len(visible)-1].ID
}

// ReorderSidePaneTab 把 active 移到 over 的位置。
func ReorderSidePaneTab(state *SidePaneState, activeTabID, overTabID string) *SidePaneState {
	if state == nil || activeTabID == overTabID {
		return state
	}
	from := sidePaneTabIndex(state.Tabs, activeTabID)
	to := sidePaneTabIndex(state.Tabs, overTabID)
	if from < 0 || to < 0 {
		return state
	}
	tabs := append([]SidePaneTab(nil), state.Tabs...)
	moved := tabs[from]
	tabs = append(tabs[:from], tabs[from+1:]...)
	tabs = append(tabs[:to], append([]SidePaneTab{moved}, tabs[to:]...)...)
	return &SidePaneState{Tabs: tabs, ActiveTabID: state.ActiveTabID}
}

// RecentClosedSidePaneTab 是最近关闭标签及其关闭时间。
type RecentClosedSidePaneTab struct {
	Tab      SidePaneTab `json:"tab"`
	ClosedAt int64       `json:"closedAt"`
}

// MaxRecentClosedSidePaneTabs 与原版上限一致。
const MaxRecentClosedSidePaneTabs = 8

// IsRestorableSidePaneTab 判断标签是否进入最近关闭列表。
func IsRestorableSidePaneTab(tab SidePaneTab) bool {
	return tab.Type != SidePaneSelectionSideChat && tab.Type != SidePaneBrowserUse
}

// RememberClosedSidePaneTabs 前插最近关闭并按上限截断，同 id 去重。
func RememberClosedSidePaneTabs(recent []RecentClosedSidePaneTab, tabs []SidePaneTab, closedAt, limit int64) []RecentClosedSidePaneTab {
	if limit <= 0 {
		limit = MaxRecentClosedSidePaneTabs
	}
	restorable := make([]SidePaneTab, 0, len(tabs))
	for _, tab := range tabs {
		if IsRestorableSidePaneTab(tab) {
			restorable = append(restorable, tab)
		}
	}
	if len(restorable) == 0 {
		return recent
	}
	closing := make(map[string]struct{}, len(restorable))
	next := make([]RecentClosedSidePaneTab, 0, len(recent)+len(restorable))
	for _, tab := range restorable {
		closing[tab.ID] = struct{}{}
		next = append(next, RecentClosedSidePaneTab{Tab: tab, ClosedAt: closedAt})
	}
	for _, item := range recent {
		if _, duplicate := closing[item.Tab.ID]; duplicate {
			continue
		}
		next = append(next, item)
	}
	if int(limit) < len(next) {
		next = next[:limit]
	}
	return next
}

// RestoreRecentClosedSidePaneTab 从最近关闭恢复标签并移出列表。
func RestoreRecentClosedSidePaneTab(state *SidePaneState, recent []RecentClosedSidePaneTab, tabID string) (*SidePaneState, []RecentClosedSidePaneTab) {
	index := -1
	for itemIndex, item := range recent {
		if item.Tab.ID == tabID {
			index = itemIndex
			break
		}
	}
	if index < 0 {
		return state, recent
	}
	restored := ActivateSidePaneTab(state, recent[index].Tab)
	next := append([]RecentClosedSidePaneTab(nil), recent[:index]...)
	next = append(next, recent[index+1:]...)
	return restored, next
}

// TabsOverflow 按标签最小宽度与间距判断是否需要溢出总览。
func TabsOverflow(tabCount int, viewportWidth, addButtonWidth float64, addButtonInside bool) bool {
	const minTabWidth = 60.0
	const tabGap = 4.0
	const tolerance = 1.0
	tabsWidth := float64(tabCount)*minTabWidth + float64(maxInt(tabCount-1, 0))*tabGap
	addGap := 0.0
	if tabCount > 0 {
		addGap = tabGap
	}
	viewport := viewportWidth
	if !addButtonInside {
		viewport += addButtonWidth
	}
	return tabsWidth+addGap+addButtonWidth > viewport+tolerance
}

func sidePaneTabs(state *SidePaneState) []SidePaneTab {
	if state == nil {
		return nil
	}
	return state.Tabs
}

func sidePaneContainsTab(tabs []SidePaneTab, tabID string) bool {
	return sidePaneTabIndex(tabs, tabID) >= 0
}

func sidePaneTabIndex(tabs []SidePaneTab, tabID string) int {
	for index, tab := range tabs {
		if tab.ID == tabID {
			return index
		}
	}
	return -1
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
