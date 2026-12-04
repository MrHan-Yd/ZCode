package workbench

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// 分屏渲染：把 pane 树投影为嵌套 Row/Column；分割条拖动只在结束后提交。
// 视图不拥有布局，所有操作都回到 app.LayoutController。

type ratioDragState struct {
	splitID    string
	base       float64
	delta      float64
	horizontal bool
}

type paneInfo struct {
	Label    string
	Session  string
	Restored bool
	Bound    bool
}

type paneProjection struct {
	root    *contracts.PaneLayoutNode
	focused string
	groupID string
	panes   map[string]contracts.PaneBinding
	group   *contracts.WorkbenchGroup
}

func (p paneProjection) info(paneID string) paneInfo {
	if p.group != nil {
		binding, ok := p.group.PaneBinding(paneID)
		if !ok {
			return paneInfo{Label: "会话"}
		}
		return paneInfo{
			Label:    paneSessionLabel(binding.SessionID),
			Session:  binding.SessionID,
			Restored: binding.RestoredUnvalidated,
			Bound:    true,
		}
	}
	binding, ok := p.panes[paneID]
	if !ok || binding.SessionID == "" {
		return paneInfo{Label: "草稿"}
	}
	return paneInfo{
		Label:    paneSessionLabel(binding.SessionID),
		Session:  binding.SessionID,
		Restored: binding.RestoredUnvalidated,
		Bound:    true,
	}
}

func paneSessionLabel(sessionID string) string {
	if len(sessionID) > 8 {
		return "会话 " + sessionID[:8]
	}
	return "会话 " + sessionID
}

func (v *View) projection() paneProjection {
	layout := v.deps.Layout.PaneLayout()
	projection := paneProjection{
		root:    layout.Root,
		focused: contracts.EffectiveFocusedPaneID(layout),
		panes:   layout.Panes,
	}
	if group, ok := v.deps.Layout.Groups().ActiveGroup(); ok {
		projection.root = group.Root
		projection.focused = contracts.EffectiveFocusedGroupPaneID(group)
		projection.groupID = group.ID
		projection.panes = nil
		projection.group = &group
	}
	return projection
}

func (v *View) layoutArea(c *ui.Context, palette theme.Palette) {
	projection := v.projection()
	ui.Column(c).Fill().FillWidth().Children(func() {
		v.paneNode(c, palette, projection, projection.root)
	})
}

func (v *View) paneNode(c *ui.Context, palette theme.Palette, projection paneProjection, node *contracts.PaneLayoutNode) {
	if node == nil {
		return
	}
	if node.Type == contracts.PaneNodeLeaf {
		v.paneLeaf(c, palette, projection, node.PaneID)
		return
	}
	direction := node.Direction
	if !contracts.IsValidSplitDirection(direction) {
		direction = contracts.SplitRow
	}
	ratio := v.previewRatio(node)
	container := ui.Row(c).Fill()
	if direction == contracts.SplitColumn {
		container = ui.Column(c).Fill()
	}
	container.Children(func() {
		v.paneSlot(c, palette, projection, node.First, float32(ratio), direction)
		v.splitHandle(c, palette, node, direction)
		v.paneSlot(c, palette, projection, node.Second, float32(1-ratio), direction)
	})
}

func (v *View) paneSlot(c *ui.Context, palette theme.Palette, projection paneProjection, node *contracts.PaneLayoutNode, grow float32, direction contracts.SplitDirection) {
	slot := ui.Column(c).Grow(grow)
	if direction == contracts.SplitColumn {
		slot = slot.FillWidth()
	} else {
		slot = slot.FillHeight()
	}
	slot.Children(func() {
		v.paneNode(c, palette, projection, node)
	})
}

func (v *View) previewRatio(node *contracts.PaneLayoutNode) float64 {
	ratio := node.Ratio
	if drag := v.state.ratioDrag; drag != nil && drag.splitID == node.SplitID {
		ratio = drag.base + drag.delta/600
	}
	return contracts.ClampSplitRatio(ratio)
}

