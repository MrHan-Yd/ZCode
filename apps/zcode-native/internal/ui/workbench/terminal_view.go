package workbench

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	myterminal "github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

const (
	terminalPanelMinHeight float32 = 160
	terminalPanelMaxHeight float32 = 600
)

type terminalViewState struct {
	height           float32
	runtime          map[string]*terminalRuntime
	errors           map[string]string
	background       map[string]*backgroundBashViewState
	backgroundErrors map[string]string
}

type terminalRuntime struct {
	term *myterminal.Terminal
	font myterminal.Font
}

type backgroundBashViewState struct {
	list   ui.ListState
	seen   bool
	follow *bool
}

func newTerminalViewState() terminalViewState {
	return terminalViewState{
		height: 280, runtime: map[string]*terminalRuntime{}, errors: map[string]string{},
		background: map[string]*backgroundBashViewState{}, backgroundErrors: map[string]string{},
	}
}

// pruneTerminalRuntimes 释放已被两个 registry 移除的 VT；隐藏面板不释放。
func (v *View) pruneTerminalRuntimes() {
	if v.deps.Terminal == nil {
		return
	}
	live := map[string]struct{}{}
	for _, id := range v.deps.Terminal.LiveSessionIDs() {
		live[id] = struct{}{}
	}
	for id, entry := range v.state.terminal.runtime {
		if _, ok := live[id]; !ok {
			if entry != nil && entry.term != nil {
				_ = entry.term.Close()
			}
			delete(v.state.terminal.runtime, id)
		}
	}
	for id := range v.state.terminal.errors {
		if _, ok := live[id]; !ok {
			delete(v.state.terminal.errors, id)
		}
	}
}

// toggleBottomTerminal 由 Ctrl+J 或 Header 入口调用；首次展开懒创建 PTY。
func (v *View) toggleBottomTerminal() {
	scope, ok := v.deps.Workspaces.ActiveScope()
	if !ok || v.deps.Terminal == nil {
		return
	}
	v.deps.Terminal.ToggleBottom(scope.Key(), scope.WorkspacePath)
}

// bottomTerminalPanel 渲染当前 workspace 的底部终端；隐藏时保留 VT 与 PTY。
func (v *View) bottomTerminalPanel(c *ui.Context, palette theme.Palette, scope contracts.WorkspaceScope) {
	if v.deps.Terminal == nil {
		return
	}
	view := v.deps.Terminal.Bottom(scope.Key())
	if !view.Visible {
		return
	}
	handle := ui.Row(c).FillWidth().Height(4).
		Background(palette.MustColor(tokens.ColorBorder)).
		Label("调整终端高度").
		Tooltip("拖动调整终端高度")
	if handle.Hovered() {
		handle = handle.Background(palette.MustColor(tokens.ColorBorderHover))
	}
	if _, dy, dragging := handle.Dragged(); dragging {
		// 手柄在面板上方：向上拖为增高。
		v.state.terminal.height = clampTerminalHeight(v.state.terminal.height - dy)
	}
	_ = handle.PressCanceled()

	ui.Column(c).FillWidth().Height(v.state.terminal.height).Gap(float32(tokens.Space2)).
		Padding(float32(tokens.Space2)).
		Background(palette.MustColor(tokens.ColorSurface)).Children(func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			project := filepath.Base(scope.WorkspacePath)
			for _, session := range view.Sessions {
				label := contracts.TerminalTabTitle(project, session.Index)
				variant := controls.ButtonSecondary
				if session.ID == view.ActiveID {
					variant = controls.ButtonPrimary
				}
				if controls.Button(c, controls.ButtonOptions{
					Label: label, Name: "终端标签 " + label, Variant: variant,
					ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					v.deps.Terminal.ActivateBottom(scope.Key(), session.ID)
				}
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "新建终端", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.deps.Terminal.NewBottomTab(scope.Key(), scope.WorkspacePath)
			}
			ui.Column(c).Fill()
			if controls.Button(c, controls.ButtonOptions{
				Label: "关闭终端", Disabled: view.ActiveID == "",
				ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.deps.Terminal.CloseBottomTab(scope.Key(), view.ActiveID)
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "收起终端", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.deps.Terminal.HideBottom(scope.Key())
			}
		})
		session, ok := findTerminalSession(view.Sessions, view.ActiveID)
		if !ok {
			v.hint(c, palette, "没有终端会话。")
			return
		}
		v.terminalSessionBody(c, palette, session, func() {
			v.deps.Terminal.RestartBottom(scope.Key(), session.ID)
		})
	})
}

