package contracts

import (
	"fmt"
	"strconv"
	"strings"
)

// 分屏树的转移函数：所有函数无副作用，未变化时返回原引用。

func paneLeafExists(node *PaneLayoutNode, paneID string) bool {
	if node == nil {
		return false
	}
	if node.Type == PaneNodeLeaf {
		return node.PaneID == paneID
	}
	return paneLeafExists(node.First, paneID) || paneLeafExists(node.Second, paneID)
}

// EffectiveFocusedPaneID 返回有效焦点；失效时回退主面板。
func EffectiveFocusedPaneID(snapshot PaneLayoutSnapshot) string {
	if paneLeafExists(snapshot.Root, snapshot.FocusedPaneID) {
		return snapshot.FocusedPaneID
	}
	return PrimaryPaneID
}

func allocatePaneID(root *PaneLayoutNode) string {
	max := 0
	for _, paneID := range LeafPaneIDs(root) {
		if !strings.HasPrefix(paneID, "pane-") {
			continue
		}
		if value, err := strconv.Atoi(strings.TrimPrefix(paneID, "pane-")); err == nil && value > max {
			max = value
		}
	}
	return fmt.Sprintf("pane-%d", max+1)
}

func splitNodeIDs(node *PaneLayoutNode) []string {
	if node == nil || node.Type == PaneNodeLeaf {
		return nil
	}
	return append([]string{node.SplitID}, append(splitNodeIDs(node.First), splitNodeIDs(node.Second)...)...)
}

func allocateSplitNodeID(root *PaneLayoutNode) string {
	max := 0
	for _, id := range splitNodeIDs(root) {
		if !strings.HasPrefix(id, "n") {
			continue
		}
		if value, err := strconv.Atoi(strings.TrimPrefix(id, "n")); err == nil && value > max {
			max = value
		}
	}
	return fmt.Sprintf("n%d", max+1)
}

func replaceLeaf(node *PaneLayoutNode, paneID string, replacement *PaneLayoutNode) *PaneLayoutNode {
	if node == nil {
		return nil
	}
	if node.Type == PaneNodeLeaf {
		if node.PaneID == paneID {
			return replacement
		}
		return node
	}
	first := replaceLeaf(node.First, paneID, replacement)
	second := replaceLeaf(node.Second, paneID, replacement)
	if first == node.First && second == node.Second {
		return node
	}
	return SplitNode(node.SplitID, node.Direction, node.Ratio, first, second)
}

// removeLeaf 移除叶子；父分割塌缩为兄弟子树；返回 nil 表示整棵树移除。
func removeLeaf(node *PaneLayoutNode, paneID string) *PaneLayoutNode {
	if node == nil {
		return nil
	}
	if node.Type == PaneNodeLeaf {
		if node.PaneID == paneID {
			return nil
		}
		return node
	}
	first := removeLeaf(node.First, paneID)
	if first == nil {
		return node.Second
	}
	second := removeLeaf(node.Second, paneID)
	if second == nil {
		return node.First
	}
	if first == node.First && second == node.Second {
		return node
	}
	return SplitNode(node.SplitID, node.Direction, node.Ratio, first, second)
}

func replaceSplitRatio(node *PaneLayoutNode, splitID string, ratio float64) *PaneLayoutNode {
	if node == nil || node.Type == PaneNodeLeaf {
		return node
	}
	if node.SplitID == splitID {
		if node.Ratio == ratio {
			return node
		}
		next := *node
		next.Ratio = ratio
		return &next
	}
	first := replaceSplitRatio(node.First, splitID, ratio)
	second := replaceSplitRatio(node.Second, splitID, ratio)
	if first == node.First && second == node.Second {
		return node
	}
	return SplitNode(node.SplitID, node.Direction, node.Ratio, first, second)
}

// SplitPaneAt 在 anchor 后拆出新 pane；anchor 不存在或达到上限时 no-op。
func SplitPaneAt(snapshot PaneLayoutSnapshot, anchorPaneID string, direction SplitDirection, binding PaneBinding) PaneLayoutSnapshot {
	if !paneLeafExists(snapshot.Root, anchorPaneID) || !CanAddPane(snapshot) {
		return snapshot
	}
	newPaneID := allocatePaneID(snapshot.Root)
	split := SplitNode(allocateSplitNodeID(snapshot.Root), direction, DefaultSplitRatio,
		LeafNode(anchorPaneID), LeafNode(newPaneID))
	panes := copyPaneBindings(snapshot.Panes)
	panes[newPaneID] = binding
	return PaneLayoutSnapshot{
		Root:          replaceLeaf(snapshot.Root, anchorPaneID, split),
		Panes:         panes,
		FocusedPaneID: newPaneID,
	}
}

