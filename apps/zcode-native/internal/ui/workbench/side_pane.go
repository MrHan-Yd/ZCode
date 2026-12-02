package workbench

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// 右侧辅助面板：标签条、溢出总览与最小占位内容。
// 标签状态由 app.LayoutController 按 workspace 隔离；打开/关闭不会停止会话。

func sidePaneTypeLabel(tabType contracts.SidePaneTabType) string {
	switch tabType {
	case contracts.SidePaneBashOutput:
		return "后台输出"
	case contracts.SidePaneBrowser:
		return "浏览器"
	case contracts.SidePaneGit:
		return "Git"
	case contracts.SidePaneCodeViewer:
		return "代码查看"
	case contracts.SidePaneTreemapping:
		return "Treemap"
	case contracts.SidePaneWhiteboard:
		return "白板"
	case contracts.SidePaneModelTrajectory:
		return "模型轨迹"
	case contracts.SidePaneDeveloperTools:
		return "开发者工具"
	case contracts.SidePaneTerminal:
		return "终端"
	case contracts.SidePaneBrowserUse:
		return "Agent 浏览器"
	case contracts.SidePaneSubagentSession:
		return "子代理会话"
	case contracts.SidePaneSubagentDirectory:
		return "子代理目录"
	case contracts.SidePaneSelectionSideChat:
		return "选区侧聊"
	case contracts.SidePanePlanDetail:
		return "计划详情"
	case contracts.SidePaneWorkflowRun:
		return "工作流运行"
	case contracts.SidePaneWorkflowRunDir:
		return "工作流目录"
	case contracts.SidePaneWorkflowActor:
		return "工作流 Actor"
	case contracts.SidePaneWorkflowWorkspace:
		return "工作流 Workspace"
	case contracts.SidePaneWorkflowArtifact:
		return "工作流产物"
	default:
		return string(tabType)
	}
}

func sidePaneTabLabel(tab contracts.SidePaneTab) string {
	if tab.Title != "" {
		return tab.Title
	}
	return sidePaneTypeLabel(tab.Type)
}

func (v *View) sidePanel(c *ui.Context, palette theme.Palette) {
	workspaceKey, scope, ok := v.activeSidePaneScope()
	if !ok || v.deps.Layout == nil {
		return
	}
	state := v.deps.Layout.SidePane(workspaceKey)
	var tabs []contracts.SidePaneTab
	if state != nil {
		tabs = contracts.VisibleSidePaneTabs(state.Tabs, scope)
	}
	activeID := contracts.ResolveActiveSidePaneTabID(state, scope, "")
	if v.deps.BackgroundBash != nil {
		activeBash := ""
		for _, tab := range tabs {
			if tab.ID == activeID && tab.Type == contracts.SidePaneBashOutput {
				activeBash = tab.ID
			}
		}
		v.deps.BackgroundBash.SetVisibleWorkspace(workspaceKey, activeBash)
	}

	ui.Column(c).Width(320).FillHeight().
		Padding(float32(tokens.Space3)).
		Gap(float32(tokens.Space2)).
		Background(palette.MustColor(tokens.ColorSidebar)).
		Children(func() {
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				ui.Text(c, "右侧面板").
					Bold().
					FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
					TextColor(palette.MustColor(tokens.ColorForeground))
				ui.Column(c).Fill()
				if controls.Button(c, controls.ButtonOptions{
					Label: "总览", Name: "标签总览", ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					v.state.overviewOpen = true
				}
			})
			if len(tabs) == 0 {
				v.sidePaneEmpty(c, palette)
				v.sidePaneActions(c, palette, workspaceKey, scope, activeID)
				return
			}
			ui.Scroll(c).FillWidth().ScrollbarAxes(true, false).Children(func() {
				ui.Row(c).Gap(float32(tokens.Space1)).Children(func() {
					for _, tab := range tabs {
						variant := controls.ButtonSecondary
						if tab.ID == activeID {
							variant = controls.ButtonPrimary
						}
						if controls.Button(c, controls.ButtonOptions{
							Label: sidePaneTabLabel(tab), Name: "激活标签 " + sidePaneTabLabel(tab),
							Variant: variant, ParentRadius: tokens.RadiusLG, Palette: &palette,
						}) {
							v.deps.Layout.ActivateSidePaneTab(workspaceKey, tab.ID)
						}
					}
				})
			})
			v.sidePaneActions(c, palette, workspaceKey, scope, activeID)
			// 关闭动作发生在本次渲染中；必须按新状态重算，避免用旧 tabs 重新 Ensure 已释放的终端。
			if latest := v.deps.Layout.SidePane(workspaceKey); latest != nil {
				tabs = contracts.VisibleSidePaneTabs(latest.Tabs, scope)
				activeID = contracts.ResolveActiveSidePaneTabID(latest, scope, "")
			} else {
				tabs, activeID = nil, ""
			}
			ui.Divider(c)
			v.sidePaneContent(c, palette, tabs, activeID)
		})
}

