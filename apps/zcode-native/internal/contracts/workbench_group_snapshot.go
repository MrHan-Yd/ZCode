package contracts

import (
	"fmt"
	"strconv"
	"strings"
)

// group 集合的转移函数：重建 sessionIndex，active 随写入/删除变化。

// SplitSessionIntoSnapshot 把 session 放进当前 group 或新建 group。
func SplitSessionIntoSnapshot(state WorkbenchGroupSnapshot, anchorPaneID string, side PaneSplitSide, binding WorkbenchSessionBinding, fallbackPrimary *WorkbenchSessionBinding, updatedAt int64) WorkbenchGroupSnapshot {
	if err := binding.Validate(); err != nil || state.SessionIndex[binding.Key()] != "" {
		return state
	}
	if active, ok := state.ActiveGroup(); ok {
		next := SplitWorkbenchGroupPane(active, anchorPaneID, side, binding, updatedAt)
		if next.Root == active.Root {
			return state
		}
		return ReplaceWorkbenchGroupInSnapshot(state, next)
	}
	if fallbackPrimary == nil || fallbackPrimary.Key() == binding.Key() || state.SessionIndex[fallbackPrimary.Key()] != "" {
		return state
	}
	group, err := CreateWorkbenchGroupFromSessions(*fallbackPrimary, binding, side, AllocateWorkbenchGroupID(state.Groups), updatedAt)
	if err != nil {
		return state
	}
	return ReplaceWorkbenchGroupInSnapshot(state, group)
}

// PromotePaneLayoutToGroupSnapshot 把 draft 布局提升为 group；重复 session 整体拒绝。
func PromotePaneLayoutToGroupSnapshot(state WorkbenchGroupSnapshot, primary WorkbenchSessionBinding, layout PaneLayoutSnapshot, updatedAt int64) WorkbenchGroupSnapshot {
	group, ok := CreateWorkbenchGroupFromPaneLayout(primary, layout, AllocateWorkbenchGroupID(state.Groups), updatedAt)
	if !ok {
		return state
	}
	seen := map[string]struct{}{}
	for _, binding := range group.AllBindings() {
		key := binding.Key()
		if _, duplicate := seen[key]; duplicate || state.SessionIndex[key] != "" {
			return state
		}
		seen[key] = struct{}{}
	}
	return ReplaceWorkbenchGroupInSnapshot(state, group)
}

// FocusSessionInSnapshot 聚焦已存在的 session；不在任何 group 时仅清除 active。
func FocusSessionInSnapshot(state WorkbenchGroupSnapshot, binding WorkbenchSessionBinding, updatedAt int64) WorkbenchGroupSnapshot {
	groupID := state.SessionIndex[binding.Key()]
	if groupID == "" {
		if state.ActiveGroupID == "" {
			return state
		}
		state.ActiveGroupID = ""
		return state
	}
	group, ok := state.Groups[groupID]
	if !ok {
		state.ActiveGroupID = ""
		return state
	}
	paneID := groupPaneIDForBinding(group, binding)
	if paneID == "" {
		return state
	}
	focused := FocusWorkbenchGroupPane(group, paneID, updatedAt)
	if focused.FocusedPaneID == group.FocusedPaneID && state.ActiveGroupID == groupID {
		return state
	}
	return ReplaceWorkbenchGroupInSnapshot(state, focused)
}

// BindPaneSessionInSnapshot 绑定 group 内 session；已被其他 group 占用时拒绝。
func BindPaneSessionInSnapshot(state WorkbenchGroupSnapshot, groupID, paneID, sessionID string, updatedAt int64) WorkbenchGroupSnapshot {
	group, ok := state.Groups[groupID]
	if !ok {
		return state
	}
	binding, ok := group.PaneBinding(paneID)
	if !ok || binding.SessionID == sessionID {
		return state
	}
	next := WorkbenchSessionBinding{WorkspaceScope: binding.WorkspaceScope, SessionID: sessionID}
	existing := state.SessionIndex[next.Key()]
	if existing != "" && existing != groupID {
		return state
	}
	if existing == groupID && binding.Key() != next.Key() {
		return state
	}
	group = BindWorkbenchGroupPaneSession(group, paneID, sessionID, updatedAt)
	return ReplaceWorkbenchGroupInSnapshot(state, group)
}

