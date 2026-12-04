package workbench

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	myterminal "github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
	"zcode-native/internal/ui/theme"
)

type terminalFontSettingsGateway struct {
	mu       sync.Mutex
	value    contracts.AppSettings
	writeErr error
}

func (g *terminalFontSettingsGateway) Get(context.Context) (contracts.AppSettings, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.value.Clone(), nil
}
func (g *terminalFontSettingsGateway) Update(_ context.Context, patch contracts.SettingsPatch) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.writeErr != nil {
		return g.writeErr
	}
	if family, ok := patch["terminalFontFamily"].(string); ok {
		g.value.TerminalFontFamily = family
	}
	return nil
}
func (g *terminalFontSettingsGateway) UpdateDataBaseDir(context.Context, string) error { return nil }

type terminalFontPreferenceStore struct{}

func (terminalFontPreferenceStore) Load(context.Context) (contracts.ClientPreferences, error) {
	preferences := contracts.DefaultClientPreferences()
	preferences.UIFontSizePx = 20
	return preferences, nil
}
func (terminalFontPreferenceStore) Save(context.Context, contracts.ClientPreferences) error {
	return nil
}

func TestND31TerminalFontPreferenceProjection(t *testing.T) {
	deps := testDeps()
	view := New(deps)
	size := 14.0
	profile := contracts.TerminalSessionProfile{FontFamily: "System Mono", FontSize: &size}
	assertFont := func(family string) {
		t.Helper()
		font := view.terminalFont(profile)
		if font.Family != family || font.Size != 14 {
			t.Fatalf("font=%+v, want family=%q,size=14", font, family)
		}
	}
	assertFont("System Mono")
	settings := contracts.DefaultAppSettings()
	settings.TerminalFontFamily = "  Cascadia Mono, monospace  "
	gateway := &terminalFontSettingsGateway{value: settings}
	deps.Settings = app.NewSettingsController(gateway, terminalFontPreferenceStore{}, nil)
	t.Cleanup(deps.Settings.Close)
	view.deps.Settings = deps.Settings
	assertFont("System Mono") // 尚未成功读取时不能消费默认投影。
	deps.Settings.Load()
	waitUI(t, func() bool { return deps.Settings.Snapshot().Loaded && !deps.Settings.Snapshot().Loading })
	assertFont("Cascadia Mono, monospace")
	if view.terminalFont(contracts.TerminalSessionProfile{}).Size != 0 {
		t.Fatal("不能把 UI 字号注入 terminal 字号")
	}

	gateway.mu.Lock()
	gateway.writeErr = errors.New("save refused")
	gateway.mu.Unlock()
	deps.Settings.Update(contracts.SettingsPatch{"terminalFontFamily": "Rejected Mono"})
	waitUI(t, func() bool { return !deps.Settings.Snapshot().Saving })
	assertFont("Cascadia Mono, monospace")
	gateway.mu.Lock()
	gateway.writeErr = nil
	gateway.mu.Unlock()
	deps.Settings.Update(contracts.SettingsPatch{"terminalFontFamily": ""})
	waitUI(t, func() bool { return !deps.Settings.Snapshot().Saving })
	assertFont("System Mono") // 旧 PTY 保留 profile；新 PTY 才重新检测系统样式。
}

func TestND31TerminalFontUpdateKeepsRuntime(t *testing.T) {
	view := New(testDeps())
	term := &myterminal.Terminal{}
	profile := contracts.TerminalSessionProfile{FontFamily: "System Mono"}
	initial := terminalFont(profile)
	entry := &terminalRuntime{term: term, font: initial}
	view.state.terminal.runtime["terminal-1"] = entry
	session := app.TerminalSessionView{ID: "terminal-1", Profile: profile}
	size := 15.0
	session.Profile.FontFamily = "Cascadia Mono"
	session.Profile.FontSize = &size
	got := view.ensureTerminalRuntime(nil, theme.ZaiLight(), session)
	if got != term || view.state.terminal.runtime[session.ID] != entry {
		t.Fatal("字体变化不得重建 VT/PTY runtime")
	}
	if entry.font.Family != "Cascadia Mono" || entry.font.Size != 15 {
		t.Fatalf("未同步新字体: %+v", entry.font)
	}
	if got := view.ensureTerminalRuntime(nil, theme.ZaiLight(), session); got != term {
		t.Fatal("重复投影应幂等复用")
	}
}

