package workbench

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// 嵌入公开端口，仅重写允许调用的导入；任何自动预检/发布/读取会使测试直接失败。
type launchShareGateway struct {
	ports.ShareGateway
	imports chan contracts.ImportParams
	failure error
	release <-chan struct{}
}

func (g *launchShareGateway) ImportShare(_ context.Context, params contracts.ImportParams, _ string) (contracts.ShareImportResult, error) {
	g.imports <- params
	if g.release != nil {
		<-g.release
	}
	return contracts.ShareImportResult{SessionID: "imported-session", Title: "深链导入", WorkspacePath: "/tmp/import-target"}, g.failure
}

func (g *launchShareGateway) ListenImportProgress(context.Context, string) (ports.EventStream, error) {
	return nil, errors.New("headless progress unavailable")
}

func newLaunchShareView(t *testing.T, failure error) (*View, *ui.Tester, *launchShareGateway, <-chan struct{}) {
	t.Helper()
	gateway := &launchShareGateway{imports: make(chan contracts.ImportParams, 8), failure: failure}
	done := make(chan struct{}, 8)
	deps := testDeps()
	deps.Shares = app.NewShareController(gateway, nil)
	deps.Redraw = func() { done <- struct{}{} }
	t.Cleanup(deps.Shares.Close)
	view := New(deps)
	return view, ui.NewTester(view.Content, 1000, 700), gateway, done
}

func TestShareImportDeepLinkHeadlessE2ERequiresUserClick(t *testing.T) {
	view, tester, gateway, done := newLaunchShareView(t, nil)
	startup := app.NewStartup()
	startup.SetLaunchDelivery(func(request contracts.LaunchRequest) {
		if request.Kind != contracts.LaunchImportShare {
			t.Fatalf("错误kind: %+v", request)
		}
		view.OpenShareImport(request.ShareCode)
	})
	parsed := contracts.ParseLaunchArgs(contracts.NativeIdentity(), []string{"zcode-native://share/import?code=abc._~-"}, "", func(string) (bool, bool) {
		t.Fatal("分享深链不能访问文件系统")
		return false, false
	})
	if len(parsed.Requests) != 1 || len(parsed.Rejected) != 0 {
		t.Fatalf("解析失败: %+v", parsed)
	}
	if err := startup.SubmitLaunch(parsed.Requests[0]); err != nil {
		t.Fatal(err)
	}
	if view.state.share.importOpen {
		t.Fatal("Ready前不得打开对话框")
	}
	if err := startup.Advance(contracts.PhaseLoading); err != nil {
		t.Fatal(err)
	}
	if err := startup.MarkReady(); err != nil {
		t.Fatal(err)
	}
	<-done
	if view.state.share.importOpen || view.state.share.importCode != "" {
		t.Fatal("入口不能在窗口callback线程写UI状态")
	}
	tester.Frame()
	if !view.state.share.importOpen || view.state.share.importCode != "abc._~-" {
		t.Fatalf("帧内没有预填分享码: %+v", view.state.share)
	}
	if _, ok := tester.Find("导入"); !ok {
		t.Fatal("缺少用户导入按钮")
	}
	tester.Frame()
	select {
	case params := <-gateway.imports:
		t.Fatalf("用户确认前不能自动导入: %+v", params)
	default:
	}
	if err := tester.Click("导入"); err != nil {
		t.Fatal(err)
	}
	select {
	case params := <-gateway.imports:
		if params.ShareCode != "abc._~-" || params.ClientRequestID == "" {
			t.Fatalf("未复用正式导入owner: %+v", params)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("用户点击后未提交导入")
	}
	<-done
	tester.Frame()
	if _, ok := tester.Find("已导入：深链导入"); !ok {
		t.Fatal("导入结果未从ShareController投影到界面")
	}
}

func TestShareImportLaunchFIFOAndInvalidCodeHeadless(t *testing.T) {
	view, tester, gateway, done := newLaunchShareView(t, nil)
	view.OpenShareImport("abc")
	view.OpenShareImport("abc")
	view.OpenShareImport("def")
	for _, code := range []string{"", "a b", "a/b", "中文"} {
		view.OpenShareImport(code)
	}
	tester.Frame()
	if view.state.share.importCode != "abc" {
		t.Fatal("第一条分享码应先显示")
	}
	view.state.share.importCode = "用户编辑的草稿"
	tester.Frame()
	if view.state.share.importCode != "用户编辑的草稿" {
		t.Fatal("pending意图不得覆盖用户当前草稿")
	}
	if err := tester.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !view.state.share.importOpen || view.state.share.importCode != "def" {
		t.Fatal("关闭后应按FIFO显示不同码且重复码合并")
	}
	if err := tester.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if view.state.share.importOpen || len(gateway.imports) != 0 {
		t.Fatal("非法码不能入队，也不应自动导入")
	}
	view.OpenShareImport("abc")
	<-done
	tester.Frame()
	if !view.state.share.importOpen || view.state.share.importCode != "abc" {
		t.Fatal("消费后同码应允许用户再次打开")
	}
}

func TestShareImportLaunchConcurrentCallbacksOnlyQueue(t *testing.T) {
	view := New(testDeps())
	var redraws atomic.Int32
	view.deps.Redraw = func() { redraws.Add(1) }
	var wg sync.WaitGroup
	for index := range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			view.OpenShareImport(fmt.Sprintf("code-%d", index))
		}()
	}
	wg.Wait()
	if view.state.share.importOpen || view.state.share.importCode != "" {
		t.Fatal("异步窗口callback只能写mutex保护的队列")
	}
	if redraws.Load() != 32 {
		t.Fatal("每条合法请求应通知帧消费")
	}
	view.launchMu.Lock()
	defer view.launchMu.Unlock()
	if len(view.pendingShareImports) != 32 {
		t.Fatal("并发不同码不得丢失")
	}
}

