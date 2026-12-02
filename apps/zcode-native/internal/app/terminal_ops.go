package app

import "zcode-native/internal/contracts"

// EnsureBottom 确保 workspace 至少有一个底部终端 tab，并展开面板。
func (c *TerminalController) EnsureBottom(workspaceKey, cwd string) bool {
	if c == nil || c.source == nil || workspaceKey == "" {
		return false
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	workspace := c.bottom[workspaceKey]
	if workspace == nil {
		workspace = &terminalWorkspace{cwd: cwd}
		c.bottom[workspaceKey] = workspace
	}
	if workspace.cwd == "" {
		workspace.cwd = cwd
	}
	if len(workspace.sessions) == 0 {
		session := c.createSessionLocked(workspaceKey, workspace.cwd, "bottom", 1)
		workspace.sessions = append(workspace.sessions, session)
		workspace.activeID = session.id
	}
	workspace.visible = true
	c.mu.Unlock()
	c.fireNotify()
	return true
}

// ToggleBottom 切换底部面板；展开时懒创建终端。
func (c *TerminalController) ToggleBottom(workspaceKey, cwd string) bool {
	if c == nil || c.source == nil || workspaceKey == "" {
		return false
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	if workspace := c.bottom[workspaceKey]; workspace != nil && workspace.visible {
		workspace.visible = false
		c.mu.Unlock()
		c.fireNotify()
		return false
	}
	c.mu.Unlock()
	return c.EnsureBottom(workspaceKey, cwd)
}

// HideBottom 收起面板但不释放 PTY。
func (c *TerminalController) HideBottom(workspaceKey string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	changed := false
	if workspace := c.bottom[workspaceKey]; workspace != nil && workspace.visible {
		workspace.visible = false
		changed = true
	}
	c.mu.Unlock()
	if changed {
		c.fireNotify()
	}
}

// NewBottomTab 在 workspace 中新建一个底部终端并激活。
func (c *TerminalController) NewBottomTab(workspaceKey, cwd string) bool {
	if c == nil || c.source == nil || workspaceKey == "" {
		return false
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	workspace := c.bottom[workspaceKey]
	if workspace == nil {
		workspace = &terminalWorkspace{cwd: cwd}
		c.bottom[workspaceKey] = workspace
	}
	if workspace.cwd == "" {
		workspace.cwd = cwd
	}
	index := contracts.NextTerminalIndex(workspaceTabs(workspace.sessions))
	session := c.createSessionLocked(workspaceKey, workspace.cwd, "bottom", index)
	workspace.sessions = append(workspace.sessions, session)
	workspace.activeID = session.id
	workspace.visible = true
	c.mu.Unlock()
	c.fireNotify()
	return true
}

// ActivateBottom 切换 active tab。
func (c *TerminalController) ActivateBottom(workspaceKey, sessionID string) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	workspace := c.bottom[workspaceKey]
	if workspace == nil {
		c.mu.Unlock()
		return false
	}
	found := false
	for _, session := range workspace.sessions {
		if session.id == sessionID {
			found = true
			break
		}
	}
	if !found {
		c.mu.Unlock()
		return false
	}
	workspace.activeID = sessionID
	c.mu.Unlock()
	c.fireNotify()
	return true
}

// CloseBottomTab 关闭一个底部 tab；最后一个 tab 只收起面板并保活。
func (c *TerminalController) CloseBottomTab(workspaceKey, sessionID string) bool {
	if c == nil {
		return false
	}
	var dispose *terminalSession
	c.mu.Lock()
	workspace := c.bottom[workspaceKey]
	if workspace == nil {
		c.mu.Unlock()
		return false
	}
	_, active, action := contracts.PlanCloseTerminalTab(workspaceTabs(workspace.sessions), workspace.activeID, sessionID)
	switch action {
	case contracts.TerminalTabActionHidePanel:
		workspace.visible = false
	case contracts.TerminalTabActionRemoveTab:
		workspace.sessions = filterSessions(workspace.sessions, sessionID)
		workspace.activeID = active
		dispose = c.sessions[sessionID]
	default:
		c.mu.Unlock()
		return false
	}
	c.mu.Unlock()
	if dispose != nil {
		c.disposeSession(dispose)
	}
	c.fireNotify()
	return true
}

// EnsureSide 确保一个侧栏 terminal tab 拥有会话；切换 workspace/tab 只复用，不重建。
func (c *TerminalController) EnsureSide(tabID, workspaceKey, cwd string) bool {
	if c == nil || c.source == nil || tabID == "" || workspaceKey == "" {
		return false
	}
	var dispose *terminalSession
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	side := c.side[tabID]
	if side != nil {
		if side.workspaceKey == workspaceKey && c.sessions[side.session.id] == side.session {
			c.mu.Unlock()
			return true
		}
		dispose = side.session
		delete(c.side, tabID)
	}
	session := c.createSessionLocked(workspaceKey, cwd, "side", 0)
	c.side[tabID] = &terminalSideSession{tabID: tabID, workspaceKey: workspaceKey, session: session}
	c.mu.Unlock()
	if dispose != nil {
		c.disposeSession(dispose)
	}
	c.fireNotify()
	return true
}

// CloseSide 释放侧栏 tab 的 PTY、订阅与 VT；重开是新的 shell。
func (c *TerminalController) CloseSide(tabID string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	side := c.side[tabID]
	if side == nil {
		c.mu.Unlock()
		return
	}
	delete(c.side, tabID)
	c.mu.Unlock()
	c.disposeSession(side.session)
	c.fireNotify()
}

// RestartBottom 重试失败或退出的底部会话，保持原 tab 编号与位置。
func (c *TerminalController) RestartBottom(workspaceKey, sessionID string) bool {
	if c == nil || c.source == nil {
		return false
	}
	var dispose *terminalSession
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	workspace := c.bottom[workspaceKey]
	if workspace == nil {
		c.mu.Unlock()
		return false
	}
	for index, session := range workspace.sessions {
		if session.id != sessionID {
			continue
		}
		cwd := session.cwd
		if cwd == "" {
			cwd = workspace.cwd
		}
		next := c.createSessionLocked(workspaceKey, cwd, "bottom", session.index)
		workspace.sessions[index] = next
		workspace.activeID = next.id
		workspace.visible = true
		dispose = session
		break
	}
	c.mu.Unlock()
	if dispose != nil {
		c.disposeSession(dispose)
	}
	c.fireNotify()
	return dispose != nil
}

// RestartSide 重试侧栏会话；tab 本身不变，重开是新的 shell。
func (c *TerminalController) RestartSide(tabID string) bool {
	if c == nil || c.source == nil {
		return false
	}
	var dispose *terminalSession
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	side := c.side[tabID]
	if side == nil {
		c.mu.Unlock()
		return false
	}
	next := c.createSessionLocked(side.workspaceKey, side.session.cwd, "side", 0)
	dispose = side.session
	c.side[tabID] = &terminalSideSession{tabID: tabID, workspaceKey: side.workspaceKey, session: next}
	c.mu.Unlock()
	c.disposeSession(dispose)
	c.fireNotify()
	return true
}

// CloseWorkspace 释放一个 workspace 的底部与侧栏会话。
func (c *TerminalController) CloseWorkspace(workspaceKey string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	sessions := make([]*terminalSession, 0)
	if workspace := c.bottom[workspaceKey]; workspace != nil {
		sessions = append(sessions, workspace.sessions...)
		delete(c.bottom, workspaceKey)
	}
	for tabID, side := range c.side {
		if side.workspaceKey == workspaceKey {
			sessions = append(sessions, side.session)
			delete(c.side, tabID)
		}
	}
	c.mu.Unlock()
	for _, session := range sessions {
		c.disposeSession(session)
	}
	c.fireNotify()
}

// ReconcileWorkspaces 回收已关闭 workspace 的终端；由视图每帧调用，幂等。
func (c *TerminalController) ReconcileWorkspaces(open []string) {
	if c == nil || len(open) == 0 {
		// 启动阶段 workspace 列表尚未加载时不能把已有终端当成已关闭。
		return
	}
	set := make(map[string]struct{}, len(open))
	for _, key := range open {
		set[key] = struct{}{}
	}
	c.mu.Lock()
	stale := map[string]struct{}{}
	for key := range c.bottom {
		if _, ok := set[key]; !ok {
			stale[key] = struct{}{}
			delete(c.bottom, key)
		}
	}
	for tabID, side := range c.side {
		if _, ok := set[side.workspaceKey]; !ok {
			stale[side.workspaceKey] = struct{}{}
			delete(c.side, tabID)
		}
	}
	var sessions []*terminalSession
	for id, session := range c.sessions {
		if _, ok := stale[session.workspaceKey]; ok {
			sessions = append(sessions, session)
			delete(c.sessions, id)
		}
	}
	c.mu.Unlock()
	for _, session := range sessions {
		c.terminateSession(session)
	}
	if len(sessions) > 0 {
		c.fireNotify()
	}
}
