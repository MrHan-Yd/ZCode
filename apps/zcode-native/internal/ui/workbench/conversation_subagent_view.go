package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND20 时间线子代理行：状态、查看 child 与停止。
// 从 conversation_view.go 抽出以保持单文件规模。

func (v *View) conversationSubagent(c *ui.Context, palette theme.Palette, parentSessionID string, row contracts.ConversationRow) {
	key := fmt.Sprintf("agent:%d", row.RowID)
	open := v.expandedState(key, false)
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, "子代理 · "+row.SubagentType).Bold().
			FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground))
		ui.Text(c, conversationSubagentStatusLabel(row.SubagentStatus)).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(subagentStatusColor(row.SubagentStatus)))
		if row.Backgrounded {
			v.hint(c, palette, "后台")
		}
		ui.Column(c).Fill()
		if row.ChildSessionID != "" {
			if controls.Button(c, controls.ButtonOptions{
				Label: "查看", Name: "查看子会话", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.openSubagentTab(parentSessionID, row.ChildSessionID, row.SubagentType, "")
			}
			if workID := v.runningSubagentWorkID(parentSessionID, row.ChildSessionID); workID != "" {
				if controls.Button(c, controls.ButtonOptions{
					Label: "停止", Name: "停止子代理", ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					v.cancelSubagent(parentSessionID, workID)
				}
			}
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: toggleSubagentLabel(open), ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.setExpanded(key, !open)
		}
	})
	if row.SummaryText != "" {
		v.hint(c, palette, truncateRunes(firstMeaningfulLine(row.SummaryText), 200))
	}
	if open {
		if row.SummaryText != "" {
			v.messageText(c, palette, row.SummaryText)
		}
		if row.ChildSessionID != "" {
			v.hint(c, palette, "子会话 "+row.ChildSessionID)
		}
	}
}

// runningSubagentWorkID 只按唯一 childSessionId 匹配运行中投影；缺失时不猜。
func (v *View) runningSubagentWorkID(parentSessionID, childSessionID string) string {
	if v.deps.Commands == nil || strings.TrimSpace(childSessionID) == "" {
		return ""
	}
	subagents := v.deps.Commands.Subagents(parentSessionID)
	if subagents == nil {
		return ""
	}
	workID := ""
	for _, running := range subagents.Running {
		if running.ChildSessionID != childSessionID {
			continue
		}
		if workID != "" {
			return ""
		}
		workID = running.CancelWorkID()
	}
	return workID
}

func toggleSubagentLabel(open bool) string {
	if open {
		return "收起子代理"
	}
	return "展开子代理"
}

func subagentStatusColor(status string) tokens.ColorRole {
	switch status {
	case "success":
		return tokens.ColorSuccess
	case "failed":
		return tokens.ColorDestructive
	case "running":
		return tokens.ColorWarning
	default:
		return tokens.ColorForegroundSubtle
	}
}
