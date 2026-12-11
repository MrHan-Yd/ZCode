package app

import (
	"errors"
	"strings"
	"testing"
)

// ---- 1) EnsureLoaded ----

func TestSyncConfigEnsureLoadedConcurrentGuardsAndErrors(t *testing.T) {
	t.Run("concurrent load runs once per domain", func(t *testing.T) {
		github := &fakeGithubAuthGateway{accountState: syncConnectedAccountState(), accountGate: make(chan struct{})}
		smart := &fakeSmartConfigGateway{readView: syncSmartView("r1"), readGate: make(chan struct{})}
		provider := &fakeProviderConfigSyncGateway{status: syncStatusFixture(), statusGate: make(chan struct{})}
		controller := newSyncConfigController(github, smart, provider, nil, syncConfigOptions{now: syncTestClock, sleep: syncInstantSleep})
		t.Cleanup(controller.Close)

		if !controller.EnsureLoaded() {
			t.Fatal("首次 EnsureLoaded 应启动读取")
		}
		snapshot := controller.Snapshot()
		if !snapshot.Github.Loading || !snapshot.Smart.Loading || !snapshot.Provider.Loading {
			t.Fatalf("三个域应同时进入加载: %+v", snapshot)
		}
		if controller.EnsureLoaded() {
			t.Fatal("加载中再次 EnsureLoaded 不应重复发起")
		}
		// goroutine 可能尚未真正进入 fake；等 RPC 计数到位后再断言单飞。
		waitSyncConfig(t, "三个域进入 RPC", func() bool {
			_, _, accountCalls := github.counts()
			readCalls, _ := smart.counts()
			statusCalls, _, _, _, _, _ := provider.counts()
			return accountCalls == 1 && readCalls == 1 && statusCalls == 1
		})
		beginCalls, _, accountCalls := github.counts()
		readCalls, syncCalls := smart.counts()
		statusCalls, _, _, _, _, _ := provider.counts()
		if beginCalls != 0 || accountCalls != 1 || readCalls != 1 || syncCalls != 0 || statusCalls != 1 {
			t.Fatalf("RPC 次数 account=%d read=%d status=%d", accountCalls, readCalls, statusCalls)
		}

		close(github.accountGate)
		close(smart.readGate)
		close(provider.statusGate)
		waitSyncConfig(t, "三个域加载完成", func() bool {
			snapshot := controller.Snapshot()
			return snapshot.Github.Loaded && !snapshot.Github.Loading &&
				snapshot.Smart.Loaded && !snapshot.Smart.Loading &&
				snapshot.Provider.StatusLoaded && !snapshot.Provider.Loading
		})
		snapshot = controller.Snapshot()
		if !snapshot.Github.Connected || snapshot.Github.Phase != githubAuthPhaseConnected {
			t.Fatalf("账号投影错误: %+v", snapshot.Github)
		}
		if snapshot.Smart.View.Revision != "r1" {
			t.Fatalf("智能配置投影错误: %+v", snapshot.Smart)
		}
		if !snapshot.Provider.Status.Connected || snapshot.Provider.Status.BackupCount != 1 {
			t.Fatalf("同步状态投影错误: %+v", snapshot.Provider.Status)
		}
		if controller.EnsureLoaded() {
			t.Fatal("已加载后 EnsureLoaded 不应重新发起")
		}
	})

	t.Run("errors project independently and allow retry", func(t *testing.T) {
		github := &fakeGithubAuthGateway{accountErr: errors.New("account unavailable")}
		smart := &fakeSmartConfigGateway{readErr: errors.New("local file unreadable")}
		provider := &fakeProviderConfigSyncGateway{statusErr: errors.New("status unavailable")}
		controller := newSyncConfigController(github, smart, provider, nil, syncConfigOptions{now: syncTestClock, sleep: syncInstantSleep})
		t.Cleanup(controller.Close)

		if !controller.EnsureLoaded() {
			t.Fatal("首次 EnsureLoaded 应启动")
		}
		waitSyncConfig(t, "三个域错误投影", func() bool {
			snapshot := controller.Snapshot()
			return !snapshot.Github.Loading && !snapshot.Smart.Loading && !snapshot.Provider.Loading
		})
		snapshot := controller.Snapshot()
		if !strings.Contains(snapshot.Github.Error, "account unavailable") {
			t.Fatalf("账号错误未投影: %+v", snapshot.Github)
		}
		if !strings.Contains(snapshot.Smart.Error, "local file unreadable") {
			t.Fatalf("智能配置错误未投影: %+v", snapshot.Smart)
		}
		if !strings.Contains(snapshot.Provider.Error, "status unavailable") {
			t.Fatalf("同步状态错误未投影: %+v", snapshot.Provider)
		}
		if snapshot.Github.Loaded || snapshot.Smart.Loaded || snapshot.Provider.StatusLoaded {
			t.Fatal("失败不应标记已加载")
		}

		if !controller.EnsureLoaded() {
			t.Fatal("失败后应允许重试")
		}
		waitSyncConfig(t, "重试完成", func() bool {
			snapshot := controller.Snapshot()
			return !snapshot.Github.Loading && !snapshot.Smart.Loading && !snapshot.Provider.Loading
		})
		_, _, accountCalls := github.counts()
		readCalls, _ := smart.counts()
		statusCalls, _, _, _, _, _ := provider.counts()
		if accountCalls != 2 || readCalls != 2 || statusCalls != 2 {
			t.Fatalf("重试次数 account=%d read=%d status=%d", accountCalls, readCalls, statusCalls)
		}
	})
}
