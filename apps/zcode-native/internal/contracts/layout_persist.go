package contracts

import (
	"encoding/json"
	"fmt"
)

// 本文件是 ND10 布局持久化文档与严格 sanitize，对应
// packages/ui/src/v4/paneLayoutPersistence.ts 与 workbenchGroupStore.ts 的恢复段。
// 损坏或不完整的数据整体回初始布局；恢复出的 session 绑定进入待验证态。

// LayoutDocumentVersion 是当前布局文档版本。
const LayoutDocumentVersion = 1

// LayoutDocument 是窗口内布局的持久化投影。
type LayoutDocument struct {
	PaneLayout PaneLayoutSnapshot
	Groups     WorkbenchGroupSnapshot
}

// InitialLayoutDocument 返回初始布局文档。
func InitialLayoutDocument() LayoutDocument {
	return LayoutDocument{
		PaneLayout: InitialPaneLayout(),
		Groups:     InitialWorkbenchGroupSnapshot(),
	}
}

type persistedScope struct {
	WorkspacePath     string `json:"workspacePath"`
	WorkspaceIdentity string `json:"workspaceIdentity,omitempty"`
	RemoteSessionID   string `json:"remoteSessionId,omitempty"`
}

type persistedBinding struct {
	WorkspaceScope persistedScope `json:"workspaceScope"`
	SessionID      *string        `json:"sessionId"`
	ReadOnly       bool           `json:"readOnly,omitempty"`
}

type persistedNode struct {
	Type      PaneNodeType   `json:"type"`
	PaneID    string         `json:"paneId,omitempty"`
	ID        string         `json:"id,omitempty"`
	Direction SplitDirection `json:"direction,omitempty"`
	Ratio     *float64       `json:"ratio,omitempty"`
	First     *persistedNode `json:"first,omitempty"`
	Second    *persistedNode `json:"second,omitempty"`
}

type persistedPaneLayout struct {
	Root          *persistedNode              `json:"root"`
	Panes         map[string]persistedBinding `json:"panes"`
	FocusedPaneID string                      `json:"focusedPaneId"`
}

type persistedWorkbenchGroup struct {
	ID             string                      `json:"id"`
	PrimaryBinding persistedBinding            `json:"primaryBinding"`
	Root           *persistedNode              `json:"root"`
	Panes          map[string]persistedBinding `json:"panes"`
	FocusedPaneID  string                      `json:"focusedPaneId"`
	UpdatedAt      int64                       `json:"updatedAt"`
}

type persistedLayoutDocument struct {
	Version       int                       `json:"version"`
	PaneLayout    *persistedPaneLayout      `json:"paneLayout,omitempty"`
	Groups        []persistedWorkbenchGroup `json:"groups,omitempty"`
	ActiveGroupID string                    `json:"activeGroupId,omitempty"`
}

// ParseLayoutDocument 解析布局文档；JSON 损坏返回错误，分节不合法只回退该节。
func ParseLayoutDocument(raw []byte) (LayoutDocument, error) {
	var persisted persistedLayoutDocument
	if err := json.Unmarshal(raw, &persisted); err != nil {
		return LayoutDocument{}, fmt.Errorf("解析布局文档失败: %w", err)
	}
	document := InitialLayoutDocument()
	if persisted.PaneLayout != nil {
		if layout, ok := sanitizePaneLayout(*persisted.PaneLayout); ok {
			document.PaneLayout = layout
		}
	}
	if layout, ok := sanitizeGroups(persisted.Groups, persisted.ActiveGroupID); ok {
		document.Groups = layout
	}
	return document, nil
}

// EncodeLayoutDocument 序列化布局文档；恢复标记与只读标记不进入持久化。
func EncodeLayoutDocument(document LayoutDocument) ([]byte, error) {
	paneLayout := persistedPaneLayout{
		Root:          toPersistedNode(document.PaneLayout.Root),
		Panes:         toPersistedBindings(document.PaneLayout.Panes),
		FocusedPaneID: document.PaneLayout.FocusedPaneID,
	}
	groups := make([]persistedWorkbenchGroup, 0, len(document.Groups.Groups))
	for _, group := range document.Groups.Groups {
		panes := make(map[string]persistedBinding, len(group.Panes))
		for paneID, binding := range group.Panes {
			panes[paneID] = toPersistedBinding(binding.paneBinding())
		}
		groups = append(groups, persistedWorkbenchGroup{
			ID:             group.ID,
			PrimaryBinding: toPersistedBinding(group.PrimaryBinding.paneBinding()),
			Root:           toPersistedNode(group.Root),
			Panes:          panes,
			FocusedPaneID:  group.FocusedPaneID,
			UpdatedAt:      group.UpdatedAt,
		})
	}
	return json.Marshal(persistedLayoutDocument{
		Version:       LayoutDocumentVersion,
		PaneLayout:    &paneLayout,
		Groups:        groups,
		ActiveGroupID: document.Groups.ActiveGroupID,
	})
}

