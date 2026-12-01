package tokens

// ColorRole 是语义颜色 token 的稳定标识，对应 DESIGN.md 的 CSS 变量。
// 原生控件只引用角色，具体色值由主题适配层解析，不在控件里写死。
type ColorRole string

const (
	ColorBackground              ColorRole = "color-background"
	ColorBackgroundAlt           ColorRole = "color-background-alt"
	ColorBrand                   ColorRole = "color-brand"
	ColorAccent                  ColorRole = "color-accent"
	ColorHeader                  ColorRole = "color-header"
	ColorPanel                   ColorRole = "color-panel"
	ColorSidebar                 ColorRole = "color-sidebar"
	ColorSurface                 ColorRole = "color-surface"
	ColorSurfaceHover            ColorRole = "color-surface-hover"
	ColorCard                    ColorRole = "color-card"
	ColorCardSelected            ColorRole = "color-card-selected"
	ColorCardBorder              ColorRole = "color-card-border"
	ColorPopover                 ColorRole = "color-popover"
	ColorPopoverBorder           ColorRole = "color-popover-border"
	ColorMenu                    ColorRole = "color-menu"
	ColorMenuHover               ColorRole = "color-menu-hover"
	ColorInput                   ColorRole = "color-input"
	ColorInputBorder             ColorRole = "color-input-border"
	ColorInputBorderHover        ColorRole = "color-input-border-hover"
	ColorInputBorderFocused      ColorRole = "color-input-border-focused"
	ColorBorder                  ColorRole = "color-border"
	ColorBorderHover             ColorRole = "color-border-hover"
	ColorForeground              ColorRole = "color-foreground"
	ColorForegroundSubtle        ColorRole = "color-foreground-subtle"
	ColorForegroundSubtlest      ColorRole = "color-foreground-subtlest"
	ColorForegroundInverse       ColorRole = "color-foreground-inverse"
	ColorHover                   ColorRole = "color-hover"
	ColorSelected                ColorRole = "color-selected"
	ColorPrimary                 ColorRole = "color-primary"
	ColorPrimaryForeground       ColorRole = "color-primary-foreground"
	ColorSecondary               ColorRole = "color-secondary"
	ColorSuccess                 ColorRole = "color-success"
	ColorSuccessForeground       ColorRole = "color-success-foreground"
	ColorWarning                 ColorRole = "color-warning"
	ColorWarningForeground       ColorRole = "color-warning-foreground"
	ColorDestructive             ColorRole = "color-destructive"
	ColorDestructiveForeground   ColorRole = "color-destructive-foreground"
	ColorDiffAdded               ColorRole = "color-diff-added"
	ColorDiffAddedForeground     ColorRole = "color-diff-added-foreground"
	ColorDiffRemoved             ColorRole = "color-diff-removed"
	ColorDiffRemovedForeground   ColorRole = "color-diff-removed-foreground"
	ColorToast                   ColorRole = "color-toast"
	ColorTooltip                 ColorRole = "color-tooltip"
	ColorTooltipForeground       ColorRole = "color-tooltip-foreground"
	ColorTooltipTag              ColorRole = "color-tooltip-tag"
	ColorTooltipTagForeground    ColorRole = "color-tooltip-tag-foreground"
	ColorTag                     ColorRole = "color-tag"
	ColorFindHighlight           ColorRole = "color-find-highlight"
	ColorFindHighlightActive     ColorRole = "color-find-highlight-active"
	ColorWorkflowRule            ColorRole = "color-workflow-rule"
	ColorWorkflowTrace           ColorRole = "color-workflow-trace"
	ColorWorkflowTraceStrong     ColorRole = "color-workflow-trace-strong"
	ColorInteractiveConfirmation ColorRole = "color-interaction-confirmation-surface"
)

// CSSVar 返回该角色对应的 CSS 变量名（含 -- 前缀）。
func (r ColorRole) CSSVar() string {
	return "--" + string(r)
}

// AllColorRoles 返回全部语义颜色角色，便于主题适配层逐项解析与测试。
func AllColorRoles() []ColorRole {
	return []ColorRole{
		ColorBackground, ColorBackgroundAlt, ColorBrand, ColorAccent,
		ColorHeader, ColorPanel, ColorSidebar,
		ColorSurface, ColorSurfaceHover,
		ColorCard, ColorCardSelected, ColorCardBorder,
		ColorPopover, ColorPopoverBorder, ColorMenu, ColorMenuHover,
		ColorInput, ColorInputBorder, ColorInputBorderHover, ColorInputBorderFocused,
		ColorBorder, ColorBorderHover,
		ColorForeground, ColorForegroundSubtle, ColorForegroundSubtlest, ColorForegroundInverse,
		ColorHover, ColorSelected,
		ColorPrimary, ColorPrimaryForeground, ColorSecondary,
		ColorSuccess, ColorSuccessForeground, ColorWarning, ColorWarningForeground,
		ColorDestructive, ColorDestructiveForeground,
		ColorDiffAdded, ColorDiffAddedForeground, ColorDiffRemoved, ColorDiffRemovedForeground,
		ColorToast, ColorTooltip, ColorTooltipForeground, ColorTooltipTag, ColorTooltipTagForeground,
		ColorTag, ColorFindHighlight, ColorFindHighlightActive,
		ColorWorkflowRule, ColorWorkflowTrace, ColorWorkflowTraceStrong,
		ColorInteractiveConfirmation,
	}
}
