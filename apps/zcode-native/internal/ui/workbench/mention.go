package workbench

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// 本文件是 ND13 composer 的候选面板与引用 chip；token 解析、查询与替换都走 app 控制器。
// 面板以内联列表呈现，浮动锚点/插件图标随 ND23。

type mentionViewState struct {
	token      *contracts.MentionToken
	signature  string
	dismissed  string
	selected   int
	panelOpen  bool
	flat       []contracts.MentionCandidate
	lastText   string
	caret      int
	scope      contracts.DraftScope
	focusDraft bool
	menuOpen   bool
	pending    *pendingMention
}

type pendingMention struct {
	scope       contracts.DraftScope
	start       int
	end         int
	tokenText   string
	replacement string
	caret       int
	reference   *contracts.DraftReference
}

// refreshMention 解析光标 token 并确保候选查询在途；视图只读控制器快照。
func (v *View) refreshMention(scope contracts.DraftScope, text string, caret int, collapsed bool) {
	state := &v.state.mention
	state.scope = scope
	state.caret = caret
	if v.deps.Mentions == nil || !collapsed || v.state.draft.composing {
		state.token = nil
		state.panelOpen = false
		state.signature = ""
		state.lastText = text
		return
	}
	selectionOnly := text == state.lastText
	token, ok := contracts.ReconcileMentionToken(state.token, text, caret, selectionOnly)
	state.lastText = text
	if !ok {
		state.token = nil
		state.panelOpen = false
		state.signature = ""
		return
	}
	state.token = &token
	if token.Signature() == state.dismissed {
		state.panelOpen = false
		return
	}
	query := app.MentionQuery{Scope: scope, Trigger: token.Trigger, Query: token.Query}
	signature := query.Key()
	if signature != state.signature {
		state.signature = signature
		state.selected = 0
	}
	v.deps.Mentions.QueryAsync(query)
	view := v.deps.Mentions.Snapshot(query)
	state.flat = view.Flat
	if state.selected >= len(state.flat) {
		state.selected = max(0, len(state.flat)-1)
	}
	hasStatus := false
	for _, group := range view.Groups {
		if group.Loading || group.Error != "" {
			hasStatus = true
			break
		}
	}
	state.panelOpen = view.Loading || len(state.flat) > 0 || hasStatus || token.Query != ""
}

// mentionKey 在面板打开时接管 Up/Down/Enter/Tab/Escape；其余键继续 ND12 路由。
func (v *View) mentionKey(key ui.TextKey) bool {
	state := &v.state.mention
	if !state.panelOpen || state.token == nil || v.state.draft.composing {
		return false
	}
	if key.Mods != 0 {
		return false
	}
	switch key.Key {
	case ui.KeyUp:
		if len(state.flat) > 0 {
			state.selected = (state.selected - 1 + len(state.flat)) % len(state.flat)
		}
		return true
	case ui.KeyDown:
		if len(state.flat) > 0 {
			state.selected = (state.selected + 1) % len(state.flat)
		}
		return true
	case ui.KeyEnter, ui.KeyTab:
		if len(state.flat) == 0 {
			return false
		}
		v.acceptMention(state.flat[state.selected])
		return true
	case ui.KeyEscape:
		state.dismissed = state.token.Signature()
		state.panelOpen = false
		return true
	default:
		return false
	}
}

