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

func (v *View) conversationTurnHeader(c *ui.Context, palette theme.Palette, turn conversationTurn) {
	parts := make([]string, 0, 3)
	if turn.Header != nil {
		if origin := conversationTurnOriginLabel(turn.Header.Origin); origin != "" {
			parts = append(parts, origin)
		}
		if state := conversationTurnStateLabel(turn.Header.State); state != "" {
			parts = append(parts, state)
		}
	}
	if len(parts) == 0 {
		return
	}
	text := strings.Join(parts, " · ")
	if duration := formatConversationDuration(turn.Duration); duration != "" {
		text += " · 用时 " + duration
	}
	ui.Text(c, text).
		FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
		TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
}

func (v *View) conversationUserInput(c *ui.Context, palette theme.Palette, row contracts.ConversationRow) {
	ui.Column(c).FillWidth().
		Padding(float32(tokens.Space3)).
		Gap(float32(tokens.Space2)).
		Radius(float32(tokens.RadiusLG)).
		Background(palette.MustColor(tokens.ColorCard)).
		Children(func() {
			if origin := conversationUserOriginLabel(row.Origin); origin != "" {
				ui.Text(c, origin).
					FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
					Bold().TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
			}
			body, epilogue := row.BodyText(), ""
			if row.EpilogueStart != nil {
				body, epilogue = splitEpilogue(row.BodyText(), *row.EpilogueStart)
			}
			v.markdownMessage(c, palette, body)
			if epilogue != "" {
				v.epilogue(c, palette, row.RowID, epilogue)
			}
			for _, attachment := range row.Attachments {
				label := "附件 " + attachment.FileName
				if attachment.Bytes > 0 {
					label += " · " + formatByteSize(attachment.Bytes)
				}
				v.hint(c, palette, label)
			}
		})
}

func (v *View) epilogue(c *ui.Context, palette theme.Palette, rowID int64, epilogue string) {
	key := fmt.Sprintf("epilogue:%d", rowID)
	open := v.expandedState(key, false)
	label := "显示引擎尾注"
	if open {
		label = "收起引擎尾注"
	}
	if open {
		ui.Text(c, epilogue).
			Selectable().
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
	}
	if controls.Button(c, controls.ButtonOptions{
		Label: label, ParentRadius: tokens.RadiusLG, Palette: &palette,
	}) {
		v.setExpanded(key, !open)
	}
}

func (v *View) conversationAssistantText(c *ui.Context, palette theme.Palette, row contracts.ConversationRow) {
	ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		v.markdownMessage(c, palette, row.BodyText())
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if state := conversationTextStateLabel(row.State); state != "" {
				v.hint(c, palette, state)
			}
			if row.Model != "" {
				v.hint(c, palette, "模型 "+row.Model)
			}
			ui.Column(c).Fill()
			if controls.Button(c, controls.ButtonOptions{
				Label: "复制 Markdown", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				c.WriteClipboard(row.BodyText())
				c.Toast("已复制 Markdown")
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "复制纯文本", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				c.WriteClipboard(markdownPlainText(row.BodyText()))
				c.Toast("已复制纯文本")
			}
		})
	})
}

// markdownMessage 渲染消息正文；流式半截语法只会退化为字面文本。