// SplitPaneAtSide 按方位拆分：left/up 放 anchor 前，right/down 放后。
func SplitPaneAtSide(snapshot PaneLayoutSnapshot, anchorPaneID string, side PaneSplitSide, binding PaneBinding) PaneLayoutSnapshot {
	if !IsValidPaneSplitSide(side) || !paneLeafExists(snapshot.Root, anchorPaneID) || !CanAddPane(snapshot) {
		return snapshot
	}
	newPaneID := allocatePaneID(snapshot.Root)
	direction := SplitRow
	if side == PaneSplitUp || side == PaneSplitDown {
		direction = SplitColumn
	}
	before := side == PaneSplitLeft || side == PaneSplitUp
	anchor := LeafNode(anchorPaneID)
	created := LeafNode(newPaneID)
	first, second := anchor, created
	if before {
		first, second = created, anchor
	}
	split := SplitNode(allocateSplitNodeID(snapshot.Root), direction, DefaultSplitRatio, first, second)
	panes := copyPaneBindings(snapshot.Panes)
	panes[newPaneID] = binding
	return PaneLayoutSnapshot{
		Root:          replaceLeaf(snapshot.Root, anchorPaneID, split),
		Panes:         panes,
		FocusedPaneID: newPaneID,
	}
}

// ClosePane 关闭非 primary pane；父分割塌缩，焦点被关时回主面板。
func ClosePane(snapshot PaneLayoutSnapshot, paneID string) PaneLayoutSnapshot {
	if paneID == PrimaryPaneID || !paneLeafExists(snapshot.Root, paneID) {
		return snapshot
	}
	root := removeLeaf(snapshot.Root, paneID)
	if root == nil {
		root = LeafNode(PrimaryPaneID)
	}
	panes := copyPaneBindings(snapshot.Panes)
	delete(panes, paneID)
	focused := snapshot.FocusedPaneID
	if focused == paneID {
		focused = PrimaryPaneID
	}
	return PaneLayoutSnapshot{Root: root, Panes: panes, FocusedPaneID: focused}
}

// BindPaneSession 给既有 pane 绑定首发后的 session；无 binding 或未变化时 no-op。
func BindPaneSession(snapshot PaneLayoutSnapshot, paneID, sessionID string) PaneLayoutSnapshot {
	binding, ok := snapshot.Panes[paneID]
	if !ok || sessionID == "" || (binding.SessionID == sessionID && !binding.RestoredUnvalidated) {
		return snapshot
	}
	panes := copyPaneBindings(snapshot.Panes)
	panes[paneID] = PaneBinding{WorkspaceScope: binding.WorkspaceScope, SessionID: sessionID}
	return PaneLayoutSnapshot{Root: snapshot.Root, Panes: panes, FocusedPaneID: snapshot.FocusedPaneID}
}

// BindDraftLeafSession 给尚无 binding 的叶 pane（初始 primary 或新拆 draft）
// 写入首发 session；已有其他 session 的 pane 保持不动。
func BindDraftLeafSession(snapshot PaneLayoutSnapshot, paneID string, binding PaneBinding) PaneLayoutSnapshot {
	if binding.WorkspaceScope.Validate() != nil || strings.TrimSpace(binding.SessionID) == "" {
		return snapshot
	}
	found := false
	for _, leaf := range LeafPaneIDs(snapshot.Root) {
		if leaf == paneID {
			found = true
			break
		}
	}
	if !found {
		return snapshot
	}
	if existing, ok := snapshot.Panes[paneID]; ok && existing.SessionID != "" &&
		existing.SessionID != binding.SessionID {
		return snapshot
	}
	panes := copyPaneBindings(snapshot.Panes)
	panes[paneID] = binding
	return PaneLayoutSnapshot{Root: snapshot.Root, Panes: panes, FocusedPaneID: snapshot.FocusedPaneID}
}

