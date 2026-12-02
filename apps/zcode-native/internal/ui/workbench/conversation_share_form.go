package workbench

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func (v *View) shareAccessModes(c *ui.Context, palette theme.Palette, state *shareViewState, shareState *app.ShareState) {
	modes := []contracts.ShareAccessMode{
		contracts.ShareAccessPrivate,
		contracts.ShareAccessPublicReadonly,
		contracts.ShareAccessPublicImportable,
	}
	if shareState.Capabilities != nil {
		modes = shareState.Capabilities.AccessModes
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		for _, mode := range modes {
			variant := controls.ButtonSecondary
			if mode == state.accessMode {
				variant = controls.ButtonPrimary
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: contracts.ShareAccessModeLabel(mode), Variant: variant,
				Disabled:     shareState.Capabilities == nil,
				ParentRadius: tokens.RadiusMD, Palette: &palette,
			}) {
				state.accessMode = mode
			}
		}
	})
	if shareState.Capabilities == nil {
		v.hint(c, palette, "正在读取分享能力…")
	}
}

func (v *View) shareSelection(c *ui.Context, palette theme.Palette, state *shareViewState) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		allVariant, pickVariant := controls.ButtonSecondary, controls.ButtonSecondary
		if state.selectAll {
			allVariant = controls.ButtonPrimary
		} else {
			pickVariant = controls.ButtonPrimary
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "整个会话", Variant: allVariant, ParentRadius: tokens.RadiusMD, Palette: &palette,
		}) {
			state.selectAll = true
		}
		if controls.Button(c, controls.ButtonOptions{
			Label: "按轮选择", Variant: pickVariant, ParentRadius: tokens.RadiusMD, Palette: &palette,
		}) {
			state.selectAll = false
		}
	})
	if state.selectAll || v.deps.Commands == nil {
		return
	}
	rows, _, _ := v.deps.Commands.ConversationRows(state.sessionID)
	turns := buildConversationTurns(rows, state.sessionID)
	ui.Scroll(c).FillWidth().Height(180).Children(func() {
		ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			for _, turn := range turns {
				productTurnID := turnProductTurnID(turn)
				if productTurnID == "" {
					continue
				}
				mark := "○"
				if state.selected[productTurnID] {
					mark = "●"
				}
				label := mark + " " + truncateRunes(turnSnippet(turn), 60)
				if controls.Button(c, controls.ButtonOptions{
					Label: label, ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					state.selected[productTurnID] = !state.selected[productTurnID]
				}
			}
		})
	})
}

func (v *View) sharePreflightSummary(c *ui.Context, palette theme.Palette, preflight *contracts.SharePreflight) {
	if len(preflight.Blocking) > 0 {
		v.hint(c, palette, "阻断项：")
		for _, issue := range preflight.Blocking {
			v.hint(c, palette, "· "+issue.Describe())
		}
	}
	if len(preflight.Warnings) > 0 {
		v.hint(c, palette, "警告（可跳过）：")
		for _, issue := range preflight.Warnings {
			v.hint(c, palette, "· "+issue.Describe())
		}
	}
	if len(preflight.Blocking) == 0 {
		v.hint(c, palette, "预检通过，可以发布。")
	}
}

func (v *View) shareResult(c *ui.Context, palette theme.Palette, state *shareViewState, shareState *app.ShareState) {
	if shareState.PublishProgress != nil {
		progress := shareState.PublishProgress
		v.hint(c, palette, fmt.Sprintf("发布中：%s · 结果物 %d/%d",
			progress.Phase, progress.CompletedArtifacts, progress.TotalArtifacts))
	}
	if shareState.Failure != nil {
		v.hint(c, palette, "发布失败："+shareState.Failure.Describe())
		for _, issue := range shareState.Failure.Issues {
			v.hint(c, palette, "· "+issue.Describe())
		}
	}
	if shareState.Record != nil {
		ui.Text(c, shareState.Record.ShareURL).FillWidth().Selectable()
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if controls.Button(c, controls.ButtonOptions{
				Label: "复制链接", ParentRadius: tokens.RadiusMD, Palette: &palette,
			}) {
				v.state.conversation.copyText = shareState.Record.ShareURL
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "只读预览", ParentRadius: tokens.RadiusMD, Palette: &palette,
			}) {
				state.previewOpen = true
				state.previewCode = shareState.Record.ShareCode
				v.runSharePreview(state)
			}
		})
	}
	if state.message != "" {
		v.hint(c, palette, state.message)
	}
}

