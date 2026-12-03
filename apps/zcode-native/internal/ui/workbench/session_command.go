package workbench

import (
	"context"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

// ND15 composer 命令接线：异步提交、状态条、held 确认与恢复条。
// 视图不持有 ACK 事实；所有结论来自 app.SessionCommandController 快照。

type commandViewState struct {
	attempting  bool
	attempt     submitAttempt
	results     chan submitResult
	notices     chan string
	hint        string
	watched     map[string]bool
	reconciling bool
}

type submitAttempt struct {
	paneID        string
	scopeKey      string
	target        contracts.AttachmentTarget
	bufferText    string
	attachmentIDs []string
	createOnly    bool
}

type submitResult struct {
	attempt submitAttempt
	outcome app.SubmitOutcome
	err     error
}

func newCommandViewState() commandViewState {
	return commandViewState{
		results: make(chan submitResult, 4),
		notices: make(chan string, 8),
		watched: map[string]bool{},
	}
}

func (v *View) sendAvailable() bool {
	return v.deps.Commands != nil || v.deps.SubmitDraft != nil
}

func (v *View) targetFor(scope contracts.DraftScope) contracts.AttachmentTarget {
	target := contracts.AttachmentTarget{
		WorkspacePath:     scope.WorkspacePath,
		WorkspaceIdentity: scope.WorkspaceIdentity,
		RemoteSessionID:   scope.RemoteSessionID,
	}
	if !scope.IsRoot() {
		target.SessionID = scope.ScopeID()
	}
	return target
}

func (v *View) submissionIntent(scope contracts.DraftScope, draft contracts.ComposerDraft) (contracts.SubmissionIntent, error) {
	return v.intentFor(scope, draft)
}

// beginSubmit 冻结提交并异步发送；重复点击在首个结论前被忽略。
func (v *View) beginSubmit(paneID string, scope contracts.DraftScope, text string, decision *contracts.HeldQueueDecision, override contracts.Delivery) bool {
	commands := v.deps.Commands
	if commands == nil || v.deps.Drafts == nil {
		return false
	}
	if v.state.command.attempting {
		return true
	}
	draft := v.deps.Drafts.SendableDraft(scope, text)
	if goal := parseGoalCommand(draft.Text); goal.Kind != goalCommandNone {
		return v.beginGoalSubmit(paneID, scope, goal, decision)
	}
	intent, err := v.submissionIntent(scope, draft)
	if err != nil {
		v.state.command.hint = err.Error()
		return true
	}
	target := v.targetFor(scope)
	orchestrationInput := contracts.OrchestrationInputMode("")
	if !scope.IsRoot() {
		// 与 Core 的 resolveOrchestrationInputForSend 同一裁决：活动 run 期间默认排队，
		// 显式 startNow 才映射为 interrupt。未查询过编排状态时保持省略。
		orchestrationInput = contracts.ResolveOrchestrationInputForSend(
			commands.ActiveOrchestrationRunCount(scope.ScopeID()), override)
	}
	refs, ready := v.prepareAttachments(scope)
	if !ready {
		if scope.IsRoot() {
			return v.beginCreateOnly(paneID, scope, target, intent)
		}
		v.state.command.hint = "附件尚未就绪，等待上传完成后再发送"
		return true
	}
	attempt := submitAttempt{
		paneID: paneID, scopeKey: scope.Key(), target: target,
		bufferText: text, attachmentIDs: v.attachmentIDs(scope),
	}
	v.startAttempt(attempt, func(ctx context.Context) (app.SubmitOutcome, error) {
		return commands.Submit(ctx, app.SubmitRequest{
			Target: target, Text: draft.Text, Attachments: refs,
			Intent: intent, HeldQueue: decision, RequestedDelivery: override,
			ContextRefs:        v.attachableShareContextRefs(scope),
			OrchestrationInput: orchestrationInput,
		})
	})
	return true
}

// attachableShareContextRefs 只提交当前会话的非 discarded 导入上下文；
// 完整正文由 runtime provenance 解析，不从 UI 传入。
func (v *View) attachableShareContextRefs(scope contracts.DraftScope) []contracts.SharedContextRef {
	if v.deps.Commands == nil || scope.IsRoot() {
		return nil
	}
	shared := v.deps.Commands.SharedContextImport(scope.ScopeID())
	if shared == nil || !shared.Attachable() {
		return nil
	}
	reference, err := contracts.NewSharedContextRef(shared.ContextID)
	if err != nil {
		return nil
	}
	return []contracts.SharedContextRef{reference}
}

// beginCreateOnly 在附件等待会话时先创建空会话；创建成功不等于首发成功。
func (v *View) beginCreateOnly(paneID string, scope contracts.DraftScope, target contracts.AttachmentTarget, intent contracts.SubmissionIntent) bool {
	commands := v.deps.Commands
	if commands == nil {
		return false
	}
	attempt := submitAttempt{
		paneID: paneID, scopeKey: scope.Key(), target: target,
		bufferText: "", createOnly: true,
	}
	v.startAttempt(attempt, func(ctx context.Context) (app.SubmitOutcome, error) {
		return commands.CreateSession(ctx, target, &intent)
	})
	return true
}

func (v *View) startAttempt(attempt submitAttempt, run func(context.Context) (app.SubmitOutcome, error)) {
	v.state.command.attempting = true
	v.state.command.attempt = attempt
	v.state.command.hint = "正在提交…"
	results := v.state.command.results
	go func() {
		outcome, err := run(context.Background())
		results <- submitResult{attempt: attempt, outcome: outcome, err: err}
	}()
}

func (v *View) prepareAttachments(scope contracts.DraftScope) ([]contracts.AttachmentRef, bool) {
	if v.deps.Attachments == nil {
		return nil, true
	}
	return v.deps.Attachments.PrepareForSend(scope)
}

// drainCommandEvents 处理异步结果与提示；只在渲染线程调用。
func (v *View) drainCommandEvents(scope contracts.DraftScope, buffer *ui.TextBuffer) {
	for {
		select {
		case notice := <-v.state.command.notices:
			v.state.command.hint = notice
			continue
		default:
		}
		break
	}
	for {
		select {
		case result := <-v.state.command.results:
			v.state.command.attempting = false
			v.applySubmitResult(result, scope, buffer)
		default:
			return
		}
	}
}

func (v *View) applySubmitResult(result submitResult, scope contracts.DraftScope, buffer *ui.TextBuffer) {
	if result.err != nil {
		v.state.command.hint = result.err.Error()
		return
	}
	outcome := result.outcome
	if result.attempt.target.SessionID == "" && outcome.SessionID != "" {
		v.promoteCreated(result.attempt, outcome, scope, buffer)
		return
	}
	v.state.command.hint = ""
	switch outcome.Status {
	case app.SubmitCreated, app.SubmitAccepted:
		v.finishSent(result.attempt, scope, buffer)
		v.markStatusAutoOpen(result.attempt.paneID, outcome.SessionID)
	case app.SubmitUnknown:
		v.triggerReconcile(result.attempt.target)
	}
}

func (v *View) promoteCreated(attempt submitAttempt, outcome app.SubmitOutcome, scope contracts.DraftScope, buffer *ui.TextBuffer) {
	workspace := contracts.PaneWorkspaceScope{
		WorkspacePath:     attempt.target.WorkspacePath,
		WorkspaceIdentity: attempt.target.WorkspaceIdentity,
		RemoteSessionID:   attempt.target.RemoteSessionID,
	}
	root := contracts.NewDraftScope(workspace, "")
	session := contracts.NewDraftScope(workspace, outcome.SessionID)
	if v.deps.Drafts != nil {
		v.deps.Drafts.Promote(root, session)
	}
	if v.deps.Attachments != nil {
		v.deps.Attachments.Promote(root, session)
	}
	if v.deps.Layout != nil && attempt.paneID != "" {
		if !v.deps.Layout.BindPaneSession(attempt.paneID, outcome.SessionID) {
			v.deps.Layout.BindDraftLeafSession(attempt.paneID, workspace, outcome.SessionID)
		}
	}
	v.watchSession(contracts.AttachmentTarget{
		WorkspacePath:     attempt.target.WorkspacePath,
		WorkspaceIdentity: attempt.target.WorkspaceIdentity,
		RemoteSessionID:   attempt.target.RemoteSessionID,
		SessionID:         outcome.SessionID,
	})
	if attempt.createOnly {
		v.state.command.hint = "会话已创建；附件上传完成后按 Enter 发送。"
		return
	}
	v.markStatusAutoOpen(attempt.paneID, outcome.SessionID)
	if buffer.String() == attempt.bufferText && v.deps.Drafts != nil {
		if scope.Key() != session.Key() {
			v.deps.Drafts.Update(session, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
				draft.Text = ""
				draft.Mention = nil
				return draft
			})
			v.deps.Drafts.ClearReferences(session, nil)
		}
		buffer.Set("")
	}
	v.adoptAttachments(session, attempt.attachmentIDs)
}

