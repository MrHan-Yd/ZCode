package workbench

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// Git 事实、写门禁和异步请求归 GitController；这里仅保存各工作区的视图状态。
type gitViewState struct {
	workspaces map[string]*gitWorkspaceViewState
}

type gitWorkspaceViewState struct {
	route, search, error                                   string
	expanded                                               map[string]bool
	filesList, graphList                                   ui.ListState
	diffLists                                              map[string]*ui.ListState
	graphSearch, graphBranch, graphAuthor, graphDate       string
	graphRegex, graphCase                                  bool
	graphSelected                                          int
	branchSearch, branchName, branchStart                  string
	commitOpen, modelOpen, discardOpen, networkOpen        bool
	commitSubmitting, discardSubmitting, networkSubmitting bool
	commitWasOpen                                          bool
	autoSubmit                                             int
	graphOpen                                              bool
	network                                                string
	message                                                *ui.TextBuffer
	messageVersion, messageRevision                        uint64
}

func newGitViewState() gitViewState {
	return gitViewState{workspaces: map[string]*gitWorkspaceViewState{}}
}

func (v *View) gitState(key string) *gitWorkspaceViewState {
	if v.state.git.workspaces == nil {
		v.state.git = newGitViewState()
	}
	state := v.state.git.workspaces[key]
	if state == nil {
		state = &gitWorkspaceViewState{route: "changes", expanded: map[string]bool{}, diffLists: map[string]*ui.ListState{}, graphSelected: -1, graphDate: "全部时间"}
		v.state.git.workspaces[key] = state
	}
	return state
}

func (v *View) gitHeader(c *ui.Context, palette theme.Palette, scope contracts.WorkspaceScope) {
	key := scope.Key()
	if v.deps.Git == nil {
		if gitButton(c, palette, "Git", "打开Git", false) {
			v.openSidePaneTab(contracts.SidePaneGit)
		}
		return
	}
	view := v.deps.Git.View(key)
	if view.Target != contracts.GitTargetFromScope(scope) {
		v.deps.Git.Open(contracts.GitTargetFromScope(scope))
		view = v.deps.Git.View(key)
	}
	ready := view.Loaded && view.Summary.Available() && view.Busy == ""
	commitLabel := "推送"
	if view.Summary.IsDirty || len(view.Datasets[contracts.GitSourceUnstaged].Changes)+len(view.Datasets[contracts.GitSourceStaged].Changes) > 0 {
		commitLabel = "提交"
	}
	controls.Menu(c, controls.MenuOptions{Label: "Git", Palette: &palette, Items: []controls.MenuItem{
		{Label: "更改", OnSelect: func() { v.openGitRoute(scope, "changes") }},
		{Label: "分支", Disabled: !ready, OnSelect: func() { v.openGitRoute(scope, "branches") }},
		{Label: "图谱", Disabled: !ready, OnSelect: func() { v.openGitRoute(scope, "graph") }},
		{Separator: true},
		{Label: commitLabel, Disabled: !ready || (commitLabel == "推送" && !view.Summary.CanPush()), OnSelect: func() {
			if commitLabel == "提交" {
				v.openGitCommit(key)
			} else {
				v.openGitNetwork(key, "push")
			}
		}},
		{Label: "拉取", Disabled: !ready || !view.Summary.CanPull(), OnSelect: func() { v.openGitNetwork(key, "pull") }},
	}}).Label("打开Git").Tooltip("Git · " + contracts.GitString(view.Summary.BranchName))
}

func (v *View) openGitRoute(scope contracts.WorkspaceScope, route string) {
	state := v.gitState(scope.Key())
	state.error = ""
	if v.deps.Git == nil || !v.deps.Git.Open(contracts.GitTargetFromScope(scope)) {
		return
	}
	if route == "graph" {
		// 原版图谱是独立弹层，不能把过滤栏塞进 320px 侧栏而令操作落到窗口外。
		state.graphOpen = true
		v.queryGitGraph(scope.Key())
		return
	}
	state.route = route
	v.openSidePaneTab(contracts.SidePaneGit)
	if route == "branches" {
		v.deps.Git.LoadBranches(scope.Key(), false)
	}
}

