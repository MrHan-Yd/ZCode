package workbench

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func (v *View) conversationTurnHeader(c *ui.Context, palette theme.Palette, turn conversationTurn) {
	parts := make([]string, 0, 3)
	if turn.Header != nil {
		if origin := conversationTurnOriginLabel(turn.Header.Origin); origin != "" {
			parts = append(parts, origin)
		}
		if state := conversationTurnStateLabel(turn.Header.State); state != "" {
			parts = append(parts, state)
		}
	}
	if len(parts) == 0 {
		return
	}
	text := strings.Join(parts, " · ")
	if duration := formatConversationDuration(turn.Duration); duration != "" {
		text += " · 用时 " + duration
	}
	ui.Text(c, text).
		FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
		TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
}

func (v *View) conversationUserInput(c *ui.Context, palette theme.Palette, paneID string,
	row contracts.ConversationRow) {
	var scope contracts.WorkspaceScope
	scopeOK := false
	if v.deps.Layout != nil && paneID != "" {
		if binding, ok := v.deps.Layout.PaneLayout().Panes[paneID]; ok &&
			strings.TrimSpace(binding.WorkspaceScope.WorkspacePath) != "" {
			scope = contracts.WorkspaceScope{
				WorkspacePath:     binding.WorkspaceScope.WorkspacePath,
				WorkspaceIdentity: binding.WorkspaceScope.WorkspaceIdentity,
			}
			scopeOK = true
		}
	}
	body, epilogue := row.BodyText(), ""
	if row.EpilogueStart != nil {
		body, epilogue = splitEpilogue(row.BodyText(), *row.EpilogueStart)
	}
	var references []contracts.DraftReference
	if scopeOK {
		// 用户消息里可能保留四类上下文尾块；正文只显示可见部分，PPTX/Web 元素引用渲染为可打开 chip。
		visible, parsed := contracts.ParseContextReferenceBlocks(body, contracts.ReferenceScope{
			WorkspacePath:     scope.WorkspacePath,
			WorkspaceIdentity: scope.WorkspaceIdentity,
		})
		hasContext := false
		for _, reference := range parsed {
			if reference.Kind == contracts.ReferenceKindPptxElement || reference.Kind == contracts.ReferenceKindWebElement {
				hasContext = true
			}
		}
		if hasContext {
			body, references = visible, parsed
		}
	}
	ui.Column(c).FillWidth().
		Padding(float32(tokens.Space3)).
		Gap(float32(tokens.Space2)).
		Radius(float32(tokens.RadiusLG)).
		Background(palette.MustColor(tokens.ColorCard)).
		Children(func() {
			if origin := conversationUserOriginLabel(row.Origin); origin != "" {
				ui.Text(c, origin).
					FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
					Bold().TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
			}
			v.markdownMessage(c, palette, body)
			if epilogue != "" {
				v.epilogue(c, palette, row.RowID, epilogue)
			}
			if scopeOK && len(references) > 0 {
				v.conversationPptxReferenceChips(c, palette, scope, references)
			}
			for _, attachment := range row.Attachments {
				label := "附件 " + attachment.FileName
				if attachment.Bytes > 0 {
					label += " · " + formatByteSize(attachment.Bytes)
				}
				v.hint(c, palette, label)
			}
		})
}

// conversationPptxReferenceChips 把消息中的 PPTX 元素引用渲染为可反向打开的 chip。
func (v *View) conversationPptxReferenceChips(c *ui.Context, palette theme.Palette,
	scope contracts.WorkspaceScope, references []contracts.DraftReference) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Wrap().Children(func() {
		for _, reference := range references {
			if reference.Context == nil {
				continue
			}
			if reference.Kind == contracts.ReferenceKindPptxElement {
				label := fmt.Sprintf("演示元素 · %s · 第 %d 页",
					contracts.PathLeaf(reference.Context.SourcePath), reference.Context.SlideIndex+1)
				if controls.Button(c, controls.ButtonOptions{
					Label: label, ParentRadius: tokens.RadiusMD, Palette: &palette,
					Tooltip: reference.Context.SelectedText,
				}) {
					v.openPptxElementReference(scope, *reference.Context)
				}
				continue
			}
			if reference.Kind == contracts.ReferenceKindWebElement {
				title := reference.Context.PageTitle
				if strings.TrimSpace(title) == "" {
					title = reference.Context.PageURL
				}
				label := "网页元素 · " + strings.ToLower(reference.Context.TagName) + " · " + title
				if controls.Button(c, controls.ButtonOptions{
					Label: label, ParentRadius: tokens.RadiusMD, Palette: &palette,
					Tooltip: reference.Context.Text,
				}) {
					v.openWebElementReference(scope, *reference.Context)
				}
			}
		}
	})
}

