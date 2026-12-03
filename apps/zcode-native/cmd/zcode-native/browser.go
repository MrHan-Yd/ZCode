package main

import (
	"encoding/json"
	"log"
	"path/filepath"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	browserplatform "zcode-native/internal/platform/browser"
)

// ND28：浏览器内容进程与回环控制桥先于 Host 启动，Host 通过环境变量拿到地址与 token。
// 桥不可用时 Agent 浏览器降级，人类浏览器仍可独立使用。
func buildBrowserRuntime(layout contracts.RootPaths) (*app.BrowserController, *browserplatform.Bridge, map[string]string) {
	settingsPath := filepath.Join(layout.UserDataRoot, "browser", "settings.json")
	settings := app.ReadBrowserSettings(settingsPath)
	engine := browserplatform.NewEngine(browserplatform.Config{
		ProfileDir:  filepath.Join(layout.CacheRoot, "browser", "profile"),
		DownloadDir: filepath.Join(layout.CacheRoot, "browser", "downloads"),
		CertMode:    settings.CertMode,
	})
	controller := app.NewBrowserController(engine, "zcode-native-browser", nil)
	controller.SetSettings(settingsPath)
	env := map[string]string{}
	if !controller.UseAgentBrowser() {
		log.Printf("Agent 浏览器已在设置中停用，不注入 browserControlExecutor")
		return controller, nil, env
	}
	bridge, err := browserplatform.StartBridge(controller)
	if err != nil {
		log.Printf("浏览器控制桥不可用（Agent 浏览器降级）: %v", err)
		return controller, nil, env
	}
	endpoint, token := bridge.Endpoint()
	payload, marshalErr := json.Marshal(map[string]string{"url": endpoint, "token": token})
	if marshalErr == nil {
		env["ZCODE_NATIVE_BROWSER_BRIDGE"] = string(payload)
	}
	return controller, bridge, env
}
