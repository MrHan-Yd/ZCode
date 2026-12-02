package contracts

import (
	"encoding/base64"
	"fmt"
	"strings"
	"unicode/utf16"
)

// 本文件是 ND23 终端合同：Node terminal 服务拥有 PTY，原生端只保存渲染所需的
// profile 与会话/tab 状态。所有可选字段都用指针或空值区分“未提供”。

// TerminalCreateParams 对应 terminal.create 的公开参数。
type TerminalCreateParams struct {
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
	Cwd  string `json:"cwd,omitempty"`
}

func (p TerminalCreateParams) Validate() error {
	if p.Cols < 1 || p.Cols > 1000 || p.Rows < 1 || p.Rows > 1000 {
		return fmt.Errorf("终端尺寸必须在 1..1000")
	}
	if strings.ContainsAny(p.Cwd, "\x00\r\n") {
		return fmt.Errorf("终端工作目录无效")
	}
	return nil
}

// TerminalFontFamilySource 对应服务端的字体来源枚举。
type TerminalFontFamilySource string

const (
	TerminalFontCustom   TerminalFontFamilySource = "custom"
	TerminalFontSystem   TerminalFontFamilySource = "system"
	TerminalFontFallback TerminalFontFamilySource = "fallback"
)

func (s TerminalFontFamilySource) Valid() bool {
	return s == TerminalFontCustom || s == TerminalFontSystem || s == TerminalFontFallback
}

// TerminalWindowsPty 只保存服务端探测结果；MyGo 没有等价的渲染开关。
type TerminalWindowsPty struct {
	Backend     string `json:"backend"`
	BuildNumber *int   `json:"buildNumber,omitempty"`
}

func (w TerminalWindowsPty) Validate() error {
	if w.Backend != "conpty" && w.Backend != "winpty" {
		return fmt.Errorf("未知终端 PTY 后端 %q", w.Backend)
	}
	if w.BuildNumber != nil && *w.BuildNumber < 0 {
		return fmt.Errorf("终端 PTY buildNumber 不能为负")
	}
	return nil
}

// TerminalThemeProfile 是终端 profile 的可选颜色集合。
type TerminalThemeProfile struct {
	Background                  *string `json:"background,omitempty"`
	Foreground                  *string `json:"foreground,omitempty"`
	Cursor                      *string `json:"cursor,omitempty"`
	CursorAccent                *string `json:"cursorAccent,omitempty"`
	SelectionBackground         *string `json:"selectionBackground,omitempty"`
	SelectionInactiveBackground *string `json:"selectionInactiveBackground,omitempty"`
	Black                       *string `json:"black,omitempty"`
	Red                         *string `json:"red,omitempty"`
	Green                       *string `json:"green,omitempty"`
	Yellow                      *string `json:"yellow,omitempty"`
	Blue                        *string `json:"blue,omitempty"`
	Magenta                     *string `json:"magenta,omitempty"`
	Cyan                        *string `json:"cyan,omitempty"`
	White                       *string `json:"white,omitempty"`
	BrightBlack                 *string `json:"brightBlack,omitempty"`
	BrightRed                   *string `json:"brightRed,omitempty"`
	BrightGreen                 *string `json:"brightGreen,omitempty"`
	BrightYellow                *string `json:"brightYellow,omitempty"`
	BrightBlue                  *string `json:"brightBlue,omitempty"`
	BrightMagenta               *string `json:"brightMagenta,omitempty"`
	BrightCyan                  *string `json:"brightCyan,omitempty"`
	BrightWhite                 *string `json:"brightWhite,omitempty"`
}

// Colors 返回全部颜色指针，供统一校验。
func (t TerminalThemeProfile) Colors() []*string {
	return []*string{
		t.Background, t.Foreground, t.Cursor, t.CursorAccent,
		t.SelectionBackground, t.SelectionInactiveBackground,
		t.Black, t.Red, t.Green, t.Yellow, t.Blue, t.Magenta, t.Cyan, t.White,
		t.BrightBlack, t.BrightRed, t.BrightGreen, t.BrightYellow,
		t.BrightBlue, t.BrightMagenta, t.BrightCyan, t.BrightWhite,
	}
}

