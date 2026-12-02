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

// ND17-3 / ND18 会话动作：跨块选区、右键复制、一键复制与行目标命令。
//
// 选区由 turn 的 Selectable 容器统一承载；动作目标固定为 rowId+entityId，
// 提交时带投影 revision/logEpoch，服务端 stale 由 UI 如实显示。

type conversationViewState struct {
	lists         map[string]*ui.ListState
	findOpen      bool
	findSession   string
	findQuery     string
	findCurrent   int
	findAnchor    string
	loadingOlder  bool
	hasMoreOlder  bool
	copyText      string
	actionMessage string
	actionFailed  bool

	editOpen     bool
	editSession  string
	editRowID    int64
	editEntityID string
	editText     string
	editMode     string

	rewindOpen     bool
	rewindSession  string
	rewindRowID    int64
	rewindEntityID string
	rewindPreview  *contracts.FileRewindPreview
	rewindBusy     bool
}

func newConversationViewState() conversationViewState {
	return conversationViewState{
		lists:    map[string]*ui.ListState{},
		editMode: "preserve",
	}
}

// timelineList 按 pane+session 隔离滚动状态：多 pane 或同一 session 双开都不能共用一个 ListState。
func (v *View) timelineList(key string) *ui.ListState {
	if v.state.conversation.lists == nil {
		v.state.conversation.lists = map[string]*ui.ListState{}
	}
	list, ok := v.state.conversation.lists[key]
	if !ok {
		list = &ui.ListState{FollowEnd: true}
		v.state.conversation.lists[key] = list
	}
	return list
}

func (v *View) applyPendingCopy(c *ui.Context) {
	if v.state.conversation.copyText == "" {
		return
	}
	c.WriteClipboard(v.state.conversation.copyText)
	c.Toast("已复制")
	v.state.conversation.copyText = ""
}

func (v *View) redraw() {
	if v.deps.Redraw != nil {
		v.deps.Redraw()
	}
}

func (v *View) setActionResult(message string, failed bool) {
	v.state.conversation.actionMessage = message
	v.state.conversation.actionFailed = failed
}

func (v *View) conversationTurnMenu(turn conversationTurn, content ui.Element) func(m *ui.Menu) {
	plain := conversationTurnPlainText(turn)
	markdown := conversationTurnMarkdown(turn)
	return func(m *ui.Menu) {
		if selection, ok := v.conversationSelection(turn, content); ok {
			if m.Item("引用选中内容（加入主聊）").Chosen() {
				v.addSelectionToDraft(turn, selection)
			}
			sideDisabled := v.deps.SideChat == nil
			if m.Item("在侧聊中提问").Disabled(sideDisabled).Chosen() && !sideDisabled {
				v.openSelectionSideChat(turn, selection)
			}
			if m.Item("复制选中内容").Chosen() {
				v.state.conversation.copyText = selection.Context.Text
			}
			m.Separator()
		}
		if m.Item("复制整轮").Chosen() {
			v.state.conversation.copyText = plain
		}
		if markdown != "" && m.Item("复制 Markdown").Chosen() {
			v.state.conversation.copyText = markdown
		}
		m.Separator()
		m.EditItems()
	}
}

