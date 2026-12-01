package contracts

// DraftDocumentVersion 是当前草稿文档版本；版本不符整体回空文档。
const DraftDocumentVersion = 1

// 文档规模上限；超出时按 key 排序截断，避免损坏数据造成无界内存。
const (
	MaxDraftWorkspaces         = 256
	MaxDraftScopesPerWorkspace = 256
	MaxDraftKeyBytes           = 4096
)

// DraftWorkspace 是一个 workspace 身份下的 scope 集合。
type DraftWorkspace struct {
	Scopes map[string]ComposerDraft
}

// DraftDocument 是窗口内全部草稿的持久化投影。
type DraftDocument struct {
	Workspaces map[string]DraftWorkspace
}

// EmptyDraftDocument 返回空文档。
func EmptyDraftDocument() DraftDocument {
	return DraftDocument{Workspaces: map[string]DraftWorkspace{}}
}

// Draft 读取一个 scope 的草稿副本。
func (d DraftDocument) Draft(scope DraftScope) (ComposerDraft, bool) {
	workspace, ok := d.Workspaces[scope.WorkspaceKey()]
	if !ok {
		return ComposerDraft{}, false
	}
	draft, ok := workspace.Scopes[scope.ScopeID()]
	if !ok {
		return ComposerDraft{}, false
	}
	return draft.Clone(), true
}

// WithDraft 写入或删除一个 scope；空草稿按原版规则删除。
func (d DraftDocument) WithDraft(scope DraftScope, draft ComposerDraft) (DraftDocument, bool) {
	if scope.Validate() != nil {
		return d, false
	}
	normalized, ok := NormalizeComposerDraft(draft.Clone())
	if !ok {
		return d, false
	}
	next := d.clone()
	if normalized.IsEmpty() {
		next.removeScope(scope)
		return next, true
	}
	workspace := next.ensureWorkspace(scope.WorkspaceKey())
	workspace.Scopes[scope.ScopeID()] = normalized
	next.Workspaces[scope.WorkspaceKey()] = workspace
	return next, true
}

// WithoutScope 删除一个 scope（显式清空）。
func (d DraftDocument) WithoutScope(scope DraftScope) (DraftDocument, bool) {
	next := d.clone()
	return next, next.removeScope(scope)
}

func (d DraftDocument) clone() DraftDocument {
	cloned := DraftDocument{Workspaces: make(map[string]DraftWorkspace, len(d.Workspaces))}
	for key, workspace := range d.Workspaces {
		scopes := make(map[string]ComposerDraft, len(workspace.Scopes))
		for scopeKey, draft := range workspace.Scopes {
			scopes[scopeKey] = draft
		}
		cloned.Workspaces[key] = DraftWorkspace{Scopes: scopes}
	}
	return cloned
}

func (d DraftDocument) ensureWorkspace(key string) DraftWorkspace {
	workspace, ok := d.Workspaces[key]
	if !ok {
		return DraftWorkspace{Scopes: map[string]ComposerDraft{}}
	}
	if workspace.Scopes == nil {
		workspace.Scopes = map[string]ComposerDraft{}
	}
	return workspace
}

func (d DraftDocument) removeScope(scope DraftScope) bool {
	workspace, ok := d.Workspaces[scope.WorkspaceKey()]
	if !ok {
		return false
	}
	if _, exists := workspace.Scopes[scope.ScopeID()]; !exists {
		return false
	}
	delete(workspace.Scopes, scope.ScopeID())
	if len(workspace.Scopes) == 0 {
		delete(d.Workspaces, scope.WorkspaceKey())
	} else {
		d.Workspaces[scope.WorkspaceKey()] = workspace
	}
	return true
}
