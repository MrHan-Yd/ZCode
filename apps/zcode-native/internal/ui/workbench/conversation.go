package workbench

import (
	"strings"

	"zcode-native/internal/contracts"
)

// ND17 轮聚合：按 turnId 分组、判定运行态、拆分最终正文/工作历史/轮尾。
//
// 行顺序完全由投影 rowId 顺序决定；本文件不重排行、不合成新行，
// 只把「哪些行进入折叠工作历史」这一展示规则落地。

type conversationFileChange struct {
	Path      string
	Additions int
	Deletions int
}

type conversationTurn struct {
	SessionID string
	PaneID    string
	TurnID    string
	Header    *contracts.ConversationRow
	Leading   []contracts.ConversationRow
	Inputs    []contracts.ConversationRow
	Work      []contracts.ConversationRow
	Final     *contracts.ConversationRow
	Tail      []contracts.ConversationRow
	Hooks     []contracts.ConversationRow
	Running   bool
	Duration  *float64
	Summary   *contracts.TurnFileChanges
	Files     []conversationFileChange
}

func buildConversationTurns(rows []contracts.ConversationRow, sessionID string) []conversationTurn {
	order := make([]string, 0, 8)
	byTurn := map[string]*conversationTurn{}
	for index := range rows {
		row := rows[index]
		turnID := row.TurnID
		turn, ok := byTurn[turnID]
		if !ok {
			turn = &conversationTurn{SessionID: sessionID, TurnID: turnID}
			byTurn[turnID] = turn
			order = append(order, turnID)
		}
		switch row.Kind {
		case contracts.RowTurnHeader:
			turn.Header = &rows[index]
		case contracts.RowUserInput:
			turn.Inputs = append(turn.Inputs, row)
		case contracts.RowHookInvocation:
			turn.Hooks = append(turn.Hooks, row)
		default:
			if !isRenderableWorkRow(row) {
				continue
			}
			turn.Work = append(turn.Work, row)
		}
	}
	turns := make([]conversationTurn, 0, len(order))
	for _, turnID := range order {
		turn := byTurn[turnID]
		finalizeConversationTurn(turn)
		if conversationTurnVisible(*turn) {
			turns = append(turns, *turn)
		}
	}
	return turns
}

func conversationTurnVisible(turn conversationTurn) bool {
	return turn.Header != nil || len(turn.Inputs) > 0 || len(turn.Work) > 0 ||
		len(turn.Hooks) > 0 || turn.Final != nil
}

// isRenderableWorkRow 复刻 render-unit 边界：空推理与 EnterPlanMode 不进工作组。
func isRenderableWorkRow(row contracts.ConversationRow) bool {
	if row.Kind == contracts.RowReasoning && strings.TrimSpace(row.BodyText()) == "" {
		return false
	}
	return row.Kind != contracts.RowToolCall || row.ToolName != "EnterPlanMode"
}

func finalizeConversationTurn(turn *conversationTurn) {
	if turn.Header != nil {
		turn.Summary = turn.Header.FileChanges
	}
	turn.Files = collectTurnFileChanges(turn)
	if turn.Summary == nil && len(turn.Files) > 0 {
		summary := contracts.TurnFileChanges{Files: len(turn.Files)}
		for _, file := range turn.Files {
			summary.Additions += file.Additions
			summary.Deletions += file.Deletions
		}
		turn.Summary = &summary
	}
	turn.Duration = turnDurationMs(turn.Header)
	turn.Running = turnRunning(*turn)
	splitTurnSections(turn)
}

func turnDurationMs(header *contracts.ConversationRow) *float64 {
	if header == nil {
		return nil
	}
	if header.ActiveMs != nil {
		value := *header.ActiveMs
		return &value
	}
	if header.StartedAt == nil {
		return nil
	}
	end := header.EndedAt
	if end == nil && header.State == "running" {
		return nil
	}
	if end == nil {
		return nil
	}
	value := *end - *header.StartedAt
	if value < 0 {
		return nil
	}
	return &value
}

func turnRunning(turn conversationTurn) bool {
	if turn.Header != nil {
		if turn.Header.ExecutionKind == "controlOnly" {
			return false
		}
		return turn.Header.State == "running"
	}
	for _, row := range turn.Work {
		if workRowRunning(row) {
			return true
		}
	}
	return false
}

func workRowRunning(row contracts.ConversationRow) bool {
	switch row.Kind {
	case contracts.RowAssistantText:
		return row.State == "streaming"
	case contracts.RowReasoning:
		return row.State == "streaming"
	case contracts.RowToolCall:
		if row.Backgrounded {
			return false
		}
		return row.ToolStatus == "inputStreaming" || row.ToolStatus == "pendingApproval" || row.ToolStatus == "running"
	case contracts.RowSubagent:
		if row.Backgrounded {
			return false
		}
		return row.SubagentStatus == "running"
	case contracts.RowTimelineMarker:
		return row.Marker != nil && row.Marker.Type == "compact" && row.Marker.Status == "running"
	default:
		return false
	}
}

// splitTurnSections 把轮内行拆成轻边界、工作历史、最终正文与轮尾。
func splitTurnSections(turn *conversationTurn) {
	if len(turn.Work) == 0 {
		return
	}
	leading := make([]contracts.ConversationRow, 0, 1)
	body := make([]contracts.ConversationRow, 0, len(turn.Work))
	for _, row := range turn.Work {
		if row.Kind == contracts.RowTimelineMarker && row.Lane == "lightBoundary" {
			leading = append(leading, row)
			continue
		}
		body = append(body, row)
	}
	tailStart := len(body)
	for tailStart > 0 {
		row := body[tailStart-1]
		isTail := row.Kind == contracts.RowArtifact ||
			(row.Kind == contracts.RowTimelineMarker && row.Lane == "turnTailBoundary")
		if !isTail {
			break
		}
		tailStart--
	}
	tail := append([]contracts.ConversationRow(nil), body[tailStart:]...)
	body = body[:tailStart]
	turn.Leading = leading
	turn.Tail = tail
	if !turn.Running && len(body) > 0 {
		last := body[len(body)-1]
		if last.Kind == contracts.RowAssistantText {
			final := last
			turn.Final = &final
			body = body[:len(body)-1]
		}
	}
	turn.Work = body
}

func collectTurnFileChanges(turn *conversationTurn) []conversationFileChange {
	seen := map[string]int{}
	files := make([]conversationFileChange, 0, 4)
	appendFile := func(path string, additions, deletions int) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		if index, ok := seen[path]; ok {
			files[index].Additions += additions
			files[index].Deletions += deletions
			return
		}
		seen[path] = len(files)
		files = append(files, conversationFileChange{Path: path, Additions: additions, Deletions: deletions})
	}
	collect := func(row contracts.ConversationRow) {
		for _, display := range toolDisplays(row) {
			switch display.Kind {
			case "file_diff":
				appendFile(display.FilePath, display.Additions, display.Deletions)
			case "file_diffs":
				for _, file := range display.Files {
					appendFile(file.FilePath, file.Additions, file.Deletions)
				}
			}
		}
	}
	for _, row := range turn.Work {
		collect(row)
	}
	if turn.Final != nil {
		collect(*turn.Final)
	}
	return files
}

func toolDisplays(row contracts.ConversationRow) []*contracts.ToolDisplay {
	displays := make([]*contracts.ToolDisplay, 0, 2)
	if row.Display != nil {
		displays = append(displays, row.Display)
	}
	if row.Output != nil && row.Output.Display != nil {
		displays = append(displays, row.Output.Display)
	}
	return displays
}
