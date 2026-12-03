package workbench

import (
	"context"
	"strings"
	"time"

	"zcode-native/internal/contracts"
)

// 关闭侧栏标签时释放其运行资源；浏览器标签对应关闭页面。

func (v *View) releaseSidePaneTab(tab contracts.SidePaneTab) {
	switch tab.Type {
	case contracts.SidePaneTerminal:
		if v.deps.Terminal != nil {
			v.deps.Terminal.CloseSide(tab.ID)
		}
	case contracts.SidePaneBashOutput:
		if v.deps.BackgroundBash != nil {
			v.deps.BackgroundBash.Close(tab.ID)
		}
		delete(v.state.terminal.background, tab.ID)
		delete(v.state.terminal.backgroundErrors, tab.ID)
	case contracts.SidePaneCodeViewer:
		v.releaseCodeViewerTab(tab)
	case contracts.SidePaneBrowser, contracts.SidePaneBrowserUse:
		// 关闭标签等于关闭页面；Agent 侧 tab 由控制器 reconcile 回收。
		if v.deps.Browser != nil && strings.HasPrefix(tab.ID, "browser:") {
			tabID := strings.TrimPrefix(tab.ID, "browser:")
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = v.deps.Browser.CloseTab(ctx, tabID)
			}()
		}
	}
}