func (v *View) terminalSessionBody(c *ui.Context, palette theme.Palette, session app.TerminalSessionView, retry func()) {
	if session.Error != "" {
		ui.Text(c, session.Error).
			FontSize(float32(v.uiFontSize(tokens.UIFontSM))).
			TextColor(palette.MustColor(tokens.ColorDestructive))
	}
	switch session.Status {
	case "pending":
		v.hint(c, palette, "正在启动终端…")
		return
	case "failed":
		v.hint(c, palette, "终端启动失败。")
		if controls.Button(c, controls.ButtonOptions{
			Label: "重试终端", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			retry()
		}
		return
	case "exited":
		code := 0
		if session.ExitCode != nil {
			code = *session.ExitCode
		}
		v.hint(c, palette, fmt.Sprintf("进程已退出（%d）", code))
		if session.Kind == "side" {
			if controls.Button(c, controls.ButtonOptions{
				Label: "重新启动终端", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				retry()
			}
			if entry := v.state.terminal.runtime[session.ID]; entry != nil && entry.term != nil {
				v.syncTerminalFont(entry, session.Profile)
				myterminal.View(c, entry.term).Fill()
			}
		}
		return
	}
	term := v.ensureTerminalRuntime(c, palette, session)
	if term == nil {
		return
	}
	myterminal.View(c, term).Fill()
}

func (v *View) ensureTerminalRuntime(c *ui.Context, palette theme.Palette, session app.TerminalSessionView) *myterminal.Terminal {
	if entry := v.state.terminal.runtime[session.ID]; entry != nil && entry.term != nil {
		v.syncTerminalFont(entry, session.Profile)
		return entry.term
	}
	if message := v.state.terminal.errors[session.ID]; message != "" {
		ui.Text(c, "终端渲染不可用："+message).
			FontSize(float32(v.uiFontSize(tokens.UIFontSM))).
			TextColor(palette.MustColor(tokens.ColorDestructive))
		if controls.Button(c, controls.ButtonOptions{
			Label: "重试渲染", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			delete(v.state.terminal.errors, session.ID)
		}
		return nil
	}
	if session.Conn == nil {
		v.hint(c, palette, "终端会话尚未就绪。")
		return nil
	}
	font := v.terminalFont(session.Profile)
	options := myterminal.Options{
		Conn: session.Conn, Font: font, Theme: terminalTheme(session.Profile.Theme),
		NoExitMessage: true, Scrollback: 5 << 20,
	}
	term, err := myterminal.New(options)
	if err != nil {
		v.state.terminal.errors[session.ID] = err.Error()
		ui.Text(c, "终端渲染不可用："+err.Error()).
			FontSize(float32(v.uiFontSize(tokens.UIFontSM))).
			TextColor(palette.MustColor(tokens.ColorDestructive))
		return nil
	}
	v.state.terminal.runtime[session.ID] = &terminalRuntime{term: term, font: font}
	return term
}

func terminalFont(profile contracts.TerminalSessionProfile) myterminal.Font {
	font := myterminal.Font{}
	if family := strings.TrimSpace(profile.FontFamily); family != "" {
		font.Family = family
	}
	if profile.FontSize != nil {
		font.Size = float32(*profile.FontSize)
	}
	return font
}

func terminalTheme(profile *contracts.TerminalThemeProfile) *myterminal.Theme {
	if profile == nil {
		return nil
	}
	theme := &myterminal.Theme{}
	setColor(&theme.Foreground, profile.Foreground)
	setColor(&theme.Background, profile.Background)
	setColor(&theme.Cursor, profile.Cursor)
	setColor(&theme.CursorText, profile.CursorAccent)
	setColor(&theme.Selection, profile.SelectionBackground)
	palette := []struct {
		dst *ui.Color
		src *string
	}{
		{&theme.Palette[0], profile.Black}, {&theme.Palette[1], profile.Red},
		{&theme.Palette[2], profile.Green}, {&theme.Palette[3], profile.Yellow},
		{&theme.Palette[4], profile.Blue}, {&theme.Palette[5], profile.Magenta},
		{&theme.Palette[6], profile.Cyan}, {&theme.Palette[7], profile.White},
		{&theme.Palette[8], profile.BrightBlack}, {&theme.Palette[9], profile.BrightRed},
		{&theme.Palette[10], profile.BrightGreen}, {&theme.Palette[11], profile.BrightYellow},
		{&theme.Palette[12], profile.BrightBlue}, {&theme.Palette[13], profile.BrightMagenta},
		{&theme.Palette[14], profile.BrightCyan}, {&theme.Palette[15], profile.BrightWhite},
	}
	for _, entry := range palette {
		setColor(entry.dst, entry.src)
	}
	return theme
}

func setColor(dst *ui.Color, src *string) {
	if src == nil {
		return
	}
	if color, ok := parseTerminalColor(*src); ok {
		*dst = color
	}
}

// parseTerminalColor 只接受服务可能返回的 hex/rgb/rgba；无法解析时保留默认色。
func parseTerminalColor(value string) (ui.Color, bool) {
	value = strings.TrimSpace(value)
	lower := strings.ToLower(value)
	if strings.HasPrefix(lower, "rgb") {
		start, end := strings.Index(value, "("), strings.LastIndex(value, ")")
		if start < 0 || end <= start {
			return ui.Color{}, false
		}
		parts := strings.Split(value[start+1:end], ",")
		if len(parts) < 3 || len(parts) > 4 {
			return ui.Color{}, false
		}
		var components [4]float64
		components[3] = 255
		for index, part := range parts {
			raw := strings.TrimSpace(part)
			percent := strings.HasSuffix(raw, "%")
			raw = strings.TrimSuffix(raw, "%")
			number, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
			if err != nil {
				return ui.Color{}, false
			}
			if percent {
				number = number * 255 / 100
			}
			if index == 3 && number <= 1 {
				number *= 255
			}
			components[index] = clampColorComponent(number)
		}
		return ui.Color{R: uint8(components[0]), G: uint8(components[1]), B: uint8(components[2]), A: uint8(components[3])}, true
	}
	if !strings.HasPrefix(value, "#") {
		return ui.Color{}, false
	}
	hex := strings.TrimPrefix(value, "#")
	switch len(hex) {
	case 3, 4, 6, 8:
	default:
		return ui.Color{}, false
	}
	for _, char := range hex {
		if !strings.ContainsRune("0123456789abcdefABCDEF", char) {
			return ui.Color{}, false
		}
	}
	return ui.Hex(value), true
}

func clampColorComponent(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 255 {
		return 255
	}
	return value
}

func clampTerminalHeight(value float32) float32 {
	if value < terminalPanelMinHeight {
		return terminalPanelMinHeight
	}
	if value > terminalPanelMaxHeight {
		return terminalPanelMaxHeight
	}
	return value
}

func findTerminalSession(sessions []app.TerminalSessionView, id string) (app.TerminalSessionView, bool) {
	for _, session := range sessions {
		if session.ID == id {
			return session, true
		}
	}
	return app.TerminalSessionView{}, false
}

// sideTerminalPanel 渲染一个侧栏终端 tab；EnsureSide 跨 workspace 复用同一 PTY。
