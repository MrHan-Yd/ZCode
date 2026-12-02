package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type fakeTerminalDataStream struct {
	ch     chan []byte
	mu     sync.Mutex
	err    error
	closed bool
}

func newFakeTerminalDataStream() *fakeTerminalDataStream {
	return &fakeTerminalDataStream{ch: make(chan []byte, 16)}
}
func (s *fakeTerminalDataStream) Data() <-chan []byte { return s.ch }
func (s *fakeTerminalDataStream) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}
func (s *fakeTerminalDataStream) Close() error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	return nil
}
func (s *fakeTerminalDataStream) push(data string) { s.ch <- []byte(data) }

type fakeTerminalExitStream struct {
	ch     chan int
	mu     sync.Mutex
	err    error
	closed bool
}

func newFakeTerminalExitStream() *fakeTerminalExitStream {
	return &fakeTerminalExitStream{ch: make(chan int, 4)}
}
func (s *fakeTerminalExitStream) Exit() <-chan int { return s.ch }
func (s *fakeTerminalExitStream) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}
func (s *fakeTerminalExitStream) Close() error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	return nil
}

type terminalCreateCall struct {
	params contracts.TerminalCreateParams
}
type terminalWriteCall struct {
	id   string
	data string
}
type terminalResizeCall struct {
	id         string
	cols, rows int
}

type fakeTerminalService struct {
	mu        sync.Mutex
	creates   []terminalCreateCall
	writes    []terminalWriteCall
	resizes   []terminalResizeCall
	disposes  []string
	profile   contracts.TerminalSessionProfile
	createErr error
	gate      chan struct{}
	data      *fakeTerminalDataStream
	exit      *fakeTerminalExitStream
	nextID    int
}

func newFakeTerminalService() *fakeTerminalService {
	return &fakeTerminalService{
		profile: contracts.TerminalSessionProfile{
			ID: "host-1", Shell: "pwsh.exe", FontFamily: "mono", FontFamilySource: contracts.TerminalFontCustom,
		},
		data: newFakeTerminalDataStream(), exit: newFakeTerminalExitStream(),
	}
}

func (s *fakeTerminalService) Create(_ context.Context, params contracts.TerminalCreateParams) (contracts.TerminalSessionProfile, error) {
	if s.gate != nil {
		<-s.gate
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.creates = append(s.creates, terminalCreateCall{params: params})
	if s.createErr != nil {
		return contracts.TerminalSessionProfile{}, s.createErr
	}
	profile := s.profile
	s.nextID++
	profile.ID = profile.ID + "-" + string(rune('0'+s.nextID))
	return profile, nil
}

func (s *fakeTerminalService) Write(_ context.Context, id string, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writes = append(s.writes, terminalWriteCall{id: id, data: string(data)})
	return nil
}

func (s *fakeTerminalService) Resize(_ context.Context, id string, cols, rows int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resizes = append(s.resizes, terminalResizeCall{id: id, cols: cols, rows: rows})
	return nil
}

func (s *fakeTerminalService) Dispose(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.disposes = append(s.disposes, id)
	return nil
}

func (s *fakeTerminalService) Data(context.Context, string) (ports.TerminalDataStream, error) {
	return s.data, nil
}
func (s *fakeTerminalService) Exit(context.Context, string) (ports.TerminalExitStream, error) {
	return s.exit, nil
}

func (s *fakeTerminalService) counts() (creates, writes, resizes, disposes int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.creates), len(s.writes), len(s.resizes), len(s.disposes)
}

func waitForTerminal(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("条件在超时前未满足")
}

