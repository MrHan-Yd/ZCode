package tokens

// 间距遵循 4px 节奏。
const (
	SpaceUnit = 4.0
	Space1    = 4.0
	Space2    = 8.0
	Space3    = 12.0
	Space4    = 16.0
	Space5    = 20.0
	Space6    = 24.0
)

// 圆角按可见圆角容器的嵌套层级选择，而不是按组件重要度。
const (
	RadiusNone = 0.0
	RadiusSM   = 4.0
	RadiusMD   = 6.0
	RadiusLG   = 8.0
	RadiusXL   = 12.0
	Radius2XL  = 16.0
	RadiusFull = 9999.0
)

// 常用控件高度对应 h-6 / h-7 / h-8 / h-9。
const (
	ControlHeight6 = 24.0
	ControlHeight7 = 28.0
	ControlHeight8 = 32.0
	ControlHeight9 = 36.0
)

// 图标基准尺寸对应 size-3 / 3.5 / 4 / 5 / 6。
const (
	IconSize3  = 12.0
	IconSize35 = 14.0
	IconSize4  = 16.0
	IconSize5  = 20.0
	IconSize6  = 24.0
)

// ControlRadiusForParent 按最近圆角父容器返回基础控件圆角：
// 无父容器或 rounded-xl 及以上用 lg，lg 用 md，md/sm 用 sm。
func ControlRadiusForParent(parent float64) float64 {
	switch {
	case parent == RadiusNone || parent >= RadiusXL:
		return RadiusLG
	case parent == RadiusLG:
		return RadiusMD
	default:
		return RadiusSM
	}
}

// SpacingSteps 返回批准的间距档位，避免引入任意值。
func SpacingSteps() []float64 {
	return []float64{Space1, Space2, Space3, Space4, Space5, Space6}
}

// ControlHeights 返回批准的控件高度档位。
func ControlHeights() []float64 {
	return []float64{ControlHeight6, ControlHeight7, ControlHeight8, ControlHeight9}
}

// IconSizes 返回批准的图标尺寸档位。
func IconSizes() []float64 {
	return []float64{IconSize3, IconSize35, IconSize4, IconSize5, IconSize6}
}
