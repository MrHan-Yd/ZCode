package workbench

import (
	"context"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND15 命令面板：状态条、held 确认条、恢复条与提示文案。

// commandPanel 渲染状态条、held 确认条与恢复条。
func (v *View) commandPanel(c *ui.Context, palette theme.Palette, paneID string, scope contracts.DraftScope, buffer *ui.TextBuffer) {
	commands := v.deps.Commands
	if commands == nil {
		return
	}
	target := v.targetFor(scope)
	if !v.state.interaction.reviewOpen && !scope.IsRoot() && paneID == v.projection().focused {
		if admission := commands.HookAdmission(scope.ScopeID()); admission != nil && admission.PendingCount > 0 {
			v.hookBanner(c, palette, target, admission, firstHookInteraction(commands.PendingInteractions(scope.ScopeID())))
		}
	}
	if outcome, ok := commands.LastOutcome(target); ok {
		v.outcomeRow(c, palette, outcome)
		if outcome.Status == app.SubmitConfirmationRequired && !v.state.command.attempting {
			v.heldQueueConfirm(c, palette, paneID, scope, buffer, outcome)
		}
	}
	var sessionID *string
	if !scope.IsRoot() {
		value := scope.ScopeID()
		sessionID = &value
	}
	for _, entry := range commands.RecoverableFor(target, sessionID) {
		v.recoveryRow(c, palette, target, entry)
	}
	if v.state.command.hint != "" {
		v.hint(c, palette, v.state.command.hint)
	}
}

func (v *View) outcomeRow(c *ui.Context, palette theme.Palette, outcome app.SubmitOutcome) {
	text := sentHint(outcome)
	if outcome.Status != app.SubmitCreated && outcome.Status != app.SubmitAccepted {
		text = failureHint(outcome)
	}
	color := tokens.ColorForegroundSubtle
	switch outcome.Status {
	case app.SubmitAccepted, app.SubmitCreated:
		color = tokens.ColorSuccess
	case app.SubmitRejected, app.SubmitStale, app.SubmitFailed, app.SubmitUnknown:
		color = tokens.ColorDestructive
	}
	ui.Text(c, text).
		FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
		TextColor(palette.MustColor(color))
}

func (v *View) heldQueueConfirm(c *ui.Context, palette theme.Palette, paneID string, scope contracts.DraftScope, buffer *ui.TextBuffer, outcome app.SubmitOutcome) {
	ids := append([]string(nil), outcome.QueueItemIDs...)
	if len(ids) == 0 {
		if state, ok := v.deps.Commands.SessionState(scope.ScopeID()); ok {
			ids = state.Queue.QueueItemIDs()
		}
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, "会话有暂停的队列：").
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		if controls.Button(c, controls.ButtonOptions{
			Label: "清空队列并发送", Name: "清空队列并发送",
			ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			decision := &contracts.HeldQueueDecision{
				Disposition: contracts.HeldQueueClear, ExpectedQueueItemIDs: ids,
			}
			v.beginSubmit(paneID, scope, buffer.String(), decision, "")
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "保留队列并发送", Name: "保留队列并发送",
			ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			decision := &contracts.HeldQueueDecision{
				Disposition: contracts.HeldQueueKeep, ExpectedQueueItemIDs: ids,
			}
			v.beginSubmit(paneID, scope, buffer.String(), decision, "")
		}
	})
}

func (v *View) recoveryRow(c *ui.Context, palette theme.Palette, target contracts.AttachmentTarget, entry contracts.PendingCommand) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, "上次输入未被确认（重启已丢弃）").
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorWarning))
		ui.Column(c).Fill()
		if controls.Button(c, controls.ButtonOptions{
			Label: "重发", Name: "重发未确认输入",
			ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.resendPending(target, entry.CommandID)
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "忽略", Name: "忽略未确认输入",
			ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.deps.Commands.DismissRecovery(target, entry.CommandID)
		}
	})
}

func (v *View) resendPending(target contracts.AttachmentTarget, commandID string) {
	commands := v.deps.Commands
	if commands == nil || v.state.command.attempting {
		return
	}
	notices := v.state.command.notices
	go func() {
		outcome, found, err := commands.Resend(context.Background(), target, commandID)
		switch {
		case err != nil:
			notices <- err.Error()
		case found:
			notices <- sentHint(outcome)
		}
	}()
}

func sentHint(outcome app.SubmitOutcome) string {
	switch outcome.Status {
	case app.SubmitCreated:
		return "已创建会话 " + outcome.SessionID
	case app.SubmitAccepted:
		delivery := string(outcome.Delivery)
		if delivery == "" {
			delivery = "startNow"
		}
		return "已提交（" + delivery + "）"
	default:
		return failureHint(outcome)
	}
}

func failureHint(outcome app.SubmitOutcome) string {
	detail := outcome.ReasonCode
	if outcome.Message != "" {
		detail = outcome.Message
	}
	switch outcome.Status {
	case app.SubmitNoop:
		return "操作已无效果" + detailSuffix(detail)
	case app.SubmitStale:
		return "会话已变化，请重试" + detailSuffix(detail)
	case app.SubmitUnknown:
		return "结果未知，正在对账…"
	default:
		return "发送失败" + detailSuffix(detail)
	}
}

func detailSuffix(detail string) string {
	if strings.TrimSpace(detail) == "" {
		return ""
	}
	return "：" + detail
}
