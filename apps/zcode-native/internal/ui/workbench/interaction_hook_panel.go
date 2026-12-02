package workbench

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND16 Hook 软门禁提示条与内联信任审查。
// Hook 审查不降级成通用问答弹层；信任只接受当前不可变请求中的 reviewItemId。

func firstHookInteraction(interactions []contracts.PendingInteraction) *contracts.PendingInteraction {
	for index := range interactions {
		if interactions[index].HookReview != nil {
			return &interactions[index]
		}
	}
	return nil
}

func (v *View) hookBanner(c *ui.Context, palette theme.Palette, target contracts.AttachmentTarget, admission *contracts.WorkspaceHookAdmission, review *contracts.PendingInteraction) {
	if admission == nil || admission.PendingCount <= 0 {
		return
	}
	key := hookDismissKey(target.SessionID, admission.BundleDigest)
	if v.state.interaction.hookDismissed[key] {
		return
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		v.hint(c, palette, fmt.Sprintf("工作区 Hook 等待信任（%d 项）", admission.PendingCount))
		ui.Column(c).Fill()
		if controls.Button(c, controls.ButtonOptions{
			Label: "去审核", Variant: controls.ButtonPrimary,
			ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.state.interaction.reviewOpen = true
			v.state.interaction.awaitingReview = review == nil
			if review == nil {
				v.requestHookReview(target, admission)
			}
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "忽略", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.state.interaction.hookDismissed[key] = true
		}
	})
}

func hookDismissKey(sessionID, bundleDigest string) string {
	return sessionID + "\x00" + bundleDigest
}

func (v *View) requestHookReview(target contracts.AttachmentTarget, admission *contracts.WorkspaceHookAdmission) {
	identity := strings.TrimSpace(admission.WorkspaceIdentity)
	if identity == "" {
		identity = target.WorkspaceIdentity
	}
	commands := v.deps.Commands
	noticeKey := "hook-request:" + target.SessionID
	v.runInteraction(noticeKey, func(ctx context.Context) (app.InteractionOutcome, error) {
		return commands.RequestWorkspaceHookReview(ctx, target, identity, admission.BundleDigest)
	})
}

func (v *View) hookReviewDialog(c *ui.Context, palette theme.Palette, target contracts.AttachmentTarget, review *contracts.PendingInteraction) {
	if review == nil {
		if !v.state.interaction.awaitingReview {
			// 信任成功后投影移除请求：关闭本地审查面板，不反过来改交互事实。
			v.state.interaction.reviewOpen = false
			return
		}
		open := true
		controls.Dialog(c, controls.DialogOptions{
			Open: &open, Title: "工作区 Hook 信任审查", Palette: &palette,
		}, func() {
			v.hint(c, palette, "正在等待会话提供审查请求…")
			v.interactionNoticeText(c, palette, "hook-request:"+target.SessionID)
			if controls.Button(c, controls.ButtonOptions{
				Label: "关闭", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.state.interaction.reviewOpen = false
				v.state.interaction.awaitingReview = false
			}
		})
		return
	}
	payload := review.HookReview
	if v.state.interaction.reviewKey != review.InteractionID {
		v.state.interaction.reviewKey = review.InteractionID
		v.state.interaction.hookSelected = map[string]bool{}
		v.state.interaction.awaitingReview = false
	}
	open := true
	controls.Dialog(c, controls.DialogOptions{
		Open: &open, Title: "工作区 Hook 信任审查", Palette: &palette,
	}, func() {
		v.hookReviewBody(c, palette, target, *payload, review.InteractionID)
	})
}

func (v *View) hookReviewBody(c *ui.Context, palette theme.Palette, target contracts.AttachmentTarget, review contracts.WorkspaceHookReview, interactionID string) {
	busy := v.interactionBusy(interactionID)
	ui.Column(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		v.hint(c, palette, "工作区 Hook 会执行代码。请只信任你确认过的 Hook。")
		ui.Text(c, review.WorkspaceLabel).Bold().
			TextColor(palette.MustColor(tokens.ColorForeground))
		v.hint(c, palette, fmt.Sprintf("%d 项 Hook · %d 个事件 · %d 项待信任",
			review.Summary.HookCount, review.Summary.EventCount, review.Summary.PendingCount))
		ui.Scroll(c).MaxHeight(320).Children(func() {
			ui.Column(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				for _, item := range review.Items {
					item := item
					ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
						ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
							ui.Text(c, item.DisplayName).Bold().
								TextColor(palette.MustColor(tokens.ColorForeground))
							ui.Text(c, string(item.Event)).
								FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
								TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
							ui.Column(c).Fill()
							label := "选择"
							variant := controls.ButtonSecondary
							if v.state.interaction.hookSelected[item.ReviewItemID] {
								label = "已选择"
								variant = controls.ButtonPrimary
							}
							if controls.Button(c, controls.ButtonOptions{
								Label: label, Variant: variant, Disabled: busy,
								ParentRadius: tokens.RadiusLG, Palette: &palette,
							}) {
								v.state.interaction.hookSelected[item.ReviewItemID] =
									!v.state.interaction.hookSelected[item.ReviewItemID]
							}
							if item.Editable {
								toggleLabel := "停用"
								if !item.ConfiguredEnabled {
									toggleLabel = "启用"
								}
								if controls.Button(c, controls.ButtonOptions{
									Label: toggleLabel, Disabled: busy,
									ParentRadius: tokens.RadiusLG, Palette: &palette,
								}) {
									v.toggleHookItem(target, review, item, interactionID)
								}
							}
							if !item.Trustable() {
								v.hint(c, palette, hookTrustStateLabel(item.TrustState))
							}
						})
						v.hint(c, palette, truncateRunes(item.DisplayCommand, 160))
						v.hint(c, palette, item.SourcePath)
					})
				}
			})
		})
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if controls.Button(c, controls.ButtonOptions{
				Label: "全选待信任", Disabled: busy, ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				for _, item := range review.Items {
					if item.Trustable() {
						v.state.interaction.hookSelected[item.ReviewItemID] = true
					}
				}
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "信任所选", Variant: controls.ButtonPrimary, Disabled: busy,
				ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.trustSelectedHooks(target, review, interactionID)
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "撤销所选信任", Variant: controls.ButtonDestructive, Disabled: busy,
				ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.revokeSelectedHooks(target, review, interactionID)
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "关闭", Disabled: busy, ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.state.interaction.reviewOpen = false
				v.state.interaction.reviewKey = ""
			}
		})
		if busy {
			v.hint(c, palette, "正在提交…")
		}
		v.interactionNoticeText(c, palette, interactionID)
	})
}