type uiTerminalDataStream struct{ ch chan []byte }

func (s *uiTerminalDataStream) Data() <-chan []byte { return s.ch }
func (s *uiTerminalDataStream) Err() error          { return nil }
func (s *uiTerminalDataStream) Close() error        { return nil }

type uiTerminalExitStream struct{ ch chan int }

func (s *uiTerminalExitStream) Exit() <-chan int { return s.ch }
func (s *uiTerminalExitStream) Err() error       { return nil }
func (s *uiTerminalExitStream) Close() error     { return nil }

type uiTerminalService struct {
	mu       sync.Mutex
	gate     chan struct{}
	created  int
	disposed []string
	data     *uiTerminalDataStream
	exit     *uiTerminalExitStream
}

func newUITerminalService() *uiTerminalService {
	return &uiTerminalService{
		gate: make(chan struct{}), data: &uiTerminalDataStream{ch: make(chan []byte, 4)},
		exit: &uiTerminalExitStream{ch: make(chan int, 1)},
	}
}

func (s *uiTerminalService) Create(context.Context, contracts.TerminalCreateParams) (contracts.TerminalSessionProfile, error) {
	if s.gate != nil {
		<-s.gate
	}
	s.mu.Lock()
	s.created++
	id := "host-" + string(rune('0'+s.created))
	s.mu.Unlock()
	return contracts.TerminalSessionProfile{ID: id, Shell: "pwsh", FontFamily: "mono", FontFamilySource: contracts.TerminalFontCustom}, nil
}
func (s *uiTerminalService) Write(context.Context, string, []byte) error    { return nil }
func (s *uiTerminalService) Resize(context.Context, string, int, int) error { return nil }
func (s *uiTerminalService) Dispose(_ context.Context, id string) error {
	s.mu.Lock()
	s.disposed = append(s.disposed, id)
	s.mu.Unlock()
	return nil
}
func (s *uiTerminalService) Data(context.Context, string) (ports.TerminalDataStream, error) {
	return s.data, nil
}
func (s *uiTerminalService) Exit(context.Context, string) (ports.TerminalExitStream, error) {
	return s.exit, nil
}
func (s *uiTerminalService) counts() (int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.created, len(s.disposed)
}

type uiBackgroundReader struct {
	mu    sync.Mutex
	calls int
}

func (r *uiBackgroundReader) BackgroundBashOutput(context.Context, contracts.AttachmentTarget, string) (contracts.BackgroundBashResult, error) {
	r.mu.Lock()
	r.calls++
	r.mu.Unlock()
	return contracts.BackgroundBashResult{
		Kind: contracts.BackgroundBashKindOutput, WorkID: "work-1",
		Status: contracts.BackgroundBashRunning, Output: "hello\nworld", OutputPath: "/tmp/out.log",
	}, nil
}
func (r *uiBackgroundReader) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

func waitUI(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("条件在超时前未满足")
}