func (t TerminalThemeProfile) Validate() error {
	for _, color := range t.Colors() {
		if color == nil {
			continue
		}
		if strings.TrimSpace(*color) == "" || len(*color) > 64 ||
			strings.ContainsAny(*color, "\x00\r\n") {
			return fmt.Errorf("终端主题颜色无效")
		}
	}
	return nil
}

// TerminalSessionProfile 是 create 的响应投影。
type TerminalSessionProfile struct {
	ID               string                   `json:"id"`
	Shell            string                   `json:"shell"`
	FontFamily       string                   `json:"fontFamily"`
	FontSize         *float64                 `json:"fontSize,omitempty"`
	Theme            *TerminalThemeProfile    `json:"theme,omitempty"`
	FontFamilySource TerminalFontFamilySource `json:"fontFamilySource"`
	WindowsPty       *TerminalWindowsPty      `json:"windowsPty,omitempty"`
}

func (p TerminalSessionProfile) Validate() error {
	if strings.TrimSpace(p.ID) == "" || strings.ContainsRune(p.ID, 0) {
		return fmt.Errorf("终端会话缺少 id")
	}
	if strings.TrimSpace(p.Shell) == "" || strings.ContainsRune(p.Shell, 0) {
		return fmt.Errorf("终端会话缺少 shell")
	}
	if strings.ContainsRune(p.FontFamily, 0) {
		return fmt.Errorf("终端字体无效")
	}
	if p.FontSize != nil && (*p.FontSize < 1 || *p.FontSize > 200) {
		return fmt.Errorf("终端字号必须在 1..200")
	}
	if !p.FontFamilySource.Valid() {
		return fmt.Errorf("未知终端字体来源 %q", p.FontFamilySource)
	}
	if p.Theme != nil {
		if err := p.Theme.Validate(); err != nil {
			return err
		}
	}
	if p.WindowsPty != nil {
		if err := p.WindowsPty.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// TerminalTab 是底部终端 tab 的最小状态。
type TerminalTab struct {
	SessionID string
	Index     int
}

// NextTerminalIndex 返回最小可用编号；编号事实只存在于 tabs 中。
func NextTerminalIndex(tabs []TerminalTab) int {
	used := make(map[int]bool, len(tabs))
	for _, tab := range tabs {
		if tab.Index > 0 {
			used[tab.Index] = true
		}
	}
	for index := 1; ; index++ {
		if !used[index] {
			return index
		}
	}
}

// TerminalTabTitle 复刻原版标题：第一个 tab 用项目名，其余追加编号。
func TerminalTabTitle(project string, index int) string {
	project = strings.TrimSpace(project)
	if project == "" {
		project = "终端"
	}
	if index <= 1 {
		return project
	}
	return fmt.Sprintf("%s %d", project, index)
}

// TerminalTabAction 描述一次 tab 关闭/PTY 退出应如何作用于面板。
type TerminalTabAction string

const (
	TerminalTabActionNone      TerminalTabAction = "none"
	TerminalTabActionHidePanel TerminalTabAction = "hide-panel"
	TerminalTabActionRemoveTab TerminalTabAction = "remove-tab"
)

// PlanCloseTerminalTab 计算用户点击关闭一个 tab 的动作。
//
// 最后一个 tab 只收起面板并保活，不从列表删除；其余 tab 删除并选择前一个。
func PlanCloseTerminalTab(tabs []TerminalTab, activeID, closingID string) ([]TerminalTab, string, TerminalTabAction) {
	index := terminalTabIndex(tabs, closingID)
	if index < 0 {
		return tabs, activeID, TerminalTabActionNone
	}
	if len(tabs) == 1 {
		return tabs, activeID, TerminalTabActionHidePanel
	}
	return removeTerminalTab(tabs, activeID, index)
}

// PlanExitTerminalTab 计算 PTY 自然退出的动作；最后一个 session 退出会隐藏面板。
func PlanExitTerminalTab(tabs []TerminalTab, activeID, exitingID string) ([]TerminalTab, string, TerminalTabAction) {
	index := terminalTabIndex(tabs, exitingID)
	if index < 0 {
		return tabs, activeID, TerminalTabActionNone
	}
	if len(tabs) == 1 {
		return nil, "", TerminalTabActionHidePanel
	}
	return removeTerminalTab(tabs, activeID, index)
}

func terminalTabIndex(tabs []TerminalTab, id string) int {
	for index, tab := range tabs {
		if tab.SessionID == id {
			return index
		}
	}
	return -1
}

func removeTerminalTab(tabs []TerminalTab, activeID string, index int) ([]TerminalTab, string, TerminalTabAction) {
	closingID := tabs[index].SessionID
	next := make([]TerminalTab, 0, len(tabs)-1)
	next = append(next, tabs[:index]...)
	next = append(next, tabs[index+1:]...)
	active := activeID
	if activeID == closingID {
		fallback := index - 1
		if fallback < 0 {
			fallback = 0
		}
		active = next[fallback].SessionID
	}
	return next, active, TerminalTabActionRemoveTab
}

// BackgroundBashTabID 生成稳定的 bash-output 标签 id；每段用 base64url 防止分隔符碰撞。
func BackgroundBashTabID(workspaceKey, remoteSessionID, rootSessionID, sessionID, workID string) string {
	parts := []string{workspaceKey, remoteSessionID, rootSessionID, sessionID, workID}
	encoded := make([]string, 0, len(parts))
	for _, part := range parts {
		encoded = append(encoded, base64.RawURLEncoding.EncodeToString([]byte(part)))
	}
	return "bash-output:" + strings.Join(encoded, ":")
}

// BackgroundBashStatus 是后台 work 的公开状态。
type BackgroundBashStatus string

const (
	BackgroundBashRunning    BackgroundBashStatus = "running"
	BackgroundBashCompleted  BackgroundBashStatus = "completed"
	BackgroundBashFailed     BackgroundBashStatus = "failed"
	BackgroundBashTimedOut   BackgroundBashStatus = "timed_out"
	BackgroundBashCancelled  BackgroundBashStatus = "cancelled"
	BackgroundBashSpawnError BackgroundBashStatus = "spawn_error"
)

func (s BackgroundBashStatus) Valid() bool {
	switch s {
	case BackgroundBashRunning, BackgroundBashCompleted, BackgroundBashFailed,
		BackgroundBashTimedOut, BackgroundBashCancelled, BackgroundBashSpawnError:
		return true
	default:
		return false
	}
}

// BackgroundBashResult 是 backgroundBashOutputV4 的联合结果。
type BackgroundBashResult struct {
	Kind       string
	WorkID     string
	Status     BackgroundBashStatus
	Output     string
	Truncated  bool
	OutputPath string
	Code       string
}

const (
	BackgroundBashKindOutput      = "output"
	BackgroundBashKindUnavailable = "unavailable"
	BackgroundBashKindUnsupported = "unsupported"
	BackgroundBashKindReadFailed  = "read_failed"
	// BackgroundBashMaxOutputLength 与共享 Zod .max(8192) 一样按 UTF-16 长度计算。
	BackgroundBashMaxOutputLength = 8192
)

func (r BackgroundBashResult) IsOutput() bool { return r.Kind == BackgroundBashKindOutput }

func (r BackgroundBashResult) Validate() error {
	if strings.TrimSpace(r.WorkID) == "" || strings.ContainsRune(r.WorkID, 0) {
		return fmt.Errorf("后台 Bash 结果缺少 workId")
	}
	switch r.Kind {
	case BackgroundBashKindOutput:
		if !r.Status.Valid() {
			return fmt.Errorf("后台 Bash 状态无效")
		}
		if strings.ContainsRune(r.Output, 0) || utf16Len(r.Output) > BackgroundBashMaxOutputLength {
			return fmt.Errorf("后台 Bash 输出超出边界")
		}
		if strings.TrimSpace(r.OutputPath) == "" || strings.ContainsRune(r.OutputPath, 0) {
			return fmt.Errorf("后台 Bash 缺少输出路径")
		}
	case BackgroundBashKindUnavailable, BackgroundBashKindUnsupported, BackgroundBashKindReadFailed:
		if len(r.Code) > 256 || strings.ContainsAny(r.Code, "\x00\r\n") {
			return fmt.Errorf("后台 Bash 错误码无效")
		}
	default:
		return fmt.Errorf("未知后台 Bash 结果类型 %q", r.Kind)
	}
	return nil
}

func utf16Len(value string) int {
	return len(utf16.Encode([]rune(value)))
}