func (v *View) canPublishShare(state *shareViewState, shareState app.ShareState) bool {
	if shareState.Record != nil || shareState.PublishBusy || !state.disclosure {
		return false
	}
	if shareState.Capabilities == nil || !shareState.Capabilities.SupportsAccessMode(state.accessMode) {
		return false
	}
	if shareState.Preflight == nil || !shareState.Preflight.CanPublish() {
		return false
	}
	if strings.TrimSpace(state.title) == "" {
		return false
	}
	if !state.selectAll && len(state.selected) == 0 {
		return false
	}
	return state.preflightKey != "" && state.preflightKey == shareFingerprint(state)
}

// shareFingerprint 绑定预检与当前选择；任一字段变化都必须重新预检。
func shareFingerprint(state *shareViewState) string {
	ids := make([]string, 0, len(state.selected))
	for id, chosen := range state.selected {
		if chosen {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return strings.Join([]string{
		string(state.accessMode), strings.TrimSpace(state.title),
		fmt.Sprint(state.selectAll), strings.Join(ids, "\x00"),
	}, "\x01")
}

func (v *View) shareParams(state *shareViewState) (contracts.PublishParams, error) {
	target, err := v.actionTarget(state.sessionID)
	if err != nil {
		return contracts.PublishParams{}, err
	}
	selection := contracts.NewShareSelectionAll()
	if !state.selectAll {
		ids := make([]string, 0, len(state.selected))
		for id, chosen := range state.selected {
			if chosen {
				ids = append(ids, id)
			}
		}
		selection, err = contracts.NewShareSelectionProductTurns(ids)
		if err != nil {
			return contracts.PublishParams{}, err
		}
	}
	return contracts.PublishParams{
		Target: contracts.ShareWorkspaceTarget{
			WorkspacePath: target.WorkspacePath, WorkspaceIdentity: target.WorkspaceIdentity,
			RemoteSessionID: target.RemoteSessionID, SessionID: target.SessionID,
		},
		Title: state.title, AccessMode: state.accessMode, Selection: selection,
		ClientRequestID: app.NewRequestID(), DisclosureAcceptedAt: time.Now().UnixMilli(),
		Locale: "zh-CN",
	}, nil
}

func (v *View) runSharePreflight(state *shareViewState) {
	params, err := v.shareParams(state)
	if err != nil {
		state.message = err.Error()
		return
	}
	state.message = "正在预检…"
	fingerprint := shareFingerprint(state)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		_, err := v.deps.Shares.Preflight(ctx, contracts.PreflightParams{
			Target: params.Target, Selection: params.Selection,
		})
		if err != nil {
			state.message = "预检失败：" + contracts.ParseShareFailure(err).Describe()
		} else {
			state.message = ""
			state.preflightKey = fingerprint
		}
		v.redraw()
	}()
}

func (v *View) publishShare(state *shareViewState) {
	params, err := v.shareParams(state)
	if err != nil {
		state.message = err.Error()
		return
	}
	state.message = "正在发布…"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		_, err := v.deps.Shares.Publish(ctx, params)
		if err != nil {
			state.message = "发布失败：" + contracts.ParseShareFailure(err).Describe()
		} else {
			state.message = ""
		}
		v.redraw()
	}()
}

func turnProductTurnID(turn conversationTurn) string {
	if turn.Header != nil && strings.TrimSpace(turn.Header.ProductTurnID) != "" {
		return turn.Header.ProductTurnID
	}
	for _, row := range turn.Inputs {
		if strings.TrimSpace(row.ProductTurnID) != "" {
			return row.ProductTurnID
		}
	}
	if turn.Final != nil {
		return strings.TrimSpace(turn.Final.ProductTurnID)
	}
	return ""
}

func turnSnippet(turn conversationTurn) string {
	for _, row := range turn.Inputs {
		if text := strings.TrimSpace(row.BodyText()); text != "" {
			return firstMeaningfulLine(text)
		}
	}
	if turn.Final != nil {
		return firstMeaningfulLine(turn.Final.BodyText())
	}
	return "(空轮次)"
}
