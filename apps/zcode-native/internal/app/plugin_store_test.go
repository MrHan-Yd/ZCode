package app

import (
	"errors"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

func TestPluginStoreEnsureLoadedSingleFlightAndReload(t *testing.T) {
	gateway := &fakePluginGateway{overview: pluginStoreTestOverview(), overviewKnown: true}
	controller := NewPluginStoreController(gateway, nil)
	defer controller.Close()
	target := contracts.PluginStoreTarget{WorkspacePath: "C:/workspace", WorkspaceIdentity: "ws"}
	controller.EnsureLoaded(target)
	controller.EnsureLoaded(target)
	waitPluginStore(t, controller, func(snapshot PluginStoreSnapshot) bool { return snapshot.Loaded && !snapshot.Loading })
	gateway.mu.Lock()
	calls := gateway.overviewCalls
	gateway.mu.Unlock()
	if calls != 1 {
		t.Fatalf("同目标并发加载应单飞，实际 overview 调用=%d", calls)
	}
	controller.Reload()
	waitPluginStore(t, controller, func(snapshot PluginStoreSnapshot) bool { return !snapshot.Refreshing })
	gateway.mu.Lock()
	defer gateway.mu.Unlock()
	if gateway.overviewCalls != 2 {
		t.Fatalf("Reload 应重新读取概览，实际=%d", gateway.overviewCalls)
	}
}

func TestPluginStoreOperationBusyAndReload(t *testing.T) {
	gateway := &fakePluginGateway{
		overview:       pluginStoreTestOverview(),
		overviewKnown:  true,
		installStarted: make(chan struct{}, 1),
		installRelease: make(chan struct{}),
	}
	controller := NewPluginStoreController(gateway, nil)
	defer controller.Close()
	controller.EnsureLoaded(contracts.PluginStoreTarget{WorkspacePath: "C:/workspace"})
	waitPluginStore(t, controller, func(snapshot PluginStoreSnapshot) bool { return snapshot.Loaded })
	controller.Install("pdf", contracts.OfficialPluginMarketplaceID)
	waitPluginStore(t, controller, func(snapshot PluginStoreSnapshot) bool { return snapshot.Busy == "plugin:install:pdf" })
	<-gateway.installStarted
	// busy 期间第二次写操作被拒绝。
	gateway.mu.Lock()
	before := gateway.operationCalls
	gateway.mu.Unlock()
	controller.Install("pdf", contracts.OfficialPluginMarketplaceID)
	gateway.mu.Lock()
	after := gateway.operationCalls
	gateway.mu.Unlock()
	if after != before {
		t.Fatalf("busy 期间不应发起第二次安装: before=%d after=%d", before, after)
	}
	close(gateway.installRelease)
	snapshot := waitPluginStore(t, controller, func(snapshot PluginStoreSnapshot) bool {
		return snapshot.Busy == "" && snapshot.Notice == "已安装插件"
	})
	if snapshot.OperationError != "" {
		t.Fatalf("成功安装不应有错误: %s", snapshot.OperationError)
	}
	gateway.mu.Lock()
	defer gateway.mu.Unlock()
	if gateway.overviewCalls != 2 {
		t.Fatalf("操作成功后应重新读取概览，实际=%d", gateway.overviewCalls)
	}
}

func TestPluginStoreDiagnosticAndTransportErrors(t *testing.T) {
	gateway := &fakePluginGateway{
		overview:      pluginStoreTestOverview(),
		overviewKnown: true,
		mutationDiags: []contracts.PluginDiagnostic{{Code: "bad", Message: "安装失败", Severity: "error"}},
	}
	controller := NewPluginStoreController(gateway, nil)
	defer controller.Close()
	controller.EnsureLoaded(contracts.PluginStoreTarget{WorkspacePath: "C:/workspace"})
	waitPluginStore(t, controller, func(snapshot PluginStoreSnapshot) bool { return snapshot.Loaded })
	controller.Install("pdf", contracts.OfficialPluginMarketplaceID)
	snapshot := waitPluginStore(t, controller, func(snapshot PluginStoreSnapshot) bool {
		return snapshot.Busy == "" && snapshot.OperationError != ""
	})
	if snapshot.OperationError != "安装失败" {
		t.Fatalf("诊断错误未投影: %+v", snapshot)
	}
	gateway.mu.Lock()
	if gateway.overviewCalls != 2 {
		t.Fatalf("业务诊断回包仍应重新读取概览，实际=%d", gateway.overviewCalls)
	}
	gateway.mutationDiags = nil
	gateway.mutationErr = errors.New("host offline")
	gateway.mu.Unlock()
	controller.Install("pdf", contracts.OfficialPluginMarketplaceID)
	waitPluginStore(t, controller, func(snapshot PluginStoreSnapshot) bool {
		return snapshot.Busy == "" && snapshot.OperationError == "host offline"
	})
	gateway.mu.Lock()
	defer gateway.mu.Unlock()
	if gateway.overviewCalls != 2 {
		t.Fatalf("传输失败不应重新读取并覆盖旧概览，实际=%d", gateway.overviewCalls)
	}
}

func TestPluginStoreCancelDiscardsLateResult(t *testing.T) {
	gateway := &fakePluginGateway{
		overview:       pluginStoreTestOverview(),
		overviewKnown:  true,
		installStarted: make(chan struct{}, 1),
		installRelease: make(chan struct{}),
	}
	controller := NewPluginStoreController(gateway, nil)
	defer controller.Close()
	controller.EnsureLoaded(contracts.PluginStoreTarget{WorkspacePath: "C:/workspace"})
	waitPluginStore(t, controller, func(snapshot PluginStoreSnapshot) bool { return snapshot.Loaded })
	controller.Install("pdf", contracts.OfficialPluginMarketplaceID)
	<-gateway.installStarted
	waitPluginStore(t, controller, func(snapshot PluginStoreSnapshot) bool { return snapshot.Busy != "" })
	controller.Cancel()
	snapshot := waitPluginStore(t, controller, func(snapshot PluginStoreSnapshot) bool { return snapshot.Busy == "" })
	if !snapshot.CancelRequested || snapshot.Notice != "已请求取消操作" {
		t.Fatalf("取消状态错误: %+v", snapshot)
	}
	deadline := time.Now().Add(time.Second)
	for {
		gateway.mu.Lock()
		calls := gateway.cancelCalls
		id := gateway.cancelledID
		gateway.mu.Unlock()
		if calls == 1 && id != "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("未调用 Host 取消: calls=%d id=%q", calls, id)
		}
		time.Sleep(time.Millisecond)
	}
	close(gateway.installRelease)
	time.Sleep(20 * time.Millisecond)
	if got := controller.Snapshot(); got.Notice != "已请求取消操作" || got.Busy != "" {
		t.Fatalf("迟到结果覆盖了取消投影: %+v", got)
	}
}

