package workbench

import (
	"strings"

	myterminal "github.com/egoist/mygo/plugins/terminal"
	"zcode-native/internal/contracts"
)

func (v *View) terminalFont(profile contracts.TerminalSessionProfile) myterminal.Font {
	font := terminalFont(profile)
	if v.deps.Settings != nil {
		snapshot := v.deps.Settings.Snapshot()
		if snapshot.Loaded {
			if family := strings.TrimSpace(snapshot.Settings.TerminalFontFamily); family != "" {
				font.Family = family
			}
		}
	}
	return font
}
func (v *View) syncTerminalFont(entry *terminalRuntime, profile contracts.TerminalSessionProfile) {
	font := v.terminalFont(profile)
	if entry.font.Family == font.Family && entry.font.Size == font.Size {
		return
	}
	// 每帧 SetFont 会重置终端自身缩放；只在已保存的字体投影改变时应用。
	entry.term.SetFont(font)
	entry.font = font
}