// ReplaceWorkbenchGroupInSnapshot 写入 group 并设为 active，重建索引。
func ReplaceWorkbenchGroupInSnapshot(state WorkbenchGroupSnapshot, group WorkbenchGroup) WorkbenchGroupSnapshot {
	groups := make(map[string]WorkbenchGroup, len(state.Groups)+1)
	for key, value := range state.Groups {
		groups[key] = value
	}
	groups[group.ID] = group
	return WorkbenchGroupSnapshot{
		ActiveGroupID: group.ID,
		Groups:        groups,
		SessionIndex:  RebuildSessionIndex(groups),
	}
}

// RemoveWorkbenchGroupInSnapshot 删除 group 并重建索引；active 被删时清空。
func RemoveWorkbenchGroupInSnapshot(state WorkbenchGroupSnapshot, groupID string) WorkbenchGroupSnapshot {
	if _, ok := state.Groups[groupID]; !ok {
		return state
	}
	groups := make(map[string]WorkbenchGroup, len(state.Groups))
	for key, value := range state.Groups {
		if key != groupID {
			groups[key] = value
		}
	}
	active := state.ActiveGroupID
	if active == groupID {
		active = ""
	}
	return WorkbenchGroupSnapshot{ActiveGroupID: active, Groups: groups, SessionIndex: RebuildSessionIndex(groups)}
}

// RebuildSessionIndex 从 group 绑定重建唯一索引。
func RebuildSessionIndex(groups map[string]WorkbenchGroup) map[string]string {
	index := make(map[string]string)
	for groupID, group := range groups {
		for _, binding := range group.AllBindings() {
			index[binding.Key()] = groupID
		}
	}
	return index
}

// AllocateWorkbenchGroupID 返回 group-<n> 形式的未占用 id。
func AllocateWorkbenchGroupID(groups map[string]WorkbenchGroup) string {
	max := 0
	for id := range groups {
		if !strings.HasPrefix(id, "group-") {
			continue
		}
		if value, err := strconv.Atoi(strings.TrimPrefix(id, "group-")); err == nil && value > max {
			max = value
		}
	}
	return fmt.Sprintf("group-%d", max+1)
}

func (b WorkbenchSessionBinding) paneBinding() PaneBinding {
	return PaneBinding{
		WorkspaceScope: b.WorkspaceScope,
		SessionID:      b.SessionID,
		ReadOnly:       b.ReadOnly,
	}
}

func workbenchBinding(binding PaneBinding) (WorkbenchSessionBinding, bool) {
	if binding.SessionID == "" {
		return WorkbenchSessionBinding{}, false
	}
	return WorkbenchSessionBinding{
		WorkspaceScope: binding.WorkspaceScope,
		SessionID:      binding.SessionID,
		ReadOnly:       binding.ReadOnly,
	}, true
}

func workbenchBindings(panes map[string]PaneBinding) map[string]WorkbenchSessionBinding {
	converted := make(map[string]WorkbenchSessionBinding, len(panes))
	for paneID, binding := range panes {
		if value, ok := workbenchBinding(binding); ok {
			converted[paneID] = value
		}
	}
	return converted
}

func paneLayoutOfGroup(group WorkbenchGroup) PaneLayoutSnapshot {
	panes := make(map[string]PaneBinding, len(group.Panes))
	for paneID, binding := range group.Panes {
		panes[paneID] = binding.paneBinding()
	}
	return PaneLayoutSnapshot{Root: group.Root, Panes: panes, FocusedPaneID: group.FocusedPaneID}
}

func groupPaneIDForBinding(group WorkbenchGroup, binding WorkbenchSessionBinding) string {
	if group.PrimaryBinding.Key() == binding.Key() {
		return PrimaryPaneID
	}
	for paneID, candidate := range group.Panes {
		if candidate.Key() == binding.Key() {
			return paneID
		}
	}
	return ""
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
