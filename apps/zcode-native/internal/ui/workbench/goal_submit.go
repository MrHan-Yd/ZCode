package workbench

import (
	"context"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
)

// ND20 目标提交：/goal send 走 sendGoalCommand；resume 走 CAS resumeGoal。
// 空目标与不支持的子命令只提示，不发送。

func (v *View) beginGoalSubmit(paneID string, scope contracts.DraftScope, goal goalCommand, decision *contracts.HeldQueueDecision) bool {
	switch goal.Kind {
	case goalCommandEmpty:
		v.state.command.hint = "/goal 需要目标文本"
		return true
	case goalCommandUnsupported:
		v.state.command.hint = "暂不支持 /goal " + goal.Action
		return true
	case goalCommandResume:
		return v.beginGoalResume(scope)
	case goalCommandSend:
		if scope.IsRoot() {
			v.state.command.hint = "请先发送一条普通消息创建会话，再使用 /goal"
			return true
		}
	}
	if v.deps.Commands == nil || v.deps.Drafts == nil {
		return false
	}
	draft := v.deps.Drafts.SendableDraft(scope, goal.DisplayText)
	intent, err := v.submissionIntent(scope, draft)
	if err != nil {
		v.state.command.hint = err.Error()
		return true
	}
	commands := v.deps.Commands
	target := v.targetFor(scope)
	attempt := submitAttempt{
		paneID: paneID, scopeKey: scope.Key(), target: target, bufferText: draft.Text,
	}
	v.startAttempt(attempt, func(ctx context.Context) (app.SubmitOutcome, error) {
		return commands.SendGoal(ctx, target, goal.Objective, goal.DisplayText, intent, decision)
	})
	return true
}

func (v *View) beginGoalResume(scope contracts.DraftScope) bool {
	if v.deps.Commands == nil || scope.IsRoot() {
		v.state.command.hint = "当前没有可恢复的目标"
		return true
	}
	target := v.targetFor(scope)
	v.state.command.hint = "正在恢复目标…"
	notices := v.state.command.notices
	go func() {
		outcome, err := v.deps.Commands.ResumeGoal(context.Background(), target)
		switch {
		case err != nil:
			notices <- "恢复目标失败：" + err.Error()
		case outcome.Status == app.SubmitAccepted || outcome.Status == app.SubmitNoop:
			notices <- "已恢复目标"
		default:
			detail := outcome.Message
			if detail == "" {
				detail = outcome.ReasonCode
			}
			notices <- "恢复目标被拒绝：" + detail
		}
	}()
	return true
}
