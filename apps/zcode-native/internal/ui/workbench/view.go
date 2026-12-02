// Package workbench 只读 app 快照；异步事实经控制器通知窗口重绘。
package workbench

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	internalui "zcode-native/internal/ui"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// Deps 是视图依赖的控制器与平台动作。
type Deps struct {
	Workspaces *app.WorkspaceController
	Tasks      *app.TaskListController
	Navigation *app.NavigationController
	Center     *app.CommandCenterController
	Layout     *app.LayoutController
	Drafts     *app.DraftController
	Shortcuts  *app.ShortcutController
	Mentions   *app.MentionController
	// Attachments 是 composer 附件唯一所有者；nil 时隐藏附件入口。
	Attachments *app.AttachmentController
	// Commands 是 ND15 命令提交与待对账账本的唯一 owner；nil 时发送降级为只读提示。
	Commands *app.SessionCommandController
	// Shares 是 ND19 分享发布/导入的唯一 owner；nil 时隐藏分享入口。
	Shares *app.ShareController
	// SideChat 是 ND19 选区侧聊的创建 owner；nil 时隐藏侧聊动作。
	SideChat *app.SideChatController
	// Files 是 ND21 文件树的唯一 owner；nil 时隐藏文件视图。
	Files *app.FileTreeController
	// Preview 是 ND21 只读代码预览与行评论的 owner；nil 时隐藏预览正文。
	Preview *app.FilePreviewController
	Git     *app.GitController // ND22 唯一 Git 查询/提交 owner；nil 时只读不可用。
	// Terminal 是 ND23 底部/侧栏终端会话 owner；nil 时隐藏终端入口。
	Terminal *app.TerminalController
	// BackgroundBash 是 ND23 后台输出轮询 owner；nil 时后台标签显示不可用。
	BackgroundBash *app.BackgroundBashController
	// SubmitDraft 是仅测试/嵌入注入的同步发送缝；生产装配只使用 Commands。
	SubmitDraft func(contracts.ComposerDraft) error
	// OpenFolder 打开原生目录选择器；返回空表示取消。
	OpenFolder func() (string, bool)
	// OpenFiles 打开原生多选文件框；返回空表示取消。
	OpenFiles func() ([]string, bool)
	// ReadClipboard 读取剪贴板附件；纯文本返回空载荷。
	ReadClipboard func() ClipboardPayload
	// Palette 可覆盖主题解析，供测试注入固定色板。
	Palette func() theme.Palette
	// Redraw 请求窗口重绘；异步动作完成后由视图显式调用。
	Redraw func()
}

// View 是工作台根视图。
type View struct {
	deps  Deps
	state viewState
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
		},
	}
}

// Content 构建整窗内容。
func (v *View) Content(c *ui.Context) {
	palette := v.palette()
	v.applyPendingCopy(c)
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
				FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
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
			FontSize(float32(tokens.UIFontSize(tokens.UIFontLG, tokens.DefaultUIFontSize))).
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
		FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
		Bold().TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
}

func (v *View) hint(c *ui.Context, palette theme.Palette, text string) {
	ui.Text(c, text).
		FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).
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
