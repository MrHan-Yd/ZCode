package contracts

// PromoteScope 把 Root 草稿原子地提升到真实 session scope。
//
// 要求同 workspace、来源是 __draft__、目标不是 Root；来源不存在时不移动。
func (d DraftDocument) PromoteScope(from, to DraftScope) (DraftDocument, bool) {
	if !from.IsRoot() || to.IsRoot() || to.SessionID == "" ||
		from.WorkspaceKey() != to.WorkspaceKey() || from.Key() == to.Key() {
		return d, false
	}
	source, ok := d.Draft(from)
	if !ok {
		return d, false
	}
	next := d.clone()
	workspace := next.ensureWorkspace(to.WorkspaceKey())
	workspace.Scopes[to.ScopeID()] = source
	next.Workspaces[to.WorkspaceKey()] = workspace
	next.removeScope(from)
	return next, true
}

// SeedImportedScope 在分享导入创建 session 后准备目标草稿。
//
// 复用会话或已有目标草稿时不覆盖；Root 有模式时只继承配置、不带正文，
// 否则只标记首次导入初始化。
func (d DraftDocument) SeedImportedScope(root, session DraftScope, reused bool) (DraftDocument, bool) {
	if reused || !root.IsRoot() || session.IsRoot() || session.SessionID == "" ||
		root.WorkspaceKey() != session.WorkspaceKey() {
		return d, false
	}
	if _, exists := d.Draft(session); exists {
		return d, false
	}
	seeded := ComposerDraft{InitializeFromNewTask: true}
	if source, ok := d.Draft(root); ok && source.Mode != "" {
		seeded = ComposerDraft{Mode: source.Mode, PlanEnabled: source.PlanEnabled}
		if source.ModelSelection != nil {
			selection := *source.ModelSelection
			seeded.ModelSelection = &selection
		}
	}
	next := d.clone()
	workspace := next.ensureWorkspace(session.WorkspaceKey())
	workspace.Scopes[session.ScopeID()] = seeded
	next.Workspaces[session.WorkspaceKey()] = workspace
	return next, true
}

// TransferRootScope 把 Root 草稿从 source workspace 移到 target workspace。
//
// 只移动 Root；目标已有 Root 草稿时被覆盖（与原版 replaceComposerDraft 一致）。
func (d DraftDocument) TransferRootScope(source, target PaneWorkspaceScope) (DraftDocument, bool) {
	if source.Key() == target.Key() {
		return d, false
	}
	from := NewDraftScope(source, "")
	to := NewDraftScope(target, "")
	draft, ok := d.Draft(from)
	if !ok {
		return d, false
	}
	next := d.clone()
	workspace := next.ensureWorkspace(to.WorkspaceKey())
	workspace.Scopes[to.ScopeID()] = draft
	next.Workspaces[to.WorkspaceKey()] = workspace
	next.removeScope(from)
	return next, true
}
