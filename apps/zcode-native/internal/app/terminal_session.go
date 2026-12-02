package app

import (
	"context"
	"io"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

func (c *TerminalController) startSession(ctx context.Context, session *terminalSession) {
	params := contracts.TerminalCreateParams{Cols: 80, Rows: 24, Cwd: session.cwd}
	session.mu.Lock()
	if session.pending != nil {
		params.Cols, params.Rows = session.pending.cols, session.pending.rows
	}
	session.mu.Unlock()
	profile, err := c.source.Create(ctx, params)
	if err != nil {
		c.failSession(session, err.Error())
		return
	}
	if err := profile.Validate(); err != nil {
		c.failSession(session, err.Error())
		return
	}
	data, dataErr := c.source.Data(ctx, profile.ID)
	exit, exitErr := c.source.Exit(ctx, profile.ID)
	if dataErr != nil || exitErr != nil {
		if data != nil {
			_ = data.Close()
		}
		if exit != nil {
			_ = exit.Close()
		}
		disposeCtx, done := context.WithTimeout(context.Background(), 5*time.Second)
		_ = c.source.Dispose(disposeCtx, profile.ID)
		done()
		if dataErr != nil {
			c.failSession(session, dataErr.Error())
		} else {
			c.failSession(session, exitErr.Error())
		}
		return
	}

	c.mu.Lock()
	current := c.sessions[session.id] == session && !c.closed
	if !current {
		c.mu.Unlock()
		_ = data.Close()
		_ = exit.Close()
		disposeCtx, done := context.WithTimeout(context.Background(), 5*time.Second)
		_ = c.source.Dispose(disposeCtx, profile.ID)
		done()
		return
	}
	session.mu.Lock()
	session.hostID, session.profile, session.data, session.exit = profile.ID, profile, data, exit
	session.status, session.errText = terminalSessionReady, ""
	pending := session.pending
	session.pending = nil
	if pending != nil {
		session.lastSize = pending
	}
	session.mu.Unlock()
	c.mu.Unlock()
	c.fireNotify()
	go c.pumpData(ctx, session, data)
	go c.pumpExit(ctx, session, exit)
	if pending != nil {
		c.applyResize(session, pending.cols, pending.rows)
	}
}

func (c *TerminalController) pumpData(ctx context.Context, session *terminalSession, stream ports.TerminalDataStream) {
	for {
		select {
		case data, ok := <-stream.Data():
			if !ok {
				if err := stream.Err(); err != nil {
					c.noteSessionError(session, err.Error())
				}
				return
			}
			session.conn.feed(data)
		case <-ctx.Done():
			return
		case <-c.ctx.Done():
			return
		}
	}
}

func (c *TerminalController) pumpExit(ctx context.Context, session *terminalSession, stream ports.TerminalExitStream) {
	for {
		select {
		case code, ok := <-stream.Exit():
			if !ok {
				if err := stream.Err(); err != nil {
					c.finishSession(session, nil, err.Error())
				} else {
					c.finishSession(session, nil, "")
				}
				return
			}
			value := code
			c.finishSession(session, &value, "")
			return
		case <-ctx.Done():
			return
		case <-c.ctx.Done():
			return
		}
	}
}

func (c *TerminalController) failSession(session *terminalSession, message string) {
	c.mu.Lock()
	if c.sessions[session.id] != session || c.closed {
		c.mu.Unlock()
		return
	}
	session.mu.Lock()
	session.status, session.errText = terminalSessionFailed, message
	session.mu.Unlock()
	c.mu.Unlock()
	c.fireNotify()
}

func (c *TerminalController) noteSessionError(session *terminalSession, message string) {
	if message == "" {
		return
	}
	c.mu.Lock()
	if c.sessions[session.id] != session || c.closed {
		c.mu.Unlock()
		return
	}
	session.mu.Lock()
	if session.status == terminalSessionReady {
		session.errText = message
	}
	session.mu.Unlock()
	c.mu.Unlock()
	c.fireNotify()
}

func (c *TerminalController) finishSession(session *terminalSession, code *int, message string) {
	c.mu.Lock()
	if c.sessions[session.id] != session || c.closed {
		c.mu.Unlock()
		return
	}
	session.mu.Lock()
	session.status, session.exitCode, session.errText = terminalSessionExited, code, message
	session.mu.Unlock()
	session.conn.finish()
	workspace := c.bottom[session.workspaceKey]
	if session.kind == "bottom" && workspace != nil {
		_, active, action := contracts.PlanExitTerminalTab(workspaceTabs(workspace.sessions), workspace.activeID, session.id)
		if action == contracts.TerminalTabActionHidePanel {
			workspace.visible = false
			workspace.sessions = nil
			workspace.activeID = ""
			c.removeSessionLocked(session)
		} else if action == contracts.TerminalTabActionRemoveTab {
			workspace.sessions = filterSessions(workspace.sessions, session.id)
			workspace.activeID = active
			c.removeSessionLocked(session)
		} else {
			// tab 已被手动关闭但退出事件迟到：只清理登记，不再改面板。
			c.removeSessionLocked(session)
		}
	} else if session.kind == "side" {
		// 侧栏保留已退出的 tab 与 screen；关闭 tab 时才释放。
	}
	c.mu.Unlock()
	c.fireNotify()
}

func (c *TerminalController) removeSessionLocked(session *terminalSession) {
	delete(c.sessions, session.id)
	session.mu.Lock()
	data, exit, cancel := session.data, session.exit, session.cancel
	session.data, session.exit = nil, nil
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
}

func (c *TerminalController) noteResize(session *terminalSession, cols, rows int) {
	if cols < 1 || rows < 1 {
		return
	}
	session.mu.Lock()
	if session.status != terminalSessionReady || session.hostID == "" {
		session.pending = &terminalSize{cols: cols, rows: rows}
		session.mu.Unlock()
		return
	}
	if session.lastSize != nil && session.lastSize.cols == cols && session.lastSize.rows == rows {
		session.mu.Unlock()
		return
	}
	session.lastSize = &terminalSize{cols: cols, rows: rows}
	session.pending = nil
	session.mu.Unlock()
	c.applyResize(session, cols, rows)
}

func (c *TerminalController) applyResize(session *terminalSession, cols, rows int) {
	session.mu.Lock()
	hostID := session.hostID
	session.mu.Unlock()
	if hostID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(c.ctx, 5*time.Second)
	defer cancel()
	if err := c.source.Resize(ctx, hostID, cols, rows); err != nil {
		c.noteSessionError(session, err.Error())
	}
}

func (c *TerminalController) writeSession(session *terminalSession, data []byte) error {
	session.mu.Lock()
	hostID, ready := session.hostID, session.status == terminalSessionReady
	session.mu.Unlock()
	if !ready || hostID == "" {
		return io.ErrClosedPipe
	}
	ctx, cancel := context.WithTimeout(c.ctx, 10*time.Second)
	defer cancel()
	if err := c.source.Write(ctx, hostID, data); err != nil {
		c.noteSessionError(session, err.Error())
		return err
	}
	return nil
}
