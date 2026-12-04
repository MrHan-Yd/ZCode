package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

type settingsRecording struct {
	id    contracts.ShortcutCommandID
	index int
}
type settingsConflict struct {
	recording settingsRecording
	binding   string
	owner     contracts.ShortcutCommandID
}

func visibleSettingsShortcutCommands() []contracts.ShortcutCommand {
	return contracts.VisibleShortcutCommands()
}
func (v *View) settingsKeyboardExclusive() bool {
	return v.state.settings.open && (v.state.settings.recording != nil || v.state.settings.keySearch)
}
func (v *View) syncSettingsExclusive() {
	active := v.settingsKeyboardExclusive()
	if active == v.state.settings.exclusive {
		return
	}
	v.state.settings.exclusive = active
	if v.deps.SetShortcutRecordingActive != nil {
		v.deps.SetShortcutRecordingActive(active)
	}
}
func (v *View) releaseSettingsKeyboard() {
	v.state.settings.recording = nil
	v.state.settings.keySearch = false
	v.state.settings.composing = false
	v.syncSettingsExclusive()
}
func (v *View) startSettingsRecording(id contracts.ShortcutCommandID, index int) {
	v.state.settings.keySearch = false
	v.state.settings.recording = &settingsRecording{id: id, index: index}
	v.state.settings.conflict = nil
	v.state.settings.error = ""
	v.syncSettingsExclusive()
}
func (v *View) armSettingsKeySearch() {
	v.state.settings.recording = nil
	v.state.settings.keySearch = true
	v.state.settings.error = ""
	v.syncSettingsExclusive()
}
func (v *View) handleSettingsShortcutInput(event ui.InputEvent) bool {
	if !v.settingsKeyboardExclusive() {
		return false
	}
	// HandleInput 在帧构建前消费事件；结束录制后同一帧仍必须阻止全局重放。
	v.state.settings.inputConsumed = true
	switch event.Kind {
	case ui.InputCompose:
		v.state.settings.composing = event.Text != ""
		return true
	case ui.InputText:
		v.state.settings.composing = false
		return true
	case ui.InputKeyUp, ui.InputCommand:
		return true
	case ui.InputKeyDown:
	default:
		return false
	}
	shortcut := shortcutEventFromInput(event)
	if event.Key == ui.KeyBackspace {
		shortcut.Key = "Backspace"
	}
	shortcut.Composing = v.state.settings.composing
	result := contracts.RecordShortcutBinding(shortcut, v.deps.Shortcuts.Apple())
	switch result.Kind {
	case "pending":
		return true
	case "cancel":
		v.releaseSettingsKeyboard()
	case "reset":
		if v.state.settings.keySearch {
			v.state.settings.keyFilter = ""
			v.releaseSettingsKeyboard()
		} else {
			recording := *v.state.settings.recording
			v.releaseSettingsKeyboard()
			v.restoreSettingsShortcut(recording.id)
		}
	case "invalid":
		v.state.settings.error = v.settingsText("无法录制此按键组合。", "This key combination cannot be recorded.")
	case "binding":
		if v.state.settings.keySearch {
			v.state.settings.keyFilter = result.Binding
			v.releaseSettingsKeyboard()
			return true
		}
		recording := *v.state.settings.recording
		v.releaseSettingsKeyboard()
		v.acceptSettingsRecording(recording, result.Binding, false)
	}
	return true
}
func (v *View) persistSettingsShortcuts(overrides map[string][]string) bool {
	if v.deps.Settings == nil {
		return false
	}
	if overrides == nil {
		overrides = map[string][]string{}
	}
	return v.deps.Settings.Update(contracts.SettingsPatch{"shortcutBindings": overrides})
}
func (v *View) acceptSettingsRecording(recording settingsRecording, binding string, confirmed bool) {
	overrides := v.settingsSnapshot().Settings.ShortcutBindings
	conflict := contracts.CheckShortcutBindingConflict(recording.id, binding, overrides, v.deps.Shortcuts.Apple())
	if conflict != nil {
		if conflict.Kind == "reserved" {
			v.state.settings.error = v.settingsText("系统保留快捷键不可分配。", "Reserved system shortcuts cannot be assigned.")
			return
		}
		if !confirmed {
			v.state.settings.conflict = &settingsConflict{recording: recording, binding: binding, owner: conflict.OwnerCommandID}
			return
		}
	}
	mode := "replace"
	if recording.index < 0 {
		mode = "add"
	}
	next, err := contracts.BuildShortcutOverridesAfterSteal(overrides, recording.id, binding, contracts.ShortcutStealOptions{Apple: v.deps.Shortcuts.Apple(), Mode: mode, BindingIndex: recording.index})
	if err != nil {
		v.state.settings.error = err.Error()
		return
	}
	if !v.persistSettingsShortcuts(next) {
		v.state.settings.error = v.settingsText("未接受保存；生效快捷键未改变。", "Save not accepted; effective bindings are unchanged.")
	}
}
func (v *View) restoreSettingsShortcut(id contracts.ShortcutCommandID) {
	current := v.settingsSnapshot().Settings.ShortcutBindings
	next := map[string][]string{}
	for key, bindings := range current {
		if key != string(id) {
			next[key] = append([]string{}, bindings...)
		}
	}
	defaults := contracts.DefaultShortcutBindings()[id]
	for _, binding := range defaults {
		if conflict := contracts.CheckShortcutBindingConflict(id, binding, next, v.deps.Shortcuts.Apple()); conflict != nil {
			v.state.settings.error = v.settingsText("默认快捷键被占用，不能恢复：", "Default shortcut is occupied: ") + binding
			return
		}
	}
	v.persistSettingsShortcuts(next)
}
func (v *View) settingsShortcuts(c *ui.Context, p theme.Palette) {
	s := &v.state.settings
	disabled := v.settingsFieldDisabled(settingsField{})
	input := ui.TextInput(c, &s.query).Label(v.settingsText("搜索快捷键", "Search shortcuts")).FontSize(float32(v.uiFontSize(tokens.UIFontBase))).Height(float32(tokens.ControlHeight8))
	_ = input
	ui.Row(c).Gap(float32(tokens.Space2)).Children(func() {
		if v.settingsButton(c, p, v.settingsText("按组合键搜索", "Search by key"), "", false) {
			v.armSettingsKeySearch()
		}
		if s.keyFilter != "" {
			v.settingsLabel(c, p, s.keyFilter, tokens.UIFontSM)
			if v.settingsButton(c, p, v.settingsText("清除搜索", "Clear search"), "", false) {
				s.keyFilter = ""
			}
		}
		if v.settingsButton(c, p, v.settingsText("全部恢复默认", "Restore all defaults"), "", disabled || len(v.settingsSnapshot().Settings.ShortcutBindings) == 0) {
			s.resetAll = true
		}
	})
	if v.settingsKeyboardExclusive() {
		label := v.settingsText("等待按键；Escape 取消，Backspace 恢复默认。", "Press keys; Escape cancels, Backspace restores defaults.")
		capture := ui.Column(c).FillWidth().Height(44).Focusable().FocusRing(true).Label("settings-keyboard-capture").HandleInput(v.handleSettingsShortcutInput)
		capture.Children(func() { v.settingsLabel(c, p, label, tokens.UIFontBase) })
		capture.Focus()
	}
	bindings := v.deps.Shortcuts.Bindings()
	for _, command := range visibleSettingsShortcutCommands() {
		title := settingsShortcutLabel(command.ID, v.settingsText)
		if s.query != "" && !strings.Contains(strings.ToLower(title+string(command.ID)), strings.ToLower(s.query)) {
			continue
		}
		if s.keyFilter != "" {
			found := false
			for _, binding := range bindings[command.ID] {
				if contracts.IsSamePhysicalBinding(binding, s.keyFilter, v.deps.Shortcuts.Apple()) {
					found = true
				}
			}
			if !found {
				continue
			}
		}
		ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			scope := "global"
			if command.Scope == contracts.ShortcutScopeComposer {
				scope = "composer"
			}
			v.settingsLabel(c, p, title+" · "+scope, tokens.UIFontBase)
			ui.Row(c).Gap(float32(tokens.Space2)).Wrap().Children(func() {
				current := bindings[command.ID]
				for index, binding := range current {
					if v.settingsButton(c, p, binding, fmt.Sprintf("record:%s:%d", command.ID, index), disabled) {
						v.startSettingsRecording(command.ID, index)
					}
				}
				if len(current) == 0 && v.settingsButton(c, p, v.settingsText("未分配", "Unassigned"), "record:"+string(command.ID), disabled) {
					v.startSettingsRecording(command.ID, -1)
				}
				if v.settingsButton(c, p, v.settingsText("清空", "Clear"), "clear:"+string(command.ID), disabled || len(current) == 0) {
					next := v.settingsSnapshot().Settings.ShortcutBindings
					if next == nil {
						next = map[string][]string{}
					}
					next[string(command.ID)] = []string{}
					v.persistSettingsShortcuts(next)
				}
				if v.settingsButton(c, p, v.settingsText("恢复默认", "Restore default"), "reset:"+string(command.ID), disabled) {
					v.restoreSettingsShortcut(command.ID)
				}
			})
		})
	}
	v.settingsLabel(c, p, v.settingsText("非 Enter 的光标位置换行尚缺编辑器端口；绑定可保存不代表该动作已完整可执行。", "Cursor-position newline on non-Enter keys lacks an editor port; saving does not imply full execution support."), tokens.UIFontSM)
}
func (v *View) settingsShortcutDialogs(c *ui.Context, p theme.Palette) {
	s := &v.state.settings
	if s.conflict != nil {
		conflict := *s.conflict
		open := true
		controls.Dialog(c, controls.DialogOptions{Open: &open, Title: v.settingsText("确认快捷键更改", "Confirm shortcut change"), Palette: &p}, func() {
			v.settingsLabel(c, p, v.settingsText("快捷键已被占用：", "Shortcut occupied by: ")+settingsShortcutLabel(conflict.owner, v.settingsText), tokens.UIFontBase)
			if v.settingsButton(c, p, v.settingsText("确认抢绑", "Confirm reassignment"), "", v.settingsSnapshot().Saving) {
				s.conflict = nil
				v.acceptSettingsRecording(conflict.recording, conflict.binding, true)
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", false) {
				s.conflict = nil
			}
		})
	}
	if s.resetAll {
		open := true
		controls.Dialog(c, controls.DialogOptions{Open: &open, Title: v.settingsText("确认快捷键更改", "Confirm shortcut change"), Palette: &p}, func() {
			v.settingsLabel(c, p, v.settingsText("确认恢复全部默认快捷键？", "Restore all default shortcuts?"), tokens.UIFontBase)
			if v.settingsButton(c, p, v.settingsText("确认恢复", "Confirm restore"), "", v.settingsSnapshot().Saving) {
				if v.persistSettingsShortcuts(map[string][]string{}) {
					s.resetAll = false
				}
			}
			if v.settingsButton(c, p, v.settingsText("取消", "Cancel"), "", false) {
				s.resetAll = false
			}
		})
	}
}
func settingsShortcutLabel(id contracts.ShortcutCommandID, tr func(string, string) string) string {
	labels := map[contracts.ShortcutCommandID][2]string{
		contracts.ShortcutCommandOpenCommandCenter: {"打开命令中心", "Open command center"}, contracts.ShortcutCommandOpenSettings: {"打开设置", "Open settings"}, contracts.ShortcutCommandFindInTask: {"任务内查找", "Find in task"}, contracts.ShortcutCommandToggleSidebar: {"切换侧栏", "Toggle sidebar"}, contracts.ShortcutCommandSwitchTheme: {"切换主题", "Switch theme"}, contracts.ShortcutCommandToggleTerminal: {"切换终端", "Toggle terminal"}, contracts.ShortcutCommandToggleSidePane: {"切换侧面板", "Toggle side pane"}, contracts.ShortcutCommandPreviousConversation: {"上个会话", "Previous conversation"}, contracts.ShortcutCommandNextConversation: {"下个会话", "Next conversation"}, contracts.ShortcutCommandNavigateBack: {"后退", "Navigate back"}, contracts.ShortcutCommandNavigateForward: {"前进", "Navigate forward"}, contracts.ShortcutCommandOpenModelMenu: {"打开模型菜单", "Open model menu"}, contracts.ShortcutCommandCycleSessionMode: {"切换会话模式", "Cycle session mode"}, contracts.ShortcutCommandCycleThoughtLevel: {"切换思考等级", "Cycle reasoning level"}, contracts.ShortcutCommandNewTask: {"新建任务", "New task"}, contracts.ShortcutCommandOpenWorkspace: {"打开工作区", "Open workspace"}, contracts.ShortcutCommandCloseActiveContext: {"关闭当前上下文", "Close active context"}, contracts.ShortcutCommandZoomIn: {"放大", "Zoom in"}, contracts.ShortcutCommandZoomOut: {"缩小", "Zoom out"}, contracts.ShortcutCommandResetZoom: {"重置缩放", "Reset zoom"}, contracts.ShortcutCommandComposerSend: {"发送消息", "Send message"}, contracts.ShortcutCommandComposerNewline: {"插入换行", "Insert newline"},
	}
	if pair, ok := labels[id]; ok {
		return tr(pair[0], pair[1])
	}
	return string(id)
}
