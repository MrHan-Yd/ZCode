package contracts

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// 本文件是 ND11 草稿文档的 DTO 与严格 sanitize，对应
// packages/ui/src/v4/composer/composerDraftStore.ts 的读写段。

type persistedDraftDocument struct {
	Version    int                                `json:"version"`
	Workspaces map[string]persistedDraftWorkspace `json:"workspaces,omitempty"`
}

type persistedDraftWorkspace struct {
	Scopes map[string]persistedDraft `json:"scopes,omitempty"`
}

type persistedDraft struct {
	Text                  *string              `json:"text"`
	EditorStateJSON       string               `json:"editorStateJson,omitempty"`
	Mention               *ComposerMention     `json:"mention,omitempty"`
	References            []DraftReference     `json:"references,omitempty"`
	Mode                  string               `json:"mode,omitempty"`
	PlanEnabled           *bool                `json:"planEnabled,omitempty"`
	ModelSelection        *DraftModelSelection `json:"modelSelection,omitempty"`
	OrchestrationEnabled  bool                 `json:"orchestrationEnabled,omitempty"`
	SubagentPool          []string             `json:"subagentPool,omitempty"`
	OrchestrationTouched  bool                 `json:"orchestrationTouched,omitempty"`
	LastPlanTransitionID  string               `json:"lastPlanTransitionId,omitempty"`
	LastPermissionGrantID string               `json:"lastPermissionGrantId,omitempty"`
	InitializeFromNewTask bool                 `json:"initializeFromNewTask,omitempty"`
	UpdatedAt             int64                `json:"updatedAt,omitempty"`
}

// ParseDraftDocument 解析草稿文档；JSON 损坏返回错误，版本不符或单条不合法按规则丢弃。
func ParseDraftDocument(raw []byte) (DraftDocument, error) {
	var persisted persistedDraftDocument
	if err := json.Unmarshal(raw, &persisted); err != nil {
		return DraftDocument{}, fmt.Errorf("解析草稿文档失败: %w", err)
	}
	document := EmptyDraftDocument()
	if persisted.Version != DraftDocumentVersion {
		return document, nil
	}
	workspaceKeys := sortedKeys(persisted.Workspaces)
	if len(workspaceKeys) > MaxDraftWorkspaces {
		workspaceKeys = workspaceKeys[:MaxDraftWorkspaces]
	}
	for _, workspaceKey := range workspaceKeys {
		if !validDraftKey(workspaceKey) {
			continue
		}
		rawScopes := persisted.Workspaces[workspaceKey].Scopes
		scopeKeys := sortedKeys(rawScopes)
		if len(scopeKeys) > MaxDraftScopesPerWorkspace {
			scopeKeys = scopeKeys[:MaxDraftScopesPerWorkspace]
		}
		scopes := make(map[string]ComposerDraft, len(scopeKeys))
		for _, scopeKey := range scopeKeys {
			if !validDraftKey(scopeKey) {
				continue
			}
			draft, ok := parsePersistedDraft(rawScopes[scopeKey])
			if !ok || draft.IsEmpty() {
				continue
			}
			scopes[scopeKey] = draft
		}
		if len(scopes) > 0 {
			document.Workspaces[workspaceKey] = DraftWorkspace{Scopes: scopes}
		}
	}
	return document, nil
}

func parsePersistedDraft(raw persistedDraft) (ComposerDraft, bool) {
	if raw.Text == nil {
		return ComposerDraft{}, false
	}
	draft := ComposerDraft{
		Text:                  *raw.Text,
		EditorStateJSON:       raw.EditorStateJSON,
		References:            raw.References,
		Mode:                  ComposerMode(raw.Mode),
		PlanEnabled:           raw.PlanEnabled != nil && *raw.PlanEnabled,
		OrchestrationEnabled:  raw.OrchestrationEnabled,
		SubagentPool:          raw.SubagentPool,
		OrchestrationTouched:  raw.OrchestrationTouched,
		LastPlanTransitionID:  raw.LastPlanTransitionID,
		LastPermissionGrantID: raw.LastPermissionGrantID,
		InitializeFromNewTask: raw.InitializeFromNewTask,
		UpdatedAt:             raw.UpdatedAt,
	}
	// 原版只在没有显式 planEnabled 时由 mode 推导；plan 本身读回 build。
	if raw.PlanEnabled == nil && draft.Mode == ComposerModePlan {
		draft.PlanEnabled = true
	}
	if draft.Mode == ComposerModePlan {
		draft.Mode = ComposerModeBuild
	}
	if raw.Mention != nil {
		mention := *raw.Mention
		draft.Mention = &mention
	}
	if raw.ModelSelection != nil {
		selection := *raw.ModelSelection
		draft.ModelSelection = &selection
	}
	normalized, ok := NormalizeComposerDraft(draft)
	return normalized, ok
}

// EncodeDraftDocument 序列化草稿文档；空草稿与空 workspace 不落盘。
func EncodeDraftDocument(document DraftDocument) ([]byte, error) {
	persisted := persistedDraftDocument{
		Version:    DraftDocumentVersion,
		Workspaces: map[string]persistedDraftWorkspace{},
	}
	workspaceKeys := sortedKeys(document.Workspaces)
	if len(workspaceKeys) > MaxDraftWorkspaces {
		workspaceKeys = workspaceKeys[:MaxDraftWorkspaces]
	}
	for _, workspaceKey := range workspaceKeys {
		if !validDraftKey(workspaceKey) {
			continue
		}
		workspace := document.Workspaces[workspaceKey]
		scopeKeys := sortedKeys(workspace.Scopes)
		if len(scopeKeys) > MaxDraftScopesPerWorkspace {
			scopeKeys = scopeKeys[:MaxDraftScopesPerWorkspace]
		}
		scopes := make(map[string]persistedDraft, len(scopeKeys))
		for _, scopeKey := range scopeKeys {
			if !validDraftKey(scopeKey) {
				continue
			}
			draft, ok := NormalizeComposerDraft(workspace.Scopes[scopeKey].Clone())
			if !ok || draft.IsEmpty() {
				continue
			}
			scopes[scopeKey] = toPersistedDraft(draft)
		}
		if len(scopes) > 0 {
			persisted.Workspaces[workspaceKey] = persistedDraftWorkspace{Scopes: scopes}
		}
	}
	return json.Marshal(persisted)
}

func toPersistedDraft(draft ComposerDraft) persistedDraft {
	text := draft.Text
	persisted := persistedDraft{
		Text:                  &text,
		EditorStateJSON:       draft.EditorStateJSON,
		Mention:               draft.Mention,
		References:            draft.References,
		Mode:                  string(draft.Mode),
		ModelSelection:        draft.ModelSelection,
		OrchestrationEnabled:  draft.OrchestrationEnabled,
		SubagentPool:          draft.SubagentPool,
		OrchestrationTouched:  draft.OrchestrationTouched,
		LastPlanTransitionID:  draft.LastPlanTransitionID,
		LastPermissionGrantID: draft.LastPermissionGrantID,
		InitializeFromNewTask: draft.InitializeFromNewTask,
		UpdatedAt:             draft.UpdatedAt,
	}
	if draft.Mode != "" || draft.PlanEnabled {
		planEnabled := draft.PlanEnabled
		persisted.PlanEnabled = &planEnabled
	}
	return persisted
}

func validDraftKey(key string) bool {
	if key == "" || len(key) > MaxDraftKeyBytes {
		return false
	}
	return key == strings.TrimSpace(key)
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
