// Package tokens 把 DESIGN.md 的设计规范映射为原生可用的常量与换算。
//
// 只依赖标准库，不依赖具体控件或渲染实现，便于测试与跨层复用。
package tokens

// UIFontRole 是 text-ui-* 语义字号的稳定角色，按内容角色选择而非视觉偏好。
type UIFontRole int

const (
	// UIFontXL 对应 text-ui-xl，用于一级阅读标题（Markdown h1）。
	UIFontXL UIFontRole = iota
	// UIFontLG 对应 text-ui-lg，用于二级阅读标题（Markdown h2）。
	UIFontLG
	// UIFontBase 对应 text-ui-base，默认正文与常见控件。
	UIFontBase
	// UIFontCaption 对应 text-ui-caption，正文下一级的紧凑说明。
	UIFontCaption
	// UIFontSM 对应 text-ui-sm，次级说明、Tooltip 文案、行内代码。
	UIFontSM
	// UIFontXS 对应 text-ui-xs，快捷键、徽标、计数器等弱元数据。
	UIFontXS
	// UIFont2XS 对应 text-ui-2xs，仅限工作流时间轴的轴刻度等家具信息。
	UIFont2XS
)

const (
	// DefaultUIFontSize 是 --ui-font-size 的默认值（14px）。
	DefaultUIFontSize = 14.0
	// MobileInputSafeFontSize 是 text-mobile-input-safe 的固定值，防止 iOS 聚焦缩放。
	MobileInputSafeFontSize = 16.0
	// CodeDefaultFontSize 是代码块默认字号，独立于 UI 字号设置。
	CodeDefaultFontSize = 14.0
)

// Name 返回该角色对应的 CSS 命名，用于文档与测试核对。
func (r UIFontRole) Name() string {
	switch r {
	case UIFontXL:
		return "text-ui-xl"
	case UIFontLG:
		return "text-ui-lg"
	case UIFontBase:
		return "text-ui-base"
	case UIFontCaption:
		return "text-ui-caption"
	case UIFontSM:
		return "text-ui-sm"
	case UIFontXS:
		return "text-ui-xs"
	case UIFont2XS:
		return "text-ui-2xs"
	default:
		return ""
	}
}

// Delta 返回相对 --ui-font-size 的像素偏移。
func (r UIFontRole) Delta() float64 {
	switch r {
	case UIFontXL:
		return 4
	case UIFontLG:
		return 2
	case UIFontBase:
		return 0
	case UIFontCaption:
		return -1
	case UIFontSM:
		return -2
	case UIFontXS:
		return -4
	case UIFont2XS:
		return -5
	default:
		return 0
	}
}

// UIFontSize 按角色与当前 UI 字号返回实际像素字号。
func UIFontSize(role UIFontRole, baseUI float64) float64 {
	return baseUI + role.Delta()
}

// AllUIFontRoles 返回全部角色，便于遍历校验。
func AllUIFontRoles() []UIFontRole {
	return []UIFontRole{UIFontXL, UIFontLG, UIFontBase, UIFontCaption, UIFontSM, UIFontXS, UIFont2XS}
}
