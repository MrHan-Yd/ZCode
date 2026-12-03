package workbench

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
)

// MyGo 输入事件 → 浏览器内容引擎输入。坐标在输入回调里按表面几何换算成 CSS 视口像素。

func browserModifiers(mods ui.Modifiers) []contracts.BrowserModifier {
	result := make([]contracts.BrowserModifier, 0, 4)
	if mods&ui.Alt != 0 {
		result = append(result, contracts.BrowserModifierAlt)
	}
	if mods&ui.Ctrl != 0 {
		result = append(result, contracts.BrowserModifierControl)
	}
	if mods&ui.Super != 0 {
		result = append(result, contracts.BrowserModifierMeta)
	}
	if mods&ui.Shift != 0 {
		result = append(result, contracts.BrowserModifierShift)
	}
	return result
}

// browserKey 返回 CDP 的 key/code 与可选虚拟键码。
func browserKey(key ui.Key) (string, string, int) {
	switch key {
	case ui.KeyEnter:
		return "Enter", "Enter", 13
	case ui.KeyEscape:
		return "Escape", "Escape", 27
	case ui.KeyBackspace:
		return "Backspace", "Backspace", 8
	case ui.KeyTab:
		return "Tab", "Tab", 9
	case ui.KeySpace:
		return " ", "Space", 32
	case ui.KeyDelete:
		return "Delete", "Delete", 46
	case ui.KeyInsert:
		return "Insert", "Insert", 45
	case ui.KeyHome:
		return "Home", "Home", 36
	case ui.KeyEnd:
		return "End", "End", 35
	case ui.KeyPageUp:
		return "PageUp", "PageUp", 33
	case ui.KeyPageDown:
		return "PageDown", "PageDown", 34
	case ui.KeyLeft:
		return "ArrowLeft", "ArrowLeft", 37
	case ui.KeyUp:
		return "ArrowUp", "ArrowUp", 38
	case ui.KeyRight:
		return "ArrowRight", "ArrowRight", 39
	case ui.KeyDown:
		return "ArrowDown", "ArrowDown", 40
	case ui.KeyMinus:
		return "-", "Minus", 189
	case ui.KeyEqual:
		return "=", "Equal", 187
	case ui.KeyComma:
		return ",", "Comma", 188
	case ui.KeyPeriod:
		return ".", "Period", 190
	case ui.KeySlash:
		return "/", "Slash", 191
	case ui.KeySemicolon:
		return ";", "Semicolon", 186
	case ui.KeyQuote:
		return "'", "Quote", 222
	case ui.KeyBracketLeft:
		return "[", "BracketLeft", 219
	case ui.KeyBracketRight:
		return "]", "BracketRight", 221
	case ui.KeyBackslash:
		return "\\", "Backslash", 220
	case ui.KeyBackquote:
		return "`", "Backquote", 192
	case ui.KeyContextMenu:
		return "ContextMenu", "ContextMenu", 93
	}
	if key >= ui.KeyA && key <= ui.KeyZ {
		index := int(key - ui.KeyA)
		letter := byte('a' + index)
		return string(letter), "Key" + strings.ToUpper(string(letter)), 65 + index
	}
	if key >= ui.Key0 && key <= ui.Key9 {
		index := int(key - ui.Key0)
		digit := byte('0' + index)
		return string(digit), "Digit" + string(digit), 48 + index
	}
	if key >= ui.KeyF1 && key <= ui.KeyF12 {
		index := int(key-ui.KeyF1) + 1
		name := "F" + itoa(index)
		return name, name, 111 + index
	}
	return "", "", 0
}

func itoa(value int) string {
	if value >= 10 {
		return string([]byte{byte('0' + value/10), byte('0' + value%10)})
	}
	return string([]byte{byte('0' + value)})
}

// browserInputBatch 把一条 MyGo 输入事件转成内容引擎事件；false 表示忽略。
func browserInputBatch(event ui.InputEvent, geom browserSurfaceGeom) ([]contracts.BrowserInputEvent, bool) {
	mods := browserModifiers(event.Mods)
	toCSS := func(x, y float32) (float64, float64) {
		if geom.displayW <= 0 || geom.displayH <= 0 || geom.cssW <= 0 || geom.cssH <= 0 {
			return float64(x), float64(y)
		}
		return float64((x - geom.offsetX) * geom.cssW / geom.displayW),
			float64((y - geom.offsetY) * geom.cssH / geom.displayH)
	}
	switch event.Kind {
	case ui.InputPointerDown, ui.InputPointerUp, ui.InputPointerMove:
		x, y := toCSS(event.X, event.Y)
		kind := contracts.BrowserInputPointerDown
		if event.Kind == ui.InputPointerUp {
			kind = contracts.BrowserInputPointerUp
		} else if event.Kind == ui.InputPointerMove {
			kind = contracts.BrowserInputPointerMove
		}
		button := event.Button
		if button < 0 || button > 2 {
			button = 0
		}
		return []contracts.BrowserInputEvent{{
			Type: kind, X: x, Y: y, Button: button, Clicks: event.Clicks,
			Mods: mods, Pointer: string(event.Pointer),
		}}, true
	case ui.InputScroll:
		scaleX, scaleY := float64(1), float64(1)
		if geom.displayW > 0 && geom.cssW > 0 {
			scaleX = float64(geom.cssW / geom.displayW)
		}
		if geom.displayH > 0 && geom.cssH > 0 {
			scaleY = float64(geom.cssH / geom.displayH)
		}
		return []contracts.BrowserInputEvent{{
			Type: contracts.BrowserInputScroll, X: float64(event.X), Y: float64(event.Y),
			DX: float64(event.DX) * scaleX, DY: float64(event.DY) * scaleY,
			Precise: event.Precise, Mods: mods,
		}}, true
	case ui.InputKeyDown, ui.InputKeyUp:
		key, code, virtual := browserKey(event.Key)
		if key == "" {
			key, code, virtual = browserKey(event.PhysicalKey)
		}
		if key == "" && event.Text == "" {
			return nil, false
		}
		kind := contracts.BrowserInputKeyDown
		if event.Kind == ui.InputKeyUp {
			kind = contracts.BrowserInputKeyUp
		}
		return []contracts.BrowserInputEvent{{
			Type: kind, Key: key, Code: code, VirtualKeyCode: virtual, Mods: mods,
		}}, true
	case ui.InputText:
		return []contracts.BrowserInputEvent{{Type: contracts.BrowserInputText, Text: event.Text}}, true
	case ui.InputCompose:
		return []contracts.BrowserInputEvent{{
			Type: contracts.BrowserInputCompose, Text: event.Text, Caret: event.Caret,
		}}, true
	case ui.InputZoom:
		x, y := toCSS(event.X, event.Y)
		return []contracts.BrowserInputEvent{{
			Type: contracts.BrowserInputZoom, X: x, Y: y, Scale: float64(event.Scale), Mods: mods,
		}}, true
	default:
		return nil, false
	}
}

// browserCSSPoint 把表面 DIP 坐标换算为 CSS 视口坐标。
func browserCSSPoint(x, y float32, geom browserSurfaceGeom) (float64, float64) {
	if geom.displayW <= 0 || geom.displayH <= 0 || geom.cssW <= 0 || geom.cssH <= 0 {
		return float64(x), float64(y)
	}
	return float64((x - geom.offsetX) * geom.cssW / geom.displayW),
		float64((y - geom.offsetY) * geom.cssH / geom.displayH)
}
