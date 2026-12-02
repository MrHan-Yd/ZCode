package workbench

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND17 会话时间线：轮头、用户输入、工作历史、最终正文、轮尾与文件摘要。
// 只读 SessionCommandController 快照；展开态是本地视图状态。

func (v *View) conversationTimeline(c *ui.Context, palette theme.Palette, sessionID string) {
	commands := v.deps.Commands
	if commands == nil {
		v.hint(c, palette, "发送链路未接线；消息渲染需要会话投影。")
		return
	}
	rows, totalCount, firstRowID := commands.ConversationRows(sessionID)
	if len(rows) == 0 {
		v.hint(c, palette, "等待会话消息…")
		return
	}
	turns := buildConversationTurns(rows)
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Gap(float32(tokens.Space4)).Children(func() {
			if firstRowID != nil && *firstRowID > 1 {
				v.hint(c, palette, "还有更早的消息（历史分页随 ND18）。")
			}
			for index := range turns {
				v.conversationTurnView(c, palette, turns[index], index == len(turns)-1)
			}
			if totalCount > int64(len(rows)) {
				v.hint(c, palette, fmt.Sprintf("已加载 %d / %d 条消息。", len(rows), totalCount))
			}
		})
	})
}

func (v *View) conversationTurnView(c *ui.Context, palette theme.Palette, turn conversationTurn, isLast bool) {
	ui.Column(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		v.conversationTurnHeader(c, palette, turn)
		for _, row := range turn.Leading {
			v.conversationMarker(c, palette, row)
		}
		for _, row := range turn.Inputs {
			v.conversationUserInput(c, palette, row)
		}
		v.conversationWorkSection(c, palette, turn, isLast)
		if turn.Final != nil {
			v.conversationAssistantText(c, palette, *turn.Final)
		}
		for _, row := range turn.Tail {
			switch row.Kind {
			case contracts.RowArtifact:
				v.conversationArtifact(c, palette, row)
			default:
				v.conversationMarker(c, palette, row)
			}
		}
		for _, row := range turn.Hooks {
			v.conversationHook(c, palette, row)
		}
		v.conversationFileSummary(c, palette, turn)
	})
}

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
			v.messageText(c, palette, body)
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
		v.messageText(c, palette, row.BodyText())
		if state := conversationTextStateLabel(row.State); state != "" {
			v.hint(c, palette, state)
		}
		if row.Model != "" {
			v.hint(c, palette, "模型 "+row.Model)
		}
	})
}

func (v *View) conversationWorkSection(c *ui.Context, palette theme.Palette, turn conversationTurn, isLast bool) {
	if len(turn.Work) == 0 {
		return
	}
	key := "work:" + turn.TurnID
	open := v.expandedState(key, defaultWorkOpen(turn, isLast))
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, workSummaryLabel(turn)).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			Bold().TextColor(palette.MustColor(workSummaryColor(turn)))
		ui.Column(c).Fill()
		label := "展开工作"
		if open {
			label = "收起工作"
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: label, ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.setExpanded(key, !open)
		}
	})
	if !open {
		return
	}
	for index := 0; index < len(turn.Work); {
		if count := parallelToolRun(turn.Work, index); count > 1 {
			toolName := turn.Work[index].ToolName
			ui.Text(c, fmt.Sprintf("并行工具 · %d · %s", count, toolName)).
				FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
			for step := 0; step < count; step++ {
				v.conversationWorkRow(c, palette, turn.Work[index+step])
			}
			index += count
			continue
		}
		v.conversationWorkRow(c, palette, turn.Work[index])
		index++
	}
}

func (v *View) conversationWorkRow(c *ui.Context, palette theme.Palette, row contracts.ConversationRow) {
	switch row.Kind {
	case contracts.RowReasoning:
		v.conversationReasoning(c, palette, row)
	case contracts.RowAssistantText:
		v.conversationAssistantText(c, palette, row)
	case contracts.RowToolCall:
		v.conversationTool(c, palette, row)
	case contracts.RowSubagent:
		v.conversationSubagent(c, palette, row)
	case contracts.RowTimelineMarker:
		v.conversationMarker(c, palette, row)
	case contracts.RowArtifact:
		v.conversationArtifact(c, palette, row)
	}
}