func (v *View) sidePaneEmpty(c *ui.Context, palette theme.Palette) {
	v.hint(c, palette, "还没有打开的辅助标签。")
	ui.Row(c).Gap(float32(tokens.Space1)).Children(func() {
		for _, tabType := range []contracts.SidePaneTabType{
			contracts.SidePaneTerminal, contracts.SidePaneBrowser,
			contracts.SidePaneGit, contracts.SidePaneDeveloperTools,
		} {
			label := sidePaneTypeLabel(tabType)
			if controls.Button(c, controls.ButtonOptions{
				Label: label, Name: "打开" + label, ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.openSidePaneTab(tabType)
			}
		}
	})
}

func (v *View) sidePaneActions(c *ui.Context, palette theme.Palette, workspaceKey string, scope contracts.SidePaneVisibilityScope, activeID string) {
	recent := v.deps.Layout.RecentClosedSidePaneTabs(workspaceKey)
	ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			if controls.Button(c, controls.ButtonOptions{
				Label: "关闭", Name: "关闭当前标签", Disabled: activeID == "",
				ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.closeSidePaneTab(workspaceKey, activeID, true)
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "关闭其他", Name: "关闭其他标签", Disabled: activeID == "",
				ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.closeOtherSidePaneTabs(workspaceKey, activeID, scope)
			}
		})
		ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			if controls.Button(c, controls.ButtonOptions{
				Label: "全部关闭", Name: "关闭全部标签", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.closeAllSidePaneTabs(workspaceKey, scope)
			}
			if controls.Button(c, controls.ButtonOptions{
				Label: "重开", Name: "重新打开最近关闭标签", Disabled: len(recent) == 0,
				ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.deps.Layout.RestoreRecentClosedSidePaneTab(workspaceKey, recent[0].Tab.ID)
			}
		})
	})
}

func (v *View) sidePaneContent(c *ui.Context, palette theme.Palette, tabs []contracts.SidePaneTab, activeID string) {
	var active *contracts.SidePaneTab
	for index := range tabs {
		if tabs[index].ID == activeID {
			active = &tabs[index]
			break
		}
	}
	if active == nil {
		v.hint(c, palette, "选择或打开一个标签。")
		return
	}
	if active.Type == contracts.SidePaneSelectionSideChat && active.SessionID != "" {
		v.sideChatPanel(c, palette, *active)
		return
	}
	if active.Type == contracts.SidePaneSubagentSession && active.SessionID != "" {
		v.subagentSessionPanel(c, palette, *active)
		return
	}
	if active.Type == contracts.SidePaneSubagentDirectory && active.SessionID != "" {
		v.subagentDirectoryPanel(c, palette, *active)
		return
	}
	if active.Type == contracts.SidePaneGit {
		v.gitPanel(c, palette, *active)
		return
	}
	if active.Type == contracts.SidePaneCodeViewer && active.SourcePath != "" {
		v.filePreviewPanel(c, palette, *active)
		return
	}
	if active.Type == contracts.SidePaneTerminal {
		workspaceKey, _, ok := v.activeSidePaneScope()
		scope, scopeOK := v.deps.Workspaces.ActiveScope()
		if ok && scopeOK && scope.Key() == workspaceKey {
			v.sideTerminalPanel(c, palette, *active, workspaceKey, scope)
		}
		return
	}
	if active.Type == contracts.SidePaneBashOutput {
		workspaceKey, _, ok := v.activeSidePaneScope()
		scope, scopeOK := v.deps.Workspaces.ActiveScope()
		if ok && scopeOK && scope.Key() == workspaceKey {
			v.backgroundBashPanel(c, palette, *active, workspaceKey, scope)
		}
		return
	}
	ui.Column(c).Fill().Padding(float32(tokens.Space2)).Gap(float32(tokens.Space2)).Children(func() {
		ui.Text(c, sidePaneTabLabel(*active)).
			Bold().
			TextColor(palette.MustColor(tokens.ColorForeground))
		v.hint(c, palette, fmt.Sprintf("类型：%s · 工作区：%s", sidePaneTypeLabel(active.Type), active.WorkspaceKey))
		v.hint(c, palette, sidePanePlaceholder(active.Type))
	})
}

func sidePanePlaceholder(tabType contracts.SidePaneTabType) string {
	switch tabType {
	case contracts.SidePaneTerminal:
		return "从底部或 Header 打开终端。"
	case contracts.SidePaneBrowser, contracts.SidePaneBrowserUse:
		return "浏览器与 CDP 随 ND28。"
	case contracts.SidePaneCodeViewer:
		return "从左侧文件视图打开文件；PDF/Office/PPTX 富内容随 ND25–ND27。"
	case contracts.SidePanePlanDetail:
		return "计划详情随 ND29。"
	case contracts.SidePaneWorkflowRun, contracts.SidePaneWorkflowRunDir,
		contracts.SidePaneWorkflowActor, contracts.SidePaneWorkflowWorkspace,
		contracts.SidePaneWorkflowArtifact:
		return "工作流详情随 ND29/ND30。"
	case contracts.SidePaneBashOutput:
		return "从后台工具行打开输出。"
	case contracts.SidePaneWhiteboard, contracts.SidePaneModelTrajectory:
		return "该视图随 ND43。"
	case contracts.SidePaneSelectionSideChat:
		return "选区侧聊随 ND19。"
	default:
		return "该标签的正文尚未迁移。"
	}
}

