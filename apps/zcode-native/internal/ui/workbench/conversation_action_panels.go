package workbench

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND18 编辑提问与文件回滚面板：目标固定 rowId+entityId，提交前展示预检。

func (v *View) openEdit(sessionID string, row contracts.ConversationRow) {
	v.state.conversation.editOpen = true
	v.state.conversation.editSession = sessionID
	v.state.conversation.editRowID = row.RowID
	v.state.conversation.editEntityID = row.EntityID
	v.state.conversation.editText = row.BodyText()
	v.state.conversation.editMode = "preserve"
	v.setActionResult("", false)
}

func (v *View) conversationEditPanel(c *ui.Context, palette theme.Palette) {
	state := &v.state.conversation
	ui.Column(c).FillWidth().
		Gap(float32(tokens.Space2)).
		Padding(float32(tokens.Space3)).
		Radius(float32(tokens.RadiusMD)).
		Background(palette.MustColor(tokens.ColorSurface)).
		Children(func() {
			ui.Text(c, fmt.Sprintf("编辑提问 · row %d", state.editRowID)).Bold().
				FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForeground))
			ui.TextArea(c, &state.editText).FillWidth().Height(120)
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				if controls.Button(c, controls.ButtonOptions{
					Label: "保存并重跑（保留文件）", ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					v.submitEdit("preserve")
				}
				if controls.Button(c, controls.ButtonOptions{
					Label: "保存并回滚文件", ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					v.submitEdit("rewind")
				}
				if controls.Button(c, controls.ButtonOptions{
					Label: "取消编辑", ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					state.editOpen = false
				}
			})
			v.hint(c, palette, "目标 entityId "+shortID(state.editEntityID)+
				" · 提交使用当前投影 revision/epoch")
		})
}

func (v *View) submitEdit(mode string) {
	state := &v.state.conversation
	sessionID := state.editSession
	rowTarget := contracts.ConversationRowTarget{RowID: state.editRowID, EntityID: state.editEntityID}
	newText := state.editText
	state.editOpen = false
	target, err := v.actionTarget(sessionID)
	if err != nil {
		v.setActionResult(err.Error(), true)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		outcome, err := v.deps.Commands.EditUserQuery(ctx, target, rowTarget, newText, nil, mode)
		if err != nil {
			v.setActionResult(err.Error(), true)
		} else if outcome.Status == app.SubmitAccepted || outcome.Status == app.SubmitNoop {
			message := "已提交编辑"
			switch outcome.Disposition {
			case "rewind":
				message = "已替换该轮并回滚文件"
			case "fork":
				message = "已替换该轮（保留文件）"
			case "blocked":
				message = "编辑被阻止：" + outcome.ReasonCode
			}
			v.setActionResult(message, false)
		} else {
			v.reportActionOutcome(outcome, "编辑")
		}
		v.redraw()
	}()
}

func (v *View) runPreviewFileRewind(sessionID string, row contracts.ConversationRow) {
	target, err := v.actionTarget(sessionID)
	if err != nil {
		v.setActionResult(err.Error(), true)
		return
	}
	state := &v.state.conversation
	state.rewindOpen = true
	state.rewindSession = sessionID
	state.rewindRowID = row.RowID
	state.rewindEntityID = row.EntityID
	state.rewindPreview = nil
	state.rewindBusy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		preview, err := v.deps.Commands.PreviewFileRewind(ctx, target, conversationRowTarget(row))
		if err != nil {
			state.rewindBusy = false
			v.setActionResult("回滚预检失败："+err.Error(), true)
			v.redraw()
			return
		}
		state.rewindBusy = false
		state.rewindPreview = &preview
		v.redraw()
	}()
}

func (v *View) conversationRewindPanel(c *ui.Context, palette theme.Palette) {
	state := &v.state.conversation
	ui.Column(c).FillWidth().
		Gap(float32(tokens.Space2)).
		Padding(float32(tokens.Space3)).
		Radius(float32(tokens.RadiusMD)).
		Background(palette.MustColor(tokens.ColorSurface)).
		Children(func() {
			ui.Text(c, fmt.Sprintf("文件回滚预检 · row %d", state.rewindRowID)).Bold().
				FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForeground))
			if state.rewindBusy {
				v.hint(c, palette, "预检中…")
				return
			}
			preview := state.rewindPreview
			if preview == nil {
				v.hint(c, palette, "未获得预检结果。")
				return
			}
			status := "可回滚"
			if !preview.CanApply {
				status = "不可回滚（存在不安全文件）"
			}
			ui.Text(c, status).
				FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(chooseRole(preview.CanApply, tokens.ColorSuccess, tokens.ColorDestructive)))
			for index, file := range preview.SafeFiles {
				if index == 6 {
					v.hint(c, palette, fmt.Sprintf("… 其余 %d 个可回滚文件", len(preview.SafeFiles)-index))
					break
				}
				action := "恢复"
				if file.Action == "delete" {
					action = "删除"
				}
				v.hint(c, palette, fmt.Sprintf("可%s · %s", action, file.Path))
			}
			for index, file := range preview.UnsafeFiles {
				if index == 6 {
					v.hint(c, palette, fmt.Sprintf("… 其余 %d 个不安全文件", len(preview.UnsafeFiles)-index))
					break
				}
				v.hint(c, palette, fmt.Sprintf("跳过 · %s · %s", file.Path, file.Reason))
			}
			if len(preview.IgnoredFiles) > 0 {
				v.hint(c, palette, fmt.Sprintf("忽略 %d 个 bash 变更", len(preview.IgnoredFiles)))
			}
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				if preview.CanApply {
					if controls.Button(c, controls.ButtonOptions{
						Label: "确认回滚", ParentRadius: tokens.RadiusMD, Palette: &palette,
					}) {
						v.runApplyFileRewind()
					}
				}
				if controls.Button(c, controls.ButtonOptions{
					Label: "取消回滚", ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					state.rewindOpen = false
					state.rewindPreview = nil
				}
			})
		})
}

