// zcode-native 是原生重构版的正式入口：身份/根布局、单实例、窗口生命周期与退出。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/platform"
	"zcode-native/internal/ports"
	"zcode-native/internal/transport"
)

// nativeVersion 由构建注入（-ldflags "-X main.nativeVersion=..."），
// 也可用 ZCODE_NATIVE_VERSION 覆盖；需与 Host bundle 版本一致。
var nativeVersion = "0.0.0-dev"

func main() {
	identityCheck := flag.Bool("identity-check", false, "打印身份与根布局后退出")
	trayIconPath := flag.String("tray-icon", "", "托盘图标 PNG 路径；设置后启用关闭到托盘")
	registerDeepLink := flag.Bool("register-deep-link", false, "注册原生深链 scheme（安装环境）")
	flag.Parse()

	product := contracts.NativeIdentity()
	resolver := platform.NewRootResolver(product)
	layout, err := resolver.ResolveRootPaths()
	if err != nil {
		log.Fatal(err)
	}
	prepareMyGoPaths(product, layout)

	var relay *platform.InstanceRelay
	identity, err := app.Start(resolver, func(layout contracts.RootPaths) ports.InstanceGuard {
		guard := platform.NewInstanceGuard(layout)
		if *identityCheck {
			// 诊断模式不监听转发端口，避免占用无人处理的中继。
			return guard
		}
		instanceRelay, relayErr := platform.NewInstanceRelay()
		if relayErr != nil {
			log.Printf("实例转发不可用: %v", relayErr)
			return guard
		}
		relay = instanceRelay
		guard.SetRelay(instanceRelay.Address(), instanceRelay.Token())
		return guard
	})
	if err != nil {
		if !errors.Is(err, platform.ErrInstanceLocked) {
			log.Fatal(err)
		}
		forwardToRunningInstance(product, layout, relay)
		return
	}
	defer func() {
		if closeErr := identity.Close(); closeErr != nil {
			log.Printf("释放实例锁失败: %v", closeErr)
		}
	}()
	if relay != nil {
		// 后注册先执行：先停中继，再释放实例锁。
		defer func() {
			if closeErr := relay.Close(); closeErr != nil {
				log.Printf("关闭实例转发失败: %v", closeErr)
			}
		}()
	}

	if *identityCheck {
		printIdentity(identity.Layout)
		return
	}

	version := nativeVersion
	if env := strings.TrimSpace(os.Getenv("ZCODE_NATIVE_VERSION")); env != "" {
		version = env
	}
	var layoutController *app.LayoutController
	if store, storeErr := platform.NewFileLayoutStore(layout.UserDataRoot); storeErr != nil {
		log.Printf("布局存储不可用: %v", storeErr)
	} else {
		layoutController = app.NewLayoutController(store, nil)
		defer layoutController.Close()
	}
	draftController := newDraftController(layout.UserDataRoot)
	defer draftController.Close()
	registry := app.NewAttachmentRegistry()
	contentEnv, contentErr := nativeContentEnvironment(layout)
	if contentErr != nil {
		log.Fatalf("读取原生启动设置失败: %v", contentErr)
	}
	for key, value := range contentEnv {
		if err := os.Setenv(key, value); err != nil {
			log.Fatalf("设置原生内容进程环境失败: %v", err)
		}
	}
	browserController, browserBridge, hostEnv := buildBrowserRuntime(layout)
	hostEnv["ZCODE_NATIVE_USER_HOME"] = layout.HomeDir
	hostManager := buildHostManager(layout, version, hostEnv)

	startup := app.NewStartup()
	exitCoordinator := app.NewExitCoordinator(exitSteps(startup, relay, hostManager, registry, layoutController, draftController))
	spec := contracts.DefaultWindowSpec(product.ProductName)

	submitLaunchArgs(startup, product, forwardArgs(os.Args[1:]), currentDir(), "")

	if relay != nil {
		relay.Serve(func(args []string, workingDir string) {
			submitLaunchArgs(startup, product, args, workingDir, contracts.LaunchFromSecondInstance)
		})
	}

	// 工作台运行时在窗口就绪后装配；退出时先取消在途附件/候选操作。
	var wbRuntime *workbenchRuntime
	mygo.App.OnBeforeQuit(func(event *mygo.QuitEvent) {
		if wbRuntime != nil {
			wbRuntime.Close()
		}
		result := exitCoordinator.Begin(
			context.Background(),
			contracts.NewExitPlan(contracts.ExitQuit, event.SessionEnding),
		)
		if err := result.Err(); err != nil {
			log.Printf("退出清理未完成: %v", err)
		}
	})

	mygo.App.WhenReady(func() {
		var windowManager *app.WindowManager
		err := startup.RunPhase(contracts.PhaseLoading, func() error {
			manager, win, createErr := createMainWindow(spec, *trayIconPath, *registerDeepLink, func(c *ui.Context) {
				if wbRuntime != nil && wbRuntime.view != nil {
					wbRuntime.settingsMenu.Apply()
					wbRuntime.view.Content(c)
					return
				}
				renderSplash(c, spec.Title)
			})
			if createErr != nil {
				return createErr
			}
			windowManager = manager
			startup.SetLaunchDelivery(func(request contracts.LaunchRequest) {
				windowManager.FocusForLaunch()
				if wbRuntime == nil {
					return
				}
				switch request.Kind {
				case contracts.LaunchImportShare:
					wbRuntime.view.OpenShareImport(request.ShareCode)
				case contracts.LaunchOpenWorkspace:
					if request.Path == "" {
						return
					}
					if addErr := wbRuntime.workspaces.AddScope(contracts.WorkspaceScope{
						WorkspacePath: request.Path, WorkspacePurpose: contracts.WorkspacePurposeProject,
					}); addErr != nil {
						log.Printf("打开启动工作区失败: %v", addErr)
					}
				}
			})
			// Host 启动失败不阻塞窗口：降级运行，退出步骤仍能安全收口。
			if hostManager != nil {
				if startErr := hostManager.Start(context.Background()); startErr != nil {
					log.Printf("窗口 Host 未就绪（降级运行）: %v", startErr)
				}
			} else {
				log.Printf("窗口 Host 未就绪：缺少 runtime/bundle，先运行 pnpm native:host:prepare 与 pnpm native:host:bundle")
			}
			wbRuntime = buildWorkbenchRuntime(hostManager, layout, layoutController, draftController, browserController, browserBridge, func() { win.Invalidate() })
			wireSettingsRuntime(wbRuntime, windowManager)
			wirePreviewFullscreen(wbRuntime, win)
			win.Invalidate()
			return nil
		})
		if err != nil {
			log.Printf("启动失败: %v", err)
			mygo.Dialog.Error(spec.Title, "启动失败: "+err.Error())
			mygo.App.Quit()
			return
		}
		if readyErr := startup.MarkReady(); readyErr != nil {
			log.Printf("标记就绪失败: %v", readyErr)
			mygo.App.Quit()
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// prepareMyGoPaths 让 MyGo 的用户数据/缓存/日志根落在 ND06 隔离根内。
func prepareMyGoPaths(product contracts.ProductIdentity, layout contracts.RootPaths) {
	mygo.App.SetName(product.ProductName)
	logsRoot := filepath.Join(layout.UserDataRoot, "logs")
	for _, dir := range []string{layout.UserDataRoot, layout.CacheRoot, logsRoot} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Fatalf("创建原生根目录失败: %v", err)
		}
	}
	mygo.App.SetPath(mygo.PathUserData, layout.UserDataRoot)
	mygo.App.SetPath(mygo.PathCache, layout.CacheRoot)
	mygo.App.SetPath(mygo.PathLogs, logsRoot)
}

func createMainWindow(spec contracts.WindowSpec, trayIconPath string, registerDeepLink bool, content func(*ui.Context)) (*app.WindowManager, *mygo.Window, error) {
	options := platform.WindowOptions(spec)
	options.Content = ui.View(content)
	win := mygo.NewWindow(options)

	manager, err := app.NewWindowManager(spec, windowSurface{win: win}, runtime.GOOS)
	if err != nil {
		return nil, nil, err
	}
	win.OnClose(func(event *mygo.CloseEvent) {
		switch manager.HandleCloseRequest(true) {
		case contracts.CloseHideToTray, contracts.CloseHideWindow:
			event.PreventDefault()
		case contracts.CloseRequestQuit:
			manager.MarkForceQuit()
			event.PreventDefault()
			mygo.App.Quit()
		}
	})

	if trayIconPath != "" {
		createTray(manager, spec.Title, trayIconPath)
	}
	if registerDeepLink {
		if err := mygo.App.RegisterURLScheme(contracts.NativeDeepLinkScheme); err != nil {
			log.Printf("注册深链失败: %v", err)
		}
	}
	return manager, win, nil
}

func createTray(manager *app.WindowManager, title, iconPath string) {
	icon, err := os.ReadFile(iconPath)
	if err != nil {
		log.Printf("读取托盘图标失败: %v", err)
		return
	}
	menu := platform.TrayMenu(contracts.DefaultTrayItems(title), func(command contracts.TrayCommand) {
		switch command {
		case contracts.TrayShowWindow:
			manager.ShowFromTray()
		case contracts.TrayQuit:
			manager.MarkForceQuit()
			mygo.App.Quit()
		}
	})
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "main", Icon: icon, ToolTip: title, Menu: menu})
	if err != nil {
		log.Printf("创建托盘失败: %v", err)
		return
	}
	_ = tray
	manager.SetTrayAvailable(true)
}

