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
}

// buildWorkbenchRuntime 在 Host ready 后装配工作台；数据面不可用时降级为空视图。
func buildWorkbenchRuntime(hostManager *app.HostManager, layout contracts.RootPaths, layoutController *app.LayoutController, notify func()) *workbenchRuntime {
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
	// workspace 事件只触发失效；任务事实仍以 Host 查询结果为准。
	workspaces.SetEventHook(func(workspaceKey string) { tasks.Invalidate(workspaceKey) })
	workspaces.EnsureSettings()
	if layoutController != nil {
		layoutController.SetNotify(notify)
	}

	view := workbench.New(workbench.Deps{
		Workspaces: workspaces,
		Tasks:      tasks,
		Navigation: navigation,
		Center:     center,
		Layout:     layoutController,
		OpenFolder: func() (string, bool) {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "打开工作区", Directory: true})
			if err != nil || len(paths) == 0 {
				return "", false
			}
			return paths[0], true
		},
	})
	return &workbenchRuntime{view: view, workspaces: workspaces, tasks: tasks, navigation: navigation, center: center}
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
