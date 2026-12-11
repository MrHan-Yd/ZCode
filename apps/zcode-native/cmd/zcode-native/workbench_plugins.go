package main

import (
	"log"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
	"zcode-native/internal/transport"
)

// newPluginStoreControllers 装配 ND34 插件商店控制器。
//
// 返回的第二个值只在 Host 可用时注入视图：无 Host 时 UI 走「插件服务不可用」分支，
// 不渲染点击后无响应的生命周期按钮。控制器本身始终返回，以便统一 Close 生命周期。
func newPluginStoreControllers(hostManager *app.HostManager, notify func(), mentions *app.MentionController) (*app.PluginStoreController, *app.PluginStoreController) {
	var gateway ports.PluginStoreGateway
	if hostManager != nil {
		if client, err := transport.NewPluginStoreClientFrom(hostManager); err != nil {
			log.Printf("插件服务不可用（降级运行）: %v", err)
		} else {
			gateway = client
		}
	}
	controller := app.NewPluginStoreController(gateway, notify)
	controller.SetChangeHook(func(target contracts.PluginStoreTarget) {
		// 安装/更新/卸载/启停会改变插件提供的命令、技能与子代理，让 @ 目录重新发现。
		mentions.Invalidate(target.Key())
	})
	var viewController *app.PluginStoreController
	if hostManager != nil {
		viewController = controller
	}
	return controller, viewController
}
