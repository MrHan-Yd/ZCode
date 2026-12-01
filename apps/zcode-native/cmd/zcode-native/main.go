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
	internalui "zcode-native/internal/ui"
	"zcode-native/internal/ui/tokens"
)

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

	startup := app.NewStartup()
	exitCoordinator := app.NewExitCoordinator(exitSteps(startup, relay))
	spec := contracts.DefaultWindowSpec(product.ProductName)

	submitLaunchArgs(startup, product, forwardArgs(os.Args[1:]), currentDir(), "")

	if relay != nil {
		relay.Serve(func(args []string, workingDir string) {
			submitLaunchArgs(startup, product, args, workingDir, contracts.LaunchFromSecondInstance)
		})
	}

	mygo.App.OnBeforeQuit(func(event *mygo.QuitEvent) {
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
			manager, createErr := createMainWindow(spec, *trayIconPath, *registerDeepLink)
			if createErr != nil {
				return createErr
			}
			windowManager = manager
			startup.SetLaunchDelivery(func(request contracts.LaunchRequest) {
				windowManager.FocusForLaunch()
				log.Printf("启动请求 %s: %s（工作区界面随 ND09）", request.Kind, request.Path)
			})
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

func createMainWindow(spec contracts.WindowSpec, trayIconPath string, registerDeepLink bool) (*app.WindowManager, error) {
	options := platform.WindowOptions(spec)
	options.Content = ui.View(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			internalui.TitleBar(c, spec.Title)
			ui.Column(c).Fill().Center().Gap(float32(tokens.Space3)).Children(func() {
				ui.Text(c, spec.Title).FontSize(20).Bold()
				ui.Text(c, "原生窗口生命周期已就绪").
					FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize)))
			})
		})
	})
	win := mygo.NewWindow(options)

	manager, err := app.NewWindowManager(spec, windowSurface{win: win}, runtime.GOOS)
	if err != nil {
		return nil, err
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
	return manager, nil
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

func exitSteps(startup *app.Startup, relay *platform.InstanceRelay) map[contracts.ExitStep]app.ExitStepFunc {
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
		// ND08 接入窗口级 Host 后填充 attachment 解绑、持久化与子进程退出。
		contracts.ExitDetachAttachments: func(context.Context) error { return nil },
		contracts.ExitPersistState:      func(context.Context) error { return nil },
		contracts.ExitStopChildren:      func(context.Context) error { return nil },
	}
}

func submitLaunchArgs(startup *app.Startup, product contracts.ProductIdentity, args []string, workingDir string, source contracts.LaunchSource) {
	result := platform.ParseLaunchArgs(product, args, workingDir)
	for _, rejection := range result.Rejected {
		log.Printf("忽略启动参数 %q: %s", rejection.Value, rejection.Reason)
	}
	for _, request := range result.Requests {
		if source != "" && request.Source == contracts.LaunchFromArgs {
			request.Source = source
		}
		if err := startup.SubmitLaunch(request); err != nil {
			log.Printf("提交启动请求失败: %v", err)
		}
	}
}

func forwardToRunningInstance(product contracts.ProductIdentity, layout contracts.RootPaths, relay *platform.InstanceRelay) {
	if relay != nil {
		_ = relay.Close()
	}
	forwarded, err := platform.ForwardLaunch(layout, forwardArgs(os.Args[1:]), currentDir())
	if forwarded {
		log.Printf("已把启动参数交给运行中的 %s", product.ProductName)
		return
	}
	if err != nil {
		log.Printf("转发启动参数失败: %v", err)
	}
	log.Fatal("已有实例在运行，且无法转发启动参数")
}

// forwardArgs 去掉入口自有标志，只转发可能表达打开工作区的参数。
func forwardArgs(args []string) []string {
	filtered := make([]string, 0, len(args))
	skipNext := false
	for _, arg := range args {
		if skipNext {
			skipNext = false
			continue
		}
		switch arg {
		case "--identity-check", "--register-deep-link":
			continue
		case "--tray-icon":
			skipNext = true
			continue
		}
		if strings.HasPrefix(arg, "--tray-icon=") {
			continue
		}
		filtered = append(filtered, arg)
	}
	return filtered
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
