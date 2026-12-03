package contracts

import (
	"fmt"
	"math"
)

// 人类输入事件（MyGo 窗口 → 内容引擎 → CDP）；坐标是 CSS 视口像素。
// 与 pointer/key 相关的字段只在对应事件里使用，其余保持零值。

// BrowserModifier 是 CDP 修饰键名称。
type BrowserModifier string

const (
	BrowserModifierAlt           BrowserModifier = "Alt"
	BrowserModifierControl       BrowserModifier = "Control"
	BrowserModifierMeta          BrowserModifier = "Meta"
	BrowserModifierShift         BrowserModifier = "Shift"
	BrowserModifierControlOrMeta BrowserModifier = "ControlOrMeta"
)

// BrowserInputEvent 是一条输入事件。
type BrowserInputEvent struct {
	Type           string            `json:"type"`
	X              float64           `json:"x,omitempty"`
	Y              float64           `json:"y,omitempty"`
	Button         int               `json:"button,omitempty"`
	Clicks         int               `json:"clicks,omitempty"`
	Mods           []BrowserModifier `json:"mods,omitempty"`
	Pointer        string            `json:"pointer,omitempty"`
	Canceled       bool              `json:"canceled,omitempty"`
	DX             float64           `json:"dx,omitempty"`
	DY             float64           `json:"dy,omitempty"`
	Precise        bool              `json:"precise,omitempty"`
	Key            string            `json:"key,omitempty"`
	Code           string            `json:"code,omitempty"`
	VirtualKeyCode int               `json:"virtualKeyCode,omitempty"`
	Text           string            `json:"text,omitempty"`
	Caret          int               `json:"caret,omitempty"`
	Scale          float64           `json:"scale,omitempty"`
}

// 输入事件类型。
const (
	BrowserInputPointerDown = "pointerDown"
	BrowserInputPointerUp   = "pointerUp"
	BrowserInputPointerMove = "pointerMove"
	BrowserInputScroll      = "scroll"
	BrowserInputKeyDown     = "keyDown"
	BrowserInputKeyUp       = "keyUp"
	BrowserInputText        = "text"
	BrowserInputCompose     = "compose"
	BrowserInputZoom        = "zoom"
)

// Validate 按事件类型校验必要字段与数值范围。
func (e BrowserInputEvent) Validate() error {
	finite := func(name string, value float64) error {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("浏览器输入 %s 不是有限数值", name)
		}
		return nil
	}
	switch e.Type {
	case BrowserInputPointerDown, BrowserInputPointerUp, BrowserInputPointerMove:
		if err := finite("x", e.X); err != nil {
			return err
		}
		if err := finite("y", e.Y); err != nil {
			return err
		}
		if e.Button < 0 || e.Button > 2 {
			return fmt.Errorf("浏览器输入按钮无效")
		}
		if e.Clicks < 0 || e.Clicks > 3 {
			return fmt.Errorf("浏览器输入点击次数无效")
		}
	case BrowserInputScroll:
		if err := finite("x", e.X); err != nil {
			return err
		}
		if err := finite("y", e.Y); err != nil {
			return err
		}
		if err := finite("dx", e.DX); err != nil {
			return err
		}
		if err := finite("dy", e.DY); err != nil {
			return err
		}
	case BrowserInputKeyDown, BrowserInputKeyUp:
		if e.Key == "" && e.Code == "" {
			return fmt.Errorf("浏览器按键事件缺少 key/code")
		}
	case BrowserInputText:
		if e.Text == "" {
			return fmt.Errorf("浏览器文本事件为空")
		}
	case BrowserInputCompose:
		if e.Caret < 0 {
			return fmt.Errorf("浏览器组合输入光标无效")
		}
	case BrowserInputZoom:
		if err := finite("scale", e.Scale); err != nil {
			return err
		}
		if e.Scale <= 0 || e.Scale > 8 {
			return fmt.Errorf("浏览器缩放倍率无效")
		}
	case "":
		return fmt.Errorf("浏览器输入事件缺少类型")
	default:
		return fmt.Errorf("未知浏览器输入事件 %q", e.Type)
	}
	for _, mod := range e.Mods {
		switch mod {
		case BrowserModifierAlt, BrowserModifierControl, BrowserModifierMeta, BrowserModifierShift, BrowserModifierControlOrMeta:
		default:
			return fmt.Errorf("未知浏览器修饰键 %q", mod)
		}
	}
	return nil
}

// ValidateBrowserInputs 校验整批事件并限制批次大小。
func ValidateBrowserInputs(events []BrowserInputEvent) error {
	if len(events) == 0 {
		return nil
	}
	if len(events) > 256 {
		return fmt.Errorf("浏览器输入批次超过上限")
	}
	for _, event := range events {
		if err := event.Validate(); err != nil {
			return err
		}
	}
	return nil
}
