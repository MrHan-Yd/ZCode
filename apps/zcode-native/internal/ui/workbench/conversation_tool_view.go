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

// ND17 工具卡：收起态一行状态 + 工具名 + 主文本；展开态输入/输出/错误/进度。
// 显示限额只裁文本；状态、错误码与 truncated 事实始终保留。

func (v *View) conversationTool(c *ui.Context, palette theme.Palette, sessionID string, row contracts.ConversationRow) {
	key := fmt.Sprintf("tool:%d", row.RowID)
	open := v.expandedState(key, false)
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, conversationToolStatusLabel(row.ToolStatus)).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(toolStatusColor(row.ToolStatus)))
		ui.Text(c, row.ToolName).Bold().
			FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground))
		if primary := toolPrimaryText(row); primary != "" {
			ui.Text(c, primary).
				FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		}
		if duration := formatToolDuration(row); duration != "" {
			v.hint(c, palette, duration)
		}
		if row.Backgrounded {
			v.hint(c, palette, "后台")
			if row.WorkID != "" && v.deps.Layout != nil {
				if controls.Button(c, controls.ButtonOptions{
					Label: "后台输出", Name: "查看后台输出 " + row.WorkID,
					ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					v.openBackgroundBashTab(row.WorkID)
				}
			}
		}
		ui.Column(c).Fill()
		if controls.Button(c, controls.ButtonOptions{
			Label: toggleToolLabel(open), ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.setExpanded(key, !open)
		}
	})
	v.conversationToolWorkflowCard(c, palette, sessionID, row)
	if !open {
		if row.Error != nil {
			v.toolError(c, palette, row.Error)
		}
		return
	}
	ui.Column(c).FillWidth().Gap(float32(tokens.Space2)).
		Padding(float32(tokens.Space3)).
		Radius(float32(tokens.RadiusMD)).
		Background(palette.MustColor(tokens.ColorSurface)).
		Children(func() {
			v.toolInput(c, palette, row)
			v.toolOutput(c, palette, row)
			if row.Error != nil {
				v.toolError(c, palette, row.Error)
			}
			for _, display := range toolDisplays(row) {
				if detail := toolDisplayDetail(display); detail != "" {
					v.hint(c, palette, detail)
				}
			}
		})
}

func toggleToolLabel(open bool) string {
	if open {
		return "收起工具"
	}
	return "展开工具"
}

func (v *View) toolInput(c *ui.Context, palette theme.Palette, row contracts.ConversationRow) {
	input := strings.TrimSpace(row.InputText)
	if input == "" {
		input = compactJSON(row.Input, 1200)
	}
	if input == "" {
		return
	}
	v.hint(c, palette, "输入")
	ui.Scroll(c).MaxHeight(160).Children(func() {
		v.findHighlightedText(c, palette, input,
			float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize)), tokens.ColorForeground)
	})
}

func (v *View) toolOutput(c *ui.Context, palette theme.Palette, row contracts.ConversationRow) {
	if row.OutputPreview != nil {
		preview := row.OutputPreview.FullText
		if preview == "" {
			preview = row.OutputPreview.Text
		}
		window := truncateToolOutput(preview)
		v.hint(c, palette, fmt.Sprintf("输出预览 · %d 行 · %s",
			row.OutputPreview.TotalLines, formatByteSize(row.OutputPreview.TotalBytes)))
		v.toolOutputText(c, palette, window)
		if row.Output == nil {
			return
		}
	}
	if row.Output == nil {
		if row.Progress != nil {
			line := fmt.Sprintf("已接收 %s", formatByteSize(row.Progress.Bytes))
			if row.Progress.PreviewLine != "" {
				line += " · " + truncateRunes(row.Progress.PreviewLine, 120)
			}
			v.hint(c, palette, line)
		}
		return
	}
	window := truncateToolOutput(row.Output.Text)
	if window.Text != "" {
		v.hint(c, palette, "输出")
		v.toolOutputText(c, palette, window)
	}
	if row.Output.Truncated != nil {
		v.hint(c, palette, fmt.Sprintf("输出已截断（共 %s，完整内容另行读取）",
			formatByteSize(row.Output.Truncated.TotalBytes)))
	}
	if row.Progress != nil {
		line := fmt.Sprintf("已接收 %s", formatByteSize(row.Progress.Bytes))
		if row.Progress.PreviewLine != "" {
			line += " · " + truncateRunes(row.Progress.PreviewLine, 120)
		}
		v.hint(c, palette, line)
	}
}

func (v *View) toolOutputText(c *ui.Context, palette theme.Palette, window toolOutputWindow) {
	ui.Scroll(c).MaxHeight(240).Children(func() {
		v.findHighlightedText(c, palette, window.Text,
			float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize)), tokens.ColorForeground)
	})
	if window.Omitted > 0 || window.Truncated {
		detail := fmt.Sprintf("已省略 %d 行", window.Omitted)
		if window.Omitted == 0 {
			detail = "输出超过显示上限"
		}
		v.hint(c, palette, detail+"（未丢失执行事实）")
	}
}

func (v *View) toolError(c *ui.Context, palette theme.Palette, toolError *contracts.ToolError) {
	detail := toolError.Message
	if toolError.Code != "" {
		detail = toolError.Code + ": " + detail
	}
	ui.Text(c, "错误 · "+detail).
		FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
		TextColor(palette.MustColor(tokens.ColorDestructive))
}

func toolStatusColor(status string) tokens.ColorRole {
	switch status {
	case "success":
		return tokens.ColorSuccess
	case "error":
		return tokens.ColorDestructive
	case "inputStreaming", "pendingApproval", "running":
		return tokens.ColorWarning
	default:
		return tokens.ColorForegroundSubtle
	}
}

func toolDisplayDetail(display *contracts.ToolDisplay) string {
	if display == nil {
		return ""
	}
	switch display.Kind {
	case "file_diff":
		return fmt.Sprintf("变更 %s · +%d −%d", display.FilePath, display.Additions, display.Deletions)
	case "file_diffs":
		return fmt.Sprintf("变更 %d 个文件", len(display.Files))
	case "bash_output":
		detail := "Shell 输出"
		if display.Truncated {
			detail += "已截断"
		}
		if display.OutputPath != "" {
			detail += " · " + display.OutputPath
		}
		return detail
	case "task_output":
		return fmt.Sprintf("任务输出 · %s · %s", display.TaskStatus, display.RetrievalStatus)
	case "task_stop":
		return fmt.Sprintf("停止任务 #%s · %s", display.TaskID, display.Message)
	case "mcp_tool":
		detail := "MCP · " + display.ServerName + " / " + display.ToolName
		if display.UnavailableCode != "" {
			detail += " · 不可用 " + display.UnavailableCode
		}
		return detail
	case "node_repl_images":
		app := display.AppKey
		if display.AppDisplayName != "" {
			app = display.AppDisplayName
		}
		return "计算机操作 · " + app
	case "cua":
		detail := "Computer Use · " + display.Status
		if display.Error != "" {
			detail += " · " + display.Error
		}
		return detail
	case "local_agent_message":
		return "子代理消息 · " + display.Status
	case "respond_to_coordinator":
		return "协调者应答 · " + display.Status
	default:
		return "展示类型 " + display.Kind
	}
}
