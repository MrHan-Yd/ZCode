// Package app 负责原生应用的编排。
//
// 依赖 contracts 与端口接口，不依赖具体平台实现或 UI 渲染细节。
package app

import "zcode-native/internal/contracts"

// Title 返回原生窗口的标题。
func Title() string {
	return contracts.AppName
}
