package workbench

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND18 任务内查找与历史分页。
//
// 查找只在已加载窗口内统计，不凭全量 search 补造原始语义；
// 命中跨轮时按轮定位滚动，高亮由 Markdown 行内渲染读取同一 query。

type conversationFindMatch struct {
	TurnIndex int
	TurnID    string
	RowID     int64
	Count     int
}

func (v *View) conversationFindBar(c *ui.Context, palette theme.Palette, turns []conversationTurn, list *ui.ListState) {
	state := &v.state.conversation
	queryChanged := state.findAnchor != state.findQuery
	matches, total := conversationFindMatches(turns, state.findQuery)
	if queryChanged {
		state.findAnchor = state.findQuery
		state.findCurrent = 0
	}
	if total == 0 {
		state.findCurrent = 0
	} else if state.findCurrent >= total {
		state.findCurrent = total - 1
	} else if state.findCurrent < 0 {
		state.findCurrent = 0
	}
	previous := state.findCurrent
	ui.FindBar(c, &state.findOpen, &state.findQuery, total, &state.findCurrent)
	if state.findCurrent != previous || queryChanged {
		if len(matches) > 0 {
			index := state.findCurrent
			if index >= len(matches) {
				index = len(matches) - 1
			}
			list.ScrollTo(matches[index].TurnIndex, ui.Center)
		}
	}
	if !state.findOpen {
		return
	}
	if queryChanged {
		state.findCurrent = 0
	}
	boundary := fmt.Sprintf("在已加载消息中匹配 %d 处", total)
	if total == 0 && strings.TrimSpace(state.findQuery) != "" {
		boundary = "已加载消息中没有匹配"
	}
	v.hint(c, palette, boundary+"（历史边界内）")
	if len(matches) > 0 {
		match := matches[minInt(state.findCurrent, len(matches)-1)]
		ui.Text(c, fmt.Sprintf("当前：第 %d/%d 处 · 轮 %s · 行 %d",
			state.findCurrent+1, total, shortID(match.TurnID), match.RowID)).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
	}
}

func conversationFindMatches(turns []conversationTurn, query string) ([]conversationFindMatch, int) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, 0
	}
	lowerQuery := strings.ToLower(query)
	matches := make([]conversationFindMatch, 0, 4)
	total := 0
	for index, turn := range turns {
		count := strings.Count(strings.ToLower(conversationTurnPlainText(turn)), lowerQuery)
		if count == 0 {
			continue
		}
		matches = append(matches, conversationFindMatch{
			TurnIndex: index, TurnID: turn.TurnID, RowID: turnRowID(turn), Count: count,
		})
		total += count
	}
	return matches, total
}

func turnRowID(turn conversationTurn) int64 {
	if turn.Header != nil {
		return turn.Header.RowID
	}
	if len(turn.Inputs) > 0 {
		return turn.Inputs[0].RowID
	}
	if len(turn.Work) > 0 {
		return turn.Work[0].RowID
	}
	if turn.Final != nil {
		return turn.Final.RowID
	}
	return 0
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}

// requestOlderRows 异步拉取一页历史；在途标记防止自动预取与按钮重复触发。
func (v *View) requestOlderRows(sessionID string) {
	state := &v.state.conversation
	if state.loadingOlder || v.deps.Commands == nil {
		return
	}
	target, err := v.actionTarget(sessionID)
	if err != nil {
		v.setActionResult(err.Error(), true)
		return
	}
	state.loadingOlder = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		outcome, err := v.deps.Commands.LoadOlder(ctx, target, 50)
		state.loadingOlder = false
		if err != nil {
			v.setActionResult("加载历史失败："+err.Error(), true)
		} else if outcome.Stale {
			v.setActionResult("历史已变化，已丢弃迟到分页结果", false)
		} else {
			state.hasMoreOlder = outcome.HasMore
		}
		v.redraw()
	}()
}