func (v *View) finishSent(attempt submitAttempt, scope contracts.DraftScope, buffer *ui.TextBuffer) {
	if buffer.String() == attempt.bufferText {
		buffer.Set("")
		if v.deps.Drafts != nil {
			v.deps.Drafts.ClearReferences(scope, nil)
		}
	}
	v.adoptAttachments(scope, attempt.attachmentIDs)
}

func (v *View) adoptAttachments(scope contracts.DraftScope, ids []string) {
	if v.deps.Attachments == nil || len(ids) == 0 {
		return
	}
	v.deps.Attachments.AdoptSent(scope, ids)
	v.deps.Attachments.Clear(scope, ids)
}

func (v *View) triggerReconcile(target contracts.AttachmentTarget) {
	commands := v.deps.Commands
	if commands == nil || v.state.command.reconciling {
		return
	}
	v.state.command.reconciling = true
	notices := v.state.command.notices
	go func() {
		err := commands.Reconcile(context.Background(), target)
		if err != nil {
			notices <- "对账暂不可用：" + err.Error()
		} else {
			notices <- "已按 commandId 完成对账。"
		}
	}()
}

func (v *View) watchSession(target contracts.AttachmentTarget) {
	commands := v.deps.Commands
	if commands == nil || strings.TrimSpace(target.SessionID) == "" {
		return
	}
	key := target.IdentityKey() + "::" + target.RemoteSessionID + "::" + target.SessionID
	if v.state.command.watched[key] {
		return
	}
	v.state.command.watched[key] = true
	go func() { _ = commands.WatchSession(context.Background(), target) }()
}
