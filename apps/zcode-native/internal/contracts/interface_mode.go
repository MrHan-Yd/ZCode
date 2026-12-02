package contracts

import "strings"

// InterfaceMode 是全局展示维度（Office/Coding），与 permission/submission mode
// 是不同维度。它不进入 sendText/createSession 任何 payload。
type InterfaceMode string

const (
	InterfaceModeCoding InterfaceMode = "coding"
	InterfaceModeOffice InterfaceMode = "office"
)

// NormalizeInterfaceMode 把未知值归一为 coding。
func NormalizeInterfaceMode(value string) InterfaceMode {
	if strings.EqualFold(strings.TrimSpace(value), string(InterfaceModeOffice)) {
		return InterfaceModeOffice
	}
	return InterfaceModeCoding
}

// IsOffice 判断是否办公模式。
func (m InterfaceMode) IsOffice() bool { return m == InterfaceModeOffice }