func (v *View) conversationTurnActions(c *ui.Context, palette theme.Palette, turn conversationTurn) {
	if !hasTurnActions(turn) && v.state.conversation.actionMessage == "" {
		return
	}
	forkRow := firstActionRow(turn, func(row contracts.ConversationRow) bool { return row.Actions.CanFork })
	editRow := firstActionRow(turn, func(row contracts.ConversationRow) bool { return row.Actions.CanEdit })
	retryRow := firstActionRow(turn, func(row contracts.ConversationRow) bool { return row.Actions.CanRetry })
	rewindRow := firstActionRow(turn, func(row contracts.ConversationRow) bool { return row.Actions.CanRewindFiles })
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		if forkRow != nil {
			if controls.Button(c, controls.ButtonOptions{
				Label: "分叉会话", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.runForkAssistant(turn, *forkRow)
			}
		}
		if editRow != nil {
			if controls.Button(c, controls.ButtonOptions{
				Label: "编辑提问", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.openEdit(turnSessionID(turn), *editRow)
			}
		}
		if retryRow != nil {
			if controls.Button(c, controls.ButtonOptions{
				Label: "重试此轮", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.runRetryTurn(turnSessionID(turn), *retryRow)
			}
		}
		if rewindRow != nil {
			if controls.Button(c, controls.ButtonOptions{
				Label: "回滚文件", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.runPreviewFileRewind(turnSessionID(turn), *rewindRow)
			}
		}
		if turn.Final != nil {
			v.conversationFeedbackActions(c, palette, turnSessionID(turn), *turn.Final)
		}
		if message := v.state.conversation.actionMessage; message != "" {
			color := tokens.ColorForegroundSubtle
			if v.state.conversation.actionFailed {
				color = tokens.ColorDestructive
			}
			ui.Text(c, message).
				FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(color))
		}
	})
	if v.state.conversation.editOpen && v.state.conversation.editSession == turnSessionID(turn) {
		v.conversationEditPanel(c, palette)
	}
	if v.state.conversation.rewindOpen && v.state.conversation.rewindSession == turnSessionID(turn) {
		v.conversationRewindPanel(c, palette)
	}
}

func (v *View) conversationFeedbackActions(c *ui.Context, palette theme.Palette, sessionID string, row contracts.ConversationRow) {
	if sessionID == "" || row.Kind != contracts.RowAssistantText || row.State == "streaming" {
		return
	}
	like := row.Feedback == "like"
	dislike := row.Feedback == "dislike"
	if controls.Button(c, controls.ButtonOptions{
		Label: chooseLabel(like, "👍 已赞", "👍 赞"), ParentRadius: tokens.RadiusLG, Palette: &palette,
	}) {
		v.runFeedback(sessionID, row, chooseFeedback(like, "like"))
	}
	if controls.Button(c, controls.ButtonOptions{
		Label: chooseLabel(dislike, "👎 已踩", "👎 踩"), ParentRadius: tokens.RadiusLG, Palette: &palette,
	}) {
		v.runFeedback(sessionID, row, chooseFeedback(dislike, "dislike"))
	}
}

func chooseLabel(active bool, activeLabel, idleLabel string) string {
	if active {
		return activeLabel
	}
	return idleLabel
}

func chooseFeedback(active bool, value string) *string {
	if active {
		return nil
	}
	return &value
}

func hasTurnActions(turn conversationTurn) bool {
	rows := append([]contracts.ConversationRow(nil), turn.Inputs...)
	if turn.Header != nil {
		rows = append(rows, *turn.Header)
	}
	rows = append(rows, turn.Work...)
	for _, row := range rows {
		if row.Actions.CanFork || row.Actions.CanEdit || row.Actions.CanRetry || row.Actions.CanRewindFiles {
			return true
		}
	}
	if turn.Final != nil {
		return turn.Final.Actions.CanFork || turn.Final.Actions.CanRetry ||
			turn.Final.Actions.CanRewindFiles || turn.Final.Feedback != ""
	}
	return false
}

func firstActionRow(turn conversationTurn, match func(contracts.ConversationRow) bool) *contracts.ConversationRow {
	candidates := make([]contracts.ConversationRow, 0, len(turn.Work)+len(turn.Inputs)+2)
	candidates = append(candidates, turn.Inputs...)
	if turn.Header != nil {
		candidates = append(candidates, *turn.Header)
	}
	candidates = append(candidates, turn.Work...)
	if turn.Final != nil {
		candidates = append(candidates, *turn.Final)
	}
	for index := range candidates {
		if candidates[index].EntityID != "" && match(candidates[index]) {
			row := candidates[index]
			return &row
		}
	}
	return nil
}

func turnSessionID(turn conversationTurn) string {
	return turn.SessionID
}

func conversationRowTarget(row contracts.ConversationRow) contracts.ConversationRowTarget {
	return contracts.ConversationRowTarget{RowID: row.RowID, EntityID: row.EntityID}
}

func (v *View) actionTarget(sessionID string) (contracts.AttachmentTarget, error) {
	var scope contracts.PaneWorkspaceScope
	ok := false
	projection := v.projection()
	if pane, found := projection.panes[projection.focused]; found && pane.SessionID == sessionID {
		scope = pane.WorkspaceScope
		ok = scope.Validate() == nil
	}
	if !ok && projection.group != nil {
		if binding, found := projection.group.PaneBinding(projection.focused); found &&
			binding.SessionID == sessionID {
			scope = binding.WorkspaceScope
			ok = scope.Validate() == nil
		}
	}
	if !ok {
		scope, ok = v.activePaneScope()
	}
	if !ok {
		return contracts.AttachmentTarget{}, fmt.Errorf("未选择工作区")
	}
	if strings.TrimSpace(sessionID) == "" {
		return contracts.AttachmentTarget{}, fmt.Errorf("会话缺少 sessionId")
	}
	return contracts.AttachmentTarget{
		WorkspacePath:     scope.WorkspacePath,
		WorkspaceIdentity: scope.WorkspaceIdentity,
		RemoteSessionID:   scope.RemoteSessionID,
		SessionID:         sessionID,
	}, nil
}

func turnPaneIDFor(v *View, sessionID string) string {
	projection := v.projection()
	for paneID, pane := range projection.panes {
		if pane.SessionID == sessionID {
			return paneID
		}
	}
	if projection.group != nil {
		if projection.group.PrimaryBinding.SessionID == sessionID {
			return contracts.PrimaryPaneID
		}
		for paneID, pane := range projection.group.Panes {
			if pane.SessionID == sessionID {
				return paneID
			}
		}
	}
	return projection.focused
}

func (v *View) runForkAssistant(turn conversationTurn, row contracts.ConversationRow) {
	sessionID := turnSessionID(turn)
	target, err := v.actionTarget(sessionID)
	if err != nil {
		v.setActionResult(err.Error(), true)
		return
	}
	paneID := turn.PaneID
	if paneID == "" {
		paneID = turnPaneIDFor(v, sessionID)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		outcome, err := v.deps.Commands.ForkAssistant(ctx, target, conversationRowTarget(row))
		if err != nil {
			v.setActionResult(err.Error(), true)
		} else if outcome.Status == app.SubmitAccepted && outcome.SessionID != "" {
			v.setActionResult("已分叉会话 "+shortID(outcome.SessionID), false)
			scope := contracts.PaneWorkspaceScope{
				WorkspacePath: target.WorkspacePath, WorkspaceIdentity: target.WorkspaceIdentity,
			}
			if paneID != "" && !v.deps.Layout.RebindPaneSession(paneID, scope, outcome.SessionID) {
				v.deps.Layout.BindDraftLeafSession(paneID, scope, outcome.SessionID)
			}
		} else {
			v.reportActionOutcome(outcome, "分叉")
		}
		v.redraw()
	}()
}

func (v *View) runRetryTurn(sessionID string, row contracts.ConversationRow) {
	target, err := v.actionTarget(sessionID)
	if err != nil {
		v.setActionResult(err.Error(), true)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		outcome, err := v.deps.Commands.RetryTurn(ctx, target, conversationRowTarget(row))
		if err != nil {
			v.setActionResult(err.Error(), true)
		} else {
			v.reportActionOutcome(outcome, "重试")
		}
		v.redraw()
	}()
}

func (v *View) runFeedback(sessionID string, row contracts.ConversationRow, feedback *string) {
	target, err := v.actionTarget(sessionID)
	if err != nil {
		v.setActionResult(err.Error(), true)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		outcome, err := v.deps.Commands.SetAssistantFeedback(ctx, target, conversationRowTarget(row), feedback)
		if err != nil {
			v.setActionResult(err.Error(), true)
		} else {
			v.reportActionOutcome(outcome, "反馈")
		}
		v.redraw()
	}()
}

func (v *View) reportActionOutcome(outcome app.SubmitOutcome, action string) {
	switch outcome.Status {
	case app.SubmitAccepted, app.SubmitNoop:
		v.setActionResult(action+"已提交", false)
	case app.SubmitStale:
		v.setActionResult(action+"已过期（会话已更新），请重新操作", true)
	default:
		message := outcome.Message
		if message == "" {
			message = outcome.ReasonCode
		}
		if message == "" {
			message = string(outcome.Status)
		}
		v.setActionResult(action+"未完成："+message, true)
	}
}
