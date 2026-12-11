package workbench

import (
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
)

// pendingPromptInsert 记录选择提示词时的 token 快照；正文返回后必须复核 token 未变。
type pendingPromptInsert struct {
	scope     contracts.DraftScope
	start     int
	end       int
	tokenText string
	promptID  string
}

// acceptPromptMention 记录 token 区间并请求正文；不插入占位文本、不发送、不建引用。
func (v *View) acceptPromptMention(candidate contracts.MentionCandidate, text string) {
	state := &v.state.mention
	// ND37：区间只按 label/value 计算，正文不参与尾部匹配。
	end := contracts.MentionReplacementEnd(text, *state.token, []string{
		candidate.Label, candidate.Value,
	})
	runes := []rune(text)
	if end > len(runes) {
		end = len(runes)
	}
	state.promptPending = &pendingPromptInsert{
		scope:     state.scope,
		start:     state.token.TokenStart,
		end:       end,
		tokenText: state.token.TokenText,
		promptID:  candidate.Value,
	}
	state.promptError = ""
	state.dismissed = state.token.Signature()
	state.panelOpen = false
	if v.deps.Prompts == nil {
		state.promptPending = nil
		state.promptError = "提示词库服务不可用，无法插入正文。"
		return
	}
	v.deps.Prompts.Fetch(candidate.Value, contracts.PromptFetchInsert)
}

// applyPromptInsertPending 在编辑器仍有效时应用一次提示词正文替换。
//
// 校验顺序：scope 一致 → Fetch 结果属于本次 insert → 文本区间仍等于选择时的 token。
// 失败或被新输入覆盖时丢弃，不发送、不执行命令、不新增引用 chip。
func (v *View) applyPromptInsertPending(element ui.Element, buffer *ui.TextBuffer, scope contracts.DraftScope) {
	pending := v.state.mention.promptPending
	if pending == nil {
		return
	}
	if v.deps.Prompts == nil {
		v.state.mention.promptPending = nil
		return
	}
	if pending.scope.Validate() == nil && pending.scope.Key() != scope.Key() {
		v.state.mention.promptPending = nil
		return
	}
	snapshot := v.deps.Prompts.Snapshot()
	if snapshot.FetchedID != pending.promptID || snapshot.FetchPurpose != contracts.PromptFetchInsert {
		// 已被新的 Fetch 覆盖：丢弃，不覆盖当前输入。
		v.state.mention.promptPending = nil
		return
	}
	if snapshot.Fetching {
		return
	}
	if snapshot.FetchError != "" {
		v.state.mention.promptPending = nil
		v.state.mention.promptError = "插入提示词失败：" + snapshot.FetchError
		return
	}
	if snapshot.Fetched == nil {
		return
	}
	runes := []rune(buffer.String())
	if pending.start < 0 || pending.end > len(runes) || pending.start > pending.end ||
		string(runes[pending.start:pending.end]) != pending.tokenText {
		// 正文已变化（token 被改写/删除）：丢弃，不覆盖用户新输入。
		v.state.mention.promptPending = nil
		return
	}
	replacement := snapshot.Fetched.Content
	if pending.start > 0 && !isMentionSpace(runes[pending.start-1]) {
		replacement = " " + replacement
	}
	newText := string(runes[:pending.start]) + replacement + string(runes[pending.end:])
	caret := pending.start + len([]rune(replacement))
	element.ReplaceText(pending.start, pending.end, replacement)
	element.SetTextSelection(caret, caret)
	v.state.mention.focusDraft = true
	v.state.mention.promptPending = nil
	v.state.mention.token = nil
	v.state.mention.lastText = newText
	if v.deps.Drafts != nil {
		v.deps.Drafts.Update(scope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
			draft.Text = newText
			return draft
		})
	}
	// 成功后 best-effort 记录使用；本地排序即时变化并失效候选缓存。
	v.deps.Prompts.RecordUsage(pending.promptID)
}

func isMentionSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == 0x3000
}

// applyMentionPending 在编辑器仍有效时应用一次替换；失败（正文已变）则丢弃。
func (v *View) applyMentionPending(element ui.Element, buffer *ui.TextBuffer, scope contracts.DraftScope) {
	pending := v.state.mention.pending
	if pending == nil {
		return
	}
	v.state.mention.pending = nil
	if pending.scope.Validate() == nil && pending.scope.Key() != scope.Key() {
		return
	}
	runes := []rune(buffer.String())
	if pending.start < 0 || pending.end > len(runes) || pending.start > pending.end ||
		string(runes[pending.start:pending.end]) != pending.tokenText {
		return
	}
	newText := string(runes[:pending.start]) + pending.replacement +
		string(runes[pending.end:])
	element.ReplaceText(pending.start, pending.end, pending.replacement)
	element.SetTextSelection(pending.caret, pending.caret)
	// 候选/触发符可能来自按钮点击：下一帧把焦点交还编辑器，后续键盘继续编辑草稿。
	v.state.mention.focusDraft = true
	if v.deps.Drafts == nil {
		return
	}
	v.deps.Drafts.Update(scope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		draft.Text = newText
		return draft
	})
	if pending.reference != nil {
		v.deps.Drafts.AddReference(scope, *pending.reference)
	}
}

// mentionPanel 渲染内联候选列表；点击与键盘共享 acceptMention。
