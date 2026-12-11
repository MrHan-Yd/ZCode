package app

import (
	"errors"
	"strings"
	"testing"
)

// ---- 5) smart config ----

func TestSyncConfigSmartSyncHookAndFailureKeepsView(t *testing.T) {
	hook := &syncHookCounter{}
	smart := &fakeSmartConfigGateway{syncView: syncSmartView("r2")}
	controller := newSyncConfigController(nil, smart, nil, nil, syncConfigOptions{now: syncTestClock, sleep: syncInstantSleep})
	controller.SetProviderRefreshHook(hook.hook)
	t.Cleanup(controller.Close)

	if !controller.SyncSmartConfig() {
		t.Fatal("首次同步未被接受")
	}
	waitSyncConfig(t, "同步完成", func() bool { return !controller.Snapshot().Smart.Syncing })
	snapshot := controller.Snapshot()
	if snapshot.Smart.View.Revision != "r2" || !snapshot.Smart.Loaded {
		t.Fatalf("同步投影错误: %+v", snapshot.Smart)
	}
	waitSyncConfig(t, "同步后 refresh hook", func() bool { return hook.value() == 1 })
	if hook.value() != 1 {
		t.Fatalf("同步成功应触发一次 refresh hook: %d", hook.value())
	}

	gate := make(chan struct{})
	smart.mu.Lock()
	smart.syncGate = gate
	smart.syncErr = errors.New("remote sync failed")
	smart.syncView = syncSmartView("r3")
	smart.mu.Unlock()
	if !controller.SyncSmartConfig() {
		t.Fatal("失败路径同步未被接受")
	}
	if controller.ReloadSmartConfig() {
		t.Fatal("syncing 期间不应接受 Reload")
	}
	close(gate)
	waitSyncConfig(t, "同步失败", func() bool { return !controller.Snapshot().Smart.Syncing })
	snapshot = controller.Snapshot()
	if !strings.Contains(snapshot.Smart.Error, "remote sync failed") {
		t.Fatalf("同步错误未投影: %+v", snapshot.Smart)
	}
	if snapshot.Smart.View.Revision != "r2" {
		t.Fatalf("失败不应替换旧 View: %+v", snapshot.Smart)
	}
	if hook.value() != 1 {
		t.Fatalf("失败不应触发 refresh hook: %d", hook.value())
	}
}
