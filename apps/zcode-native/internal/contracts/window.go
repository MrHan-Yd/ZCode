package contracts

import (
	"fmt"
	"strings"
)

// 窗口几何与关闭策略（ND07）。默认值与最小值对齐原版桌面窗口设置。
const (
	DefaultWindowWidth  = 1200
	DefaultWindowHeight = 800
	MinWindowWidth      = 480
	MinWindowHeight     = 640
	MainWindowStateKey  = "main"
	MainTitleBarHeight  = 32
)

// ChromeMode 决定窗口标题栏由系统还是视图绘制。
type ChromeMode string

const (
	// ChromeSystem 保留系统标题栏与窗口控件。
	ChromeSystem ChromeMode = "system"
	// ChromeCustom 隐藏系统标题栏，视图绘制拖动区并让出窗口控件空间。
	ChromeCustom ChromeMode = "custom"
)

// WindowSpec 是主窗口的静态规格；运行时状态由 MyGo StateKey 持久化。
type WindowSpec struct {
	Title       string     `json:"title"`
	StateKey    string     `json:"stateKey"`
	Width       int        `json:"width"`
	Height      int        `json:"height"`
	MinWidth    int        `json:"minWidth"`
	MinHeight   int        `json:"minHeight"`
	Chrome      ChromeMode `json:"chrome"`
	CloseToTray bool       `json:"closeToTray"`
	TrayEnabled bool       `json:"trayEnabled"`
}

// DefaultWindowSpec 返回原生主窗口的默认规格。
func DefaultWindowSpec(title string) WindowSpec {
	if strings.TrimSpace(title) == "" {
		title = AppName
	}
	return WindowSpec{
		Title:       title,
		StateKey:    MainWindowStateKey,
		Width:       DefaultWindowWidth,
		Height:      DefaultWindowHeight,
		MinWidth:    MinWindowWidth,
		MinHeight:   MinWindowHeight,
		Chrome:      ChromeCustom,
		CloseToTray: true,
		TrayEnabled: true,
	}
}

// Validate 校验窗口规格自洽；关闭到托盘不能缺少托盘能力。
func (s WindowSpec) Validate() error {
	if strings.TrimSpace(s.Title) == "" {
		return fmt.Errorf("窗口标题为空")
	}
	if strings.TrimSpace(s.StateKey) == "" {
		return fmt.Errorf("窗口状态 key 为空")
	}
	if s.MinWidth <= 0 || s.MinHeight <= 0 {
		return fmt.Errorf("窗口最小尺寸必须为正: %dx%d", s.MinWidth, s.MinHeight)
	}
	if s.Width < s.MinWidth || s.Height < s.MinHeight {
		return fmt.Errorf("窗口尺寸 %dx%d 小于最小值 %dx%d", s.Width, s.Height, s.MinWidth, s.MinHeight)
	}
	switch s.Chrome {
	case ChromeSystem, ChromeCustom:
	default:
		return fmt.Errorf("未知窗口壳模式 %q", s.Chrome)
	}
	if s.CloseToTray && !s.TrayEnabled {
		return fmt.Errorf("关闭到托盘需要启用托盘能力")
	}
	return nil
}

// CloseInput 是一次窗口关闭请求的判定输入。
type CloseInput struct {
	GOOS          string
	Spec          WindowSpec
	ForceQuit     bool
	ExplicitQuit  bool
	LastWindow    bool
	TrayAvailable bool
}

// CloseOutcome 是关闭请求的处理结论。
type CloseOutcome string

const (
	// CloseAllow 允许关闭窗口。
	CloseAllow CloseOutcome = "allow-close"
	// CloseHideToTray 取消关闭并隐藏到托盘。
	CloseHideToTray CloseOutcome = "hide-to-tray"
	// CloseHideWindow 取消关闭并隐藏窗口（macOS 关闭窗口不退出进程）。
	CloseHideWindow CloseOutcome = "hide-window"
	// CloseRequestQuit 关闭最后一个窗口并退出应用。
	CloseRequestQuit CloseOutcome = "request-quit"
)

// DecideWindowClose 对齐原版关闭行为：
// Windows 托盘可用且非强制/显式退出时隐藏到托盘；macOS 非强制退出时隐藏窗口；
// 强制退出或非最后窗口允许关闭；其余平台关闭最后一个窗口时退出。
func DecideWindowClose(in CloseInput) CloseOutcome {
	if in.GOOS == "windows" && in.Spec.CloseToTray && in.Spec.TrayEnabled && in.TrayAvailable &&
		!in.ForceQuit && !in.ExplicitQuit {
		return CloseHideToTray
	}
	if in.GOOS == "darwin" && !in.ForceQuit {
		return CloseHideWindow
	}
	if in.ForceQuit || !in.LastWindow {
		return CloseAllow
	}
	return CloseRequestQuit
}

// PreventsClose 表示窗口管理器应阻止默认关闭。
func (o CloseOutcome) PreventsClose() bool { return o != CloseAllow }

// TrayCommand 是托盘菜单动作标识。
type TrayCommand string

const (
	// TrayShowWindow 显示并聚焦主窗口。
	TrayShowWindow TrayCommand = "show-window"
	// TrayQuit 强制退出应用。
	TrayQuit TrayCommand = "quit"
)

// TrayItem 是托盘菜单项。
type TrayItem struct {
	Command TrayCommand `json:"command"`
	Label   string      `json:"label"`
}

// DefaultTrayItems 返回最小托盘菜单：显示主窗口、退出。
func DefaultTrayItems(productName string) []TrayItem {
	name := strings.TrimSpace(productName)
	if name == "" {
		name = AppName
	}
	return []TrayItem{
		{Command: TrayShowWindow, Label: "显示 " + name},
		{Command: TrayQuit, Label: "退出 " + name},
	}
}