func TestTerminalBottomLifecycle(t *testing.T) {
	service := newFakeTerminalService()
	controller := NewTerminalController(service, nil)
	defer controller.Close()

	if !controller.EnsureBottom("ws", "/w") {
		t.Fatal("EnsureBottom 失败")
	}
	waitForTerminal(t, func() bool {
		view := controller.Bottom("ws")
		return len(view.Sessions) == 1 && view.Sessions[0].Status == terminalSessionReady
	})
	view := controller.Bottom("ws")
	if !view.Visible || view.ActiveID != view.Sessions[0].ID {
		t.Fatalf("view=%+v", view)
	}
	session := view.Sessions[0]
	if session.Conn == nil || session.Profile.Shell != "pwsh.exe" {
		t.Fatalf("session=%+v", session)
	}

	service.data.push("hello")
	buffer := make([]byte, 5)
	if _, err := session.Conn.Read(buffer); err != nil || string(buffer) != "hello" {
		t.Fatalf("read=%q err=%v", buffer, err)
	}
	if _, err := session.Conn.Write([]byte("ls\r")); err != nil {
		t.Fatal(err)
	}
	if err := session.Conn.(interface{ Resize(int, int) error }).Resize(100, 30); err != nil {
		t.Fatal(err)
	}
	waitForTerminal(t, func() bool {
		_, writes, resizes, _ := service.counts()
		return writes == 1 && resizes == 1
	})
	service.mu.Lock()
	if service.writes[0].data != "ls\r" || service.resizes[0].cols != 100 || service.resizes[0].rows != 30 {
		t.Fatalf("writes=%+v resizes=%+v", service.writes, service.resizes)
	}
	service.mu.Unlock()

	// 关闭最后一个 tab 只收起面板并保活。
	if !controller.CloseBottomTab("ws", view.ActiveID) {
		t.Fatal("关闭 tab 失败")
	}
	view = controller.Bottom("ws")
	if view.Visible || len(view.Sessions) != 1 {
		t.Fatalf("最后 tab 关闭后 view=%+v", view)
	}
	if _, _, _, disposes := service.counts(); disposes != 0 {
		t.Fatalf("最后 tab 关闭不能 dispose: %d", disposes)
	}
	// 重新展开复用已有 PTY。
	if !controller.EnsureBottom("ws", "/w") || len(controller.Bottom("ws").Sessions) != 1 {
		t.Fatal("重新展开应复用会话")
	}
	if creates, _, _, _ := service.counts(); creates != 1 {
		t.Fatalf("不应重复 create: %d", creates)
	}

	controller.CloseWorkspace("ws")
	waitForTerminal(t, func() bool {
		_, _, _, disposes := service.counts()
		return disposes == 1
	})
	if controller.LiveSessionIDs() != nil && len(controller.LiveSessionIDs()) != 0 {
		t.Fatalf("workspace 关闭后仍有会话: %v", controller.LiveSessionIDs())
	}
}

func TestTerminalExitRemovesTabAndHidesPanel(t *testing.T) {
	service := newFakeTerminalService()
	controller := NewTerminalController(service, nil)
	defer controller.Close()
	controller.EnsureBottom("ws", "/w")
	waitForTerminal(t, func() bool { return len(controller.Bottom("ws").Sessions) == 1 })
	service.exit.ch <- 3
	waitForTerminal(t, func() bool {
		view := controller.Bottom("ws")
		return !view.Visible && len(view.Sessions) == 0
	})
	if ids := controller.LiveSessionIDs(); len(ids) != 0 {
		t.Fatalf("退出后仍登记会话: %v", ids)
	}
}

func TestTerminalCloseNonLastDisposes(t *testing.T) {
	service := newFakeTerminalService()
	controller := NewTerminalController(service, nil)
	defer controller.Close()
	controller.EnsureBottom("ws", "/w")
	waitForTerminal(t, func() bool { return len(controller.Bottom("ws").Sessions) == 1 })
	first := controller.Bottom("ws").Sessions[0].ID
	controller.NewBottomTab("ws", "/w")
	waitForTerminal(t, func() bool { return len(controller.Bottom("ws").Sessions) == 2 })
	if !controller.CloseBottomTab("ws", first) {
		t.Fatal("关闭非最后 tab 失败")
	}
	view := controller.Bottom("ws")
	if len(view.Sessions) != 1 || view.Sessions[0].ID != view.ActiveID {
		t.Fatalf("view=%+v", view)
	}
	waitForTerminal(t, func() bool {
		_, _, _, disposes := service.counts()
		return disposes == 1
	})
}

