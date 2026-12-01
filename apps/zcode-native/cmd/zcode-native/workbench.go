package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/platform"
	"zcode-native/internal/ports"
	"zcode-native/internal/transport"
	internalui "zcode-native/internal/ui"
	"zcode-native/internal/ui/tokens"
	"zcode-native/internal/ui/workbench"
)

// workbenchRuntime 持有 ND09 控制器，供内容闭包与启动请求投递共享。
type workbenchRuntime struct {
	view       *workbench.View
	workspaces *app.WorkspaceController
	tasks      *app.TaskListController
	navigation *app.NavigationController
	center     *app.CommandCenterController
	shortcuts  *app.ShortcutController
	mentions   *app.MentionController
}

// newDraftController 装配隔离根下的草稿存储；存储不可用时退化为内存态。
func newDraftController(userDataRoot string) *app.DraftController {
	var store ports.DraftStore
	if fileStore, err := platform.NewFileDraftStore(userDataRoot); err != nil {
		log.Printf("草稿存储不可用: %v", err)
	} else {
		store = fileStore
	}
	return app.NewDraftController(store, nil)
}

// buildWorkbenchRuntime 在 Host ready 后装配工作台；数据面不可用时降级为空视图。
func buildWorkbenchRuntime(hostManager *app.HostManager, layout contracts.RootPaths, layoutController *app.LayoutController, draftController *app.DraftController, notify func()) *workbenchRuntime {
	var source ports.WorkbenchSource
	if hostManager != nil {
		conn, err := hostManager.Channel()
		if err != nil {
			log.Printf("工作台数据面不可用（降级运行）: %v", err)
		} else if client, clientErr := transport.NewWorkbenchClient(conn); clientErr != nil {
			log.Printf("工作台客户端构造失败（降级运行）: %v", clientErr)
		} else {
			source = client
		}
	}

	var historyStore ports.SearchHistoryStore
	if store, err := platform.NewFileSearchHistoryStore(layout.UserDataRoot); err != nil {
		log.Printf("搜索历史存储不可用: %v", err)
	} else {
		historyStore = store
	}

	workspaces := app.NewWorkspaceController(source, platform.DirectoryChecker{}, notify)
	tasks := app.NewTaskListController(source, notify)
	navigation := app.NewNavigationController(workspaces, tasks, notify)
	center := app.NewCommandCenterController(source, tasks, workspaces, historyStore, app.DefaultCommands(), notify)
	// ND12 默认生效表；设置页（ND31）接线后通过 SetOverrides 写入用户改绑。
	shortcuts := app.NewShortcutController(nil)
	// ND13 候选发现：@ 走 Host 有界文件搜索，# 走任务列表，/ 走内置命令；其余目录待接入。
	mentions := app.NewMentionController(source, app.NewWorkbenchMentionCatalog(tasks, workspaces, app.DefaultCommands()), notify)
	// workspace 事件只触发失效；任务事实仍以 Host 查询结果为准。
	workspaces.SetEventHook(func(workspaceKey string) {
		tasks.Invalidate(workspaceKey)
		mentions.Invalidate(workspaceKey)
	})
	workspaces.EnsureSettings()
	if layoutController != nil {
		layoutController.SetNotify(notify)
	}
	if draftController != nil {
		draftController.SetNotify(notify)
	}

	view := workbench.New(workbench.Deps{
		Workspaces: workspaces,
		Tasks:      tasks,
		Navigation: navigation,
		Center:     center,
		Layout:     layoutController,
		Drafts:     draftController,
		Shortcuts:  shortcuts,
		Mentions:   mentions,
		OpenFolder: func() (string, bool) {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "打开工作区", Directory: true})
			if err != nil || len(paths) == 0 {
				return "", false
			}
			return paths[0], true
		},
	})
	return &workbenchRuntime{view: view, workspaces: workspaces, tasks: tasks, navigation: navigation, center: center, shortcuts: shortcuts, mentions: mentions}
}

// renderSplash 在 Host 连接前显示占位内容。
func renderSplash(c *ui.Context, title string) {
	ui.Column(c).Fill().Children(func() {
		internalui.TitleBar(c, title)
		ui.Column(c).Fill().Center().Gap(float32(tokens.Space3)).Children(func() {
			ui.Text(c, title).FontSize(20).Bold()
			ui.Text(c, "正在连接窗口 Host…").
				FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize)))
		})
	})
}
