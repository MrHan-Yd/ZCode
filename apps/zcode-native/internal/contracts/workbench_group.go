package contracts

import (
	"fmt"
	"sort"
	"strings"
)

// 本文件是 ND10 session workbench group 的纯模型，对应
// packages/ui/src/v4/workbenchGroupStore.ts。group 是 renderer 本地外壳：
// 只记录 session 到 pane/group 的归属，不进入协议或 runtime。

// WorkbenchSessionBinding 是 group 内的 session 归属；session 必须非空。
type WorkbenchSessionBinding struct {
	WorkspaceScope      PaneWorkspaceScope `json:"workspaceScope"`
	SessionID           string             `json:"sessionId"`
	ReadOnly            bool               `json:"-"`
	RestoredUnvalidated bool               `json:"-"`
}

// Key 返回 workspaceKey::sessionId，用于会话唯一索引。
func (b WorkbenchSessionBinding) Key() string {
	return BuildWorkbenchSessionKey(b.WorkspaceScope, b.SessionID)
}

// Validate 校验 session 与 scope。
func (b WorkbenchSessionBinding) Validate() error {
	if strings.TrimSpace(b.SessionID) == "" {
		return fmt.Errorf("group binding 缺少 sessionId")
	}
	return b.WorkspaceScope.Validate()
}

// MatchesSession 按 identity key + sessionId 判等。
func (b WorkbenchSessionBinding) MatchesSession(scope PaneWorkspaceScope, sessionID string) bool {
	return b.SessionID != "" && b.SessionID == sessionID && b.WorkspaceScope.Key() == scope.Key()
}

// BuildWorkbenchSessionKey 构造 group sessionIndex 的 key。
func BuildWorkbenchSessionKey(scope PaneWorkspaceScope, sessionID string) string {
	return scope.Key() + "::" + sessionID
}

// WorkbenchGroup 是 2 个及以上 session 的外壳。
type WorkbenchGroup struct {
	ID             string                             `json:"id"`
	PrimaryBinding WorkbenchSessionBinding            `json:"primaryBinding"`
	Root           *PaneLayoutNode                    `json:"root"`
	Panes          map[string]WorkbenchSessionBinding `json:"panes"`
	FocusedPaneID  string                             `json:"focusedPaneId"`
	UpdatedAt      int64                              `json:"updatedAt"`
}

// LeafIDs 返回 group 的叶子 pane id。
func (g WorkbenchGroup) LeafIDs() []string { return LeafPaneIDs(g.Root) }

// PaneBinding 返回叶子上的 session 归属；primary 返回主绑定。
func (g WorkbenchGroup) PaneBinding(paneID string) (WorkbenchSessionBinding, bool) {
	if paneID == PrimaryPaneID {
		return g.PrimaryBinding, true
	}
	binding, ok := g.Panes[paneID]
	return binding, ok
}

// ActiveBinding 返回当前焦点 pane 的绑定。
func (g WorkbenchGroup) ActiveBinding() (WorkbenchSessionBinding, bool) {
	return g.PaneBinding(EffectiveFocusedGroupPaneID(g))
}

// AllBindings 返回主绑定与全部 pane 绑定。
func (g WorkbenchGroup) AllBindings() []WorkbenchSessionBinding {
	bindings := make([]WorkbenchSessionBinding, 0, len(g.Panes)+1)
	bindings = append(bindings, g.PrimaryBinding)
	ids := make([]string, 0, len(g.Panes))
	for paneID := range g.Panes {
		ids = append(ids, paneID)
	}
	sort.Strings(ids)
	for _, paneID := range ids {
		bindings = append(bindings, g.Panes[paneID])
	}
	return bindings
}

// ContainsBinding 判断 group 是否已包含该 session。
func (g WorkbenchGroup) ContainsBinding(binding WorkbenchSessionBinding) bool {
	for _, candidate := range g.AllBindings() {
		if candidate.Key() == binding.Key() {
			return true
		}
	}
	return false
}

// EffectiveFocusedGroupPaneID 返回 group 内有效焦点；失效回 primary。
func EffectiveFocusedGroupPaneID(group WorkbenchGroup) string {
	if paneLeafExists(group.Root, group.FocusedPaneID) {
		return group.FocusedPaneID
	}
	return PrimaryPaneID
}