func gitButton(c *ui.Context, palette theme.Palette, label, name string, disabled bool) bool {
	return controls.Button(c, controls.ButtonOptions{
		Label: label, Name: name, Disabled: disabled, Variant: controls.ButtonSecondary,
		ParentRadius: tokens.RadiusXL, Palette: &palette,
	})
}

func (v *View) gitResult(key string, err error) {
	state := v.gitState(key)
	state.error = ""
	if err != nil {
		state.error = err.Error()
	}
}

func (v *View) gitPanel(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab) {
	scope, ok := v.deps.Workspaces.ActiveScope()
	if !ok || scope.Key() != tab.WorkspaceKey || v.deps.Git == nil || !v.deps.Git.Open(contracts.GitTargetFromScope(scope)) {
		v.hint(c, palette, "Git 服务未连接，当前为只读不可用状态。")
		return
	}
	key, state := scope.Key(), v.gitState(scope.Key())
	view := v.deps.Git.View(key)
	ui.Column(c).Fill().FillWidth().Gap(float32(tokens.Space2)).Children(func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			ui.Text(c, "Git · "+contracts.GitString(view.Summary.BranchName)).Bold().FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).TextColor(palette.MustColor(tokens.ColorForeground))
			ui.Column(c).Fill()
			if gitButton(c, palette, "刷新", "刷新 Git", view.Busy != "" || view.Loading) {
				v.deps.Git.Refresh(key)
			}
		})
		v.gitFeedback(c, palette, key, view)
		if !view.Loaded {
			if view.Loading {
				v.hint(c, palette, "正在读取 Git 仓库…")
			}
			return
		}
		if !view.Summary.IsGitAvailable {
			v.hint(c, palette, "当前环境未安装 Git。")
			return
		}
		if !view.Summary.IsRepository {
			v.hint(c, palette, "当前工作区不是 Git 仓库。")
			return
		}
		ui.Row(c).FillWidth().Gap(float32(tokens.Space1)).Children(func() {
			for _, entry := range []struct{ route, label string }{{"changes", "更改"}, {"branches", "分支"}, {"graph", "图谱"}} {
				if gitButton(c, palette, entry.label, "Git视图 "+entry.route, false) {
					v.openGitRoute(scope, entry.route)
				}
			}
		})
		switch state.route {
		case "branches":
			v.gitBranches(c, palette, key, view)
		case "graph":
			v.gitGraph(c, palette, key, view)
		default:
			v.gitChanges(c, palette, scope, view)
		}
	})
}

func (v *View) gitFeedback(c *ui.Context, palette theme.Palette, key string, view app.GitView) {
	for _, message := range []string{view.Error, view.OperationError, v.gitState(key).error} {
		if message != "" {
			ui.Text(c, message).FontSize(float32(tokens.UIFontSize(tokens.UIFontSM, tokens.DefaultUIFontSize))).TextColor(palette.MustColor(tokens.ColorDestructive))
		}
	}
	if view.Busy != "" {
		v.hint(c, palette, "正在"+view.Busy+"…")
	}
	if view.OperationMessage != "" {
		v.hint(c, palette, view.OperationMessage)
	}
	if view.Loaded && view.Summary.Available() {
		v.hint(c, palette, fmt.Sprintf("↑ %d · ↓ %d", view.Summary.Ahead, view.Summary.Behind))
	}
}

// 隐藏只停订阅与未提交生成；已接受的 Git 写操作始终由控制器完成。
func (v *View) gitVisible(key string) bool {
	if v.state.files.files {
		return true
	}
	if v.deps.Layout == nil {
		return false
	}
	_, scope, ok := v.activeSidePaneScope()
	if !ok || scope.WorkspaceKey != key {
		return false
	}
	pane := v.deps.Layout.SidePane(key)
	active := contracts.ResolveActiveSidePaneTabID(pane, scope, "")
	if pane != nil {
		for _, tab := range contracts.VisibleSidePaneTabs(pane.Tabs, scope) {
			if tab.ID == active && tab.Type == contracts.SidePaneGit {
				return true
			}
		}
	}
	return false
}
