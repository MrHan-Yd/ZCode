package app

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

// ---- 6) provider config sync ----

func TestSyncConfigProviderUploadSecretWarningConfirmAndBusy(t *testing.T) {
	github := &fakeGithubAuthGateway{accountState: syncConnectedAccountState()}
	provider := &fakeProviderConfigSyncGateway{status: syncStatusFixture()}
	provider.upload = contracts.ConfigSyncUploadOutcome{
		Status: contracts.ConfigSyncOutcomeError,
		Error: &contracts.ConfigSyncError{
			Code:           contracts.ConfigSyncErrorSecretWarning,
			Message:        "疑似密钥",
			SecretWarnings: []contracts.ConfigSyncSecretWarning{{FileName: "provider.p.json", Line: 3, Pattern: "generic-key"}},
		},
	}
	controller := newSyncConfigController(github, nil, provider, nil, syncConfigOptions{now: syncTestClock, sleep: syncInstantSleep})
	t.Cleanup(controller.Close)

	if !controller.Upload(false) {
		t.Fatal("首次上传未被接受")
	}
	waitSyncConfig(t, "secret warning", func() bool { return len(controller.Snapshot().Provider.SecretWarnings) == 1 })
	snapshot := controller.Snapshot()
	if snapshot.Provider.ConfigError != nil || snapshot.Provider.Error != "" {
		t.Fatalf("secret_warning 不应投影为普通错误: %+v", snapshot.Provider)
	}
	if snapshot.Provider.SecretWarnings[0].FileName != "provider.p.json" {
		t.Fatalf("warnings 投影错误: %+v", snapshot.Provider.SecretWarnings)
	}

	provider.mu.Lock()
	provider.upload = syncUploadOK()
	provider.mu.Unlock()
	if !controller.Upload(true) {
		t.Fatal("确认上传未被接受")
	}
	waitSyncConfig(t, "确认上传完成", func() bool {
		snapshot := controller.Snapshot()
		return snapshot.Provider.Busy == "" && snapshot.Provider.Notice == contracts.ConfigSyncOutcomeOK
	})
	if len(controller.Snapshot().Provider.SecretWarnings) != 0 {
		t.Fatal("上传成功应清空 warnings")
	}
	confirms := provider.uploadConfirmSnapshot()
	if len(confirms) != 2 || confirms[0] || !confirms[1] {
		t.Fatalf("确认参数错误: %+v", confirms)
	}
	waitSyncConfig(t, "上传后刷新状态", func() bool {
		statusCalls, _, _, _, _, _ := provider.counts()
		return statusCalls >= 1
	})

	// busy 门禁：在途上传期间其他写操作直接拒绝且不发 RPC。
	gate := make(chan struct{})
	provider.mu.Lock()
	provider.uploadGate = gate
	provider.mu.Unlock()
	if !controller.Upload(false) {
		t.Fatal("busy 用例上传未被接受")
	}
	if controller.Preview() {
		t.Fatal("busy 期间不应接受 Preview")
	}
	if controller.ListConfigBackups() {
		t.Fatal("busy 期间不应接受 ListConfigBackups")
	}
	close(gate)
	waitSyncConfig(t, "busy 上传结束", func() bool { return controller.Snapshot().Provider.Busy == "" })
	_, _, previewCalls, _, backupsCalls, _ := provider.counts()
	if previewCalls != 0 || backupsCalls != 0 {
		t.Fatalf("busy 期间不应发起 RPC: preview=%d backups=%d", previewCalls, backupsCalls)
	}
}