// WorkbenchGroupSnapshot 是 group 集合与唯一索引。
type WorkbenchGroupSnapshot struct {
	ActiveGroupID string                    `json:"activeGroupId,omitempty"`
	Groups        map[string]WorkbenchGroup `json:"groups"`
	SessionIndex  map[string]string         `json:"sessionIndex"`
}

// InitialWorkbenchGroupSnapshot 返回空 group 集合。
func InitialWorkbenchGroupSnapshot() WorkbenchGroupSnapshot {
	return WorkbenchGroupSnapshot{Groups: map[string]WorkbenchGroup{}, SessionIndex: map[string]string{}}
}

// Group 返回指定 group。
func (s WorkbenchGroupSnapshot) Group(groupID string) (WorkbenchGroup, bool) {
	group, ok := s.Groups[groupID]
	return group, ok
}

// ActiveGroup 返回当前 active group。
func (s WorkbenchGroupSnapshot) ActiveGroup() (WorkbenchGroup, bool) {
	if s.ActiveGroupID == "" {
		return WorkbenchGroup{}, false
	}
	return s.Group(s.ActiveGroupID)
}

// GroupIDForSession 按索引返回 session 所在 group。
func (s WorkbenchGroupSnapshot) GroupIDForSession(scope PaneWorkspaceScope, sessionID string) string {
	return s.SessionIndex[BuildWorkbenchSessionKey(scope, sessionID)]
}

// CreateWorkbenchGroupFromSessions 用两个已绑定 session 建组；side 决定新 session 方位。
func CreateWorkbenchGroupFromSessions(primary, added WorkbenchSessionBinding, side PaneSplitSide, groupID string, updatedAt int64) (WorkbenchGroup, error) {
	if err := primary.Validate(); err != nil {
		return WorkbenchGroup{}, err
	}
	if err := added.Validate(); err != nil {
		return WorkbenchGroup{}, err
	}
	if primary.Key() == added.Key() {
		return WorkbenchGroup{}, fmt.Errorf("group 主绑定与新会话相同")
	}
	if !IsValidPaneSplitSide(side) {
		return WorkbenchGroup{}, fmt.Errorf("未知 pane 拆分方位 %q", side)
	}
	if groupID == "" {
		groupID = "group-1"
	}
	layout := SplitPaneAtSide(InitialPaneLayout(), PrimaryPaneID, side, added.paneBinding())
	return WorkbenchGroup{
		ID:             groupID,
		PrimaryBinding: primary,
		Root:           layout.Root,
		Panes:          workbenchBindings(layout.Panes),
		FocusedPaneID:  layout.FocusedPaneID,
		UpdatedAt:      updatedAt,
	}, nil
}

// CreateWorkbenchGroupFromPaneLayout 把至少两个 pane 的 draft 布局提升为 group。
func CreateWorkbenchGroupFromPaneLayout(primary WorkbenchSessionBinding, layout PaneLayoutSnapshot, groupID string, updatedAt int64) (WorkbenchGroup, bool) {
	if err := primary.Validate(); err != nil {
		return WorkbenchGroup{}, false
	}
	leafIDs := LeafPaneIDs(layout.Root)
	if len(leafIDs) < 2 || !containsString(leafIDs, PrimaryPaneID) {
		return WorkbenchGroup{}, false
	}
	panes := make(map[string]WorkbenchSessionBinding, len(leafIDs)-1)
	for _, paneID := range leafIDs {
		if paneID == PrimaryPaneID {
			continue
		}
		binding, ok := layout.Panes[paneID]
		converted, valid := workbenchBinding(binding)
		if !ok || !valid {
			return WorkbenchGroup{}, false
		}
		panes[paneID] = converted
	}
	if groupID == "" {
		groupID = "group-1"
	}
	return WorkbenchGroup{
		ID:             groupID,
		PrimaryBinding: primary,
		Root:           layout.Root,
		Panes:          panes,
		FocusedPaneID:  EffectiveFocusedPaneID(layout),
		UpdatedAt:      updatedAt,
	}, true
}

