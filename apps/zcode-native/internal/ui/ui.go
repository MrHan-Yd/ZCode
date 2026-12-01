// Package ui 提供原生视图。
//
// 依赖 app 与 contracts，不依赖具体平台实现。
package ui

import "zcode-native/internal/app"

// Title 返回视图展示的标题。
func Title() string {
	return app.Title()
}
