package workbench

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND16 交互弹层：permission、简单 userInput、elicitation/AskUserQuestion 与 Plan 审批。
// 渲染只读投影；提交一律回到 SessionCommandController。

func (v *View) interactionLayer(c *ui.Context, palette theme.Palette) {
	if v.deps.Commands == nil {
		return
	}
	target, ok := v.focusedSessionTarget()
	if !ok {
		return
	}
	v.drainInteractionResults()
	interactions := v.deps.Commands.PendingInteractions(target.SessionID)
	pending := firstDialogInteraction(interactions)
	if pending == nil {
		// 普通交互优先；Hook 审查面板在没有阻塞问答时才弹出，避免两个模态重叠。
		if v.state.interaction.reviewOpen {
			v.hookReviewDialog(c, palette, target, firstHookInteraction(interactions))
		}
		return
	}
	v.resetInteractionDraft(pending)
	open := true
	controls.Dialog(c, controls.DialogOptions{
		Open: &open, Title: interactionTitle(*pending), Palette: &palette,
	}, func() {
		v.interactionBody(c, palette, target, *pending)
	})
}

func firstDialogInteraction(interactions []contracts.PendingInteraction) *contracts.PendingInteraction {
	for index := range interactions {
		if interactions[index].IsDialog() {
			return &interactions[index]
		}
	}
	return nil
}

func interactionTitle(p contracts.PendingInteraction) string {
	if p.Permission != nil {
		name := strings.TrimSpace(p.Permission.ToolName)
		if name == "" {
			name = "工具"
		}
		return "权限请求 · " + name
	}
	if p.UserInput != nil {
		switch {
		case p.UserInput.IsPlanApproval():
			return "计划审批"
		case p.UserInput.IsAskUserQuestion():
			return "需要你的选择"
		default:
			return "需要输入"
		}
	}
	return "交互请求"
}

func (v *View) interactionBody(c *ui.Context, palette theme.Palette, target contracts.AttachmentTarget, p contracts.PendingInteraction) {
	if p.AutoResolution != nil && p.AutoResolution.State == contracts.AutoResolutionVisibleCountdown {
		remaining := p.AutoResolution.Remaining(time.Now())
		v.hint(c, palette, fmt.Sprintf("将在 %d 秒后自动处理；任意操作可暂停。", int(remaining.Seconds())))
	}
	switch {
	case p.Permission != nil:
		v.permissionBody(c, palette, target, p)
	case p.UserInput != nil && p.UserInput.HasQuestions():
		v.elicitationBody(c, palette, target, p)
	case p.UserInput != nil:
		v.simpleUserInputBody(c, palette, target, p)
	default:
		v.hint(c, palette, "该交互当前没有可展示的输入面。")
	}
}

func (v *View) permissionBody(c *ui.Context, palette theme.Palette, target contracts.AttachmentTarget, p contracts.PendingInteraction) {
	request := p.Permission
	busy := v.interactionBusy(p.InteractionID)
	ui.Column(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, request.Summary).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground))
		if request.Origin != nil {
			origin := "来自子代理"
			if strings.TrimSpace(request.Origin.AgentType) != "" {
				origin += " · " + request.Origin.AgentType
			}
			v.hint(c, palette, origin)
		}
		if detail := compactInteractionJSON(request.Detail, 1200); detail != "" {
			ui.Scroll(c).MaxHeight(220).Children(func() {
				v.hint(c, palette, detail)
			})
		}
		if request.FreeText {
			controls.TextArea(c, v.state.interaction.feedback, controls.InputOptions{
				Label: "拒绝原因或修改意见（可选）", Placeholder: "选择拒绝/自定义时随应答提交",
				MinLines: 2, MaxLines: 4, ParentRadius: tokens.RadiusLG, Palette: &palette,
			})
		}
		options := append([]contracts.PermissionOption(nil), request.Options...)
		if request.FullAccessOption != nil {
			options = append(options, *request.FullAccessOption)
		}
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			for _, option := range options {
				option := option
				variant := controls.ButtonSecondary
				if option.Kind == contracts.PermissionAllowOnce || option.Kind == contracts.PermissionAllowAlways {
					variant = controls.ButtonPrimary
				}
				if option.Kind == contracts.PermissionDeny {
					variant = controls.ButtonDestructive
				}
				label := strings.TrimSpace(option.Label)
				if label == "" {
					label = string(option.Kind)
				}
				if controls.Button(c, controls.ButtonOptions{
					Label: label, Name: label, Variant: variant, Disabled: busy,
					Tooltip: permissionOptionTooltip(option), ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					v.answerPermission(target, p, option)
				}
			}
		})
		if busy {
			v.hint(c, palette, "正在提交…")
		}
		v.interactionNoticeText(c, palette, p.InteractionID)
	})
}