// ReplacePaneBinding 原位替换非 primary pane 的完整 binding，并聚焦它。
func ReplacePaneBinding(snapshot PaneLayoutSnapshot, paneID string, binding PaneBinding) PaneLayoutSnapshot {
	if paneID == PrimaryPaneID {
		return snapshot
	}
	if _, ok := snapshot.Panes[paneID]; !ok {
		return snapshot
	}
	panes := copyPaneBindings(snapshot.Panes)
	panes[paneID] = binding
	return PaneLayoutSnapshot{Root: snapshot.Root, Panes: panes, FocusedPaneID: paneID}
}

// RebindPaneSession 原位切换 pane 的会话，允许 primary pane（分叉后原地进入 child）。
func RebindPaneSession(snapshot PaneLayoutSnapshot, paneID string, binding PaneBinding) PaneLayoutSnapshot {
	if binding.WorkspaceScope.Validate() != nil || strings.TrimSpace(binding.SessionID) == "" {
		return snapshot
	}
	found := false
	for _, leaf := range LeafPaneIDs(snapshot.Root) {
		if leaf == paneID {
			found = true
			break
		}
	}
	if !found {
		return snapshot
	}
	panes := copyPaneBindings(snapshot.Panes)
	panes[paneID] = binding
	return PaneLayoutSnapshot{Root: snapshot.Root, Panes: panes, FocusedPaneID: paneID}
}

// FindPaneIDForSession 返回已绑定该 session 的 pane id。
func FindPaneIDForSession(snapshot PaneLayoutSnapshot, scope PaneWorkspaceScope, sessionID string) string {
	for paneID, binding := range snapshot.Panes {
		if binding.MatchesSession(scope, sessionID) {
			return paneID
		}
	}
	return ""
}

// SetSplitNodeRatio 按分割 id 更新占比；clamp 后未变化时 no-op。
func SetSplitNodeRatio(snapshot PaneLayoutSnapshot, splitID string, ratio float64) PaneLayoutSnapshot {
	root := replaceSplitRatio(snapshot.Root, splitID, ClampSplitRatio(ratio))
	if root == snapshot.Root {
		return snapshot
	}
	return PaneLayoutSnapshot{Root: root, Panes: snapshot.Panes, FocusedPaneID: snapshot.FocusedPaneID}
}

// FocusPane 聚焦树内的 pane；不存在或未变化时 no-op。
func FocusPane(snapshot PaneLayoutSnapshot, paneID string) PaneLayoutSnapshot {
	if snapshot.FocusedPaneID == paneID || !paneLeafExists(snapshot.Root, paneID) {
		return snapshot
	}
	return PaneLayoutSnapshot{Root: snapshot.Root, Panes: snapshot.Panes, FocusedPaneID: paneID}
}

// ConfirmRestoredPaneSession 清除恢复待验证标记；无标记时 no-op。
func ConfirmRestoredPaneSession(snapshot PaneLayoutSnapshot, paneID string) PaneLayoutSnapshot {
	binding, ok := snapshot.Panes[paneID]
	if !ok || !binding.RestoredUnvalidated {
		return snapshot
	}
	panes := copyPaneBindings(snapshot.Panes)
	binding.RestoredUnvalidated = false
	panes[paneID] = binding
	return PaneLayoutSnapshot{Root: snapshot.Root, Panes: panes, FocusedPaneID: snapshot.FocusedPaneID}
}

// OpenSessionInNewPane 已存在则聚焦，否则向右拆分当前焦点 pane。
func OpenSessionInNewPane(snapshot PaneLayoutSnapshot, scope PaneWorkspaceScope, sessionID string) PaneLayoutSnapshot {
	if paneID := FindPaneIDForSession(snapshot, scope, sessionID); paneID != "" {
		return FocusPane(snapshot, paneID)
	}
	return SplitPaneAt(snapshot, EffectiveFocusedPaneID(snapshot), SplitRow, PaneBinding{
		WorkspaceScope: scope,
		SessionID:      sessionID,
	})
}

func copyPaneBindings(source map[string]PaneBinding) map[string]PaneBinding {
	panes := make(map[string]PaneBinding, len(source)+1)
	for key, value := range source {
		panes[key] = value
	}
	return panes
}
