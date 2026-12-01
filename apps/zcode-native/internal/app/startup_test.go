package app

import (
	"errors"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
)

func TestStartupQueueAndFlushInOrder(t *testing.T) {
	startup := NewStartup()
	if startup.CanWrite() {
		t.Fatalf("Booting 不得允许写入")
	}
	var delivered []string
	startup.SetLaunchDelivery(func(request contracts.LaunchRequest) {
		delivered = append(delivered, request.Path)
	})
	for _, path := range []string{"a", "b", "c"} {
		if err := startup.SubmitLaunch(contracts.LaunchRequest{Kind: contracts.LaunchOpenWorkspace, Path: path}); err != nil {
			t.Fatalf("入队失败: %v", err)
		}
	}
	if len(delivered) != 0 {
		t.Fatalf("就绪前不得交付: %+v", delivered)
	}
	if err := startup.Advance(contracts.PhaseLoading); err != nil {
		t.Fatalf("进入 Loading: %v", err)
	}
	if err := startup.MarkReady(); err != nil {
		t.Fatalf("MarkReady: %v", err)
	}
	if strings.Join(delivered, ",") != "a,b,c" {
		t.Fatalf("交付顺序错误: %+v", delivered)
	}
	if !startup.CanWrite() {
		t.Fatalf("Ready 应允许写入")
	}
	if err := startup.SubmitLaunch(contracts.LaunchRequest{Kind: contracts.LaunchOpenWorkspace, Path: "d"}); err != nil {
		t.Fatalf("就绪后提交失败: %v", err)
	}
	if strings.Join(delivered, ",") != "a,b,c,d" {
		t.Fatalf("就绪后应立即交付: %+v", delivered)
	}
	if err := startup.MarkReady(); err != nil {
		t.Fatalf("重复 MarkReady 失败: %v", err)
	}
	if len(delivered) != 4 {
		t.Fatalf("重复 MarkReady 不得重复交付: %+v", delivered)
	}
}

func TestStartupRejectsAfterShutdownAndFailure(t *testing.T) {
	startup := NewStartup()
	if err := startup.Advance(contracts.PhaseLoading); err != nil {
		t.Fatalf("进入 Loading: %v", err)
	}
	if err := startup.MarkReady(); err != nil {
		t.Fatalf("进入 Ready: %v", err)
	}
	if err := startup.BeginShutdown(); err != nil {
		t.Fatalf("进入退出: %v", err)
	}
	if err := startup.SubmitLaunch(contracts.LaunchRequest{Path: "x"}); !errors.Is(err, ErrStartupShuttingDown) {
		t.Fatalf("退出后提交应失败: %v", err)
	}
	if startup.CanWrite() {
		t.Fatalf("退出后不得写入")
	}

	failed := NewStartup()
	failed.Fail("窗口创建失败")
	if err := failed.SubmitLaunch(contracts.LaunchRequest{Path: "x"}); !errors.Is(err, ErrStartupFailed) {
		t.Fatalf("失败后提交应失败: %v", err)
	}
}

func TestStartupRunPhaseIsolatesPanicAndError(t *testing.T) {
	panicStartup := NewStartup()
	err := panicStartup.RunPhase(contracts.PhaseLoading, func() error {
		panic("boom")
	})
	if err == nil || !strings.Contains(err.Error(), "panic") {
		t.Fatalf("panic 应转换为错误: %v", err)
	}
	state := panicStartup.State()
	if state.Phase != contracts.PhaseFailed || state.Failure == "" {
		t.Fatalf("panic 后应记录失败: %+v", state)
	}
	if panicStartup.CanWrite() {
		t.Fatalf("失败后不得写入")
	}

	errorStartup := NewStartup()
	wantErr := errors.New("窗口创建失败")
	if err := errorStartup.RunPhase(contracts.PhaseLoading, func() error { return wantErr }); !errors.Is(err, wantErr) {
		t.Fatalf("阶段错误应返回: %v", err)
	}
	if errorStartup.State().Phase != contracts.PhaseFailed {
		t.Fatalf("阶段错误应记录失败: %+v", errorStartup.State())
	}

	okStartup := NewStartup()
	if err := okStartup.RunPhase(contracts.PhaseLoading, nil); err != nil {
		t.Fatalf("空阶段函数应成功: %v", err)
	}
	if okStartup.State().Phase != contracts.PhaseLoading {
		t.Fatalf("阶段未推进: %+v", okStartup.State())
	}
}

func TestStartupDeliveryPanicDoesNotEscape(t *testing.T) {
	startup := NewStartup()
	startup.SetLaunchDelivery(func(contracts.LaunchRequest) { panic("delivery boom") })
	if err := startup.Advance(contracts.PhaseLoading); err != nil {
		t.Fatalf("进入 Loading: %v", err)
	}
	if err := startup.MarkReady(); err != nil {
		t.Fatalf("进入 Ready: %v", err)
	}
	if err := startup.SubmitLaunch(contracts.LaunchRequest{Path: "x"}); err != nil {
		t.Fatalf("交付 panic 不应影响调用方: %v", err)
	}
}
