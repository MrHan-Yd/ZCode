package workbench

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND19 会话分享：能力发现、选择、预检、披露确认、发布进度与成功链接。
// 发布/导入状态由 app.ShareController 唯一持有；这里只维护未提交的界面选择。

type shareViewState struct {
	open       bool
	sessionID  string
	title      string
	accessMode contracts.ShareAccessMode
	selectAll  bool
	selected   map[string]bool
	disclosure bool
	capLoading bool
	message    string
	// preflightKey 记录预检时的访问模式/选择/标题；任一变化都要求重新预检。
	preflightKey string

	importOpen bool
	importCode string

	previewOpen bool
	previewCode string

	imported        map[string]*contracts.ImportedShareConversation
	importedPending map[string]bool
	importedErr     map[string]string
}

func newShareViewState() shareViewState {
	return shareViewState{
		accessMode:      contracts.ShareAccessPrivate,
		selectAll:       true,
		selected:        map[string]bool{},
		imported:        map[string]*contracts.ImportedShareConversation{},
		importedPending: map[string]bool{},
		importedErr:     map[string]string{},
	}
}

func (v *View) openShare(sessionID string) {
	if v.deps.Shares == nil {
		v.setActionResult("分享服务未接线。", true)
		return
	}
	state := &v.state.share
	state.open = true
	state.sessionID = sessionID
	state.title = v.conversationTitle(sessionID)
	state.selectAll = true
	state.selected = map[string]bool{}
	state.disclosure = false
	state.message = ""
	state.preflightKey = ""
	v.deps.Shares.ClearResult()
	if v.deps.Shares.State().Capabilities == nil && !state.capLoading {
		state.capLoading = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_, _ = v.deps.Shares.Capabilities(ctx)
			state.capLoading = false
			v.redraw()
		}()
	}
}

func (v *View) conversationTitle(sessionID string) string {
	for _, item := range v.deps.Tasks.Snapshot(contracts.TaskListQuery{Kind: contracts.TaskListTimeline}).Items {
		if item.TaskID == sessionID {
			return item.Title
		}
	}
	if id := shortID(sessionID); id != "" {
		return "会话 " + id
	}
	return "会话分享"
}

func (v *View) shareToolbar(c *ui.Context, palette theme.Palette, sessionID string, focused bool) {
	if !focused || v.deps.Commands == nil {
		return
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		if v.deps.Shares != nil {
			if controls.Button(c, controls.ButtonOptions{
				Label: "分享", Name: "分享会话", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.openShare(sessionID)
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "导入分享", Name: "导入分享", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.state.share.importOpen = true
				v.state.share.message = ""
			}
		}
		ui.Column(c).Fill()
	})
	v.sharedContextNotice(c, palette, sessionID)
}

func (v *View) sharedContextNotice(c *ui.Context, palette theme.Palette, sessionID string) {
	if v.deps.Commands == nil {
		return
	}
	shared := v.deps.Commands.SharedContextImport(sessionID)
	if shared == nil {
		return
	}
	status := string(shared.Status)
	if shared.Legacy {
		status = "legacy"
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		v.hint(c, palette, fmt.Sprintf("导入分享：%s（%s）", shared.Title, status))
		ui.Column(c).Fill()
		if shared.Attachable() {
			if controls.Button(c, controls.ButtonOptions{
				Label: "丢弃导入上下文", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.discardSharedContext(sessionID, shared.ContextID)
			}
		}
	})
}

func (v *View) discardSharedContext(sessionID, contextID string) {
	target, err := v.actionTarget(sessionID)
	if err != nil {
		v.setActionResult(err.Error(), true)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		outcome, err := v.deps.Commands.DiscardSharedContext(ctx, target, contextID)
		if err != nil {
			v.setActionResult("丢弃上下文失败："+err.Error(), true)
		} else if outcome.Status == app.SubmitAccepted || outcome.Status == app.SubmitNoop {
			v.setActionResult("已丢弃导入上下文。", false)
			if v.deps.Shares != nil {
				v.deps.Shares.InvalidateImportedConversation(contextID)
			}
		} else {
			v.reportActionOutcome(outcome, "丢弃上下文")
		}
		v.redraw()
	}()
}

func (v *View) shareDialogs(c *ui.Context, palette theme.Palette) {
	state := &v.state.share
	v.shareComposeDialog(c, palette, state)
	v.shareImportDialog(c, palette, state)
	v.sharePreviewDialog(c, palette, state)
}

func (v *View) shareComposeDialog(c *ui.Context, palette theme.Palette, state *shareViewState) {
	if v.deps.Shares == nil {
		return
	}
	shareState := v.deps.Shares.State()
	controls.Dialog(c, controls.DialogOptions{
		Open: &state.open, Title: "分享会话", Palette: &palette,
	}, func() {
		ui.Column(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.TextArea(c, &state.title).FillWidth().Height(44)
			v.shareAccessModes(c, palette, state, &shareState)
			v.shareSelection(c, palette, state)
			if shareState.Preflight != nil {
				v.sharePreflightSummary(c, palette, shareState.Preflight)
			}
			disclosure := "同意披露检查（不含密钥检测保证）"
			if state.disclosure {
				disclosure = "已确认披露检查"
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: disclosure, Variant: controls.ButtonSecondary,
				ParentRadius: tokens.RadiusMD, Palette: &palette,
			}) {
				state.disclosure = !state.disclosure
			}
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				if controls.Button(c, controls.ButtonOptions{
					Label: "预检", Name: "分享预检", Disabled: shareState.PreflightBusy,
					ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					v.runSharePreflight(state)
				}
				if controls.Button(c, controls.ButtonOptions{
					Label: "发布", Name: "发布分享", Variant: controls.ButtonPrimary,
					Disabled: !v.canPublishShare(state, shareState), Loading: shareState.PublishBusy,
					ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					v.publishShare(state)
				}
				if controls.Button(c, controls.ButtonOptions{
					Label: "关闭", ParentRadius: tokens.RadiusMD, Palette: &palette,
				}) {
					state.open = false
				}
			})
			v.shareResult(c, palette, state, &shareState)
		})
	})
}