func TestShareImportLaunchWaitsForInFlightImportHeadless(t *testing.T) {
	view, tester, gateway, done := newLaunchShareView(t, nil)
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	gateway.release = release
	view.OpenShareImport("abc")
	<-done
	tester.Frame()
	if err := tester.Click("导入"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-gateway.imports:
	case <-time.After(3 * time.Second):
		t.Fatal("点击后未导入")
	}
	view.OpenShareImport("def")
	<-done
	if err := tester.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if view.state.share.importOpen || view.state.share.importCode != "abc" {
		t.Fatal("正在导入时新码必须等待，不能抢改当前请求")
	}
	unblock()
	<-done
	tester.Frame()
	if !view.state.share.importOpen || view.state.share.importCode != "def" {
		t.Fatal("导入结束后下一码应进入预填对话框")
	}
	if len(gateway.imports) != 0 {
		t.Fatal("下一码不能自动导入")
	}
}

func TestShareImportLaunchCallbacksConcurrentWithUIFrames(t *testing.T) {
	deps := testDeps()
	deps.Shares = app.NewShareController(nil, nil)
	t.Cleanup(deps.Shares.Close)
	view := New(deps)
	tester := ui.NewTester(view.Content, 1000, 700)
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		for index := range 64 {
			view.OpenShareImport(fmt.Sprintf("code-%d", index))
		}
	}()
	close(start)
	for range 8 {
		tester.Frame()
	}
	wg.Wait()
	tester.Frame()
	if !view.state.share.importOpen || view.state.share.importCode != "code-0" {
		t.Fatal("UI帧和callback并发时仍按FIFO展示")
	}
	view.launchMu.Lock()
	defer view.launchMu.Unlock()
	if len(view.pendingShareImports) != 63 {
		t.Fatal("UI线程只能消费一条，callback不能丢失其余意图")
	}
}

func TestShareImportFailureOwnedByControllerHeadless(t *testing.T) {
	view, tester, _, done := newLaunchShareView(t, errors.New("导入拒绝"))
	view.OpenShareImport("abc")
	<-done
	tester.Frame()
	if err := tester.Click("导入"); err != nil {
		t.Fatal(err)
	}
	<-done
	tester.Frame()
	if view.state.share.message != "" || view.deps.Shares.State().ImportFailure == nil {
		t.Fatal("异步失败必须由ShareController拥有，不能异步写UI局部state")
	}
	if _, ok := tester.Find("导入失败：导入拒绝"); !ok {
		t.Fatal("失败原因应经controller快照展示")
	}
}
