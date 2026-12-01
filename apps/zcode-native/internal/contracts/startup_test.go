package contracts

import "testing"

func TestStartupTransitions(t *testing.T) {
	state := NewStartupState()
	if state.Phase != PhaseBooting {
		t.Fatalf("初始阶段 = %s", state.Phase)
	}
	steps := []StartupPhase{PhaseLoading, PhaseWorkspacePending, PhaseReady}
	for _, phase := range steps {
		next, err := state.Advance(phase)
		if err != nil {
			t.Fatalf("迁移到 %s 失败: %v", phase, err)
		}
		state = next
	}
	if !state.CanWrite() || !state.CanStartWork() {
		t.Fatalf("Ready 应允许写入与新工作")
	}
	if state.Terminal() {
		t.Fatalf("Ready 不是终态")
	}
	next, err := state.BeginShutdown()
	if err != nil {
		t.Fatalf("Ready 应可进入退出: %v", err)
	}
	if !next.Terminal() || next.CanWrite() {
		t.Fatalf("退出阶段不应允许写入")
	}
	if _, err := next.Advance(PhaseReady); err == nil {
		t.Fatalf("退出阶段不得回到 Ready")
	}
}

func TestStartupInvalidTransitions(t *testing.T) {
	booting := NewStartupState()
	if _, err := booting.Advance(PhaseReady); err == nil {
		t.Fatalf("Booting 不得直接到 Ready")
	}
	failed, err := booting.Fail("窗口创建失败")
	if err != nil {
		t.Fatalf("标记失败: %v", err)
	}
	if failed.Phase != PhaseFailed || failed.Failure != "窗口创建失败" {
		t.Fatalf("失败状态错误: %+v", failed)
	}
	if failed.CanWrite() {
		t.Fatalf("失败阶段不得允许写入")
	}
	if failed.Err() == nil {
		t.Fatalf("失败阶段应返回诊断错误")
	}
	if _, err := failed.Advance(PhaseLoading); err == nil {
		t.Fatalf("失败阶段不得继续启动")
	}
	if _, err := failed.BeginShutdown(); err != nil {
		t.Fatalf("失败阶段应可进入退出: %v", err)
	}
	if _, err := failed.Fail("再次失败"); err == nil {
		t.Fatalf("失败阶段不应重复标记失败")
	}
}

func TestStartupSamePhaseIdempotent(t *testing.T) {
	state := NewStartupState()
	next, err := state.Advance(PhaseBooting)
	if err != nil || next != state {
		t.Fatalf("同阶段迁移应幂等: %v %+v", err, next)
	}
	if state.CanWrite() {
		t.Fatalf("Booting 不得允许写入")
	}
}