func (v *View) splitHandle(c *ui.Context, palette theme.Palette, node *contracts.PaneLayoutNode, direction contracts.SplitDirection) ui.Element {
	horizontal := direction == contracts.SplitRow
	var handle ui.Element
	if horizontal {
		handle = ui.Column(c).Width(4).FillHeight()
	} else {
		handle = ui.Row(c).FillWidth().Height(4)
	}
	handle = handle.
		Background(palette.MustColor(tokens.ColorBorder)).
		Label("调整分屏比例").
		Tooltip("拖动调整分屏比例")
	if handle.Hovered() {
		handle = handle.Background(palette.MustColor(tokens.ColorBorderHover))
	}

	dx, dy, dragging := handle.Dragged()
	if dragging {
		if v.state.ratioDrag == nil || v.state.ratioDrag.splitID != node.SplitID {
			v.state.ratioDrag = &ratioDragState{
				splitID: node.SplitID, base: node.Ratio, horizontal: horizontal,
			}
		}
		if horizontal {
			v.state.ratioDrag.delta += float64(dx)
		} else {
			v.state.ratioDrag.delta += float64(dy)
		}
	}
	if _, _, ended := handle.DragEnded(); ended {
		if drag := v.state.ratioDrag; drag != nil && drag.splitID == node.SplitID {
			ratio := contracts.ClampSplitRatio(drag.base + drag.delta/600)
			v.deps.Layout.SetSplitRatio(node.SplitID, ratio)
			v.state.ratioDrag = nil
		}
	}
	if handle.PressCanceled() {
		// 取消不改布局：只丢弃预览。
		v.state.ratioDrag = nil
	}
	return handle
}

func (v *View) paneLeaf(c *ui.Context, palette theme.Palette, projection paneProjection, paneID string) {
	info := projection.info(paneID)
	focused := paneID == projection.focused
	background := tokens.ColorBackground
	if focused {
		background = tokens.ColorCard
	}
	scope, scopeOK := v.activePaneScope()
	canSplit := projection.groupID == "" && scopeOK

	element := ui.Column(c).Fill().FillWidth().
		Padding(float32(tokens.Space3)).
		Gap(float32(tokens.Space2)).
		Background(palette.MustColor(background)).
		Children(func() {
			if focused {
				ui.Row(c).FillWidth().Height(2).Background(palette.MustColor(tokens.ColorPrimary))
			}
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				ui.Text(c, info.Label).
					Bold().
					FontSize(float32(v.uiFontSize(tokens.UIFontLG))).
					TextColor(palette.MustColor(tokens.ColorForeground))
				if info.Restored {
					ui.Text(c, "待验证").
						FontSize(float32(v.uiFontSize(tokens.UIFontXS))).
						TextColor(palette.MustColor(tokens.ColorWarning))
				}
				ui.Column(c).Fill()
				if paneID != contracts.PrimaryPaneID {
					if controls.Button(c, controls.ButtonOptions{
						Label: "关闭", Name: "关闭面板", Tooltip: "关闭面板；不停止运行中的会话",
						ParentRadius: tokens.RadiusLG, Palette: &palette,
					}) {
						if projection.groupID != "" {
							v.deps.Layout.CloseGroupPane(projection.groupID, paneID)
						} else {
							v.deps.Layout.ClosePane(paneID)
						}
					}
				}
			})
			if canSplit {
				ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
					if controls.Button(c, controls.ButtonOptions{
						Label: "右拆", Name: "向右拆分", Tooltip: "向右拆分当前面板",
						ParentRadius: tokens.RadiusLG, Palette: &palette,
					}) {
						v.deps.Layout.SplitPaneAtSide(paneID, contracts.PaneSplitRight, scope, "")
					}
					if controls.Button(c, controls.ButtonOptions{
						Label: "下拆", Name: "向下拆分", Tooltip: "向下拆分当前面板",
						ParentRadius: tokens.RadiusLG, Palette: &palette,
					}) {
						v.deps.Layout.SplitPaneAtSide(paneID, contracts.PaneSplitDown, scope, "")
					}
					ui.Column(c).Fill()
				})
			}
			if info.Bound {
				v.conversationTimeline(c, palette, paneID, focused, info.Session)
				v.draftInput(c, palette, paneID, info.Session, focused)
			} else {
				v.draftInput(c, palette, paneID, "", focused)
			}
		})
	if element.Clicked() {
		if projection.groupID != "" {
			v.deps.Layout.FocusGroupPane(projection.groupID, paneID)
		} else {
			v.deps.Layout.FocusPane(paneID)
		}
	}
}