func TestSyncConfigProviderApplyUsesPlanRevisionAndHook(t *testing.T) {
	hook := &syncHookCounter{}
	provider := &fakeProviderConfigSyncGateway{
		status:  syncStatusFixture(),
		preview: syncPreviewOK(7),
		apply:   syncApplyOK(),
	}
	controller := newSyncConfigController(nil, nil, provider, nil, syncConfigOptions{now: syncTestClock, sleep: syncInstantSleep})
	controller.SetProviderRefreshHook(hook.hook)
	t.Cleanup(controller.Close)

	if controller.Apply(contracts.ConfigSyncStrategyMerge) {
		t.Fatal("没有下载计划时不应接受 Apply")
	}
	if !strings.Contains(controller.Snapshot().Provider.Error, "尚未预览") {
		t.Fatalf("缺少计划提示缺失: %+v", controller.Snapshot().Provider)
	}
	if controller.Apply("invalid") {
		t.Fatal("非法策略不应被接受")
	}

	if !controller.Preview() {
		t.Fatal("预览未被接受")
	}
	waitSyncConfig(t, "预览完成", func() bool { return controller.Snapshot().Provider.DownloadPlan != nil })
	if !controller.Apply(contracts.ConfigSyncStrategyMerge) {
		t.Fatal("merge 未被接受")
	}
	waitSyncConfig(t, "merge 完成", func() bool {
		snapshot := controller.Snapshot()
		return snapshot.Provider.Busy == "" && snapshot.Provider.Notice == contracts.ConfigSyncOutcomeOK
	})
	strategies, revisions, confirms := provider.applyCallsSnapshot()
	if len(strategies) != 1 || strategies[0] != contracts.ConfigSyncStrategyMerge {
		t.Fatalf("策略错误: %+v", strategies)
	}
	if revisions[0] != 7 {
		t.Fatalf("expectedRemoteRevision 未使用计划值: %+v", revisions)
	}
	if confirms[0] {
		t.Fatal("merge 不应携带 confirmReplace")
	}
	if controller.Snapshot().Provider.DownloadPlan != nil {
		t.Fatal("应用成功应清空下载计划")
	}
	waitSyncConfig(t, "应用后 refresh hook", func() bool { return hook.value() == 1 })
	if hook.value() != 1 {
		t.Fatalf("应用成功应触发 refresh hook: %d", hook.value())
	}

	provider.mu.Lock()
	provider.preview = syncPreviewOK(9)
	provider.mu.Unlock()
	if !controller.Preview() {
		t.Fatal("第二次预览未被接受")
	}
	waitSyncConfig(t, "第二次预览完成", func() bool { return controller.Snapshot().Provider.DownloadPlan != nil })
	if !controller.Apply(contracts.ConfigSyncStrategyReplace) {
		t.Fatal("replace 未被接受")
	}
	waitSyncConfig(t, "replace 完成", func() bool { return controller.Snapshot().Provider.Busy == "" })
	_, revisions, confirms = provider.applyCallsSnapshot()
	if revisions[1] != 9 || !confirms[1] {
		t.Fatalf("replace 参数错误 revision=%v confirm=%v", revisions, confirms)
	}
}

func TestSyncConfigProviderBackupsRestoreHook(t *testing.T) {
	hook := &syncHookCounter{}
	provider := &fakeProviderConfigSyncGateway{
		status:  syncStatusFixture(),
		backups: syncBackupListFixture(),
		restore: syncRestoreOK(),
	}
	controller := newSyncConfigController(nil, nil, provider, nil, syncConfigOptions{now: syncTestClock, sleep: syncInstantSleep})
	controller.SetProviderRefreshHook(hook.hook)
	t.Cleanup(controller.Close)

	if controller.Restore("   ") {
		t.Fatal("空白备份目录不应被接受")
	}
	if !controller.ListConfigBackups() {
		t.Fatal("备份列表未被接受")
	}
	waitSyncConfig(t, "备份列表", func() bool { return controller.Snapshot().Provider.Backups != nil })
	if len(controller.Snapshot().Provider.Backups.Backups) != 1 {
		t.Fatalf("备份列表投影错误: %+v", controller.Snapshot().Provider.Backups)
	}
	if !controller.Restore("C:/backups/one") {
		t.Fatal("还原未被接受")
	}
	waitSyncConfig(t, "还原完成", func() bool {
		snapshot := controller.Snapshot()
		return snapshot.Provider.Busy == "" && snapshot.Provider.Backups == nil &&
			snapshot.Provider.Notice == contracts.ConfigSyncOutcomeOK
	})
	dirs := provider.restoreDirsSnapshot()
	if len(dirs) != 1 || dirs[0] != "C:/backups/one" {
		t.Fatalf("还原目录错误: %+v", dirs)
	}
	waitSyncConfig(t, "还原后 refresh hook", func() bool { return hook.value() == 1 })
	if hook.value() != 1 {
		t.Fatalf("还原成功应触发 refresh hook: %d", hook.value())
	}
}

