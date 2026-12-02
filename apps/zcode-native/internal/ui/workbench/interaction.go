package workbench

import (
	"context"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

// ND16 交互视图状态与动作：权限/问答/elicitation/Plan 审批与 Hook 信任。
// 视图不持有交互事实；弹层只读 SessionCommandController 投影快照。

type interactionViewState struct {
	results chan interactionResult
	busy    map[string]bool
	// resolved 标记已获服务端接纳的交互，等待投影移除期间禁止重复提交。
	resolved map[string]bool
	notices  map[string]string

	currentID     string
	feedback      *ui.TextBuffer
	freeText      *ui.TextBuffer
	questionBuf   map[string]*ui.TextBuffer
	selected      map[string]map[string]bool
	questionIndex int
	snoozed       map[string]bool

	hookSelected   map[string]bool
	hookDismissed  map[string]bool
	reviewOpen     bool
	reviewKey      string
	awaitingReview bool
}

type interactionResult struct {
	interactionID string
	outcome       app.InteractionOutcome
	err           error
}

func newInteractionViewState() interactionViewState {
	return interactionViewState{
		results:       make(chan interactionResult, 8),
		busy:          map[string]bool{},
		resolved:      map[string]bool{},
		notices:       map[string]string{},
		snoozed:       map[string]bool{},
		hookSelected:  map[string]bool{},
		hookDismissed: map[string]bool{},
	}
}

// focusedSessionTarget 返回聚焦 pane 绑定的会话；无会话时不渲染交互层。
func (v *View) focusedSessionTarget() (contracts.AttachmentTarget, bool) {
	if v.deps.Layout == nil {
		return contracts.AttachmentTarget{}, false
	}
	projection := v.projection()
	if projection.focused == "" {
		return contracts.AttachmentTarget{}, false
	}
	sessionID := ""
	if projection.group != nil {
		if binding, ok := projection.group.PaneBinding(projection.focused); ok {
			sessionID = binding.SessionID
		}
	} else if binding, ok := projection.panes[projection.focused]; ok {
		sessionID = binding.SessionID
	}
	scope, ok := v.activePaneScope()
	if !ok || strings.TrimSpace(sessionID) == "" {
		return contracts.AttachmentTarget{}, false
	}
	return contracts.AttachmentTarget{
		WorkspacePath:     scope.WorkspacePath,
		WorkspaceIdentity: scope.WorkspaceIdentity,
		SessionID:         sessionID,
	}, true
}

func (v *View) resetInteractionDraft(p *contracts.PendingInteraction) {
	if p == nil || v.state.interaction.currentID == p.InteractionID {
		return
	}
	state := &v.state.interaction
	state.currentID = p.InteractionID
	state.feedback = ui.NewTextBuffer("")
	state.freeText = ui.NewTextBuffer("")
	state.questionBuf = map[string]*ui.TextBuffer{}
	state.selected = map[string]map[string]bool{}
	delete(state.resolved, p.InteractionID)
	state.questionIndex = 0
	if p.UserInput != nil {
		state.questionIndex = p.UserInput.CurrentQuestionIndex
	}
}

func (v *View) interactionQuestionBuffer(question string) *ui.TextBuffer {
	if v.state.interaction.questionBuf == nil {
		v.state.interaction.questionBuf = map[string]*ui.TextBuffer{}
	}
	buffer, ok := v.state.interaction.questionBuf[question]
	if !ok {
		buffer = ui.NewTextBuffer("")
		v.state.interaction.questionBuf[question] = buffer
	}
	return buffer
}

func (v *View) runInteraction(interactionID string, call func(context.Context) (app.InteractionOutcome, error)) {
	if v.state.interaction.busy[interactionID] {
		return
	}
	v.state.interaction.busy[interactionID] = true
	results := v.state.interaction.results
	go func() {
		outcome, err := call(context.Background())
		results <- interactionResult{interactionID: interactionID, outcome: outcome, err: err}
	}()
}

func (v *View) drainInteractionResults() {
	for {
		select {
		case result := <-v.state.interaction.results:
			delete(v.state.interaction.busy, result.interactionID)
			notice := ""
			switch {
			case result.err != nil:
				notice = "提交失败：" + result.err.Error()
			case result.outcome.Status == app.InteractionAccepted:
				notice = "已提交，等待会话更新。"
				v.state.interaction.resolved[result.interactionID] = true
			case result.outcome.ReasonCode != "":
				notice = "提交被拒绝：" + result.outcome.ReasonCode
			case result.outcome.Message != "":
				notice = "提交被拒绝：" + result.outcome.Message
			default:
				notice = "提交被拒绝。"
			}
			v.state.interaction.notices[result.interactionID] = notice
		default:
			return
		}
	}
}

func (v *View) interactionNotice(interactionID string) string {
	return v.state.interaction.notices[interactionID]
}

// interactionBusy 同时覆盖在途与已接纳未清场：两者都不允许重复提交。
func (v *View) interactionBusy(interactionID string) bool {
	return v.state.interaction.busy[interactionID] || v.state.interaction.resolved[interactionID]
}

// ensureSnoozed 在 AskUserQuestion 首次有效操作时发送一次暂停命令。
func (v *View) ensureSnoozed(target contracts.AttachmentTarget, p contracts.PendingInteraction) {
	if p.AutoResolution == nil || p.AutoResolution.State == contracts.AutoResolutionSnoozed {
		return
	}
	if v.state.interaction.snoozed[p.InteractionID] || v.deps.Commands == nil {
		return
	}
	v.state.interaction.snoozed[p.InteractionID] = true
	commands := v.deps.Commands
	// 暂停自动结束与应答是两条独立命令：用独立在途键，不能挡住同一次用户动作的应答。
	noticeKey := "snooze:" + p.InteractionID
	v.runInteraction(noticeKey, func(ctx context.Context) (app.InteractionOutcome, error) {
		return commands.SnoozeInteractionAutoResolution(ctx, target, p.InteractionID)
	})
}

func (v *View) selectInteractionOption(p contracts.PendingInteraction, question contracts.UserInputQuestion, value string) {
	set := v.state.interaction.selected[question.Question]
	if set == nil {
		set = map[string]bool{}
		v.state.interaction.selected[question.Question] = set
	}
	if question.MultiSelect {
		set[value] = !set[value]
		return
	}
	for existing := range set {
		delete(set, existing)
	}
	set[value] = true
}

func (v *View) isOptionSelected(question contracts.UserInputQuestion, value string) bool {
	return v.state.interaction.selected[question.Question][value]
}

func (v *View) questionDrafts(questions []contracts.UserInputQuestion) map[string]contracts.ElicitationDraft {
	drafts := make(map[string]contracts.ElicitationDraft, len(questions))
	for _, question := range questions {
		draft := contracts.ElicitationDraft{}
		for _, option := range question.Options {
			if v.isOptionSelected(question, option.Value) {
				draft.SelectedValues = append(draft.SelectedValues, option.Value)
			}
		}
		if buffer := v.state.interaction.questionBuf[question.Question]; buffer != nil {
			draft.CustomAnswer = buffer.String()
		}
		drafts[question.Question] = draft
	}
	return drafts
}
