package workbench

import (
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
)

// 本文件把 MyGo 键位与事件转换为 ND12 快捷键合同，并让窗口命令走生效表。
// 视图不缓存绑定表；每次构建通过 ShortcutController 读取。

func (v *View) matchesCommandShortcut(c *ui.Context, id contracts.ShortcutCommandID) bool {
	if v.deps.Shortcuts == nil || v.settingsKeyboardExclusive() || v.state.settings.inputConsumed {
		return false
	}
	for _, binding := range v.deps.Shortcuts.BindingsFor(id) {
		mods, key, ok := uiShortcutBinding(binding)
		if ok && c.Shortcut(mods, key) {
			return true
		}
	}
	return false
}

// uiShortcutBinding 把合同绑定串转换为 c.Shortcut 的修饰键与键位。
func uiShortcutBinding(binding string) (ui.Modifiers, ui.Key, bool) {
	parsed, ok := contracts.ParseShortcutBinding(binding)
	if !ok || parsed.AltGr {
		return 0, ui.KeyUnknown, false
	}
	key, ok := uiKeyForShortcutKey(parsed.Key)
	if !ok {
		return 0, ui.KeyUnknown, false
	}
	var mods ui.Modifiers
	if parsed.CmdOrCtrl {
		mods |= ui.Cmd
	}
	if parsed.Ctrl {
		mods |= ui.Ctrl
	}
	if parsed.Alt {
		mods |= ui.Alt
	}
	if parsed.Shift {
		mods |= ui.Shift
	}
	return mods, key, true
}

func uiKeyForShortcutKey(key string) (ui.Key, bool) {
	if len(key) == 1 {
		switch {
		case key >= "a" && key <= "z":
			return ui.Key(key[0]-'a') + ui.KeyA, true
		case key >= "0" && key <= "9":
			return ui.Key(key[0]-'0') + ui.Key0, true
		}
		switch key {
		case "=":
			return ui.KeyEqual, true
		case "-":
			return ui.KeyMinus, true
		case "[":
			return ui.KeyBracketLeft, true
		case "]":
			return ui.KeyBracketRight, true
		case ",":
			return ui.KeyComma, true
		case ".":
			return ui.KeyPeriod, true
		case "/":
			return ui.KeySlash, true
		case ";":
			return ui.KeySemicolon, true
		case "'":
			return ui.KeyQuote, true
		case "\\":
			return ui.KeyBackslash, true
		case "`":
			return ui.KeyBackquote, true
		}
		return ui.KeyUnknown, false
	}
	switch key {
	case "Enter":
		return ui.KeyEnter, true
	case "ArrowUp":
		return ui.KeyUp, true
	case "ArrowDown":
		return ui.KeyDown, true
	case "ArrowLeft":
		return ui.KeyLeft, true
	case "ArrowRight":
		return ui.KeyRight, true
	case "Home":
		return ui.KeyHome, true
	case "End":
		return ui.KeyEnd, true
	case "PageUp":
		return ui.KeyPageUp, true
	case "PageDown":
		return ui.KeyPageDown, true
	case "Delete":
		return ui.KeyDelete, true
	case "Insert":
		return ui.KeyInsert, true
	case "F1":
		return ui.KeyF1, true
	case "F2":
		return ui.KeyF2, true
	case "F3":
		return ui.KeyF3, true
	case "F4":
		return ui.KeyF4, true
	case "F5":
		return ui.KeyF5, true
	case "F6":
		return ui.KeyF6, true
	case "F7":
		return ui.KeyF7, true
	case "F8":
		return ui.KeyF8, true
	case "F9":
		return ui.KeyF9, true
	case "F10":
		return ui.KeyF10, true
	case "F11":
		return ui.KeyF11, true
	case "F12":
		return ui.KeyF12, true
	}
	return ui.KeyUnknown, false
}

func shortcutKeyName(key ui.Key) (string, bool) {
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		return string(rune('a' + key - ui.KeyA)), true
	case key >= ui.Key0 && key <= ui.Key9:
		return string(rune('0' + key - ui.Key0)), true
	}
	switch key {
	case ui.KeyEnter:
		return "Enter", true
	case ui.KeyEscape:
		return "Escape", true
	case ui.KeyUp:
		return "ArrowUp", true
	case ui.KeyDown:
		return "ArrowDown", true
	case ui.KeyLeft:
		return "ArrowLeft", true
	case ui.KeyRight:
		return "ArrowRight", true
	case ui.KeyHome:
		return "Home", true
	case ui.KeyEnd:
		return "End", true
	case ui.KeyPageUp:
		return "PageUp", true
	case ui.KeyPageDown:
		return "PageDown", true
	case ui.KeyDelete:
		return "Delete", true
	case ui.KeyInsert:
		return "Insert", true
	case ui.KeyEqual:
		return "=", true
	case ui.KeyMinus:
		return "-", true
	case ui.KeyBracketLeft:
		return "[", true
	case ui.KeyBracketRight:
		return "]", true
	case ui.KeyComma:
		return ",", true
	case ui.KeyPeriod:
		return ".", true
	case ui.KeySlash:
		return "/", true
	case ui.KeySemicolon:
		return ";", true
	case ui.KeyQuote:
		return "'", true
	case ui.KeyBackslash:
		return "\\", true
	case ui.KeyBackquote:
		return "`", true
	case ui.KeyF1:
		return "F1", true
	case ui.KeyF2:
		return "F2", true
	case ui.KeyF3:
		return "F3", true
	case ui.KeyF4:
		return "F4", true
	case ui.KeyF5:
		return "F5", true
	case ui.KeyF6:
		return "F6", true
	case ui.KeyF7:
		return "F7", true
	case ui.KeyF8:
		return "F8", true
	case ui.KeyF9:
		return "F9", true
	case ui.KeyF10:
		return "F10", true
	case ui.KeyF11:
		return "F11", true
	case ui.KeyF12:
		return "F12", true
	}
	return "", false
}

func shortcutEventFromKey(key, physical ui.Key, mods ui.Modifiers, repeat bool) contracts.ShortcutEvent {
	name, ok := shortcutKeyName(key)
	if !ok && physical != ui.KeyUnknown {
		name, ok = shortcutKeyName(physical)
	}
	if !ok {
		return contracts.ShortcutEvent{IMEEvent: true}
	}
	return contracts.ShortcutEvent{
		Key:    name,
		Meta:   mods&ui.Super != 0,
		Ctrl:   mods&ui.Ctrl != 0,
		Alt:    mods&ui.Alt != 0,
		Shift:  mods&ui.Shift != 0,
		Repeat: repeat,
	}
}

func shortcutEventFromInput(event ui.InputEvent) contracts.ShortcutEvent {
	return shortcutEventFromKey(event.Key, event.PhysicalKey, event.Mods, event.Repeat)
}

func shortcutEventFromTextKey(key ui.TextKey) contracts.ShortcutEvent {
	return shortcutEventFromKey(key.Key, ui.KeyUnknown, key.Mods, false)
}
