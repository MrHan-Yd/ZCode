package app

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

// ---- 7) Snapshot 不暴露 deviceCode ----

func TestSyncConfigSnapshotHidesDeviceCode(t *testing.T) {
	const deviceCode = "device-code-must-not-leak"
	entered := make(chan struct{}, 1)
	sleep := func(ctx context.Context, _ time.Duration) bool {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-ctx.Done()
		return false
	}
	github := &fakeGithubAuthGateway{
		beginResult: contracts.GithubAuthBeginResult{
			Status:          contracts.GithubAuthBeginStatusOK,
			DeviceCode:      deviceCode,
			UserCode:        "ABCD-1234",
			VerificationURI: "https://github.com/login/device",
			Interval:        1,
			ExpiresAt:       syncTestClock().Add(time.Minute).UnixMilli(),
		},
	}
	controller := newSyncConfigController(github, nil, nil, nil, syncConfigOptions{now: syncTestClock, sleep: sleep})
	t.Cleanup(controller.Close)
	if !controller.BeginDeviceAuth() {
		t.Fatal("Begin 未被接受")
	}
	waitSyncConfig(t, "进入 authorizing", func() bool { return controller.Snapshot().Github.Authorizing })
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("轮询循环未进入等待")
	}
	snapshot := controller.Snapshot()
	if strings.Contains(fmt.Sprintf("%#v", snapshot), deviceCode) {
		t.Fatal("Snapshot 字符串包含 deviceCode")
	}
	authType := reflect.TypeOf(GithubAuthSnapshot{})
	for index := 0; index < authType.NumField(); index++ {
		if strings.Contains(strings.ToLower(authType.Field(index).Name), "device") {
			t.Fatalf("GithubAuthSnapshot 暴露了设备码字段: %s", authType.Field(index).Name)
		}
	}
	controller.CancelAuthorization()
}

func TestSyncConfigSnapshotDeepCopiesSlices(t *testing.T) {
	github := &fakeGithubAuthGateway{accountState: syncConnectedAccountState()}
	smart := &fakeSmartConfigGateway{readView: syncSmartView("r1")}
	provider := &fakeProviderConfigSyncGateway{status: syncStatusFixture(), backups: syncBackupListFixture()}
	controller := newSyncConfigController(github, smart, provider, nil, syncConfigOptions{now: syncTestClock, sleep: syncInstantSleep})
	t.Cleanup(controller.Close)
	if !controller.EnsureLoaded() {
		t.Fatal("EnsureLoaded 未被接受")
	}
	waitSyncConfig(t, "加载完成", func() bool {
		snapshot := controller.Snapshot()
		return snapshot.Github.Loaded && snapshot.Smart.Loaded && snapshot.Provider.StatusLoaded
	})

	first := controller.Snapshot()
	if first.Github.Account == nil || first.Github.Account.Name == nil {
		t.Fatal("账号投影缺失")
	}
	*first.Github.Account.Name = "mutated"
	first.Smart.View.Entries[0].ReasoningLevels[0] = "mutated"
	first.Provider.Status.SkippedLocalFiles = append(first.Provider.Status.SkippedLocalFiles, "mutated")

	second := controller.Snapshot()
	if second.Github.Account.Name == nil || *second.Github.Account.Name != "Octo" {
		t.Fatalf("Account 未深拷贝: %+v", second.Github.Account)
	}
	if second.Smart.View.Entries[0].ReasoningLevels[0] != "low" {
		t.Fatalf("智能配置切片未深拷贝: %+v", second.Smart.View.Entries[0].ReasoningLevels)
	}
	if len(second.Provider.Status.SkippedLocalFiles) != 0 {
		t.Fatalf("状态切片未深拷贝: %+v", second.Provider.Status.SkippedLocalFiles)
	}
}