func (v *View) workspaceHeader(c *ui.Context, palette theme.Palette, active contracts.WorkspaceScope) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space3)).Children(func() {
		ui.Column(c).Gap(float32(tokens.Space1)).Children(func() {
			ui.Text(c, filepath.Base(active.WorkspacePath)).
				FontSize(float32(v.uiFontSize(tokens.UIFontXL))).
				Bold().TextColor(palette.MustColor(tokens.ColorForeground))
			ui.Text(c, active.WorkspacePath).
				FontSize(float32(v.uiFontSize(tokens.UIFontSM))).
				TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		})
		ui.Column(c).Fill()
		ui.Row(c).Gap(float32(tokens.Space1)).Children(func() {
			if v.settingsButton(c, palette, v.settingsText("设置", "Settings"), "打开设置页", false) {
				v.openSettings("")
			}
			office := v.settingsSnapshot().Preferences.InterfaceMode.IsOffice()
			if !office {
				v.gitHeader(c, palette, active)
			}
			if !office && v.deps.Terminal != nil {
				if controls.Button(c, controls.ButtonOptions{
					Label: "底部终端", Name: "切换底部终端", ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					v.deps.Terminal.ToggleBottom(active.Key(), active.WorkspacePath)
				}
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "工作流", Name: "打开工作流目录", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				if task, hasTask := v.deps.Workspaces.ActiveTask(active.Key()); hasTask {
					v.openWorkflowDirectoryTab(task.TaskID)
				}
			}
			for _, tabType := range []contracts.SidePaneTabType{
				contracts.SidePaneTerminal, contracts.SidePaneBrowser,
				contracts.SidePaneDeveloperTools,
			} {
				if office && (tabType == contracts.SidePaneTerminal || tabType == contracts.SidePaneDeveloperTools) {
					continue
				}
				label := sidePaneTypeLabel(tabType)
				if controls.Button(c, controls.ButtonOptions{
					Label: label, Name: "打开" + label, ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					v.openSidePaneTab(tabType)
				}
			}
		})
	})
	if task, hasTask := v.deps.Workspaces.ActiveTask(active.Key()); hasTask {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Text(c, v.taskTitle(active.Key(), task.TaskID)).
				FontSize(float32(v.uiFontSize(tokens.UIFontLG))).
				Bold().TextColor(palette.MustColor(tokens.ColorForeground))
			ui.Column(c).Fill()
			if controls.Button(c, controls.ButtonOptions{
				Label: "置顶", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.mutate(task, contracts.TaskMutation{Kind: contracts.TaskMutationPin, Pinned: true})
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "归档", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.mutate(task, contracts.TaskMutation{Kind: contracts.TaskMutationArchive})
			}
		})
	} else {
		v.hint(c, palette, "从左侧选择一个任务。")
	}
	if v.state.previewPath != "" {
		v.hint(c, palette, "文件预览："+v.state.previewPath+"（随 ND21）")
	}
	ui.Divider(c)
}

func (v *View) activePaneScope() (contracts.PaneWorkspaceScope, bool) {
	scope, ok := v.deps.Workspaces.ActiveScope()
	if !ok {
		return contracts.PaneWorkspaceScope{}, false
	}
	return contracts.PaneWorkspaceScope{
		WorkspacePath:     scope.WorkspacePath,
		WorkspaceIdentity: scope.WorkspaceIdentity,
	}, true
}

func (v *View) activeSidePaneScope() (string, contracts.SidePaneVisibilityScope, bool) {
	scope, ok := v.deps.Workspaces.ActiveScope()
	if !ok {
		return "", contracts.SidePaneVisibilityScope{}, false
	}
	workspaceKey := scope.Key()
	owner := ""
	if task, hasTask := v.deps.Workspaces.ActiveTask(workspaceKey); hasTask {
		owner = task.TaskID
	}
	return workspaceKey, contracts.SidePaneVisibilityScope{WorkspaceKey: workspaceKey, OwnerTaskID: owner}, true
}

func (v *View) openSidePaneTab(tabType contracts.SidePaneTabType) {
	workspaceKey, scope, ok := v.activeSidePaneScope()
	if !ok {
		return
	}
	// Agent 浏览器标签由控制器创建，UI 只在 reconcile 中登记布局标签。
	if tabType == contracts.SidePaneBrowserUse {
		return
	}
	if tabType == contracts.SidePaneBrowser {
		if v.deps.Browser == nil || !v.deps.Browser.Available() {
			return
		}
		workspace, hasWorkspace := v.deps.Workspaces.ActiveScope()
		if !hasWorkspace {
			return
		}
		tabScope := app.BrowserTabScope{
			WorkspaceKey: workspace.Key(), WorkspacePath: workspace.WorkspacePath,
			WorkspaceIdentity: workspace.WorkspaceIdentity, SessionID: scope.OwnerTaskID,
			ClientMode: "desktop-continuous",
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), contracts.BrowserCommandTimeout)
			defer cancel()
			_, _ = v.deps.Browser.OpenHumanTab(ctx, tabScope, "", app.DefaultBrowserViewportPreference())
		}()
		return
	}
	tab := contracts.SidePaneTab{
		ID:           string(tabType),
		Type:         tabType,
		OwnerTaskID:  scope.OwnerTaskID,
		WorkspaceKey: workspaceKey,
		Title:        sidePaneTypeLabel(tabType),
	}
	if tabType == contracts.SidePaneTerminal {
		tab.ID = fmt.Sprintf("%s:%s", tabType, workspaceKey)
	}
	v.deps.Layout.OpenSidePaneTab(workspaceKey, tab)
}
