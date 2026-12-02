package app

import (
	"context"
	"strconv"
	"time"

	"zcode-native/internal/contracts"
)

func (c *TerminalController) disposeSession(session *terminalSession) {
	if session == nil {
		return
	}
	c.mu.Lock()
	if c.sessions[session.id] != session {
		c.mu.Unlock()
		return
	}
	delete(c.sessions, session.id)
	c.mu.Unlock()
	c.terminateSession(session)
}

// terminateSession 释放已经移出 registry 的会话资源；显式关闭必须 dispose 服务端 PTY。
func (c *TerminalController) terminateSession(session *terminalSession) {
	session.mu.Lock()
	hostID, data, exit, cancel := session.hostID, session.data, session.exit, session.cancel
	session.hostID, session.data, session.exit = "", nil, nil
	session.status = terminalSessionExited
	session.mu.Unlock()
	session.conn.finish()
	if cancel != nil {
		cancel()
	}
	if data != nil {
		_ = data.Close()
	}
	if exit != nil {
		_ = exit.Close()
	}
	if hostID != "" {
		ctx, done := context.WithTimeout(context.Background(), 5*time.Second)
		_ = c.source.Dispose(ctx, hostID)
		done()
	}
}

// Close 释放全部终端；窗口退出前调用。PTY 由服务端最终回收。
func (c *TerminalController) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.generation++
	sessions := make([]*terminalSession, 0, len(c.sessions))
	for _, session := range c.sessions {
		sessions = append(sessions, session)
	}
	c.sessions = map[string]*terminalSession{}
	c.bottom = map[string]*terminalWorkspace{}
	c.side = map[string]*terminalSideSession{}
	c.mu.Unlock()
	c.cancel()
	for _, session := range sessions {
		session.mu.Lock()
		hostID, data, exit, cancel := session.hostID, session.data, session.exit, session.cancel
		session.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		if data != nil {
			_ = data.Close()
		}
		if exit != nil {
			_ = exit.Close()
		}
		_ = session.conn.Close()
		if hostID != "" {
			ctx, done := context.WithTimeout(context.Background(), 5*time.Second)
			_ = c.source.Dispose(ctx, hostID)
			done()
		}
	}
}

func (c *TerminalController) fireNotify() {
	if c == nil || c.notify == nil {
		return
	}
	c.notify()
}

func (s *terminalSession) view() TerminalSessionView {
	s.mu.Lock()
	defer s.mu.Unlock()
	view := TerminalSessionView{
		ID: s.id, WorkspaceKey: s.workspaceKey, Kind: s.kind, Index: s.index,
		Status: s.status, Profile: s.profile, Error: s.errText, Cwd: s.cwd,
	}
	if s.exitCode != nil {
		code := *s.exitCode
		view.ExitCode = &code
	}
	if s.conn != nil {
		// pending 时也暴露 Conn；UI 只有 Ready 才创建 VT，但控制器测试与重试需要稳定句柄。
		view.Conn = s.conn
	}
	return view
}

func workspaceTabs(sessions []*terminalSession) []contracts.TerminalTab {
	tabs := make([]contracts.TerminalTab, 0, len(sessions))
	for _, session := range sessions {
		tabs = append(tabs, contracts.TerminalTab{SessionID: session.id, Index: session.index})
	}
	return tabs
}

func filterSessions(sessions []*terminalSession, removeID string) []*terminalSession {
	next := make([]*terminalSession, 0, len(sessions))
	for _, session := range sessions {
		if session.id != removeID {
			next = append(next, session)
		}
	}
	return next
}

func formatUint(value uint64) string {
	return strconv.FormatUint(value, 10)
}
