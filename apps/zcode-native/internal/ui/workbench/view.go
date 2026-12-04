// Package workbench 只读 app 快照；异步事实经控制器通知窗口重绘。
package workbench

import (
	"fmt"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	internalui "zcode-native/internal/ui"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// Deps 是视图依赖的控制器与平台动作；定义见 deps.go。

// View 是工作台根视图。
type View struct {
	deps                 Deps
	state                viewState
	launchMu             sync.Mutex
	pendingShareImports  []string
	pendingMenuCommands  []contracts.ShortcutCommandID
	settingsFolderMu     sync.Mutex
	settingsFolderResult *settingsFolderResult
}

type viewState struct {
	archived        bool
	previewPath     string
	centerOpen      bool
	centerQuery     string
	manualScope     contracts.SearchScope
	centerSelection int
	centerList      ui.ListState
	expanded        map[string]bool
	ratioDrag       *ratioDragState
	overviewOpen    bool
	draft           draftBufferState
	mention         mentionViewState
	attachment      attachmentViewState
	command         commandViewState
	interaction     interactionViewState
	conversation    conversationViewState
	share           shareViewState
	sideChat        sideChatViewState
	status          statusPanelViewState
	files           filesViewState
	preview         previewViewState
	git             gitViewState
	terminal        terminalViewState
	browser         browserViewState
	workflow        workflowViewState
	settings        settingsViewState
}

// New 构造工作台视图。
func New(deps Deps) *View {
	if deps.Shortcuts == nil {
		deps.Shortcuts = app.NewShortcutController(nil)
	}
	return &View{
		deps: deps,
		state: viewState{
			manualScope:  contracts.SearchScopeAll,
			expanded:     map[string]bool{},
			command:      newCommandViewState(),
			interaction:  newInteractionViewState(),
			conversation: newConversationViewState(),
			share:        newShareViewState(),
			sideChat:     newSideChatViewState(),
			status:       newStatusPanelViewState(),
			preview:      newPreviewViewState(),
			terminal:     newTerminalViewState(),
			browser:      newBrowserViewState(),
			workflow:     newWorkflowViewState(),
			settings:     newSettingsViewState(),
		},
	}
}

// Content 构建整窗内容。
func (v *View) Content(c *ui.Context) {
	defer func() { v.state.settings.inputConsumed = false }()
	v.reconcileShareImportLaunch()
	v.reconcileMenuCommands(c)
	v.reconcileSettingsFolder()
	v.syncSettingsFollowup()
	palette := v.palette()
	contentTheme := *c.Theme()
	contentTheme.FontSize = float32(v.uiFontSize(tokens.UIFontBase))
	c.SetTheme(&contentTheme)
	v.menuShortcutFallback(c)
	if v.matchesCommandShortcut(c, contracts.ShortcutCommandOpenSettings) {
		v.openSettings("")
	}
	if v.matchesCommandShortcut(c, contracts.ShortcutCommandSwitchTheme) {
		v.cycleSettingsTheme()
	}
	v.applyPendingCopy(c)
	v.reconcileBrowser(c)
	if v.matchesCommandShortcut(c, contracts.ShortcutCommandToggleTerminal) {
		v.toggleBottomTerminal()
	}
	if v.deps.Terminal != nil {
		open := make([]string, 0)
		for _, state := range v.deps.Workspaces.Scopes() {
			open = append(open, state.Key())
		}
		v.deps.Terminal.ReconcileWorkspaces(open)
		v.pruneTerminalRuntimes()
	}
	if v.deps.BackgroundBash != nil {
		open := make([]string, 0)
		for _, state := range v.deps.Workspaces.Scopes() {
			open = append(open, state.Key())
		}
		v.deps.BackgroundBash.ReconcileWorkspaces(open)
	}
	if v.matchesCommandShortcut(c, contracts.ShortcutCommandOpenCommandCenter) {
		if v.state.centerOpen {
			v.closeCenter()
		} else {
			v.openCenter()
		}
	}
	if v.state.centerOpen && c.Shortcut(0, ui.KeyEscape) {
		v.closeCenter()
	}
	ui.Column(c).Fill().Background(palette.MustColor(tokens.ColorBackground)).Children(func() {
		internalui.TitleBar(c, "ZCode Native")
		if v.state.settings.open {
			v.settingsPage(c, palette)
			return
		}
		ui.Row(c).Fill().FillWidth().Children(func() {
			v.sidebar(c, palette)
			ui.Column(c).Width(1).FillHeight().Background(palette.MustColor(tokens.ColorBorder))
			v.main(c, palette)
		})
	})
	if v.state.centerOpen {
		v.commandCenter(c, palette)
	}
	if v.state.overviewOpen {
		v.sidePaneOverview(c, palette)
	}
	v.interactionLayer(c, palette)
	v.shareDialogs(c, palette)
	v.gitDialogs(c, palette)
}

func (v *View) sidebar(c *ui.Context, palette theme.Palette) {
	ui.Column(c).Width(280).FillHeight().
		Padding(float32(tokens.Space3)).
		Gap(float32(tokens.Space2)).
		Background(palette.MustColor(tokens.ColorSidebar)).
		Children(func() {
			if v.settingsButton(c, palette, v.settingsText("设置", "Settings"), "", false) {
				v.openSettings("")
			}
			v.sidebarModeToggle(c, palette)
			if v.state.files.files {
				v.fileTreePanel(c, palette)
				return
			}
			pinned := v.loadSection(contracts.TaskListPinned)
			timeline := v.loadSection(contracts.TaskListTimeline)
			states := v.deps.Workspaces.States()
			groups := app.GroupTasksByWorkspace(timeline.Items)
			if controls.Button(c, controls.ButtonOptions{
				Label: "命令中心", Tooltip: "Ctrl+K", ParentRadius: tokens.RadiusLG, Palette: &palette,
			}) {
				v.openCenter()
			}
			ui.Scroll(c).Fill().Children(func() {
				ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
					if len(pinned.Items) > 0 {
						v.sectionTitle(c, palette, "置顶")
						for _, item := range pinned.Items {
							v.taskRow(c, palette, item, false)
						}
					}
					v.projectHeader(c, palette)
					openKeys := map[string]struct{}{}
					for _, state := range states {
						openKeys[state.Scope.Key()] = struct{}{}
						v.workspaceRow(c, palette, state, groups)
					}
					v.recentRows(c, palette, openKeys)
					v.archiveToggle(c, palette)
					if v.state.archived {
						archived := v.loadSection(contracts.TaskListArchived)
						v.sectionTitle(c, palette, "归档任务")
						if len(archived.Items) == 0 {
							v.hint(c, palette, "没有归档任务")
						}
						for _, item := range archived.Items {
							v.archivedRow(c, palette, item)
						}
					}
					if len(states) == 0 {
						v.hint(c, palette, "还没有打开的工作区")
					}
				})
			})
			ui.Text(c, fmt.Sprintf("%d 个工作区", len(states))).
				FontSize(float32(v.uiFontSize(tokens.UIFontXS))).
				TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
		})
}

