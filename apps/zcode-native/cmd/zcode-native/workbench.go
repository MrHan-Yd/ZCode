package main

import (
	"context"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/platform"
	browserplatform "zcode-native/internal/platform/browser"
	"zcode-native/internal/platform/office"
	"zcode-native/internal/platform/pdfium"
	"zcode-native/internal/ports"
	"zcode-native/internal/transport"
	internalui "zcode-native/internal/ui"
	"zcode-native/internal/ui/tokens"
	"zcode-native/internal/ui/workbench"
)

// workbenchRuntime 持有 ND09/ND13/ND14/ND15 控制器，供内容闭包与启动请求投递共享。
type workbenchRuntime struct {
	view           *workbench.View
	workspaces     *app.WorkspaceController
	tasks          *app.TaskListController
	navigation     *app.NavigationController
	center         *app.CommandCenterController
	shortcuts      *app.ShortcutController
	mentions       *app.MentionController
	attachments    *app.AttachmentController
	commands       *app.SessionCommandController
	shares         *app.ShareController
	files          *app.FileTreeController
	preview        *app.FilePreviewController
	office         *office.Engine
	git            *app.GitController
	terminal       *app.TerminalController
	background     *app.BackgroundBashController
	browser        *app.BrowserController
	browserBridge  *browserplatform.Bridge
	workflow       *app.WorkflowController
	settings       *app.SettingsController
	modelProvider  *app.ProviderSettingsController
	syncConfig     *app.SyncConfigController
	plugins        *app.PluginStoreController
	skills         *app.SkillsSettingsController
	subagents      *app.SubagentsSettingsController
	commandsConfig *app.CommandsSettingsController
	mcp            *app.MCPSettingsController
	hooks          *app.HooksSettingsController
	memory         *app.MemorySettingsController
	prompts        *app.PromptLibraryController
	settingsMenu   *settingsMenu
	settingsCtx    context.Context
	settingsCancel context.CancelFunc
	notify         func()
	power          *app.PowerController
}

// newSessionCommandController 装配 ND15 命令网关、会话订阅与待对账账本。
func newSessionCommandController(hostManager *app.HostManager, userDataRoot string, notify func()) *app.SessionCommandController {
	var gateway ports.CommandGateway
	var projection ports.ConversationProjectionSource
	if hostManager != nil {
		if client, err := transport.NewCommandClientFrom(hostManager); err != nil {
			log.Printf("命令网关不可用（降级运行）: %v", err)
		} else {
			gateway = client
		}
		if client, err := transport.NewProjectionClientFrom(hostManager); err != nil {
			log.Printf("会话订阅端口不可用（降级运行）: %v", err)
		} else {
			projection = client
		}
	}
	var store ports.PendingCommandStore
	if fileStore, err := platform.NewFilePendingCommandStore(userDataRoot); err != nil {
		log.Printf("待对账账本存储不可用: %v", err)
	} else {
		store = fileStore
	}
	controller := app.NewSessionCommandController(gateway, store, notify)
	controller.SetProjectionSource(projection)
	controller.SetErrorHandler(func(err error) { log.Printf("命令账本/订阅错误: %v", err) })
	if err := controller.Load(context.Background()); err != nil {
		log.Printf("恢复待对账账本失败: %v", err)
	}
	return controller
}

// newAttachmentController 装配附件上传与临时文件端口；不可用时降级为只读本地路径。
func newAttachmentController(hostManager *app.HostManager, userDataRoot string, notify func()) *app.AttachmentController {
	var uploader ports.AttachmentUploader
	if hostManager != nil {
		if conn, err := hostManager.Channel(); err != nil {
			log.Printf("附件上传端口不可用（降级运行）: %v", err)
		} else if client, clientErr := transport.NewAttachmentClient(conn); clientErr != nil {
			log.Printf("附件客户端构造失败（降级运行）: %v", clientErr)
		} else {
			uploader = client
		}
	}
	var files ports.AttachmentFiles
	if store, err := platform.NewFileAttachmentFiles(userDataRoot); err != nil {
		log.Printf("附件临时目录不可用: %v", err)
	} else {
		files = store
	}
	return app.NewAttachmentController(uploader, files, notify)
}

