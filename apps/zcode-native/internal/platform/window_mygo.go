package platform

import (
	"github.com/egoist/mygo"

	"zcode-native/internal/contracts"
)

// WindowOptions 把窗口规格映射为 MyGo 选项；Content 由入口填充。
// StateKey 让 MyGo 持久化尺寸/最大化/全屏并只恢复到可见显示器。
func WindowOptions(spec contracts.WindowSpec) mygo.WindowOptions {
	options := mygo.WindowOptions{
		Title:     spec.Title,
		Width:     spec.Width,
		Height:    spec.Height,
		MinWidth:  spec.MinWidth,
		MinHeight: spec.MinHeight,
		StateKey:  spec.StateKey,
	}
	if spec.Chrome == contracts.ChromeCustom {
		options.TitleBarStyle = mygo.TitleBarHidden
		options.TitleBarHeight = contracts.MainTitleBarHeight
	}
	return options
}

// TrayMenu 构建托盘菜单并把点击映射为命令回调。
func TrayMenu(items []contracts.TrayItem, onClick func(contracts.TrayCommand)) *mygo.Menu {
	menuItems := make([]*mygo.MenuItem, 0, len(items))
	for _, item := range items {
		command := item.Command
		menuItems = append(menuItems, &mygo.MenuItem{
			ID:    string(command),
			Label: item.Label,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if onClick != nil {
					onClick(command)
				}
			},
		})
	}
	return mygo.NewMenu(menuItems)
}
