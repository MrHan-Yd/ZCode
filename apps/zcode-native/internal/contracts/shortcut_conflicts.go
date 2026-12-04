package contracts

import (
	"fmt"
	"strings"
)

type ShortcutBindingConflict struct {
	Kind           string
	OwnerCommandID ShortcutCommandID
	Binding        string
}
type ShortcutStealOptions struct {
	Apple        bool
	Mode         string
	BindingIndex int
}
type ShortcutRecordResult struct{ Kind, Binding, Reason string }

// VisibleShortcutCommands 不改变执行表；隐藏命令仍参与同作用域冲突判定。
func VisibleShortcutCommands() []ShortcutCommand {
	result := make([]ShortcutCommand, 0, 22)
	for _, command := range ShortcutCommands {
		if command.ID == ShortcutCommandToggleInterfaceMode || command.ID == ShortcutCommandOpenOnboarding {
			continue
		}
		command.Defaults = append([]string{}, command.Defaults...)
		result = append(result, command)
	}
	return result
}
func shortcutCommand(id ShortcutCommandID) (ShortcutCommand, bool) {
	for _, command := range ShortcutCommands {
		if command.ID == id {
			return command, true
		}
	}
	return ShortcutCommand{}, false
}
func shortcutPhysicalKey(binding string, apple bool) (string, bool) {
	p, ok := ParseShortcutBinding(binding)
	if !ok {
		return "", false
	}
	primary := p.CmdOrCtrl || p.AltGr || (!apple && p.Ctrl)
	secondary := apple && p.Ctrl && !primary
	return fmt.Sprintf("%t:%t:%t:%t:%s", primary, secondary, p.Alt || p.AltGr, p.Shift, p.Key), true
}
func IsSamePhysicalBinding(a, b string, apple bool) bool {
	ka, ok := shortcutPhysicalKey(a, apple)
	kb, other := shortcutPhysicalKey(b, apple)
	return ok && other && ka == kb
}
func shortcutReserved(command ShortcutCommand, binding string, apple bool) bool {
	p, ok := ParseShortcutBinding(binding)
	if !ok {
		return true
	}
	// 系统级组合先于应用分派消费，不应成为任何作用域的死绑定。
	if apple && IsSamePhysicalBinding(binding, "CmdOrCtrl+m", true) {
		return true
	}
	if !apple && ((p.Alt && p.Key == "F4") || (p.Ctrl && p.Alt && p.Key == "Delete")) {
		return true
	}
	if command.Scope != ShortcutScopeGlobal {
		return false
	}
	if strings.HasPrefix(p.Key, "F") && len(p.Key) > 1 {
		return true
	}
	for _, reserved := range []string{"CmdOrCtrl+c", "CmdOrCtrl+v", "CmdOrCtrl+x", "CmdOrCtrl+z", "CmdOrCtrl+a", "CmdOrCtrl+y", "CmdOrCtrl+s", "CmdOrCtrl+p", "CmdOrCtrl+l", "CmdOrCtrl+Shift+z", "CmdOrCtrl+r", "CmdOrCtrl+Shift+r", "CmdOrCtrl+Shift+i", "CmdOrCtrl+Shift+j", "CmdOrCtrl+Shift+c", "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight", "Enter"} {
		if IsSamePhysicalBinding(binding, reserved, apple) {
			return true
		}
	}
	return false
}
func CheckShortcutBindingConflict(commandID ShortcutCommandID, binding string, overrides map[string][]string, apple bool) *ShortcutBindingConflict {
	command, ok := shortcutCommand(commandID)
	if !ok || shortcutReserved(command, binding, apple) {
		return &ShortcutBindingConflict{Kind: "reserved", Binding: binding}
	}
	effective := ResolveEffectiveShortcutBindings(overrides)
	for _, entry := range ShortcutCommands {
		if entry.ID == commandID || entry.Scope != command.Scope {
			continue
		}
		for _, candidate := range effective[entry.ID] {
			if IsSamePhysicalBinding(binding, candidate, apple) {
				return &ShortcutBindingConflict{Kind: "occupied", OwnerCommandID: entry.ID, Binding: binding}
			}
		}
	}
	return nil
}