// SplitWorkbenchGroupPane 把新 session 拆进 group；已存在或达上限时 no-op。
func SplitWorkbenchGroupPane(group WorkbenchGroup, anchorPaneID string, side PaneSplitSide, binding WorkbenchSessionBinding, updatedAt int64) WorkbenchGroup {
	if err := binding.Validate(); err != nil || !IsValidPaneSplitSide(side) {
		return group
	}
	if group.ContainsBinding(binding) || CountPanes(paneLayoutOfGroup(group)) >= MaxWorkbenchPanes {
		return group
	}
	layout := SplitPaneAtSide(paneLayoutOfGroup(group), anchorPaneID, side, binding.paneBinding())
	if layout.Root == group.Root {
		return group
	}
	return WorkbenchGroup{
		ID:             group.ID,
		PrimaryBinding: group.PrimaryBinding,
		Root:           layout.Root,
		Panes:          workbenchBindings(layout.Panes),
		FocusedPaneID:  layout.FocusedPaneID,
		UpdatedAt:      updatedAt,
	}
}

// CloseWorkbenchGroupPane 关闭 group 内的 pane；返回 false 表示外壳解散。
func CloseWorkbenchGroupPane(group WorkbenchGroup, paneID string, updatedAt int64) (WorkbenchGroup, bool) {
	if paneID == PrimaryPaneID {
		return group, false
	}
	layout := ClosePane(paneLayoutOfGroup(group), paneID)
	if layout.Root == group.Root {
		return group, true
	}
	if CountPanes(layout) < 2 {
		return group, false
	}
	return WorkbenchGroup{
		ID:             group.ID,
		PrimaryBinding: group.PrimaryBinding,
		Root:           layout.Root,
		Panes:          workbenchBindings(layout.Panes),
		FocusedPaneID:  layout.FocusedPaneID,
		UpdatedAt:      updatedAt,
	}, true
}

// FocusWorkbenchGroupPane 聚焦 group 内的 pane。
func FocusWorkbenchGroupPane(group WorkbenchGroup, paneID string, updatedAt int64) WorkbenchGroup {
	layout := FocusPane(paneLayoutOfGroup(group), paneID)
	if layout.FocusedPaneID == group.FocusedPaneID {
		return group
	}
	group.FocusedPaneID = layout.FocusedPaneID
	group.UpdatedAt = updatedAt
	return group
}

// BindWorkbenchGroupPaneSession 给 group 内 pane 绑定 session；同组重复 session 拒绝。
func BindWorkbenchGroupPaneSession(group WorkbenchGroup, paneID, sessionID string, updatedAt int64) WorkbenchGroup {
	binding, ok := group.PaneBinding(paneID)
	if !ok || sessionID == "" || binding.SessionID == sessionID {
		return group
	}
	for otherPane, candidate := range group.Panes {
		if otherPane != paneID && candidate.SessionID == sessionID &&
			candidate.WorkspaceScope.Key() == binding.WorkspaceScope.Key() {
			return group
		}
	}
	next := WorkbenchSessionBinding{WorkspaceScope: binding.WorkspaceScope, SessionID: sessionID}
	if paneID == PrimaryPaneID {
		group.PrimaryBinding = next
	} else {
		panes := make(map[string]WorkbenchSessionBinding, len(group.Panes))
		for key, value := range group.Panes {
			panes[key] = value
		}
		panes[paneID] = next
		group.Panes = panes
	}
	group.UpdatedAt = updatedAt
	return group
}

// ConfirmRestoredWorkbenchGroupPane 清除恢复标记；无标记时 no-op。
func ConfirmRestoredWorkbenchGroupPane(group WorkbenchGroup, paneID string) WorkbenchGroup {
	binding, ok := group.PaneBinding(paneID)
	if !ok || !binding.RestoredUnvalidated {
		return group
	}
	binding.RestoredUnvalidated = false
	if paneID == PrimaryPaneID {
		group.PrimaryBinding = binding
		return group
	}
	panes := make(map[string]WorkbenchSessionBinding, len(group.Panes))
	for key, value := range group.Panes {
		panes[key] = value
	}
	panes[paneID] = binding
	group.Panes = panes
	return group
}
