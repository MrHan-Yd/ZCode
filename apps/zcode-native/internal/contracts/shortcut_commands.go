package contracts

// 本文件是 ND12 快捷键命令表与生效表纯合同，对应
// packages/shared/src/shortcutCommands.ts 与
// packages/ui/src/shortcuts/composerShortcuts.ts。

// ShortcutChannel 是命令的分发通道。
type ShortcutChannel string

const (
	// ShortcutChannelWindow 由窗口键盘分发。
	ShortcutChannelWindow ShortcutChannel = "window"
	// ShortcutChannelMenu 由应用菜单 accelerator 分发。
	ShortcutChannelMenu ShortcutChannel = "menu"
)

// ShortcutScope 是命令的生效作用域。
type ShortcutScope string

const (
	// ShortcutScopeGlobal 是窗口内全局分发。
	ShortcutScopeGlobal ShortcutScope = "global"
	// ShortcutScopeWindow 是窗口级命令。
	ShortcutScopeWindow ShortcutScope = "window"
	// ShortcutScopePane 是聚焦 pane 内命令。
	ShortcutScopePane ShortcutScope = "pane"
	// ShortcutScopeComposer 是聚焦 composer 内命令。
	ShortcutScopeComposer ShortcutScope = "composer"
	// ShortcutScopeMenu 是菜单 accelerator。
	ShortcutScopeMenu ShortcutScope = "menu"
)

// ShortcutCommandID 是命令 ID。
type ShortcutCommandID string

// 与 packages/shared/src/shortcutCommands.ts 的 SHORTCUT_COMMANDS 一一对应。
const (
	ShortcutCommandOpenCommandCenter    ShortcutCommandID = "openCommandCenter"
	ShortcutCommandOpenSettings         ShortcutCommandID = "openSettings"
	ShortcutCommandFindInTask           ShortcutCommandID = "findInTask"
	ShortcutCommandToggleSidebar        ShortcutCommandID = "toggleSidebar"
	ShortcutCommandSwitchTheme          ShortcutCommandID = "switchTheme"
	ShortcutCommandToggleTerminal       ShortcutCommandID = "toggleTerminal"
	ShortcutCommandToggleSidePane       ShortcutCommandID = "toggleSidePane"
	ShortcutCommandPreviousConversation ShortcutCommandID = "previousConversation"
	ShortcutCommandNextConversation     ShortcutCommandID = "nextConversation"
	ShortcutCommandNavigateBack         ShortcutCommandID = "navigateBack"
	ShortcutCommandNavigateForward      ShortcutCommandID = "navigateForward"
	ShortcutCommandOpenModelMenu        ShortcutCommandID = "openModelMenu"
	ShortcutCommandCycleSessionMode     ShortcutCommandID = "cycleSessionMode"
	ShortcutCommandCycleThoughtLevel    ShortcutCommandID = "cycleThoughtLevel"
	ShortcutCommandNewTask              ShortcutCommandID = "newTask"
	ShortcutCommandOpenWorkspace        ShortcutCommandID = "openWorkspace"
	ShortcutCommandCloseActiveContext   ShortcutCommandID = "closeActiveContext"
	ShortcutCommandZoomIn               ShortcutCommandID = "zoomIn"
	ShortcutCommandZoomOut              ShortcutCommandID = "zoomOut"
	ShortcutCommandResetZoom            ShortcutCommandID = "resetZoom"
	ShortcutCommandComposerSend         ShortcutCommandID = "composerSend"
	ShortcutCommandComposerNewline      ShortcutCommandID = "composerInsertNewline"
	ShortcutCommandToggleInterfaceMode  ShortcutCommandID = "toggleInterfaceMode"
	ShortcutCommandOpenOnboarding       ShortcutCommandID = "openOnboarding"
)

// ShortcutCommand 是命令表的一行。
type ShortcutCommand struct {
	ID       ShortcutCommandID
	Channel  ShortcutChannel
	Scope    ShortcutScope
	Defaults []string
}

// DispatchScope 返回实际分发作用域：menu 通道整体归菜单。
func (c ShortcutCommand) DispatchScope() ShortcutScope {
	if c.Channel == ShortcutChannelMenu {
		return ShortcutScopeMenu
	}
	if c.Scope == "" {
		return ShortcutScopeGlobal
	}
	return c.Scope
}

