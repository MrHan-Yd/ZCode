package workbench

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND30 Actor 子会话：只读 child 时间线；没有 sessionId 时不挂载会话订阅。
//
// 实时 actor 状态来自父会话 workflowRuns 投影；冷开时显示“实时状态不可用”，
// 不把缺失的 actor 当成“未启动”。

func (v *View) workflowActorPanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab) {
	parentSessionID := firstNonEmptyValue(tab.ParentSessionID, tab.SessionID)
	childSessionID := tab.SessionID
	if parentSessionID == childSessionID {
		childSessionID = ""
	}
	live, summary := v.workflowRunByID(parentSessionID, tab.RunID)
	actorName, actorStatus, actorSession := "", "", ""
	if live != nil {
		for _, actor := range live.Actors {
			if actor.SiteID == tab.WorkflowSiteID && actor.Ordinal == tab.WorkflowOrdinal {
				actorName, actorStatus, actorSession = actor.Name, actor.Status, actor.SessionID
				break
			}
		}
	}
	if actorSession == "" {
		actorSession = childSessionID
	}
	if actorName == "" {
		actorName = tab.Title
	}
	ui.Column(c).Fill().FillWidth().Gap(float32(tokens.Space2)).
		Padding(float32(tokens.Space2)).Children(func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Text(c, actorName).Bold().
				FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
				TextColor(palette.MustColor(tokens.ColorForeground))
			if actorStatus != "" {
				v.hint(c, palette, actorStatus)
			}
			ui.Column(c).Fill()
			if controls.Button(c, controls.ButtonOptions{
				Label: "Workspace", Name: "打开 Actor 的 Workspace", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.openWorkflowWorkspaceTab(parentSessionID, tab.RunID, "")
			}
		})
		switch {
		case live != nil && actorSession == "":
			v.hint(c, palette, "Actor 尚未启动子会话；开始执行后再查看。")
			return
		case live == nil && summary == nil:
			v.hint(c, palette, "实时状态不可用，且 journal 中没有该 run。")
			return
		case live == nil && actorSession == "":
			v.hint(c, palette, "实时 run 已淘汰；可从 Workspace 与产物查看 journal 记录。")
			return
		case actorSession == "":
			v.hint(c, palette, "等待 Actor 子会话…")
			return
		}
		target, ok := v.sidePaneTarget(tab, actorSession)
		if !ok {
			v.hint(c, palette, "找不到该 Actor 会话的 workspace。")
			return
		}
		v.watchSession(target)
		commands := v.deps.Commands
		if commands == nil {
			v.hint(c, palette, "会话投影不可用。")
			return
		}
		rows, totalCount, _ := commands.ConversationRows(actorSession)
		if len(rows) == 0 {
			v.hint(c, palette, "等待该 Actor 的消息…")
			return
		}
		if totalCount > int64(len(rows)) {
			v.hint(c, palette, fmt.Sprintf("已加载 %d / %d 条消息。", len(rows), totalCount))
		}
		ui.Scroll(c).Fill().FillWidth().Children(func() {
			v.conversationPreviewTimeline(c, palette, rows, actorSession)
		})
	})
}
