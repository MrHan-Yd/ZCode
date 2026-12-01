package contracts

import (
	"fmt"
	"strings"
)

// 本文件是 ND10 分屏布局的纯模型，对应
// packages/ui/src/v4/paneLayoutTree.ts。只做树与 binding 的转移，不含 IO、持久化或 UI。

const (
	// PrimaryPaneID 是固定主面板 id；主面板不可关闭，缺失焦点时回退到这里。
	PrimaryPaneID = "workspace-main"
	// LegacySplitPaneID 是旧版单值分屏的 pane id，仅用于读取旧持久化数据。
	LegacySplitPaneID = "split"
	// MaxWorkbenchPanes 是同时存在的 pane 上限，对应原版 4 pane 性能基线。
	MaxWorkbenchPanes = 4
	// SplitRatioMin 是 first 子树的最小占比。
	SplitRatioMin = 0.25
	// SplitRatioMax 是 first 子树的最大占比。
	SplitRatioMax = 0.75
	// DefaultSplitRatio 是新分割节点的默认占比。
	DefaultSplitRatio = 0.5
)

// SplitDirection 是分割方向；row 左右排列，column 上下排列。
type SplitDirection string

const (
	// SplitRow 表示左右分割。
	SplitRow SplitDirection = "row"
	// SplitColumn 表示上下分割。
	SplitColumn SplitDirection = "column"
)

// IsValidSplitDirection 判断方向是否合法。
func IsValidSplitDirection(direction SplitDirection) bool {
	return direction == SplitRow || direction == SplitColumn
}

// PaneSplitSide 是拖拽方位；left/up 放在 anchor 前，right/down 放在后。
type PaneSplitSide string

const (
	PaneSplitLeft  PaneSplitSide = "left"
	PaneSplitRight PaneSplitSide = "right"
	PaneSplitUp    PaneSplitSide = "up"
	PaneSplitDown  PaneSplitSide = "down"
)

// IsValidPaneSplitSide 判断方位是否合法。
func IsValidPaneSplitSide(side PaneSplitSide) bool {
	switch side {
	case PaneSplitLeft, PaneSplitRight, PaneSplitUp, PaneSplitDown:
		return true
	default:
		return false
	}
}

// PaneNodeType 是布局节点类型。
type PaneNodeType string

const (
	// PaneNodeLeaf 是叶子 pane。
	PaneNodeLeaf PaneNodeType = "leaf"
	// PaneNodeSplit 是分割节点。
	PaneNodeSplit PaneNodeType = "split"
)

// PaneLayoutNode 是二叉分割树节点；JSON 字段与原版持久化格式一致。
type PaneLayoutNode struct {
	Type      PaneNodeType    `json:"type"`
	PaneID    string          `json:"paneId,omitempty"`
	SplitID   string          `json:"id,omitempty"`
	Direction SplitDirection  `json:"direction,omitempty"`
	Ratio     float64         `json:"ratio,omitempty"`
	First     *PaneLayoutNode `json:"first,omitempty"`
	Second    *PaneLayoutNode `json:"second,omitempty"`
}

// LeafNode 构造叶子节点。
func LeafNode(paneID string) *PaneLayoutNode {
	return &PaneLayoutNode{Type: PaneNodeLeaf, PaneID: paneID}
}

// SplitNode 构造分割节点；ratio 由调用方保证已在合法范围。
func SplitNode(id string, direction SplitDirection, ratio float64, first, second *PaneLayoutNode) *PaneLayoutNode {
	return &PaneLayoutNode{
		Type:      PaneNodeSplit,
		SplitID:   id,
		Direction: direction,
		Ratio:     ratio,
		First:     first,
		Second:    second,
	}
}

// PaneWorkspaceScope 是 pane 的 workspace 归属，也是连接路由键。
type PaneWorkspaceScope struct {
	WorkspacePath     string `json:"workspacePath"`
	WorkspaceIdentity string `json:"workspaceIdentity,omitempty"`
	RemoteSessionID   string `json:"remoteSessionId,omitempty"`
}

// Key 返回身份 key：identity?.trim() || path。
func (s PaneWorkspaceScope) Key() string {
	return IdentityKey(s.WorkspaceIdentity, s.WorkspacePath)
}

// Validate 校验本地/远端 scope 形状。
func (s PaneWorkspaceScope) Validate() error {
	if strings.TrimSpace(s.WorkspacePath) == "" {
		return fmt.Errorf("pane scope 缺少 workspacePath")
	}
	if s.RemoteSessionID != "" && strings.TrimSpace(s.WorkspaceIdentity) == "" {
		return fmt.Errorf("远程 pane scope 需要 workspaceIdentity")
	}
	return nil
}

// PaneBinding 是 pane 上的 workspace + session；SessionID 为空表示 draft。
type PaneBinding struct {
	WorkspaceScope      PaneWorkspaceScope `json:"workspaceScope"`
	SessionID           string             `json:"sessionId,omitempty"`
	ReadOnly            bool               `json:"-"`
	RestoredUnvalidated bool               `json:"-"`
}

// IsDraft 判断绑定是否仍是未首发草稿。
func (b PaneBinding) IsDraft() bool { return b.SessionID == "" }

// MatchesSession 按 identity key + sessionId 判等。
func (b PaneBinding) MatchesSession(scope PaneWorkspaceScope, sessionID string) bool {
	return b.SessionID != "" && b.SessionID == sessionID && b.WorkspaceScope.Key() == scope.Key()
}

// PaneLayoutSnapshot 是窗口内 draft 分屏布局；group 使用独立外壳。
type PaneLayoutSnapshot struct {
	Root          *PaneLayoutNode        `json:"root"`
	Panes         map[string]PaneBinding `json:"panes"`
	FocusedPaneID string                 `json:"focusedPaneId"`
}

// InitialPaneLayout 返回只有主面板的初始布局。
func InitialPaneLayout() PaneLayoutSnapshot {
	return PaneLayoutSnapshot{
		Root:          LeafNode(PrimaryPaneID),
		Panes:         map[string]PaneBinding{},
		FocusedPaneID: PrimaryPaneID,
	}
}

// LeafPaneIDs 前序收集叶子 pane id。
func LeafPaneIDs(node *PaneLayoutNode) []string {
	if node == nil {
		return nil
	}
	if node.Type == PaneNodeLeaf {
		return []string{node.PaneID}
	}
	ids := LeafPaneIDs(node.First)
	return append(ids, LeafPaneIDs(node.Second)...)
}

// CountPanes 返回叶子数量。
func CountPanes(snapshot PaneLayoutSnapshot) int { return len(LeafPaneIDs(snapshot.Root)) }

// CanAddPane 判断是否还能拆分（叶子数 < 上限）。
func CanAddPane(snapshot PaneLayoutSnapshot) bool {
	return CountPanes(snapshot) < MaxWorkbenchPanes
}

// ClampSplitRatio 把占比限制在 25%–75%；非有限值回默认 50%。
func ClampSplitRatio(ratio float64) float64 {
	if ratio != ratio || ratio < SplitRatioMin {
		if ratio != ratio {
			return DefaultSplitRatio
		}
		return SplitRatioMin
	}
	if ratio > SplitRatioMax {
		return SplitRatioMax
	}
	return ratio
}