// ShortcutCommands 是全仓库快捷键命令的唯一事实来源。
var ShortcutCommands = []ShortcutCommand{
	{ShortcutCommandOpenCommandCenter, ShortcutChannelWindow, ShortcutScopeGlobal, []string{"CmdOrCtrl+k", "CmdOrCtrl+Shift+p"}},
	{ShortcutCommandOpenSettings, ShortcutChannelWindow, ShortcutScopeGlobal, []string{"CmdOrCtrl+,"}},
	{ShortcutCommandFindInTask, ShortcutChannelWindow, ShortcutScopeGlobal, []string{"CmdOrCtrl+f"}},
	{ShortcutCommandToggleSidebar, ShortcutChannelWindow, ShortcutScopeGlobal, []string{"CmdOrCtrl+b"}},
	{ShortcutCommandSwitchTheme, ShortcutChannelWindow, ShortcutScopeGlobal, []string{"CmdOrCtrl+Shift+l"}},
	{ShortcutCommandToggleTerminal, ShortcutChannelWindow, ShortcutScopeGlobal, []string{"CmdOrCtrl+j"}},
	{ShortcutCommandToggleSidePane, ShortcutChannelWindow, ShortcutScopeGlobal, []string{"CmdOrCtrl+Alt+b"}},
	{ShortcutCommandPreviousConversation, ShortcutChannelWindow, ShortcutScopeGlobal, []string{"CmdOrCtrl+Shift+["}},
	{ShortcutCommandNextConversation, ShortcutChannelWindow, ShortcutScopeGlobal, []string{"CmdOrCtrl+Shift+]"}},
	{ShortcutCommandNavigateBack, ShortcutChannelWindow, ShortcutScopeGlobal, []string{"CmdOrCtrl+["}},
	{ShortcutCommandNavigateForward, ShortcutChannelWindow, ShortcutScopeGlobal, []string{"CmdOrCtrl+]"}},
	{ShortcutCommandOpenModelMenu, ShortcutChannelWindow, ShortcutScopeGlobal, []string{"Ctrl+m"}},
	{ShortcutCommandCycleSessionMode, ShortcutChannelWindow, ShortcutScopeGlobal, []string{"Ctrl+Shift+m"}},
	{ShortcutCommandCycleThoughtLevel, ShortcutChannelWindow, ShortcutScopeGlobal, []string{"Ctrl+t"}},
	{ShortcutCommandNewTask, ShortcutChannelMenu, ShortcutScopeMenu, []string{"CmdOrCtrl+n"}},
	{ShortcutCommandOpenWorkspace, ShortcutChannelMenu, ShortcutScopeMenu, []string{"CmdOrCtrl+o"}},
	{ShortcutCommandCloseActiveContext, ShortcutChannelMenu, ShortcutScopeMenu, []string{"CmdOrCtrl+w"}},
	{ShortcutCommandZoomIn, ShortcutChannelMenu, ShortcutScopeMenu, []string{"CmdOrCtrl+="}},
	{ShortcutCommandZoomOut, ShortcutChannelMenu, ShortcutScopeMenu, []string{"CmdOrCtrl+-"}},
	{ShortcutCommandResetZoom, ShortcutChannelMenu, ShortcutScopeMenu, []string{"CmdOrCtrl+0"}},
	{ShortcutCommandComposerSend, ShortcutChannelWindow, ShortcutScopeComposer, []string{"Enter"}},
	{ShortcutCommandComposerNewline, ShortcutChannelWindow, ShortcutScopeComposer, []string{"Shift+Enter"}},
	{ShortcutCommandToggleInterfaceMode, ShortcutChannelWindow, ShortcutScopeGlobal, []string{"CmdOrCtrl+Shift+u"}},
	{ShortcutCommandOpenOnboarding, ShortcutChannelWindow, ShortcutScopeGlobal, []string{"CmdOrCtrl+Shift+o"}},
}

// EffectiveShortcutBindings 是命令到生效绑定列表的映射。
type EffectiveShortcutBindings map[ShortcutCommandID][]string

// Bindings 返回命令的生效绑定；未知命令返回空列表。
func (b EffectiveShortcutBindings) Bindings(id ShortcutCommandID) []string {
	return b[id]
}

// DefaultShortcutBindings 返回仅含默认值的生效表。
func DefaultShortcutBindings() EffectiveShortcutBindings {
	return ResolveEffectiveShortcutBindings(nil)
}

// ResolveEffectiveShortcutBindings 合并默认绑定与用户覆盖。
//
// 覆盖整组替换默认；显式空数组表示“未设置”；覆盖全部非法时回退默认，
// 部分非法只丢弃非法项。未知命令的覆盖被忽略。
func ResolveEffectiveShortcutBindings(overrides map[string][]string) EffectiveShortcutBindings {
	effective := make(EffectiveShortcutBindings, len(ShortcutCommands))
	for _, command := range ShortcutCommands {
		defaults := append([]string(nil), command.Defaults...)
		override, ok := overrides[string(command.ID)]
		if !ok {
			effective[command.ID] = defaults
			continue
		}
		if len(override) == 0 {
			effective[command.ID] = []string{}
			continue
		}
		valid := make([]string, 0, len(override))
		for _, binding := range override {
			// 与 packages/ui 的 resolve 一致：可解析即可，顺序不敏感。
			if _, ok := ParseShortcutBinding(binding); ok {
				valid = append(valid, binding)
			}
		}
		if len(valid) == 0 {
			effective[command.ID] = defaults
			continue
		}
		effective[command.ID] = valid
	}
	return effective
}

// ComposerAction 是 Enter 族按键在 composer 内的最终动作。
type ComposerAction string

const (
	// ComposerActionNewline 插入换行。
	ComposerActionNewline ComposerAction = "newline"
	// ComposerActionSend 发送。
	ComposerActionSend ComposerAction = "send"
)

// ResolveComposerKeyAction 按生效表解析 composer 动作。
//
// 换行先于发送（编辑操作误发送代价更高）；不限定 Enter 族，改绑到任意键
// 都生效；全部未命中返回 false，由调用方走编辑器主链。
func ResolveComposerKeyAction(event ShortcutEvent, bindings EffectiveShortcutBindings, apple bool) (ComposerAction, bool) {
	for _, binding := range bindings[ShortcutCommandComposerNewline] {
		if MatchesShortcutBinding(event, binding, apple) {
			return ComposerActionNewline, true
		}
	}
	for _, binding := range bindings[ShortcutCommandComposerSend] {
		if MatchesShortcutBinding(event, binding, apple) {
			return ComposerActionSend, true
		}
	}
	return "", false
}

// BareEnterFallsThroughToNewline 判断裸 Enter 是否应回落为换行。
//
// composerSend 的生效绑定不再包含裸 Enter（含显式空数组）时为 true。
func BareEnterFallsThroughToNewline(bindings EffectiveShortcutBindings) bool {
	for _, binding := range bindings[ShortcutCommandComposerSend] {
		if binding == "Enter" {
			return false
		}
	}
	return true
}
