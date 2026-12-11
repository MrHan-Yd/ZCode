package workbench

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND35 capability 设置共用的目标解析与纯展示工具。

// capabilityTarget 解析当前分区使用的 workspace 目标。
// 用户级分区在没有打开工作区时仍然可用，使用空 workspacePath。
func (v *View) capabilityTarget(userOnly bool) (contracts.CapabilityTarget, bool) {
	scope, ok := v.activePaneScope()
	if ok {
		return contracts.CapabilityTarget{
			WorkspacePath:     scope.WorkspacePath,
			WorkspaceIdentity: scope.WorkspaceIdentity,
			UserScope:         userOnly,
		}, true
	}
	if userOnly {
		return contracts.CapabilityTarget{UserScope: true}, true
	}
	return contracts.CapabilityTarget{}, false
}

// capabilityWorkspaceRequired 在工作区级分区没有打开工作区时显示提示。
func (v *View) capabilityWorkspaceRequired(c *ui.Context, p theme.Palette) bool {
	if _, ok := v.activePaneScope(); ok {
		return false
	}
	v.settingsLabel(c, p, v.settingsText(
		"打开工作区后可管理该分区。",
		"Open a workspace to manage this section."), tokens.UIFontBase)
	return true
}

func (v *View) capabilityErrors(c *ui.Context, p theme.Palette, messages ...string) {
	for _, message := range messages {
		if strings.TrimSpace(message) == "" {
			continue
		}
		ui.Text(c, message).FontSize(float32(v.uiFontSize(tokens.UIFontSM))).TextColor(p.MustColor(tokens.ColorDestructive))
	}
}

func (v *View) capabilityNotice(c *ui.Context, p theme.Palette, message string) {
	if strings.TrimSpace(message) == "" {
		return
	}
	v.settingsLabel(c, p, message, tokens.UIFontSM)
}

func (v *View) capabilitySectionHeader(
	c *ui.Context,
	p theme.Palette,
	title, description string,
	busy bool,
	refresh func(),
	extras func(),
) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Column(c).Fill().Gap(float32(tokens.Space1)).Children(func() {
			v.settingsLabel(c, p, title, tokens.UIFontBase)
			if description != "" {
				v.settingsLabel(c, p, description, tokens.UIFontSM)
			}
		})
		if v.settingsButton(c, p, v.settingsText("刷新", "Refresh"), "", busy) && refresh != nil {
			refresh()
		}
		if extras != nil {
			extras()
		}
	})
}

func (v *View) capabilityCard(c *ui.Context, p theme.Palette, build func()) {
	ui.Column(c).FillWidth().Padding(float32(tokens.Space3)).Gap(float32(tokens.Space1)).
		Radius(float32(tokens.RadiusLG)).Background(p.MustColor(tokens.ColorCard)).Children(build)
}

func (v *View) capabilityDialog(c *ui.Context, p theme.Palette, build func()) {
	ui.Column(c).FillWidth().Padding(float32(tokens.Space4)).Gap(float32(tokens.Space2)).
		Radius(float32(tokens.RadiusXL)).Background(p.MustColor(tokens.ColorCard)).Children(build)
}

func capabilitySplitList(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '\n' })
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			values = append(values, trimmed)
		}
	}
	return values
}

func capabilityJoinList(values []string) string {
	return strings.Join(values, ", ")
}

func capabilityParseInt(raw string, label string) (*int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return nil, fmt.Errorf("%s 必须是非负整数", label)
	}
	return &value, nil
}

func capabilityParseBool(raw string, label string) (*bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return nil, nil
	case "true", "1", "yes", "on":
		value := true
		return &value, nil
	case "false", "0", "no", "off":
		value := false
		return &value, nil
	default:
		return nil, fmt.Errorf("%s 必须是 true/false", label)
	}
}

func capabilityBoolText(value *bool) string {
	if value == nil {
		return ""
	}
	if *value {
		return "true"
	}
	return "false"
}

func capabilityBoolValue(value bool) *bool { return &value }

// capabilityStatusLabel 把状态枚举翻译成中文。
func capabilityStatusLabel(status string) string {
	switch status {
	case "connected":
		return "已连接"
	case "disconnected":
		return "未连接"
	case "error":
		return "错误"
	case "connecting":
		return "连接中"
	default:
		return "未知"
	}
}