// blockingUploadProvider 模拟一个已提交、忽略取消的在途 RPC：
// Close 必须等待它结束，而它成功返回后结果要因 controller 已关闭而被丢弃。
type blockingUploadProvider struct {
	*fakeProviderConfigSyncGateway
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (b *blockingUploadProvider) SyncConfigToGist(context.Context, bool) (contracts.ConfigSyncUploadOutcome, error) {
	b.once.Do(func() { close(b.started) })
	<-b.release
	return syncUploadOK(), nil
}

func TestSyncConfigProviderCloseDropsLateResults(t *testing.T) {
	gate := make(chan struct{})
	started := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(gate) }) }
	provider := &blockingUploadProvider{
		fakeProviderConfigSyncGateway: &fakeProviderConfigSyncGateway{status: syncStatusFixture()},
		started:                       started,
		release:                       gate,
	}
	controller := newSyncConfigController(nil, nil, provider, nil, syncConfigOptions{now: syncTestClock, sleep: syncInstantSleep})
	t.Cleanup(func() {
		release()
		controller.Close()
	})

	if !controller.Upload(false) {
		t.Fatal("上传未被接受")
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("上传 RPC 未进入在途状态")
	}
	waitSyncConfig(t, "上传进入 busy", func() bool { return controller.Snapshot().Provider.Busy == providerBusyUpload })

	done := make(chan struct{})
	go func() {
		controller.Close()
		close(done)
	}()
	time.Sleep(10 * time.Millisecond)
	select {
	case <-done:
		t.Fatal("Close 在在途上传结束前提前返回")
	default:
	}
	release()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Close 未等待上传结束")
	}
	snapshot := controller.Snapshot()
	if snapshot.Provider.Notice != "" || snapshot.Provider.Busy != "" {
		t.Fatalf("Close 后迟到成功结果未被丢弃: %+v", snapshot.Provider)
	}
	if statusCalls, _, _, _, _, _ := provider.counts(); statusCalls != 0 {
		t.Fatalf("Close 后仍刷新了状态: %d", statusCalls)
	}
}

func TestSyncConfigProviderInBandErrorProjectsConfigError(t *testing.T) {
	provider := &fakeProviderConfigSyncGateway{
		status: syncStatusFixture(),
		upload: contracts.ConfigSyncUploadOutcome{
			Status: contracts.ConfigSyncOutcomeError,
			Error: &contracts.ConfigSyncError{
				Code:    contracts.ConfigSyncErrorConflict,
				Message: "remote revision changed",
			},
		},
	}
	controller := newSyncConfigController(nil, nil, provider, nil, syncConfigOptions{now: syncTestClock, sleep: syncInstantSleep})
	t.Cleanup(controller.Close)

	if !controller.Upload(false) {
		t.Fatal("上传未被接受")
	}
	waitSyncConfig(t, "带内错误投影", func() bool {
		snapshot := controller.Snapshot()
		return snapshot.Provider.Busy == "" && snapshot.Provider.ConfigError != nil
	})
	snapshot := controller.Snapshot()
	if snapshot.Provider.ConfigError.Code != contracts.ConfigSyncErrorConflict {
		t.Fatalf("ConfigError 未投影: %+v", snapshot.Provider.ConfigError)
	}
	if !strings.Contains(snapshot.Provider.Error, "remote revision changed") {
		t.Fatalf("错误说明缺失: %q", snapshot.Provider.Error)
	}
	controller.DismissProviderError()
	if controller.Snapshot().Provider.ConfigError != nil || controller.Snapshot().Provider.Error != "" {
		t.Fatal("DismissProviderError 未清理错误")
	}
}