func permissionOptionTooltip(option contracts.PermissionOption) string {
	switch option.Kind {
	case contracts.PermissionAllowOnce:
		return "仅本次允许"
	case contracts.PermissionAllowAlways:
		return "持久允许此规则"
	case contracts.PermissionDeny:
		return "拒绝本次请求"
	default:
		return "自定义授权或附加反馈"
	}
}

func (v *View) answerPermission(target contracts.AttachmentTarget, p contracts.PendingInteraction, option contracts.PermissionOption) {
	answer := contracts.InteractionAnswer{OptionID: option.OptionID}
	feedback := strings.TrimSpace(v.state.interaction.feedback.String())
	if p.Permission.FreeText && feedback != "" &&
		(option.Kind == contracts.PermissionDeny || option.Kind == contracts.PermissionCustom) {
		answer.FreeText = feedback
	}
	v.ensureSnoozed(target, p)
	commands := v.deps.Commands
	interactionID := p.InteractionID
	v.runInteraction(interactionID, func(ctx context.Context) (app.InteractionOutcome, error) {
		return commands.ResolveInteraction(ctx, target, interactionID, answer)
	})
}

func (v *View) simpleUserInputBody(c *ui.Context, palette theme.Palette, target contracts.AttachmentTarget, p contracts.PendingInteraction) {
	request := p.UserInput
	busy := v.interactionBusy(p.InteractionID)
	ui.Column(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, request.Prompt).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground))
		if request.Sensitive {
			v.hint(c, palette, "敏感输入：不会写入草稿或命令账本。")
		}
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			for _, option := range request.Options {
				option := option
				if controls.Button(c, controls.ButtonOptions{
					Label: option.Label, Name: option.Label, Disabled: busy,
					ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					v.ensureSnoozed(target, p)
					answer := contracts.InteractionAnswer{OptionID: option.OptionID}
					v.submitAnswer(target, p, answer)
				}
			}
		})
		if request.FreeText {
			controls.TextArea(c, v.state.interaction.freeText, controls.InputOptions{
				Label: "回答", Placeholder: "输入后提交", MinLines: 2, MaxLines: 6,
				ParentRadius: tokens.RadiusLG, Palette: &palette,
			})
			if controls.Button(c, controls.ButtonOptions{
				Label: "提交", Disabled: busy, ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				text := strings.TrimSpace(v.state.interaction.freeText.String())
				if text != "" {
					v.ensureSnoozed(target, p)
					v.submitAnswer(target, p, contracts.InteractionAnswer{FreeText: text})
				}
			}
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "取消", Disabled: busy, ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.submitAnswer(target, p, contracts.InteractionAnswer{Action: contracts.InteractionActionCancel})
		}
		if busy {
			v.hint(c, palette, "正在提交…")
		}
		v.interactionNoticeText(c, palette, p.InteractionID)
	})
}

