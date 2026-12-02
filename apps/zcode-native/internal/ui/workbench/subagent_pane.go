package workbench

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND20 子代理视图：只读 child 会话与目录。
//
// child 复用既有时间线渲染，不提供用户 composer；停止只发 cancelBackgroundWork，
// 打开/关闭侧栏不停止任务。

func (v *View) openSubagentTab(parentSessionID, childSessionID, subagentType, title string) {
	if v.deps.Layout == nil || strings.TrimSpace(parentSessionID) == "" || strings.TrimSpace(childSessionID) == "" {
		return
	}
	workspaceKey, scope, ok := v.activeSidePaneScope()
	if !ok {
		return
	}
	label := "子代理会话"
	if strings.TrimSpace(title) != "" {
		label = "子代理 · " + title
	} else if strings.TrimSpace(subagentType) != "" {
		label = "子代理 · " + subagentType
	}
	v.deps.Layout.OpenSidePaneTab(workspaceKey, contracts.SidePaneTab{
		ID: "subagent-session:" + childSessionID, Type: contracts.SidePaneSubagentSession,
		OwnerTaskID: scope.OwnerTaskID, WorkspaceKey: workspaceKey, SessionID: childSessionID,
		ParentSessionID: parentSessionID, RootSessionID: parentSessionID,
		Title: label,
	})
}

func (v *View) openSubagentDirectory(parentSessionID string) {
	if v.deps.Layout == nil || strings.TrimSpace(parentSessionID) == "" {
		return
	}
	workspaceKey, scope, ok := v.activeSidePaneScope()
	if !ok {
		return
	}
	v.deps.Layout.OpenSidePaneTab(workspaceKey, contracts.SidePaneTab{
		ID: "subagent-directory:" + parentSessionID, Type: contracts.SidePaneSubagentDirectory,
		OwnerTaskID: scope.OwnerTaskID, WorkspaceKey: workspaceKey, SessionID: parentSessionID,
		Title: "子代理目录",
	})
}

func (v *View) subagentSessionPanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab) {
	commands := v.deps.Commands
	if commands == nil {
		v.hint(c, palette, "会话投影不可用。")
		return
	}
	if target, ok := v.sidePaneTarget(tab, tab.SessionID); ok {
		v.watchSession(target)
	}
	ui.Column(c).Fill().FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, sidePaneTabLabel(tab)).Bold().
			FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground))
		if tab.ParentSessionID != "" {
			v.hint(c, palette, "父会话 "+shortID(tab.ParentSessionID)+" · 只读")
		}
		if usage := commands.Usage(tab.SessionID); usage.ContextWindow != nil {
			v.hint(c, palette, fmt.Sprintf("上下文 %d / %d tokens",
				usage.ContextWindow.UsedTokens, usage.ContextWindow.MaxTokens))
		}
		rows, totalCount, _ := commands.ConversationRows(tab.SessionID)
		if len(rows) == 0 {
			v.hint(c, palette, "等待子会话消息…")
			return
		}
		if totalCount > int64(len(rows)) {
			v.hint(c, palette, fmt.Sprintf("已加载 %d / %d 条消息。", len(rows), totalCount))
		}
		ui.Scroll(c).Fill().FillWidth().Children(func() {
			v.conversationPreviewTimeline(c, palette, rows, tab.SessionID)
		})
	})
}

func (v *View) subagentDirectoryPanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab) {
	commands := v.deps.Commands
	if commands == nil {
		v.hint(c, palette, "会话投影不可用。")
		return
	}
	parent := firstNonEmptyValue(tab.SessionID, tab.ParentSessionID)
	subagents := commands.Subagents(parent)
	ui.Column(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, "子代理目录").Bold().
			FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
			TextColor(palette.MustColor(tokens.ColorForeground))
		if subagents == nil {
			v.hint(c, palette, "当前对话没有子代理投影。")
			return
		}
		v.hint(c, palette, fmt.Sprintf("%d 运行 · %d 已结束", len(subagents.Running), subagents.EndedTotal))
		runningChildren := map[string]bool{}
		for _, running := range subagents.Running {
			runningChildren[running.ChildSessionID] = true
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				ui.Text(c, running.Title).
					FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
					TextColor(palette.MustColor(tokens.ColorForeground))
				v.hint(c, palette, running.SubagentType+" · "+subagentStatusLabel(running.Status))
				ui.Column(c).Fill()
				if controls.Button(c, controls.ButtonOptions{
					Label: "查看", Name: "查看子会话", ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					v.openSubagentTab(parent, running.ChildSessionID, running.SubagentType, running.Title)
				}
				if running.CancelWorkID() != "" {
					if controls.Button(c, controls.ButtonOptions{
						Label: "停止", Name: "停止子代理", ParentRadius: tokens.RadiusLG, Palette: &palette,
					}) {
						v.cancelSubagent(parent, running.CancelWorkID())
					}
				}
			})
		}
		for _, childSessionID := range subagents.ChildSessionIDs {
			if runningChildren[childSessionID] {
				continue
			}
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				v.hint(c, palette, "已结束 · "+shortID(childSessionID))
				ui.Column(c).Fill()
				if controls.Button(c, controls.ButtonOptions{
					Label: "查看", Name: "查看已结束子会话", ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					v.openSubagentTab(parent, childSessionID, "subagent", "")
				}
			})
		}
	})
}

func (v *View) cancelSubagent(parentSessionID, workID string) {
	if v.deps.Commands == nil {
		return
	}
	workspaceKey, _, ok := v.activeSidePaneScope()
	if !ok {
		return
	}
	target := contracts.AttachmentTarget{SessionID: parentSessionID}
	for _, scope := range v.deps.Workspaces.Scopes() {
		if scope.Key() == workspaceKey {
			target.WorkspacePath = scope.WorkspacePath
			target.WorkspaceIdentity = scope.WorkspaceIdentity
			break
		}
	}
	if target.WorkspacePath == "" {
		return
	}
	go func() {
		_, _ = v.deps.Commands.CancelBackgroundWork(context.Background(), target, workID)
		v.redraw()
	}()
}

func firstNonEmptyValue(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// sidePaneTarget 由标签的 workspace key 还原命令目标；child 订阅沿用窗口 Host。
func (v *View) sidePaneTarget(tab contracts.SidePaneTab, sessionID string) (contracts.AttachmentTarget, bool) {
	if strings.TrimSpace(sessionID) == "" {
		return contracts.AttachmentTarget{}, false
	}
	if v.deps.Workspaces == nil {
		return contracts.AttachmentTarget{}, false
	}
	for _, scope := range v.deps.Workspaces.Scopes() {
		if tab.WorkspaceKey != "" && scope.Key() != tab.WorkspaceKey {
			continue
		}
		return contracts.AttachmentTarget{
			WorkspacePath: scope.WorkspacePath, WorkspaceIdentity: scope.WorkspaceIdentity,
			RemoteSessionID: tab.RemoteSessionID, SessionID: sessionID,
		}, true
	}
	if scope, ok := v.activePaneScope(); ok && (tab.WorkspaceKey == "" || scope.Key() == tab.WorkspaceKey) {
		return contracts.AttachmentTarget{
			WorkspacePath: scope.WorkspacePath, WorkspaceIdentity: scope.WorkspaceIdentity,
			RemoteSessionID: tab.RemoteSessionID, SessionID: sessionID,
		}, true
	}
	return contracts.AttachmentTarget{}, false
}
