package workbench

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND19 导入会话顶部只读块：读取本地落盘副本，不回源分享站；未知行只计数提示。

func (v *View) sharedContextImportBlock(c *ui.Context, palette theme.Palette, paneID, sessionID string) {
	if v.deps.Commands == nil || v.deps.Shares == nil {
		return
	}
	shared := v.deps.Commands.SharedContextImport(sessionID)
	if shared == nil || shared.ContextID == "" || shared.Status == contracts.SharedContextDiscarded {
		return
	}
	scope, ok := v.draftScopeFor(paneID, sessionID)
	if !ok {
		return
	}
	key := scope.WorkspacePath + "\x00" + shared.ContextID
	conversation := v.state.share.imported[key]
	if conversation == nil && !v.state.share.importedPending[key] &&
		v.state.share.importedErr[key] == "" {
		v.state.share.importedPending[key] = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			loaded, err := v.deps.Shares.ImportedConversation(ctx, scope.WorkspacePath, shared.ContextID)
			if err != nil {
				v.state.share.importedErr[key] = err.Error()
			} else {
				v.state.share.imported[key] = loaded
			}
			delete(v.state.share.importedPending, key)
			v.redraw()
		}()
	}
	expandKey := "share-import:" + shared.ContextID
	open := v.expandedState(expandKey, false)
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		label := "导入的分享内容（只读）"
		if conversation != nil {
			label = fmt.Sprintf("导入的分享内容 · %d 条（只读）", len(conversation.Rows))
		}
		ui.Text(c, label).
			FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
			Bold().TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		ui.Column(c).Fill()
		if conversation != nil && len(conversation.Rows) > 0 {
			toggle := "展开"
			if open {
				toggle = "收起"
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: toggle, ParentRadius: tokens.RadiusMD, Palette: &palette,
			}) {
				v.setExpanded(expandKey, !open)
			}
		}
	})
	if v.state.share.importedPending[key] {
		v.hint(c, palette, "正在读取导入内容…")
		return
	}
	if err := v.state.share.importedErr[key]; err != "" {
		v.hint(c, palette, "读取导入内容失败："+err)
		return
	}
	if conversation == nil {
		v.hint(c, palette, "找不到本地导入副本；会话仍可继续。")
		return
	}
	if conversation.UnsupportedRowCount > 0 {
		v.hint(c, palette, fmt.Sprintf("部分内容需要更新 ZCode 查看（%d 行未识别）。",
			conversation.UnsupportedRowCount))
	}
	if !open {
		return
	}
	ui.Scroll(c).FillWidth().Height(280).Children(func() {
		v.conversationPreviewTimeline(c, palette, conversation.Rows, conversation.ContextID)
	})
}