// buildHostManager 解析 Host runtime/bundle 并构造窗口级 Host 管理器。
//
// 缺少 runtime/bundle 时返回 nil，由入口降级运行；打包内路径随 ND49。
// 数据与固定设置根分别传入，避免 Node 设置服务按继承的 HOME 读写原版设置。
func buildHostManager(layout contracts.RootPaths, version string, extraEnv map[string]string) *app.HostManager {
	executablePath, _ := os.Executable()
	workingDir := currentDir()
	runtimePath, bundlePath := transport.ResolveHostPaths(executablePath, workingDir)
	if runtimePath == "" || bundlePath == "" {
		log.Printf("未找到 Host runtime/bundle（runtime=%q bundle=%q）", runtimePath, bundlePath)
		return nil
	}
	launcher := transport.NewLauncher(transport.HostConfig{
		RuntimePath:   runtimePath,
		BundlePath:    bundlePath,
		WorkingDir:    workingDir,
		DataBaseDir:   layout.DataRoot,
		SettingsFile:  layout.BootstrapSettingsFile(),
		Env:           extraEnv,
		NativeVersion: version,
		ClientID:      "zcode-native",
	})
	return app.NewHostManager(launcher, version, "zcode-native")
}
func exitSteps(startup *app.Startup, relay *platform.InstanceRelay, hostManager *app.HostManager, registry *app.AttachmentRegistry, layoutController *app.LayoutController, draftController *app.DraftController) map[contracts.ExitStep]app.ExitStepFunc {
	return map[contracts.ExitStep]app.ExitStepFunc{
		contracts.ExitBlockNewWork: func(context.Context) error {
			// 先关闭写门禁与启动请求入口，再停止中继，避免转发请求在退出期间进入主线程。
			if err := startup.BeginShutdown(); err != nil {
				return err
			}
			if relay != nil {
				_ = relay.Close()
			}
			return nil
		},
		contracts.ExitDetachAttachments: func(context.Context) error {
			// reconnect 只走到这一步：解绑 attachment，Host 继续运行。
			registry.Dispose()
			return nil
		},
		contracts.ExitPersistState: func(ctx context.Context) error {
			// 布局与草稿都是派生投影：退出时同步落盘一次，失败不回滚内存态。
			var layoutErr, draftErr error
			if layoutController != nil {
				layoutErr = layoutController.Flush(ctx)
			}
			if draftController != nil {
				draftErr = draftController.Flush(ctx)
			}
			return errors.Join(layoutErr, draftErr)
		},
		contracts.ExitStopChildren: func(ctx context.Context) error {
			if hostManager == nil {
				return nil
			}
			_, err := hostManager.Stop(ctx)
			return err
		},
	}
}

func printIdentity(layout contracts.RootPaths) {
	payload, err := json.MarshalIndent(app.Describe(layout), "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(payload))
}

func currentDir() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	return dir
}

// windowSurface 把 MyGo 窗口适配为 ports.WindowSurface。
type windowSurface struct {
	win *mygo.Window
}

func (s windowSurface) Show()           { s.win.Show() }
func (s windowSurface) Hide()           { s.win.Hide() }
func (s windowSurface) Focus()          { s.win.Focus() }
func (s windowSurface) IsVisible() bool { return s.win.IsVisible() }
func (s windowSurface) Close()          { s.win.Close() }
func (s windowSurface) IsFullScreen() bool {
	return s.win.IsFullScreen()
}
func (s windowSurface) SetFullScreen(fullScreen bool) { s.win.SetFullScreen(fullScreen) }
