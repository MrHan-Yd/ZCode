package app

import (
	"context"
	"io"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// TerminalController 拥有原生 terminal 会话记录、底部/侧栏 tab 与面板可见性。
// PTY、shell 和 profile 的事实始终由 Node terminal 服务拥有；这里不启动 shell。
type TerminalController struct {
	source ports.TerminalService
	notify func()

	ctx    context.Context
	cancel context.CancelFunc

	mu         sync.Mutex
	closed     bool
	generation uint64
	nextID     uint64
	sessions   map[string]*terminalSession
	bottom     map[string]*terminalWorkspace
	side       map[string]*terminalSideSession
}

type terminalSessionStatus string

const (
	terminalSessionPending terminalSessionStatus = "pending"
	terminalSessionReady   terminalSessionStatus = "ready"
	terminalSessionExited  terminalSessionStatus = "exited"
	terminalSessionFailed  terminalSessionStatus = "failed"
)

type terminalSize struct {
	cols, rows int
}

type terminalSession struct {
	id           string
	workspaceKey string
	cwd          string
	kind         string
	index        int
	generation   uint64

	mu       sync.Mutex
	status   terminalSessionStatus
	errText  string
	profile  contracts.TerminalSessionProfile
	hostID   string
	exitCode *int
	conn     *terminalConn
	data     ports.TerminalDataStream
	exit     ports.TerminalExitStream
	cancel   context.CancelFunc
	pending  *terminalSize
	lastSize *terminalSize
}

type terminalWorkspace struct {
	sessions []*terminalSession
	activeID string
	visible  bool
	cwd      string
}

type terminalSideSession struct {
	tabID        string
	workspaceKey string
	session      *terminalSession
}

// TerminalSessionView 是 UI 渲染所需的最小快照。
type TerminalSessionView struct {
	ID           string
	WorkspaceKey string
	Kind         string
	Index        int
	Status       terminalSessionStatus
	Profile      contracts.TerminalSessionProfile
	Error        string
	ExitCode     *int
	Conn         io.ReadWriteCloser
	Cwd          string
}

type TerminalWorkspaceView struct {
	WorkspaceKey string
	Sessions     []TerminalSessionView
	ActiveID     string
	Visible      bool
}

func NewTerminalController(source ports.TerminalService, notify func()) *TerminalController {
	ctx, cancel := context.WithCancel(context.Background())
	return &TerminalController{
		source: source, notify: notify, ctx: ctx, cancel: cancel,
		sessions: map[string]*terminalSession{}, bottom: map[string]*terminalWorkspace{}, side: map[string]*terminalSideSession{},
	}
}

// Bottom 返回 workspace 的底部终端快照。
func (c *TerminalController) Bottom(workspaceKey string) TerminalWorkspaceView {
	view := TerminalWorkspaceView{WorkspaceKey: workspaceKey}
	if c == nil {
		return view
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	workspace := c.bottom[workspaceKey]
	if workspace == nil {
		return view
	}
	view.Visible, view.ActiveID = workspace.visible, workspace.activeID
	view.Sessions = make([]TerminalSessionView, 0, len(workspace.sessions))
	for _, session := range workspace.sessions {
		view.Sessions = append(view.Sessions, session.view())
	}
	return view
}

// Side 返回一个侧栏终端会话快照。
func (c *TerminalController) Side(tabID string) (TerminalSessionView, bool) {
	if c == nil {
		return TerminalSessionView{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	side := c.side[tabID]
	if side == nil || side.session == nil {
		return TerminalSessionView{}, false
	}
	return side.session.view(), true
}

// SessionView 返回任意 registry 中的会话；UI 用于确认运行时是否仍然存在。
func (c *TerminalController) SessionView(id string) (TerminalSessionView, bool) {
	if c == nil {
		return TerminalSessionView{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	session := c.sessions[id]
	if session == nil {
		return TerminalSessionView{}, false
	}
	return session.view(), true
}

// LiveSessionIDs 返回两个 registry 的全部 session id，供 UI 回收失效 VT。
func (c *TerminalController) LiveSessionIDs() []string {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	ids := make([]string, 0, len(c.sessions))
	for id := range c.sessions {
		ids = append(ids, id)
	}
	return ids
}

func (c *TerminalController) session(id string) *terminalSession {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sessions[id]
}

func (c *TerminalController) createSessionLocked(workspaceKey, cwd, kind string, index int) *terminalSession {
	c.nextID++
	id := kind + "-" + formatUint(c.nextID)
	sessionCtx, cancel := context.WithCancel(c.ctx)
	session := &terminalSession{
		id: id, workspaceKey: workspaceKey, cwd: cwd, kind: kind, index: index,
		generation: c.generation, status: terminalSessionPending, cancel: cancel,
	}
	conn := &terminalConn{controller: c, sessionID: id}
	conn.cond = sync.NewCond(&conn.mu)
	session.conn = conn
	c.sessions[id] = session
	go c.startSession(sessionCtx, session)
	return session
}
