package app

import (
	"bytes"
	"io"
	"sync"
)

// terminalConn 是 MyGo terminal 的 Conn：Read 消费 Node PTY 输出，Write 把键输入写回服务。
// 它不启动进程、不解析 VT；退出先把缓冲排空，再返回 EOF。
type terminalConn struct {
	controller *TerminalController
	sessionID  string

	mu     sync.Mutex
	cond   *sync.Cond
	buffer bytes.Buffer
	closed bool
	ended  bool
	err    error
}

func (c *terminalConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for c.buffer.Len() == 0 && !c.closed && !c.ended {
		c.cond.Wait()
	}
	if c.buffer.Len() > 0 {
		return c.buffer.Read(p)
	}
	if c.closed {
		return 0, io.ErrClosedPipe
	}
	if c.err != nil {
		return 0, c.err
	}
	return 0, io.EOF
}

func (c *terminalConn) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	c.mu.Lock()
	if c.closed || c.ended {
		c.mu.Unlock()
		return 0, io.ErrClosedPipe
	}
	c.mu.Unlock()
	session := c.controller.session(c.sessionID)
	if session == nil {
		return 0, io.ErrClosedPipe
	}
	if err := c.controller.writeSession(session, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Resize 由 MyGo 视图在布局变化时调用；控制器只保留最新尺寸。
func (c *terminalConn) Resize(cols, rows int) error {
	if cols < 1 || rows < 1 {
		return nil
	}
	session := c.controller.session(c.sessionID)
	if session == nil {
		return io.ErrClosedPipe
	}
	c.controller.noteResize(session, cols, rows)
	return nil
}

func (c *terminalConn) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	c.cond.Broadcast()
	c.mu.Unlock()
	return nil
}

func (c *terminalConn) feed(data []byte) {
	if len(data) == 0 {
		return
	}
	c.mu.Lock()
	if !c.closed {
		c.buffer.Write(data)
	}
	c.cond.Broadcast()
	c.mu.Unlock()
}

func (c *terminalConn) finish() {
	c.mu.Lock()
	c.ended = true
	c.cond.Broadcast()
	c.mu.Unlock()
}
