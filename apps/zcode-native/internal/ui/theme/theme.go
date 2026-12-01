// Package theme 把 ZCode 语义颜色角色解析为 MyGo 颜色，供原生控件使用。
//
// 色值取自 packages/ui/src/styles.css 的 Zai Light / Zai Dark 主题。
package theme

import (
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/ui/tokens"
)

// Mode 是主题明暗模式。
type Mode int

const (
	// ModeLight 是 Zai Light 主题。
	ModeLight Mode = iota
	// ModeDark 是 Zai Dark 主题。
	ModeDark
)

// Palette 是某个主题模式下语义颜色角色到具体颜色的映射。
type Palette struct {
	mode   Mode
	colors map[tokens.ColorRole]ui.Color
}

// Mode 返回主题模式。
func (p Palette) Mode() Mode { return p.mode }

// Color 返回角色对应的颜色；缺失时返回 ok=false。
func (p Palette) Color(role tokens.ColorRole) (ui.Color, bool) {
	c, ok := p.colors[role]
	return c, ok
}

// MustColor 返回角色颜色，缺失时返回零值颜色。主题构造保证所有角色存在。
func (p Palette) MustColor(role tokens.ColorRole) ui.Color { return p.colors[role] }

// Adapt 返回跟随桌面偏好的色板。高对比时把边框与次级文字向主前景加强，
// 与 MyGo 默认主题在 HighContrast 下的处理一致；焦点环由 MyGo 主题置为不透明。
func (p Palette) Adapt(highContrast bool) Palette {
	if !highContrast {
		return p
	}
	foreground, ok := p.colors[tokens.ColorForeground]
	if !ok {
		return p
	}
	colors := make(map[tokens.ColorRole]ui.Color, len(p.colors))
	for role, color := range p.colors {
		colors[role] = color
	}
	for _, role := range []tokens.ColorRole{
		tokens.ColorBorder,
		tokens.ColorBorderHover,
		tokens.ColorCardBorder,
		tokens.ColorPopoverBorder,
		tokens.ColorInputBorder,
		tokens.ColorInputBorderHover,
		tokens.ColorInputBorderFocused,
	} {
		if c, ok := colors[role]; ok {
			colors[role] = c.Mix(foreground, 0.45)
		}
	}
	for _, role := range []tokens.ColorRole{
		tokens.ColorForegroundSubtle,
		tokens.ColorForegroundSubtlest,
	} {
		if c, ok := colors[role]; ok {
			colors[role] = c.Mix(foreground, 0.4)
		}
	}
	return Palette{mode: p.mode, colors: colors}
}

func rgba(r, g, b uint8, a float32) ui.Color { return ui.RGBA(r, g, b, a) }

// ZaiLight 返回 Zai Light 主题色板。
func ZaiLight() Palette {
	return Palette{mode: ModeLight, colors: map[tokens.ColorRole]ui.Color{
		tokens.ColorBackground:              ui.Hex("#f8f8f8"),
		tokens.ColorBackgroundAlt:           rgba(248, 248, 248, 0.7),
		tokens.ColorBrand:                   ui.Hex("#000000"),
		tokens.ColorAccent:                  ui.Hex("#ebf4ff"),
		tokens.ColorHeader:                  ui.Hex("#ffffff"),
		tokens.ColorPanel:                   ui.Hex("#ffffff"),
		tokens.ColorSidebar:                 ui.Hex("#f0f0f0"),
		tokens.ColorSurface:                 rgba(13, 13, 13, 0.03),
		tokens.ColorSurfaceHover:            rgba(13, 13, 13, 0.05),
		tokens.ColorCard:                    ui.Hex("#ffffff"),
		tokens.ColorCardSelected:            ui.Hex("#ffffff"),
		tokens.ColorCardBorder:              rgba(13, 13, 13, 0.1),
		tokens.ColorPopover:                 ui.Hex("#ffffff"),
		tokens.ColorPopoverBorder:           rgba(13, 13, 13, 0.1),
		tokens.ColorMenu:                    ui.Hex("#ffffff"),
		tokens.ColorMenuHover:               ui.Hex("#f0f0f0"),
		tokens.ColorInput:                   ui.Hex("#ffffff"),
		tokens.ColorInputBorder:             rgba(13, 13, 13, 0.1),
		tokens.ColorInputBorderHover:        rgba(13, 13, 13, 0.15),
		tokens.ColorInputBorderFocused:      rgba(13, 13, 13, 0.15),
		tokens.ColorBorder:                  rgba(13, 13, 13, 0.1),
		tokens.ColorBorderHover:             rgba(13, 13, 13, 0.15),
		tokens.ColorForeground:              ui.Hex("#262626"),
		tokens.ColorForegroundSubtle:        rgba(38, 38, 38, 0.6),
		tokens.ColorForegroundSubtlest:      rgba(38, 38, 38, 0.4),
		tokens.ColorForegroundInverse:       ui.Hex("#ffffff"),
		tokens.ColorHover:                   rgba(13, 13, 13, 0.05),
		tokens.ColorSelected:                rgba(13, 13, 13, 0.05),
		tokens.ColorPrimary:                 ui.Hex("#000000"),
		tokens.ColorPrimaryForeground:       ui.Hex("#ffffff"),
		tokens.ColorSecondary:               ui.Hex("#e6e6e6"),
		tokens.ColorSuccess:                 ui.Hex("#1e8a3e"),
		tokens.ColorSuccessForeground:       ui.Hex("#ffffff"),
		tokens.ColorWarning:                 ui.Hex("#e07b00"),
		tokens.ColorWarningForeground:       ui.Hex("#ffffff"),
		tokens.ColorDestructive:             ui.Hex("#e03131"),
		tokens.ColorDestructiveForeground:   ui.Hex("#ffffff"),
		tokens.ColorDiffAdded:               ui.Hex("#1e8a3e"),
		tokens.ColorDiffAddedForeground:     ui.Hex("#ffffff"),
		tokens.ColorDiffRemoved:             ui.Hex("#e03131"),
		tokens.ColorDiffRemovedForeground:   ui.Hex("#ffffff"),
		tokens.ColorToast:                   ui.Hex("#ffffff"),
		tokens.ColorTooltip:                 ui.Hex("#f0f0f0"),
		tokens.ColorTooltipForeground:       ui.Hex("#0d0d0d"),
		tokens.ColorTooltipTag:              ui.Hex("#e6e6e6"),
		tokens.ColorTooltipTagForeground:    ui.Hex("#5c5c5c"),
		tokens.ColorTag:                     ui.Hex("#e6e6e6"),
		tokens.ColorFindHighlight:           ui.Hex("#fff4eb"),
		tokens.ColorFindHighlightActive:     ui.Hex("#ffb26b"),
		tokens.ColorWorkflowRule:            rgba(13, 13, 13, 0.055),
		tokens.ColorWorkflowTrace:           rgba(13, 13, 13, 0.3),
		tokens.ColorWorkflowTraceStrong:     rgba(13, 13, 13, 0.55),
		tokens.ColorInteractiveConfirmation: ui.Hex("#eaf7ee"),
	}}
}

