package workbench

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

func (v *View) sideTerminalPanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab, workspaceKey string, scope contracts.WorkspaceScope) {
	if v.deps.Terminal == nil {
		v.hint(c, palette, "终端服务不可用。")
		return
	}
	if !v.deps.Terminal.EnsureSide(tab.ID, workspaceKey, scope.WorkspacePath) {
		v.hint(c, palette, "无法启动侧栏终端。")
		return
	}
	session, ok := v.deps.Terminal.Side(tab.ID)
	if !ok {
		v.hint(c, palette, "终端会话尚未就绪。")
		return
	}
	v.terminalSessionBody(c, palette, session, func() {
		v.deps.Terminal.RestartSide(tab.ID)
	})
}

// backgroundBashPanel 渲染后台输出；轮询只在标签激活时进行。
func (v *View) backgroundBashPanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab, workspaceKey string, scope contracts.WorkspaceScope) {
	if v.deps.BackgroundBash == nil {
		v.hint(c, palette, "后台输出服务不可用。")
		return
	}
	if strings.TrimSpace(tab.WorkID) == "" || strings.TrimSpace(tab.SessionID) == "" {
		v.hint(c, palette, "后台输出标签缺少 workId 或会话。")
		return
	}
	target := contracts.AttachmentTarget{
		WorkspacePath: scope.WorkspacePath, WorkspaceIdentity: scope.WorkspaceIdentity,
		RemoteSessionID: tab.RemoteSessionID, SessionID: tab.SessionID,
	}
	if !v.deps.BackgroundBash.Ensure(tab.ID, workspaceKey, target, tab.WorkID) {
		v.hint(c, palette, "无法读取后台输出。")
		return
	}
	v.deps.BackgroundBash.SetVisible(tab.ID, true)
	view := v.deps.BackgroundBash.View(tab.ID)
	ui.Column(c).Fill().FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			status := "加载中"
			if view.Latest != nil {
				status = string(view.Latest.Status)
			}
			v.hint(c, palette, "状态："+status+" · work "+tab.WorkID)
			ui.Column(c).Fill()
			if controls.Button(c, controls.ButtonOptions{
				Label: "重试", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.deps.BackgroundBash.Refresh(tab.ID)
			}
		})
		if view.Error != "" {
			ui.Text(c, view.Error).
				FontSize(float32(v.uiFontSize(tokens.UIFontSM))).
				TextColor(palette.MustColor(tokens.ColorDestructive))
		}
		if view.Latest != nil && view.Latest.IsOutput() {
			if view.Latest.Truncated {
				v.hint(c, palette, "输出已截断；完整文件："+view.Latest.OutputPath)
			} else {
				v.hint(c, palette, "输出文件："+view.Latest.OutputPath)
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "打开输出文件", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.openFilePreview(scope, view.Latest.OutputPath, 0)
			}
			if view.Latest.Status == contracts.BackgroundBashRunning {
				if controls.Button(c, controls.ButtonOptions{
					Label: "取消后台任务", Variant: controls.ButtonDestructive,
					ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					if v.deps.Commands == nil {
						v.state.terminal.backgroundErrors[tab.ID] = "命令通道不可用"
					} else {
						ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
						_, err := v.deps.Commands.CancelBackgroundWork(ctx, target, tab.WorkID)
						cancel()
						if err != nil {
							v.state.terminal.backgroundErrors[tab.ID] = err.Error()
						} else {
							delete(v.state.terminal.backgroundErrors, tab.ID)
							v.deps.BackgroundBash.Refresh(tab.ID)
						}
					}
				}
			}
		}
		if message := v.state.terminal.backgroundErrors[tab.ID]; message != "" {
			ui.Text(c, message).
				FontSize(float32(v.uiFontSize(tokens.UIFontSM))).
				TextColor(palette.MustColor(tokens.ColorDestructive))
		}
		state := v.state.terminal.background[tab.ID]
		if state == nil {
			state = &backgroundBashViewState{}
			v.state.terminal.background[tab.ID] = state
		}
		lines := backgroundBashLines(view.Display)
		if state.follow == nil || *state.follow != view.Following {
			state.list.FollowEnd = view.Following
			follow := view.Following
			state.follow = &follow
		}
		family := "monospace"
		if font := v.terminalFont(contracts.TerminalSessionProfile{}); font.Family != "" {
			family = font.Family
		}
		ui.List(c, &state.list, len(lines), func(index int) {
			ui.Text(c, lines[index]).Font(family).
				FontSize(float32(tokens.CodeDefaultFontSize)).
				TextColor(palette.MustColor(tokens.ColorForeground))
		}).Fill().FillWidth().AlignItems(ui.Stretch).Label("后台 Bash 输出")
		if state.seen && view.Following && !state.list.AtEnd() {
			v.deps.BackgroundBash.Pause(tab.ID)
		}
		state.seen = true
		ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			if view.Following {
				if controls.Button(c, controls.ButtonOptions{
					Label: "暂停跟随", ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					v.deps.BackgroundBash.Pause(tab.ID)
				}
			} else {
				if controls.Button(c, controls.ButtonOptions{
					Label: "恢复到最新", ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					v.deps.BackgroundBash.Resume(tab.ID)
				}
			}
			v.hint(c, palette, fmt.Sprintf("%d 行", len(lines)))
		})
	})
}

func backgroundBashLines(result *contracts.BackgroundBashResult) []string {
	if result == nil || !result.IsOutput() || result.Output == "" {
		return nil
	}
	text := strings.ReplaceAll(result.Output, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.Split(text, "\n")
}

// openBackgroundBashTab 从后台工具行打开稳定 id 的 bash-output 标签。
func (v *View) openBackgroundBashTab(workID string) {
	scope, ok := v.deps.Workspaces.ActiveScope()
	if !ok || v.deps.Layout == nil {
		return
	}
	projection := v.projection()
	sessionID := projection.info(projection.focused).Session
	if strings.TrimSpace(sessionID) == "" {
		return
	}
	owner := ""
	if task, ok := v.deps.Workspaces.ActiveTask(scope.Key()); ok {
		owner = task.TaskID
	}
	tabID := contracts.BackgroundBashTabID(scope.Key(), "", owner, sessionID, workID)
	tab := contracts.SidePaneTab{
		ID: tabID, Type: contracts.SidePaneBashOutput, OwnerTaskID: owner,
		WorkspaceKey: scope.Key(), SessionID: sessionID, RootSessionID: owner,
		WorkID: workID, Title: "后台输出",
	}
	v.deps.Layout.OpenSidePaneTab(scope.Key(), tab)
}
