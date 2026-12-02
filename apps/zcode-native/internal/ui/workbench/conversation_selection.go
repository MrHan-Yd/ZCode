package workbench

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

// ND19 选区引用：从整轮 Selectable 容器读取选区，按段落正文匹配到轮内行，
// 再写入目标会话/草稿的引用 scope。动作不直接发送。

// conversationSelection 把当前选区转成来源会话的选区引用。
//
// 上游只允许单行内容；跨行选区直接视为不eligible，不猜内容类型。
func (v *View) conversationSelection(turn conversationTurn, content ui.Element) (contracts.DraftReference, bool) {
	parts := content.SelectedTexts()
	if len(parts) == 0 {
		return contracts.DraftReference{}, false
	}
	scope, ok := v.draftScopeFor(turn.PaneID, turnSessionID(turn))
	if !ok {
		return contracts.DraftReference{}, false
	}
	var matchedRow *contracts.ConversationRow
	var texts []string
	for _, part := range parts {
		excerpt := selectedExcerpt(part)
		if excerpt == "" {
			continue
		}
		row, ok := conversationRowForSelection(turn, part.Text)
		if !ok {
			return contracts.DraftReference{}, false
		}
		if matchedRow == nil {
			matchedRow = row
		} else if matchedRow.RowID != row.RowID {
			// 跨行选区无法用单一 rowId 定位。
			return contracts.DraftReference{}, false
		}
		texts = append(texts, excerpt)
	}
	if matchedRow == nil || len(texts) == 0 {
		return contracts.DraftReference{}, false
	}
	contentType, ok := selectionContentType(matchedRow.Kind)
	if !ok {
		return contracts.DraftReference{}, false
	}
	reference := contracts.NewSessionSelectionReference(
		contracts.ReferenceScope{
			WorkspacePath:     scope.WorkspacePath,
			WorkspaceIdentity: scope.WorkspaceIdentity,
			RemoteSessionID:   scope.RemoteSessionID,
		},
		turnSessionID(turn), matchedRow.RowID, contentType, strings.Join(texts, "\n"),
	)
	return reference, true
}

func selectedExcerpt(part ui.SelectedText) string {
	runes := []rune(part.Text)
	start, end := part.Start, part.End
	if start < 0 {
		start = 0
	}
	if end > len(runes) {
		end = len(runes)
	}
	if start >= end {
		return ""
	}
	return strings.TrimSpace(string(runes[start:end]))
}

func conversationRowForSelection(turn conversationTurn, paragraph string) (*contracts.ConversationRow, bool) {
	normalized := strings.TrimSpace(paragraph)
	if normalized == "" {
		return nil, false
	}
	candidates := make([]contracts.ConversationRow, 0, len(turn.Work)+len(turn.Inputs)+2)
	candidates = append(candidates, turn.Inputs...)
	candidates = append(candidates, turn.Work...)
	if turn.Final != nil {
		candidates = append(candidates, *turn.Final)
	}
	var match *contracts.ConversationRow
	for index := range candidates {
		row := candidates[index]
		if _, ok := selectionContentType(row.Kind); !ok {
			continue
		}
		body := row.BodyText()
		if strings.Contains(body, normalized) ||
			strings.Contains(markdownPlainText(body), normalized) {
			if match != nil && match.RowID != row.RowID {
				return nil, false
			}
			copied := row
			match = &copied
		}
	}
	if match == nil {
		return nil, false
	}
	return match, true
}

func selectionContentType(kind contracts.ConversationRowKind) (contracts.SelectionContentType, bool) {
	switch kind {
	case contracts.RowUserInput:
		return contracts.SelectionContentUser, true
	case contracts.RowAssistantText:
		return contracts.SelectionContentAssistant, true
	case contracts.RowReasoning:
		return contracts.SelectionContentReasoning, true
	case contracts.RowToolCall:
		return contracts.SelectionContentTool, true
	default:
		return "", false
	}
}

func (v *View) addSelectionToDraft(turn conversationTurn, reference contracts.DraftReference) {
	if v.deps.Drafts == nil {
		v.setActionResult("草稿存储不可用，无法加入引用。", true)
		return
	}
	scope, ok := v.draftScopeFor(turn.PaneID, turnSessionID(turn))
	if !ok {
		v.setActionResult("未找到目标会话的草稿范围。", true)
		return
	}
	var reason contracts.SelectionLimitReason
	applied := false
	v.deps.Drafts.Update(scope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		result := contracts.AppendSessionSelection(draft.References, reference)
		reason = result.Reason
		if result.Reason == contracts.SelectionLimitNone && !result.Duplicate {
			draft.References = result.References
			applied = true
		}
		return draft
	})
	switch {
	case !applied && reason == contracts.SelectionLimitNone:
		v.setActionResult("选区引用未写入（草稿范围非法）。", true)
	case reason == contracts.SelectionLimitNone:
		v.setActionResult("已加入选区引用。", false)
	default:
		v.setActionResult(contracts.SessionSelectionLimitMessage(reason), true)
	}
	v.redraw()
}

func (v *View) openSelectionSideChat(turn conversationTurn, reference contracts.DraftReference) {
	if v.deps.SideChat == nil {
		v.setActionResult("侧聊未接线。", true)
		return
	}
	target, err := v.actionTarget(turnSessionID(turn))
	if err != nil {
		v.setActionResult(err.Error(), true)
		return
	}
	workspaceKey, sideScope, ok := v.activeSidePaneScope()
	if !ok {
		v.setActionResult("未选择工作区。", true)
		return
	}
	owner := sideScope.OwnerTaskID
	if strings.TrimSpace(owner) == "" {
		owner = turnSessionID(turn)
	}
	request := app.SideChatRequest{
		Target:          target,
		ParentSessionID: turnSessionID(turn),
		WorkspaceKey:    workspaceKey,
		OwnerTaskID:     owner,
		Reference:       &reference,
	}
	v.setActionResult("正在创建侧聊…", false)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		result, err := v.deps.SideChat.Open(ctx, request)
		if err != nil {
			v.setActionResult("创建侧聊失败："+err.Error(), true)
		} else if result.Reused {
			v.setActionResult("已复用正在创建的侧聊 #"+shortID(result.SessionID), false)
		} else {
			v.setActionResult("已打开侧聊 #"+shortID(result.SessionID), false)
		}
		v.redraw()
	}()
}