// BuildShortcutOverridesAfterSteal 只移除冲突的物理等价绑定，其余绑定及未知 override 均保留。
func BuildShortcutOverridesAfterSteal(overrides map[string][]string, commandID ShortcutCommandID, binding string, options ShortcutStealOptions) (map[string][]string, error) {
	command, ok := shortcutCommand(commandID)
	if !ok {
		return nil, fmt.Errorf("未知快捷键命令")
	}
	if _, ok := ParseShortcutBinding(binding); !ok {
		return nil, fmt.Errorf("快捷键格式无效")
	}
	if conflict := CheckShortcutBindingConflict(commandID, binding, overrides, options.Apple); conflict != nil && conflict.Kind == "reserved" {
		return nil, fmt.Errorf("系统保留快捷键不可分配")
	}
	effective := ResolveEffectiveShortcutBindings(overrides)
	current := effective[commandID]
	for i, candidate := range current {
		if IsSamePhysicalBinding(candidate, binding, options.Apple) && (options.Mode != "replace" || i != options.BindingIndex) {
			return nil, fmt.Errorf("同一命令已有物理等价绑定")
		}
	}
	next := cloneSettingsBindings(overrides)
	if next == nil {
		next = map[string][]string{}
	}
	switch options.Mode {
	case "replace":
		if options.BindingIndex < 0 || options.BindingIndex >= len(current) {
			return nil, fmt.Errorf("快捷键替换下标无效")
		}
		next[string(commandID)] = append([]string{}, current...)
		next[string(commandID)][options.BindingIndex] = binding
	case "add":
		next[string(commandID)] = append(append([]string{}, current...), binding)
	case "", "group":
		next[string(commandID)] = []string{binding}
	default:
		return nil, fmt.Errorf("快捷键录制模式无效")
	}
	// 替换当前行的同一物理键也不是有效写入，防止规范化变体触发重复保存。
	if options.Mode == "replace" && IsSamePhysicalBinding(current[options.BindingIndex], binding, options.Apple) {
		return nil, fmt.Errorf("快捷键未改变")
	}
	for _, entry := range ShortcutCommands {
		if entry.ID == commandID || entry.Scope != command.Scope {
			continue
		}
		remaining := make([]string, 0, len(effective[entry.ID]))
		for _, candidate := range effective[entry.ID] {
			if !IsSamePhysicalBinding(candidate, binding, options.Apple) {
				remaining = append(remaining, candidate)
			}
		}
		if len(remaining) != len(effective[entry.ID]) {
			next[string(entry.ID)] = remaining
		}
	}
	return next, nil
}

// RecordShortcutBinding 使用现有 parser/serializer；IME、repeat、纯修饰事件不录入。
func RecordShortcutBinding(event ShortcutEvent, apple bool) ShortcutRecordResult {
	if event.Noise() {
		return ShortcutRecordResult{Kind: "pending"}
	}
	switch event.Key {
	case "Shift", "Control", "Ctrl", "Alt", "Meta", "AltGraph", "OS":
		return ShortcutRecordResult{Kind: "pending"}
	case "Escape":
		return ShortcutRecordResult{Kind: "cancel"}
	case "Backspace":
		return ShortcutRecordResult{Kind: "reset"}
	}
	raw := event.Key
	if len(raw) == 1 {
		raw = strings.ToLower(raw)
	}
	key, ok := NormalizeShortcutKey(raw)
	if !ok {
		return ShortcutRecordResult{Kind: "invalid", Reason: "unsupported-key"}
	}
	if len(key) == 1 && !event.Meta && !event.Ctrl && !event.Alt && !event.Shift {
		return ShortcutRecordResult{Kind: "invalid", Reason: "no-modifier"}
	}
	p := ParsedShortcutBinding{Key: key, Alt: event.Alt, Shift: event.Shift}
	if apple {
		p.CmdOrCtrl = event.Meta && !event.Ctrl
		p.Ctrl = event.Ctrl && !event.Meta
	} else {
		p.CmdOrCtrl = event.Ctrl && !event.Meta
	}
	if (event.Meta || event.Ctrl) && !p.CmdOrCtrl && !p.Ctrl {
		return ShortcutRecordResult{Kind: "invalid", Reason: "unsupported-key"}
	}
	binding, ok := SerializeShortcutBinding(p)
	if !ok {
		return ShortcutRecordResult{Kind: "invalid", Reason: "unsupported-key"}
	}
	return ShortcutRecordResult{Kind: "binding", Binding: binding}
}
