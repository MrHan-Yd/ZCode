package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

// ---- 2) Begin single flight + polling ----

func TestSyncConfigBeginDeviceAuthSingleFlightPendingAndSuccess(t *testing.T) {
	beginGate := make(chan struct{})
	github := &fakeGithubAuthGateway{
		beginGate: beginGate,
		beginResult: contracts.GithubAuthBeginResult{
			Status:          contracts.GithubAuthBeginStatusOK,
			DeviceCode:      "device-secret-xyz",
			UserCode:        "ABCD-1234",
			VerificationURI: "https://github.com/login/device",
			Interval:        1,
			ExpiresAt:       syncTestClock().Add(time.Minute).UnixMilli(),
		},
		pollResults: []contracts.GithubAuthPollResult{
			{Status: contracts.GithubAuthPollStatusPending, Interval: 3},
			{Status: contracts.GithubAuthPollStatusSuccess, Account: &contracts.GithubAuthAccount{Login: "octocat"}},
		},
	}
	controller := newSyncConfigController(github, nil, nil, nil, syncConfigOptions{now: syncTestClock, sleep: syncInstantSleep})
	t.Cleanup(controller.Close)

	if !controller.BeginDeviceAuth() {
		t.Fatal("第一次 Begin 应被接受")
	}
	// 等 begin RPC 真正进入 fake（被 gate 挡住），再验证单飞。
	waitSyncConfig(t, "begin RPC 开始", func() bool {
		beginCalls, _, _ := github.counts()
		return beginCalls == 1
	})
	if controller.BeginDeviceAuth() {
		t.Fatal("begin 在途时不应接受第二次 Begin")
	}
	beginCalls, _, _ := github.counts()
	if beginCalls != 1 {
		t.Fatalf("begin RPC 次数=%d", beginCalls)
	}
	close(beginGate)
	waitSyncConfig(t, "授权成功", func() bool {
		snapshot := controller.Snapshot()
		return !snapshot.Github.Authorizing && snapshot.Github.Phase == githubAuthPhaseConnected
	})
	snapshot := controller.Snapshot()
	if !snapshot.Github.Connected || snapshot.Github.Account == nil || snapshot.Github.Account.Login != "octocat" {
		t.Fatalf("成功投影错误: %+v", snapshot.Github)
	}
	github.mu.Lock()
	pollCalls := github.pollCalls
	pollIntervals := append([]int(nil), github.pollIntervals...)
	pollCodes := append([]string(nil), github.pollDeviceCodes...)
	github.mu.Unlock()
	if pollCalls != 2 {
		t.Fatalf("轮询次数=%d", pollCalls)
	}
	if len(pollIntervals) != 2 || pollIntervals[0] != 1 || pollIntervals[1] != 3 {
		t.Fatalf("interval 未按 Host 结果递进: %+v", pollIntervals)
	}
	for _, code := range pollCodes {
		if code != "device-secret-xyz" {
			t.Fatalf("轮询设备码错误: %q", code)
		}
	}
}