func (v *View) conversationReasoning(c *ui.Context, palette theme.Palette, row contracts.ConversationRow) {
	key := fmt.Sprintf("reason:%d", row.RowID)
	open := v.expandedState(key, false)
	label := "思考"
	if row.State == "streaming" {
		label = "思考中…"
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, label).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		if duration := formatConversationDuration(row.DurationMs); duration != "" {
			v.hint(c, palette, duration)
		}
	})
	if controls.Button(c, controls.ButtonOptions{
		Label: toggleReasoningLabel(open), ParentRadius: tokens.RadiusLG, Palette: &palette,
	}) {
		v.setExpanded(key, !open)
	}
	if open {
		v.messageText(c, palette, row.BodyText())
	}
}

func toggleReasoningLabel(open bool) string {
	if open {
		return "收起思考内容"
	}
	return "展开思考内容"
}

func (v *View) conversationSubagent(c *ui.Context, palette theme.Palette, row contracts.ConversationRow) {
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
			v.hint(c, palette, "子会话 "+row.ChildSessionID+"（下钻随 ND20）")
		}
	}
}

func toggleSubagentLabel(open bool) string {
	if open {
		return "收起子代理"
	}
	return "展开子代理"
}

func (v *View) messageText(c *ui.Context, palette theme.Palette, text string) {
	if text == "" {
		return
	}
	ui.Text(c, text).
		Selectable().
		LineHeight(1.5).
		FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
		TextColor(palette.MustColor(tokens.ColorForeground))
}

func (v *View) expandedState(key string, fallback bool) bool {
	if v.state.expanded == nil {
		v.state.expanded = map[string]bool{}
	}
	if value, ok := v.state.expanded[key]; ok {
		return value
	}
	return fallback
}

func (v *View) setExpanded(key string, value bool) {
	if v.state.expanded == nil {
		v.state.expanded = map[string]bool{}
	}
	v.state.expanded[key] = value
}

func defaultWorkOpen(turn conversationTurn, isLast bool) bool {
	if turn.Running && isLast {
		return true
	}
	if turn.Header != nil {
		if turn.Header.State == "completedInterrupted" || turn.Header.State == "failed" {
			return true
		}
	}
	return turn.Final == nil && len(turn.Work) > 0
}

func workSummaryLabel(turn conversationTurn) string {
	if turn.Running {
		if duration := formatConversationDuration(runningElapsedMs(turn)); duration != "" {
			return "工作中 " + duration
		}
		return "工作中"
	}
	if duration := formatConversationDuration(turn.Duration); duration != "" {
		return "已工作 " + duration
	}
	return "已工作"
}

func runningElapsedMs(turn conversationTurn) *float64 {
	if turn.Header == nil || turn.Header.StartedAt == nil {
		return turn.Duration
	}
	value := float64(time.Now().UnixMilli()) - *turn.Header.StartedAt
	if value < 0 {
		return turn.Duration
	}
	return &value
}

func workSummaryColor(turn conversationTurn) tokens.ColorRole {
	if turn.Running {
		return tokens.ColorWarning
	}
	if turn.Header != nil && (turn.Header.State == "completedInterrupted" || turn.Header.State == "failed") {
		return tokens.ColorDestructive
	}
	return tokens.ColorForegroundSubtle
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

// parallelToolRun 统计从 index 起连续、同 assistantResponseId 的工具行。
func parallelToolRun(rows []contracts.ConversationRow, index int) int {
	if index >= len(rows) || rows[index].Kind != contracts.RowToolCall {
		return 0
	}
	responseID := rows[index].AssistantResponseID
	if responseID == "" {
		return 1
	}
	count := 1
	for index+count < len(rows) {
		row := rows[index+count]
		if row.Kind != contracts.RowToolCall || row.AssistantResponseID != responseID {
			break
		}
		count++
	}
	return count
}
