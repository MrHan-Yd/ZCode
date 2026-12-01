package contracts

import (
	"strings"
)

// 本文件是 ND12 快捷键绑定纯合同，对应
// packages/shared/src/shortcutCommands.ts 的序列化格式与
// packages/ui/src/shortcuts/bindings.ts 的匹配/噪声规则。

// ShortcutEvent 是一次按键的结构化视图，不依赖 MyGo 或平台事件类型。
//
// Meta 是 macOS 的 Command、Windows 的 Windows 键；Ctrl 是物理 Ctrl。
// Repeat 标记长按自动重复，Composing 标记输入法 preedit，IMEEvent 标记
// Process/Dead/keyCode 229 这类不可信组合事件。
type ShortcutEvent struct {
	Key       string
	Meta      bool
	Ctrl      bool
	Alt       bool
	Shift     bool
	Repeat    bool
	Composing bool
	IMEEvent  bool
}

// Noise 判断事件是否不应触发或录制快捷键。
func (e ShortcutEvent) Noise() bool {
	return e.Repeat || e.Composing || e.IMEEvent || e.Key == "Process" || e.Key == "Dead"
}

// ParsedShortcutBinding 是解析后的绑定：修饰键开关 + 规范化键名。
type ParsedShortcutBinding struct {
	CmdOrCtrl bool
	Ctrl      bool
	Alt       bool
	Shift     bool
	AltGr     bool
	Key       string
}

// shortcutKeyAliases 是菜单兼容别名。
var shortcutKeyAliases = map[string]string{
	"Plus":  "=",
	"Equal": "=",
	"Minus": "-",
}

// shortcutNamedKeys 是允许的命名键；大小写敏感。
var shortcutNamedKeys = map[string]struct{}{
	"F1": {}, "F2": {}, "F3": {}, "F4": {}, "F5": {}, "F6": {},
	"F7": {}, "F8": {}, "F9": {}, "F10": {}, "F11": {}, "F12": {},
	"ArrowUp": {}, "ArrowDown": {}, "ArrowLeft": {}, "ArrowRight": {},
	"Home": {}, "End": {}, "PageUp": {}, "PageDown": {},
	"Delete": {}, "Insert": {}, "Enter": {},
}

// NormalizeShortcutKey 归一键名：别名转换、单字符小写、命名键白名单。
func NormalizeShortcutKey(raw string) (string, bool) {
	if alias, ok := shortcutKeyAliases[raw]; ok {
		raw = alias
	}
	if len(raw) == 1 {
		if isShortcutSingleChar(raw[0]) {
			return raw, true
		}
		return "", false
	}
	if _, ok := shortcutNamedKeys[raw]; ok {
		return raw, true
	}
	return "", false
}

func isShortcutSingleChar(b byte) bool {
	if b >= 'a' && b <= 'z' || b >= '0' && b <= '9' {
		return true
	}
	switch b {
	case '[', ']', '=', '-', ',', '.', '/', ';', '\'', '\\', '`':
		return true
	default:
		return false
	}
}

// ParseShortcutBinding 解析绑定串；修饰键顺序不敏感，重复/未知修饰键非法。
func ParseShortcutBinding(binding string) (ParsedShortcutBinding, bool) {
	tokens := strings.Split(binding, "+")
	last := len(tokens) - 1
	if last < 0 || tokens[last] == "" {
		return ParsedShortcutBinding{}, false
	}
	key, ok := NormalizeShortcutKey(tokens[last])
	if !ok {
		return ParsedShortcutBinding{}, false
	}
	parsed := ParsedShortcutBinding{Key: key}
	for _, token := range tokens[:last] {
		switch token {
		case "CmdOrCtrl":
			if parsed.CmdOrCtrl {
				return ParsedShortcutBinding{}, false
			}
			parsed.CmdOrCtrl = true
		case "Ctrl":
			if parsed.Ctrl {
				return ParsedShortcutBinding{}, false
			}
			parsed.Ctrl = true
		case "Alt":
			if parsed.Alt {
				return ParsedShortcutBinding{}, false
			}
			parsed.Alt = true
		case "Shift":
			if parsed.Shift {
				return ParsedShortcutBinding{}, false
			}
			parsed.Shift = true
		case "AltGr":
			if parsed.AltGr {
				return ParsedShortcutBinding{}, false
			}
			parsed.AltGr = true
		default:
			return ParsedShortcutBinding{}, false
		}
	}
	return parsed, true
}

// SerializeShortcutBinding 输出规范形式；键名非法时返回 false。
func SerializeShortcutBinding(parsed ParsedShortcutBinding) (string, bool) {
	key, ok := NormalizeShortcutKey(parsed.Key)
	if !ok {
		return "", false
	}
	parts := make([]string, 0, 5)
	if parsed.CmdOrCtrl {
		parts = append(parts, "CmdOrCtrl")
	}
	if parsed.Ctrl {
		parts = append(parts, "Ctrl")
	}
	if parsed.Alt {
		parts = append(parts, "Alt")
	}
	if parsed.Shift {
		parts = append(parts, "Shift")
	}
	if parsed.AltGr {
		parts = append(parts, "AltGr")
	}
	parts = append(parts, key)
	return strings.Join(parts, "+"), true
}

// IsValidShortcutBinding 判断绑定串是否为合法规范形式。
func IsValidShortcutBinding(binding string) bool {
	parsed, ok := ParseShortcutBinding(binding)
	if !ok {
		return false
	}
	serialized, ok := SerializeShortcutBinding(parsed)
	return ok && serialized == binding
}

// MatchesShortcutBinding 判断事件是否命中绑定；apple 控制平台归一。
func MatchesShortcutBinding(event ShortcutEvent, binding string, apple bool) bool {
	if event.Noise() {
		return false
	}
	parsed, ok := ParseShortcutBinding(binding)
	if !ok {
		return false
	}
	if !shortcutModifiersMatch(event, parsed, apple) {
		return false
	}
	return event.Key == parsed.Key
}

func shortcutModifiersMatch(event ShortcutEvent, parsed ParsedShortcutBinding, apple bool) bool {
	wantPrimaryOrCtrl := parsed.AltGr || parsed.CmdOrCtrl || (!apple && parsed.Ctrl)
	wantCtrl := !parsed.AltGr && !parsed.CmdOrCtrl && parsed.Ctrl && apple
	wantAlt := parsed.AltGr || parsed.Alt
	if !wantPrimaryOrCtrl && !wantCtrl && (event.Meta || event.Ctrl) {
		return false
	}
	if wantPrimaryOrCtrl {
		ok := event.Ctrl && !event.Meta
		if apple {
			ok = event.Meta && !event.Ctrl
		}
		if !ok {
			return false
		}
	}
	if wantCtrl && (!event.Ctrl || event.Meta) {
		return false
	}
	if wantAlt != event.Alt {
		return false
	}
	return parsed.Shift == event.Shift
}