func TestPluginStoreAutoRefreshOfficialThrottle(t *testing.T) {
	gateway := &fakePluginGateway{overview: pluginStoreTestOverview(), overviewKnown: true}
	current := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	controller := newPluginStoreController(gateway, nil, func() time.Time { return current })
	defer controller.Close()
	controller.EnsureLoaded(contracts.PluginStoreTarget{WorkspacePath: "C:/workspace"})
	waitPluginStore(t, controller, func(snapshot PluginStoreSnapshot) bool { return snapshot.Loaded })
	controller.AutoRefreshOfficial()
	waitPluginStore(t, controller, func(snapshot PluginStoreSnapshot) bool { return snapshot.Busy == "" && snapshot.Loaded })
	controller.AutoRefreshOfficial()
	time.Sleep(20 * time.Millisecond)
	gateway.mu.Lock()
	calls := gateway.updateMarketplaceCalls
	marketplace := gateway.updateMarketplaceID
	gateway.mu.Unlock()
	if calls != 1 || marketplace != contracts.OfficialPluginMarketplaceID {
		t.Fatalf("10 分钟内只应自动刷新一次官方市场: calls=%d marketplace=%q", calls, marketplace)
	}
	current = current.Add(pluginAutoRefreshWindow + time.Minute)
	controller.AutoRefreshOfficial()
	deadline := time.Now().Add(time.Second)
	for {
		gateway.mu.Lock()
		calls = gateway.updateMarketplaceCalls
		gateway.mu.Unlock()
		if calls == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("窗口过后应再次自动刷新: calls=%d", calls)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestPluginStoreDescribeStatesAndRetry(t *testing.T) {
	gateway := &fakePluginGateway{
		overview:      pluginStoreTestOverview(),
		overviewKnown: true,
		describeErr:   errors.New("describe failed"),
	}
	controller := NewPluginStoreController(gateway, nil)
	defer controller.Close()
	controller.EnsureLoaded(contracts.PluginStoreTarget{WorkspacePath: "C:/workspace"})
	waitPluginStore(t, controller, func(snapshot PluginStoreSnapshot) bool { return snapshot.Loaded })
	controller.Describe("candidate@m", "candidate", "m", false)
	waitPluginStore(t, controller, func(snapshot PluginStoreSnapshot) bool {
		return snapshot.Describes["candidate@m"].Status == "error"
	})
	// 非 force 时错误态也不应被缓存挡住重试（错误允许重新加载）。
	gateway.mu.Lock()
	gateway.describeErr = nil
	gateway.describeResult = contracts.PluginDescribeResult{Components: []contracts.PluginComponentGroup{
		{Kind: "skill", Items: []contracts.PluginComponentItem{{Name: "demo"}}},
	}}
	gateway.mu.Unlock()
	controller.Describe("candidate@m", "candidate", "m", true)
	waitPluginStore(t, controller, func(snapshot PluginStoreSnapshot) bool {
		return snapshot.Describes["candidate@m"].Status == "loaded"
	})
	gateway.mu.Lock()
	defer gateway.mu.Unlock()
	if gateway.describeCalls != 2 {
		t.Fatalf("describe 调用次数=%d, want 2", gateway.describeCalls)
	}
}

func TestPluginStoreCloseCancelsInFlight(t *testing.T) {
	gateway := &fakePluginGateway{
		overview:       pluginStoreTestOverview(),
		overviewKnown:  true,
		installStarted: make(chan struct{}, 1),
		installRelease: make(chan struct{}),
	}
	controller := NewPluginStoreController(gateway, nil)
	controller.EnsureLoaded(contracts.PluginStoreTarget{WorkspacePath: "C:/workspace"})
	waitPluginStore(t, controller, func(snapshot PluginStoreSnapshot) bool { return snapshot.Loaded })
	controller.Install("pdf", contracts.OfficialPluginMarketplaceID)
	<-gateway.installStarted
	done := make(chan struct{})
	go func() {
		controller.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Close 未取消在途安装并等待 worker 退出")
	}
}

var _ ports.PluginStoreGateway = (*fakePluginGateway)(nil)