func (v *View) projectHeader(c *ui.Context, palette theme.Palette) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		v.sectionTitle(c, palette, "项目")
		ui.Column(c).Fill()
		if controls.Button(c, controls.ButtonOptions{
			Label: "打开文件夹", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.pickFolder()
		}
	})
}

func (v *View) workspaceRow(c *ui.Context, palette theme.Palette, state contracts.WorkspaceState, groups []app.TaskWorkspaceGroup) {
	label := filepath.Base(state.Scope.WorkspacePath)
	if state.Availability != contracts.WorkspaceAvailabilityAvailable {
		label += "（不可用）"
	}
	variant := controls.ButtonSecondary
	if state.Active {
		variant = controls.ButtonPrimary
	}
	if controls.Button(c, controls.ButtonOptions{
		Label:        label,
		Tooltip:      state.Scope.WorkspacePath,
		Variant:      variant,
		Disabled:     state.Availability != contracts.WorkspaceAvailabilityAvailable,
		ParentRadius: tokens.RadiusLG,
		Palette:      &palette,
	}) {
		v.deps.Workspaces.SetActive(state.Scope.Key())
	}
	for _, group := range groups {
		if group.Key != state.Scope.Key() {
			continue
		}
		for _, item := range group.Items {
			v.taskRow(c, palette, item, true)
		}
	}
}

