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

func TestExitCoordinatorRunsStepsInOrder(t *testing.T) {
	var mu sync.Mutex
	var order []contracts.ExitStep
	step := func(name contracts.ExitStep) ExitStepFunc {
		return func(context.Context) error {
			mu.Lock()
			order = append(order, name)
			mu.Unlock()
			return nil
		}
	}
	coordinator := NewExitCoordinator(map[contracts.ExitStep]ExitStepFunc{
		contracts.ExitBlockNewWork:      step(contracts.ExitBlockNewWork),
		contracts.ExitDetachAttachments: step(contracts.ExitDetachAttachments),
		contracts.ExitPersistState:      step(contracts.ExitPersistState),
		contracts.ExitStopChildren:      step(contracts.ExitStopChildren),
	})
	result := coordinator.Begin(context.Background(), contracts.NewExitPlan(contracts.ExitQuit, false))
	if err := result.Err(); err != nil {
		t.Fatalf("退出应成功: %v", err)
	}
	want := []contracts.ExitStep{
		contracts.ExitBlockNewWork,
		contracts.ExitDetachAttachments,
		contracts.ExitPersistState,
		contracts.ExitStopChildren,
	}
	if len(order) != len(want) {
		t.Fatalf("步骤数 = %d", len(order))
	}
	for index := range want {
		if order[index] != want[index] {
			t.Fatalf("第 %d 步 = %s want %s", index, order[index], want[index])
		}
	}
	if len(result.Completed) != len(want) {
		t.Fatalf("完成步骤数 = %d", len(result.Completed))
	}
	stored, ok := coordinator.Result()
	if !ok || stored.Intent != contracts.ExitQuit {
		t.Fatalf("结果未保存: %+v", stored)
	}
}

func TestExitCoordinatorIdempotent(t *testing.T) {
	var mu sync.Mutex
	runs := 0
	started := make(chan struct{})
	release := make(chan struct{})
	coordinator := NewExitCoordinator(map[contracts.ExitStep]ExitStepFunc{
		contracts.ExitBlockNewWork: func(context.Context) error {
			mu.Lock()
			runs++
			mu.Unlock()
			close(started)
			<-release
			return nil
		},
		contracts.ExitDetachAttachments: func(context.Context) error { return nil },
		contracts.ExitPersistState:      func(context.Context) error { return nil },
		contracts.ExitStopChildren:      func(context.Context) error { return nil },
	})
	plan := contracts.NewExitPlan(contracts.ExitQuit, false)

	var first, second ExitResult
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		first = coordinator.Begin(context.Background(), plan)
	}()
	<-started
	wg.Add(1)
	go func() {
		defer wg.Done()
		second = coordinator.Begin(context.Background(), plan)
	}()
	select {
	case <-time.After(50 * time.Millisecond):
	case <-release:
		t.Fatalf("第二个调用不应提前返回")
	}
	close(release)
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	if runs != 1 {
		t.Fatalf("退出步骤应只执行一次: %d", runs)
	}
	if first.Err() != nil || second.Err() != nil {
		t.Fatalf("两次调用都应成功: %v / %v", first.Err(), second.Err())
	}
	if len(second.Completed) != len(first.Completed) {
		t.Fatalf("两次结果应一致: %+v / %+v", first, second)
	}
}

func TestExitCoordinatorContinuesAfterFailure(t *testing.T) {
	persisted := false
	coordinator := NewExitCoordinator(map[contracts.ExitStep]ExitStepFunc{
		contracts.ExitBlockNewWork:      func(context.Context) error { return nil },
		contracts.ExitDetachAttachments: func(context.Context) error { return errors.New("detach failed") },
		contracts.ExitPersistState: func(context.Context) error {
			persisted = true
			return nil
		},
		contracts.ExitStopChildren: func(context.Context) error { panic("stop boom") },
	})
	result := coordinator.Begin(context.Background(), contracts.NewExitPlan(contracts.ExitQuit, false))
	if !persisted {
		t.Fatalf("单步失败不得跳过持久化")
	}
	if len(result.Failed) != 2 {
		t.Fatalf("失败步骤数 = %d: %+v", len(result.Failed), result.Failed)
	}
	if !strings.Contains(result.Failed[1].Error, "panic") {
		t.Fatalf("panic 应记录为失败: %+v", result.Failed)
	}
	if err := result.Err(); err == nil || !strings.Contains(err.Error(), "detach failed") {
		t.Fatalf("Err 应汇总失败: %v", err)
	}
}

func TestExitCoordinatorUnregisteredStep(t *testing.T) {
	coordinator := NewExitCoordinator(map[contracts.ExitStep]ExitStepFunc{
		contracts.ExitBlockNewWork: func(context.Context) error { return nil },
	})
	result := coordinator.Begin(context.Background(), contracts.NewExitPlan(contracts.ExitQuit, false))
	if len(result.Failed) != 3 {
		t.Fatalf("未注册步骤应记录失败: %+v", result)
	}
	if len(result.Completed) != 1 {
		t.Fatalf("已注册步骤应完成: %+v", result)
	}
}

func TestExitCoordinatorInvalidPlan(t *testing.T) {
	coordinator := NewExitCoordinator(nil)
	result := coordinator.Begin(context.Background(), contracts.ExitPlan{Intent: contracts.ExitQuit, Steps: []contracts.ExitStep{contracts.ExitPersistState}})
	if len(result.Failed) != 1 || result.Failed[0].Step != "plan" {
		t.Fatalf("非法计划应直接失败: %+v", result)
	}
}

func TestExitCoordinatorCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ran := false
	coordinator := NewExitCoordinator(map[contracts.ExitStep]ExitStepFunc{
		contracts.ExitBlockNewWork: func(context.Context) error {
			ran = true
			return nil
		},
	})
	result := coordinator.Begin(ctx, contracts.NewExitPlan(contracts.ExitQuit, false))
	if !result.Canceled || ran {
		t.Fatalf("取消后不应执行步骤: %+v", result)
	}
	if err := result.Err(); err == nil || !strings.Contains(err.Error(), "已取消") {
		t.Fatalf("取消应反映在错误中: %v", err)
	}
}

func TestExitCoordinatorStepCancelStopsRemaining(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	later := false
	coordinator := NewExitCoordinator(map[contracts.ExitStep]ExitStepFunc{
		contracts.ExitBlockNewWork: func(stepCtx context.Context) error {
			cancel()
			<-stepCtx.Done()
			return stepCtx.Err()
		},
		contracts.ExitDetachAttachments: func(context.Context) error {
			later = true
			return nil
		},
	})
	result := coordinator.Begin(ctx, contracts.NewExitPlan(contracts.ExitReconnect, false))
	if !result.Canceled || later {
		t.Fatalf("父上下文取消后应停止后续步骤: %+v", result)
	}
}
