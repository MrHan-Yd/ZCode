package workbench

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// 草稿输入是 ND11/ND12 的 composer 界面：按活动 workspace 的 Root scope 恢复/
// 保存正文，编辑器基座提供选区、撤销/重做、自动高度与粘贴；发送端口由 ND15 接线。
// mention、结构化引用与富文本样式随 ND13/ND17，这里不伪造。

type draftBufferState struct {
	buffer        *ui.TextBuffer
	key           string
	version       uint64
	revision      uint64
	composing     bool
	pasteRejected bool
}

func (v *View) draftScopeFor(paneID, sessionID string) (contracts.DraftScope, bool) {
	scope, ok := v.activePaneScope()
	if !ok {
		return contracts.DraftScope{}, false
	}
	if v.deps.Layout != nil {
		if binding, exists := v.deps.Layout.PaneLayout().Panes[paneID]; exists &&
			binding.SessionID == sessionID && binding.WorkspaceScope.Validate() == nil {
			scope = binding.WorkspaceScope
		} else {
			for _, group := range v.deps.Layout.Groups().Groups {
				if binding, found := group.PaneBinding(paneID); found &&
					binding.SessionID == sessionID && binding.WorkspaceScope.Validate() == nil {
					scope = binding.WorkspaceScope
					break
				}
			}
		}
	}
	return contracts.NewDraftScope(scope, sessionID), true
}

// syncDraftBuffer 让视图缓冲区与控制器草稿保持一致。
//
// 缓冲区版本变化表示本地输入，写入当前 scope；控制器 revision 变化表示外部更新
// （导入、提升、转移），在没有本地未同步输入时刷新显示。
func (v *View) syncDraftBuffer(scope contracts.DraftScope) *ui.TextBuffer {
	drafts := v.deps.Drafts
	if drafts == nil {
		return nil
	}
	key := scope.Key()
	if v.state.draft.buffer == nil || v.state.draft.key != key {
		draft, revision, _ := drafts.SnapshotWithRevision(scope)
		buffer := ui.NewTextBuffer(draft.Text)
		v.state.draft = draftBufferState{
			buffer:   buffer,
			key:      key,
			version:  buffer.Version(),
			revision: revision,
		}
		return buffer
	}
	buffer := v.state.draft.buffer
	if buffer.Version() != v.state.draft.version {
		text := buffer.String()
		drafts.Update(scope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
			draft.Text = text
			return draft
		})
		v.state.draft.version = buffer.Version()
		v.state.draft.revision = drafts.Revision(scope)
		return buffer
	}
	if revision := drafts.Revision(scope); revision != v.state.draft.revision {
		draft, current, _ := drafts.SnapshotWithRevision(scope)
		if draft.Text != buffer.String() {
			buffer.Set(draft.Text)
		}
		v.state.draft.version = buffer.Version()
		v.state.draft.revision = current
	}
	return buffer
}

func (v *View) draftInput(c *ui.Context, palette theme.Palette, paneID, sessionID string, focused bool) {
	scope, ok := v.draftScopeFor(paneID, sessionID)
	if !ok {
		v.hint(c, palette, "打开工作区后可编辑草稿。")
		return
	}
	buffer := v.syncDraftBuffer(scope)
	if buffer == nil {
		v.hint(c, palette, "草稿存储不可用，本次运行的输入不会保存。")
		return
	}
	v.drainCommandEvents(scope, buffer)
	if !scope.IsRoot() {
		v.watchSession(v.targetFor(scope))
	}
	v.statusPanel(c, palette, paneID, scope, sessionID, focused)
	var input ui.Element
	column := ui.Column(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		v.mentionToolbar(c, palette, v.state.mention.caret)
		v.attachmentToolbar(c, palette, scope)
		input = controls.TextArea(c, buffer, controls.InputOptions{
			Label:        "新任务草稿",
			Placeholder:  "输入内容，@ 文件、$ Skills、# 会话、/ 命令、; 提示词",
			MinLines:     3,
			MaxLines:     12,
			ParentRadius: tokens.RadiusLG,
			Palette:      &palette,
			OnPaste:      v.draftPasteHandler(scope, buffer),
		})
		if v.state.mention.focusDraft {
			v.state.mention.focusDraft = false
			input = input.Focus()
		}
		input = input.HandleInput(func(event ui.InputEvent) bool {
			return v.draftKeyGuard(scope, event)
		})
		input = input.OnTextKey(func(key ui.TextKey) bool {
			return v.draftKey(paneID, scope, key)
		})
		v.state.draft.composing = input.Composing()

		v.applyMentionPending(input, buffer, scope)
		v.applyPromptInsertPending(input, buffer, scope)
		start, end := input.TextSelection()
		v.refreshMention(scope, buffer.String(), start, start == end)
		v.mentionPanel(c, palette, scope)
		// 面板点击在本帧产生 pending：在编辑器仍有效时立即应用。
		v.applyMentionPending(input, buffer, scope)
		v.applyPromptInsertPending(input, buffer, scope)
		// 提示词正文 Fetch 失败只提示，不发送、不改动草稿。
		if v.state.mention.promptError != "" {
			v.hint(c, palette, v.state.mention.promptError)
			v.state.mention.promptError = ""
		}

		if v.state.attachment.dragOver {
			v.hint(c, palette, "松开以添加附件")
		}
		if v.state.draft.pasteRejected {
			v.hint(c, palette, "粘贴内容超过草稿上限，已忽略。")
			v.state.draft.pasteRejected = false
		}
		v.draftReferenceChips(c, palette, scope)
		v.attachmentChips(c, palette, scope)
		v.composerControls(c, palette, paneID, scope, sessionID)
		v.commandPanel(c, palette, paneID, scope, buffer)
		switch {
		case !v.sendAvailable():
			v.hint(c, palette, "发送链路未接线；当前 Enter 按换行处理，@ / $ # ; 可插入引用。")
		case v.deps.Mentions == nil:
			v.hint(c, palette, "Enter 发送，Shift+Enter 换行。")
		default:
			v.hint(c, palette, "Enter 发送，Shift+Enter 换行；@ / $ # ; 或 ＋ 插入引用，拖动或粘贴可添加附件。")
		}
	})
	v.consumeAttachmentDrops(column, scope)
}