// newGitController 装配 ND22 Git 客户端与 metadata/workspace watcher；不可用时只读不可用。
func newGitController(hostManager *app.HostManager, notify func()) *app.GitController {
	var service ports.GitService
	var watcher ports.FileTreeWatcher
	if hostManager != nil {
		if client, err := transport.NewGitClientFrom(hostManager); err != nil {
			log.Printf("Git 服务不可用（降级运行）: %v", err)
		} else {
			service = client
		}
		if client, err := transport.NewFileWatcherClientFrom(hostManager); err != nil {
			log.Printf("Git watcher 不可用（仅手动刷新）: %v", err)
		} else {
			watcher = client
		}
	}
	return app.NewGitController(service, watcher, notify)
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
func buildWorkbenchRuntime(hostManager *app.HostManager, layout contracts.RootPaths, layoutController *app.LayoutController, draftController *app.DraftController, browserController *app.BrowserController, browserBridge *browserplatform.Bridge, notify func()) *workbenchRuntime {
	var source ports.WorkbenchSource
	var fileSource ports.FileBrowserSource
	var fileWatcher ports.FileTreeWatcher
	var mediaPreview ports.MediaPreviewSource
	if hostManager != nil {
		conn, err := hostManager.Channel()
		if err != nil {
			log.Printf("工作台数据面不可用（降级运行）: %v", err)
		} else {
			if client, clientErr := transport.NewWorkbenchClient(conn); clientErr != nil {
				log.Printf("工作台客户端构造失败（降级运行）: %v", clientErr)
			} else {
				source = client
			}
			if client, clientErr := transport.NewFileClient(conn); clientErr != nil {
				log.Printf("文件浏览端口不可用（降级运行）: %v", clientErr)
			} else {
				fileSource = client
			}
			if client, clientErr := transport.NewFileWatcherClient(conn); clientErr != nil {
				log.Printf("文件监听端口不可用（降级为手动刷新）: %v", clientErr)
			} else {
				fileWatcher = client
			}
			// ND24 媒体预览：本地授权路径/内联字节由 media-preview 服务决定。
			if client, clientErr := transport.NewMediaPreviewClient(conn); clientErr != nil {
				log.Printf("媒体预览端口不可用（降级为不可播放）: %v", clientErr)
			} else {
				mediaPreview = client
			}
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
	shortcuts := app.NewShortcutController(nil)
	settings := buildSettingsController(hostManager, layout.UserDataRoot, shortcuts, notify)
	modelProvider, providerSettingsClient := newModelProviderController(hostManager, notify)
	if modelProvider != nil {
		modelProvider.SetCatalogRefreshHook(func() { settings.LoadCatalog() })
	}
	// ND33 同步配置：Host 是 token、本地文件与同步元数据的唯一所有者。
	// 无 Host 时仍构造控制器，但网关为 nil：UI 不会伪造已登录或已同步状态。
	var githubGateway ports.GithubAuthGateway
	var smartConfigGateway ports.ModelSmartConfigGateway
	var providerSyncGateway ports.ProviderConfigSyncGateway
	if providerSettingsClient != nil {
		providerSyncGateway = providerSettingsClient
	}
	if hostManager != nil {
		if client, err := transport.NewGithubAuthClientFrom(hostManager); err != nil {
			log.Printf("GitHub 授权服务不可用（同步配置降级）: %v", err)
		} else {
			githubGateway = client
		}
		if client, err := transport.NewModelSmartConfigClientFrom(hostManager); err != nil {
			log.Printf("模型智能配置服务不可用（同步配置降级）: %v", err)
		} else {
			smartConfigGateway = client
		}
	}
	syncConfig := app.NewSyncConfigController(githubGateway, smartConfigGateway, providerSyncGateway, notify)
	// 模型智能配置同步/Provider 同步成功后，让 Provider Registry 重新读取本地规则。
	syncConfig.SetProviderRefreshHook(func() {
		if modelProvider != nil {
			modelProvider.Refresh("config-sync:applied")
		}
	})
	// 无 Host 时视图不注入控制器：UI 走既有「同步配置不可用」分支，
	// 而不是渲染一组点击后无响应的登录/同步按钮。控制器本身仍保留，
	// 以便统一 Close 生命周期与后续 Host 恢复。
	var viewSyncConfig *app.SyncConfigController
	if hostManager != nil {
		viewSyncConfig = syncConfig
	}
	menu := newSettingsMenu(shortcuts)
	settingsCtx, settingsCancel := context.WithCancel(context.Background())
	// ND37：记忆、提示词库与 prompts 候选源固定走窗口 base Host；无 Host 时不注入视图。
	memoryPrompts := newMemoryPromptControllers(hostManager, settings, source, tasks, workspaces, notify)
	mentions := memoryPrompts.mentions
	plugins, viewPlugins := newPluginStoreControllers(hostManager, notify)
	// ND35/ND36：Skills/Subagents/Commands/MCP 与 Hooks 设置分区的投影与写操作 owner。
	capabilities := newCapabilityControllers(hostManager, notify, mentions)
	// 插件安装/更新/启停会改变插件提供的命令、技能、子代理与 Hook 声明：
	// mention 目录重新发现；Hook 列表重新读取以拿到新 bundle digest，旧信任不会复用。
	plugins.SetChangeHook(func(target contracts.PluginStoreTarget) {
		mentions.Invalidate(target.Key())
		capabilities.hooks.RefreshWorkspace(target.Key())
	})
	// ND14 附件：本地路径零拷贝，无路径走 Host begin/chunk/commit；会话由 ND15 提供。
	attachments := newAttachmentController(hostManager, layout.UserDataRoot, notify)
	// ND15 命令：create/send/队列/对账与待对账账本。
	commands := newSessionCommandController(hostManager, layout.UserDataRoot, notify)
	// ND19 分享：能力/预检/发布/导入；Host 不可用时只显示不可用。
	var shareGateway ports.ShareGateway
	if hostManager != nil {
		if client, err := transport.NewShareClientFrom(hostManager); err != nil {
			log.Printf("分享服务不可用（降级运行）: %v", err)
		} else {
			shareGateway = client
		}
	}
	shares := app.NewShareController(shareGateway, notify)
	sideChat := app.NewSideChatController(commands, layoutController, draftController, notify)
	// ND21/ND24/ND25 文件树与只读预览：目录/搜索走 file 服务，PDF 渲染走本地 PDFium。
	files := app.NewFileTreeController(fileSource, fileWatcher, notify)
	preview := app.NewFilePreviewController(fileSource, mediaPreview, pdfium.NewEngine(), platform.NewFileOpener(), notify)
	officeEngine := office.NewEngine()
	preview.SetOfficeEngine(officeEngine)
	// ND27：PPTX 与 Word/Excel 共用内容进程；watch 复用 Host file-watcher，导出走原生保存对话框。
	preview.SetPresentationEngine(officeEngine)
	preview.SetFileWatcher(fileWatcher)
	preview.SetPresentationPDFSaver(presentationPDFSaver{})
	git := newGitController(hostManager, notify)
	files.SetChangeSource(git)
	// ND30 工作流 journal 查询：目录/详情/Workspace/产物；实时状态仍来自 ND29 投影。
	var workflowQueries ports.WorkflowQueryGateway
	if hostManager != nil {
		if client, err := transport.NewWorkflowClientFrom(hostManager); err != nil {
			log.Printf("工作流查询不可用（降级运行）: %v", err)
		} else {
			workflowQueries = client
		}
	}
	workflow := app.NewWorkflowController(workflowQueries, notify)
	// ND23 终端：PTY 归 Node terminal 服务；底部/侧栏与后台输出各有独立 owner。
	terminal, background := newTerminalControllers(hostManager, notify)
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
	files.SetNotify(notify)
	preview.SetNotify(notify)
	if browserController != nil {
		browserController.SetNotify(notify)
	}

	view := workbench.New(workbench.Deps{
		Workspaces:       workspaces,
		Tasks:            tasks,
		Navigation:       navigation,
		Center:           center,
		Layout:           layoutController,
		Drafts:           draftController,
		Shortcuts:        shortcuts,
		Settings:         settings,
		ModelProvider:    modelProvider,
		SyncConfig:       viewSyncConfig,
		Plugins:          viewPlugins,
		Skills:           capabilities.viewSkills,
		Subagents:        capabilities.viewSubagents,
		CommandsSettings: capabilities.viewCommands,
		MCPSettings:      capabilities.viewMCP,
		Hooks:            capabilities.viewHooks,
		Memory:           memoryPrompts.viewMemory,
		Prompts:          memoryPrompts.viewPrompts,
		SystemLocale: func() string {
			if languages := mygo.App.PreferredLanguages(); len(languages) > 0 {
				return languages[0]
			}
			return "en-US"
		},
		SetShortcutRecordingActive: menu.SetRecording,
		OpenSettingsFolder: func() (string, bool) {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "选择原生数据目录", Directory: true})
			if err != nil || len(paths) == 0 {
				return "", false
			}
			return paths[0], true
		},
		Mentions:       mentions,
		Attachments:    attachments,
		Commands:       commands,
		Shares:         shares,
		SideChat:       sideChat,
		Files:          files,
		Preview:        preview,
		Git:            git,
		Terminal:       terminal,
		BackgroundBash: background,
		Browser:        browserController,
		Workflow:       workflow,
		OpenFolder: func() (string, bool) {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "打开工作区", Directory: true})
			if err != nil || len(paths) == 0 {
				return "", false
			}
			return paths[0], true
		},
		OpenFiles: func() ([]string, bool) {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "添加附件", Multiple: true})
			if err != nil || len(paths) == 0 {
				return nil, false
			}
			return paths, true
		},
		ReadClipboard: readClipboardAttachments,
		Redraw:        notify,
	})
	return &workbenchRuntime{
		view: view, workspaces: workspaces, tasks: tasks, navigation: navigation,
		center: center, shortcuts: shortcuts, mentions: mentions, attachments: attachments,
		commands: commands, shares: shares, files: files, preview: preview, git: git,
		terminal: terminal, background: background, office: officeEngine,
		browser: browserController, browserBridge: browserBridge, workflow: workflow,
		settings: settings, settingsMenu: menu, settingsCtx: settingsCtx, settingsCancel: settingsCancel, notify: notify,
		modelProvider: modelProvider, syncConfig: syncConfig,
		plugins: plugins,
		skills:  capabilities.skills, subagents: capabilities.subagents,
		commandsConfig: capabilities.commands, mcp: capabilities.mcp,
		hooks:  capabilities.hooks,
		memory: memoryPrompts.memory, prompts: memoryPrompts.prompts,
	}
}

// readClipboardAttachments 读取剪贴板文件列表；无文件时尝试 PNG。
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

// wirePreviewFullscreen 把媒体全屏动作接到主窗口；视图不直接持有 Window。
func wirePreviewFullscreen(runtime *workbenchRuntime, win *mygo.Window) {
	if runtime == nil || runtime.view == nil || win == nil {
		return
	}
	runtime.view.SetToggleFullscreen(win.ToggleFullScreen)
}
