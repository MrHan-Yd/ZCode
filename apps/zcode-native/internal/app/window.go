package app

import (
	"errors"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// WindowManager 是主窗口关闭/显示决策的唯一所有者。
type WindowManager struct {
	mu            sync.Mutex
	spec          contracts.WindowSpec
	surface       ports.WindowSurface
	goos          string
	forceQuit     bool
	explicitQuit  bool
	trayAvailable bool
}

// NewWindowManager 校验规格并绑定窗口表面。
func NewWindowManager(spec contracts.WindowSpec, surface ports.WindowSurface, goos string) (*WindowManager, error) {
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	if surface == nil {
		return nil, errors.New("窗口表面未注入")
	}
	return &WindowManager{spec: spec, surface: surface, goos: goos}, nil
}

// Spec 返回窗口规格。
func (m *WindowManager) Spec() contracts.WindowSpec {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.spec
}

// SetTrayAvailable 记录托盘是否创建成功；关闭到托盘依赖该能力。
func (m *WindowManager) SetTrayAvailable(available bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.trayAvailable = available
}

// SetCloseToTray 更新动态关闭偏好；托盘能力仍由规格及 SetTrayAvailable 单独决定。
func (m *WindowManager) SetCloseToTray(enabled bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// 设置保存后只改变关闭判定，不创建托盘，也不覆盖强制/显式退出状态。
	m.spec.CloseToTray = enabled
}

// MarkForceQuit 标记强制退出，后续关闭请求不再隐藏到托盘。
func (m *WindowManager) MarkForceQuit() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.forceQuit = true
}

// MarkExplicitQuit 标记用户显式退出（托盘退出/菜单退出）。
func (m *WindowManager) MarkExplicitQuit() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.explicitQuit = true
}

// HandleCloseRequest 判定关闭结果；隐藏到托盘时立即隐藏窗口。
func (m *WindowManager) HandleCloseRequest(lastWindow bool) contracts.CloseOutcome {
	m.mu.Lock()
	input := contracts.CloseInput{
		GOOS:          m.goos,
		Spec:          m.spec,
		ForceQuit:     m.forceQuit,
		ExplicitQuit:  m.explicitQuit,
		LastWindow:    lastWindow,
		TrayAvailable: m.trayAvailable,
	}
	m.mu.Unlock()
	// macOS 原生全屏时关闭先退出全屏，避免窗口被隐藏进全屏 Space。
	if input.GOOS == "darwin" && !input.ForceQuit && m.surface.IsFullScreen() {
		m.surface.SetFullScreen(false)
		return contracts.CloseHideWindow
	}
	outcome := contracts.DecideWindowClose(input)
	if outcome == contracts.CloseHideToTray || outcome == contracts.CloseHideWindow {
		m.surface.Hide()
	}
	return outcome
}

// ShowFromTray 显示并聚焦主窗口。
func (m *WindowManager) ShowFromTray() {
	m.surface.Show()
	m.surface.Focus()
}

// FocusForLaunch 在启动请求到达时显示并聚焦窗口。
func (m *WindowManager) FocusForLaunch() {
	if !m.surface.IsVisible() {
		m.surface.Show()
	}
	m.surface.Focus()
}

// Visible 返回窗口当前是否可见。
func (m *WindowManager) Visible() bool {
	return m.surface.IsVisible()
}
