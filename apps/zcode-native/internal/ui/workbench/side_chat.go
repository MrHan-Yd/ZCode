package workbench

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND19 右侧选区侧聊：child 时间线 + 引用 chip + 最小 composer。
// 发送复用 ND15 命令控制器；模型优先取 child 草稿，其次 child 投影配置（ND20）。

type sideChatViewState struct {
	buffers map[string]*ui.TextBuffer
	status  map[string]string
	busy    map[string]bool
	clear   map[string]string
}

func newSideChatViewState() sideChatViewState {
	return sideChatViewState{
		buffers: map[string]*ui.TextBuffer{},
		status:  map[string]string{},
		busy:    map[string]bool{},
		clear:   map[string]string{},
	}
}

func (v *View) sideChatPanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab) {
	if v.deps.Commands == nil {
		v.hint(c, palette, "发送链路未接线，侧聊只能查看历史。")
		return
	}
	scope, ok := v.sideChatScope(tab)
	if !ok {
		v.hint(c, palette, "找不到侧聊所属工作区。")
		return
	}
	buffer := v.sideChatBuffer(tab.ID)
	if pending := v.state.sideChat.clear[tab.ID]; pending != "" && buffer.String() == pending {
		buffer.Set("")
		delete(v.state.sideChat.clear, tab.ID)
	}
	ui.Column(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, "选区侧聊 · 父会话 "+shortID(tab.ParentSessionID)).Bold().
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		v.draftReferenceChips(c, palette, scope)
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Column(c).Fill().Children(func() {
				controls.TextArea(c, buffer, controls.InputOptions{
					Label:        "侧聊输入",
					Placeholder:  "针对选中内容提问（沿用 child 会话模型）",
					MinLines:     2,
					MaxLines:     6,
					ParentRadius: tokens.RadiusLG,
					Palette:      &palette,
				})
			})
		})
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if controls.Button(c, controls.ButtonOptions{
				Label: "发送", Name: "发送侧聊输入", Variant: controls.ButtonPrimary,
				Disabled:     v.state.sideChat.busy[tab.ID],
				ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.sendSideChat(tab, scope, buffer)
			}
			ui.Column(c).Fill()
		})
		if status := v.state.sideChat.status[tab.ID]; status != "" {
			v.hint(c, palette, status)
		}
		v.conversationTimeline(c, palette, "side:"+tab.ID, false, tab.SessionID)
	})
}

func (v *View) sideChatScope(tab contracts.SidePaneTab) (contracts.DraftScope, bool) {
	for _, scope := range v.deps.Workspaces.Scopes() {
		if scope.Key() != tab.WorkspaceKey {
			continue
		}
		return contracts.NewDraftScope(contracts.PaneWorkspaceScope{
			WorkspacePath:     scope.WorkspacePath,
			WorkspaceIdentity: scope.WorkspaceIdentity,
		}, tab.SessionID), true
	}
	if scope, ok := v.activePaneScope(); ok && scope.Key() == tab.WorkspaceKey {
		return contracts.NewDraftScope(scope, tab.SessionID), true
	}
	return contracts.DraftScope{}, false
}

func (v *View) sideChatBuffer(tabID string) *ui.TextBuffer {
	if v.state.sideChat.buffers == nil {
		v.state.sideChat.buffers = map[string]*ui.TextBuffer{}
	}
	buffer, ok := v.state.sideChat.buffers[tabID]
	if !ok {
		buffer = ui.NewTextBuffer("")
		v.state.sideChat.buffers[tabID] = buffer
	}
	return buffer
}

func (v *View) sendSideChat(tab contracts.SidePaneTab, scope contracts.DraftScope, buffer *ui.TextBuffer) {
	commands := v.deps.Commands
	text := buffer.String()
	if commands == nil {
		return
	}
	if strings.TrimSpace(text) == "" {
		return
	}
	var sendText string
	if v.deps.Drafts != nil {
		draft := v.deps.Drafts.SendableDraft(scope, text)
		intent, err := v.submissionIntent(scope, draft)
		if err != nil {
			v.state.sideChat.status[tab.ID] = err.Error()
			return
		}
		sendText = draft.Text
		var contextRefs []contracts.SharedContextRef
		if shared := commands.SharedContextImport(tab.SessionID); shared != nil && shared.Attachable() {
			if reference, refErr := contracts.NewSharedContextRef(shared.ContextID); refErr == nil {
				contextRefs = append(contextRefs, reference)
			}
		}
		target := contracts.AttachmentTarget{
			WorkspacePath:     scope.WorkspacePath,
			WorkspaceIdentity: scope.WorkspaceIdentity,
			RemoteSessionID:   scope.RemoteSessionID,
			SessionID:         tab.SessionID,
		}
		v.state.sideChat.busy[tab.ID] = true
		v.state.sideChat.status[tab.ID] = "正在发送…"
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			outcome, err := commands.Submit(ctx, app.SubmitRequest{
				Target: target, Text: sendText, Intent: intent, ContextRefs: contextRefs,
			})
			if err != nil {
				v.state.sideChat.status[tab.ID] = "发送失败：" + err.Error()
			} else {
				switch outcome.Status {
				case app.SubmitCreated, app.SubmitAccepted:
					v.state.sideChat.status[tab.ID] = "已发送"
					v.state.sideChat.clear[tab.ID] = text
				case app.SubmitUnknown:
					v.state.sideChat.status[tab.ID] = "结果未知，请对账后重试"
				default:
					message := outcome.Message
					if message == "" {
						message = string(outcome.Status)
					}
					v.state.sideChat.status[tab.ID] = "发送被拒绝：" + message
				}
			}
			v.state.sideChat.busy[tab.ID] = false
			v.redraw()
		}()
		return
	}
	v.state.sideChat.status[tab.ID] = "草稿存储不可用，无法发送。"
}