func (v *View) elicitationBody(c *ui.Context, palette theme.Palette, target contracts.AttachmentTarget, p contracts.PendingInteraction) {
	request := p.UserInput
	questions := request.Questions
	busy := v.interactionBusy(p.InteractionID)
	if v.state.interaction.questionIndex < 0 || v.state.interaction.questionIndex >= len(questions) {
		v.state.interaction.questionIndex = 0
	}
	index := v.state.interaction.questionIndex
	question := questions[index]
	last := index == len(questions)-1
	ui.Column(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		if strings.TrimSpace(request.Prompt) != "" {
			v.hint(c, palette, request.Prompt)
		}
		if strings.TrimSpace(question.Header) != "" {
			ui.Text(c, question.Header).Bold().
				TextColor(palette.MustColor(tokens.ColorForeground))
		}
		ui.Text(c, question.Question).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground))
		ui.Scroll(c).MaxHeight(260).Children(func() {
			ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
				for _, option := range question.Options {
					option := option
					selected := v.isOptionSelected(question, option.Value)
					label := option.Label
					if selected {
						label = "✓ " + label
					}
					variant := controls.ButtonSecondary
					if selected {
						variant = controls.ButtonPrimary
					}
					if controls.Button(c, controls.ButtonOptions{
						Label: label, Name: label, Variant: variant, Disabled: busy,
						Tooltip: firstLine(option.Description), ParentRadius: tokens.RadiusLG, Palette: &palette,
					}) {
						v.ensureSnoozed(target, p)
						v.selectInteractionOption(p, question, option.Value)
						if !question.MultiSelect {
							if last {
								v.submitElicitation(target, p, questions)
								return
							}
							v.state.interaction.questionIndex = index + 1
						}
					}
				}
			})
		})
		controls.TextArea(c, v.interactionQuestionBuffer(question.Question), controls.InputOptions{
			Label: "自定义答案（可选；与选项同时提交）", Placeholder: "补充说明",
			MinLines: 1, MaxLines: 4, ParentRadius: tokens.RadiusLG, Palette: &palette,
		})
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if index > 0 && controls.Button(c, controls.ButtonOptions{
				Label: "上一题", Disabled: busy, ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.ensureSnoozed(target, p)
				v.state.interaction.questionIndex = index - 1
			}
			nextLabel := "下一题"
			if last {
				nextLabel = "提交"
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: nextLabel, Variant: controls.ButtonPrimary, Disabled: busy,
				ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.ensureSnoozed(target, p)
				if last {
					v.submitElicitation(target, p, questions)
				} else {
					v.state.interaction.questionIndex = index + 1
				}
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "拒绝", Variant: controls.ButtonDestructive, Disabled: busy,
				ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.submitAnswer(target, p, contracts.InteractionAnswer{Action: contracts.InteractionActionDecline})
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "取消", Disabled: busy, ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.submitAnswer(target, p, contracts.InteractionAnswer{Action: contracts.InteractionActionCancel})
			}
		})
		if len(questions) > 1 {
			v.hint(c, palette, fmt.Sprintf("第 %d/%d 题", index+1, len(questions)))
		}
		if busy {
			v.hint(c, palette, "正在提交…")
		}
		v.interactionNoticeText(c, palette, p.InteractionID)
	})
}

func (v *View) submitElicitation(target contracts.AttachmentTarget, p contracts.PendingInteraction, questions []contracts.UserInputQuestion) {
	content := contracts.BuildElicitationContent(questions, v.questionDrafts(questions))
	v.submitAnswer(target, p, contracts.InteractionAnswer{
		Action: contracts.InteractionActionAccept, Content: content,
	})
}

func (v *View) submitAnswer(target contracts.AttachmentTarget, p contracts.PendingInteraction, answer contracts.InteractionAnswer) {
	commands := v.deps.Commands
	interactionID := p.InteractionID
	v.runInteraction(interactionID, func(ctx context.Context) (app.InteractionOutcome, error) {
		return commands.ResolveInteraction(ctx, target, interactionID, answer)
	})
}

func (v *View) interactionNoticeText(c *ui.Context, palette theme.Palette, interactionID string) {
	if notice := v.interactionNotice(interactionID); notice != "" {
		v.hint(c, palette, notice)
	}
}

func compactInteractionJSON(raw json.RawMessage, limit int) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return truncateRunes(text, limit)
	}
	compact := raw
	var buffer bytes.Buffer
	if err := json.Compact(&buffer, raw); err == nil {
		compact = buffer.Bytes()
	}
	return truncateRunes(string(compact), limit)
}

func truncateRunes(value string, limit int) string {
	if limit <= 0 || utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return string(runes[:limit]) + "…"
}

func firstLine(value string) string {
	if index := strings.IndexByte(value, '\n'); index >= 0 {
		return value[:index]
	}
	return value
}