// draftPasteHandler 处理长文本附件与草稿正文上限。
func (v *View) draftPasteHandler(scope contracts.DraftScope, buffer *ui.TextBuffer) func(string) bool {
	return func(text string) bool {
		if v.attachmentPasteText(scope, text) {
			return true
		}
		if len(text) > contracts.MaxDraftTextBytes ||
			buffer.ByteLen()+len(text) > contracts.MaxDraftTextBytes {
			v.state.draft.pasteRejected = true
			return true
		}
		return false
	}
}

// draftKeyGuard 在编辑器之前看到按键：发送键的长按重复被吞掉，按键释放不处理。
func (v *View) draftKeyGuard(scope contracts.DraftScope, event ui.InputEvent) bool {
	if event.Kind != ui.InputKeyDown {
		return false
	}
	// 附件粘贴优先于正文：剪贴板有文件/图片时由附件接管 Ctrl/Cmd+V。
	if v.attachmentPasteShortcut(scope, event) {
		return true
	}
	// 候选面板打开时，长按只由面板导航/接受；不重复发送或重复接受。
	if v.state.mention.panelOpen && event.Repeat {
		switch event.Key {
		case ui.KeyUp, ui.KeyDown, ui.KeyEnter, ui.KeyTab:
			return true
		}
	}
	if !event.Repeat || !v.sendAvailable() {
		return false
	}
	shortcut := shortcutEventFromInput(event)
	shortcut.Repeat = false
	action, ok := v.deps.Shortcuts.ComposerAction(shortcut)
	return ok && action == contracts.ComposerActionSend
}

// draftKey 按生效表路由 composer 键位。
//
// 组合态以最近一帧快照为准，组合中的 Ctrl 组合键也不发送；命中换行或未命中
// 都放行编辑器主链（Shift+Enter 与裸 Enter 回落由编辑器插入换行）。
func (v *View) draftKey(paneID string, scope contracts.DraftScope, key ui.TextKey) bool {
	if v.state.draft.composing {
		return false
	}
	if v.mentionKey(key) {
		return true
	}
	action, ok := v.deps.Shortcuts.ComposerAction(shortcutEventFromTextKey(key))
	if !ok {
		return false
	}
	switch action {
	case contracts.ComposerActionNewline:
		return false
	case contracts.ComposerActionSend:
		return v.sendDraft(paneID, scope, key)
	default:
		return false
	}
}

func (v *View) sendDraft(paneID string, scope contracts.DraftScope, key ui.TextKey) bool {
	if !v.sendAvailable() {
		// 发送未接线按 submitDisabled 规则退回换行，不吞键。
		return false
	}
	if v.deps.Drafts == nil {
		return false
	}
	text := key.Text()
	if strings.TrimSpace(text) == "" {
		return true
	}
	if v.deps.Commands != nil {
		v.state.mention.token = nil
		v.state.mention.panelOpen = false
		var override contracts.Delivery
		if key.Mods&ui.Cmd != 0 {
			// Cmd/Ctrl+Enter 只覆盖本次投递，不改变会话 followup 设置。
			override = contracts.DeliveryStartNow
		}
		return v.beginSubmit(paneID, scope, text, nil, override)
	}
	if !v.attachmentSendGate(scope) {
		return true
	}
	attachmentIDs := v.attachmentIDs(scope)
	draft := v.deps.Drafts.SendableDraft(scope, text)
	if err := v.deps.SubmitDraft(draft); err != nil {
		// 业务拒绝：吞键并保留草稿，允许用户修正后重试。
		return true
	}
	key.SetText("")
	if v.deps.Drafts != nil {
		v.deps.Drafts.ClearReferences(scope, nil)
	}
	if v.deps.Attachments != nil && len(attachmentIDs) > 0 {
		v.deps.Attachments.AdoptSent(scope, attachmentIDs)
		v.deps.Attachments.Clear(scope, attachmentIDs)
	}
	v.state.mention.token = nil
	v.state.mention.panelOpen = false
	return true
}
