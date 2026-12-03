package workbench

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
	"zcode-native/internal/ui/theme"
)

// stubBrowserEngine 只实现面板渲染会触达的方法，其余嵌入端口占位。
type stubBrowserEngine struct {
	ports.BrowserEngine
	handler  func(contracts.BrowserEvent)
	viewport contracts.BrowserViewport
}

func (s *stubBrowserEngine) OpenTab(_ context.Context, tabID, url string, viewport contracts.BrowserViewport) (contracts.BrowserPageState, error) {
	return contracts.BrowserPageState{URL: url, Title: "示例页面", ViewportWidth: viewport.Width, ViewportHeight: viewport.Height}, nil
}

func (s *stubBrowserEngine) SetViewport(_ context.Context, _ string, viewport contracts.BrowserViewport) (contracts.BrowserViewport, error) {
	s.viewport = viewport
	return viewport, nil
}

func (s *stubBrowserEngine) SetEventHandler(handler func(contracts.BrowserEvent)) {
	s.handler = handler
}

func (s *stubBrowserEngine) Generation() uint64 { return 1 }

func TestBrowserPanelRendersToolbarAndDialog(t *testing.T) {
	engine := &stubBrowserEngine{}
	controller := app.NewBrowserController(engine, "test-browser", nil)
	scope := app.BrowserTabScope{WorkspaceKey: "F:/ws", WorkspacePath: "F:/ws", SessionID: "s1"}
	tabID, err := controller.OpenHumanTab(context.Background(), scope, "https://example.com", app.DefaultBrowserViewportPreference())
	if err != nil {
		t.Fatal(err)
	}
	view := New(Deps{Browser: controller, Palette: func() theme.Palette { return theme.ZaiLight() }, Redraw: func() {}})
	tab := contracts.SidePaneTab{ID: "browser:" + tabID, Type: contracts.SidePaneBrowser, WorkspaceKey: "F:/ws"}
	tester := ui.NewTester(func(c *ui.Context) {
		view.browserPanel(c, theme.ZaiLight(), tab)
	}, 520, 760)
	tester.Frame()
	for _, label := range []string{"浏览器地址", "打开", "正常", "响应式"} {
		if _, ok := tester.Find(label); !ok {
			t.Fatalf("缺少 %q", label)
		}
	}
	if _, ok := tester.Find("正在加载页面…"); !ok {
		t.Fatal("无帧时应显示加载提示")
	}

	controller.HandleEvent(contracts.BrowserEvent{
		Kind: contracts.BrowserEventDialog, TabID: tabID,
		Dialog: &contracts.BrowserDialog{Type: "alert", Message: "hello"},
	})
	tester.Frame()
	if _, ok := tester.Find("页面提示"); !ok {
		t.Fatal("未渲染 dialog")
	}
	if _, ok := tester.Find("接受"); !ok {
		t.Fatal("dialog 缺少接受按钮")
	}

	var buffer bytes.Buffer
	picture := image.NewRGBA(image.Rect(0, 0, 4, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 4; x++ {
			picture.Set(x, y, color.RGBA{R: 200, G: 100, B: 50, A: 255})
		}
	}
	if err := jpeg.Encode(&buffer, picture, nil); err != nil {
		t.Fatal(err)
	}
	controller.HandleEvent(contracts.BrowserEvent{
		Kind: contracts.BrowserEventFrame, TabID: tabID,
		Frame: &contracts.BrowserFrame{TabID: tabID, Seq: 1, Width: 4, Height: 3, DPR: 1, JPEG: buffer.Bytes()},
	})
	tester.Frame()
	if _, ok := tester.Find("正在加载页面…"); ok {
		t.Fatal("有帧后仍显示加载提示")
	}
}
