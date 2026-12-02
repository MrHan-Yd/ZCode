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

func (v *View) conversationTimeline(c *ui.Context, palette theme.Palette, paneID string, focused bool, sessionID string) {
	commands := v.deps.Commands
	if commands == nil {
		v.hint(c, palette, "发送链路未接线；消息渲染需要会话投影。")
		return
	}
	rows, totalCount, firstRowID := commands.ConversationRows(sessionID)
	if len(rows) == 0 {
		if totalCount > 0 {
			v.conversationSkeleton(c, palette)
		} else {
			v.hint(c, palette, "等待会话消息…")
		}
		return
	}
	if focused && v.matchesCommandShortcut(c, contracts.ShortcutCommandFindInTask) {
		v.state.conversation.findOpen = true
		v.state.conversation.findSession = sessionID
	}
	turns := buildConversationTurns(rows, sessionID)
	for index := range turns {
		turns[index].PaneID = paneID
	}
	list := v.timelineList(paneID + "::" + sessionID)
	list.FollowEnd = true
	list.Key = func(index int) any { return turns[index].TurnID }
	findOpen := v.state.conversation.findOpen && v.state.conversation.findSession == sessionID
	ui.Column(c).Fill().FillWidth().Selectable().Children(func() {
		if findOpen {
			v.conversationFindBar(c, palette, turns, list)
		}
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if firstRowID != nil && (*firstRowID > 1 || v.state.conversation.hasMoreOlder) {
				if v.state.conversation.loadingOlder {
					v.hint(c, palette, "正在加载更早消息…")
				} else if controls.Button(c, controls.ButtonOptions{
					Label: "加载更早消息", ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					v.requestOlderRows(sessionID)
				}
			}
			if totalCount > int64(len(rows)) {
				v.hint(c, palette, fmt.Sprintf("已加载 %d / %d 条消息。", len(rows), totalCount))
			}
			ui.Column(c).Fill()
			if !list.AtEnd() {
				if controls.Button(c, controls.ButtonOptions{
					Label: "跳到底部", ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					list.ScrollToEnd()
				}
			}
		})
		v.shareToolbar(c, palette, sessionID, focused)
		if focused {
			v.sharedContextImportBlock(c, palette, paneID, sessionID)
		}
		ui.List(c, list, len(turns), func(index int) {
			v.conversationTurnView(c, palette, turns[index], index == len(turns)-1, false)
		}).FillWidth().AlignItems(ui.Stretch).Fill()
	})
	// 上翻到顶且内容超出视口时自动预取一页；在途标记防止重复请求。
	// 内容能完整显示时 AtEnd 为真，不因“首行可见”无限补历史。
	first, last := list.Visible()
	if last >= 0 && first == 0 && !list.AtEnd() && !v.state.conversation.loadingOlder &&
		(firstRowID == nil || *firstRowID > 1 || v.state.conversation.hasMoreOlder) {
		v.requestOlderRows(sessionID)
	}
}

// conversationPreviewTimeline 渲染只读回放：无动作按钮、无右键菜单。
func (v *View) conversationPreviewTimeline(c *ui.Context, palette theme.Palette, rows []contracts.ConversationRow, sessionID string) {
	turns := buildConversationTurns(rows, sessionID)
	ui.Column(c).FillWidth().Gap(float32(tokens.Space3)).Children(func() {
		for index := range turns {
			v.conversationTurnView(c, palette, turns[index], index == len(turns)-1, true)
		}
	})
}

func (v *View) conversationSkeleton(c *ui.Context, palette theme.Palette) {
	ui.Column(c).FillWidth().Gap(float32(tokens.Space2)).Padding(float32(tokens.Space3)).
		Children(func() {
			v.hint(c, palette, "正在加载会话消息…")
			for index := 0; index < 3; index++ {
				ui.Column(c).FillWidth().Height(float32(14 + index*6)).
					Radius(float32(tokens.RadiusMD)).
					Background(palette.MustColor(tokens.ColorSurface))
			}
		})
}

func (v *View) conversationTurnView(c *ui.Context, palette theme.Palette, turn conversationTurn, isLast bool, readonly bool) {
	content := ui.Column(c).FillWidth().Gap(float32(tokens.Space2))
	content.Children(func() {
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
		if !readonly {
			v.conversationTurnActions(c, palette, turn)
		}
	})
	// ND17-3：整轮作为一个 Selectable 容器，块间共享选区；右键菜单提供复制与编辑命令。
	content.Selectable()
	if !readonly {
		content.ContextMenu(v.conversationTurnMenu(turn, content))
	}
}

func (v *View) markdownMessage(c *ui.Context, palette theme.Palette, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	v.markdownBlocks(c, palette, parseMarkdown(text), markdownOptions{
		Size:  tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize),
		Color: tokens.ColorForeground,
		Find:  v.state.conversation.findQuery,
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
		v.markdownMessage(c, palette, row.BodyText())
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
	// 折叠改变行高：保持点击行在指针下，而不是被 live tail 拉回底部。
	for _, list := range v.state.conversation.lists {
		list.HoldPlace()
	}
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