func TestTerminalResizeQueuedUntilReady(t *testing.T) {
	service := newFakeTerminalService()
	service.gate = make(chan struct{})
	controller := NewTerminalController(service, nil)
	defer controller.Close()
	controller.EnsureBottom("ws", "/w")
	waitForTerminal(t, func() bool { return len(controller.Bottom("ws").Sessions) == 1 })
	session := controller.Bottom("ws").Sessions[0]
	if session.Conn == nil {
		t.Fatal("pending 会话也应暴露 Conn")
	}
	if err := session.Conn.(interface{ Resize(int, int) error }).Resize(90, 20); err != nil {
		t.Fatal(err)
	}
	close(service.gate)
	waitForTerminal(t, func() bool {
		view := controller.Bottom("ws")
		return len(view.Sessions) == 1 && view.Sessions[0].Status == terminalSessionReady
	})
	waitForTerminal(t, func() bool {
		_, _, resizes, _ := service.counts()
		return resizes == 1
	})
	service.mu.Lock()
	defer service.mu.Unlock()
	if service.resizes[0].cols != 90 || service.resizes[0].rows != 20 {
		t.Fatalf("resize=%+v", service.resizes[0])
	}
}

func TestTerminalSideRegistrySeparateFromBottom(t *testing.T) {
	service := newFakeTerminalService()
	controller := NewTerminalController(service, nil)
	defer controller.Close()

	if !controller.EnsureSide("tab-1", "ws-1", "/w1") {
		t.Fatal("EnsureSide 失败")
	}
	waitForTerminal(t, func() bool {
		session, ok := controller.Side("tab-1")
		return ok && session.Status == terminalSessionReady
	})
	first, _ := controller.Side("tab-1")
	if !controller.EnsureSide("tab-1", "ws-1", "/w1") {
		t.Fatal("重复 EnsureSide 失败")
	}
	again, _ := controller.Side("tab-1")
	if again.ID != first.ID {
		t.Fatal("同 tab 不应重建会话")
	}
	// 同 tab 换 workspace：旧会话释放，新会话重建。
	if !controller.EnsureSide("tab-1", "ws-2", "/w2") {
		t.Fatal("换 workspace 失败")
	}
	waitForTerminal(t, func() bool {
		session, ok := controller.Side("tab-1")
		return ok && session.ID != first.ID && session.Status == terminalSessionReady
	})
	waitForTerminal(t, func() bool {
		_, _, _, disposes := service.counts()
		return disposes == 1
	})

	controller.EnsureBottom("ws-1", "/w1")
	waitForTerminal(t, func() bool { return len(controller.Bottom("ws-1").Sessions) == 1 })
	if _, ok := controller.Side("tab-1"); !ok {
		t.Fatal("侧栏会话丢失")
	}
	controller.CloseSide("tab-1")
	if _, ok := controller.Side("tab-1"); ok {
		t.Fatal("CloseSide 后仍存在")
	}
	waitForTerminal(t, func() bool {
		_, _, _, disposes := service.counts()
		return disposes == 2
	})
}

func TestTerminalCreateFailureKeepsRetryableTab(t *testing.T) {
	service := newFakeTerminalService()
	service.createErr = errors.New("spawn failed")
	controller := NewTerminalController(service, nil)
	defer controller.Close()
	controller.EnsureBottom("ws", "/w")
	waitForTerminal(t, func() bool {
		view := controller.Bottom("ws")
		return len(view.Sessions) == 1 && view.Sessions[0].Status == terminalSessionFailed
	})
	if !controller.RestartBottom("ws", controller.Bottom("ws").Sessions[0].ID) {
		t.Fatal("失败会话应可重试")
	}
	waitForTerminal(t, func() bool {
		creates, _, _, _ := service.counts()
		return creates == 2
	})
}