// openWebElementReference 复用同 URL 的浏览器标签；不存在时在 workspace 内新开标签。
func (v *View) openWebElementReference(scope contracts.WorkspaceScope, element contracts.ReferenceContext) {
	if v.deps.Browser == nil || element.PageURL == "" {
		return
	}
	workspaceKey := scope.Key()
	if tabID, ok := v.deps.Browser.FindTabByURL(workspaceKey, element.PageURL); ok {
		if v.deps.Browser.RequestFocus(tabID) {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				_ = v.deps.Browser.Highlight(ctx, tabID, element.Selector)
			}()
		}
		return
	}
	sessionID := ""
	if v.deps.Workspaces != nil {
		if task, ok := v.deps.Workspaces.ActiveTask(workspaceKey); ok {
			sessionID = task.TaskID
		}
	}
	tabScope := app.BrowserTabScope{
		WorkspaceKey: workspaceKey, WorkspacePath: scope.WorkspacePath,
		WorkspaceIdentity: scope.WorkspaceIdentity, SessionID: sessionID,
		ClientMode: "desktop-continuous",
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		tabID, err := v.deps.Browser.OpenHumanTab(ctx, tabScope, element.PageURL, app.DefaultBrowserViewportPreference())
		if err != nil {
			return
		}
		time.Sleep(1500 * time.Millisecond)
		_ = v.deps.Browser.Highlight(ctx, tabID, element.Selector)
	}()
}

func (v *View) openPptxElementReference(scope contracts.WorkspaceScope,
	context contracts.ReferenceContext) {
	if v.deps.Preview == nil || v.deps.Layout == nil {
		return
	}
	if !v.deps.Preview.OpenPresentationReference(scope, context.SourcePath,
		context.SlideIndex, context.SourceFingerprint) {
		return
	}
	sourcePath := contracts.NormalizePathKey(context.SourcePath)
	workspaceKey := scope.Key()
	tab := contracts.SidePaneTab{
		ID:           "code-viewer:" + workspaceKey + ":" + sourcePath,
		Type:         contracts.SidePaneCodeViewer,
		WorkspaceKey: workspaceKey,
		Title:        contracts.PathLeaf(sourcePath),
		SourcePath:   sourcePath,
		SourceType:   contracts.PreviewSourcePptx,
	}
	if task, ok := v.deps.Workspaces.ActiveTask(workspaceKey); ok {
		tab.OwnerTaskID = task.TaskID
	}
	v.deps.Layout.OpenSidePaneTab(workspaceKey, tab)
}

func (v *View) epilogue(c *ui.Context, palette theme.Palette, rowID int64, epilogue string) {
	key := fmt.Sprintf("epilogue:%d", rowID)
	open := v.expandedState(key, false)
	label := "显示引擎尾注"
	if open {
		label = "收起引擎尾注"
	}
	if open {
		ui.Text(c, epilogue).
			Selectable().
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
	}
	if controls.Button(c, controls.ButtonOptions{
		Label: label, ParentRadius: tokens.RadiusLG, Palette: &palette,
	}) {
		v.setExpanded(key, !open)
	}
}

func (v *View) conversationAssistantText(c *ui.Context, palette theme.Palette, row contracts.ConversationRow) {
	ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		v.markdownMessage(c, palette, row.BodyText())
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			if state := conversationTextStateLabel(row.State); state != "" {
				v.hint(c, palette, state)
			}
			if row.Model != "" {
				v.hint(c, palette, "模型 "+row.Model)
			}
			ui.Column(c).Fill()
			if controls.Button(c, controls.ButtonOptions{
				Label: "复制 Markdown", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				c.WriteClipboard(row.BodyText())
				c.Toast("已复制 Markdown")
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "复制纯文本", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				c.WriteClipboard(markdownPlainText(row.BodyText()))
				c.Toast("已复制纯文本")
			}
		})
	})
}

// markdownMessage 渲染消息正文；流式半截语法只会退化为字面文本。