func (v *View) recentRows(c *ui.Context, palette theme.Palette, openKeys map[string]struct{}) {
	recent := v.deps.Workspaces.RecentProjects()
	shown := 0
	for _, path := range recent {
		if _, open := openKeys[path]; open {
			continue
		}
		if shown == 0 {
			v.sectionTitle(c, palette, "最近项目")
		}
		shown++
		if controls.Button(c, controls.ButtonOptions{
			Label: filepath.Base(path), Tooltip: path, ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.openPath(path)
		}
	}
}

func (v *View) archiveToggle(c *ui.Context, palette theme.Palette) {
	label := "查看归档"
	if v.state.archived {
		label = "返回任务"
	}
	if controls.Button(c, controls.ButtonOptions{Label: label, ParentRadius: tokens.RadiusLG, Palette: &palette}) {
		v.state.archived = !v.state.archived
	}
}

func (v *View) taskRow(c *ui.Context, palette theme.Palette, item contracts.TaskListItem, indented bool) {
	variant := controls.ButtonSecondary
	activeTask, ok := v.deps.Workspaces.ActiveTask(item.WorkspaceKey())
	if ok && activeTask.TaskID == item.TaskID {
		variant = controls.ButtonPrimary
	}
	label := item.Title
	if indented {
		label = "  " + label
	}
	if controls.Button(c, controls.ButtonOptions{
		Label: label, Tooltip: item.DisplaySnippet(), Variant: variant,
		ParentRadius: tokens.RadiusLG, Palette: &palette,
	}) {
		if err := v.deps.Navigation.VisitTask(item.Address()); err == nil && v.state.centerOpen {
			v.closeCenter()
		}
	}
}

func (v *View) archivedRow(c *ui.Context, palette theme.Palette, item contracts.TaskListItem) {
	ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
		if controls.Button(c, controls.ButtonOptions{
			Label: item.Title, ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			_ = v.deps.Navigation.VisitTask(item.Address())
		}
		ui.Column(c).Fill()
		if controls.Button(c, controls.ButtonOptions{
			Label: "恢复", ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.mutate(item.Address(), contracts.TaskMutation{Kind: contracts.TaskMutationUnarchive})
		}
	})
}

func (v *View) main(c *ui.Context, palette theme.Palette) {
	active, ok := v.deps.Workspaces.ActiveScope()
	ui.Column(c).Fill().FillWidth().Padding(float32(tokens.Space6)).Gap(float32(tokens.Space3)).
		Background(palette.MustColor(tokens.ColorBackground)).Children(func() {
		if !ok {
			v.emptyMain(c, palette)
			return
		}
		v.workspaceHeader(c, palette, active)
		ui.Row(c).Fill().FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			ui.Column(c).Fill().Children(func() {
				if v.deps.Layout == nil {
					v.hint(c, palette, "分屏布局不可用。")
					return
				}
				v.layoutArea(c, palette)
			})
			if v.deps.Layout != nil {
				ui.Column(c).Width(1).FillHeight().Background(palette.MustColor(tokens.ColorBorder))
				v.sidePanel(c, palette)
			}
		})
		v.bottomTerminalPanel(c, palette, active)
	})
}

func (v *View) emptyMain(c *ui.Context, palette theme.Palette) {
	ui.Column(c).Fill().Center().Gap(float32(tokens.Space3)).Children(func() {
		ui.Text(c, "打开一个工作区开始").
			FontSize(float32(v.uiFontSize(tokens.UIFontLG))).
			Bold().TextColor(palette.MustColor(tokens.ColorForeground))
		v.hint(c, palette, "Ctrl+K 打开命令中心")
		if controls.Button(c, controls.ButtonOptions{
			Label: "打开文件夹", Variant: controls.ButtonPrimary, ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.pickFolder()
		}
	})
}

func (v *View) sectionTitle(c *ui.Context, palette theme.Palette, text string) {
	ui.Text(c, text).
		FontSize(float32(v.uiFontSize(tokens.UIFontXS))).
		Bold().TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
}

func (v *View) hint(c *ui.Context, palette theme.Palette, text string) {
	ui.Text(c, text).
		FontSize(float32(v.uiFontSize(tokens.UIFontSM))).
		TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
}

func (v *View) loadSection(kind contracts.TaskListKind) app.TaskListView {
	query, ok := v.sectionQuery(kind)
	if !ok {
		return app.TaskListView{Query: contracts.TaskListQuery{Kind: kind}}
	}
	v.deps.Tasks.QueryAsync(query)
	return v.deps.Tasks.Snapshot(query)
}

func (v *View) sectionQuery(kind contracts.TaskListKind) (contracts.TaskListQuery, bool) {
	scopes := v.deps.Workspaces.Scopes()
	if len(scopes) == 0 {
		return contracts.TaskListQuery{}, false
	}
	return contracts.TaskListQuery{
		Kind:   kind,
		Scopes: scopes,
		SortBy: contracts.TaskListSortUpdated,
		Limit:  80,
	}, true
}
