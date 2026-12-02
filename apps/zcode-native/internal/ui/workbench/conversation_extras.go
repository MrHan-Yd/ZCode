package workbench

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func (v *View) conversationMarker(c *ui.Context, palette theme.Palette, row contracts.ConversationRow) {
	if row.Marker == nil {
		return
	}
	color := tokens.ColorForegroundSubtle
	if row.Marker.Type == "retryNotice" || row.Marker.Status == "failed" {
		color = tokens.ColorWarning
	}
	ui.Text(c, conversationMarkerLabel(row.Marker)).
		FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
		TextColor(palette.MustColor(color))
}

func (v *View) conversationHook(c *ui.Context, palette theme.Palette, row contracts.ConversationRow) {
	label := fmt.Sprintf("Hook · %s · %d 条 · %s", row.HookEventName, row.HookCount, hookStateLabel(row.HookState))
	ui.Text(c, label).
		FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
		TextColor(palette.MustColor(tokens.ColorForegroundSubtlest))
	shown := 0
	for _, execution := range row.HookExecutions {
		if shown == 3 {
			v.hint(c, palette, fmt.Sprintf("… 其余 %d 条 Hook 执行", len(row.HookExecutions)-shown))
			break
		}
		detail := " · " + execution.DisplayName
		if execution.DidExecute {
			detail += " · " + execution.State
		} else {
			detail += " · 未执行"
		}
		if execution.BlockReason != "" {
			detail += " · " + execution.BlockReason
		}
		v.hint(c, palette, detail)
		shown++
	}
}

func hookStateLabel(state string) string {
	switch state {
	case "running":
		return "运行中"
	case "completed":
		return "完成"
	case "failed":
		return "失败"
	default:
		return state
	}
}

func (v *View) conversationArtifact(c *ui.Context, palette theme.Palette, row contracts.ConversationRow) {
	if row.Artifact == nil {
		return
	}
	label := fmt.Sprintf("产物 · %s · %s · %s",
		row.Artifact.DisplayName, row.Artifact.Type, formatByteSize(row.Artifact.SizeBytes))
	ui.Text(c, label).
		FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
		TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
}

func (v *View) conversationFileSummary(c *ui.Context, palette theme.Palette, turn conversationTurn) {
	if turn.Summary == nil && len(turn.Files) == 0 {
		return
	}
	files, additions, deletions, reverted := 0, 0, 0, false
	if turn.Summary != nil {
		files, additions, deletions = turn.Summary.Files, turn.Summary.Additions, turn.Summary.Deletions
		reverted = turn.Summary.State == "reverted"
	} else {
		files = len(turn.Files)
		for _, file := range turn.Files {
			additions += file.Additions
			deletions += file.Deletions
		}
	}
	label := fmt.Sprintf("%d 个文件已更改 · +%d −%d", files, additions, deletions)
	if reverted {
		label += " · 已回滚"
	}
	key := "files:" + turn.TurnID
	open := v.expandedState(key, false)
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, label).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		ui.Column(c).Fill()
		if len(turn.Files) > 0 {
			toggle := "查看文件变更"
			if open {
				toggle = "收起文件变更"
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: toggle, ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.setExpanded(key, !open)
			}
		}
	})
	if open {
		for _, file := range turn.Files {
			ui.Text(c, fmt.Sprintf("%s  +%d −%d", file.Path, file.Additions, file.Deletions)).
				Selectable().
				FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForeground))
		}
	}
}