func TestSyncConfigCancelAuthorizationStopsPolling(t *testing.T) {
	entered := make(chan struct{}, 1)
	var sleepCalls int
	var sleepMu sync.Mutex
	sleep := func(ctx context.Context, _ time.Duration) bool {
		sleepMu.Lock()
		sleepCalls++
		sleepMu.Unlock()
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
			DeviceCode:      "device-secret-xyz",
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
	controller.CancelAuthorization()
	waitSyncConfig(t, "取消回到 idle", func() bool {
		snapshot := controller.Snapshot()
		return !snapshot.Github.Authorizing && snapshot.Github.Phase == githubAuthPhaseIdle
	})
	time.Sleep(20 * time.Millisecond)
	_, pollCalls, _ := github.counts()
	if pollCalls != 0 {
		t.Fatalf("取消后仍发生轮询: %d", pollCalls)
	}
	snapshot := controller.Snapshot()
	if snapshot.Github.UserCode != "" || snapshot.Github.VerificationURI != "" {
		t.Fatalf("取消未清理设备码展示: %+v", snapshot.Github)
	}
}

// ---- 3) phase mapping ----

func TestSyncConfigDeviceAuthPhaseMapping(t *testing.T) {
	beginCases := []struct {
		name   string
		result contracts.GithubAuthBeginResult
		err    error
		phase  string
	}{
		{name: "not configured", result: contracts.GithubAuthBeginResult{Status: contracts.GithubAuthBeginStatusNotConfigured}, phase: githubAuthPhaseNotConfigured},
		{name: "device flow disabled", result: contracts.GithubAuthBeginResult{Status: contracts.GithubAuthBeginStatusDeviceFlowDisabled}, phase: githubAuthPhaseDeviceFlowDisabled},
		{name: "in-band error", result: contracts.GithubAuthBeginResult{Status: contracts.GithubAuthBeginStatusError, Message: syncStrPtr("oauth app misconfigured")}, phase: githubAuthPhaseError},
		{name: "rpc error", err: errors.New("network down"), phase: githubAuthPhaseError},
	}
	for _, testCase := range beginCases {
		t.Run(testCase.name, func(t *testing.T) {
			github := &fakeGithubAuthGateway{beginResult: testCase.result, beginErr: testCase.err}
			controller := newSyncConfigController(github, nil, nil, nil, syncConfigOptions{now: syncTestClock, sleep: syncInstantSleep})
			t.Cleanup(controller.Close)
			if !controller.BeginDeviceAuth() {
				t.Fatal("Begin 未被接受")
			}
			waitSyncConfig(t, testCase.phase, func() bool { return controller.Snapshot().Github.Phase == testCase.phase })
			snapshot := controller.Snapshot()
			if snapshot.Github.Authorizing || snapshot.Github.Connected {
				t.Fatalf("失败态不应保持 authorizing/connected: %+v", snapshot.Github)
			}
			if testCase.phase == githubAuthPhaseError && snapshot.Github.Error == "" {
				t.Fatalf("error phase 未携带说明: %+v", snapshot.Github)
			}
		})
	}

	pollCases := []struct {
		name   string
		poll   contracts.GithubAuthPollResult
		err    error
		phase  string
		hasMsg bool
	}{
		{name: "denied", poll: contracts.GithubAuthPollResult{Status: contracts.GithubAuthPollStatusDenied}, phase: githubAuthPhaseDenied},
		{name: "expired", poll: contracts.GithubAuthPollResult{Status: contracts.GithubAuthPollStatusExpired}, phase: githubAuthPhaseExpired},
		{name: "device flow disabled", poll: contracts.GithubAuthPollResult{Status: contracts.GithubAuthPollStatusDeviceFlowDisabled}, phase: githubAuthPhaseDeviceFlowDisabled},
		{name: "in-band error", poll: contracts.GithubAuthPollResult{Status: contracts.GithubAuthPollStatusError, Message: syncStrPtr("poll failed")}, phase: githubAuthPhaseError, hasMsg: true},
		{name: "rpc error", err: errors.New("poll transport down"), phase: githubAuthPhaseError, hasMsg: true},
	}
	for _, testCase := range pollCases {
		t.Run(testCase.name, func(t *testing.T) {
			github := &fakeGithubAuthGateway{
				beginResult: contracts.GithubAuthBeginResult{
					Status:          contracts.GithubAuthBeginStatusOK,
					DeviceCode:      "device-secret-xyz",
					UserCode:        "ABCD-1234",
					VerificationURI: "https://github.com/login/device",
					Interval:        1,
					ExpiresAt:       syncTestClock().Add(time.Minute).UnixMilli(),
				},
				pollResults: []contracts.GithubAuthPollResult{testCase.poll},
				pollErr:     testCase.err,
			}
			controller := newSyncConfigController(github, nil, nil, nil, syncConfigOptions{now: syncTestClock, sleep: syncInstantSleep})
			t.Cleanup(controller.Close)
			if !controller.BeginDeviceAuth() {
				t.Fatal("Begin 未被接受")
			}
			waitSyncConfig(t, testCase.phase, func() bool { return controller.Snapshot().Github.Phase == testCase.phase })
			snapshot := controller.Snapshot()
			if snapshot.Github.Authorizing || snapshot.Github.Connected {
				t.Fatalf("终态不应保持 authorizing/connected: %+v", snapshot.Github)
			}
			if testCase.hasMsg && snapshot.Github.Error == "" {
				t.Fatalf("error phase 未携带说明: %+v", snapshot.Github)
			}
		})
	}
}

// ---- 4) SignOut ----

func TestSyncConfigSignOutFailureKeepsConnected(t *testing.T) {
	github := &fakeGithubAuthGateway{accountState: syncConnectedAccountState()}
	controller := newSyncConfigController(github, nil, nil, nil, syncConfigOptions{now: syncTestClock, sleep: syncInstantSleep})
	t.Cleanup(controller.Close)
	if !controller.EnsureLoaded() {
		t.Fatal("EnsureLoaded 未被接受")
	}
	waitSyncConfig(t, "账号加载", func() bool { return controller.Snapshot().Github.Loaded })

	gate := make(chan struct{})
	github.mu.Lock()
	github.signOutGate = gate
	github.signOutErr = errors.New("credential delete failed")
	github.mu.Unlock()
	if !controller.SignOut() {
		t.Fatal("首次 SignOut 应被接受")
	}
	if controller.SignOut() {
		t.Fatal("登出在途时不应接受第二次 SignOut")
	}
	close(gate)
	waitSyncConfig(t, "登出失败", func() bool {
		return strings.Contains(controller.Snapshot().Github.Error, "credential delete failed")
	})
	snapshot := controller.Snapshot()
	if !snapshot.Github.Connected || snapshot.Github.Account == nil || snapshot.Github.Phase != githubAuthPhaseConnected {
		t.Fatalf("登出失败后不应改成未登录: %+v", snapshot.Github)
	}
	github.mu.Lock()
	signOutCalls := github.signOutCalls
	github.signOutGate = nil
	github.signOutErr = nil
	github.mu.Unlock()
	if signOutCalls != 1 {
		t.Fatalf("登出 RPC 次数=%d", signOutCalls)
	}

	if !controller.SignOut() {
		t.Fatal("退出成功路径应被接受")
	}
	waitSyncConfig(t, "登出成功", func() bool {
		snapshot := controller.Snapshot()
		return !snapshot.Github.Connected && snapshot.Github.Phase == githubAuthPhaseIdle
	})
	if controller.Snapshot().Github.Account != nil {
		t.Fatal("登出成功应清空账号")
	}
}