// acceptMention 只替换当前 token 与匹配尾部，并记录结构化引用；实际写入由下一帧 pending 应用。
func (v *View) acceptMention(candidate contracts.MentionCandidate) {
	state := &v.state.mention
	if state.token == nil {
		return
	}
	text := v.state.mention.lastText
	end := contracts.MentionReplacementEnd(text, *state.token, []string{
		candidate.Label, candidate.Value, candidate.Markdown,
	})
	replacement := candidate.InsertionText()
	if replacement == "" {
		return
	}
	runes := []rune(text)
	if end > len(runes) {
		end = len(runes)
	}
	if candidate.Category == contracts.MentionCategoryPrompts {
		if state.token.TokenStart > 0 && !isMentionSpace(runes[state.token.TokenStart-1]) {
			replacement = " " + replacement
		}
	} else {
		replacement += " "
	}
	pending := &pendingMention{
		scope:       state.scope,
		start:       state.token.TokenStart,
		end:         end,
		tokenText:   state.token.TokenText,
		replacement: replacement,
		caret:       state.token.TokenStart + len([]rune(replacement)),
	}
	if candidate.Category != contracts.MentionCategoryPrompts {
		reference := contracts.ReferenceFromCandidate(candidate)
		pending.reference = &reference
	}
	v.state.mention.pending = pending
	v.state.mention.dismissed = state.token.Signature()
	v.state.mention.panelOpen = false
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
func (v *View) mentionPanel(c *ui.Context, palette theme.Palette, scope contracts.DraftScope) {
	state := &v.state.mention
	if state.token == nil || !state.panelOpen || v.deps.Mentions == nil {
		return
	}
	query := app.MentionQuery{Scope: scope, Trigger: state.token.Trigger, Query: state.token.Query}
	view := v.deps.Mentions.Snapshot(query)
	ui.Column(c).FillWidth().
		Padding(float32(tokens.Space2)).
		Gap(float32(tokens.Space1)).
		Radius(float32(tokens.RadiusMD)).
		Background(palette.MustColor(tokens.ColorMenu)).
		Border(1, palette.MustColor(tokens.ColorBorder)).
		Children(func() {
			anyItem := false
			statusShown := false
			if view.Loading && len(view.Flat) == 0 {
				v.hint(c, palette, "正在加载候选…")
				statusShown = true
			}
			for _, group := range view.Groups {
				if !group.Visible() {
					continue
				}
				if len(group.Items) == 0 && group.Error == "" && !group.Loading {
					continue
				}
				v.sectionTitle(c, palette, group.Title)
				if group.Loading && len(group.Items) == 0 {
					v.hint(c, palette, "正在加载候选…")
					statusShown = true
				}
				if group.Error != "" {
					v.hint(c, palette, group.Error)
					statusShown = true
				}
				for _, candidate := range group.Items {
					anyItem = true
					index := indexOfCandidate(state.flat, candidate.ID)
					variant := controls.ButtonSecondary
					if index == state.selected {
						variant = controls.ButtonPrimary
					}
					option := controls.ButtonOptions{
						Label:        candidate.Label,
						Name:         "mention:" + candidate.ID,
						Tooltip:      candidate.Description,
						Variant:      variant,
						Disabled:     candidate.Disabled,
						ParentRadius: tokens.RadiusMD,
						Palette:      &palette,
					}
					if controls.Button(c, option) && !candidate.Disabled {
						v.acceptMention(candidate)
					}
				}
			}
			if !anyItem && !statusShown {
				v.hint(c, palette, "没有匹配的候选")
			}
		})
}

func indexOfCandidate(items []contracts.MentionCandidate, id string) int {
	for index, item := range items {
		if item.ID == id {
			return index
		}
	}
	return -1
}

// mentionToolbar 提供 `+` 入口；选择后插入触发符，由下一帧重新解析 token。
func (v *View) mentionToolbar(c *ui.Context, palette theme.Palette, caret int) {
	state := &v.state.mention
	if v.deps.Mentions == nil {
		return
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		if controls.Button(c, controls.ButtonOptions{
			Label: "＋", Name: "插入引用", Tooltip: "插入文件、Skills、会话、命令或提示词引用",
			ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			state.menuOpen = !state.menuOpen
		}
		ui.Column(c).Fill()
	})
	if !state.menuOpen {
		return
	}
	entries := []struct {
		label   string
		trigger string
	}{
		{"文件 @", "@"}, {"Skills $", "$"}, {"会话 #", "#"}, {"命令 /", "/"}, {"提示词 ;", ";"},
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		for _, entry := range entries {
			if controls.Button(c, controls.ButtonOptions{
				Label: entry.label, Name: "插入引用" + entry.trigger,
				ParentRadius: tokens.RadiusMD, Palette: &palette,
			}) {
				state.menuOpen = false
				v.queueTriggerInsert(entry.trigger, caret)
			}
		}
	})
}

func (v *View) queueTriggerInsert(trigger string, caret int) {
	state := &v.state.mention
	if state.token != nil {
		return
	}
	runes := []rune(state.lastText)
	if caret < 0 || caret > len(runes) {
		caret = len(runes)
	}
	replacement := trigger
	if caret > 0 && !isMentionSpace(runes[caret-1]) {
		replacement = " " + trigger
	}
	state.pending = &pendingMention{
		scope: state.scope, start: caret, end: caret, replacement: replacement,
		caret: caret + len([]rune(replacement)),
	}
}

// draftReferenceChips 渲染当前 scope 的结构化引用，支持单项与全部移除。
func (v *View) draftReferenceChips(c *ui.Context, palette theme.Palette, scope contracts.DraftScope) {
	if v.deps.Drafts == nil {
		return
	}
	references := v.deps.Drafts.Snapshot(scope).References
	if len(references) == 0 {
		return
	}
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		v.sectionTitle(c, palette, "引用")
		ui.Column(c).Fill()
		if controls.Button(c, controls.ButtonOptions{
			Label: "全部移除", Name: "移除全部引用",
			ParentRadius: tokens.RadiusMD, Palette: &palette,
		}) {
			v.deps.Drafts.ClearReferences(scope, nil)
		}
	})
	for _, reference := range references {
		label := reference.Label
		if reference.Stale {
			label += "（可能失效）"
		}
		if reference.Detached {
			label += "（正文已删除）"
		}
		ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			ui.Text(c, label).
				FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForegroundSubtle)).
				Tooltip(referenceDescription(reference))
			ui.Column(c).Fill()
			if controls.Button(c, controls.ButtonOptions{
				Label: "移除", Name: "移除引用 " + reference.Label,
				ParentRadius: tokens.RadiusMD, Palette: &palette,
			}) {
				v.deps.Drafts.RemoveReference(scope, reference.ID)
			}
		})
	}
}

func referenceDescription(reference contracts.DraftReference) string {
	parts := []string{string(reference.Kind), reference.Destination}
	if reference.Metadata.WorkspaceIdentity != "" {
		parts = append(parts, "identity="+reference.Metadata.WorkspaceIdentity)
	}
	if reference.Metadata.RemoteSessionID != "" {
		parts = append(parts, "remote="+reference.Metadata.RemoteSessionID)
	}
	return strings.Join(parts, " · ")
}