func sanitizePaneLayout(raw persistedPaneLayout) (PaneLayoutSnapshot, bool) {
	root, ok := sanitizeNode(raw.Root)
	if !ok {
		return PaneLayoutSnapshot{}, false
	}
	leafIDs := LeafPaneIDs(root)
	if len(leafIDs) > MaxWorkbenchPanes || !uniqueStrings(leafIDs) || countString(leafIDs, PrimaryPaneID) != 1 {
		return PaneLayoutSnapshot{}, false
	}
	panes := make(map[string]PaneBinding, len(leafIDs)-1)
	for _, paneID := range leafIDs {
		if paneID == PrimaryPaneID {
			continue
		}
		rawBinding, ok := raw.Panes[paneID]
		if !ok {
			return PaneLayoutSnapshot{}, false
		}
		binding, ok := sanitizeBinding(rawBinding, false)
		if !ok {
			return PaneLayoutSnapshot{}, false
		}
		panes[paneID] = binding
	}
	focused := raw.FocusedPaneID
	if !containsString(leafIDs, focused) {
		focused = PrimaryPaneID
	}
	return PaneLayoutSnapshot{Root: root, Panes: panes, FocusedPaneID: focused}, true
}

func sanitizeGroups(rawGroups []persistedWorkbenchGroup, activeGroupID string) (WorkbenchGroupSnapshot, bool) {
	groups := make(map[string]WorkbenchGroup, len(rawGroups))
	index := make(map[string]string, len(rawGroups))
	for _, raw := range rawGroups {
		group, ok := sanitizeGroup(raw)
		if !ok {
			continue
		}
		if _, duplicate := groups[group.ID]; duplicate {
			continue
		}
		duplicate := false
		for _, binding := range group.AllBindings() {
			if index[binding.Key()] != "" {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		groups[group.ID] = group
		for _, binding := range group.AllBindings() {
			index[binding.Key()] = group.ID
		}
	}
	if len(groups) == 0 {
		return WorkbenchGroupSnapshot{}, false
	}
	if _, ok := groups[activeGroupID]; !ok {
		activeGroupID = ""
	}
	return WorkbenchGroupSnapshot{ActiveGroupID: activeGroupID, Groups: groups, SessionIndex: RebuildSessionIndex(groups)}, true
}

func sanitizeGroup(raw persistedWorkbenchGroup) (WorkbenchGroup, bool) {
	if raw.ID == "" {
		return WorkbenchGroup{}, false
	}
	primary, ok := sanitizeBinding(raw.PrimaryBinding, true)
	if !ok {
		return WorkbenchGroup{}, false
	}
	root, ok := sanitizeNode(raw.Root)
	if !ok {
		return WorkbenchGroup{}, false
	}
	leafIDs := LeafPaneIDs(root)
	if len(leafIDs) > MaxWorkbenchPanes || len(leafIDs) < 2 || !uniqueStrings(leafIDs) || !containsString(leafIDs, PrimaryPaneID) {
		return WorkbenchGroup{}, false
	}
	panes := make(map[string]WorkbenchSessionBinding, len(leafIDs)-1)
	for _, paneID := range leafIDs {
		if paneID == PrimaryPaneID {
			continue
		}
		rawBinding, ok := raw.Panes[paneID]
		if !ok {
			return WorkbenchGroup{}, false
		}
		binding, ok := sanitizeBinding(rawBinding, true)
		if !ok {
			return WorkbenchGroup{}, false
		}
		panes[paneID] = workbenchSessionBinding(binding)
	}
	focused := raw.FocusedPaneID
	if !containsString(leafIDs, focused) {
		focused = PrimaryPaneID
	}
	return WorkbenchGroup{
		ID: raw.ID, PrimaryBinding: workbenchSessionBinding(primary), Root: root, Panes: panes,
		FocusedPaneID: focused, UpdatedAt: raw.UpdatedAt,
	}, true
}

func sanitizeNode(raw *persistedNode) (*PaneLayoutNode, bool) {
	if raw == nil {
		return nil, false
	}
	switch raw.Type {
	case PaneNodeLeaf:
		if raw.PaneID == "" {
			return nil, false
		}
		return LeafNode(raw.PaneID), true
	case PaneNodeSplit:
		if raw.ID == "" || !IsValidSplitDirection(raw.Direction) {
			return nil, false
		}
		first, ok := sanitizeNode(raw.First)
		if !ok {
			return nil, false
		}
		second, ok := sanitizeNode(raw.Second)
		if !ok {
			return nil, false
		}
		ratio := DefaultSplitRatio
		if raw.Ratio != nil {
			ratio = ClampSplitRatio(*raw.Ratio)
		}
		return SplitNode(raw.ID, raw.Direction, ratio, first, second), true
	default:
		return nil, false
	}
}

func sanitizeBinding(raw persistedBinding, requireSession bool) (PaneBinding, bool) {
	scope := PaneWorkspaceScope{
		WorkspacePath:     raw.WorkspaceScope.WorkspacePath,
		WorkspaceIdentity: raw.WorkspaceScope.WorkspaceIdentity,
		RemoteSessionID:   raw.WorkspaceScope.RemoteSessionID,
	}
	if scope.Validate() != nil {
		return PaneBinding{}, false
	}
	if raw.ReadOnly {
		// 原版恢复时丢弃含 readOnly 的旧 group：子会话详情已迁到右侧标签。
		return PaneBinding{}, false
	}
	sessionID := ""
	if raw.SessionID != nil {
		sessionID = *raw.SessionID
	}
	if requireSession && sessionID == "" {
		return PaneBinding{}, false
	}
	return PaneBinding{
		WorkspaceScope:      scope,
		SessionID:           sessionID,
		RestoredUnvalidated: sessionID != "",
	}, true
}

func workbenchSessionBinding(binding PaneBinding) WorkbenchSessionBinding {
	return WorkbenchSessionBinding{
		WorkspaceScope:      binding.WorkspaceScope,
		SessionID:           binding.SessionID,
		ReadOnly:            binding.ReadOnly,
		RestoredUnvalidated: binding.RestoredUnvalidated,
	}
}

func toPersistedNode(node *PaneLayoutNode) *persistedNode {
	if node == nil {
		return nil
	}
	if node.Type == PaneNodeLeaf {
		return &persistedNode{Type: PaneNodeLeaf, PaneID: node.PaneID}
	}
	ratio := node.Ratio
	return &persistedNode{
		Type:      PaneNodeSplit,
		ID:        node.SplitID,
		Direction: node.Direction,
		Ratio:     &ratio,
		First:     toPersistedNode(node.First),
		Second:    toPersistedNode(node.Second),
	}
}

func toPersistedBindings(panes map[string]PaneBinding) map[string]persistedBinding {
	converted := make(map[string]persistedBinding, len(panes))
	for paneID, binding := range panes {
		converted[paneID] = toPersistedBinding(binding)
	}
	return converted
}

func toPersistedBinding(binding PaneBinding) persistedBinding {
	persisted := persistedBinding{
		WorkspaceScope: persistedScope{
			WorkspacePath:     binding.WorkspaceScope.WorkspacePath,
			WorkspaceIdentity: binding.WorkspaceScope.WorkspaceIdentity,
			RemoteSessionID:   binding.WorkspaceScope.RemoteSessionID,
		},
		ReadOnly: binding.ReadOnly,
	}
	if binding.SessionID != "" {
		sessionID := binding.SessionID
		persisted.SessionID = &sessionID
	}
	return persisted
}

func uniqueStrings(values []string) bool {
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		if _, duplicate := seen[value]; duplicate {
			return false
		}
		seen[value] = struct{}{}
	}
	return true
}

func countString(values []string, target string) int {
	count := 0
	for _, value := range values {
		if value == target {
			count++
		}
	}
	return count
}
