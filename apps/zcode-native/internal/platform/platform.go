// Package platform 承载平台适配（窗口、剪贴板、拖放、终端）。
//
// 本层实现 app/contracts 定义的端口，供 cmd 组装根接入；不反向依赖 ui 的内部实现。
package platform

import "zcode-native/internal/contracts"

// AppName 暴露平台层使用的应用名称。
func AppName() string {
	return contracts.AppName
}
