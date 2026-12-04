package workbench

import (
	"github.com/egoist/mygo/ui"
	"zcode-native/internal/contracts"
)

// DispatchShortcut 供原生菜单调用：只排入窗口 UI 意图，不能跨线程写 viewState。
func (v *View) DispatchShortcut(id contracts.ShortcutCommandID) {
	v.launchMu.Lock()
	v.pendingMenuCommands = append(v.pendingMenuCommands, id)
	v.launchMu.Unlock()
	v.redraw()
}
func (v *View) reconcileMenuCommands(c *ui.Context) {
	v.launchMu.Lock()
	commands := v.pendingMenuCommands
	v.pendingMenuCommands = nil
	v.launchMu.Unlock()
	for _, id := range commands {
		if v.settingsKeyboardExclusive() || v.state.settings.inputConsumed {
			continue
		}
		switch id {
		case contracts.ShortcutCommandOpenSettings:
			v.openSettings("")
		case contracts.ShortcutCommandOpenCommandCenter:
			v.openCenter()
		case contracts.ShortcutCommandSwitchTheme:
			v.cycleSettingsTheme()
		case contracts.ShortcutCommandToggleTerminal:
			v.toggleBottomTerminal()
		case contracts.ShortcutCommandOpenWorkspace:
			v.pickFolder()
		case contracts.ShortcutCommandNavigateBack:
			if v.deps.Navigation != nil {
				_, _ = v.deps.Navigation.Back()
			}
		case contracts.ShortcutCommandNavigateForward:
			if v.deps.Navigation != nil {
				_, _ = v.deps.Navigation.Forward()
			}
		case contracts.ShortcutCommandCloseActiveContext:
			if v.state.settings.open {
				v.closeSettings()
			} else {
				c.Toast(v.settingsText("当前上下文关闭动作不可用。", "Closing the active context is unavailable."))
			}
		case contracts.ShortcutCommandToggleInterfaceMode:
			preferences := v.settingsSnapshot().Preferences
			preferences.InterfaceMode = contracts.InterfaceModeOffice
			if v.settingsSnapshot().Preferences.InterfaceMode.IsOffice() {
				preferences.InterfaceMode = contracts.InterfaceModeCoding
			}
			if v.deps.Settings != nil {
				v.deps.Settings.UpdatePreferences(preferences)
			}
		default:
			c.Toast(settingsShortcutLabel(id, v.settingsText) + v.settingsText("：当前动作尚不可用。", ": this action is currently unavailable."))
		}
	}
}
func (v *View) menuShortcutFallback(c *ui.Context) {
	for _, command := range contracts.ShortcutCommands {
		if command.Channel == contracts.ShortcutChannelMenu && v.matchesCommandShortcut(c, command.ID) {
			v.DispatchShortcut(command.ID)
		}
	}
}
func (v *View) cycleSettingsTheme() {
	if v.deps.Settings == nil {
		return
	}
	preferences := v.settingsSnapshot().Preferences
	switch preferences.Theme {
	case "zai-dark":
		preferences.Theme = "zai-light"
	case "zai-light":
		preferences.Theme = "system"
	default:
		preferences.Theme = "zai-dark"
	}
	v.deps.Settings.UpdatePreferences(preferences)
}