// closeSidePaneTab 关闭标签并释放其终端/后台输出资源；最近关闭只保留标签元数据。
func (v *View) closeSidePaneTab(workspaceKey, tabID string, remember bool) bool {
	tab, ok := v.sidePaneTab(workspaceKey, tabID)
	if !ok {
		return false
	}
	if !v.deps.Layout.CloseSidePaneTab(workspaceKey, tabID, remember) {
		return false
	}
	v.releaseSidePaneTab(tab)
	return true
}

func (v *View) closeOtherSidePaneTabs(workspaceKey, tabID string, scope contracts.SidePaneVisibilityScope) bool {
	state := v.deps.Layout.SidePane(workspaceKey)
	if state == nil {
		return false
	}
	var removed []contracts.SidePaneTab
	for _, tab := range contracts.VisibleSidePaneTabs(state.Tabs, scope) {
		if tab.ID != tabID {
			removed = append(removed, tab)
		}
	}
	if !v.deps.Layout.CloseOtherSidePaneTabs(workspaceKey, tabID, scope) {
		return false
	}
	for _, tab := range removed {
		v.releaseSidePaneTab(tab)
	}
	return true
}

func (v *View) closeAllSidePaneTabs(workspaceKey string, scope contracts.SidePaneVisibilityScope) bool {
	state := v.deps.Layout.SidePane(workspaceKey)
	if state == nil {
		return false
	}
	removed := contracts.VisibleSidePaneTabs(state.Tabs, scope)
	if !v.deps.Layout.CloseAllSidePaneTabs(workspaceKey, scope) {
		return false
	}
	for _, tab := range removed {
		v.releaseSidePaneTab(tab)
	}
	return true
}

func (v *View) sidePaneTab(workspaceKey, tabID string) (contracts.SidePaneTab, bool) {
	if v.deps.Layout == nil {
		return contracts.SidePaneTab{}, false
	}
	state := v.deps.Layout.SidePane(workspaceKey)
	if state == nil {
		return contracts.SidePaneTab{}, false
	}
	for _, tab := range state.Tabs {
		if tab.ID == tabID {
			return tab, true
		}
	}
	return contracts.SidePaneTab{}, false
}

func (v *View) releaseSidePaneTab(tab contracts.SidePaneTab) {
	switch tab.Type {
	case contracts.SidePaneTerminal:
		if v.deps.Terminal != nil {
			v.deps.Terminal.CloseSide(tab.ID)
		}
	case contracts.SidePaneBashOutput:
		if v.deps.BackgroundBash != nil {
			v.deps.BackgroundBash.Close(tab.ID)
		}
		delete(v.state.terminal.background, tab.ID)
		delete(v.state.terminal.backgroundErrors, tab.ID)
	case contracts.SidePaneCodeViewer:
		v.releaseCodeViewerTab(tab)
	}
}

func (v *View) sidePaneOverview(c *ui.Context, palette theme.Palette) {
	workspaceKey, scope, ok := v.activeSidePaneScope()
	if !ok || v.deps.Layout == nil {
		return
	}
	state := v.deps.Layout.SidePane(workspaceKey)
	var tabs []contracts.SidePaneTab
	if state != nil {
		tabs = contracts.VisibleSidePaneTabs(state.Tabs, scope)
	}
	recent := v.deps.Layout.RecentClosedSidePaneTabs(workspaceKey)
	controls.Dialog(c, controls.DialogOptions{
		Open: &v.state.overviewOpen, Title: "右侧面板标签", Palette: &palette,
	}, func() {
		ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			if len(tabs) == 0 {
				v.hint(c, palette, "当前范围没有标签。")
			}
			for _, tab := range tabs {
				if controls.Button(c, controls.ButtonOptions{
					Label: sidePaneTabLabel(tab), Name: "切换到 " + sidePaneTabLabel(tab),
					ParentRadius: tokens.RadiusLG, Palette: &palette,
				}) {
					v.deps.Layout.ActivateSidePaneTab(workspaceKey, tab.ID)
					v.state.overviewOpen = false
				}
			}
			if len(recent) > 0 {
				ui.Divider(c)
				v.sectionTitle(c, palette, "最近关闭")
				for _, item := range recent {
					if controls.Button(c, controls.ButtonOptions{
						Label: "重开 " + sidePaneTabLabel(item.Tab), Name: "重开 " + sidePaneTabLabel(item.Tab),
						ParentRadius: tokens.RadiusLG, Palette: &palette,
					}) {
						v.deps.Layout.RestoreRecentClosedSidePaneTab(workspaceKey, item.Tab.ID)
						v.state.overviewOpen = false
					}
				}
			}
		})
	})
}
