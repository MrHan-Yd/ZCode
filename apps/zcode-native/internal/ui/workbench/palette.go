package workbench

import (
	"github.com/egoist/mygo"

	"zcode-native/internal/ui/theme"
)

// currentPalette 按系统主题选择 Zai 色板；测试通过 Deps.Palette 覆盖。
func currentPalette() theme.Palette {
	if mygo.Theme.IsDark() {
		return theme.ZaiDark()
	}
	return theme.ZaiLight()
}