func chooseRole(ok bool, yes, no tokens.ColorRole) tokens.ColorRole {
	if ok {
		return yes
	}
	return no
}

func (v *View) runApplyFileRewind() {
	state := &v.state.conversation
	sessionID := state.rewindSession
	rowTarget := contracts.ConversationRowTarget{RowID: state.rewindRowID, EntityID: state.rewindEntityID}
	target, err := v.actionTarget(sessionID)
	if err != nil {
		v.setActionResult(err.Error(), true)
		return
	}
	state.rewindOpen = false
	state.rewindPreview = nil
	state.rewindBusy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		outcome, err := v.deps.Commands.ApplyFileRewind(ctx, target, rowTarget)
		state.rewindBusy = false
		if err != nil {
			v.setActionResult(err.Error(), true)
		} else if outcome.Applied {
			message := outcome.Response
			if message == "" {
				message = "文件已回滚"
			}
			v.setActionResult(message, false)
		} else {
			v.reportActionOutcome(outcome, "文件回滚")
		}
		v.redraw()
	}()
}

// conversationTurnPlainText 汇总整轮可复制文本，顺序与渲染一致。
func conversationTurnPlainText(turn conversationTurn) string {
	parts := make([]string, 0, len(turn.Inputs)+len(turn.Work)+2)
	appendRow := func(row contracts.ConversationRow) {
		if text := conversationRowPlainText(row); text != "" {
			parts = append(parts, text)
		}
	}
	for _, row := range turn.Inputs {
		appendRow(row)
	}
	for _, row := range turn.Work {
		appendRow(row)
	}
	if turn.Final != nil {
		appendRow(*turn.Final)
	}
	for _, row := range turn.Tail {
		appendRow(row)
	}
	return strings.Join(parts, "\n\n")
}

func conversationTurnMarkdown(turn conversationTurn) string {
	parts := make([]string, 0, len(turn.Inputs)+1)
	for _, row := range turn.Inputs {
		if strings.TrimSpace(row.Text) != "" {
			parts = append(parts, row.Text)
		}
	}
	if turn.Final != nil && strings.TrimSpace(turn.Final.Text) != "" {
		parts = append(parts, turn.Final.Text)
	}
	return strings.Join(parts, "\n\n")
}

func conversationRowPlainText(row contracts.ConversationRow) string {
	switch row.Kind {
	case contracts.RowUserInput, contracts.RowAssistantText, contracts.RowReasoning:
		return row.BodyText()
	case contracts.RowToolCall:
		parts := []string{"工具 " + row.ToolName}
		if input := firstMeaningfulLine(row.InputText); input != "" {
			parts = append(parts, input)
		}
		if row.Output != nil && strings.TrimSpace(row.Output.Text) != "" {
			parts = append(parts, row.Output.Text)
		}
		if row.Error != nil {
			parts = append(parts, "错误 "+row.Error.Code+": "+row.Error.Message)
		}
		return strings.Join(parts, "\n")
	case contracts.RowSubagent:
		return "子代理 " + row.SubagentType + "\n" + row.SummaryText
	case contracts.RowTimelineMarker:
		return conversationMarkerLabel(row.Marker)
	case contracts.RowArtifact:
		if row.Artifact != nil {
			return "产物 " + row.Artifact.DisplayName
		}
	case contracts.RowHookInvocation:
		return "Hook " + row.HookEventName
	}
	return ""
}

// markdownPlainText 把 Markdown 去格式化为纯文本，供复制使用。
func markdownPlainText(text string) string {
	return plainTextBlocks(parseMarkdown(text))
}

func plainTextBlocks(blocks []mdBlock) string {
	parts := make([]string, 0, len(blocks))
	for _, block := range blocks {
		switch block.Kind {
		case mdParagraph, mdHeading:
			parts = append(parts, block.Text)
		case mdCode, mdMath, mdHTML, mdMermaid:
			parts = append(parts, strings.Join(block.Lines, "\n"))
		case mdQuote:
			if nested := plainTextBlocks(block.Blocks); nested != "" {
				parts = append(parts, nested)
			}
		case mdList:
			for _, item := range block.Items {
				parts = append(parts, strings.Repeat("  ", item.Level)+item.Text)
			}
		case mdTableBlock:
			if block.Table != nil {
				parts = append(parts, strings.Join(block.Table.Header, " | "))
				for _, row := range block.Table.Rows {
					parts = append(parts, strings.Join(row, " | "))
				}
			}
		case mdRule:
			parts = append(parts, "---")
		}
	}
	return strings.Join(parts, "\n\n")
}