func TestViewBottomTerminalToggleAndClose(t *testing.T) {
	deps := testLayoutDeps(t)
	service := newUITerminalService()
	deps.Terminal = app.NewTerminalController(service, nil)
	defer func() {
		if service.gate != nil {
			close(service.gate)
		}
		deps.Terminal.Close()
	}()
	view := New(deps)
	tester := ui.NewTester(view.Content, 1100, 760)
	tester.Frame()
	workspaceKey := deps.Workspaces.Scopes()[0].Key()

	tester.Key(ui.Cmd, ui.KeyJ)
	tester.Frame()
	if got := deps.Terminal.Bottom(workspaceKey); !got.Visible || len(got.Sessions) != 1 {
		t.Fatalf("Ctrl+J 应展开底部终端: %+v", got)
	}
	if _, ok := tester.Find("正在启动终端…"); !ok {
		t.Fatal("pending 终端应显示启动提示")
	}
	if err := tester.Click("新建终端"); err != nil {
		t.Fatalf("新建 tab 失败: %v", err)
	}
	tester.Frame()
	if got := deps.Terminal.Bottom(workspaceKey); len(got.Sessions) != 2 {
		t.Fatalf("应有 2 个 tab: %+v", got)
	}
	if err := tester.Click("关闭终端"); err != nil {
		t.Fatalf("关闭 tab 失败: %v", err)
	}
	tester.Frame()
	if got := deps.Terminal.Bottom(workspaceKey); len(got.Sessions) != 1 || !got.Visible {
		t.Fatalf("关闭非最后 tab 后应保留面板: %+v", got)
	}
	if err := tester.Click("关闭终端"); err != nil {
		t.Fatalf("关闭最后 tab 失败: %v", err)
	}
	tester.Frame()
	if got := deps.Terminal.Bottom(workspaceKey); got.Visible || len(got.Sessions) != 1 {
		t.Fatalf("最后 tab 关闭只收起面板: %+v", got)
	}
	if _, ok := tester.Find("正在启动终端…"); ok {
		t.Fatal("收起后不应渲染终端内容")
	}

	tester.Key(ui.Cmd, ui.KeyJ)
	tester.Frame()
	if got := deps.Terminal.Bottom(workspaceKey); !got.Visible || len(got.Sessions) != 1 {
		t.Fatalf("重新展开应复用: %+v", got)
	}
	if err := tester.Click("收起终端"); err != nil {
		t.Fatalf("收起终端失败: %v", err)
	}
	tester.Frame()
	if got := deps.Terminal.Bottom(workspaceKey); got.Visible {
		t.Fatalf("收起后仍可见: %+v", got)
	}
}

func TestViewSideTerminalCloseReleasesSession(t *testing.T) {
	deps := testLayoutDeps(t)
	service := newUITerminalService()
	deps.Terminal = app.NewTerminalController(service, nil)
	defer func() {
		if service.gate != nil {
			close(service.gate)
		}
		deps.Terminal.Close()
	}()
	view := New(deps)
	tester := ui.NewTester(view.Content, 1100, 760)
	tester.Frame()
	workspaceKey := deps.Workspaces.Scopes()[0].Key()

	if err := tester.Click("终端"); err != nil {
		t.Fatalf("打开侧栏终端失败: %v", err)
	}
	tester.Frame()
	state := deps.Layout.SidePane(workspaceKey)
	if state == nil || len(state.Tabs) != 1 {
		t.Fatalf("侧栏标签=%+v", state)
	}
	tabID := state.Tabs[0].ID
	waitUI(t, func() bool {
		_, ok := deps.Terminal.Side(tabID)
		return ok
	})
	if _, ok := tester.Find("正在启动终端…"); !ok {
		t.Fatal("侧栏 pending 终端应显示启动提示")
	}
	if err := tester.Click("关闭"); err != nil {
		t.Fatalf("关闭侧栏终端失败: %v", err)
	}
	tester.Frame()
	if _, ok := deps.Terminal.Side(tabID); ok {
		t.Fatal("关闭标签后侧栏会话应释放")
	}
}

func TestViewBackgroundBashOutput(t *testing.T) {
	deps := testLayoutDeps(t)
	reader := &uiBackgroundReader{}
	deps.BackgroundBash = app.NewBackgroundBashController(reader, nil)
	defer deps.BackgroundBash.CloseAll()
	view := New(deps)
	tester := ui.NewTester(view.Content, 1100, 760)
	tester.Frame()
	workspaceKey := deps.Workspaces.Scopes()[0].Key()
	tabID := contracts.BackgroundBashTabID(workspaceKey, "", "", "session-1", "work-1")
	if !deps.Layout.OpenSidePaneTab(workspaceKey, contracts.SidePaneTab{
		ID: tabID, Type: contracts.SidePaneBashOutput,
		WorkspaceKey: workspaceKey, SessionID: "session-1",
		WorkID: "work-1", Title: "后台输出",
	}) {
		t.Fatal("打开后台输出标签失败")
	}
	tester.Frame()
	waitUI(t, func() bool {
		view := deps.BackgroundBash.View(tabID)
		return view.Display != nil && view.Display.Output == "hello\nworld"
	})
	tester.Frame()
	if _, ok := tester.Find("后台 Bash 输出"); !ok {
		t.Fatal("应显示后台输出列表")
	}
	if _, ok := tester.Find("取消后台任务"); !ok {
		t.Fatal("running 状态应显示取消入口")
	}
	if reader.callCount() == 0 {
		t.Fatal("可见时应查询后台输出")
	}
}