func (v *View) selectedHookIDs() []string {
	ids := make([]string, 0, len(v.state.interaction.hookSelected))
	for id, selected := range v.state.interaction.hookSelected {
		if selected {
			ids = append(ids, id)
		}
	}
	return ids
}

func (v *View) trustSelectedHooks(target contracts.AttachmentTarget, review contracts.WorkspaceHookReview, interactionID string) {
	trustable := make([]string, 0, len(review.Items))
	for _, item := range review.Items {
		if item.Trustable() && v.state.interaction.hookSelected[item.ReviewItemID] {
			trustable = append(trustable, item.ReviewItemID)
		}
	}
	if len(trustable) == 0 {
		v.state.interaction.notices[interactionID] = "至少选择一个待信任的 Hook（已持久信任的项请使用撤销）。"
		return
	}
	commands := v.deps.Commands
	v.runInteraction(interactionID, func(ctx context.Context) (app.InteractionOutcome, error) {
		return commands.RespondWorkspaceHookReview(ctx, target, review, trustable)
	})
}

// toggleHookItem 启停单个审查项；投影刷新 ConfiguredEnabled，UI 不自行改状态。
func (v *View) toggleHookItem(target contracts.AttachmentTarget, review contracts.WorkspaceHookReview, item contracts.HookReviewItem, interactionID string) {
	commands := v.deps.Commands
	noticeKey := "hook-toggle:" + interactionID + ":" + item.ReviewItemID
	enabled := !item.ConfiguredEnabled
	v.runInteraction(noticeKey, func(ctx context.Context) (app.InteractionOutcome, error) {
		return commands.ToggleWorkspaceHookReviewItem(ctx, target, review, item.ReviewItemID, enabled)
	})
}

func (v *View) revokeSelectedHooks(target contracts.AttachmentTarget, review contracts.WorkspaceHookReview, interactionID string) {
	ids := v.selectedHookIDs()
	if len(ids) == 0 {
		v.state.interaction.notices[interactionID] = "至少选择一个要撤销的 Hook。"
		return
	}
	payload, err := contracts.NewRevokeWorkspaceHookTrustPayload(review, ids)
	if err != nil {
		v.state.interaction.notices[interactionID] = err.Error()
		return
	}
	commands := v.deps.Commands
	v.runInteraction(interactionID, func(ctx context.Context) (app.InteractionOutcome, error) {
		return commands.RevokeWorkspaceHookTrust(ctx, target, payload)
	})
}

func hookTrustStateLabel(state string) string {
	switch state {
	case "pending_trust":
		return "待信任"
	case "trusted_persistent":
		return "已持久信任"
	case "revoked":
		return "已撤销"
	case "stale_digest":
		return "摘要已变化"
	case "blocked_untrusted":
		return "被信任策略阻断"
	case "blocked_policy":
		return "被策略阻断"
	default:
		return "无需信任"
	}
}