// ZaiDark 返回 Zai Dark 主题色板。
func ZaiDark() Palette {
	return Palette{mode: ModeDark, colors: map[tokens.ColorRole]ui.Color{
		tokens.ColorBackground:              ui.Hex("#161616"),
		tokens.ColorBackgroundAlt:           rgba(43, 43, 43, 0.6),
		tokens.ColorBrand:                   ui.Hex("#ffffff"),
		tokens.ColorAccent:                  ui.Hex("#001d3d"),
		tokens.ColorHeader:                  ui.Hex("#202020"),
		tokens.ColorPanel:                   ui.Hex("#202020"),
		tokens.ColorSidebar:                 ui.Hex("#161616"),
		tokens.ColorSurface:                 rgba(255, 255, 255, 0.05),
		tokens.ColorSurfaceHover:            rgba(255, 255, 255, 0.1),
		tokens.ColorCard:                    ui.Hex("#2b2b2b"),
		tokens.ColorCardSelected:            ui.Hex("#2b2b2b"),
		tokens.ColorCardBorder:              rgba(255, 255, 255, 0.1),
		tokens.ColorPopover:                 ui.Hex("#2b2b2b"),
		tokens.ColorPopoverBorder:           rgba(255, 255, 255, 0.1),
		tokens.ColorMenu:                    ui.Hex("#2b2b2b"),
		tokens.ColorMenuHover:               ui.Hex("#363636"),
		tokens.ColorInput:                   ui.Hex("#2b2b2b"),
		tokens.ColorInputBorder:             rgba(255, 255, 255, 0.1),
		tokens.ColorInputBorderHover:        rgba(255, 255, 255, 0.15),
		tokens.ColorInputBorderFocused:      rgba(255, 255, 255, 0.15),
		tokens.ColorBorder:                  rgba(255, 255, 255, 0.1),
		tokens.ColorBorderHover:             rgba(255, 255, 255, 0.15),
		tokens.ColorForeground:              ui.Hex("#d4d4d4"),
		tokens.ColorForegroundSubtle:        rgba(212, 212, 212, 0.6),
		tokens.ColorForegroundSubtlest:      rgba(212, 212, 212, 0.3),
		tokens.ColorForegroundInverse:       ui.Hex("#000000"),
		tokens.ColorHover:                   rgba(255, 255, 255, 0.05),
		tokens.ColorSelected:                rgba(255, 255, 255, 0.1),
		tokens.ColorPrimary:                 ui.Hex("#ffffff"),
		tokens.ColorPrimaryForeground:       ui.Hex("#000000"),
		tokens.ColorSecondary:               ui.Hex("#363636"),
		tokens.ColorSuccess:                 ui.Hex("#46bf72"),
		tokens.ColorSuccessForeground:       ui.Hex("#000000"),
		tokens.ColorWarning:                 ui.Hex("#ff8a30"),
		tokens.ColorWarningForeground:       ui.Hex("#000000"),
		tokens.ColorDestructive:             ui.Hex("#ff5c5c"),
		tokens.ColorDestructiveForeground:   ui.Hex("#ffffff"),
		tokens.ColorDiffAdded:               ui.Hex("#46bf72"),
		tokens.ColorDiffAddedForeground:     ui.Hex("#000000"),
		tokens.ColorDiffRemoved:             ui.Hex("#ff5c5c"),
		tokens.ColorDiffRemovedForeground:   ui.Hex("#000000"),
		tokens.ColorToast:                   ui.Hex("#2b2b2b"),
		tokens.ColorTooltip:                 ui.Hex("#2b2b2b"),
		tokens.ColorTooltipForeground:       ui.Hex("#f8f8f8"),
		tokens.ColorTooltipTag:              ui.Hex("#363636"),
		tokens.ColorTooltipTagForeground:    ui.Hex("#adadad"),
		tokens.ColorTag:                     ui.Hex("#363636"),
		tokens.ColorFindHighlight:           ui.Hex("#542500"),
		tokens.ColorFindHighlightActive:     ui.Hex("#ff8a30"),
		tokens.ColorWorkflowRule:            rgba(255, 255, 255, 0.065),
		tokens.ColorWorkflowTrace:           rgba(255, 255, 255, 0.35),
		tokens.ColorWorkflowTraceStrong:     rgba(255, 255, 255, 0.6),
		tokens.ColorInteractiveConfirmation: rgba(70, 191, 114, 0.16),
	}}
}
